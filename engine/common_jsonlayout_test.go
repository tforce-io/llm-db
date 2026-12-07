// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"testing"
)

func TestMarshalCompactArrays(t *testing.T) {
	tests := []struct {
		name       string
		input      any
		escapeHTML bool
		want       string
	}{
		{
			name: "keeps scalar arrays on one line",
			input: map[string]map[string][]string{
				"modalities": {"input": {"text", "image"}, "output": {"text"}},
			},
			want: `{
  "modalities": {
    "input": ["text", "image"],
    "output": ["text"]
  }
}
`,
		},
		{
			name:  "opens object arrays on the key line",
			input: json.RawMessage(`{"links":[{"label":"Blog","url":"a"},{"label":"GitHub","url":"b"}],"weights":null}`),
			want: `{
  "links": [{
      "label": "Blog",
      "url": "a"
    }, {
      "label": "GitHub",
      "url": "b"
    }
  ],
  "weights": null
}
`,
		},
		{
			name:  "nests object arrays inside object arrays",
			input: json.RawMessage(`[{"a":[{"b":[1,2.5,true,null]}]}]`),
			want: `[{
    "a": [{
        "b": [1, 2.5, true, null]
      }
    ]
  }
]
`,
		},
		{
			name:  "expands arrays holding arrays",
			input: json.RawMessage(`{"a":[[1,2],[3]]}`),
			want: `{
  "a": [
    [1, 2],
    [3]
  ]
}
`,
		},
		{
			name:  "expands arrays mixing scalars and objects",
			input: json.RawMessage(`{"a":[1,{"b":2}]}`),
			want: `{
  "a": [
    1,
    {
      "b": 2
    }
  ]
}
`,
		},
		{
			name:  "keeps empty containers compact",
			input: json.RawMessage(`{"a":[],"b":{}}`),
			want: `{
  "a": [],
  "b": {}
}
`,
		},
		{
			name:  "copies strings with structural characters verbatim",
			input: json.RawMessage(`{"a\"]":"q\"],{\\","b":["\\\"]",":"]}`),
			want: `{
  "a\"]": "q\"],{\\",
  "b": ["\\\"]", ":"]
}
`,
		},
		// Known limitations, pinned so a layout change to them is deliberate.
		{
			name:  "puts the closing bracket on its own line after an empty object",
			input: json.RawMessage(`{"a":[{}]}`),
			want: `{
  "a": [{}
  ]
}
`,
		},
		{
			name:  "expands object arrays holding a null",
			input: json.RawMessage(`{"a":[{"b":1},null]}`),
			want: `{
  "a": [
    {
      "b": 1
    },
    null
  ]
}
`,
		},
		{
			name:  "never wraps long scalar arrays",
			input: json.RawMessage(`{"ids":["openai/gpt-4.1","openai/gpt-4.1-mini","openai/gpt-4.1-nano","openai/o3","openai/o3-mini","openai/o4-mini"]}`),
			want: `{
  "ids": ["openai/gpt-4.1", "openai/gpt-4.1-mini", "openai/gpt-4.1-nano", "openai/o3", "openai/o3-mini", "openai/o4-mini"]
}
`,
		},
		{
			name:       "escapes HTML characters as encoding/json does",
			input:      map[string]string{"name": "Weights & Biases <W&B>"},
			escapeHTML: true,
			want: `{
  "name": "Weights \u0026 Biases \u003cW\u0026B\u003e"
}
`,
		},
		{
			name:  "keeps HTML characters raw when not escaping, also in raw messages",
			input: map[string]json.RawMessage{"b": json.RawMessage(`{"url":"a?x=1&y=<2>","n":4e-7}`), "a": json.RawMessage(`[1]`)},
			want: `{
  "a": [1],
  "b": {
    "url": "a?x=1&y=<2>",
    "n": 4e-7
  }
}
`,
		},
		{
			name:  "ends a top-level scalar with one newline",
			input: "x",
			want:  "\"x\"\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := marshalCompactArrays(tt.input, "  ", tt.escapeHTML)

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

func TestMarshalCompactArraysRejectsInvalidJSON(t *testing.T) {
	got, err := marshalCompactArrays(json.RawMessage(`{"a":`), "  ", true)

	if err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
	if got != nil {
		t.Errorf("expected no output, got %q", got)
	}
}
