# Standalone Codegraph MCP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `codegraph-mcp`, a standalone reusable stdio MCP server that TasteCode can consume like `tiktok-mcp`, with a repo registry, per-repo graph shards, local path indexing, code+docs graph nodes, and cross-repo lexical search.

**Architecture:** Add a new plugin-owned Go binary under `go/plugins/codegraph-mcp`. The server owns its own config, registry SQLite DB, per-repo shard SQLite DBs, parsers, indexer, query coordinator, MCP handlers, manifest, and tests; it does not import `go/internal/knowledgegraph`. MVP indexing is local-path only with reserved metadata for remote Git.

**Tech Stack:** Go 1.26, `github.com/mark3labs/mcp-go`, `modernc.org/sqlite`, standard library AST/token packages for Go, lightweight standard-library scanners for TypeScript/JavaScript/Python/Markdown MVP structural extraction, Go tests.

---

## File structure

Create a self-contained plugin tree mirroring the `tiktok-mcp` shape while keeping codegraph responsibilities split into focused files.

- Create: `go/plugins/codegraph-mcp/README.md` — usage, build, tool list, config, local-only MVP note.
- Create: `go/plugins/codegraph-mcp/plugin.json` — TasteCode plugin manifest and MCP server env settings.
- Create: `go/plugins/codegraph-mcp/main.go` — stdio server entrypoint.
- Create: `go/plugins/codegraph-mcp/config.go` — environment parsing and defaults.
- Create: `go/plugins/codegraph-mcp/response.go` — JSON MCP result helpers and structured errors.
- Create: `go/plugins/codegraph-mcp/types.go` — shared repo, node, edge, document, parser, index, query result types.
- Create: `go/plugins/codegraph-mcp/registry.go` — repo registry service and SQLite schema.
- Create: `go/plugins/codegraph-mcp/registry_test.go` — registry unit tests.
- Create: `go/plugins/codegraph-mcp/shard.go` — per-repo graph shard schema and read/write/search helpers.
- Create: `go/plugins/codegraph-mcp/shard_test.go` — shard unit tests.
- Create: `go/plugins/codegraph-mcp/discovery.go` — file walking, ignore rules, binary/size/secret skipping.
- Create: `go/plugins/codegraph-mcp/discovery_test.go` — discovery unit tests.
- Create: `go/plugins/codegraph-mcp/parser.go` — parser interface, parser registry, shared helpers.
- Create: `go/plugins/codegraph-mcp/parser_go.go` — Go parser.
- Create: `go/plugins/codegraph-mcp/parser_script.go` — TypeScript/JavaScript lightweight parser.
- Create: `go/plugins/codegraph-mcp/parser_python.go` — Python lightweight parser.
- Create: `go/plugins/codegraph-mcp/parser_markdown.go` — Markdown/docs parser.
- Create: `go/plugins/codegraph-mcp/parser_test.go` — parser fixture tests.
- Create: `go/plugins/codegraph-mcp/indexer.go` — repo indexing pipeline and atomic shard replacement.
- Create: `go/plugins/codegraph-mcp/indexer_test.go` — indexing integration tests with fixture repos.
- Create: `go/plugins/codegraph-mcp/query.go` — single-repo and cross-repo query coordinator.
- Create: `go/plugins/codegraph-mcp/query_test.go` — query and partial failure tests.
- Create: `go/plugins/codegraph-mcp/server.go` — runtime construction and MCP tool registration.
- Create: `go/plugins/codegraph-mcp/handlers.go` — MCP tool handlers.
- Create: `go/plugins/codegraph-mcp/server_test.go` — MCP handler tests and tool registration smoke tests.

Do not modify existing `go/internal/knowledgegraph` code in this plan. Reuse concepts, not package imports.

---

### Task 1: Plugin skeleton, config, and response helpers

**Files:**
- Create: `go/plugins/codegraph-mcp/main.go`
- Create: `go/plugins/codegraph-mcp/config.go`
- Create: `go/plugins/codegraph-mcp/response.go`
- Create: `go/plugins/codegraph-mcp/types.go`
- Create: `go/plugins/codegraph-mcp/README.md`
- Create: `go/plugins/codegraph-mcp/plugin.json`
- Test: `go/plugins/codegraph-mcp/config_test.go`

- [ ] **Step 1: Write failing config tests**

Create `go/plugins/codegraph-mcp/config_test.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewConfigFromEnvDefaults(t *testing.T) {
	t.Setenv("CODEGRAPH_DATA_DIR", "")
	t.Setenv("CODEGRAPH_ALLOWED_ROOTS", "")
	t.Setenv("CODEGRAPH_MAX_FILE_BYTES", "")
	t.Setenv("CODEGRAPH_INDEX_CONCURRENCY", "")
	t.Setenv("CODEGRAPH_QUERY_TIMEOUT", "")
	t.Setenv("CODEGRAPH_LOG_LEVEL", "")

	cfg, err := NewConfigFromEnv("0.1.0")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	if cfg.Version != "0.1.0" {
		t.Fatalf("Version = %q, want 0.1.0", cfg.Version)
	}
	if cfg.DataDir == "" {
		t.Fatalf("DataDir is empty")
	}
	if cfg.MaxFileBytes != 1_000_000 {
		t.Fatalf("MaxFileBytes = %d, want 1000000", cfg.MaxFileBytes)
	}
	if cfg.IndexConcurrency != 2 {
		t.Fatalf("IndexConcurrency = %d, want 2", cfg.IndexConcurrency)
	}
	if cfg.QueryTimeout != 10*time.Second {
		t.Fatalf("QueryTimeout = %v, want 10s", cfg.QueryTimeout)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
}

func TestNewConfigFromEnvCustomValues(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	rootA := filepath.Join(t.TempDir(), "a")
	rootB := filepath.Join(t.TempDir(), "b")
	if err := os.MkdirAll(rootA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(rootB, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CODEGRAPH_DATA_DIR", dataDir)
	t.Setenv("CODEGRAPH_ALLOWED_ROOTS", rootA+string(os.PathListSeparator)+rootB)
	t.Setenv("CODEGRAPH_MAX_FILE_BYTES", "2048")
	t.Setenv("CODEGRAPH_INDEX_CONCURRENCY", "4")
	t.Setenv("CODEGRAPH_QUERY_TIMEOUT", "3s")
	t.Setenv("CODEGRAPH_LOG_LEVEL", "debug")

	cfg, err := NewConfigFromEnv("dev")
	if err != nil {
		t.Fatalf("NewConfigFromEnv returned error: %v", err)
	}
	if cfg.DataDir != dataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, dataDir)
	}
	if len(cfg.AllowedRoots) != 2 {
		t.Fatalf("AllowedRoots len = %d, want 2", len(cfg.AllowedRoots))
	}
	if cfg.MaxFileBytes != 2048 || cfg.IndexConcurrency != 4 || cfg.QueryTimeout != 3*time.Second || cfg.LogLevel != "debug" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestNewConfigFromEnv' -count=1
```

Expected: FAIL because package/files do not exist or `NewConfigFromEnv` is undefined.

- [ ] **Step 3: Add skeleton types and config implementation**

Create `go/plugins/codegraph-mcp/types.go`:

```go
package main

import "time"

const (
	ServerName    = "codegraph-mcp"
	SchemaVersion = 1
)

type Config struct {
	Version          string
	DataDir          string
	AllowedRoots     []string
	MaxFileBytes     int64
	IndexConcurrency int
	QueryTimeout     time.Duration
	LogLevel         string
}

type RepoRecord struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	RootPath      string `json:"root_path"`
	RemoteURL     string `json:"remote_url,omitempty"`
	DefaultBranch string `json:"default_branch,omitempty"`
	ShardPath     string `json:"shard_path"`
	Status        string `json:"status"`
	LastIndexedAt string `json:"last_indexed_at,omitempty"`
	LastCommit    string `json:"last_commit,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	FileCount     int    `json:"file_count"`
	NodeCount     int    `json:"node_count"`
	EdgeCount     int    `json:"edge_count"`
	DocumentCount int    `json:"document_count"`
	SectionCount  int    `json:"section_count"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type Node struct {
	ID              int64   `json:"id"`
	Kind            string  `json:"kind"`
	Name            string  `json:"name"`
	QualifiedName   string  `json:"qualified_name"`
	Path            string  `json:"path"`
	Language        string  `json:"language,omitempty"`
	LineStart       int     `json:"line_start,omitempty"`
	LineEnd         int     `json:"line_end,omitempty"`
	Signature       string  `json:"signature,omitempty"`
	ParentQualified string  `json:"parent_qualified_name,omitempty"`
	Hash            string  `json:"hash,omitempty"`
	IsTest          bool    `json:"is_test,omitempty"`
	Confidence      float64 `json:"confidence,omitempty"`
}

type Edge struct {
	ID              int64   `json:"id"`
	Kind            string  `json:"kind"`
	SourceQualified string  `json:"source_qualified_name"`
	TargetQualified string  `json:"target_qualified_name"`
	Path            string  `json:"path,omitempty"`
	Line            int     `json:"line,omitempty"`
	Confidence      float64 `json:"confidence"`
	SourceParser    string  `json:"source_parser,omitempty"`
	Evidence        string  `json:"evidence,omitempty"`
}

type Document struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Title         string `json:"title"`
	QualifiedName string `json:"qualified_name"`
	Path          string `json:"path"`
	LineStart     int    `json:"line_start,omitempty"`
	LineEnd       int    `json:"line_end,omitempty"`
	Anchor        string `json:"anchor,omitempty"`
	TextExcerpt   string `json:"text_excerpt,omitempty"`
	DocType       string `json:"doc_type,omitempty"`
}

type Diagnostic struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
}

type ParsedFile struct {
	Path        string
	Language    string
	Hash        string
	Nodes       []Node
	Edges       []Edge
	Documents   []Document
	Diagnostics []Diagnostic
}
```

Create `go/plugins/codegraph-mcp/config.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func NewConfigFromEnv(version string) (Config, error) {
	dataDir := strings.TrimSpace(os.Getenv("CODEGRAPH_DATA_DIR"))
	if dataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return Config{}, err
		}
		dataDir = filepath.Join(base, "codegraph-mcp")
	}

	maxFileBytes := int64(1_000_000)
	if raw := strings.TrimSpace(os.Getenv("CODEGRAPH_MAX_FILE_BYTES")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return Config{}, err
		}
		maxFileBytes = parsed
	}

	concurrency := 2
	if raw := strings.TrimSpace(os.Getenv("CODEGRAPH_INDEX_CONCURRENCY")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return Config{}, err
		}
		if parsed > 0 {
			concurrency = parsed
		}
	}

	queryTimeout := 10 * time.Second
	if raw := strings.TrimSpace(os.Getenv("CODEGRAPH_QUERY_TIMEOUT")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, err
		}
		queryTimeout = parsed
	}

	logLevel := strings.TrimSpace(os.Getenv("CODEGRAPH_LOG_LEVEL"))
	if logLevel == "" {
		logLevel = "info"
	}

	return Config{
		Version:          version,
		DataDir:          dataDir,
		AllowedRoots:     splitPathList(os.Getenv("CODEGRAPH_ALLOWED_ROOTS")),
		MaxFileBytes:     maxFileBytes,
		IndexConcurrency: concurrency,
		QueryTimeout:     queryTimeout,
		LogLevel:         logLevel,
	}, nil
}

func splitPathList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := filepath.SplitList(raw)
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
```

- [ ] **Step 4: Add main and response helpers**

Create `go/plugins/codegraph-mcp/main.go`:

```go
package main

import (
	"fmt"
	"os"

	mcpserver "github.com/mark3labs/mcp-go/server"
)

var version = "0.1.0"

func main() {
	runtime, err := NewRuntimeFromEnv(version)
	if err != nil {
		fmt.Fprintf(os.Stderr, "codegraph MCP server config error: %v\n", err)
		os.Exit(1)
	}
	if err := mcpserver.ServeStdio(runtime.NewServer()); err != nil {
		fmt.Fprintf(os.Stderr, "codegraph MCP server error: %v\n", err)
		os.Exit(1)
	}
}
```

Create `go/plugins/codegraph-mcp/response.go`:

```go
package main

import (
	"encoding/json"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

type ErrorBody struct {
	Error StructuredError `json:"error"`
}

type StructuredError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func jsonResult(payload any, isError bool) (*mcp.CallToolResult, error) {
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	result := mcp.NewToolResultText(string(body))
	result.IsError = isError
	return result, nil
}

func errorResult(code, message string, details map[string]any) (*mcp.CallToolResult, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		code = "error"
	}
	return jsonResult(ErrorBody{Error: StructuredError{Code: code, Message: message, Details: details}}, true)
}
```

Create minimal `go/plugins/codegraph-mcp/server.go` so the package compiles:

```go
package main

import mcpserver "github.com/mark3labs/mcp-go/server"

type Runtime struct {
	cfg Config
}

func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	return NewRuntime(cfg), nil
}

func NewRuntime(cfg Config) *Runtime {
	return &Runtime{cfg: cfg}
}

func (r *Runtime) NewServer() *mcpserver.MCPServer {
	return mcpserver.NewMCPServer(ServerName, r.cfg.Version, mcpserver.WithToolCapabilities(false), mcpserver.WithRecovery())
}
```

- [ ] **Step 5: Add README and plugin manifest**

Create `go/plugins/codegraph-mcp/README.md`:

```markdown
# Codegraph MCP

Standalone Go stdio MCP server for local multi-repo code and documentation knowledge graphs.

MVP scope:

- local repository paths only
- registry SQLite database
- one SQLite graph shard per repo
- Go, TypeScript/JavaScript, Python, and Markdown/docs structural indexing
- cross-repo lexical search by fan-out across shards

Build:

```sh
go build -o plugins/codegraph-mcp/bin/codegraph-mcp ./plugins/codegraph-mcp
```

Environment:

- `CODEGRAPH_DATA_DIR`: registry and shard location
- `CODEGRAPH_ALLOWED_ROOTS`: optional path-list allowlist
- `CODEGRAPH_MAX_FILE_BYTES`: default `1000000`
- `CODEGRAPH_INDEX_CONCURRENCY`: default `2`
- `CODEGRAPH_QUERY_TIMEOUT`: default `10s`
- `CODEGRAPH_LOG_LEVEL`: default `info`
```

Create `go/plugins/codegraph-mcp/plugin.json`:

```json
{
  "manifestVersion": 2,
  "name": "codegraph-mcp",
  "displayName": "Codegraph MCP",
  "version": "0.1.0",
  "description": "Plugin-owned Go stdio MCP server for local multi-repo code and documentation knowledge graphs.",
  "permissions": ["read", "write", "execute"],
  "defaultEnabled": false,
  "mcpServers": {
    "codegraph": {
      "transport": "stdio",
      "command": "./bin/codegraph-mcp",
      "args": [],
      "stdio_framing": "line",
      "env": {
        "CODEGRAPH_DATA_DIR": {
          "secret": false,
          "required": false,
          "value": "${HOME}/.config/codegraph-mcp",
          "prompt": "Directory used for the registry database and per-repo graph shards."
        },
        "CODEGRAPH_ALLOWED_ROOTS": {
          "secret": false,
          "required": false,
          "value": "",
          "prompt": "Optional path-list allowlist for repository roots. Empty allows any readable local path."
        },
        "CODEGRAPH_MAX_FILE_BYTES": {
          "secret": false,
          "required": false,
          "value": "1000000",
          "prompt": "Maximum source or documentation file size to index."
        },
        "CODEGRAPH_INDEX_CONCURRENCY": {
          "secret": false,
          "required": false,
          "value": "2",
          "prompt": "Maximum number of repos to index concurrently."
        },
        "CODEGRAPH_QUERY_TIMEOUT": {
          "secret": false,
          "required": false,
          "value": "10s",
          "prompt": "Per-query timeout."
        }
      },
      "smokeTests": [
        {
          "name": "status",
          "tool": "codegraph_status",
          "input": {},
          "expect": {"success": true, "nonEmpty": true}
        }
      ],
      "defaultToolsets": ["repos", "index", "query", "architecture", "export"],
      "toolsets": [
        {"name": "repos", "description": "Add, list, inspect, and remove local repository registrations.", "default": true},
        {"name": "index", "description": "Index registered repositories and inspect indexing status.", "default": true},
        {"name": "query", "description": "Search and query repo graph shards.", "default": true},
        {"name": "architecture", "description": "Summarize repository architecture and maps.", "default": true},
        {"name": "export", "description": "Export graph or registry data.", "default": true}
      ]
    }
  }
}
```

- [ ] **Step 6: Run tests and build**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestNewConfigFromEnv' -count=1
go build ./plugins/codegraph-mcp
```

Expected: PASS and build succeeds.

- [ ] **Step 7: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp
git commit -m "feat: add codegraph mcp plugin skeleton"
```

---

### Task 2: Registry SQLite service

**Files:**
- Modify: `go/plugins/codegraph-mcp/types.go`
- Create: `go/plugins/codegraph-mcp/registry.go`
- Test: `go/plugins/codegraph-mcp/registry_test.go`

- [ ] **Step 1: Write failing registry tests**

Create `go/plugins/codegraph-mcp/registry_test.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryAddListShowRemove(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatalf("OpenRegistry: %v", err)
	}
	defer registry.Close()

	added, err := registry.AddRepo(AddRepoInput{Name: "sample", Path: repoRoot, RemoteURL: "https://example.test/repo.git", DefaultBranch: "main"})
	if err != nil {
		t.Fatalf("AddRepo: %v", err)
	}
	if added.ID == "" || added.Name != "sample" || added.RootPath != repoRoot || added.Status != "new" {
		t.Fatalf("unexpected added repo: %+v", added)
	}
	if added.ShardPath == "" {
		t.Fatalf("ShardPath is empty")
	}

	listed, err := registry.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != added.ID {
		t.Fatalf("listed = %+v, want added repo", listed)
	}

	shown, err := registry.FindRepo(added.ID)
	if err != nil {
		t.Fatalf("FindRepo by id: %v", err)
	}
	if shown.Name != "sample" {
		t.Fatalf("shown.Name = %q", shown.Name)
	}
	shownByName, err := registry.FindRepo("sample")
	if err != nil {
		t.Fatalf("FindRepo by name: %v", err)
	}
	if shownByName.ID != added.ID {
		t.Fatalf("shownByName.ID = %q, want %q", shownByName.ID, added.ID)
	}

	removed, err := registry.RemoveRepo("sample", false)
	if err != nil {
		t.Fatalf("RemoveRepo: %v", err)
	}
	if removed.ID != added.ID {
		t.Fatalf("removed.ID = %q, want %q", removed.ID, added.ID)
	}
	listed, err = registry.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos after remove: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("repo was not removed: %+v", listed)
	}
}

func TestRegistryRejectsDuplicateName(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	registry, err := OpenRegistry(dataDir)
	if err != nil {
		t.Fatalf("OpenRegistry: %v", err)
	}
	defer registry.Close()
	if _, err := registry.AddRepo(AddRepoInput{Name: "dup", Path: repoRoot}); err != nil {
		t.Fatalf("first AddRepo: %v", err)
	}
	if _, err := registry.AddRepo(AddRepoInput{Name: "dup", Path: repoRoot}); err == nil {
		t.Fatalf("second AddRepo succeeded, want duplicate error")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestRegistry' -count=1
```

Expected: FAIL because `OpenRegistry` and related types are undefined.

- [ ] **Step 3: Add registry input types**

Append to `go/plugins/codegraph-mcp/types.go`:

```go
type AddRepoInput struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	RemoteURL     string `json:"remote_url,omitempty"`
	DefaultBranch string `json:"default_branch,omitempty"`
	Index         bool   `json:"index,omitempty"`
}

type StatusCounts struct {
	RepoCount      int `json:"repo_count"`
	StaleRepoCount int `json:"stale_repo_count"`
	FailedRepoCount int `json:"failed_repo_count"`
	TotalFiles     int `json:"total_files"`
}
```

- [ ] **Step 4: Implement registry schema and CRUD**

Create `go/plugins/codegraph-mcp/registry.go`:

```go
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Registry struct {
	dataDir string
	db      *sql.DB
}

func OpenRegistry(dataDir string) (*Registry, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("dataDir is required")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dataDir, "registry.db"))
	if err != nil {
		return nil, err
	}
	r := &Registry{dataDir: dataDir, db: db}
	if err := r.applySchema(); err != nil {
		db.Close()
		return nil, err
	}
	return r, nil
}

func (r *Registry) Close() error { return r.db.Close() }

func (r *Registry) applySchema() error {
	_, err := r.db.Exec(`
CREATE TABLE IF NOT EXISTS repos (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  root_path TEXT NOT NULL,
  remote_url TEXT NOT NULL DEFAULT '',
  default_branch TEXT NOT NULL DEFAULT '',
  shard_path TEXT NOT NULL,
  status TEXT NOT NULL,
  last_indexed_at TEXT NOT NULL DEFAULT '',
  last_commit TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT '',
  file_count INTEGER NOT NULL DEFAULT 0,
  node_count INTEGER NOT NULL DEFAULT 0,
  edge_count INTEGER NOT NULL DEFAULT 0,
  document_count INTEGER NOT NULL DEFAULT 0,
  section_count INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_repos_name ON repos(name);
CREATE INDEX IF NOT EXISTS idx_repos_status ON repos(status);
`)
	return err
}

func (r *Registry) AddRepo(input AddRepoInput) (RepoRecord, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return RepoRecord{}, errors.New("name is required")
	}
	root, err := filepath.Abs(strings.TrimSpace(input.Path))
	if err != nil {
		return RepoRecord{}, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return RepoRecord{}, fmt.Errorf("path_not_readable: %w", err)
	}
	if !info.IsDir() {
		return RepoRecord{}, fmt.Errorf("path_not_directory: %s", root)
	}
	id := slug(name)
	if id == "" {
		id = fmt.Sprintf("repo-%d", time.Now().UnixNano())
	}
	shardPath := filepath.Join(r.dataDir, "repos", id, "graph.db")
	now := time.Now().UTC().Format(time.RFC3339)
	repo := RepoRecord{ID: id, Name: name, RootPath: root, RemoteURL: strings.TrimSpace(input.RemoteURL), DefaultBranch: strings.TrimSpace(input.DefaultBranch), ShardPath: shardPath, Status: "new", CreatedAt: now, UpdatedAt: now}
	_, err = r.db.Exec(`INSERT INTO repos (id, name, root_path, remote_url, default_branch, shard_path, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, repo.ID, repo.Name, repo.RootPath, repo.RemoteURL, repo.DefaultBranch, repo.ShardPath, repo.Status, repo.CreatedAt, repo.UpdatedAt)
	if err != nil {
		return RepoRecord{}, err
	}
	return repo, nil
}

func (r *Registry) ListRepos() ([]RepoRecord, error) {
	rows, err := r.db.Query(`SELECT id, name, root_path, remote_url, default_branch, shard_path, status, last_indexed_at, last_commit, last_error, file_count, node_count, edge_count, document_count, section_count, created_at, updated_at FROM repos ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var repos []RepoRecord
	for rows.Next() {
		repo, err := scanRepo(rows)
		if err != nil {
			return nil, err
		}
		repos = append(repos, repo)
	}
	return repos, rows.Err()
}

func (r *Registry) FindRepo(idOrName string) (RepoRecord, error) {
	row := r.db.QueryRow(`SELECT id, name, root_path, remote_url, default_branch, shard_path, status, last_indexed_at, last_commit, last_error, file_count, node_count, edge_count, document_count, section_count, created_at, updated_at FROM repos WHERE id = ? OR name = ? LIMIT 1`, idOrName, idOrName)
	repo, err := scanRepo(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return RepoRecord{}, fmt.Errorf("repo_not_found: %s", idOrName)
		}
		return RepoRecord{}, err
	}
	return repo, nil
}

func (r *Registry) RemoveRepo(idOrName string, deleteShard bool) (RepoRecord, error) {
	repo, err := r.FindRepo(idOrName)
	if err != nil {
		return RepoRecord{}, err
	}
	if _, err := r.db.Exec(`DELETE FROM repos WHERE id = ?`, repo.ID); err != nil {
		return RepoRecord{}, err
	}
	if deleteShard {
		_ = os.Remove(repo.ShardPath)
	}
	return repo, nil
}

func (r *Registry) UpdateRepoStatus(repo RepoRecord) error {
	repo.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	_, err := r.db.Exec(`UPDATE repos SET status = ?, last_indexed_at = ?, last_commit = ?, last_error = ?, file_count = ?, node_count = ?, edge_count = ?, document_count = ?, section_count = ?, updated_at = ? WHERE id = ?`, repo.Status, repo.LastIndexedAt, repo.LastCommit, repo.LastError, repo.FileCount, repo.NodeCount, repo.EdgeCount, repo.DocumentCount, repo.SectionCount, repo.UpdatedAt, repo.ID)
	return err
}

type repoScanner interface { Scan(dest ...any) error }

func scanRepo(row repoScanner) (RepoRecord, error) {
	var repo RepoRecord
	err := row.Scan(&repo.ID, &repo.Name, &repo.RootPath, &repo.RemoteURL, &repo.DefaultBranch, &repo.ShardPath, &repo.Status, &repo.LastIndexedAt, &repo.LastCommit, &repo.LastError, &repo.FileCount, &repo.NodeCount, &repo.EdgeCount, &repo.DocumentCount, &repo.SectionCount, &repo.CreatedAt, &repo.UpdatedAt)
	return repo, err
}

var slugInvalid = regexp.MustCompile(`[^a-z0-9._-]+`)

func slug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = slugInvalid.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-._")
	return value
}
```

- [ ] **Step 5: Run registry tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestRegistry' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/types.go go/plugins/codegraph-mcp/registry.go go/plugins/codegraph-mcp/registry_test.go
git commit -m "feat: add codegraph repo registry"
```

---

### Task 3: Shard storage with FTS search

**Files:**
- Modify: `go/plugins/codegraph-mcp/types.go`
- Create: `go/plugins/codegraph-mcp/shard.go`
- Test: `go/plugins/codegraph-mcp/shard_test.go`

- [ ] **Step 1: Write failing shard tests**

Create `go/plugins/codegraph-mcp/shard_test.go`:

```go
package main

import (
	"path/filepath"
	"testing"
)

func TestShardReplaceAndSearch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "graph.db")
	shard, err := OpenShard(path)
	if err != nil {
		t.Fatalf("OpenShard: %v", err)
	}
	defer shard.Close()
	graph := GraphData{
		Files: []FileRecord{{Path: "main.go", Language: "go", Hash: "abc", Size: 12}},
		Nodes: []Node{{Kind: "function", Name: "Serve", QualifiedName: "main.Serve", Path: "main.go", Language: "go", LineStart: 3, LineEnd: 9, Signature: "func Serve()"}},
		Edges: []Edge{{Kind: "CONTAINS", SourceQualified: "file:main.go", TargetQualified: "main.Serve", Path: "main.go", Confidence: 1, SourceParser: "go"}},
		Documents: []Document{{Kind: "document", Title: "README", QualifiedName: "doc:README.md", Path: "README.md", TextExcerpt: "Serve starts the system", DocType: "markdown"}},
	}
	if err := shard.Replace(graph); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	stats, err := shard.Stats()
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if stats.NodeCount != 1 || stats.EdgeCount != 1 || stats.DocumentCount != 1 || stats.FileCount != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	results, err := shard.Search("Serve", SearchOptions{MaxResults: 10})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("Search returned no results")
	}
	if results[0].RepoID != "" {
		t.Fatalf("shard search should not attach repo id before coordinator: %+v", results[0])
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestShard' -count=1
```

Expected: FAIL because shard types are undefined.

- [ ] **Step 3: Add shard-related types**

Append to `go/plugins/codegraph-mcp/types.go`:

```go
type FileRecord struct {
	Path     string `json:"path"`
	Language string `json:"language"`
	Hash     string `json:"hash"`
	Size     int64  `json:"size"`
	IsTest   bool   `json:"is_test,omitempty"`
}

type GraphData struct {
	Files       []FileRecord  `json:"files"`
	Nodes       []Node        `json:"nodes"`
	Edges       []Edge        `json:"edges"`
	Documents   []Document    `json:"documents"`
	Diagnostics []Diagnostic  `json:"diagnostics,omitempty"`
}

type ShardStats struct {
	FileCount     int `json:"file_count"`
	NodeCount     int `json:"node_count"`
	EdgeCount     int `json:"edge_count"`
	DocumentCount int `json:"document_count"`
	SectionCount  int `json:"section_count"`
}

type SearchOptions struct {
	Repos      []string `json:"repos,omitempty"`
	Kinds      []string `json:"kinds,omitempty"`
	Languages  []string `json:"languages,omitempty"`
	MaxResults int      `json:"max_results,omitempty"`
}

type SearchHit struct {
	RepoID        string  `json:"repo_id,omitempty"`
	RepoName      string  `json:"repo_name,omitempty"`
	Kind          string  `json:"kind"`
	Name          string  `json:"name"`
	QualifiedName string  `json:"qualified_name"`
	Path          string  `json:"path"`
	Language      string  `json:"language,omitempty"`
	LineStart     int     `json:"line_start,omitempty"`
	LineEnd       int     `json:"line_end,omitempty"`
	Excerpt       string  `json:"excerpt,omitempty"`
	Score         float64 `json:"score"`
}
```

- [ ] **Step 4: Implement shard schema, replace, stats, and search**

Create `go/plugins/codegraph-mcp/shard.go` with schema tables: `metadata`, `files`, `nodes`, `edges`, `documents`, `parser_diagnostics`, `nodes_fts`, `docs_fts`. Use `CREATE VIRTUAL TABLE IF NOT EXISTS ... USING fts5(...)`. Use `DELETE` then insert inside a transaction for `Replace`.

Required function signatures:

```go
func OpenShard(path string) (*Shard, error)
func (s *Shard) Close() error
func (s *Shard) Replace(graph GraphData) error
func (s *Shard) Stats() (ShardStats, error)
func (s *Shard) Search(query string, opts SearchOptions) ([]SearchHit, error)
```

Implement `Search` as a bounded FTS query over both nodes and docs. Return node hits and document hits in one slice, sorted by SQLite rank order first and capped by `MaxResults` with default 20.

- [ ] **Step 5: Run shard tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestShard' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/types.go go/plugins/codegraph-mcp/shard.go go/plugins/codegraph-mcp/shard_test.go
git commit -m "feat: add codegraph shard storage"
```

---

### Task 4: File discovery and safety filters

**Files:**
- Create: `go/plugins/codegraph-mcp/discovery.go`
- Test: `go/plugins/codegraph-mcp/discovery_test.go`

- [ ] **Step 1: Write failing discovery tests**

Create `go/plugins/codegraph-mcp/discovery_test.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverFilesSkipsSecretsBuildOutputsAndOversizedFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"main.go": "package main\nfunc main() {}\n",
		"README.md": "# Project\n",
		".env": "TOKEN=secret\n",
		"dist/app.js": "console.log('built')\n",
		"node_modules/pkg/index.js": "module.exports = {}\n",
		"src/app.ts": "export function app() {}\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	largePath := filepath.Join(root, "large.py")
	if err := os.WriteFile(largePath, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	candidates, diagnostics, err := DiscoverFiles(root, DiscoverOptions{MaxFileBytes: 5})
	if err != nil {
		t.Fatalf("DiscoverFiles: %v", err)
	}
	if len(diagnostics) == 0 {
		t.Fatalf("expected diagnostics for skipped oversized file")
	}
	got := map[string]bool{}
	for _, candidate := range candidates {
		got[candidate.RelPath] = true
	}
	if !got["README.md"] {
		t.Fatalf("README.md not discovered: %+v", got)
	}
	if got[".env"] || got["dist/app.js"] || got["node_modules/pkg/index.js"] || got["large.py"] {
		t.Fatalf("unsafe files were discovered: %+v", got)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestDiscoverFiles' -count=1
```

Expected: FAIL because discovery types/functions are undefined.

- [ ] **Step 3: Implement discovery**

Create `go/plugins/codegraph-mcp/discovery.go` with:

```go
type DiscoverOptions struct {
	MaxFileBytes int64
	Include      []string
	Exclude      []string
}

type FileCandidate struct {
	Root     string
	RelPath  string
	AbsPath  string
	Language string
	Size     int64
	IsTest   bool
}

func DiscoverFiles(root string, opts DiscoverOptions) ([]FileCandidate, []Diagnostic, error)
```

Rules:

- Skip directories: `.git`, `node_modules`, `vendor`, `dist`, `build`, `target`, `.next`, `.cache`, `coverage`, `__pycache__`.
- Skip files named `.env`, `.env.local`, `.env.production`, `id_rsa`, `id_ed25519`, or ending in `.pem`, `.key`, `.p12`.
- Skip files larger than `MaxFileBytes` and add diagnostic `{Code:"file_too_large"}`.
- Classify extensions: `.go` = `go`, `.ts`/`.tsx` = `typescript`, `.js`/`.jsx` = `javascript`, `.py` = `python`, `.md`/`.mdx` = `markdown`.
- Return only supported languages.

- [ ] **Step 4: Run discovery tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestDiscoverFiles' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/discovery.go go/plugins/codegraph-mcp/discovery_test.go
git commit -m "feat: add codegraph file discovery"
```

---

### Task 5: Parser interface and MVP parsers

**Files:**
- Create: `go/plugins/codegraph-mcp/parser.go`
- Create: `go/plugins/codegraph-mcp/parser_go.go`
- Create: `go/plugins/codegraph-mcp/parser_script.go`
- Create: `go/plugins/codegraph-mcp/parser_python.go`
- Create: `go/plugins/codegraph-mcp/parser_markdown.go`
- Test: `go/plugins/codegraph-mcp/parser_test.go`

- [ ] **Step 1: Write failing parser tests**

Create `go/plugins/codegraph-mcp/parser_test.go` with tests that parse in-memory fixture files written to temp dirs. Include one test per language:

```go
package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGoParserEmitsPackageFunctionAndImport(t *testing.T) {
	candidate := writeCandidate(t, "main.go", "go", "package main\n\nimport \"fmt\"\n\nfunc Serve() { fmt.Println(\"ok\") }\n")
	parsed, err := NewGoParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "function", "Serve")
	assertEdge(t, parsed.Edges, "IMPORTS")
}

func TestScriptParserEmitsImportsClassesAndFunctions(t *testing.T) {
	candidate := writeCandidate(t, "src/app.ts", "typescript", "import {x} from './x';\nexport class App {}\nexport function start() { return x; }\n")
	parsed, err := NewScriptParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "class", "App")
	assertNode(t, parsed.Nodes, "function", "start")
	assertEdge(t, parsed.Edges, "IMPORTS")
}

func TestPythonParserEmitsImportsClassesAndFunctions(t *testing.T) {
	candidate := writeCandidate(t, "pkg/app.py", "python", "import os\nclass App:\n    def run(self):\n        return os.getcwd()\n")
	parsed, err := NewPythonParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertNode(t, parsed.Nodes, "class", "App")
	assertNode(t, parsed.Nodes, "method", "run")
	assertEdge(t, parsed.Edges, "IMPORTS")
}

func TestMarkdownParserEmitsDocumentSectionsAndMentions(t *testing.T) {
	candidate := writeCandidate(t, "README.md", "markdown", "# Project\n\nSee `pkg/app.py` and Serve for details.\n\n## Usage\nRun it.\n")
	parsed, err := NewMarkdownParser().Parse(context.Background(), RepoRecord{Name: "repo"}, candidate)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(parsed.Documents) < 2 {
		t.Fatalf("documents = %+v, want document plus section", parsed.Documents)
	}
	assertEdge(t, parsed.Edges, "HAS_SECTION")
	assertEdge(t, parsed.Edges, "MENTIONS_PATH")
}

func writeCandidate(t *testing.T, rel, language, content string) FileCandidate {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil { t.Fatal(err) }
	return FileCandidate{Root: root, RelPath: rel, AbsPath: path, Language: language, Size: int64(len(content))}
}

func assertNode(t *testing.T, nodes []Node, kind, name string) {
	t.Helper()
	for _, node := range nodes {
		if node.Kind == kind && node.Name == name { return }
	}
	t.Fatalf("missing node kind=%s name=%s in %+v", kind, name, nodes)
}

func assertEdge(t *testing.T, edges []Edge, kind string) {
	t.Helper()
	for _, edge := range edges {
		if edge.Kind == kind { return }
	}
	t.Fatalf("missing edge kind=%s in %+v", kind, edges)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'Test.*Parser' -count=1
```

Expected: FAIL because parser constructors are undefined.

- [ ] **Step 3: Implement parser interface and registry**

Create `go/plugins/codegraph-mcp/parser.go`:

```go
package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Parser interface {
	Language() string
	CanParse(file FileCandidate) bool
	Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error)
}

func DefaultParsers() []Parser {
	return []Parser{NewGoParser(), NewScriptParser(), NewPythonParser(), NewMarkdownParser()}
}

func readFileForParse(file FileCandidate) ([]byte, string, error) {
	body, err := os.ReadFile(file.AbsPath)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(body)
	return body, fmt.Sprintf("%x", sum[:]), nil
}

func qname(parts ...string) string {
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.Trim(strings.TrimSpace(part), ".")
		if part != "" { cleaned = append(cleaned, part) }
	}
	return strings.Join(cleaned, ".")
}

func pathQualified(kind, rel string) string {
	return kind + ":" + filepath.ToSlash(rel)
}
```

- [ ] **Step 4: Implement Go parser**

Create `go/plugins/codegraph-mcp/parser_go.go` using `go/parser`, `go/ast`, and `go/token`. Emit file, package, type, function, method nodes; `CONTAINS` edges; `IMPORTS` edges for imports; lightweight `CALLS` edges for selector/call identifiers when the callee name is locally resolvable.

Required constructor:

```go
func NewGoParser() Parser
```

- [ ] **Step 5: Implement TypeScript/JavaScript parser**

Create `go/plugins/codegraph-mcp/parser_script.go` with a line-oriented scanner using regular expressions for MVP structural fidelity:

- imports: `import ... from 'x'`, `import 'x'`, `require('x')`
- classes: `class Name`
- functions: `function name`, `export function name`, `const name = (...) =>`, `export const name = (...) =>`
- methods inside a class when a line starts with `name(` or `async name(` inside class braces

Required constructor:

```go
func NewScriptParser() Parser
```

- [ ] **Step 6: Implement Python parser**

Create `go/plugins/codegraph-mcp/parser_python.go` with a line-oriented scanner:

- imports: `import x`, `from x import y`
- classes: `class Name`
- functions: `def name`
- methods: indented `def name` while inside a class block

Required constructor:

```go
func NewPythonParser() Parser
```

- [ ] **Step 7: Implement Markdown parser**

Create `go/plugins/codegraph-mcp/parser_markdown.go` with a scanner that emits:

- one `document` record for the file
- one `section` document per heading
- `HAS_SECTION` edges
- `MENTIONS_PATH` edges for backticked or bare strings that look like supported repo paths
- `MENTIONS_SYMBOL` edges for backticked identifiers that do not look like paths
- `REFERENCES_DOC` edges for Markdown links ending in `.md` or `.mdx`

Required constructor:

```go
func NewMarkdownParser() Parser
```

- [ ] **Step 8: Run parser tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'Test.*Parser' -count=1
```

Expected: PASS.

- [ ] **Step 9: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/parser*.go go/plugins/codegraph-mcp/parser_test.go
git commit -m "feat: add codegraph mvp parsers"
```

---

### Task 6: Indexer pipeline and registry status updates

**Files:**
- Create: `go/plugins/codegraph-mcp/indexer.go`
- Test: `go/plugins/codegraph-mcp/indexer_test.go`

- [ ] **Step 1: Write failing indexer test**

Create `go/plugins/codegraph-mcp/indexer_test.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIndexerIndexesRepoIntoShardAndUpdatesRegistry(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repoRoot, 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(repoRoot, "main.go"), []byte("package main\nfunc Serve() {}\n"), 0o644); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(repoRoot, "README.md"), []byte("# Repo\nSee `main.go`.\n"), 0o644); err != nil { t.Fatal(err) }

	registry, err := OpenRegistry(dataDir)
	if err != nil { t.Fatal(err) }
	defer registry.Close()
	repo, err := registry.AddRepo(AddRepoInput{Name: "repo", Path: repoRoot})
	if err != nil { t.Fatal(err) }

	indexer := NewIndexer(registry, IndexerOptions{MaxFileBytes: 1_000_000, Parsers: DefaultParsers()})
	result, err := indexer.IndexRepo("repo", false)
	if err != nil { t.Fatalf("IndexRepo: %v", err) }
	if result.Repo.ID != repo.ID || result.FileCount != 2 || result.NodeCount == 0 || result.DocumentCount == 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	updated, err := registry.FindRepo("repo")
	if err != nil { t.Fatal(err) }
	if updated.Status != "indexed" || updated.LastIndexedAt == "" {
		t.Fatalf("registry not updated: %+v", updated)
	}
	shard, err := OpenShard(updated.ShardPath)
	if err != nil { t.Fatal(err) }
	defer shard.Close()
	hits, err := shard.Search("Serve", SearchOptions{MaxResults: 5})
	if err != nil { t.Fatal(err) }
	if len(hits) == 0 { t.Fatalf("indexed shard has no Serve hit") }
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestIndexer' -count=1
```

Expected: FAIL because `NewIndexer` is undefined.

- [ ] **Step 3: Implement indexer types and pipeline**

Create `go/plugins/codegraph-mcp/indexer.go`:

```go
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type IndexerOptions struct {
	MaxFileBytes int64
	Parsers      []Parser
}

type IndexResult struct {
	Repo          RepoRecord   `json:"repo"`
	FileCount     int          `json:"file_count"`
	NodeCount     int          `json:"node_count"`
	EdgeCount     int          `json:"edge_count"`
	DocumentCount int          `json:"document_count"`
	SectionCount  int          `json:"section_count"`
	DurationMS    int64        `json:"duration_ms"`
	Warnings      []Diagnostic `json:"warnings,omitempty"`
}

type Indexer struct {
	registry *Registry
	opts     IndexerOptions
}

func NewIndexer(registry *Registry, opts IndexerOptions) *Indexer {
	if opts.MaxFileBytes <= 0 { opts.MaxFileBytes = 1_000_000 }
	if len(opts.Parsers) == 0 { opts.Parsers = DefaultParsers() }
	return &Indexer{registry: registry, opts: opts}
}

func (i *Indexer) IndexRepo(idOrName string, force bool) (IndexResult, error) {
	started := time.Now()
	repo, err := i.registry.FindRepo(idOrName)
	if err != nil { return IndexResult{}, err }
	candidates, diagnostics, err := DiscoverFiles(repo.RootPath, DiscoverOptions{MaxFileBytes: i.opts.MaxFileBytes})
	if err != nil {
		repo.Status = "failed"
		repo.LastError = err.Error()
		_ = i.registry.UpdateRepoStatus(repo)
		return IndexResult{}, err
	}
	graph := GraphData{Diagnostics: diagnostics}
	for _, candidate := range candidates {
		parsed, err := i.parseCandidate(context.Background(), repo, candidate)
		if err != nil {
			graph.Diagnostics = append(graph.Diagnostics, Diagnostic{Path: candidate.RelPath, Code: "parse_error", Message: err.Error()})
			continue
		}
		graph.Files = append(graph.Files, FileRecord{Path: candidate.RelPath, Language: candidate.Language, Hash: parsed.Hash, Size: candidate.Size, IsTest: candidate.IsTest})
		graph.Nodes = append(graph.Nodes, parsed.Nodes...)
		graph.Edges = append(graph.Edges, parsed.Edges...)
		graph.Documents = append(graph.Documents, parsed.Documents...)
		graph.Diagnostics = append(graph.Diagnostics, parsed.Diagnostics...)
	}
	if err := os.MkdirAll(filepath.Dir(repo.ShardPath), 0o755); err != nil { return IndexResult{}, err }
	shard, err := OpenShard(repo.ShardPath)
	if err != nil { return IndexResult{}, err }
	defer shard.Close()
	if err := shard.Replace(graph); err != nil {
		repo.Status = "failed"
		repo.LastError = err.Error()
		_ = i.registry.UpdateRepoStatus(repo)
		return IndexResult{}, err
	}
	stats, err := shard.Stats()
	if err != nil { return IndexResult{}, err }
	repo.Status = "indexed"
	repo.LastError = ""
	repo.LastIndexedAt = time.Now().UTC().Format(time.RFC3339)
	repo.FileCount = stats.FileCount
	repo.NodeCount = stats.NodeCount
	repo.EdgeCount = stats.EdgeCount
	repo.DocumentCount = stats.DocumentCount
	repo.SectionCount = stats.SectionCount
	if err := i.registry.UpdateRepoStatus(repo); err != nil { return IndexResult{}, err }
	return IndexResult{Repo: repo, FileCount: stats.FileCount, NodeCount: stats.NodeCount, EdgeCount: stats.EdgeCount, DocumentCount: stats.DocumentCount, SectionCount: stats.SectionCount, DurationMS: time.Since(started).Milliseconds(), Warnings: graph.Diagnostics}, nil
}

func (i *Indexer) parseCandidate(ctx context.Context, repo RepoRecord, candidate FileCandidate) (ParsedFile, error) {
	for _, parser := range i.opts.Parsers {
		if parser.CanParse(candidate) {
			return parser.Parse(ctx, repo, candidate)
		}
	}
	return ParsedFile{}, fmt.Errorf("unsupported_file: %s", candidate.RelPath)
}
```

- [ ] **Step 4: Run indexer test**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestIndexer' -count=1
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/indexer.go go/plugins/codegraph-mcp/indexer_test.go
git commit -m "feat: add codegraph indexing pipeline"
```

---

### Task 7: Query coordinator, architecture summary, and export

**Files:**
- Modify: `go/plugins/codegraph-mcp/types.go`
- Create: `go/plugins/codegraph-mcp/query.go`
- Test: `go/plugins/codegraph-mcp/query_test.go`

- [ ] **Step 1: Write failing query tests**

Create `go/plugins/codegraph-mcp/query_test.go` with tests for cross-repo search and missing shard partial warnings:

```go
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQueryCoordinatorSearchesAcrossRepos(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil { t.Fatal(err) }
	defer registry.Close()
	addIndexedFixtureRepo(t, registry, "one", "package main\nfunc ServeOne() {}\n")
	addIndexedFixtureRepo(t, registry, "two", "package main\nfunc ServeTwo() {}\n")

	coordinator := NewQueryCoordinator(registry)
	result, err := coordinator.Search("Serve", SearchOptions{MaxResults: 10})
	if err != nil { t.Fatalf("Search: %v", err) }
	if len(result.Results) < 2 { t.Fatalf("results = %+v, want hits from both repos", result.Results) }
	seen := map[string]bool{}
	for _, hit := range result.Results { seen[hit.RepoName] = true }
	if !seen["one"] || !seen["two"] { t.Fatalf("missing repo hits: %+v", seen) }
}

func addIndexedFixtureRepo(t *testing.T, registry *Registry, name, goSource string) RepoRecord {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(goSource), 0o644); err != nil { t.Fatal(err) }
	repo, err := registry.AddRepo(AddRepoInput{Name: name, Path: root})
	if err != nil { t.Fatal(err) }
	indexer := NewIndexer(registry, IndexerOptions{MaxFileBytes: 1_000_000, Parsers: DefaultParsers()})
	if _, err := indexer.IndexRepo(name, false); err != nil { t.Fatal(err) }
	return repo
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestQueryCoordinator' -count=1
```

Expected: FAIL because query coordinator is undefined.

- [ ] **Step 3: Add query result types**

Append to `go/plugins/codegraph-mcp/types.go`:

```go
type SearchOutput struct {
	Query    string      `json:"query"`
	Results  []SearchHit `json:"results"`
	Count    int         `json:"count"`
	Warnings []string    `json:"warnings,omitempty"`
}

type ArchitectureOutput struct {
	Repos []RepoArchitecture `json:"repos"`
}

type RepoArchitecture struct {
	RepoID        string         `json:"repo_id"`
	RepoName      string         `json:"repo_name"`
	Languages     map[string]int `json:"languages"`
	FileCount     int            `json:"file_count"`
	NodeCount     int            `json:"node_count"`
	DocumentCount int            `json:"document_count"`
}
```

- [ ] **Step 4: Implement query coordinator**

Create `go/plugins/codegraph-mcp/query.go` with:

```go
type QueryCoordinator struct { registry *Registry }
func NewQueryCoordinator(registry *Registry) *QueryCoordinator
func (q *QueryCoordinator) Search(query string, opts SearchOptions) (SearchOutput, error)
func (q *QueryCoordinator) Architecture(repos []string) (ArchitectureOutput, error)
func (q *QueryCoordinator) ExportRegistry() ([]RepoRecord, error)
```

Search behavior:

- If `opts.Repos` is empty, search all registered repos.
- If `opts.Repos` is set, resolve each ID/name through the registry.
- Open each shard independently.
- If a shard fails to open or search, append a warning and continue.
- Attach `RepoID` and `RepoName` to every hit.
- Merge results by score descending and cap to `MaxResults`, default 20.

Architecture behavior:

- Return repo-level summaries from registry counts plus per-shard language counts when available.
- On shard failure, include repo counts from registry and continue.

- [ ] **Step 5: Run query tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestQueryCoordinator' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/types.go go/plugins/codegraph-mcp/query.go go/plugins/codegraph-mcp/query_test.go
git commit -m "feat: add codegraph cross repo query"
```

---

### Task 8: MCP server handlers and tool registration

**Files:**
- Modify: `go/plugins/codegraph-mcp/server.go`
- Create: `go/plugins/codegraph-mcp/handlers.go`
- Test: `go/plugins/codegraph-mcp/server_test.go`

- [ ] **Step 1: Write failing server tests**

Create `go/plugins/codegraph-mcp/server_test.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestStatusHandlerEmptyRegistry(t *testing.T) {
	registry, err := OpenRegistry(t.TempDir())
	if err != nil { t.Fatal(err) }
	defer registry.Close()
	runtime := NewRuntimeWithServices(Config{Version: "test", DataDir: t.TempDir(), MaxFileBytes: 1_000_000, IndexConcurrency: 1}, registry)
	result, err := runtime.statusHandler(context.Background(), mcp.CallToolRequest{})
	if err != nil { t.Fatalf("statusHandler: %v", err) }
	if result.IsError { t.Fatalf("statusHandler returned error: %+v", result) }
	var body map[string]any
	if err := json.Unmarshal([]byte(result.Content[0].(mcp.TextContent).Text), &body); err != nil {
		t.Fatalf("status JSON: %v", err)
	}
	if body["repo_count"].(float64) != 0 {
		t.Fatalf("body = %+v, want repo_count 0", body)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestStatusHandler' -count=1
```

Expected: FAIL because runtime services and handler are undefined.

- [ ] **Step 3: Wire runtime services and MCP tools**

Modify `go/plugins/codegraph-mcp/server.go` so `Runtime` contains:

```go
type Runtime struct {
	cfg       Config
	registry  *Registry
	indexer   *Indexer
	query     *QueryCoordinator
}
```

Add:

```go
func NewRuntimeWithServices(cfg Config, registry *Registry) *Runtime
```

Update `NewRuntimeFromEnv` to open the registry with `OpenRegistry(cfg.DataDir)`. Update `NewServer` to register these tools:

- `codegraph_repo_add`
- `codegraph_repo_list`
- `codegraph_repo_show`
- `codegraph_repo_remove`
- `codegraph_index_repo`
- `codegraph_index_all`
- `codegraph_status`
- `codegraph_search`
- `codegraph_architecture`
- `codegraph_repo_map`
- `codegraph_export`
- `codegraph_backup_registry`

Use `mcp.NewTool` with required fields matching the spec.

- [ ] **Step 4: Implement handlers**

Create `go/plugins/codegraph-mcp/handlers.go` with handlers that:

- read arguments via `req.GetString`, `req.GetBool`, `req.GetStringSlice`, and `req.GetFloat`/number helpers available in `mcp-go`
- call registry/indexer/query services
- return `jsonResult`
- return `errorResult` with codes: `repo_not_found`, `path_not_readable`, `db_error`, `invalid_input`

Required handler names:

```go
func (r *Runtime) repoAddHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) repoListHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) repoShowHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) repoRemoveHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) indexRepoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) indexAllHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) statusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) searchHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) architectureHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) repoMapHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) exportHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
func (r *Runtime) backupRegistryHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error)
```

- [ ] **Step 5: Run server tests and full plugin tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/server.go go/plugins/codegraph-mcp/handlers.go go/plugins/codegraph-mcp/server_test.go
git commit -m "feat: expose codegraph mcp tools"
```

---

### Task 9: Integration smoke tests and build verification

**Files:**
- Modify: `go/plugins/codegraph-mcp/README.md`
- Test: `go/plugins/codegraph-mcp/integration_test.go`

- [ ] **Step 1: Write integration smoke test**

Create `go/plugins/codegraph-mcp/integration_test.go`:

```go
package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIntegrationAddIndexSearchArchitecture(t *testing.T) {
	dataDir := t.TempDir()
	repoRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repoRoot, "docs"), 0o755); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(repoRoot, "main.go"), []byte("package main\nfunc Serve() {}\n"), 0o644); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(repoRoot, "app.ts"), []byte("export function start() { return 1 }\n"), 0o644); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(repoRoot, "tool.py"), []byte("def run():\n    return 1\n"), 0o644); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(repoRoot, "docs/plan.md"), []byte("# Plan\nUse `main.go`.\n"), 0o644); err != nil { t.Fatal(err) }

	registry, err := OpenRegistry(dataDir)
	if err != nil { t.Fatal(err) }
	defer registry.Close()
	if _, err := registry.AddRepo(AddRepoInput{Name: "repo", Path: repoRoot}); err != nil { t.Fatal(err) }
	indexer := NewIndexer(registry, IndexerOptions{MaxFileBytes: 1_000_000, Parsers: DefaultParsers()})
	indexed, err := indexer.IndexRepo("repo", false)
	if err != nil { t.Fatal(err) }
	if indexed.FileCount != 4 || indexed.NodeCount < 3 || indexed.DocumentCount < 1 { t.Fatalf("unexpected index result: %+v", indexed) }
	coordinator := NewQueryCoordinator(registry)
	search, err := coordinator.Search("Serve", SearchOptions{MaxResults: 10})
	if err != nil { t.Fatal(err) }
	if search.Count == 0 { t.Fatalf("search returned no results: %+v", search) }
	arch, err := coordinator.Architecture([]string{"repo"})
	if err != nil { t.Fatal(err) }
	if len(arch.Repos) != 1 { t.Fatalf("architecture = %+v", arch) }
}
```

- [ ] **Step 2: Run integration test**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -run 'TestIntegration' -count=1
```

Expected: PASS.

- [ ] **Step 3: Run full tests and build binary**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -count=1
go build -o /tmp/codegraph-mcp ./plugins/codegraph-mcp
/tmp/codegraph-mcp --help
```

Expected:

- tests pass
- `go build` succeeds
- if `--help` is not implemented, the binary starts stdio mode; stop it with Ctrl-C and record that build succeeded

- [ ] **Step 4: Update README with final tool list**

Ensure `go/plugins/codegraph-mcp/README.md` lists all final tools and states that local path indexing is the MVP behavior while remote URL fields are metadata only.

- [ ] **Step 5: Commit**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp/README.md go/plugins/codegraph-mcp/integration_test.go
git commit -m "test: add codegraph mcp integration smoke test"
```

---

### Task 10: Final validation and cleanup

**Files:**
- Modify if needed: `go/plugins/codegraph-mcp/*.go`
- Modify if needed: `go/plugins/codegraph-mcp/README.md`
- Modify if needed: `go/plugins/codegraph-mcp/plugin.json`

- [ ] **Step 1: Run package tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./plugins/codegraph-mcp -count=1
```

Expected: PASS.

- [ ] **Step 2: Run repository-wide Go tests that are relevant to plugin manifests and MCP loading**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/plugin ./internal/plugintool ./internal/mcp ./plugins/codegraph-mcp -count=1
```

Expected: PASS.

- [ ] **Step 3: Build the plugin binary in its manifest location**

```bash
cd /Users/dev/autobytaste/taste-code/go
go build -o plugins/codegraph-mcp/bin/codegraph-mcp ./plugins/codegraph-mcp
```

Expected: binary exists at `go/plugins/codegraph-mcp/bin/codegraph-mcp`.

- [ ] **Step 4: Verify git diff is intentional**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git diff --stat
```

Expected: only codegraph MCP files are modified or untracked before the final commit.

- [ ] **Step 5: Final commit**

If there are cleanup changes after previous task commits:

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/codegraph-mcp
git commit -m "chore: finalize codegraph mcp plugin"
```

If there are no cleanup changes, do not create an empty commit.

---

## Self-review checklist

- Spec coverage: tasks cover plugin skeleton, manifest, registry, per-repo shards, discovery, Go/TS/JS/Python/Markdown parsers, indexer, cross-repo search, architecture summaries, export/backup, error handling, safety filters, and tests.
- Red-flag scan: this plan avoids open-ended markers and provides exact files, function names, commands, and expected outcomes.
- Type consistency: core names are consistent across tasks: `Config`, `RepoRecord`, `Registry`, `Shard`, `GraphData`, `Indexer`, `QueryCoordinator`, `Runtime`, and tool names prefixed with `codegraph_`.
