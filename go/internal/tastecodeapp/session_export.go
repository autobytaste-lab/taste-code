// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
)

// resumeSession resumes a saved session with optional slash commands.
func resumeSession(sessionPath string, commands []string, format cli.OutputFormat) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	sess, handle, source, err := loadSessionForResume(cwd, sessionPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
		os.Exit(1)
	}
	if source == "" {
		source = strings.TrimSpace(handle.ID)
	}

	if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"restored","session_id":"%s","backend":"%s","path":"%s","message_count":%d}`+"\n",
			sess.SessionID, handle.Backend, source, sess.MessageCount())
	} else {
		fmt.Printf("Restored session from %s (%d messages).\n", source, sess.MessageCount())
	}

	if len(commands) == 0 {
		return
	}

	// For now, just report the commands that would be executed
	for _, cmd := range commands {
		fmt.Printf("  Would execute: %s\n", cmd)
	}
}

// loadSessionForResume implements the load session for resume operation.
func loadSessionForResume(cwd string, sessionReference string) (*session.Session, persist.SessionHandle, string, error) {
	reference := strings.TrimSpace(sessionReference)
	if reference == "" {
		reference = "latest"
	}
	if looksLikeSessionPath(reference) || filepath.IsAbs(reference) {
		if sess, path, ok := loadLegacySessionReference(reference); ok {
			return sess, persist.SessionHandle{
				ID:            sess.SessionID,
				WorkspaceRoot: sess.WorkspaceRoot(),
				Backend:       persist.BackendJSONL,
				URI:           path,
				Metadata:      map[string]string{"path": path},
			}, path, nil
		}
	}

	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return nil, persist.SessionHandle{}, "", err
	}
	resolver := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd)
	defer resolver.Close()
	repo, err := resolver.Repository(context.Background(), cwd)
	if err == nil {
		ref := sessionRefFromReference(reference, resolver.Backend())
		if ref.ID == "" && ref.Alias == "" && ref.URI == "" {
			ref.Alias = "latest"
		}
		if loaded, loadErr := repo.Load(context.Background(), ref); loadErr == nil {
			source := strings.TrimSpace(loaded.Handle.URI)
			if source == "" {
				source = strings.TrimSpace(loaded.Handle.ID)
			}
			return loaded.Session, loaded.Handle, source, nil
		} else {
			err = loadErr
		}
	}

	if sess, path, ok := loadLegacySessionReference(reference); ok {
		return sess, persist.SessionHandle{
			ID:            sess.SessionID,
			WorkspaceRoot: sess.WorkspaceRoot(),
			Backend:       persist.BackendJSONL,
			URI:           path,
			Metadata:      map[string]string{"path": path},
		}, path, nil
	}
	return nil, persist.SessionHandle{}, "", err
}

// loadSessionForExport implements the load session for export operation.
func loadSessionForExport(cwd string, sessionReference string) (*session.Session, persist.SessionHandle, string, error) {
	if sess, path, ok := loadLegacySessionReference(sessionReference); ok {
		return sess, persist.SessionHandle{ID: sess.SessionID, WorkspaceRoot: sess.WorkspaceRoot(), Backend: persist.BackendJSONL, URI: path, Metadata: map[string]string{"path": path}}, path, nil
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return nil, persist.SessionHandle{}, "", err
	}
	resolver := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd)
	defer resolver.Close()
	repo, err := resolver.Repository(context.Background(), cwd)
	if err != nil {
		return nil, persist.SessionHandle{}, "", err
	}
	ref := sessionRefFromReference(sessionReference, resolver.Backend())
	if ref.ID == "" && ref.Alias == "" && ref.URI == "" {
		ref.Alias = "latest"
	}
	loaded, err := repo.Load(context.Background(), ref)
	if err != nil {
		return nil, persist.SessionHandle{}, "", err
	}
	source := strings.TrimSpace(loaded.Handle.URI)
	if source == "" {
		source = strings.TrimSpace(loaded.Handle.ID)
	}
	return loaded.Session, loaded.Handle, source, nil
}

// loadLegacySessionReference implements the load legacy session reference operation.
func loadLegacySessionReference(sessionReference string) (*session.Session, string, bool) {
	configDir := findConfigDir()
	resolvedPath := strings.TrimSpace(sessionReference)
	if resolvedPath == "" {
		resolvedPath = "latest"
	}
	if isLatestSessionReference(resolvedPath) {
		latest, ok := latestLegacySessionPath(configDir)
		if !ok {
			return nil, "", false
		}
		resolvedPath = latest
	} else if !filepath.IsAbs(resolvedPath) {
		if !strings.HasSuffix(resolvedPath, ".jsonl") && !strings.HasSuffix(resolvedPath, ".json") {
			resolvedPath = filepath.Join(configDir, resolvedPath+".jsonl")
		} else {
			resolvedPath = filepath.Join(configDir, resolvedPath)
		}
	}
	if info, err := os.Stat(resolvedPath); err != nil || info.IsDir() {
		return nil, "", false
	}
	sess, err := session.LoadFromPath(resolvedPath)
	if err != nil {
		return nil, "", false
	}
	return sess, resolvedPath, true
}

// latestLegacySessionPath implements the latest legacy session path operation.
func latestLegacySessionPath(dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	var latestPath string
	var latestMod time.Time
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if latestPath == "" || info.ModTime().After(latestMod) {
			latestPath = filepath.Join(dir, entry.Name())
			latestMod = info.ModTime()
		}
	}
	return latestPath, latestPath != ""
}

// exportSession exports a session to markdown or text.
func exportSession(sessionReference string, outputPath string, format cli.OutputFormat) {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "working directory error: %v\n", err)
		os.Exit(1)
	}
	sess, handle, source, err := loadSessionForExport(cwd, sessionReference)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading session: %v\n", err)
		os.Exit(1)
	}

	exportFormat := session.ExportFormatMarkdown
	if outputPath != "" {
		exportFormat = session.InferExportFormat(outputPath, exportFormat)
	}
	exportData, err := session.RenderExport(sess, exportFormat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error rendering export: %v\n", err)
		os.Exit(1)
	}

	if outputPath != "" {
		if dir := filepath.Dir(outputPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				fmt.Fprintf(os.Stderr, "error creating export directory: %v\n", err)
				os.Exit(1)
			}
		}
		if err := os.WriteFile(outputPath, exportData, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "error writing export: %v\n", err)
			os.Exit(1)
		}
		if format == cli.OutputJSON {
			fmt.Printf(`{"kind":"export","session_id":"%s","file":"%s","format":"%s","messages":%d}`+"\n",
				sess.SessionID, outputPath, exportFormat, len(sess.Messages))
		} else {
			fmt.Printf("Export\n  Result           wrote %s transcript\n  File             %s\n  Session          %s\n  Messages         %d\n",
				exportFormat, outputPath, sess.SessionID, len(sess.Messages))
		}
	} else if format == cli.OutputJSON {
		fmt.Printf(`{"kind":"export","session_id":"%s","backend":"%s","file":"%s","messages":%d,"markdown":%s}`+"\n",
			sess.SessionID, handle.Backend, source, len(sess.Messages), jsonString(string(exportData)))
	} else {
		fmt.Print(string(exportData))
	}
}
