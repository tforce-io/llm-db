// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/tforceaio/llm-db/schema/opencode_cloud"
)

const (
	opencodeModelsPath         = "json/refs/opencode/models.json"
	opencodeAPIPath            = "json/refs/opencode/api.json"
	bifrostDatasheetPath       = "json/refs/bifrost/datasheet.json"
	bifrostModelParametersPath = "json/refs/bifrost/model-parameters.json"
)

// FormatModule handles reformatting of refs JSON files.
type FormatModule struct {
	logger zerolog.Logger
}

// Return a new FormatModule.
func NewFormatModule(logger zerolog.Logger, cmdName string) *FormatModule {
	return &FormatModule{
		logger: logger.With().Str("module", "format").Str("cmd", cmdName).Logger(),
	}
}

// Reformat a bifrost datasheet JSON file.
func (m *FormatModule) BifrostDatasheet(inputPath, outputPath string) error {
	m.logger.Info().Str("path", inputPath).Msg("Loading models...")
	datasheetData, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", inputPath, err)
	}

	// Raw models keep every field, field order, and number literal of the JSON.
	var models map[string]json.RawMessage
	if err := json.Unmarshal(datasheetData, &models); err != nil {
		return fmt.Errorf("failed to parse models: %w", err)
	}

	m.logger.Info().Int("count", len(models)).Msg("Loaded models.")

	m.logger.Info().Str("path", outputPath).Msg("Writing formatted models...")
	outputData, err := marshalCompactArrays(models, "  ", false)
	if err != nil {
		return fmt.Errorf("failed to marshal models: %w", err)
	}

	if err := os.WriteFile(outputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outputPath, err)
	}

	absPath, _ := filepath.Abs(outputPath)
	m.logger.Info().Str("path", absPath).Msg("Format complete.")
	return nil
}

// Reformat a bifrost model parameters JSON file.
func (m *FormatModule) BifrostModelParameters(inputPath, outputPath string) error {
	m.logger.Info().Str("path", inputPath).Msg("Loading models...")
	modelParametersData, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", inputPath, err)
	}

	// Raw models keep every field, field order, and number literal of the JSON.
	var models map[string]json.RawMessage
	if err := json.Unmarshal(modelParametersData, &models); err != nil {
		return fmt.Errorf("failed to parse models: %w", err)
	}

	m.logger.Info().Int("count", len(models)).Msg("Loaded models.")

	m.logger.Info().Str("path", outputPath).Msg("Writing formatted models...")
	outputData, err := marshalCompactArrays(models, "  ", false)
	if err != nil {
		return fmt.Errorf("failed to marshal models: %w", err)
	}

	if err := os.WriteFile(outputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outputPath, err)
	}

	absPath, _ := filepath.Abs(outputPath)
	m.logger.Info().Str("path", absPath).Msg("Format complete.")
	return nil
}

// Reformat opencode api JSON file.
func (m *FormatModule) OpenCodeAPI(inputPath, outputPath string) error {
	m.logger.Info().Str("path", inputPath).Msg("Loading API...")
	apiData, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", inputPath, err)
	}

	api, err := opencode_cloud.LoadAPI(apiData)
	if err != nil {
		return fmt.Errorf("failed to parse API: %w", err)
	}

	m.logger.Info().Int("count", len(api)).Msg("Loaded API.")

	m.logger.Info().Str("path", outputPath).Msg("Writing formatted API...")
	outputData, err := marshalCompactArrays(api, "  ", true)
	if err != nil {
		return fmt.Errorf("failed to marshal API: %w", err)
	}

	if err := os.WriteFile(outputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outputPath, err)
	}

	absPath, _ := filepath.Abs(outputPath)
	m.logger.Info().Str("path", absPath).Msg("Format complete.")
	return nil
}

// Reformat opencode models JSON file.
func (m *FormatModule) OpenCodeModels(inputPath, outputPath string) error {
	m.logger.Info().Str("path", inputPath).Msg("Loading models...")
	modelsData, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", inputPath, err)
	}

	models, err := opencode_cloud.LoadModels(modelsData)
	if err != nil {
		return fmt.Errorf("failed to parse models: %w", err)
	}

	m.logger.Info().Int("count", len(models)).Msg("Loaded models.")

	m.logger.Info().Str("path", outputPath).Msg("Writing formatted models...")
	outputData, err := marshalCompactArrays(models, "  ", true)
	if err != nil {
		return fmt.Errorf("failed to marshal models: %w", err)
	}

	if err := os.WriteFile(outputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outputPath, err)
	}

	absPath, _ := filepath.Abs(outputPath)
	m.logger.Info().Str("path", absPath).Msg("Format complete.")
	return nil
}

// Decorator to log error occurred when calling handlers.
func (m *FormatModule) logError(err error) {
	logProgramError(m.logger, err)
}

// Define Cobra Command for Format module.
func FormatCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "format",
		Short: "Format refs JSON files.",
	}

	bifrostDatasheetCmd := &cobra.Command{
		Use:   "bifrost-datasheet",
		Short: "Reformat bifrost datasheet.json (sort keys, pretty-print).",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			flags := ParseFormatFlags(cmd, args)
			m := NewFormatModule(logger, "bifrost-datasheet")
			m.logError(m.BifrostDatasheet(flags.Input, flags.Output))
		},
	}
	bifrostDatasheetCmd.Flags().String("input", bifrostDatasheetPath, "Input JSON file path")
	bifrostDatasheetCmd.Flags().String("output", bifrostDatasheetPath, "Output JSON file path")
	rootCmd.AddCommand(bifrostDatasheetCmd)

	bifrostModelParametersCmd := &cobra.Command{
		Use:   "bifrost-model-parameters",
		Short: "Reformat bifrost model-parameters.json (sort keys, pretty-print).",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			flags := ParseFormatFlags(cmd, args)
			m := NewFormatModule(logger, "bifrost-model-parameters")
			m.logError(m.BifrostModelParameters(flags.Input, flags.Output))
		},
	}
	bifrostModelParametersCmd.Flags().String("input", bifrostModelParametersPath, "Input JSON file path")
	bifrostModelParametersCmd.Flags().String("output", bifrostModelParametersPath, "Output JSON file path")
	rootCmd.AddCommand(bifrostModelParametersCmd)

	opencodeModelsCmd := &cobra.Command{
		Use:   "opencode-models",
		Short: "Reformat opencode models.json (sort keys, pretty-print).",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			flags := ParseFormatFlags(cmd, args)
			m := NewFormatModule(logger, "opencode-models")
			m.logError(m.OpenCodeModels(flags.Input, flags.Output))
		},
	}
	opencodeModelsCmd.Flags().String("input", opencodeModelsPath, "Input JSON file path")
	opencodeModelsCmd.Flags().String("output", opencodeModelsPath, "Output JSON file path")
	rootCmd.AddCommand(opencodeModelsCmd)

	opencodeAPICmd := &cobra.Command{
		Use:   "opencode-api",
		Short: "Reformat opencode api.json (sort keys, pretty-print).",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			flags := ParseFormatFlags(cmd, args)
			m := NewFormatModule(logger, "opencode-api")
			m.logError(m.OpenCodeAPI(flags.Input, flags.Output))
		},
	}
	opencodeAPICmd.Flags().String("input", opencodeAPIPath, "Input JSON file path")
	opencodeAPICmd.Flags().String("output", opencodeAPIPath, "Output JSON file path")
	rootCmd.AddCommand(opencodeAPICmd)
	return rootCmd
}

// FormatFlags contains all flags used by FormatModule.
type FormatFlags struct {
	Input  string
	Output string
}

// Extract all flags from a Cobra Command.
func ParseFormatFlags(cmd *cobra.Command, args []string) *FormatFlags {
	input, _ := cmd.Flags().GetString("input")
	output, _ := cmd.Flags().GetString("output")

	return &FormatFlags{
		Input:  input,
		Output: output,
	}
}
