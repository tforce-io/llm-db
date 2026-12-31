// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/tforceaio/llm-db/common"
	"github.com/tforceaio/llm-db/schema/bifrost"
	"github.com/tforceaio/llm-db/schema/llmdb"
	"github.com/tforceaio/llm-db/schema/opencode"
	v2 "github.com/tforceaio/llm-db/schema/opencode/v2"
)

const (
	modelsPath         = "json/models.json"
	providersPath      = "json/providers.json"
	outputDir          = "exported"
	bifrostOutputPath  = "exported/bifrost-models.json"
	openCodeOutputPath = "exported/opencode.json"
)

// ExportModule handles conversion of llmdb models to different formats.
type ExportModule struct {
	logger zerolog.Logger
}

// Return a new ExportModule.
func NewExportModule(logger zerolog.Logger, cmdName string) *ExportModule {
	return &ExportModule{
		logger: logger.With().Str("module", "export").Str("cmd", cmdName).Logger(),
	}
}

// Export LLMDB models into Bifrost models JSON.
func (m *ExportModule) Bifrost() error {
	m.logger.Info().Msg("Loading models...")
	modelsData, err := os.ReadFile(modelsPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", modelsPath, err)
	}

	models, err := llmdb.LoadModels(modelsData)
	if err != nil {
		return fmt.Errorf("failed to parse models: %w", err)
	}

	m.logger.Info().Int("count", len(models.Models)).Msg("Loaded models.")

	bModels := m.buildBifrostModels(models)

	m.logger.Info().Str("dir", outputDir).Msg("Creating output directory...")
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create %s: %w", outputDir, err)
	}

	m.logger.Info().Str("path", bifrostOutputPath).Msg("Writing bifrost models...")
	outputData, err := marshalCompactArrays(bModels, "  ", true)
	if err != nil {
		return fmt.Errorf("failed to marshal models: %w", err)
	}

	if err := os.WriteFile(bifrostOutputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", bifrostOutputPath, err)
	}

	absPath, _ := filepath.Abs(bifrostOutputPath)
	m.logger.Info().Str("path", absPath).Msg("Export complete.")
	return nil
}

// Return whole configuration for given Bifrost.
func (m *ExportModule) buildBifrostModels(models *llmdb.Models) bifrost.Models {
	result := make(bifrost.Models)

	export := func(model llmdb.Model, deployKey string, deployment *llmdb.Deployment) {
		if deployment == nil || deployment.ID == "" {
			return
		}
		key := deployment.ID
		if deployKey != "localai" {
			key = deployKey + "/" + deployment.ID
		}
		result[key] = m.buildBifrostModel(model, deployKey, deployment)
	}
	for _, model := range models.Models {
		for deployKey, deployment := range model.Deployments {
			export(model, deployKey, &deployment)
			for _, variant := range deployment.Variants {
				export(model, deployKey, variant)
			}
		}
	}
	return result
}

// Return configuration for given Bifrost model.
func (m *ExportModule) buildBifrostModel(model llmdb.Model, deployKey string, deployment *llmdb.Deployment) bifrost.Model {
	cost := m.resolveCost(model.Cost, deployment.Cost)
	limit := m.resolveLimit(model.Limit, deployment.Limit)

	capabilities := model.Capabilities
	if len(deployment.Capabilities) > 0 {
		capabilities = deployment.Capabilities
	}

	mode := modelMode(capabilities)

	bModel := bifrost.Model{
		Provider:  deployKey,
		BaseModel: deployment.ID,
		Mode:      mode,

		TextInputCost:    divMillionth(cost.TextInput),
		TextOutputCost:   divMillionth(cost.TextOutput),
		CacheReadCost:    divMillionth(cost.CacheRead),
		CacheWriteCost:   divMillionth(cost.CacheWrite),
		VisionInputCost:  divMillionth(cost.VisionInput),
		VisionOutputCost: divMillionth(cost.VisionOutput),
		ImageInputCost:   divThousandth(cost.ImageInput),
		ImageOutputCost:  divThousandth(cost.ImageOutput),
		PixelInputCost:   divMillionth(cost.PixelInput),
		PixelOutputCost:  divMillionth(cost.PixelOutput),

		MaxInputTokens:  limit.Context,
		MaxOutputTokens: limit.Output,
		MaxTokens:       limit.Context,
	}

	if containsString(capabilities, llmdb.CapabilityFunctionCall) ||
		containsString(capabilities, llmdb.CapabilityTools) {
		bModel.SupportsFunctionCall = boolPtr(true)
	}
	if containsString(capabilities, llmdb.CapabilityReasoning) {
		bModel.SupportsReasoning = boolPtr(true)
	}
	if containsString(capabilities, llmdb.CapabilityStructured) {
		bModel.SupportsStructured = boolPtr(true)
	}
	if containsString(capabilities, llmdb.CapabilityToolChoice) {
		bModel.SupportsToolChoice = boolPtr(true)
	}
	if containsString(capabilities, llmdb.CapabilityVision) {
		bModel.SupportsVision = boolPtr(true)
	}

	return bModel
}

// Export LLMDB models into OpenCode config with v2 format as the default.
func (m *ExportModule) OpenCode(flags *ExportFlags) error {
	filter := newOpenCodeFilter(flags.IncludeProviders, flags.ExcludeProviders, flags.IncludeModels, flags.ExcludeModels)
	if filter.hasRestrictions() {
		m.logger.Info().
			Int("include_providers", len(filter.includeProviders)).
			Int("exclude_providers", len(filter.excludeProviders)).
			Int("include_models", len(filter.includeModels)).
			Int("exclude_models", len(filter.excludeModels)).
			Msg("Applying OpenCode filter.")
	}
	m.logger.Info().Msg("Loading models...")
	modelsData, err := os.ReadFile(modelsPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", modelsPath, err)
	}

	models, err := llmdb.LoadModels(modelsData)
	if err != nil {
		return fmt.Errorf("failed to parse models: %w", err)
	}

	m.logger.Info().Int("count", len(models.Models)).Msg("Loaded models.")

	m.logger.Info().Msg("Loading providers...")
	providersData, err := os.ReadFile(providersPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", providersPath, err)
	}

	providers, err := llmdb.LoadProviders(providersData)
	if err != nil {
		return fmt.Errorf("failed to parse providers: %w", err)
	}

	m.logger.Info().Int("count", len(providers.Providers)).Msg("Loaded providers.")

	if unknownModels, unknownProviders := filter.unknownIncludes(models, providers); len(unknownModels) > 0 || len(unknownProviders) > 0 {
		event := m.logger.Warn()
		if len(unknownModels) > 0 {
			event = event.Strs("models", unknownModels)
		}
		if len(unknownProviders) > 0 {
			event = event.Strs("providers", unknownProviders)
		}
		event.Msg("OpenCode filter includes unknown keys; they will match nothing.")
	}

	var cfg any
	if flags.UseV1Format {
		cfg = m.buildOpenCodeConfig(models, providers, flags.LocalaiURL, flags.LocalaiApiKey, flags.BifrostURL, flags.BifrostApiKey, filter)
	} else {
		cfg = m.buildOpenCodeV2Config(models, providers, flags.LocalaiURL, flags.LocalaiApiKey, flags.BifrostURL, flags.BifrostApiKey, filter)
	}

	m.logger.Info().Str("dir", outputDir).Msg("Creating output directory...")
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create %s: %w", outputDir, err)
	}

	m.logger.Info().Str("path", openCodeOutputPath).Msg("Writing opencode config...")
	outputData, err := marshalCompactArrays(cfg, "  ", true)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(openCodeOutputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", openCodeOutputPath, err)
	}

	absPath, _ := filepath.Abs(openCodeOutputPath)
	m.logger.Info().Str("path", absPath).Msg("Export complete.")

	if flags.UpdateConfig {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to get user home dir: %w", err)
		}

		configDir := filepath.Join(home, ".config", "opencode")
		globalConfigPath := filepath.Join(configDir, "opencode.json")

		m.logger.Info().Str("dir", configDir).Msg("Creating global config directory...")
		if err := os.MkdirAll(configDir, 0755); err != nil {
			return fmt.Errorf("failed to create %s: %w", configDir, err)
		}

		m.logger.Info().Str("path", globalConfigPath).Msg("Writing global opencode config...")
		if err := os.WriteFile(globalConfigPath, outputData, 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", globalConfigPath, err)
		}

		m.logger.Info().Str("path", globalConfigPath).Msg("Global config written.")
	}

	return nil
}

// Return whole configuration for given OpenCode.
func (m *ExportModule) buildOpenCodeConfig(models *llmdb.Models, providers *llmdb.Providers, localaiURL, localaiApiKey, bifrostURL, bifrostApiKey string, filter *opencodeFilter) *opencode.RootConfig {
	cfg := &opencode.RootConfig{
		Schema:       "https://opencode.ai/config.json",
		SmallModel:   "opencode/big-pickle",
		DefaultAgent: "plan",
		Agents: map[string]opencode.AgentConfigs{
			"build": {Color: "primary"},
			"plan":  {Color: "secondary"},
		},
		Providers: make(map[string]opencode.ProviderConfigs),
	}

	localProvider := opencode.ProviderConfigs{Models: make(map[string]opencode.ModelConfig)}
	bifrostProvider := opencode.ProviderConfigs{Models: make(map[string]opencode.ModelConfig)}

	export := func(model llmdb.Model, deployKey string, deployment *llmdb.Deployment) {
		if !filter.allowsProvider(deployKey) {
			return
		}
		if deployment == nil || deployment.ID == "" {
			return
		}
		mc := m.buildOpenCodeModel(model, deployment)
		if deployKey == "localai" {
			localProvider.Models[deployment.ID] = mc
			return
		}
		providerName := ""
		if p, ok := providers.Providers[deployKey]; ok {
			providerName = p.Name
		}
		mc.ID = fmt.Sprintf("%s/%s", deployKey, deployment.ID)
		mc.Name = fmt.Sprintf("%s (%s)", mc.Name, providerName)
		bifrostProvider.Models[mc.ID] = mc
	}
	for modelKey, model := range models.Models {
		if !filter.allowsModel(modelKey) {
			continue
		}
		if modelMode(model.Capabilities) != "chat" {
			continue
		}
		for deployKey, deployment := range model.Deployments {
			export(model, deployKey, &deployment)
			for _, variant := range deployment.Variants {
				export(model, deployKey, variant)
			}
		}
	}

	if localaiP, ok := providers.Providers["localai"]; ok {
		localProvider.Name = localaiP.Name
		localProvider.NPM = localaiP.NPM
		opts := &opencode.ProviderOptions{}
		if localaiP.URI != "" {
			opts.BaseUrl = localaiP.URI
		}
		if localaiURL != "" {
			opts.BaseUrl = localaiURL
		}
		if localaiApiKey != "" {
			opts.ApiKey = localaiApiKey
		}
		if opts.BaseUrl != "" || opts.ApiKey != "" {
			localProvider.Options = opts
		}
	}

	if bifrostP, ok := providers.Providers["bifrost"]; ok {
		bifrostProvider.Name = bifrostP.Name
		bifrostProvider.NPM = bifrostP.NPM
		opts := &opencode.ProviderOptions{}
		if bifrostP.URI != "" {
			opts.BaseUrl = bifrostP.URI
		}
		if bifrostURL != "" {
			opts.BaseUrl = bifrostURL
		}
		if bifrostApiKey != "" {
			opts.ApiKey = bifrostApiKey
		}
		if opts.BaseUrl != "" || opts.ApiKey != "" {
			bifrostProvider.Options = opts
		}
	}

	if len(localProvider.Models) > 0 {
		cfg.Providers["localai"] = localProvider
	}
	if len(bifrostProvider.Models) > 0 {
		cfg.Providers["bifrost"] = bifrostProvider
	}

	return cfg
}

// Return configuration for given OpenCode model.
func (m *ExportModule) buildOpenCodeModel(model llmdb.Model, deployment *llmdb.Deployment) opencode.ModelConfig {
	capabilities := model.Capabilities
	if len(deployment.Capabilities) > 0 {
		capabilities = deployment.Capabilities
	}

	reasoning := containsString(capabilities, llmdb.CapabilityReasoning)
	temperature := containsString(capabilities, llmdb.CapabilityTemperature)
	toolCall := containsString(capabilities, llmdb.CapabilityTools) || containsString(capabilities, llmdb.CapabilityFunctionCall)

	cost := m.resolveCost(model.Cost, deployment.Cost)
	limit := m.resolveLimit(model.Limit, deployment.Limit)

	name := model.Name
	if deployment.Name != "" {
		name = fmt.Sprintf("%s [%s]", model.Name, deployment.Name)
	}

	mc := opencode.ModelConfig{
		ID:   deployment.ID,
		Name: name,

		Cost:       &opencode.ModelCost{TextInput: cost.TextInput, TextOutput: cost.TextOutput, CacheRead: cost.CacheRead, CacheWrite: cost.CacheWrite},
		Limit:      &opencode.ModelLimit{Context: limit.Context, Output: limit.Output},
		Modalities: &opencode.ModelModalities{Input: model.Modalities.Input, Output: model.Modalities.Output},

		SupportReasoning:     &reasoning,
		SupportTemperature:   &temperature,
		SupportsFunctionCall: &toolCall,
	}

	return mc
}

// Return whole configuration for given OpenCode in v2 format.
func (m *ExportModule) buildOpenCodeV2Config(models *llmdb.Models, providers *llmdb.Providers, localaiURL, localaiApiKey, bifrostURL, bifrostApiKey string, filter *opencodeFilter) *v2.RootConfig {
	cfg := &v2.RootConfig{
		Schema:       "https://opencode.ai/config.json",
		DefaultAgent: "plan",
		Agents: map[string]v2.AgentConfig{
			"build": {Color: "primary"},
			"plan":  {Color: "secondary"},
		},
		Providers: make(map[string]v2.ProviderConfig),
	}

	localProvider := v2.ProviderConfig{Models: make(map[string]v2.ModelConfig)}
	bifrostProvider := v2.ProviderConfig{Models: make(map[string]v2.ModelConfig)}

	export := func(model llmdb.Model, deployKey string, deployment *llmdb.Deployment) {
		if !filter.allowsProvider(deployKey) {
			return
		}
		if deployment == nil || deployment.ID == "" {
			return
		}
		mc := m.buildOpenCodeV2Model(model, deployment)
		if deployKey == "localai" {
			localProvider.Models[deployment.ID] = mc
			return
		}
		providerName := ""
		if p, ok := providers.Providers[deployKey]; ok {
			providerName = p.Name
		}
		mc.ModelID = fmt.Sprintf("%s/%s", deployKey, deployment.ID)
		mc.Name = fmt.Sprintf("%s (%s)", mc.Name, providerName)
		bifrostProvider.Models[mc.ModelID] = mc
	}
	for modelKey, model := range models.Models {
		if !filter.allowsModel(modelKey) {
			continue
		}
		if modelMode(model.Capabilities) != "chat" {
			continue
		}
		for deployKey, deployment := range model.Deployments {
			export(model, deployKey, &deployment)
			for _, variant := range deployment.Variants {
				export(model, deployKey, variant)
			}
		}
	}

	if localaiP, ok := providers.Providers["localai"]; ok {
		localProvider.Name = localaiP.Name
		localProvider.Package = localaiP.NPM
		settings := map[string]any{}
		if localaiP.URI != "" {
			settings["baseURL"] = localaiP.URI
		}
		if localaiURL != "" {
			settings["baseURL"] = localaiURL
		}
		if localaiApiKey != "" {
			settings["apiKey"] = localaiApiKey
		}
		if len(settings) > 0 {
			localProvider.Settings = settings
		}
	}

	if bifrostP, ok := providers.Providers["bifrost"]; ok {
		bifrostProvider.Name = bifrostP.Name
		bifrostProvider.Package = bifrostP.NPM
		settings := map[string]any{}
		if bifrostP.URI != "" {
			settings["baseURL"] = bifrostP.URI
		}
		if bifrostURL != "" {
			settings["baseURL"] = bifrostURL
		}
		if bifrostApiKey != "" {
			settings["apiKey"] = bifrostApiKey
		}
		if len(settings) > 0 {
			bifrostProvider.Settings = settings
		}
	}

	if len(localProvider.Models) > 0 {
		cfg.Providers["localai"] = localProvider
	}
	if len(bifrostProvider.Models) > 0 {
		cfg.Providers["bifrost"] = bifrostProvider
	}

	return cfg
}

// Return configuration for given OpenCode v2 model.
func (m *ExportModule) buildOpenCodeV2Model(model llmdb.Model, deployment *llmdb.Deployment) v2.ModelConfig {
	capabilities := model.Capabilities
	if len(deployment.Capabilities) > 0 {
		capabilities = deployment.Capabilities
	}

	reasoning := containsString(capabilities, llmdb.CapabilityReasoning)
	temperature := containsString(capabilities, llmdb.CapabilityTemperature)
	toolCall := containsString(capabilities, llmdb.CapabilityTools) || containsString(capabilities, llmdb.CapabilityFunctionCall)

	cost := m.resolveCost(model.Cost, deployment.Cost)
	limit := m.resolveLimit(model.Limit, deployment.Limit)

	name := model.Name
	if deployment.Name != "" {
		name = fmt.Sprintf("%s [%s]", model.Name, deployment.Name)
	}

	var cache *v2.ModelCostCache
	if cost.CacheRead != nil || cost.CacheWrite != nil {
		cache = &v2.ModelCostCache{Read: cost.CacheRead, Write: cost.CacheWrite}
	}
	var vLimit *v2.ModelLimit
	if limit.Context != nil || limit.Output != nil {
		vLimit = &v2.ModelLimit{Context: limit.Context, Output: limit.Output}
	}

	mc := v2.ModelConfig{
		ModelID: deployment.ID,
		Name:    name,

		Cost: v2.ModelCosts{{
			Input:  cost.TextInput,
			Output: cost.TextOutput,
			Cache:  cache,
		}},
		Limit: vLimit,
		Capabilities: &v2.Capabilities{
			Tools:       &toolCall,
			Input:       model.Modalities.Input,
			Output:      model.Modalities.Output,
			Temperature: &temperature,
			Reasoning:   &v2.Reasoning{Supported: reasoning},
		},
	}

	return mc
}

// Return effective cost for deployment.
func (m *ExportModule) resolveCost(base llmdb.ModelCost, override *llmdb.ModelCost) llmdb.ModelCost {
	if override != nil && override.Factor != nil {
		mul := func(v *common.Float64) *common.Float64 {
			if v == nil {
				return nil
			}
			r := common.Float64(float64(*v) * float64(*override.Factor))
			return &r
		}
		return llmdb.ModelCost{
			TextInput:    mul(base.TextInput),
			TextOutput:   mul(base.TextOutput),
			CacheRead:    mul(base.CacheRead),
			CacheWrite:   mul(base.CacheWrite),
			VisionInput:  mul(base.VisionInput),
			VisionOutput: mul(base.VisionOutput),
			ImageInput:   mul(base.ImageInput),
			ImageOutput:  mul(base.ImageOutput),
			PixelInput:   mul(base.PixelInput),
			PixelOutput:  mul(base.PixelOutput),
		}
	}
	if override != nil {
		return *override
	}
	return base
}

// Return effective limit for deployment.
func (m *ExportModule) resolveLimit(base llmdb.ModelLimit, override *llmdb.ModelLimit) *llmdb.ModelLimit {
	if override != nil {
		return override
	}
	return &base
}

// Decorator to log error occurred when calling handlers.
func (m *ExportModule) logError(err error) {
	logProgramError(m.logger, err)
}

// Define Cobra Command for Export opencode module.
func ExportCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "export",
		Short: "Export models to different formats.",
	}

	bifrostCmd := &cobra.Command{
		Use:   "bifrost",
		Short: "Export LLMDB models into Bifrost models JSON.",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			m := NewExportModule(logger, "bifrost")
			m.logError(m.Bifrost())
		},
	}
	rootCmd.AddCommand(bifrostCmd)

	opencodeCmd := &cobra.Command{
		Use:   "opencode",
		Short: "Export LLMDB models into OpenCode config.",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			flags := ParseExportFlags(cmd, args)
			m := NewExportModule(logger, "opencode")
			m.logError(m.OpenCode(flags))
		},
	}

	opencodeCmd.Flags().String("bifrost-api-key", "", "API key for Bifrost provider (envvar: BIFROST_API_KEY)")
	opencodeCmd.Flags().String("bifrost-url", "", "Override Bifrost provider base URL (envvar: BIFROST_URL)")
	opencodeCmd.Flags().String("env-file", "", "Path to .env file")
	opencodeCmd.Flags().String("exclude-models", "", "Comma-separated model keys to exclude (envvar: OPENCODE_EXCLUDE_MODELS)")
	opencodeCmd.Flags().String("exclude-providers", "", "Comma-separated deployment providers to exclude (envvar: OPENCODE_EXCLUDE_PROVIDERS)")
	opencodeCmd.Flags().String("include-models", "", "Comma-separated model keys to include; empty includes all (envvar: OPENCODE_INCLUDE_MODELS)")
	opencodeCmd.Flags().String("include-providers", "", "Comma-separated deployment providers to include; empty includes all (envvar: OPENCODE_INCLUDE_PROVIDERS)")
	opencodeCmd.Flags().String("localai-api-key", "", "API key for LocalAI provider (envvar: LOCALAI_API_KEY)")
	opencodeCmd.Flags().String("localai-url", "", "Override LocalAI provider base URL (envvar: LOCALAI_URL)")
	opencodeCmd.Flags().BoolP("deploy", "u", false, "Update global OpenCode config file")
	opencodeCmd.Flags().Bool("v1", false, "Export in OpenCode v1 config format")

	rootCmd.AddCommand(opencodeCmd)
	return rootCmd
}

// ExportFlags contains all flags used by ExportModule.
type ExportFlags struct {
	BifrostApiKey    string
	BifrostURL       string
	EnvFile          string
	ExcludeModels    string
	ExcludeProviders string
	IncludeModels    string
	IncludeProviders string
	LocalaiApiKey    string
	LocalaiURL       string
	UpdateConfig     bool
	UseV1Format      bool
}

// Extract all flags from a Cobra Command.
func ParseExportFlags(cmd *cobra.Command, args []string) *ExportFlags {
	bifrostApiKey, _ := cmd.Flags().GetString("bifrost-api-key")
	bifrostURL, _ := cmd.Flags().GetString("bifrost-url")
	envFile, _ := cmd.Flags().GetString("env-file")
	excludeModels, _ := cmd.Flags().GetString("exclude-models")
	excludeProviders, _ := cmd.Flags().GetString("exclude-providers")
	includeModels, _ := cmd.Flags().GetString("include-models")
	includeProviders, _ := cmd.Flags().GetString("include-providers")
	localaiApiKey, _ := cmd.Flags().GetString("localai-api-key")
	localaiURL, _ := cmd.Flags().GetString("localai-url")
	updateConfig, _ := cmd.Flags().GetBool("deploy")
	useV1Format, _ := cmd.Flags().GetBool("v1")

	if hasEnv := loadEnvFile(envFile, true); hasEnv {
		resolveEnvVar("BIFROST_API_KEY", &bifrostApiKey)
		resolveEnvVar("BIFROST_URL", &bifrostURL)
		resolveEnvVar("LOCALAI_API_KEY", &localaiApiKey)
		resolveEnvVar("LOCALAI_URL", &localaiURL)
		// Filter flags take precedence over env vars, unlike the URL/API key
		// values above, so only resolve when the flag was left empty.
		if excludeModels == "" {
			resolveEnvVar("OPENCODE_EXCLUDE_MODELS", &excludeModels)
		}
		if excludeProviders == "" {
			resolveEnvVar("OPENCODE_EXCLUDE_PROVIDERS", &excludeProviders)
		}
		if includeModels == "" {
			resolveEnvVar("OPENCODE_INCLUDE_MODELS", &includeModels)
		}
		if includeProviders == "" {
			resolveEnvVar("OPENCODE_INCLUDE_PROVIDERS", &includeProviders)
		}
	}

	return &ExportFlags{
		BifrostApiKey:    bifrostApiKey,
		BifrostURL:       bifrostURL,
		EnvFile:          envFile,
		ExcludeModels:    excludeModels,
		ExcludeProviders: excludeProviders,
		IncludeModels:    includeModels,
		IncludeProviders: includeProviders,
		LocalaiApiKey:    localaiApiKey,
		LocalaiURL:       localaiURL,
		UpdateConfig:     updateConfig,
		UseV1Format:      useV1Format,
	}
}

// opencodeFilter restricts which upstream deployments and models an OpenCode
// export includes. An empty include set allows everything; exclude sets win
// over include sets. A nil filter allows everything.
type opencodeFilter struct {
	includeProviders map[string]bool
	excludeProviders map[string]bool
	includeModels    map[string]bool
	excludeModels    map[string]bool
}

// Build an opencodeFilter from comma-separated filter values.
func newOpenCodeFilter(includeProviders, excludeProviders, includeModels, excludeModels string) *opencodeFilter {
	return &opencodeFilter{
		includeProviders: parseFilterList(includeProviders),
		excludeProviders: parseFilterList(excludeProviders),
		includeModels:    parseFilterList(includeModels),
		excludeModels:    parseFilterList(excludeModels),
	}
}

// Report whether the filter restricts anything at all.
func (f *opencodeFilter) hasRestrictions() bool {
	if f == nil {
		return false
	}
	return len(f.includeProviders) > 0 || len(f.excludeProviders) > 0 ||
		len(f.includeModels) > 0 || len(f.excludeModels) > 0
}

// Report whether a deployment from the given upstream provider is included.
func (f *opencodeFilter) allowsProvider(deployKey string) bool {
	if f == nil {
		return true
	}
	if f.excludeProviders[deployKey] {
		return false
	}
	if len(f.includeProviders) > 0 {
		return f.includeProviders[deployKey]
	}
	return true
}

// Report whether the model with the given key is included.
func (f *opencodeFilter) allowsModel(modelKey string) bool {
	if f == nil {
		return true
	}
	if f.excludeModels[modelKey] {
		return false
	}
	if len(f.includeModels) > 0 {
		return f.includeModels[modelKey]
	}
	return true
}

// Report include entries that match nothing in the given catalogs: model
// keys absent from models, and provider keys that are neither a known
// provider nor a deployment key used by any model. Results are sorted.
func (f *opencodeFilter) unknownIncludes(models *llmdb.Models, providers *llmdb.Providers) (unknownModels, unknownProviders []string) {
	if f == nil {
		return nil, nil
	}
	for key := range f.includeModels {
		if _, ok := models.Models[key]; !ok {
			unknownModels = append(unknownModels, key)
		}
	}
	knownProviders := make(map[string]bool, len(providers.Providers))
	for key := range providers.Providers {
		knownProviders[key] = true
	}
	for _, model := range models.Models {
		for deployKey := range model.Deployments {
			knownProviders[deployKey] = true
		}
	}
	for key := range f.includeProviders {
		if !knownProviders[key] {
			unknownProviders = append(unknownProviders, key)
		}
	}
	sort.Strings(unknownModels)
	sort.Strings(unknownProviders)
	return unknownModels, unknownProviders
}

// Parse a comma-separated filter list into a lookup set, trimming whitespace
// and dropping empty entries.
func parseFilterList(s string) map[string]bool {
	result := make(map[string]bool)
	for _, entry := range strings.Split(s, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			result[entry] = true
		}
	}
	return result
}

func boolPtr(b bool) *bool {
	return &b
}

func containsString(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// Divides f by 1,000,000 and strips floating-point artifacts by
// parsing the result through a 12-significant-figure string representation.
func divMillionth(f *common.Float64) *common.Float64 {
	if f == nil {
		return nil
	}
	s := strconv.FormatFloat(float64(*f)/1_000_000, 'g', 12, 64)
	v, _ := strconv.ParseFloat(s, 64)
	r := common.Float64(v)
	return &r
}

// Divides f by 1,000 and strips floating-point artifacts by
// parsing the result through a 12-significant-figure string representation.
func divThousandth(f *common.Float64) *common.Float64 {
	if f == nil {
		return nil
	}
	s := strconv.FormatFloat(float64(*f)/1_000, 'g', 12, 64)
	v, _ := strconv.ParseFloat(s, 64)
	r := common.Float64(v)
	return &r
}

// Determine the mode of a model based on its capabilities.
func modelMode(capabilities []string) string {
	if containsString(capabilities, llmdb.CapabilityEmbedding) {
		return "embedding"
	}
	if containsString(capabilities, llmdb.CapabilityImageGeneration) {
		return "image_generation"
	}
	if containsString(capabilities, llmdb.CapabilityImageEdit) {
		return "image_edit"
	}
	return "chat"
}
