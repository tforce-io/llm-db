// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

const (
	opencodeAPIURL    = "https://models.dev/api.json"
	opencodeModelsURL = "https://models.dev/models.json"

	// Limits one whole download, body included; the largest refs file is about 8 MB.
	downloadTimeout = 2 * time.Minute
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

// Downloads opencode refs JSON files and replaces the current ones with their reformatted content.
// Files are formatted from a temporary directory, so a failed or malformed download never overwrites a current one.
func (m *UpdateReferenceModule) OpenCode(ctx context.Context) error {
	downloadDir, err := os.MkdirTemp("", "llm-db-opencode-")
	if err != nil {
		return fmt.Errorf("failed to create download directory: %w", err)
	}
	defer m.removeDownloadDir(downloadDir)

	apiDownloadPath := filepath.Join(downloadDir, "api.json")
	if err := m.downloadFile(ctx, opencodeAPIURL, apiDownloadPath); err != nil {
		return err
	}
	modelsDownloadPath := filepath.Join(downloadDir, "models.json")
	if err := m.downloadFile(ctx, opencodeModelsURL, modelsDownloadPath); err != nil {
		return err
	}

	if err := m.formatter.OpenCodeAPI(apiDownloadPath, opencodeAPIPath); err != nil {
		return err
	}
	return m.formatter.OpenCodeModels(modelsDownloadPath, opencodeModelsPath)
}

// Downloads url and writes its content verbatim to outputPath.
func (m *UpdateReferenceModule) downloadFile(ctx context.Context, url, outputPath string) error {
	m.logger.Info().Str("url", url).Msg("Downloading...")
	content, err := fetchURL(ctx, m.client, url)
	if err != nil {
		return fmt.Errorf("failed to download %s: %w", url, err)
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

// Decorator to log error occurred when calling handlers.
func (m *UpdateReferenceModule) logError(err error) {
	logProgramError(m.logger, err)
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

// Defines Cobra Command for UpdateReference module.
func UpdateReferenceCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "update-reference",
		Short: "Download and reformat refs JSON files.",
	}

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
	return rootCmd
}
