// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

// roundTripperFunc answers requests in place of the network.
type roundTripperFunc func(req *http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFetchURLReturnsBodyVerbatim(t *testing.T) {
	const want = "{\"b\": 1.0,\n \"a\": \"x\\u0026y\"}\n"
	var gotMethod, gotURL string
	client := &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		gotMethod, gotURL = req.Method, req.URL.String()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(want))}, nil
	})}

	got, err := fetchURL(t.Context(), client, "https://refs.test/api.json")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != want {
		t.Errorf("body: got %q, want %q", got, want)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method: got %s, want %s", gotMethod, http.MethodGet)
	}
	if gotURL != "https://refs.test/api.json" {
		t.Errorf("url: got %s", gotURL)
	}
}

func TestFetchURLRejectsUnexpectedStatus(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		status     string
	}{
		{name: "missing file", statusCode: http.StatusNotFound, status: "404 Not Found"},
		{name: "server failure", statusCode: http.StatusBadGateway, status: "502 Bad Gateway"},
		{name: "success without content", statusCode: http.StatusNoContent, status: "204 No Content"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tt.statusCode, Status: tt.status, Body: io.NopCloser(strings.NewReader(`{"a":{}}`))}, nil
			})}

			got, err := fetchURL(t.Context(), client, "https://refs.test/api.json")

			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.status) {
				t.Errorf("expected the error to name status %q, got %v", tt.status, err)
			}
			if got != nil {
				t.Errorf("expected no body, got %q", got)
			}
		})
	}
}

func TestFetchURLReportsTransferFailure(t *testing.T) {
	errConnection := errors.New("connection reset")
	tests := []struct {
		name      string
		transport roundTripperFunc
	}{
		{
			name: "request is not answered",
			transport: func(*http.Request) (*http.Response, error) {
				return nil, errConnection
			},
		},
		{
			name: "body breaks off midway",
			transport: func(*http.Request) (*http.Response, error) {
				body := io.MultiReader(strings.NewReader(`{"a":`), iotest.ErrReader(errConnection))
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fetchURL(t.Context(), &http.Client{Transport: tt.transport}, "https://refs.test/api.json")

			if err == nil {
				t.Fatal("expected an error")
			}
			if !errors.Is(err, errConnection) {
				t.Errorf("expected the error to wrap its cause, got %v", err)
			}
			if got != nil {
				t.Errorf("expected no body, got %q", got)
			}
		})
	}
}
