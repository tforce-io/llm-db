// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFormatRefs(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		escapeHTML   bool
		rewriteEntry entryRewriter
		wantCount    int
		want         string
	}{
		{
			name:         "sorts models of each provider by ID when rewriting with sortProviderModels",
			input:        `{"z":{"id":"z","models":{"gpt-5":{"id":"gpt-5"},"MiniMax-M2":{"id":"MiniMax-M2"},"glm-5":{"id":"glm-5","cost":{"input":1.0}}},"name":"Z"},"a":{"id":"a","models":{}}}`,
			rewriteEntry: sortProviderModels,
			wantCount:    2,
			want: `{
  "a": {
    "id": "a",
    "models": {}
  },
  "z": {
    "id": "z",
    "models": {
      "MiniMax-M2": {
        "id": "MiniMax-M2"
      },
      "glm-5": {
        "id": "glm-5",
        "cost": {
          "input": 1.0
        }
      },
      "gpt-5": {
        "id": "gpt-5"
      }
    },
    "name": "Z"
  }
}
`,
		},
		{
			name:      "keeps fields unknown to any schema and injects none",
			input:     `{"m":{"id":"m","experimental_flag":true,"limit":{"context":8192}}}`,
			wantCount: 1,
			want: `{
  "m": {
    "id": "m",
    "experimental_flag": true,
    "limit": {
      "context": 8192
    }
  }
}
`,
		},
		{
			name:      "sorts top-level keys but keeps nested field order",
			input:     `{"b":{"zeta":1,"alpha":2},"a":{"models":{"y":{},"x":{}}}}`,
			wantCount: 2,
			want: `{
  "a": {
    "models": {
      "y": {},
      "x": {}
    }
  },
  "b": {
    "zeta": 1,
    "alpha": 2
  }
}
`,
		},
		{
			name:      "keeps number literals verbatim",
			input:     `{"m":{"cost":{"input":1.0,"output":3.50,"cache_read":4e-7,"context":1E6}}}`,
			wantCount: 1,
			want: `{
  "m": {
    "cost": {
      "input": 1.0,
      "output": 3.50,
      "cache_read": 4e-7,
      "context": 1E6
    }
  }
}
`,
		},
		{
			name:       "escapes HTML characters inside entries when asked",
			input:      `{"p":{"name":"Weights & Biases","doc":"a?x=1\u0026y=2"}}`,
			escapeHTML: true,
			wantCount:  1,
			want: `{
  "p": {
    "name": "Weights \u0026 Biases",
    "doc": "a?x=1\u0026y=2"
  }
}
`,
		},
		{
			name:      "keeps HTML characters and existing escapes as written when not escaping",
			input:     `{"p":{"name":"Weights & Biases","doc":"a?x=1\u0026y=2"}}`,
			wantCount: 1,
			want: `{
  "p": {
    "name": "Weights & Biases",
    "doc": "a?x=1\u0026y=2"
  }
}
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, count, err := formatRefs([]byte(tt.input), tt.escapeHTML, tt.rewriteEntry)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if count != tt.wantCount {
				t.Errorf("count: got %d, want %d", count, tt.wantCount)
			}
			if string(got) != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			if !json.Valid(got) {
				t.Errorf("output is not valid JSON:\n%s", got)
			}
		})
	}
}

func TestFormatRefsRejectsNonObject(t *testing.T) {
	got, count, err := formatRefs([]byte(`[{"id":"m"}]`), false, nil)

	if err == nil {
		t.Fatal("expected an error for a top-level array")
	}
	if count != 0 {
		t.Errorf("expected no entries, got %d", count)
	}
	if got != nil {
		t.Errorf("expected no output, got %q", got)
	}
}

func TestFormatRefsReportsRewriteFailure(t *testing.T) {
	got, count, err := formatRefs([]byte(`{"broken":{"models":[]}}`), true, sortProviderModels)

	if err == nil {
		t.Fatal("expected an error for models that are not an object")
	}
	if !strings.Contains(err.Error(), "broken") {
		t.Errorf("expected the error to name the entry, got %v", err)
	}
	if count != 0 {
		t.Errorf("expected no entries, got %d", count)
	}
	if got != nil {
		t.Errorf("expected no output, got %q", got)
	}
}

func TestSortProviderModels(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "sorts models in byte order and keeps provider member order",
			input: `{"name":"P","models":{"b":{"id":"b"},"a":{"id":"a"},"B":{"id":"B"}},"id":"p"}`,
			want:  `{"name":"P","models":{"B":{"id":"B"},"a":{"id":"a"},"b":{"id":"b"}},"id":"p"}`,
		},
		{
			name:  "keeps model fields, field order, and number literals verbatim",
			input: `{"models":{"y":{"zeta":1.50,"alpha":4e-7,"extra":null},"x":{"cost":{"input":3.0}}}}`,
			want:  `{"models":{"x":{"cost":{"input":3.0}},"y":{"zeta":1.50,"alpha":4e-7,"extra":null}}}`,
		},
		{
			name:  "leaves a provider without models unchanged",
			input: `{"npm":"@ai-sdk/x","id":"x","env":["X_KEY"]}`,
			want:  `{"npm":"@ai-sdk/x","id":"x","env":["X_KEY"]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sortProviderModels(json.RawMessage(tt.input))

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			if !json.Valid(got) {
				t.Errorf("output is not valid JSON:\n%s", got)
			}
		})
	}
}

func TestSortProviderModelsRejectsInvalidShapes(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "provider is an array", input: `[{"models":{}}]`},
		{name: "models is null", input: `{"models":null}`},
		{name: "models is an array", input: `{"models":[{"id":"m"}]}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sortProviderModels(json.RawMessage(tt.input))

			if err == nil {
				t.Fatal("expected an error")
			}
			if got != nil {
				t.Errorf("expected no output, got %q", got)
			}
		})
	}
}
