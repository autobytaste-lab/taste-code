# Runtime-Backed Sidebar Workspaces Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Persist user-added sidebar workspaces through the Go runtime and make the explicit New chat action always create a fresh chat in the selected workspace.

**Architecture:** Add a focused user-level workspace registry under the runtime config home, expose it through `GET /api/workspaces` and `POST /api/workspaces`, and consume it from the Flutter API/client state. The runtime is the durable source of truth; Flutter only updates `_extraProjects` from successful runtime responses and keeps local duplicate filtering for display safety.

**Tech Stack:** Go `net/http`, JSON file persistence, existing `internal/webui` server patterns, Flutter/Dart `http`, existing `runtime_models.dart` API client and `main.dart` stateful UI.

---

## File Structure

- Create `go/internal/webui/workspace_registry.go`
  - Owns `WorkspaceEntry`, registry read/write/upsert logic, config-home path resolution, path validation, and safe malformed-file handling.
- Create `go/internal/webui/workspace_registry_test.go`
  - Unit-tests registry storage and validation independently of HTTP routing.
- Modify `go/internal/webui/server.go`
  - Adds `/api/workspaces` route, response/request structs, and handler that delegates to the registry.
- Modify `go/internal/webui/server_test.go`
  - Adds HTTP tests for workspace list/add success and validation failures.
- Modify `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Adds `RuntimeWorkspaceEntry`, `RuntimeWorkspaceList`, `TasteCodeApi.fetchWorkspaces()`, and `TasteCodeApi.addWorkspace()`.
- Modify `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
  - Adds focused pure helpers for merging/sidebar duplicate behavior and choosing fresh vs reusable chat creation.
- Modify `clients/flutter/tastecode_ui/lib/main.dart`
  - Loads saved workspaces after session connection, saves added workspaces through the runtime, and separates explicit fresh New chat from internal reusable-chat fallback.
- Modify `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Adds parser/API/helper tests for workspace registry responses and fresh-chat behavior.

---

### Task 1: Runtime Workspace Registry

**Files:**
- Create: `go/internal/webui/workspace_registry.go`
- Create: `go/internal/webui/workspace_registry_test.go`

- [x] **Step 1: Write failing registry tests**

Create `go/internal/webui/workspace_registry_test.go` with these tests:

```go
package webui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceRegistryStartsEmptyWhenMissing(t *testing.T) {
	registry := newWorkspaceRegistry(t.TempDir())

	entries, err := registry.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want empty", entries)
	}
}

func TestWorkspaceRegistryAddPersistsAndReloads(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	registry := newWorkspaceRegistry(configHome)

	entry, entries, err := registry.Upsert("", workspace)
	if err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	if entry.Name != filepath.Base(workspace) || entry.Path != filepath.Clean(workspace) {
		t.Fatalf("entry = %+v, want name %q path %q", entry, filepath.Base(workspace), filepath.Clean(workspace))
	}
	if len(entries) != 1 || entries[0] != entry {
		t.Fatalf("entries = %+v, want saved entry", entries)
	}

	reopened := newWorkspaceRegistry(configHome)
	reloaded, err := reopened.List()
	if err != nil {
		t.Fatalf("reopened List() error = %v", err)
	}
	if len(reloaded) != 1 || reloaded[0] != entry {
		t.Fatalf("reloaded = %+v, want %+v", reloaded, entry)
	}
}

func TestWorkspaceRegistryUpsertDeduplicatesNormalizedPath(t *testing.T) {
	workspace := t.TempDir()
	registry := newWorkspaceRegistry(t.TempDir())

	first, _, err := registry.Upsert("First", workspace)
	if err != nil {
		t.Fatalf("first Upsert() error = %v", err)
	}
	second, entries, err := registry.Upsert("Second", workspace+string(os.PathSeparator))
	if err != nil {
		t.Fatalf("second Upsert() error = %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %+v, want one deduplicated entry", entries)
	}
	if second.Path != first.Path || entries[0].Path != first.Path {
		t.Fatalf("paths first=%q second=%q entries=%+v", first.Path, second.Path, entries)
	}
	if second.Name != "Second" || entries[0].Name != "Second" {
		t.Fatalf("name was not updated on duplicate add: second=%+v entries=%+v", second, entries)
	}
}

func TestWorkspaceRegistryRejectsMissingDirectory(t *testing.T) {
	registry := newWorkspaceRegistry(t.TempDir())
	missing := filepath.Join(t.TempDir(), "missing")

	_, _, err := registry.Upsert("Missing", missing)
	if err == nil {
		t.Fatal("Upsert() error = nil, want validation error")
	}
	entries, listErr := registry.List()
	if listErr != nil {
		t.Fatalf("List() error = %v", listErr)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want unchanged empty registry", entries)
	}
}

func TestWorkspaceRegistryRejectsRelativePath(t *testing.T) {
	registry := newWorkspaceRegistry(t.TempDir())

	_, _, err := registry.Upsert("Relative", "relative/path")
	if err == nil {
		t.Fatal("Upsert() error = nil, want absolute path validation error")
	}
}

func TestWorkspaceRegistryMalformedFileDegradesToEmpty(t *testing.T) {
	configHome := t.TempDir()
	path := workspaceRegistryPath(configHome)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir registry dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"workspaces": [`), 0644); err != nil {
		t.Fatalf("write malformed registry: %v", err)
	}

	entries, err := newWorkspaceRegistry(configHome).List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %+v, want empty list for malformed registry", entries)
	}
}

func TestWorkspaceRegistryWritesMinimalSchema(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	registry := newWorkspaceRegistry(configHome)

	if _, _, err := registry.Upsert("Project", workspace); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	data, err := os.ReadFile(workspaceRegistryPath(configHome))
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	var body struct {
		Workspaces []WorkspaceEntry `json:"workspaces"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("unmarshal registry: %v", err)
	}
	if len(body.Workspaces) != 1 || body.Workspaces[0].Name != "Project" {
		t.Fatalf("registry body = %+v", body)
	}
}
```

- [x] **Step 2: Run registry tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestWorkspaceRegistry' -count=1
```

Expected: FAIL with errors such as `undefined: newWorkspaceRegistry`, `undefined: workspaceRegistryPath`, and `undefined: WorkspaceEntry`.

- [x] **Step 3: Implement the registry**

Create `go/internal/webui/workspace_registry.go`:

```go
package webui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type WorkspaceEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type workspaceRegistry struct {
	configHome string
}

type workspaceRegistryFile struct {
	Workspaces []WorkspaceEntry `json:"workspaces"`
}

func newWorkspaceRegistry(configHome string) workspaceRegistry {
	return workspaceRegistry{configHome: webUIConfigHome(configHome)}
}

func workspaceRegistryPath(configHome string) string {
	return filepath.Join(webUIConfigHome(configHome), "workspaces.json")
}

func (r workspaceRegistry) List() ([]WorkspaceEntry, error) {
	file, err := r.read()
	if err != nil {
		return nil, err
	}
	return sanitizeWorkspaceEntries(file.Workspaces), nil
}

func (r workspaceRegistry) Upsert(name string, path string) (WorkspaceEntry, []WorkspaceEntry, error) {
	entry, err := normalizeWorkspaceEntry(name, path)
	if err != nil {
		return WorkspaceEntry{}, nil, err
	}
	file, err := r.read()
	if err != nil {
		return WorkspaceEntry{}, nil, err
	}
	entries := sanitizeWorkspaceEntries(file.Workspaces)
	updated := false
	for i, existing := range entries {
		if sameFilesystemPath(existing.Path, entry.Path) {
			entries[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		entries = append([]WorkspaceEntry{entry}, entries...)
	}
	if err := r.write(workspaceRegistryFile{Workspaces: entries}); err != nil {
		return WorkspaceEntry{}, nil, err
	}
	return entry, entries, nil
}

func (r workspaceRegistry) read() (workspaceRegistryFile, error) {
	path := workspaceRegistryPath(r.configHome)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return workspaceRegistryFile{}, nil
		}
		return workspaceRegistryFile{}, fmt.Errorf("read workspace registry: %w", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return workspaceRegistryFile{}, nil
	}
	var file workspaceRegistryFile
	if err := json.Unmarshal(data, &file); err != nil {
		return workspaceRegistryFile{}, nil
	}
	return file, nil
}

func (r workspaceRegistry) write(file workspaceRegistryFile) error {
	path := workspaceRegistryPath(r.configHome)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create workspace registry dir: %w", err)
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal workspace registry: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write workspace registry: %w", err)
	}
	return nil
}

func normalizeWorkspaceEntry(name string, path string) (WorkspaceEntry, error) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return WorkspaceEntry{}, fmt.Errorf("workspace path is required")
	}
	if !filepath.IsAbs(cleanPath) {
		return WorkspaceEntry{}, fmt.Errorf("workspace path must be absolute")
	}
	abs, err := filepath.Abs(cleanPath)
	if err != nil {
		return WorkspaceEntry{}, fmt.Errorf("resolve workspace path: %w", err)
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return WorkspaceEntry{}, fmt.Errorf("Project folder does not exist")
		}
		return WorkspaceEntry{}, fmt.Errorf("stat workspace path: %w", err)
	}
	if !info.IsDir() {
		return WorkspaceEntry{}, fmt.Errorf("workspace path must be a directory")
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = filepath.Base(abs)
	}
	return WorkspaceEntry{Name: cleanName, Path: abs}, nil
}

func sanitizeWorkspaceEntries(entries []WorkspaceEntry) []WorkspaceEntry {
	result := make([]WorkspaceEntry, 0, len(entries))
	seen := make(map[string]struct{})
	for _, entry := range entries {
		path := strings.TrimSpace(entry.Path)
		if path == "" || !filepath.IsAbs(path) {
			continue
		}
		path = filepath.Clean(path)
		key := filesystemPathKey(path)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			name = filepath.Base(path)
		}
		result = append(result, WorkspaceEntry{Name: name, Path: path})
	}
	return result
}

func sameFilesystemPath(a string, b string) bool {
	return filesystemPathKey(a) == filesystemPathKey(b)
}

func filesystemPathKey(path string) string {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "." {
		clean = ""
	}
	if os.PathSeparator == '\\' {
		clean = strings.ToLower(clean)
	}
	return clean
}
```

- [x] **Step 4: Run registry tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestWorkspaceRegistry' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit runtime registry**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/workspace_registry.go go/internal/webui/workspace_registry_test.go
git commit -m "feat: add runtime workspace registry"
```

---

### Task 2: Runtime Workspace API Endpoints

**Files:**
- Modify: `go/internal/webui/server.go`
- Modify: `go/internal/webui/server_test.go`

- [x] **Step 1: Write failing HTTP endpoint tests**

Append these tests to `go/internal/webui/server_test.go` near the existing settings/session endpoint tests:

```go
func TestWorkspacesEndpointStartsEmpty(t *testing.T) {
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        t.TempDir(),
		ConfigHome: t.TempDir(),
	})

	req := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body workspacesResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode workspaces: %v", err)
	}
	if len(body.Workspaces) != 0 {
		t.Fatalf("workspaces = %+v, want empty", body.Workspaces)
	}
}

func TestWorkspacesEndpointAddsAndPersistsWorkspace(t *testing.T) {
	configHome := t.TempDir()
	workspace := t.TempDir()
	handler := NewHandler(Config{
		Submit:     noopSubmit,
		CWD:        t.TempDir(),
		ConfigHome: configHome,
	})

	postReq := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"Demo","path":"`+filepath.ToSlash(workspace)+`"}`))
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusOK {
		t.Fatalf("post status = %d body=%s", postRec.Code, postRec.Body.String())
	}
	var postBody workspacesResponse
	if err := json.NewDecoder(postRec.Body).Decode(&postBody); err != nil {
		t.Fatalf("decode post workspaces: %v", err)
	}
	if postBody.Workspace.Path != filepath.Clean(workspace) || postBody.Workspace.Name != "Demo" {
		t.Fatalf("workspace = %+v", postBody.Workspace)
	}
	if len(postBody.Workspaces) != 1 {
		t.Fatalf("workspaces = %+v, want one", postBody.Workspaces)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	getRec := httptest.NewRecorder()
	NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: configHome}).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d body=%s", getRec.Code, getRec.Body.String())
	}
	var getBody workspacesResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getBody); err != nil {
		t.Fatalf("decode get workspaces: %v", err)
	}
	if len(getBody.Workspaces) != 1 || getBody.Workspaces[0].Path != filepath.Clean(workspace) {
		t.Fatalf("persisted workspaces = %+v", getBody.Workspaces)
	}
}

func TestWorkspacesEndpointDeduplicatesTrailingSlash(t *testing.T) {
	workspace := t.TempDir()
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: t.TempDir()})

	for _, name := range []string{"First", "Second"} {
		req := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"`+name+`","path":"`+filepath.ToSlash(workspace)+`/"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	var body workspacesResponse
	if err := json.NewDecoder(getRec.Body).Decode(&body); err != nil {
		t.Fatalf("decode workspaces: %v", err)
	}
	if len(body.Workspaces) != 1 || body.Workspaces[0].Name != "Second" {
		t.Fatalf("workspaces = %+v, want one updated entry", body.Workspaces)
	}
}

func TestWorkspacesEndpointRejectsMissingFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	handler := NewHandler(Config{Submit: noopSubmit, CWD: t.TempDir(), ConfigHome: t.TempDir()})

	req := httptest.NewRequest(http.MethodPost, "/api/workspaces", strings.NewReader(`{"name":"Missing","path":"`+filepath.ToSlash(missing)+`"}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Project folder does not exist") {
		t.Fatalf("body = %s, want validation message", rec.Body.String())
	}
}
```

- [x] **Step 2: Run endpoint tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestWorkspacesEndpoint' -count=1
```

Expected: FAIL with `undefined: workspacesResponse` or 404/405 responses for `/api/workspaces`.

- [x] **Step 3: Add response/request structs and route registration**

In `go/internal/webui/server.go`, add the route in `NewHandler` after `/api/settings`:

```go
	mux.HandleFunc("/api/workspaces", server.handleWorkspaces)
```

Add these structs near `settingsResponse`/`settingsRequest` structs:

```go
type workspacesResponse struct {
	Workspace  WorkspaceEntry   `json:"workspace,omitempty"`
	Workspaces []WorkspaceEntry `json:"workspaces"`
}

type workspaceRequest struct {
	Name string `json:"name"`
	Path string `json:"path"`
}
```

- [x] **Step 4: Implement the handler**

Add this method near `handleSettings` in `go/internal/webui/server.go`:

```go
func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	registry := newWorkspaceRegistry(s.cfg.ConfigHome)
	switch r.Method {
	case http.MethodGet:
		entries, err := registry.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspaces: entries})
	case http.MethodPost:
		var req workspaceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, entries, err := registry.Upsert(req.Name, req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, workspacesResponse{Workspace: entry, Workspaces: entries})
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
	}
}
```

- [x] **Step 5: Run endpoint and registry tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestWorkspaceRegistry|TestWorkspacesEndpoint' -count=1
```

Expected: PASS.

- [x] **Step 6: Run full webui tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -count=1
```

Expected: PASS.

- [x] **Step 7: Commit runtime API**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/server.go go/internal/webui/server_test.go
git commit -m "feat: expose saved workspaces API"
```

---

### Task 3: Flutter Workspace API Models and Client Methods

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing model/parser/client tests**

Add these tests to `clients/flutter/tastecode_ui/test/runtime_models_test.dart` near the existing `RuntimeSettings` and API client tests:

```dart
test('RuntimeWorkspaceList parses saved workspace entries', () {
  final list = RuntimeWorkspaceList.fromJson({
    'workspace': {'name': 'Current', 'path': '/repo/current'},
    'workspaces': [
      {'name': 'Project A', 'path': '/repo/a'},
      {'name': '', 'path': ''},
      {'name': 'Project B', 'path': '/repo/b/'},
    ],
  });

  expect(list.workspace?.name, 'Current');
  expect(list.workspace?.path, '/repo/current');
  expect(list.workspaces.map((entry) => entry.name), ['Project A', 'Project B']);
  expect(list.workspaces.map((entry) => entry.path), ['/repo/a', '/repo/b']);
});

test('TasteCodeApi fetchWorkspaces parses workspace response', () async {
  final client = _CaptureJsonClient(
    statusCode: 200,
    responseBody: jsonEncode({
      'workspaces': [
        {'name': 'Project A', 'path': '/repo/a'},
      ],
    }),
  );
  final api = TasteCodeApi(baseUrl: 'http://localhost:8765', client: client);

  final list = await api.fetchWorkspaces();

  expect(client.method, 'GET');
  expect(client.path, '/api/workspaces');
  expect(list.workspaces.single.name, 'Project A');
  expect(list.workspaces.single.path, '/repo/a');
});

test('TasteCodeApi addWorkspace posts name and path', () async {
  final client = _CaptureJsonClient(
    statusCode: 200,
    responseBody: jsonEncode({
      'workspace': {'name': 'Project A', 'path': '/repo/a'},
      'workspaces': [
        {'name': 'Project A', 'path': '/repo/a'},
      ],
    }),
  );
  final api = TasteCodeApi(baseUrl: 'http://localhost:8765', client: client);

  final list = await api.addWorkspace(name: 'Project A', path: '/repo/a');

  expect(client.method, 'POST');
  expect(client.path, '/api/workspaces');
  expect(client.body, {'name': 'Project A', 'path': '/repo/a'});
  expect(list.workspace?.name, 'Project A');
  expect(list.workspaces.single.path, '/repo/a');
});
```

- [x] **Step 2: Run Flutter tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'RuntimeWorkspaceList parses saved workspace entries'
```

Expected: FAIL with `Undefined name 'RuntimeWorkspaceList'`.

- [x] **Step 3: Add workspace model classes**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, add these classes near `RuntimeSettings`/other runtime DTOs:

```dart
class RuntimeWorkspaceEntry {
  const RuntimeWorkspaceEntry({
    required this.name,
    required this.path,
  });

  factory RuntimeWorkspaceEntry.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkspaceEntry(
      name: _string(json['name']).trim(),
      path: normalizeWorkspacePath(_string(json['path'])),
    );
  }

  final String name;
  final String path;

  Map<String, dynamic> toJson() => {
        'name': name,
        'path': path,
      };

  bool get isValid => path.trim().isNotEmpty;

  SidebarProject toSidebarProject() {
    return SidebarProject(
      name: name.trim().isEmpty ? projectNameFromPath(path) : name.trim(),
      path: path,
    );
  }
}

class RuntimeWorkspaceList {
  const RuntimeWorkspaceList({
    required this.workspaces,
    this.workspace,
  });

  factory RuntimeWorkspaceList.fromJson(Map<String, dynamic> json) {
    final current = RuntimeWorkspaceEntry.fromJson(_jsonMap(json['workspace']));
    return RuntimeWorkspaceList(
      workspace: current.isValid ? current : null,
      workspaces: _list(json['workspaces'])
          .map((item) => RuntimeWorkspaceEntry.fromJson(_jsonMap(item)))
          .where((entry) => entry.isValid)
          .toList(),
    );
  }

  final RuntimeWorkspaceEntry? workspace;
  final List<RuntimeWorkspaceEntry> workspaces;
}
```

- [x] **Step 4: Add API methods**

In `TasteCodeApi` in `runtime_models.dart`, add these methods after `fetchSession()` or near other simple GET/POST methods:

```dart
  Future<RuntimeWorkspaceList> fetchWorkspaces() async {
    final response = await _client
        .get(_uri('/api/workspaces'))
        .timeout(_shortRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeWorkspaceList> addWorkspace({
    required String name,
    required String path,
  }) async {
    final response = await _client
        .post(
          _uri('/api/workspaces'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            'name': name.trim(),
            'path': path.trim(),
          }),
        )
        .timeout(_shortRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }
```

- [x] **Step 5: Run the new Flutter API tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'RuntimeWorkspace'
```

Expected: PASS for the parser test. Then run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'TasteCodeApi fetchWorkspaces parses workspace response'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'TasteCodeApi addWorkspace posts name and path'
```

Expected: PASS.

- [x] **Step 6: Commit Flutter API models**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add Flutter workspace registry API client"
```

---

### Task 4: Flutter Pure Helpers for Sidebar Merge and Fresh Chat Creation

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Write failing pure helper tests**

Add these tests to `runtime_models_test.dart` near existing project/chat helper tests:

```dart
test('mergeSidebarProjects excludes runtime duplicate and path duplicates', () {
  final projects = mergeSidebarProjects(
    runtimeProject: const SidebarProject(
      name: 'taste-code',
      path: '/repo/runtime',
      active: true,
      runtime: true,
    ),
    savedProjects: const [
      SidebarProject(name: 'Runtime Duplicate', path: '/repo/runtime/'),
      SidebarProject(name: 'Project A', path: '/repo/a'),
      SidebarProject(name: 'Project A Again', path: '/repo/a/'),
      SidebarProject(name: 'Project B', path: '/repo/b'),
    ],
    activePath: '/repo/a/',
  );

  expect(projects.map((project) => project.path), [
    '/repo/runtime',
    '/repo/a',
    '/repo/b',
  ]);
  expect(projects[0].runtime, isTrue);
  expect(projects[1].active, isTrue);
  expect(projects[2].active, isFalse);
});

test('upsertSidebarProject replaces duplicate path at front', () {
  final merged = upsertSidebarProject(
    const [
      SidebarProject(name: 'Old A', path: '/repo/a'),
      SidebarProject(name: 'B', path: '/repo/b'),
    ],
    const SidebarProject(name: 'New A', path: '/repo/a/'),
  );

  expect(merged.map((project) => project.name), ['New A', 'B']);
  expect(merged.map((project) => project.path), ['/repo/a', '/repo/b']);
});

test('createFreshLocalChat always creates a new empty chat', () {
  var next = 1;
  final existing = ChatConversation(
    id: 'local-existing',
    title: 'New chat',
    workspacePath: '/repo',
  );
  final chats = <ChatConversation>[existing];

  final fresh = createFreshLocalChat(
    chats: chats,
    workspacePath: '/repo',
    nextId: () => newLocalChatId(next++),
    context: null,
  );

  expect(fresh.id, 'local-1');
  expect(fresh, isNot(same(existing)));
  expect(chats.first, same(fresh));
  expect(chats.length, 2);
});
```

- [x] **Step 2: Run helper tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'mergeSidebarProjects excludes runtime duplicate and path duplicates'
```

Expected: FAIL with `Undefined name 'mergeSidebarProjects'`.

- [x] **Step 3: Add helper implementations**

In `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`, add these helpers near `projectNameFromPath`/workspace helper functions or near other sidebar helpers:

```dart
List<SidebarProject> mergeSidebarProjects({
  required SidebarProject runtimeProject,
  required Iterable<SidebarProject> savedProjects,
  required String activePath,
}) {
  final result = <SidebarProject>[
    SidebarProject(
      name: runtimeProject.name,
      path: normalizeWorkspacePath(runtimeProject.path),
      active: sameWorkspacePath(activePath, runtimeProject.path),
      runtime: true,
    ),
  ];
  final seen = <String>{normalizeWorkspacePath(runtimeProject.path)};
  for (final project in savedProjects) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty || seen.any((known) => sameWorkspacePath(known, path))) {
      continue;
    }
    seen.add(path);
    result.add(SidebarProject(
      name: project.name,
      path: path,
      active: sameWorkspacePath(path, activePath),
      runtime: false,
    ));
  }
  return result;
}

List<SidebarProject> upsertSidebarProject(
  Iterable<SidebarProject> projects,
  SidebarProject project,
) {
  final normalized = SidebarProject(
    name: project.name,
    path: normalizeWorkspacePath(project.path),
  );
  return [
    normalized,
    for (final item in projects)
      if (!sameWorkspacePath(item.path, normalized.path))
        SidebarProject(
          name: item.name,
          path: normalizeWorkspacePath(item.path),
          active: item.active,
          runtime: item.runtime,
        ),
  ];
}

ChatConversation createFreshLocalChat({
  required List<ChatConversation> chats,
  required String workspacePath,
  required String Function() nextId,
  required RuntimeContext? context,
}) {
  final chat = ChatConversation(
    id: nextId(),
    title: 'New chat',
    workspacePath: workspacePath,
    context: context,
  );
  chats.insert(0, chat);
  return chat;
}
```

- [x] **Step 4: Run helper tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'mergeSidebarProjects excludes runtime duplicate and path duplicates'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'upsertSidebarProject replaces duplicate path at front'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'createFreshLocalChat always creates a new empty chat'
```

Expected: PASS.

- [x] **Step 5: Commit helper changes**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: add sidebar workspace merge helpers"
```

---

### Task 5: Flutter Startup Loading and Add-Workspace Save Flow

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`

- [x] **Step 1: Add workspace refresh method**

In `_TasteCodeHomeState` in `main.dart`, add this method near `_loadSession()`:

```dart
  Future<void> _loadSavedWorkspaces() async {
    try {
      final list = await _api.fetchWorkspaces();
      if (!mounted) {
        return;
      }
      setState(() {
        _extraProjects = [
          for (final entry in list.workspaces) entry.toSidebarProject(),
        ];
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _serverStatusDetail = 'Saved workspaces unavailable: $error';
      });
    }
  }
```

- [x] **Step 2: Call saved-workspace loading after session succeeds**

Find `_loadSession()` in `main.dart`. After the successful `setState` that stores `_session` and runtime workspace state, add:

```dart
      unawaited(_loadSavedWorkspaces());
```

Use the existing success path only. Do not call it before the runtime is reachable.

- [x] **Step 3: Replace `_sidebarProjects` manual merge with helper**

Replace the body of `List<SidebarProject> get _sidebarProjects` with:

```dart
  List<SidebarProject> get _sidebarProjects {
    final runtimePath = _runtimeWorkspacePath;
    return mergeSidebarProjects(
      runtimeProject: SidebarProject(
        name: projectNameFromPath(runtimePath, fallback: 'taste-code'),
        path: runtimePath,
        runtime: true,
      ),
      savedProjects: _extraProjects,
      activePath: _workspacePath,
    );
  }
```

- [x] **Step 4: Save added projects through the runtime**

Replace `_openAddProjectDialog()` with this implementation:

```dart
  Future<void> _openAddProjectDialog() async {
    final project = await showDialog<SidebarProject>(
      context: context,
      builder: (context) => const _AddProjectDialog(),
    );
    if (project == null || project.path.trim().isEmpty || !mounted) {
      return;
    }

    setState(() {
      _status = 'saving workspace';
    });

    RuntimeWorkspaceList saved;
    try {
      saved = await _api.addWorkspace(
        name: project.name,
        path: normalizeWorkspacePath(project.path),
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'workspace save failed: $error';
      });
      _showSnackBar('Could not add project: $error');
      return;
    }
    if (!mounted) {
      return;
    }

    final savedProject = (saved.workspace ??
            RuntimeWorkspaceEntry(
              name: project.name,
              path: normalizeWorkspacePath(project.path),
            ))
        .toSidebarProject();
    setState(() {
      _extraProjects = [
        for (final entry in saved.workspaces) entry.toSidebarProject(),
      ];
      if (!_extraProjects.any((item) => sameWorkspacePath(item.path, savedProject.path))) {
        _extraProjects = upsertSidebarProject(_extraProjects, savedProject);
      }
      _activeWorkspacePath = normalizeWorkspacePath(savedProject.path);
      _projectHistoryExpanded = true;
      _workspaceTodos = const [];
      _chatHistory = const [];
      _resetRightPanelTabsForWorkspace();
      _diff = null;
      _gitStatus = null;
      _projectAutoByTaste = const ProjectAutoByTastetate.inactive();
      _AutoByTasteTabOpen = false;
      if (_reviewMode == ReviewPanelMode.AutoByTaste) {
        _selectFirstOpenRightPanelTab();
      }
      _AutoByTasteConnected = false;
      _status = 'project opened';
      _ensureLocalChat(activate: true);
    });
    unawaited(_loadWorkspacePanels());
    _focusNode.requestFocus();
  }
```

- [x] **Step 5: If `_showSnackBar` does not exist, add it**

Search `main.dart` for `_showSnackBar`. If it is missing, add this helper in `_TasteCodeHomeState`:

```dart
  void _showSnackBar(String message) {
    if (!mounted) {
      return;
    }
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(message)),
    );
  }
```

- [x] **Step 6: Add local directory-existence validation in the dialog**

Find the typed-path submit logic inside `_AddProjectDialog`. Keep its absolute-path validation and add this check before returning `SidebarProject`:

```dart
    if (!await io.Directory(path).exists()) {
      setState(() {
        _errorText = 'Project folder does not exist';
      });
      return;
    }
```

For the folder-picker path, after a non-empty picked path is returned, also verify:

```dart
    if (!await io.Directory(path).exists()) {
      setState(() {
        _errorText = 'Project folder does not exist';
      });
      return;
    }
```

- [x] **Step 7: Run analyzer for immediate compile errors**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new analyzer errors from missing methods/types.

- [x] **Step 8: Commit startup/add flow**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart
git commit -m "feat: load and save sidebar workspaces"
```

---

### Task 6: Explicit New Chat Always Creates Fresh Chat

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [x] **Step 1: Split reusable fallback from explicit fresh creation**

In `_TasteCodeHomeState`, replace `_createLocalChat({required bool activate})` with two methods:

```dart
  ChatConversation _ensureLocalChat({required bool activate}) {
    final workspacePath = _workspacePath;
    final reusable = findReusableEmptyChatForWorkspace(_chats, workspacePath);
    if (reusable != null) {
      _removeDuplicateEmptyChats(reusable);
      reusable.context = freshChatRuntimeContext(_session);
      if (activate || _activeChatId.isEmpty) {
        _activeChatId = reusable.id;
      }
      return reusable;
    }
    return _createFreshLocalChat(activate: activate);
  }

  ChatConversation _createFreshLocalChat({required bool activate}) {
    final chat = createFreshLocalChat(
      chats: _chats,
      workspacePath: _workspacePath,
      nextId: () => newLocalChatId(_nextChatId++),
      context: freshChatRuntimeContext(_session),
    );
    if (activate || _activeChatId.isEmpty) {
      _activeChatId = chat.id;
    }
    return chat;
  }
```

- [x] **Step 2: Update internal fallback call sites**

Replace these internal fallback calls with `_ensureLocalChat(activate: true)`:

```dart
_createLocalChat(activate: true)
```

Only use `_ensureLocalChat` for startup, `_activeChat` fallback, workspace switching, and post-add workspace selection. Concretely, update the call sites in:

- `initState()`
- `_activeChat` getter when `_chats.isEmpty`
- `_activeChat` getter when no chat belongs to the active workspace
- `_openAddProjectDialog()` after workspace selection
- `_openSidebarProject()` after workspace selection
- Any session-load or history-load fallback that needs “some active chat” rather than an explicit new-chat button.

- [x] **Step 3: Update explicit New chat call sites**

For user-triggered New chat actions, call `_createFreshLocalChat(activate: true)`. At minimum update the callback passed into `ConversationPane` in `main.dart`, currently rendered around the `ConversationPane(` construction:

```dart
      onNewChat: () {
        setState(() {
          _createFreshLocalChat(activate: true);
        });
        _focusNode.requestFocus();
      },
```

If there are other UI button handlers labeled `New chat`, update those to `_createFreshLocalChat(activate: true)` too.

- [x] **Step 4: Remove stale references**

Run:

```bash
rg -n "_createLocalChat" /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/main.dart
```

Expected: no matches. If matches remain, classify them as fallback or explicit action and replace with `_ensureLocalChat` or `_createFreshLocalChat` accordingly.

- [x] **Step 5: Run relevant Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'createFreshLocalChat always creates a new empty chat'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'findReusableEmptyChatForWorkspace only reuses active project chats'
```

Expected: PASS.

- [x] **Step 6: Run analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no analyzer errors from renamed methods.

- [x] **Step 7: Commit fresh New chat behavior**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "fix: create fresh chats from new chat action"
```

---

### Task 7: End-to-End Verification and Cleanup

**Files:**
- Verify: `go/internal/webui/workspace_registry.go`
- Verify: `go/internal/webui/server.go`
- Verify: `clients/flutter/tastecode_ui/lib/main.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Verify: `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`

- [x] **Step 1: Run targeted Go tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run 'TestWorkspaceRegistry|TestWorkspacesEndpoint' -count=1
```

Expected: PASS.

- [x] **Step 2: Run broader Go tests for touched package**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -count=1
```

Expected: PASS.

- [x] **Step 3: Run targeted Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'RuntimeWorkspace'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'TasteCodeApi fetchWorkspaces parses workspace response'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'TasteCodeApi addWorkspace posts name and path'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'mergeSidebarProjects excludes runtime duplicate and path duplicates'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart --plain-name 'createFreshLocalChat always creates a new empty chat'
```

Expected: PASS.

- [x] **Step 4: Run full Flutter model test file**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [x] **Step 5: Run Flutter analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new analyzer errors.

- [x] **Step 6: Manually verify runtime API with temporary config home**

Run these commands with the app/runtime if a local web UI server is running on port 8765:

```bash
curl -s http://127.0.0.1:8765/api/workspaces
curl -s -X POST http://127.0.0.1:8765/api/workspaces \
  -H 'Content-Type: application/json' \
  -d '{"name":"taste-code","path":"/Users/dev/autobytaste/taste-code"}'
curl -s http://127.0.0.1:8765/api/workspaces
```

Expected:

```json
{"workspaces":[]}
```

then a response containing:

```json
{"workspace":{"name":"taste-code","path":"/Users/dev/autobytaste/taste-code"},"workspaces":[{"name":"taste-code","path":"/Users/dev/autobytaste/taste-code"}]}
```

and the final GET returns the saved workspace.

- [x] **Step 7: Manual Flutter acceptance checks**

Run the Flutter app against the local runtime, then verify:

1. Add an existing folder via the folder picker; it appears in the sidebar.
2. Create a new chat while that workspace is active; the chat uses that workspace path.
3. Restart the Flutter app; the user-added workspace still appears in the sidebar.
4. Add the same folder again; the sidebar still has one row for that path and selects it.
5. Add a typed non-existing absolute path; the app shows `Project folder does not exist` and does not add a row.
6. Click New chat twice in the same workspace without typing; two distinct empty local chat objects are created, with the newest active.

- [x] **Step 8: Final status check and commit any verification fixes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code && git status --short
```

If verification required fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui clients/flutter/tastecode_ui
git commit -m "test: verify runtime-backed sidebar workspaces"
```

If no files changed, no commit is needed.

---

## Self-Review

**Spec coverage:**
- Persist user-added workspaces: Tasks 1, 2, 5.
- Folder picker and typed absolute-path flows: Task 5.
- Runtime validates existing absolute directory: Tasks 1 and 2.
- Duplicate path upsert/select behavior: Tasks 1, 2, 4, 5.
- Runtime/current workspace remains visible but not auto-saved: Task 4 merge helper and Task 5 load flow.
- Explicit New chat creates a fresh chat: Tasks 4 and 6.
- Malformed registry degrades safely: Task 1.
- API tests for GET/POST and validation: Task 2.
- Flutter API parse/send tests: Task 3.
- Manual acceptance checks: Task 7.

**Placeholder scan:** No prohibited placeholder wording or unspecified test-writing steps remain. Each code-changing task includes exact file paths, code snippets, commands, and expected outcomes.

**Type consistency:** The plan consistently uses `WorkspaceEntry`/`workspaceRegistry` in Go, `RuntimeWorkspaceEntry`/`RuntimeWorkspaceList` in Dart, `SidebarProject` for UI state, `mergeSidebarProjects`, `upsertSidebarProject`, `createFreshLocalChat`, `_ensureLocalChat`, and `_createFreshLocalChat` across tasks.
