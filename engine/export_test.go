// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/tforceaio/llm-db/common"
	"github.com/tforceaio/llm-db/schema/llmdb"
	"github.com/tforceaio/llm-db/schema/opencode"
	v2 "github.com/tforceaio/llm-db/schema/opencode/v2"
)

func TestBuildBifrostModelsMode(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-embed": {
				Capabilities: []string{llmdb.CapabilityEmbedding},
				Deployments:  map[string]llmdb.Deployment{"localai": {ID: "m-embed"}},
			},
			"m-imggen": {
				Capabilities: []string{llmdb.CapabilityImageGeneration},
				Deployments:  map[string]llmdb.Deployment{"localai": {ID: "m-imggen"}},
			},
			"m-imgedit": {
				Capabilities: []string{llmdb.CapabilityImageEdit},
				Deployments:  map[string]llmdb.Deployment{"localai": {ID: "m-imgedit"}},
			},
			"m-chat": {
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments:  map[string]llmdb.Deployment{"localai": {ID: "m-chat"}},
			},
			"m-multi": {
				Capabilities: []string{llmdb.CapabilityImageEdit, llmdb.CapabilityImageGeneration},
				Deployments:  map[string]llmdb.Deployment{"localai": {ID: "m-multi"}},
			},
		},
	}

	result := m.buildBifrostModels(models)

	cases := map[string]string{
		"m-embed":   "embedding",
		"m-imggen":  "image_generation",
		"m-imgedit": "image_edit",
		"m-chat":    "chat",
		"m-multi":   "image_generation",
	}

	for key, expected := range cases {
		bModel, ok := result[key]
		if !ok {
			t.Fatalf("expected model %q in result", key)
		}
		if bModel.Mode != expected {
			t.Errorf("%s: expected mode %q, got %q", key, expected, bModel.Mode)
		}
	}
}

func TestBuildBifrostModelsVariantKeys(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"glm-4.7-flash-30b-a3b": {
				Name:         "GLM 4.7 Flash 30B A3B",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"opencode-go": {ID: "glm-4-7-flash"},
					"localai": {
						Variants: []*llmdb.Deployment{
							{ID: "glm-4.7-flash-30b-a3b-fp8"},
							{ID: "glm-4.7-flash-30b-a3b-q4"},
						},
					},
				},
			},
			"some-model": {
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"groq": {
						Variants: []*llmdb.Deployment{
							{ID: "some-model-free"},
							{ID: ""},
						},
					},
				},
			},
		},
	}

	result := m.buildBifrostModels(models)

	expected := map[string]string{
		"opencode-go/glm-4-7-flash": "opencode-go",
		"glm-4.7-flash-30b-a3b-fp8": "localai",
		"glm-4.7-flash-30b-a3b-q4":  "localai",
		"groq/some-model-free":      "groq",
	}
	for key, provider := range expected {
		bModel, ok := result[key]
		if !ok {
			t.Fatalf("expected model %q in result", key)
		}
		if bModel.Provider != provider {
			t.Errorf("%s: expected provider %q, got %q", key, provider, bModel.Provider)
		}
	}
	if len(result) != len(expected) {
		t.Errorf("expected %d exported models, got %d", len(expected), len(result))
	}

	for key := range result {
		if key == "" || key[len(key)-1] == '/' {
			t.Errorf("unexpected malformed export key %q", key)
		}
	}
}

func TestBuildBifrostModelsCapabilityOverride(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-chat": {
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"localai": {
						Variants: []*llmdb.Deployment{
							{ID: "m-embed-v", Capabilities: []string{llmdb.CapabilityEmbedding}},
						},
					},
				},
			},
		},
	}

	result := m.buildBifrostModels(models)

	bModel, ok := result["m-embed-v"]
	if !ok {
		t.Fatalf("expected model %q in result", "m-embed-v")
	}
	if bModel.Mode != "embedding" {
		t.Errorf("expected mode %q from deployment capabilities, got %q", "embedding", bModel.Mode)
	}
	if bModel.SupportsReasoning != nil {
		t.Errorf("expected model-level reasoning flag overridden away, got %v", *bModel.SupportsReasoning)
	}
}

func TestBuildBifrostModelsCollision(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-a": {
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments:  map[string]llmdb.Deployment{"opencode-go": {ID: "same-id"}},
			},
			"m-b": {
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments:  map[string]llmdb.Deployment{"opencode-go": {ID: "same-id"}},
			},
		},
	}

	result := m.buildBifrostModels(models)

	if len(result) != 1 {
		t.Errorf("expected 1 exported model after collision drop, got %d", len(result))
	}
	if _, ok := result["opencode-go/same-id"]; !ok {
		t.Errorf("expected surviving export key opencode-go/same-id")
	}
}

func TestBuildOpenCodeConfigChatOnly(t *testing.T) {
	m := &ExportModule{}

	buildModel := func(capabilities []string) llmdb.Model {
		return llmdb.Model{
			Name:         "Model",
			Capabilities: capabilities,
			Deployments: map[string]llmdb.Deployment{
				"localai":    {ID: "id"},
				"openrouter": {ID: "id"},
			},
		}
	}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-chat":    buildModel([]string{llmdb.CapabilityReasoning}),
			"m-embed":   buildModel([]string{llmdb.CapabilityEmbedding}),
			"m-imggen":  buildModel([]string{llmdb.CapabilityImageGeneration}),
			"m-imgedit": buildModel([]string{llmdb.CapabilityImageEdit}),
		},
	}

	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"localai": {Name: "LocalAI"},
		"bifrost": {Name: "Bifrost"},
	}}

	cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", nil)

	expected := map[string][]string{
		"localai": {"id"},
		"bifrost": {"openrouter/id"},
	}
	excluded := []string{"m-embed", "m-imggen", "m-imgedit"}

	for providerKey, keys := range expected {
		provider, ok := cfg.Providers[providerKey]
		if !ok {
			t.Fatalf("expected provider %q in config", providerKey)
		}

		for _, key := range keys {
			if _, ok := provider.Models[key]; !ok {
				t.Errorf("%s: expected chat model %q to be included", providerKey, key)
			}
		}

		for _, name := range excluded {
			if _, ok := provider.Models[name]; ok {
				t.Errorf("%s: expected non-chat model %q to be excluded", providerKey, name)
			}
		}
	}
}

func TestBuildOpenCodeConfigVariantNaming(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"glm-4.7-flash-30b-a3b": {
				Name:         "GLM 4.7 Flash 30B A3B",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"opencode-go": {ID: "glm-4-7-flash"},
					"localai": {
						Variants: []*llmdb.Deployment{
							{ID: "glm-fp8", Name: "fp8"},
							{ID: "glm-q4"},
						},
					},
				},
			},
		},
	}

	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"bifrost":     {Name: "Bifrost"},
		"localai":     {Name: "LocalAI"},
		"opencode-go": {Name: "OpenCode Go"},
	}}

	cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", nil)

	bifrostModel, ok := cfg.Providers["bifrost"].Models["opencode-go/glm-4-7-flash"]
	if !ok {
		t.Fatalf("expected bifrost model opencode-go/glm-4-7-flash")
	}
	if bifrostModel.Name != "GLM 4.7 Flash 30B A3B (OpenCode Go)" {
		t.Errorf("main deployment name: want %q, got %q", "GLM 4.7 Flash 30B A3B (OpenCode Go)", bifrostModel.Name)
	}

	fp8Model, ok := cfg.Providers["localai"].Models["glm-fp8"]
	if !ok {
		t.Fatalf("expected localai model glm-fp8")
	}
	if fp8Model.Name != "GLM 4.7 Flash 30B A3B [fp8]" {
		t.Errorf("variant deployment.Name: want %q, got %q", "GLM 4.7 Flash 30B A3B [fp8]", fp8Model.Name)
	}

	q4Model, ok := cfg.Providers["localai"].Models["glm-q4"]
	if !ok {
		t.Fatalf("expected localai model glm-q4")
	}
	if q4Model.Name != "GLM 4.7 Flash 30B A3B" {
		t.Errorf("variant without Name: want %q, got %q", "GLM 4.7 Flash 30B A3B", q4Model.Name)
	}
}

func TestResolveCostWithFactor(t *testing.T) {
	m := &ExportModule{}

	f15 := common.Float64(1.5)
	f25 := common.Float64(2.5)
	f0 := common.Float64(0)

	base := llmdb.ModelCost{
		TextInput:  common.Float64Ptr(0.070),
		TextOutput: common.Float64Ptr(0.400),
		CacheRead:  common.Float64Ptr(0.070),
	}

	cases := []struct {
		name       string
		override   *llmdb.ModelCost
		wantInput  *common.Float64
		wantOutput *common.Float64
		wantCache  *common.Float64
	}{
		{
			name:       "nil override keeps base",
			wantInput:  fp(0.070),
			wantOutput: fp(0.400),
			wantCache:  fp(0.070),
		},
		{
			name:       "override without factor replaces base",
			override:   &llmdb.ModelCost{TextInput: common.Float64Ptr(9.0)},
			wantInput:  fp(9.0),
			wantOutput: nil,
			wantCache:  nil,
		},
		{
			name:       "factor scales base",
			override:   &llmdb.ModelCost{Factor: &f15},
			wantInput:  fp(common.Float64(float64(*base.TextInput) * float64(f15))),
			wantOutput: fp(common.Float64(float64(*base.TextOutput) * float64(f15))),
			wantCache:  fp(common.Float64(float64(*base.CacheRead) * float64(f15))),
		},
		{
			name:       "factor wins over explicit fields",
			override:   &llmdb.ModelCost{Factor: &f25, TextInput: common.Float64Ptr(9.0)},
			wantInput:  fp(common.Float64(float64(*base.TextInput) * float64(f25))),
			wantOutput: fp(common.Float64(float64(*base.TextOutput) * float64(f25))),
			wantCache:  fp(common.Float64(float64(*base.CacheRead) * float64(f25))),
		},
		{
			name:       "zero factor zeroes present fields",
			override:   &llmdb.ModelCost{Factor: &f0},
			wantInput:  fp(0),
			wantOutput: fp(0),
			wantCache:  fp(0),
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cost := m.resolveCost(base, c.override)
			assertCostField(t, "input", cost.TextInput, c.wantInput)
			assertCostField(t, "output", cost.TextOutput, c.wantOutput)
			assertCostField(t, "cache_read", cost.CacheRead, c.wantCache)
		})
	}
}

func TestResolveBifrostMode(t *testing.T) {
	cases := []struct {
		name         string
		capabilities []string
		expected     string
	}{
		{name: "empty", capabilities: nil, expected: "chat"},
		{name: "chat", capabilities: []string{llmdb.CapabilityReasoning}, expected: "chat"},
		{name: "embedding", capabilities: []string{llmdb.CapabilityEmbedding}, expected: "embedding"},
		{name: "image_generation", capabilities: []string{llmdb.CapabilityImageGeneration}, expected: "image_generation"},
		{name: "image_edit", capabilities: []string{llmdb.CapabilityImageEdit}, expected: "image_edit"},
		{name: "precedence image_generation over image_edit", capabilities: []string{llmdb.CapabilityImageEdit, llmdb.CapabilityImageGeneration}, expected: "image_generation"},
		{name: "precedence embedding over image", capabilities: []string{llmdb.CapabilityImageGeneration, llmdb.CapabilityEmbedding}, expected: "embedding"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := modelMode(c.capabilities); got != c.expected {
				t.Errorf("expected mode %q, got %q", c.expected, got)
			}
		})
	}
}

func fp(f common.Float64) *common.Float64 {
	return &f
}

func assertCostField(t *testing.T, label string, got, want *common.Float64) {
	t.Helper()

	switch {
	case want == nil && got != nil:
		t.Errorf("%s: want <nil>, got %v", label, float64(*got))
	case want != nil && got == nil:
		t.Errorf("%s: want %v, got <nil>", label, float64(*want))
	case want != nil && float64(*got) != float64(*want):
		t.Errorf("%s: want %v, got %v", label, float64(*want), float64(*got))
	}
}

func TestBuildOpenCodeV2ConfigChatOnly(t *testing.T) {
	m := &ExportModule{}

	buildModel := func(capabilities []string) llmdb.Model {
		return llmdb.Model{
			Name:         "Model",
			Capabilities: capabilities,
			Deployments: map[string]llmdb.Deployment{
				"localai":    {ID: "id"},
				"openrouter": {ID: "id"},
			},
		}
	}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-chat":    buildModel([]string{llmdb.CapabilityReasoning}),
			"m-embed":   buildModel([]string{llmdb.CapabilityEmbedding}),
			"m-imggen":  buildModel([]string{llmdb.CapabilityImageGeneration}),
			"m-imgedit": buildModel([]string{llmdb.CapabilityImageEdit}),
		},
	}

	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"localai": {Name: "LocalAI"},
		"bifrost": {Name: "Bifrost"},
	}}

	cfg := m.buildOpenCodeV2Config(models, providers, "", "", "", "", nil)

	expected := map[string][]string{
		"localai": {"id"},
		"bifrost": {"openrouter/id"},
	}
	excluded := []string{"m-embed", "m-imggen", "m-imgedit"}

	for providerKey, keys := range expected {
		provider, ok := cfg.Providers[providerKey]
		if !ok {
			t.Fatalf("expected provider %q in config", providerKey)
		}

		for _, key := range keys {
			if _, ok := provider.Models[key]; !ok {
				t.Errorf("%s: expected chat model %q to be included", providerKey, key)
			}
		}

		for _, name := range excluded {
			if _, ok := provider.Models[name]; ok {
				t.Errorf("%s: expected non-chat model %q to be excluded", providerKey, name)
			}
		}
	}
}

func TestBuildOpenCodeV2ConfigVariantNaming(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"glm-4.7-flash-30b-a3b": {
				Name:         "GLM 4.7 Flash 30B A3B",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"opencode-go": {ID: "glm-4-7-flash"},
					"localai": {
						Variants: []*llmdb.Deployment{
							{ID: "glm-fp8", Name: "fp8"},
							{ID: "glm-q4"},
						},
					},
				},
			},
		},
	}

	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"bifrost":     {Name: "Bifrost"},
		"localai":     {Name: "LocalAI"},
		"opencode-go": {Name: "OpenCode Go"},
	}}

	cfg := m.buildOpenCodeV2Config(models, providers, "", "", "", "", nil)

	bifrostModel, ok := cfg.Providers["bifrost"].Models["opencode-go/glm-4-7-flash"]
	if !ok {
		t.Fatalf("expected bifrost model opencode-go/glm-4-7-flash")
	}
	if bifrostModel.Name != "GLM 4.7 Flash 30B A3B (OpenCode Go)" {
		t.Errorf("main deployment name: want %q, got %q", "GLM 4.7 Flash 30B A3B (OpenCode Go)", bifrostModel.Name)
	}

	fp8Model, ok := cfg.Providers["localai"].Models["glm-fp8"]
	if !ok {
		t.Fatalf("expected localai model glm-fp8")
	}
	if fp8Model.Name != "GLM 4.7 Flash 30B A3B [fp8]" {
		t.Errorf("variant deployment.Name: want %q, got %q", "GLM 4.7 Flash 30B A3B [fp8]", fp8Model.Name)
	}

	q4Model, ok := cfg.Providers["localai"].Models["glm-q4"]
	if !ok {
		t.Fatalf("expected localai model glm-q4")
	}
	if q4Model.Name != "GLM 4.7 Flash 30B A3B" {
		t.Errorf("variant without Name: want %q, got %q", "GLM 4.7 Flash 30B A3B", q4Model.Name)
	}
}

func TestBuildOpenCodeV2ModelFieldMapping(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"glm-4.7-flash-30b-a3b": {
				Name: "GLM 4.7 Flash 30B A3B",
				Capabilities: []string{
					llmdb.CapabilityReasoning,
					llmdb.CapabilityTemperature,
					llmdb.CapabilityTools,
				},
				Cost: llmdb.ModelCost{
					TextInput:  common.Float64Ptr(0.070),
					TextOutput: common.Float64Ptr(0.400),
					CacheRead:  common.Float64Ptr(0.0175),
				},
				Limit: llmdb.ModelLimit{Context: common.IntPtr(98304), Output: common.IntPtr(16384)},
				Modalities: llmdb.ModelModalities{
					Input:  []string{llmdb.ModalityText, llmdb.ModalityImage},
					Output: []string{llmdb.ModalityText},
				},
				Deployments: map[string]llmdb.Deployment{
					"localai": {ID: "glm-4-7-flash"},
				},
			},
		},
	}

	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"localai": {Name: "LocalAI"},
	}}

	cfg := m.buildOpenCodeV2Config(models, providers, "", "", "", "", nil)

	mc, ok := cfg.Providers["localai"].Models["glm-4-7-flash"]
	if !ok {
		t.Fatalf("expected localai model glm-4-7-flash")
	}

	if mc.ModelID != "glm-4-7-flash" {
		t.Errorf("expected modelID 'glm-4-7-flash', got '%s'", mc.ModelID)
	}
	if mc.Name != "GLM 4.7 Flash 30B A3B" {
		t.Errorf("expected name 'GLM 4.7 Flash 30B A3B', got '%s'", mc.Name)
	}

	caps := mc.Capabilities
	if caps == nil {
		t.Fatalf("expected capabilities on v2 model")
	}
	if caps.Reasoning == nil || !caps.Reasoning.Supported {
		t.Errorf("expected reasoning supported, got %+v", caps.Reasoning)
	}
	if caps.Tools == nil || !*caps.Tools {
		t.Errorf("expected tools supported, got %+v", caps.Tools)
	}
	if caps.Temperature == nil || !*caps.Temperature {
		t.Errorf("expected temperature supported, got %+v", caps.Temperature)
	}
	if len(caps.Input) != 2 || caps.Input[0] != llmdb.ModalityText || caps.Input[1] != llmdb.ModalityImage {
		t.Errorf("expected input [text image], got %v", caps.Input)
	}
	if len(caps.Output) != 1 || caps.Output[0] != llmdb.ModalityText {
		t.Errorf("expected output [text], got %v", caps.Output)
	}

	if mc.Cost == nil || len(mc.Cost) != 1 || mc.Cost[0].Input == nil || float64(*mc.Cost[0].Input) != 0.070 || mc.Cost[0].Output == nil || float64(*mc.Cost[0].Output) != 0.400 {
		t.Errorf("expected cost input 0.070 output 0.400, got %+v", mc.Cost)
	}
	if mc.Cost[0].Cache == nil || mc.Cost[0].Cache.Read == nil || float64(*mc.Cost[0].Cache.Read) != 0.0175 {
		t.Errorf("expected cache read cost 0.0175, got %+v", mc.Cost[0].Cache)
	}
	if mc.Limit == nil || mc.Limit.Context == nil || *mc.Limit.Context != 98304 || mc.Limit.Output == nil || *mc.Limit.Output != 16384 {
		t.Errorf("expected limit context 98304 output 16384, got %+v", mc.Limit)
	}
}

func TestBuildOpenCodeV2ConfigProviderSettings(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"glm-4.7-flash-30b-a3b": {
				Name:        "GLM 4.7 Flash 30B A3B",
				Deployments: map[string]llmdb.Deployment{"localai": {ID: "glm-4-7-flash"}},
			},
		},
	}

	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"localai": {Name: "LocalAI", NPM: "@ai-sdk/openai-compatible", URI: "http://localhost:9999/v1"},
	}}

	cases := []struct {
		name        string
		localaiURL  string
		localaiKey  string
		wantBaseURL string
		wantApiKey  string
	}{
		{
			name:        "provider URI used when no override",
			localaiURL:  "",
			localaiKey:  "",
			wantBaseURL: "http://localhost:9999/v1",
			wantApiKey:  "",
		},
		{
			name:        "override URL and API key replace provider URI",
			localaiURL:  "http://override:8080/v1",
			localaiKey:  "sk-key",
			wantBaseURL: "http://override:8080/v1",
			wantApiKey:  "sk-key",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			cfg := m.buildOpenCodeV2Config(models, providers, tt.localaiURL, tt.localaiKey, "", "", nil)

			localProvider := cfg.Providers["localai"]
			if localProvider.Package != "@ai-sdk/openai-compatible" {
				t.Errorf("expected package '@ai-sdk/openai-compatible', got '%s'", localProvider.Package)
			}
			if localProvider.Settings == nil {
				t.Fatalf("expected settings on localai provider")
			}
			if localProvider.Settings["baseURL"] != tt.wantBaseURL {
				t.Errorf("expected settings baseURL %q, got %v", tt.wantBaseURL, localProvider.Settings["baseURL"])
			}
			if tt.wantApiKey != "" && localProvider.Settings["apiKey"] != tt.wantApiKey {
				t.Errorf("expected settings apiKey %q, got %v", tt.wantApiKey, localProvider.Settings["apiKey"])
			}
		})
	}
}

// Return models and providers covering localai, avis and groq deployments.
func filterTestModels() (*llmdb.Models, *llmdb.Providers) {
	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-a": {
				Name:         "Model A",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"localai": {ID: "a-local"},
					"avis":    {ID: "a-avis"},
				},
			},
			"m-b": {
				Name:         "Model B",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"localai": {ID: "b-local"},
					"groq":    {ID: "b-groq"},
				},
			},
			"m-c": {
				Name:         "Model C",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"avis": {ID: "c-avis"},
					"groq": {ID: "c-groq"},
				},
			},
		},
	}
	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"localai": {Name: "LocalAI"},
		"bifrost": {Name: "Bifrost"},
		"avis":    {Name: "Avis"},
		"groq":    {Name: "Groq"},
	}}
	return models, providers
}

func assertV1ModelPresent(t *testing.T, cfg *opencode.RootConfig, providerKey, modelKey string) {
	t.Helper()
	provider, ok := cfg.Providers[providerKey]
	if !ok {
		t.Fatalf("expected provider %q in config", providerKey)
	}
	if _, ok := provider.Models[modelKey]; !ok {
		t.Errorf("expected %s model %q to be present", providerKey, modelKey)
	}
}

func assertV1ModelAbsent(t *testing.T, cfg *opencode.RootConfig, providerKey, modelKey string) {
	t.Helper()
	provider, ok := cfg.Providers[providerKey]
	if !ok {
		return
	}
	if _, ok := provider.Models[modelKey]; ok {
		t.Errorf("expected %s model %q to be absent", providerKey, modelKey)
	}
}

func assertV2ModelPresent(t *testing.T, cfg *v2.RootConfig, providerKey, modelKey string) {
	t.Helper()
	provider, ok := cfg.Providers[providerKey]
	if !ok {
		t.Fatalf("expected provider %q in config", providerKey)
	}
	if _, ok := provider.Models[modelKey]; !ok {
		t.Errorf("expected %s model %q to be present", providerKey, modelKey)
	}
}

func assertV2ModelAbsent(t *testing.T, cfg *v2.RootConfig, providerKey, modelKey string) {
	t.Helper()
	provider, ok := cfg.Providers[providerKey]
	if !ok {
		return
	}
	if _, ok := provider.Models[modelKey]; ok {
		t.Errorf("expected %s model %q to be absent", providerKey, modelKey)
	}
}

func TestBuildOpenCodeConfigProviderAllowlist(t *testing.T) {
	m := &ExportModule{}

	cases := []struct {
		name          string
		filter        *opencodeFilter
		wantPresent   [][2]string
		wantAbsent    [][2]string
		wantNoBifrost bool
		wantNoLocalai bool
	}{
		{
			name:          "localai only",
			filter:        newOpenCodeFilter("localai", "", "", ""),
			wantPresent:   [][2]string{{"localai", "a-local"}, {"localai", "b-local"}},
			wantAbsent:    [][2]string{{"bifrost", "avis/a-avis"}, {"bifrost", "groq/b-groq"}},
			wantNoBifrost: true,
		},
		{
			name:          "groq only",
			filter:        newOpenCodeFilter("groq", "", "", ""),
			wantPresent:   [][2]string{{"bifrost", "groq/b-groq"}, {"bifrost", "groq/c-groq"}},
			wantAbsent:    [][2]string{{"localai", "a-local"}, {"bifrost", "avis/a-avis"}},
			wantNoLocalai: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			models, providers := filterTestModels()
			cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", tt.filter)

			for _, pair := range tt.wantPresent {
				assertV1ModelPresent(t, cfg, pair[0], pair[1])
			}
			for _, pair := range tt.wantAbsent {
				assertV1ModelAbsent(t, cfg, pair[0], pair[1])
			}
			if tt.wantNoBifrost {
				if _, ok := cfg.Providers["bifrost"]; ok {
					t.Errorf("expected bifrost provider to be omitted")
				}
			}
			if tt.wantNoLocalai {
				if _, ok := cfg.Providers["localai"]; ok {
					t.Errorf("expected localai provider to be omitted")
				}
			}
		})
	}
}

func TestBuildOpenCodeConfigProviderExcludeWins(t *testing.T) {
	m := &ExportModule{}

	models, providers := filterTestModels()
	cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", newOpenCodeFilter("localai,avis,groq", "avis", "", ""))

	assertV1ModelAbsent(t, cfg, "bifrost", "avis/a-avis")
	assertV1ModelAbsent(t, cfg, "bifrost", "avis/c-avis")
	assertV1ModelPresent(t, cfg, "localai", "a-local")
	assertV1ModelPresent(t, cfg, "bifrost", "groq/b-groq")

	models, providers = filterTestModels()
	cfg = m.buildOpenCodeConfig(models, providers, "", "", "", "", newOpenCodeFilter("avis", "avis", "", ""))
	if len(cfg.Providers) != 0 {
		t.Errorf("expected no providers when the only included provider is excluded, got %d", len(cfg.Providers))
	}
}

func TestBuildOpenCodeConfigModelAllowlist(t *testing.T) {
	m := &ExportModule{}

	models, providers := filterTestModels()
	cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", newOpenCodeFilter("", "", "m-a", ""))

	assertV1ModelPresent(t, cfg, "localai", "a-local")
	assertV1ModelPresent(t, cfg, "bifrost", "avis/a-avis")
	assertV1ModelAbsent(t, cfg, "localai", "b-local")
	assertV1ModelAbsent(t, cfg, "bifrost", "groq/b-groq")
	assertV1ModelAbsent(t, cfg, "bifrost", "groq/c-groq")
}

func TestBuildOpenCodeConfigModelExcludeWins(t *testing.T) {
	m := &ExportModule{}

	models, providers := filterTestModels()
	cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", newOpenCodeFilter("", "", "m-a,m-b", "m-b"))

	assertV1ModelPresent(t, cfg, "localai", "a-local")
	assertV1ModelAbsent(t, cfg, "localai", "b-local")
	assertV1ModelAbsent(t, cfg, "bifrost", "groq/b-groq")
	assertV1ModelAbsent(t, cfg, "bifrost", "groq/c-groq")
}

func TestBuildOpenCodeConfigModelFilterAppliesToVariants(t *testing.T) {
	m := &ExportModule{}

	models := &llmdb.Models{
		Models: map[string]llmdb.Model{
			"m-variant": {
				Name:         "Variant Model",
				Capabilities: []string{llmdb.CapabilityReasoning},
				Deployments: map[string]llmdb.Deployment{
					"localai": {
						Variants: []*llmdb.Deployment{
							{ID: "variant-q4"},
						},
					},
				},
			},
		},
	}
	providers := &llmdb.Providers{Providers: map[string]llmdb.Provider{
		"localai": {Name: "LocalAI"},
	}}

	cfg := m.buildOpenCodeConfig(models, providers, "", "", "", "", newOpenCodeFilter("", "", "", "m-variant"))
	assertV1ModelAbsent(t, cfg, "localai", "variant-q4")

	cfg = m.buildOpenCodeConfig(models, providers, "", "", "", "", newOpenCodeFilter("", "", "m-variant", ""))
	assertV1ModelPresent(t, cfg, "localai", "variant-q4")
}

func TestBuildOpenCodeV2ConfigProviderAllowlist(t *testing.T) {
	m := &ExportModule{}

	models, providers := filterTestModels()
	cfg := m.buildOpenCodeV2Config(models, providers, "", "", "", "", newOpenCodeFilter("groq", "", "", ""))

	assertV2ModelPresent(t, cfg, "bifrost", "groq/b-groq")
	assertV2ModelPresent(t, cfg, "bifrost", "groq/c-groq")
	assertV2ModelAbsent(t, cfg, "bifrost", "avis/a-avis")
	if _, ok := cfg.Providers["localai"]; ok {
		t.Errorf("expected localai provider to be omitted")
	}
}

func TestBuildOpenCodeV2ConfigModelExcludeWins(t *testing.T) {
	m := &ExportModule{}

	models, providers := filterTestModels()
	cfg := m.buildOpenCodeV2Config(models, providers, "", "", "", "", newOpenCodeFilter("", "", "m-a,m-b", "m-b"))

	assertV2ModelPresent(t, cfg, "localai", "a-local")
	assertV2ModelAbsent(t, cfg, "localai", "b-local")
	assertV2ModelAbsent(t, cfg, "bifrost", "groq/b-groq")
}

func TestParseFilterList(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  map[string]bool
	}{
		{name: "empty", input: "", want: map[string]bool{}},
		{name: "single", input: "avis", want: map[string]bool{"avis": true}},
		{name: "trims and drops empties", input: " avis , ,groq ", want: map[string]bool{"avis": true, "groq": true}},
		{name: "duplicates collapse", input: "avis,avis", want: map[string]bool{"avis": true}},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := parseFilterList(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
			for key := range tt.want {
				if !got[key] {
					t.Errorf("expected %q in parsed list, got %v", key, got)
				}
			}
		})
	}
}

func TestOpenCodeFilterAllows(t *testing.T) {
	var nilFilter *opencodeFilter
	if !nilFilter.allowsProvider("avis") || !nilFilter.allowsModel("m-a") {
		t.Errorf("expected nil filter to allow everything")
	}

	empty := newOpenCodeFilter("", "", "", "")
	if !empty.allowsProvider("avis") || !empty.allowsModel("m-a") {
		t.Errorf("expected empty filter to allow everything")
	}

	filter := newOpenCodeFilter("avis,groq", "groq", "m-a,m-b", "m-b")
	if !filter.allowsProvider("avis") {
		t.Errorf("expected included provider avis to be allowed")
	}
	if filter.allowsProvider("groq") {
		t.Errorf("expected excluded provider groq to be rejected despite being included")
	}
	if filter.allowsProvider("localai") {
		t.Errorf("expected provider outside include list to be rejected")
	}
	if !filter.allowsModel("m-a") {
		t.Errorf("expected included model m-a to be allowed")
	}
	if filter.allowsModel("m-b") {
		t.Errorf("expected excluded model m-b to be rejected despite being included")
	}
	if filter.allowsModel("m-c") {
		t.Errorf("expected model outside include list to be rejected")
	}
}

func TestOpenCodeFilterUnknownIncludes(t *testing.T) {
	models, providers := filterTestModels()
	// Add a deployment key that is not a known provider entry.
	models.Models["m-x"] = llmdb.Model{
		Capabilities: []string{llmdb.CapabilityReasoning},
		Deployments:  map[string]llmdb.Deployment{"extra": {ID: "x-extra"}},
	}

	filter := newOpenCodeFilter("avis,extra,missing-prov", "", "m-a,missing-model", "")
	unknownModels, unknownProviders := filter.unknownIncludes(models, providers)

	if len(unknownModels) != 1 || unknownModels[0] != "missing-model" {
		t.Errorf("expected unknown models [missing-model], got %v", unknownModels)
	}
	if len(unknownProviders) != 1 || unknownProviders[0] != "missing-prov" {
		t.Errorf("expected unknown providers [missing-prov], got %v", unknownProviders)
	}

	var nilFilter *opencodeFilter
	if unknownModels, unknownProviders := nilFilter.unknownIncludes(models, providers); len(unknownModels) != 0 || len(unknownProviders) != 0 {
		t.Errorf("expected nil filter to report no unknown includes, got %v %v", unknownModels, unknownProviders)
	}
}

func TestParseExportFlagsFilterEnvAndFlagPrecedence(t *testing.T) {
	envPath := filepath.Join(t.TempDir(), "test.env")
	if err := os.WriteFile(envPath, []byte("OPENCODE_INCLUDE_PROVIDERS=from-env\nOPENCODE_EXCLUDE_MODELS=from-env-model\n"), 0600); err != nil {
		t.Fatalf("failed to write env file: %v", err)
	}
	defer os.Unsetenv("OPENCODE_INCLUDE_PROVIDERS")
	defer os.Unsetenv("OPENCODE_EXCLUDE_MODELS")

	newCmd := func(t *testing.T) *cobra.Command {
		t.Helper()
		cmd := &cobra.Command{Use: "opencode"}
		cmd.Flags().String("bifrost-api-key", "", "")
		cmd.Flags().String("bifrost-url", "", "")
		cmd.Flags().String("env-file", "", "")
		cmd.Flags().String("exclude-models", "", "")
		cmd.Flags().String("exclude-providers", "", "")
		cmd.Flags().String("include-models", "", "")
		cmd.Flags().String("include-providers", "", "")
		cmd.Flags().String("localai-api-key", "", "")
		cmd.Flags().String("localai-url", "", "")
		cmd.Flags().BoolP("deploy", "u", false, "")
		cmd.Flags().Bool("v1", false, "")
		if err := cmd.Flags().Set("env-file", envPath); err != nil {
			t.Fatalf("failed to set env-file flag: %v", err)
		}
		return cmd
	}

	t.Run("flag takes precedence over env", func(t *testing.T) {
		cmd := newCmd(t)
		if err := cmd.Flags().Set("include-providers", "from-flag"); err != nil {
			t.Fatalf("failed to set include-providers flag: %v", err)
		}
		flags := ParseExportFlags(cmd, nil)
		if flags.IncludeProviders != "from-flag" {
			t.Errorf("expected include-providers from flag, got %q", flags.IncludeProviders)
		}
		if flags.ExcludeModels != "from-env-model" {
			t.Errorf("expected exclude-models from env, got %q", flags.ExcludeModels)
		}
	})

	t.Run("env used when flag empty", func(t *testing.T) {
		flags := ParseExportFlags(newCmd(t), nil)
		if flags.IncludeProviders != "from-env" {
			t.Errorf("expected include-providers from env, got %q", flags.IncludeProviders)
		}
	})
}
