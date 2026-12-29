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
	bifrostDatasheetURL       = "https://getbifrost.ai/datasheet"
	bifrostModelParametersURL = "https://getbifrost.ai/datasheet/model-parameters"
	opencodeAPIURL            = "https://models.dev/api.json"
	opencodeModelsURL         = "https://models.dev/models.json"

	// Limits one whole download, body included; the largest refs file is about 30 MB.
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

// Updates bifrost refs JSON files.
func (m *UpdateReferenceModule) Bifrost(ctx context.Context) error {
	return m.updateFiles(ctx, []refsFile{
		{url: bifrostDatasheetURL, path: bifrostDatasheetPath, format: m.formatter.BifrostDatasheet},
		{url: bifrostModelParametersURL, path: bifrostModelParametersPath, format: m.formatter.BifrostModelParameters},
	})
}

// Updates opencode refs JSON files.
func (m *UpdateReferenceModule) OpenCode(ctx context.Context) error {
	return m.updateFiles(ctx, []refsFile{
		{url: opencodeAPIURL, path: opencodeAPIPath, format: m.formatter.OpenCodeAPI},
		{url: opencodeModelsURL, path: opencodeModelsPath, format: m.formatter.OpenCodeModels},
	})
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

// Downloads all files, then replaces the current ones with their reformatted content.
// Files are formatted from a temporary directory, so a failed or malformed download never overwrites a current one.
func (m *UpdateReferenceModule) updateFiles(ctx context.Context, files []refsFile) error {
	downloadDir, err := os.MkdirTemp("", "llm-db-refs-")
	if err != nil {
		return fmt.Errorf("failed to create download directory: %w", err)
	}
	defer m.removeDownloadDir(downloadDir)

	for _, file := range files {
		if err := m.downloadFile(ctx, file.url, filepath.Join(downloadDir, filepath.Base(file.path))); err != nil {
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
	return rootCmd
}

// refsFile is a refs JSON file with the source it is downloaded from and its formatter.
type refsFile struct {
	url    string
	path   string
	format func(inputPath, outputPath string) error
}
