// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

const (
	avisModelsPath             = "json/refs/avis/models.json"
	opencodeModelsPath         = "json/refs/opencode/models.json"
	opencodeAPIPath            = "json/refs/opencode/api.json"
	bifrostDatasheetPath       = "json/refs/bifrost/datasheet.json"
	bifrostModelParametersPath = "json/refs/bifrost/model-parameters.json"
	openrouterModelsPath       = "json/refs/openrouter/models.json"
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

// Reformat an avis models JSON file.
func (m *FormatModule) AvisModels(inputPath, outputPath string) error {
	return m.formatRefsFile(inputPath, outputPath, false, nil)
}

// Reformat a bifrost datasheet JSON file.
func (m *FormatModule) BifrostDatasheet(inputPath, outputPath string) error {
	return m.formatRefsFile(inputPath, outputPath, false, nil)
}

// Reformat a bifrost model parameters JSON file.
func (m *FormatModule) BifrostModelParameters(inputPath, outputPath string) error {
	return m.formatRefsFile(inputPath, outputPath, false, nil)
}

// Reformat opencode api JSON file; models of each provider are sorted by ID.
func (m *FormatModule) OpenCodeAPI(inputPath, outputPath string) error {
	return m.formatRefsFile(inputPath, outputPath, true, sortProviderModels)
}

// Reformat opencode models JSON file.
func (m *FormatModule) OpenCodeModels(inputPath, outputPath string) error {
	return m.formatRefsFile(inputPath, outputPath, true, nil)
}

// Reformat an openrouter models JSON file.
func (m *FormatModule) OpenRouterModels(inputPath, outputPath string) error {
	return m.formatRefsFile(inputPath, outputPath, false, nil)
}

// Reads a refs JSON file, reformats it with formatRefs, and writes it to outputPath.
func (m *FormatModule) formatRefsFile(inputPath, outputPath string, escapeHTML bool, rewriteEntry entryRewriter) error {
	m.logger.Info().Str("path", inputPath).Msg("Loading entries...")
	inputData, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", inputPath, err)
	}

	outputData, entryCount, err := formatRefs(inputData, escapeHTML, rewriteEntry)
	if err != nil {
		return fmt.Errorf("failed to format %s: %w", inputPath, err)
	}
	m.logger.Info().Int("count", entryCount).Msg("Formatted entries.")

	m.logger.Info().Str("path", outputPath).Msg("Writing formatted entries...")
	if err := os.WriteFile(outputPath, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outputPath, err)
	}

	absPath, _ := filepath.Abs(outputPath)
	m.logger.Info().Str("path", absPath).Msg("Format complete.")
	return nil
}

// Pretty-prints a refs JSON object and returns it with its entry count.
// Entries stay raw JSON instead of a typed schema, so every field, field order, and number literal survives;
// only top-level keys are sorted, and each entry is changed only by rewriteEntry, if not nil.
// escapeHTML acts as in marshalCompactArrays.
func formatRefs(data []byte, escapeHTML bool, rewriteEntry entryRewriter) ([]byte, int, error) {
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, 0, fmt.Errorf("failed to parse entries: %w", err)
	}

	if rewriteEntry != nil {
		for key, entry := range entries {
			rewritten, err := rewriteEntry(entry)
			if err != nil {
				return nil, 0, fmt.Errorf("failed to rewrite entry %s: %w", key, err)
			}
			entries[key] = rewritten
		}
	}

	formatted, err := marshalCompactArrays(entries, "  ", escapeHTML)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to marshal entries: %w", err)
	}
	return formatted, len(entries), nil
}

// entryRewriter rewrites one top-level entry of a refs JSON object.
type entryRewriter func(entry json.RawMessage) (json.RawMessage, error)

// Sorts the "models" member of an opencode api provider by model ID, in the byte order encoding/json uses for map keys.
// Other members keep their order, and every value keeps its bytes.
func sortProviderModels(provider json.RawMessage) (json.RawMessage, error) {
	var members rawObject
	if err := json.Unmarshal(provider, &members); err != nil {
		return nil, fmt.Errorf("failed to parse provider: %w", err)
	}

	for i, member := range members {
		if member.key != "models" {
			continue
		}
		var models rawObject
		if err := json.Unmarshal(member.value, &models); err != nil {
			return nil, fmt.Errorf("failed to parse models: %w", err)
		}
		slices.SortStableFunc(models, func(a, b rawMember) int {
			return strings.Compare(a.key, b.key)
		})
		sortedModels, err := models.MarshalJSON()
		if err != nil {
			return nil, fmt.Errorf("failed to marshal models: %w", err)
		}
		members[i].value = sortedModels
	}
	return members.MarshalJSON()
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
