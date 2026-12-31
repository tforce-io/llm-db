// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

const (
	avisModelsURL             = "https://api.avis.net/api/v1/catalog/models"
	bifrostDatasheetURL       = "https://getbifrost.ai/datasheet"
	bifrostModelParametersURL = "https://getbifrost.ai/datasheet/model-parameters"
	opencodeAPIURL            = "https://models.dev/api.json"
	opencodeModelsURL         = "https://models.dev/models.json"
	openrouterModelsURL       = "https://openrouter.ai/api/v1/models?output_modalities=all" // the API lists only text models by default

	// Limits one whole request, body included; the largest refs file is about 30 MB.
	downloadTimeout = 2 * time.Minute

	avisModelIDKey = "modelId"
	avisPageLimit  = 100 // the API rejects a higher limit

	openrouterModelIDKey = "id"
)

// UpdateReferenceModule handles updating of refs JSON files from their sources.
type UpdateReferenceModule struct {
	logger    zerolog.Logger
	client    *http.Client
	formatter *FormatModule
}

// Returns a new UpdateReferenceModule.
func NewUpdateReferenceModule(logger zerolog.Logger, cmdName string) *UpdateReferenceModule {
	return &UpdateReferenceModule{
		logger:    logger.With().Str("module", "update-reference").Str("cmd", cmdName).Logger(),
		client:    &http.Client{Timeout: downloadTimeout},
		formatter: NewFormatModule(logger, cmdName),
	}
}

// Updates avis refs JSON file.
func (m *UpdateReferenceModule) Avis(ctx context.Context) error {
	return m.updateFiles(ctx, []refsFile{
		{url: avisModelsURL, path: avisModelsPath, fetch: fetchAvisModels, format: m.formatter.AvisModels},
	})
}

// Updates bifrost refs JSON files.
func (m *UpdateReferenceModule) Bifrost(ctx context.Context) error {
	return m.updateFiles(ctx, []refsFile{
		{url: bifrostDatasheetURL, path: bifrostDatasheetPath, fetch: fetchURL, format: m.formatter.BifrostDatasheet},
		{url: bifrostModelParametersURL, path: bifrostModelParametersPath, fetch: fetchURL, format: m.formatter.BifrostModelParameters},
	})
}

// Updates opencode refs JSON files.
func (m *UpdateReferenceModule) OpenCode(ctx context.Context) error {
	return m.updateFiles(ctx, []refsFile{
		{url: opencodeAPIURL, path: opencodeAPIPath, fetch: fetchURL, format: m.formatter.OpenCodeAPI},
		{url: opencodeModelsURL, path: opencodeModelsPath, fetch: fetchURL, format: m.formatter.OpenCodeModels},
	})
}

// Updates openrouter refs JSON file.
func (m *UpdateReferenceModule) OpenRouter(ctx context.Context) error {
	return m.updateFiles(ctx, []refsFile{
		{url: openrouterModelsURL, path: openrouterModelsPath, fetch: fetchOpenRouterModels, format: m.formatter.OpenRouterModels},
	})
}

// Downloads file and writes its fetched content, not yet formatted, to outputPath.
func (m *UpdateReferenceModule) downloadFile(ctx context.Context, file refsFile, outputPath string) error {
	m.logger.Info().Str("url", file.url).Msg("Downloading...")
	content, err := file.fetch(ctx, m.client, file.url)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", file.url, err)
	}
	m.logger.Info().Int("bytes", len(content)).Msg("Downloaded.")

	if err := os.WriteFile(outputPath, content, 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", outputPath, err)
	}
	return nil
}

// Removes downloadDir; a leftover does not affect the updated files, so failure is only a warning.
func (m *UpdateReferenceModule) removeDownloadDir(downloadDir string) {
	if err := os.RemoveAll(downloadDir); err != nil {
		m.logger.Warn().Err(err).Str("path", downloadDir).Msg("Failed to remove download directory.")
	}
}

// Downloads all files, then replaces the current ones with their reformatted content.
// Files are formatted from a temporary directory, so a failed or malformed download never overwrites a current one.
func (m *UpdateReferenceModule) updateFiles(ctx context.Context, files []refsFile) error {
	downloadDir, err := os.MkdirTemp("", "llm-db-refs-")
	if err != nil {
		return fmt.Errorf("failed to create download directory: %w", err)
	}
	defer m.removeDownloadDir(downloadDir)

	for _, file := range files {
		if err := m.downloadFile(ctx, file, filepath.Join(downloadDir, filepath.Base(file.path))); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := file.format(filepath.Join(downloadDir, filepath.Base(file.path)), file.path); err != nil {
			return err
		}
	}
	return nil
}

// Decorator to log error occurred when calling handlers.
func (m *UpdateReferenceModule) logError(err error) {
	logProgramError(m.logger, err)
}

// Returns all models of the paginated avis catalog at url as one JSON object keyed by model ID.
// Pages are requested until an empty one. A repeated model is an error, because it means the catalog
// shifted between pages or the offset is ignored, which would never reach an empty page.
func fetchAvisModels(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	var models rawObject
	seenIDs := make(map[string]bool)
	for offset := 0; ; offset += avisPageLimit {
		body, err := fetchURL(ctx, client, fmt.Sprintf("%s?limit=%d&offset=%d", url, avisPageLimit, offset))
		if err != nil {
			return nil, fmt.Errorf("failed to fetch models at offset %d: %w", offset, err)
		}
		pageModels, err := parseModelPage(body, avisModelIDKey)
		if err != nil {
			return nil, fmt.Errorf("failed to parse models at offset %d: %w", offset, err)
		}
		if len(pageModels) == 0 {
			break
		}

		for _, model := range pageModels {
			if seenIDs[model.key] {
				return nil, fmt.Errorf("model %s at offset %d is repeated", model.key, offset)
			}
			seenIDs[model.key] = true
		}
		models = append(models, pageModels...)
	}

	if len(models) == 0 {
		return nil, errors.New("catalog has no models")
	}
	return models.MarshalJSON()
}

// Returns all models of the openrouter catalog at url as one JSON object keyed by model ID.
// One request is enough: the API returns the full list unless a limit or an offset is given.
func fetchOpenRouterModels(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	body, err := fetchURL(ctx, client, url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch models: %w", err)
	}
	models, err := parseModelPage(body, openrouterModelIDKey)
	if err != nil {
		return nil, fmt.Errorf("failed to parse models: %w", err)
	}
	if len(models) == 0 {
		return nil, errors.New("catalog has no models")
	}
	return models.MarshalJSON()
}

// Returns the body of url; any status other than 200 is an error.
func fetchURL(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	return body, nil
}

// Moves the model ID of a catalog entry from its idKey field to the member key; other fields stay as they are.
func keyModel(entry json.RawMessage, idKey string) (rawMember, error) {
	var fields rawObject
	if err := json.Unmarshal(entry, &fields); err != nil {
		return rawMember{}, err
	}

	idIndex := slices.IndexFunc(fields, func(field rawMember) bool { return field.key == idKey })
	if idIndex < 0 {
		return rawMember{}, fmt.Errorf("missing %s", idKey)
	}
	var modelID string
	if err := json.Unmarshal(fields[idIndex].value, &modelID); err != nil {
		return rawMember{}, fmt.Errorf("failed to parse %s: %w", idKey, err)
	}
	if modelID == "" {
		return rawMember{}, fmt.Errorf("empty %s", idKey)
	}

	value, err := slices.Delete(fields, idIndex, idIndex+1).MarshalJSON()
	if err != nil {
		return rawMember{}, fmt.Errorf("failed to marshal model %s: %w", modelID, err)
	}
	return rawMember{key: modelID, value: value}, nil
}

// Parses one page of a catalog, which lists its models in "data", into members keyed by the idKey field.
// A page without "data" is an error, so it is never mistaken for the empty page that ends a paginated catalog.
func parseModelPage(body []byte, idKey string) (rawObject, error) {
	var page struct {
		Models []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, fmt.Errorf("failed to parse page: %w", err)
	}
	if page.Models == nil {
		return nil, errors.New("page has no data")
	}

	models := make(rawObject, 0, len(page.Models))
	for i, entry := range page.Models {
		model, err := keyModel(entry, idKey)
		if err != nil {
			return nil, fmt.Errorf("failed to parse model %d: %w", i, err)
		}
		models = append(models, model)
	}
	return models, nil
}

// Defines Cobra Command for UpdateReference module.
func UpdateReferenceCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "update-reference",
		Short: "Download and reformat refs JSON files.",
	}

	avisCmd := &cobra.Command{
		Use:   "avis",
		Short: "Update avis models.json from api.avis.net.",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			m := NewUpdateReferenceModule(logger, "avis")
			m.logError(m.Avis(cmd.Context()))
		},
	}
	rootCmd.AddCommand(avisCmd)

	bifrostCmd := &cobra.Command{
		Use:   "bifrost",
		Short: "Update bifrost datasheet.json and model-parameters.json from getbifrost.ai.",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			m := NewUpdateReferenceModule(logger, "bifrost")
			m.logError(m.Bifrost(cmd.Context()))
		},
	}
	rootCmd.AddCommand(bifrostCmd)

	opencodeCmd := &cobra.Command{
		Use:   "opencode",
		Short: "Update opencode api.json and models.json from models.dev.",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			m := NewUpdateReferenceModule(logger, "opencode")
			m.logError(m.OpenCode(cmd.Context()))
		},
	}
	rootCmd.AddCommand(opencodeCmd)

	openrouterCmd := &cobra.Command{
		Use:   "openrouter",
		Short: "Update openrouter models.json from openrouter.ai.",
		Run: func(cmd *cobra.Command, args []string) {
			logger := InitApp()
			m := NewUpdateReferenceModule(logger, "openrouter")
			m.logError(m.OpenRouter(cmd.Context()))
		},
	}
	rootCmd.AddCommand(openrouterCmd)
	return rootCmd
}

// refsFile is a refs JSON file with the source it is downloaded from, its fetcher and its formatter.
type refsFile struct {
	url    string
	path   string
	fetch  func(ctx context.Context, client *http.Client, url string) ([]byte, error)
	format func(inputPath, outputPath string) error
}
