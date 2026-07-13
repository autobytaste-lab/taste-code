// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/cli"
	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist"
	"github.com/autobytaste-lab/tastecode-go/internal/session/persist/configured"
	jsonlrepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/jsonl"
	sqliterepo "github.com/autobytaste-lab/tastecode-go/internal/session/persist/sqlite"
)

// runSessionPersistenceCommand implements the run session persistence command operation.
func runSessionPersistenceCommand(args []string, format cli.OutputFormat) error {
	subcommand := "status"
	if len(args) > 0 {
		subcommand = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := config.LoadFromDir(cwd)
	if err != nil {
		return err
	}
	sqlitePath := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd).SQLitePath(cwd)
	sessionID := ""
	outputPath := ""
	jsonlDataDir := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--sqlite-path":
			if i+1 >= len(args) {
				return fmt.Errorf("missing value for --sqlite-path")
			}
			sqlitePath = resolveWorkspacePath(cwd, args[i+1])
			i++
		case strings.HasPrefix(args[i], "--sqlite-path="):
			sqlitePath = resolveWorkspacePath(cwd, strings.TrimPrefix(args[i], "--sqlite-path="))
		case args[i] == "--session":
			if i+1 >= len(args) {
				return fmt.Errorf("missing value for --session")
			}
			sessionID = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--session="):
			sessionID = strings.TrimPrefix(args[i], "--session=")
		case args[i] == "--output" || args[i] == "-o":
			if i+1 >= len(args) {
				return fmt.Errorf("missing value for %s", args[i])
			}
			outputPath = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--output="):
			outputPath = strings.TrimPrefix(args[i], "--output=")
		case args[i] == "--jsonl-data-dir":
			if i+1 >= len(args) {
				return fmt.Errorf("missing value for --jsonl-data-dir")
			}
			jsonlDataDir = resolveWorkspacePath(cwd, args[i+1])
			i++
		case strings.HasPrefix(args[i], "--jsonl-data-dir="):
			jsonlDataDir = resolveWorkspacePath(cwd, strings.TrimPrefix(args[i], "--jsonl-data-dir="))
		case strings.HasPrefix(args[i], "-"):
			return fmt.Errorf("unknown session option: %s", args[i])
		default:
			if sessionID == "" {
				sessionID = args[i]
			} else if outputPath == "" && (subcommand == "export-jsonl" || subcommand == "export") {
				outputPath = args[i]
			} else {
				return fmt.Errorf("unexpected session argument: %s", args[i])
			}
		}
	}

	switch subcommand {
	case "", "status":
		resolver := configured.NewResolver(cfg.FeatureConfig.SessionPersistence, cwd)
		defer resolver.Close()
		repo, err := resolver.Repository(context.Background(), cwd)
		if err != nil {
			return err
		}
		summaries, err := repo.List(context.Background(), persist.ListSessionsQuery{WorkspaceRoot: cwd})
		if err != nil {
			return err
		}
		if format == cli.OutputJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":        "session_status",
				"backend":     resolver.Backend(),
				"sqlite_path": resolver.SQLitePath(cwd),
				"sessions":    len(summaries),
			})
		}
		fmt.Printf("Session persistence\n  Backend          %s\n  SQLite path      %s\n  Sessions         %d\n", resolver.Backend(), resolver.SQLitePath(cwd), len(summaries))
		return nil

	case "migrate", "import", "import-jsonl":
		jsonlRepo, err := jsonlrepo.FromCwd(cwd)
		if err != nil {
			return err
		}
		sqliteRepo, err := sqliterepo.Open(sqlitePath, cwd)
		if err != nil {
			return err
		}
		defer sqliteRepo.Close()
		result, err := sqliteRepo.ImportFrom(context.Background(), jsonlRepo, cwd)
		if err != nil {
			return err
		}
		if format == cli.OutputJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":        "session_migration",
				"from":        persist.BackendJSONL,
				"to":          persist.BackendSQLite,
				"sqlite_path": sqlitePath,
				"imported":    result.Imported,
				"skipped":     result.Skipped,
				"sources":     result.Sources,
			})
		}
		fmt.Printf("Session migration\n  From             jsonl\n  To               sqlite\n  SQLite path      %s\n  Imported         %d\n  Skipped          %d\n  Sources          %d\n", sqlitePath, result.Imported, result.Skipped, result.Sources)
		return nil

	case "restore", "restore-jsonl", "reverse-migrate", "export-all-jsonl":
		sqliteRepo, err := sqliterepo.Open(sqlitePath, cwd)
		if err != nil {
			return err
		}
		defer sqliteRepo.Close()
		var jsonlRepo *jsonlrepo.Repository
		if jsonlDataDir != "" {
			jsonlRepo, err = jsonlrepo.FromDataDir(jsonlDataDir, cwd)
		} else {
			jsonlRepo, err = jsonlrepo.FromCwd(cwd)
		}
		if err != nil {
			return err
		}
		result, err := restoreSessionsToJSONL(context.Background(), sqliteRepo, jsonlRepo, cwd)
		if err != nil {
			return err
		}
		target := "workspace jsonl store"
		if jsonlDataDir != "" {
			target = jsonlDataDir
		}
		if format == cli.OutputJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":           "session_restore_jsonl",
				"from":           persist.BackendSQLite,
				"to":             persist.BackendJSONL,
				"sqlite_path":    sqlitePath,
				"jsonl_data_dir": jsonlDataDir,
				"imported":       result.Imported,
				"skipped":        result.Skipped,
			})
		}
		fmt.Printf("Session restore\n  From             sqlite\n  To               jsonl\n  SQLite path      %s\n  JSONL target     %s\n  Imported         %d\n  Skipped          %d\n", sqlitePath, target, result.Imported, result.Skipped)
		return nil

	case "sources":
		if strings.TrimSpace(sessionID) == "" {
			return fmt.Errorf("usage: tastecode session sources <session-id> [--sqlite-path PATH]")
		}
		sqliteRepo, err := sqliterepo.Open(sqlitePath, cwd)
		if err != nil {
			return err
		}
		defer sqliteRepo.Close()
		sources, err := sqliteRepo.Sources(context.Background(), cwd, sessionID)
		if err != nil {
			return err
		}
		if format == cli.OutputJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":        "session_sources",
				"session_id":  sessionID,
				"sqlite_path": sqlitePath,
				"sources":     sources,
			})
		}
		fmt.Printf("Session sources\n  Session          %s\n  SQLite path      %s\n", sessionID, sqlitePath)
		if len(sources) == 0 {
			fmt.Println("  Sources          none")
			return nil
		}
		for _, source := range sources {
			fmt.Printf("  - %s %s\n", source.Backend, source.URI)
		}
		return nil

	case "export", "export-jsonl":
		if outputPath == "" {
			return fmt.Errorf("usage: tastecode session export-jsonl --session <id|latest> --output <file.jsonl>")
		}
		if sessionID == "" {
			sessionID = "latest"
		}
		sess, handle, _, err := loadSessionForExport(cwd, sessionID)
		if err != nil {
			return err
		}
		data, err := session.RenderExport(sess, session.ExportFormatJSONL)
		if err != nil {
			return err
		}
		if dir := filepath.Dir(outputPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		if err := os.WriteFile(outputPath, data, 0o644); err != nil {
			return err
		}
		if format == cli.OutputJSON {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"kind":       "session_export_jsonl",
				"session_id": sess.SessionID,
				"backend":    handle.Backend,
				"file":       outputPath,
				"messages":   len(sess.Messages),
			})
		}
		fmt.Printf("Session export\n  Format           jsonl\n  File             %s\n  Session          %s\n  Backend          %s\n  Messages         %d\n", outputPath, sess.SessionID, handle.Backend, len(sess.Messages))
		return nil
	default:
		return fmt.Errorf("unknown session subcommand %q; use status, migrate, restore-jsonl, sources, or export-jsonl", subcommand)
	}
}

type sessionRestoreResult struct {
	Imported int
	Skipped  int
}

// restoreSessionsToJSONL implements the restore sessions to jsonl operation.
func restoreSessionsToJSONL(ctx context.Context, source persist.Repository, target persist.Repository, workspaceRoot string) (sessionRestoreResult, error) {
	var result sessionRestoreResult
	if source == nil {
		return result, fmt.Errorf("source repository is nil")
	}
	if target == nil {
		return result, fmt.Errorf("target repository is nil")
	}
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	summaries, err := source.List(ctx, persist.ListSessionsQuery{WorkspaceRoot: workspaceRoot})
	if err != nil {
		return result, err
	}
	for _, summary := range summaries {
		id := strings.TrimSpace(summary.ID)
		if id == "" {
			result.Skipped++
			continue
		}
		loaded, err := source.Load(ctx, persist.SessionRef{ID: id})
		if err != nil {
			result.Skipped++
			continue
		}
		if loaded.Session == nil || strings.TrimSpace(loaded.Session.SessionID) == "" {
			result.Skipped++
			continue
		}
		handle := persist.SessionHandle{
			ID:            loaded.Session.SessionID,
			WorkspaceRoot: firstNonEmptyString(strings.TrimSpace(loaded.Session.WorkspaceRoot()), workspaceRoot),
			Backend:       persist.BackendJSONL,
		}
		if err := target.SaveSnapshot(ctx, handle, loaded.Session); err != nil {
			return result, err
		}
		result.Imported++
	}
	return result, nil
}

// resolveWorkspacePath implements the resolve workspace path operation.
func resolveWorkspacePath(cwd string, path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(cwd, path)
}
