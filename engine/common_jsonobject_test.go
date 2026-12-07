// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"testing"
)

func TestRawObjectRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "keeps member order",
			input: `{"zeta":1,"alpha":2,"mid":3}`,
			want:  `{"zeta":1,"alpha":2,"mid":3}`,
		},
		{
			name:  "keeps values verbatim",
			input: `{"n":1.0,"e":4e-7,"o":{"y":2,"x":[1,2]},"z":null}`,
			want:  `{"n":1.0,"e":4e-7,"o":{"y":2,"x":[1,2]},"z":null}`,
		},
		{
			name:  "keeps duplicate keys",
			input: `{"a":1,"a":2}`,
			want:  `{"a":1,"a":2}`,
		},
		{
			name:  "leaves HTML characters in keys for the outer encoder to escape",
			input: `{"a&b<c>":1}`,
			want:  `{"a&b<c>":1}`,
		},
		{
			name:  "drops whitespace between members",
			input: "{\n  \"a\": 1,\n  \"b\": 2\n}",
			want:  `{"a":1,"b":2}`,
		},
		{
			name:  "writes an empty object",
			input: `{}`,
			want:  `{}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var members rawObject
			if err := json.Unmarshal([]byte(tt.input), &members); err != nil {
				t.Fatalf("unexpected unmarshal error: %v", err)
			}

			got, err := members.MarshalJSON()

			if err != nil {
				t.Fatalf("unexpected marshal error: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
			if !json.Valid(got) {
				t.Errorf("output is not valid JSON: %s", got)
			}
		})
	}
}

func TestRawObjectRejectsNonObject(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "null", input: `null`},
		{name: "array", input: `[1,2]`},
		{name: "string", input: `"x"`},
		{name: "number", input: `1`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var members rawObject

			err := json.Unmarshal([]byte(tt.input), &members)

			if err == nil {
				t.Fatalf("expected an error, got members %v", members)
			}
			if members != nil {
				t.Errorf("expected no members, got %v", members)
			}
		})
	}
}
