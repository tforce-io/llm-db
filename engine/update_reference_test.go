// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"errors"
	"io"
	"net/http"
	"slices"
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

const avisTestURL = "https://refs.test/models"

// Returns a client that answers each offset with its page, and records the requested URLs.
// An offset without a page is answered with 404.
func newAvisClient(pages map[string]string) (*http.Client, *[]string) {
	requestedURLs := &[]string{}
	client := &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		*requestedURLs = append(*requestedURLs, req.URL.String())
		page, exists := pages[req.URL.Query().Get("offset")]
		if !exists {
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(page))}, nil
	})}
	return client, requestedURLs
}

func TestFetchAvisModelsCombinesPagesUntilEmpty(t *testing.T) {
	client, requestedURLs := newAvisClient(map[string]string{
		"0":   `{"data":[{"modelId":"z:tee","name":"Z"},{"modelId":"b","name":"B"}],"success":true}`,
		"100": `{"data":[{"modelId":"a","name":"A"}],"success":true}`,
		"200": `{"data":[],"success":true}`,
	})
	wantURLs := []string{
		avisTestURL + "?limit=100&offset=0",
		avisTestURL + "?limit=100&offset=100",
		avisTestURL + "?limit=100&offset=200",
	}

	got, err := fetchAvisModels(t.Context(), client, avisTestURL)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := `{"z:tee":{"name":"Z"},"b":{"name":"B"},"a":{"name":"A"}}`; string(got) != want {
		t.Errorf("models: got %s, want %s", got, want)
	}
	if !slices.Equal(*requestedURLs, wantURLs) {
		t.Errorf("requests: got %v, want %v", *requestedURLs, wantURLs)
	}
}

func TestFetchAvisModelsRejectsIncompleteCatalog(t *testing.T) {
	tests := []struct {
		name         string
		pages        map[string]string
		wantErr      string
		wantRequests int
	}{
		{
			name:         "later page fails",
			pages:        map[string]string{"0": `{"data":[{"modelId":"a"}]}`},
			wantErr:      "offset 100: unexpected status 404",
			wantRequests: 2,
		},
		{
			name:         "later page has no data",
			pages:        map[string]string{"0": `{"data":[{"modelId":"a"}]}`, "100": `{"success":false}`},
			wantErr:      "offset 100: page has no data",
			wantRequests: 2,
		},
		{
			name:         "model is repeated on a later page",
			pages:        map[string]string{"0": `{"data":[{"modelId":"a"}]}`, "100": `{"data":[{"modelId":"a"}]}`},
			wantErr:      "model a at offset 100 is repeated",
			wantRequests: 2,
		},
		{
			name:         "first page is empty",
			pages:        map[string]string{"0": `{"data":[]}`},
			wantErr:      "catalog has no models",
			wantRequests: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, requestedURLs := newAvisClient(tt.pages)

			got, err := fetchAvisModels(t.Context(), client, avisTestURL)

			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error: got %v, want it to contain %q", err, tt.wantErr)
			}
			if got != nil {
				t.Errorf("expected no models, got %s", got)
			}
			if len(*requestedURLs) != tt.wantRequests {
				t.Errorf("requests: got %d, want %d", len(*requestedURLs), tt.wantRequests)
			}
		})
	}
}

func TestFetchOpenRouterModelsKeysModelsByID(t *testing.T) {
	const catalog = `{"data":[{"id":"z/b:free","name":"B"},{"id":"a/a","name":"A","pricing":{"prompt":"0.0000003"}}],"total_count":2}`
	var requestedURLs []string
	client := &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		requestedURLs = append(requestedURLs, req.URL.String())
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(catalog))}, nil
	})}
	wantURLs := []string{"https://refs.test/models?output_modalities=all"}

	got, err := fetchOpenRouterModels(t.Context(), client, "https://refs.test/models?output_modalities=all")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := `{"z/b:free":{"name":"B"},"a/a":{"name":"A","pricing":{"prompt":"0.0000003"}}}`; string(got) != want {
		t.Errorf("models: got %s, want %s", got, want)
	}
	if !slices.Equal(requestedURLs, wantURLs) {
		t.Errorf("requests: got %v, want %v", requestedURLs, wantURLs)
	}
}

func TestFetchOpenRouterModelsRejectsUnusableCatalog(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		status     string
		body       string
		wantErr    string
	}{
		{name: "request fails", statusCode: http.StatusTooManyRequests, status: "429 Too Many Requests", body: `{"data":[{"id":"a"}]}`, wantErr: "unexpected status 429"},
		{name: "catalog has no data", statusCode: http.StatusOK, body: `{"error":{"code":500}}`, wantErr: "page has no data"},
		{name: "catalog is empty", statusCode: http.StatusOK, body: `{"data":[]}`, wantErr: "catalog has no models"},
		{name: "model has no ID", statusCode: http.StatusOK, body: `{"data":[{"modelId":"a"}]}`, wantErr: "model 0: missing id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tt.statusCode, Status: tt.status, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
			})}

			got, err := fetchOpenRouterModels(t.Context(), client, "https://refs.test/models")

			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error: got %v, want it to contain %q", err, tt.wantErr)
			}
			if got != nil {
				t.Errorf("expected no models, got %s", got)
			}
		})
	}
}

func TestParseModelPageKeepsFieldsVerbatim(t *testing.T) {
	const page = `{"data":[{"name":"R&D","modelId":"m","unknown":{"z":1.0,"a":4e-7}}]}`

	got, err := parseModelPage([]byte(page), "modelId")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("models: got %d, want 1", len(got))
	}
	if got[0].key != "m" {
		t.Errorf("key: got %q, want %q", got[0].key, "m")
	}
	if want := `{"name":"R&D","unknown":{"z":1.0,"a":4e-7}}`; string(got[0].value) != want {
		t.Errorf("value: got %s, want %s", got[0].value, want)
	}
}

func TestParseModelPageRejectsInvalidShapes(t *testing.T) {
	tests := []struct {
		name    string
		page    string
		wantErr string
	}{
		{name: "page is not JSON", page: `<html>`, wantErr: "failed to parse page"},
		{name: "data is null", page: `{"data":null}`, wantErr: "page has no data"},
		{name: "data is not an array", page: `{"data":{}}`, wantErr: "failed to parse page"},
		{name: "model is not an object", page: `{"data":["a"]}`, wantErr: "model 0"},
		{name: "model ID is missing", page: `{"data":[{"modelId":"a"},{"name":"B"}]}`, wantErr: "model 1: missing modelId"},
		{name: "model ID is empty", page: `{"data":[{"modelId":""}]}`, wantErr: "empty modelId"},
		{name: "model ID is not a string", page: `{"data":[{"modelId":7}]}`, wantErr: "failed to parse modelId"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseModelPage([]byte(tt.page), "modelId")

			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error: got %v, want it to contain %q", err, tt.wantErr)
			}
			if got != nil {
				t.Errorf("expected no models, got %v", got)
			}
		})
	}
}
