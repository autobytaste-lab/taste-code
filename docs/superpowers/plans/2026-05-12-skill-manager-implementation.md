# Skill Manager Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the approved Skill Manager: a Flutter Plugins-page skills hub backed by safe Go runtime APIs, with project skill editing and skill-scoped chats.

**Architecture:** Add a focused Go runtime skill service on top of `internal/skills.Manager` for normalized catalog, read, create, update, copy, delete, and doctor operations. Add `/api/skills` web endpoints, then add Dart API models and a focused Flutter Skills tab/page that launches chats with persisted active skill stacks. Keep writes restricted to `<workspace>/.tastecode/skills/<slug>/SKILL.md` and preserve existing plugin and AutoByTaste behavior.

**Tech Stack:** Go `net/http` runtime server, existing `go/internal/skills` package, Flutter/Dart app under `clients/flutter/tastecode_ui`, existing `RuntimeApi`, existing `ChatConversation`/turn streaming data flow, Flutter widget tests, Go unit/server tests.

---

## File Structure

### Go files

- `go/internal/skills/manager.go`
  - Add `TasteCodeProjectSkillsDir()` and small exported helper methods needed by the runtime skill service.
  - Preserve `ProjectSkillsDir()` and existing CLI install behavior.

- `go/internal/skills/runtime_service.go` (create)
  - New runtime-facing `Service` with safe catalog operations.
  - Owns normalized types: `CatalogEntry`, `CatalogDetail`, `CreateRequest`, `UpdateRequest`, `CopyRequest`, `DoctorResult` reuse/wrap.
  - Enforces all write/delete/copy destination safety rules for `.tastecode/skills`.

- `go/internal/skills/runtime_service_test.go` (create)
  - Unit tests for create, update, delete, copy, duplicate doctor warnings, read-only rejection, traversal rejection, and symlink escape rejection.

- `go/internal/webui/skills_handlers.go` (create)
  - HTTP handlers for `/api/skills`, `/api/skills/{id}`, `/api/skills/{id}/copy`, and `/api/skills/doctor`.
  - Kept separate to avoid growing `server.go`.

- `go/internal/webui/server.go`
  - Register `/api/skills`, `/api/skills/doctor`, and `/api/skills/` routes in `NewHandler`.

- `go/internal/webui/server_test.go`
  - Add route-level tests using `NewHandler`/`httptest` patterns already present.

### Flutter/Dart files

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add skill DTOs and `RuntimeApi` methods: `fetchSkills`, `fetchSkill`, `createSkill`, `updateSkill`, `deleteSkill`, `copySkill`, `fetchSkillDoctor`.
  - Add `ActiveSkillRef` to chat/session models if the session DTOs live here.

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
  - Add active skill stack state to `ChatConversation` usage and pass callbacks/state to shell/components.

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`
  - Add `_loadSkills`, `_runSkillInNewChat`, `_addSkillToCurrentChat`, and skill-aware prompt composition before `streamTurn`.

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
  - Persist and restore active skill stack metadata in chat history/session snapshots.

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_shell.dart`
  - Route Plugins page state to a new focused Skills surface where the standalone Plugins page body is assembled.

- `clients/flutter/tastecode_ui/lib/src/components/plugin_sidebar_panel.dart`
  - Keep plugin sidebar behavior intact. Only touch if Skills tab is integrated next to the existing plugin UI from this file.

- `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart` (create)
  - Main Flutter master/detail/editor page for skills.
  - Owns search/filter UI, metadata badges, Markdown text controller, action buttons, and error banners.

- `clients/flutter/tastecode_ui/lib/src/components/skill_badges.dart` (create)
  - Reusable active skill badges and stack controls for header/composer.

- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
  - Render active skill prefixes and allow removing/reordering active skills via callbacks passed from home.

- `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add widget tests for Skills list/detail/edit/run badges using existing app/widget-test style.

---

### Task 1: Go Skill Service Foundation and Safe Project Root

**Files:**
- Modify: `go/internal/skills/manager.go`
- Create: `go/internal/skills/runtime_service.go`
- Test: `go/internal/skills/runtime_service_test.go`

- [ ] **Step 1: Write failing tests for TasteCode project root and safe create**

Create `go/internal/skills/runtime_service_test.go` with:

```go
package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceCreateWritesTasteCodeSkill(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)

	entry, err := svc.Create(CreateRequest{
		Name:        "API Reviewer",
		Description: "Review API changes",
		Markdown:    "# API Reviewer\n\nCheck endpoints.",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	wantPath := filepath.Join(root, ".tastecode", "skills", "api-reviewer", "SKILL.md")
	if entry.Path != wantPath {
		t.Fatalf("entry path = %q, want %q", entry.Path, wantPath)
	}
	if !entry.Editable || entry.Source != "project" || entry.ReadOnly {
		t.Fatalf("entry mutability/source = editable %v readonly %v source %q", entry.Editable, entry.ReadOnly, entry.Source)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "name: API Reviewer") || !strings.Contains(content, "# API Reviewer") {
		t.Fatalf("created content missing frontmatter/body:\n%s", content)
	}
}

func TestServiceCreateRejectsTraversalSlug(t *testing.T) {
	svc := NewService(t.TempDir())
	_, err := svc.Create(CreateRequest{Name: "../escape", Markdown: "# Escape"})
	if err == nil {
		t.Fatal("Create succeeded for traversal name")
	}
	if !strings.Contains(err.Error(), "safe skill name") {
		t.Fatalf("error = %v, want safe skill name", err)
	}
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills -run 'TestServiceCreate' -count=1
```

Expected: FAIL because `NewService`, `CreateRequest`, and `TasteCodeProjectSkillsDir` do not exist.

- [ ] **Step 3: Add `TasteCodeProjectSkillsDir` to manager**

In `go/internal/skills/manager.go`, after `ProjectSkillsDir()` add:

```go
// TasteCodeProjectSkillsDir is the managed install root for TasteCode-native
// project skills. New runtime/API writes use this root; compatibility discovery
// and the legacy CLI install root remain unchanged.
func (m Manager) TasteCodeProjectSkillsDir() string {
	return filepath.Join(m.cwd, ".tastecode", "skills")
}
```

- [ ] **Step 4: Implement minimal runtime service create path**

Create `go/internal/skills/runtime_service.go`:

```go
package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CatalogEntry is the normalized runtime/API representation of a skill.
type CatalogEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source"`
	Origin      string `json:"origin,omitempty"`
	Format      string `json:"format"`
	Path        string `json:"path,omitempty"`
	Editable    bool   `json:"editable"`
	ReadOnly    bool   `json:"readOnly"`
	Warning     string `json:"warning,omitempty"`
}

// CatalogDetail includes Markdown for a selected skill.
type CatalogDetail struct {
	CatalogEntry
	Markdown string `json:"markdown"`
}

// CreateRequest creates a new TasteCode-native project skill.
type CreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Markdown    string `json:"markdown"`
}

// UpdateRequest updates Markdown for an editable TasteCode-native project skill.
type UpdateRequest struct {
	Markdown string `json:"markdown"`
}

// CopyRequest copies any resolvable skill into the TasteCode-native project root.
type CopyRequest struct {
	Name string `json:"name,omitempty"`
}

// Service exposes safe runtime skill catalog operations.
type Service struct {
	manager Manager
}

// NewService creates a runtime skill service for one workspace.
func NewService(cwd string) Service {
	return Service{manager: NewManager(cwd)}
}

// Create writes a new project-local TasteCode skill under .tastecode/skills.
func (s Service) Create(req CreateRequest) (CatalogEntry, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return CatalogEntry{}, fmt.Errorf("skill name must not be empty")
	}
	slug := slugify(name)
	if slug == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\\`) {
		return CatalogEntry{}, fmt.Errorf("skill name %q cannot be converted to a safe skill name", name)
	}
	root := s.manager.TasteCodeProjectSkillsDir()
	targetDir := filepath.Join(root, slug)
	targetFile := filepath.Join(targetDir, "SKILL.md")
	if err := ensureManagedSkillPath(root, targetFile); err != nil {
		return CatalogEntry{}, err
	}
	if exists(targetDir) {
		return CatalogEntry{}, fmt.Errorf("skill %q already exists", slug)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return CatalogEntry{}, fmt.Errorf("create skill directory: %w", err)
	}
	markdown := strings.TrimSpace(req.Markdown)
	if markdown == "" {
		markdown = "# " + name + "\n\nDescribe when and how to use this skill."
	}
	content := skillMarkdownWithFrontmatter(name, req.Description, markdown)
	if err := os.WriteFile(targetFile, []byte(content), 0o644); err != nil {
		return CatalogEntry{}, fmt.Errorf("write skill file: %w", err)
	}
	return CatalogEntry{
		ID:          "project:" + slug,
		Name:        name,
		Slug:        slug,
		Description: strings.TrimSpace(req.Description),
		Source:      "project",
		Origin:      ".tastecode",
		Format:      "skill",
		Path:        targetFile,
		Editable:    true,
		ReadOnly:    false,
	}, nil
}

func skillMarkdownWithFrontmatter(name, description, markdown string) string {
	markdown = strings.TrimSpace(markdown)
	if strings.HasPrefix(markdown, "---\n") {
		return markdown + "\n"
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: ")
	b.WriteString(name)
	b.WriteString("\n")
	if strings.TrimSpace(description) != "" {
		b.WriteString("description: ")
		b.WriteString(strings.TrimSpace(description))
		b.WriteString("\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(markdown)
	b.WriteString("\n")
	return b.String()
}

func ensureManagedSkillPath(root, path string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve skill root: %w", err)
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve skill path: %w", err)
	}
	rootEval, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		if os.IsNotExist(err) {
			rootEval = rootAbs
		} else {
			return fmt.Errorf("resolve skill root symlink: %w", err)
		}
	}
	parentEval, err := filepath.EvalSymlinks(filepath.Dir(pathAbs))
	if err != nil {
		if os.IsNotExist(err) {
			parentEval = filepath.Dir(pathAbs)
		} else {
			return fmt.Errorf("resolve skill parent symlink: %w", err)
		}
	}
	rootClean := filepath.Clean(rootEval)
	parentClean := filepath.Clean(parentEval)
	if parentClean != rootClean && !strings.HasPrefix(parentClean, rootClean+string(os.PathSeparator)) {
		return fmt.Errorf("skill path escapes managed .tastecode/skills root")
	}
	pathClean := filepath.Clean(pathAbs)
	if pathClean != rootClean && !strings.HasPrefix(pathClean, rootClean+string(os.PathSeparator)) {
		return fmt.Errorf("skill path escapes managed .tastecode/skills root")
	}
	return nil
}
```

- [ ] **Step 5: Run tests and verify they pass**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills -run 'TestServiceCreate' -count=1
```

Expected: PASS.

- [ ] **Step 6: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/skills/manager.go go/internal/skills/runtime_service.go go/internal/skills/runtime_service_test.go
git commit -m "feat: add runtime skill service foundation"
```

---

### Task 2: Go Catalog, Detail, Update, Delete, Copy, and Doctor

**Files:**
- Modify: `go/internal/skills/runtime_service.go`
- Modify: `go/internal/skills/runtime_service_test.go`

- [ ] **Step 1: Add failing service tests for catalog and mutability**

Append to `go/internal/skills/runtime_service_test.go`:

```go
func TestServiceListAndGetDetail(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)
	created, err := svc.Create(CreateRequest{Name: "API Reviewer", Description: "Review APIs", Markdown: "# API Reviewer"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	entries, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries len = %d, want 1: %#v", len(entries), entries)
	}
	if entries[0].ID != created.ID || !entries[0].Editable {
		t.Fatalf("entry = %#v, created = %#v", entries[0], created)
	}

	detail, err := svc.Get(created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if detail.Markdown == "" || !strings.Contains(detail.Markdown, "# API Reviewer") {
		t.Fatalf("detail markdown = %q", detail.Markdown)
	}
}

func TestServiceUpdateAndDeleteOnlyTasteCodeProjectSkill(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)
	created, err := svc.Create(CreateRequest{Name: "Local Skill", Markdown: "# Local Skill"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	updated, err := svc.Update(created.ID, UpdateRequest{Markdown: "---\nname: Local Skill\n---\n\n# Changed\n"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !strings.Contains(updated.Markdown, "# Changed") {
		t.Fatalf("updated markdown = %q", updated.Markdown)
	}

	legacyDir := filepath.Join(root, ".claude", "skills", "legacy")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "SKILL.md"), []byte("---\nname: Legacy\n---\n\n# Legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyEntries, err := svc.List()
	if err != nil {
		t.Fatalf("List legacy: %v", err)
	}
	var legacyID string
	for _, entry := range legacyEntries {
		if entry.Name == "Legacy" {
			legacyID = entry.ID
			if entry.Editable || !entry.ReadOnly {
				t.Fatalf("legacy entry should be read-only: %#v", entry)
			}
		}
	}
	if legacyID == "" {
		t.Fatalf("legacy skill not listed: %#v", legacyEntries)
	}
	if _, err := svc.Update(legacyID, UpdateRequest{Markdown: "# Nope"}); err == nil {
		t.Fatal("Update succeeded for read-only legacy skill")
	}
	if err := svc.Delete(legacyID); err == nil {
		t.Fatal("Delete succeeded for read-only legacy skill")
	}

	if err := svc.Delete(created.ID); err != nil {
		t.Fatalf("Delete project skill: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".tastecode", "skills", "local-skill")); !os.IsNotExist(err) {
		t.Fatalf("project skill dir still exists or stat failed: %v", err)
	}
}

func TestServiceCopyReadOnlySkillToProject(t *testing.T) {
	root := t.TempDir()
	legacyDir := filepath.Join(root, ".claude", "skills", "legacy")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "SKILL.md"), []byte("---\nname: Legacy\ndescription: Old skill\n---\n\n# Legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(root)
	entries, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	var legacyID string
	for _, entry := range entries {
		if entry.Name == "Legacy" {
			legacyID = entry.ID
		}
	}
	if legacyID == "" {
		t.Fatal("missing legacy skill")
	}

	copied, err := svc.Copy(legacyID, CopyRequest{Name: "Legacy Copy"})
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if copied.ID != "project:legacy-copy" || !copied.Editable {
		t.Fatalf("copied = %#v", copied)
	}
	if _, err := os.Stat(filepath.Join(root, ".tastecode", "skills", "legacy-copy", "SKILL.md")); err != nil {
		t.Fatalf("copied file missing: %v", err)
	}
}
```

- [ ] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills -run 'TestService(List|Update|Copy)' -count=1
```

Expected: FAIL because `List`, `Get`, `Update`, `Delete`, and `Copy` are not implemented.

- [ ] **Step 3: Implement catalog ID/source helpers and list/detail**

In `go/internal/skills/runtime_service.go`, add after `Create`:

```go
// List returns all discovered skills as normalized catalog entries.
func (s Service) List() ([]CatalogEntry, error) {
	items, err := s.manager.List()
	if err != nil {
		return nil, err
	}
	entries := make([]CatalogEntry, 0, len(items))
	for _, item := range items {
		entries = append(entries, s.entryFromSkill(item))
	}
	return entries, nil
}

// Get returns one skill and its Markdown content.
func (s Service) Get(id string) (CatalogDetail, error) {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return CatalogDetail{}, err
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil {
		return CatalogDetail{}, fmt.Errorf("read skill file: %w", err)
	}
	return CatalogDetail{CatalogEntry: entry, Markdown: string(data)}, nil
}

func (s Service) resolveCatalogEntry(id string) (CatalogEntry, Skill, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return CatalogEntry{}, Skill{}, fmt.Errorf("skill id must not be empty")
	}
	items, err := s.manager.List()
	if err != nil {
		return CatalogEntry{}, Skill{}, err
	}
	for _, item := range items {
		entry := s.entryFromSkill(item)
		if entry.ID == id || item.Slug == id || item.Name == id {
			return entry, item, nil
		}
	}
	return CatalogEntry{}, Skill{}, fmt.Errorf("unknown skill: %s", id)
}

func (s Service) entryFromSkill(item Skill) CatalogEntry {
	source := skillSource(item)
	editable := s.isTasteCodeProjectSkillPath(item.Path)
	readOnly := !editable
	id := source + ":" + item.Slug
	if source != "project" {
		id = source + ":" + item.Slug + ":" + shortPathID(item.Path)
	}
	return CatalogEntry{
		ID:          id,
		Name:        item.Name,
		Slug:        item.Slug,
		Description: item.Description,
		Source:      source,
		Origin:      item.Origin,
		Format:      item.Format,
		Path:        item.Path,
		Editable:    editable,
		ReadOnly:    readOnly,
	}
}

func skillSource(item Skill) string {
	origin := strings.ToLower(strings.TrimSpace(item.Origin))
	path := filepath.ToSlash(item.Path)
	switch {
	case item.Project && strings.Contains(path, "/.tastecode/skills/"):
		return "project"
	case item.Project:
		return "compatibility"
	case strings.Contains(origin, "plugin"):
		return "plugin"
	case strings.Contains(origin, "AutoByTaste") || strings.Contains(path, "/assets/skills/"):
		return "bundled"
	default:
		return "user"
	}
}

func shortPathID(path string) string {
	clean := filepath.ToSlash(filepath.Clean(path))
	clean = strings.Trim(clean, "/")
	clean = strings.ReplaceAll(clean, "/", "-")
	clean = strings.ReplaceAll(clean, ".", "-")
	if len(clean) > 80 {
		return clean[len(clean)-80:]
	}
	return clean
}

func (s Service) isTasteCodeProjectSkillPath(path string) bool {
	root := s.manager.TasteCodeProjectSkillsDir()
	if err := ensureManagedSkillPath(root, path); err != nil {
		return false
	}
	return filepath.Base(path) == "SKILL.md"
}
```

- [ ] **Step 4: Implement update, delete, and copy**

In `go/internal/skills/runtime_service.go`, add:

```go
// Update rewrites Markdown for an editable TasteCode-native project skill.
func (s Service) Update(id string, req UpdateRequest) (CatalogDetail, error) {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return CatalogDetail{}, err
	}
	if !entry.Editable || !s.isTasteCodeProjectSkillPath(skill.Path) {
		return CatalogDetail{}, fmt.Errorf("skill %q is read-only", entry.Name)
	}
	markdown := strings.TrimSpace(req.Markdown)
	if markdown == "" {
		return CatalogDetail{}, fmt.Errorf("markdown must not be empty")
	}
	if err := os.WriteFile(skill.Path, []byte(markdown+"\n"), 0o644); err != nil {
		return CatalogDetail{}, fmt.Errorf("write skill file: %w", err)
	}
	return s.Get(entry.ID)
}

// Delete removes one editable TasteCode-native project skill directory.
func (s Service) Delete(id string) error {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return err
	}
	if !entry.Editable || !s.isTasteCodeProjectSkillPath(skill.Path) {
		return fmt.Errorf("skill %q is read-only", entry.Name)
	}
	root := s.manager.TasteCodeProjectSkillsDir()
	dir := filepath.Dir(skill.Path)
	if err := ensureManagedSkillPath(root, filepath.Join(dir, "SKILL.md")); err != nil {
		return err
	}
	if filepath.Clean(dir) == filepath.Clean(root) {
		return fmt.Errorf("refusing to remove skill root")
	}
	return removeManagedSkillDir(root, dir)
}

// Copy copies a resolved skill into .tastecode/skills with an editable slug.
func (s Service) Copy(id string, req CopyRequest) (CatalogEntry, error) {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return CatalogEntry{}, err
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil {
		return CatalogEntry{}, fmt.Errorf("read source skill: %w", err)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = entry.Name
	}
	return s.Create(CreateRequest{Name: name, Description: entry.Description, Markdown: string(data)})
}
```

- [ ] **Step 5: Run service tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills -count=1
```

Expected: PASS for `internal/skills`.

- [ ] **Step 6: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/skills/runtime_service.go go/internal/skills/runtime_service_test.go
git commit -m "feat: add runtime skill catalog operations"
```

---

### Task 3: Web Runtime `/api/skills` Endpoints

**Files:**
- Create: `go/internal/webui/skills_handlers.go`
- Modify: `go/internal/webui/server.go`
- Modify: `go/internal/webui/server_test.go`

- [x] **Step 1: Add failing route tests**

Append to `go/internal/webui/server_test.go`:

```go
func TestSkillsAPIListCreateGetUpdateCopyDelete(t *testing.T) {
	cwd := t.TempDir()
	handler := NewHandler(Config{CWD: cwd})

	createBody := strings.NewReader(`{"name":"API Reviewer","description":"Review APIs","markdown":"# API Reviewer"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/skills", createBody)
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct{ Skill struct{ ID string `json:"id"` } `json:"skill"` }
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if createResp.Skill.ID != "project:api-reviewer" {
		t.Fatalf("skill id = %q", createResp.Skill.ID)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/skills", nil)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d body = %s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "API Reviewer") {
		t.Fatalf("list body missing skill: %s", listRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/skills/project:api-reviewer", nil)
	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), "# API Reviewer") {
		t.Fatalf("get status/body = %d %s", getRec.Code, getRec.Body.String())
	}

	updateReq := httptest.NewRequest(http.MethodPut, "/api/skills/project:api-reviewer", strings.NewReader(`{"markdown":"---\nname: API Reviewer\n---\n\n# Changed"}`))
	updateReq.Header.Set("Content-Type", "application/json")
	updateRec := httptest.NewRecorder()
	handler.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK || !strings.Contains(updateRec.Body.String(), "# Changed") {
		t.Fatalf("update status/body = %d %s", updateRec.Code, updateRec.Body.String())
	}

	copyReq := httptest.NewRequest(http.MethodPost, "/api/skills/project:api-reviewer/copy", strings.NewReader(`{"name":"API Reviewer Copy"}`))
	copyReq.Header.Set("Content-Type", "application/json")
	copyRec := httptest.NewRecorder()
	handler.ServeHTTP(copyRec, copyReq)
	if copyRec.Code != http.StatusCreated || !strings.Contains(copyRec.Body.String(), "api-reviewer-copy") {
		t.Fatalf("copy status/body = %d %s", copyRec.Code, copyRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/skills/project:api-reviewer", nil)
	deleteRec := httptest.NewRecorder()
	handler.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("delete status/body = %d %s", deleteRec.Code, deleteRec.Body.String())
	}
}
```

If `server_test.go` does not already import `encoding/json`, `net/http`, `net/http/httptest`, or `strings`, add missing imports to the existing import block.

- [x] **Step 2: Run route test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestSkillsAPIListCreateGetUpdateCopyDelete -count=1
```

Expected: FAIL/404 because `/api/skills` routes are not registered.

- [x] **Step 3: Register skill routes**

In `go/internal/webui/server.go`, in `NewHandler` near `/api/plugins`, add:

```go
	mux.HandleFunc("/api/skills", server.handleSkills)
	mux.HandleFunc("/api/skills/doctor", server.handleSkillsDoctor)
	mux.HandleFunc("/api/skills/", server.handleSkillAction)
```

Place these before `/api/plugins/` and before broad route patterns do not matter for `ServeMux`, but keep them grouped with plugin routes.

- [x] **Step 4: Implement handlers in focused file**

Create `go/internal/webui/skills_handlers.go`:

```go
package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	skillspkg "github.com/autobytaste-lab/tastecode-go/internal/skills"
)

type skillsResponse struct {
	Skills []skillspkg.CatalogEntry `json:"skills"`
}

type skillResponse struct {
	Skill skillspkg.CatalogEntry `json:"skill"`
}

type skillDetailResponse struct {
	Skill skillspkg.CatalogDetail `json:"skill"`
}

func (s *Server) handleSkills(w http.ResponseWriter, r *http.Request) {
	svc := skillspkg.NewService(s.workspaceForRequest(r))
	switch r.Method {
	case http.MethodGet:
		entries, err := svc.List()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, skillsResponse{Skills: entries})
	case http.MethodPost:
		var req skillspkg.CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		entry, err := svc.Create(req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, skillResponse{Skill: entry})
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleSkillAction(w http.ResponseWriter, r *http.Request) {
	svc := skillspkg.NewService(s.workspaceForRequest(r))
	path := strings.TrimPrefix(r.URL.Path, "/api/skills/")
	path = strings.Trim(path, "/")
	if path == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "missing skill id"})
		return
	}
	copyAction := strings.HasSuffix(path, "/copy")
	id := path
	if copyAction {
		id = strings.TrimSuffix(path, "/copy")
		id = strings.TrimSuffix(id, "/")
	}
	id, err := urlPathUnescape(id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if copyAction {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		var req skillspkg.CopyRequest
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&req)
		}
		entry, err := svc.Copy(id, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, skillResponse{Skill: entry})
		return
	}

	switch r.Method {
	case http.MethodGet:
		detail, err := svc.Get(id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, skillDetailResponse{Skill: detail})
	case http.MethodPut:
		var req skillspkg.UpdateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
			return
		}
		detail, err := svc.Update(id, req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, skillDetailResponse{Skill: detail})
	case http.MethodDelete:
		if err := svc.Delete(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *Server) handleSkillsDoctor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	manager := skillspkg.NewManager(s.workspaceForRequest(r))
	result := manager.Doctor()
	writeJSON(w, http.StatusOK, result)
}
```

If `urlPathUnescape` does not exist in `webui`, replace its usage with `url.PathUnescape` and import `net/url`:

```go
	id, err := url.PathUnescape(id)
```

- [x] **Step 5: Run route tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui -run TestSkillsAPIListCreateGetUpdateCopyDelete -count=1
```

Expected: PASS.

- [x] **Step 6: Run related Go tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills ./internal/webui -count=1
```

Expected: PASS.

- [x] **Step 7: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/webui/skills_handlers.go go/internal/webui/server.go go/internal/webui/server_test.go
git commit -m "feat: expose skill manager runtime api"
```

---

### Task 4: Dart Runtime Models and API Client

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Add model parsing unit/widget-adjacent tests**

In `clients/flutter/tastecode_ui/test/widget_test.dart`, add tests near existing runtime model tests:

```dart
test('SkillCatalogEntry parses source and mutability', () {
  final entry = SkillCatalogEntry.fromJson({
    'id': 'project:api-reviewer',
    'name': 'API Reviewer',
    'slug': 'api-reviewer',
    'description': 'Review APIs',
    'source': 'project',
    'origin': '.tastecode',
    'format': 'skill',
    'path': '/tmp/.tastecode/skills/api-reviewer/SKILL.md',
    'editable': true,
    'readOnly': false,
  });

  expect(entry.id, 'project:api-reviewer');
  expect(entry.name, 'API Reviewer');
  expect(entry.editable, isTrue);
  expect(entry.readOnly, isFalse);
  expect(entry.sourceLabel, 'Project');
});

test('SkillDetail parses markdown', () {
  final detail = SkillDetail.fromJson({
    'id': 'project:api-reviewer',
    'name': 'API Reviewer',
    'slug': 'api-reviewer',
    'source': 'project',
    'format': 'skill',
    'editable': true,
    'readOnly': false,
    'markdown': '# API Reviewer',
  });

  expect(detail.markdown, '# API Reviewer');
  expect(detail.toActiveRef().id, 'project:api-reviewer');
});
```

- [x] **Step 2: Run Flutter test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'SkillCatalogEntry parses source and mutability'
```

Expected: FAIL because `SkillCatalogEntry` and `SkillDetail` do not exist.

- [x] **Step 3: Add skill DTOs**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, near plugin DTOs, add:

```dart
class SkillCatalogEntry {
  const SkillCatalogEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.source,
    required this.format,
    required this.editable,
    required this.readOnly,
    this.description = '',
    this.origin = '',
    this.path = '',
    this.warning = '',
  });

  final String id;
  final String name;
  final String slug;
  final String description;
  final String source;
  final String origin;
  final String format;
  final String path;
  final bool editable;
  final bool readOnly;
  final String warning;

  factory SkillCatalogEntry.fromJson(Map<String, dynamic> json) {
    return SkillCatalogEntry(
      id: _string(json['id']),
      name: _string(json['name']),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly']),
      warning: _string(json['warning']),
    );
  }

  String get sourceLabel {
    switch (source.trim().toLowerCase()) {
      case 'project':
        return 'Project';
      case 'user':
        return 'User';
      case 'bundled':
        return 'Bundled';
      case 'plugin':
        return 'Plugin';
      case 'compatibility':
        return 'Compatibility';
      default:
        return source.trim().isEmpty ? 'Skill' : source.trim();
    }
  }

  ActiveSkillRef toActiveRef({bool primary = false}) {
    return ActiveSkillRef(
      id: id,
      name: name,
      source: source,
      path: path,
      primary: primary,
    );
  }
}

class SkillDetail extends SkillCatalogEntry {
  const SkillDetail({
    required super.id,
    required super.name,
    required super.slug,
    required super.source,
    required super.format,
    required super.editable,
    required super.readOnly,
    required this.markdown,
    super.description,
    super.origin,
    super.path,
    super.warning,
  });

  final String markdown;

  factory SkillDetail.fromJson(Map<String, dynamic> json) {
    return SkillDetail(
      id: _string(json['id']),
      name: _string(json['name']),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly']),
      warning: _string(json['warning']),
      markdown: _string(json['markdown']),
    );
  }
}

class ActiveSkillRef {
  const ActiveSkillRef({
    required this.id,
    required this.name,
    required this.source,
    this.path = '',
    this.primary = false,
  });

  final String id;
  final String name;
  final String source;
  final String path;
  final bool primary;

  factory ActiveSkillRef.fromJson(Map<String, dynamic> json) {
    return ActiveSkillRef(
      id: _string(json['id']),
      name: _string(json['name']),
      source: _string(json['source']),
      path: _string(json['path']),
      primary: _bool(json['primary']),
    );
  }

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'source': source,
        if (path.trim().isNotEmpty) 'path': path,
        'primary': primary,
      };
}
```

If `_bool` does not exist, add near `_string`/JSON helpers:

```dart
bool _bool(Object? value) => value == true || value == 'true';
```

- [x] **Step 4: Add `RuntimeApi` skill methods**

In `RuntimeApi` in `runtime_models.dart`, near `fetchPlugins()`, add:

```dart
Future<List<SkillCatalogEntry>> fetchSkills({String? cwd}) async {
  final response = await _client.get(_uri(_withWorkspaceQuery('/api/skills', cwd)));
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  final body = _jsonMap(jsonDecode(response.body));
  return _list(body['skills'])
      .map((item) => SkillCatalogEntry.fromJson(_jsonMap(item)))
      .toList();
}

Future<SkillDetail> fetchSkill(String id, {String? cwd}) async {
  final response = await _client.get(
    _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
  );
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  final body = _jsonMap(jsonDecode(response.body));
  return SkillDetail.fromJson(_jsonMap(body['skill']));
}

Future<SkillCatalogEntry> createSkill({
  required String name,
  required String markdown,
  String description = '',
  String? cwd,
}) async {
  final response = await _client.post(
    _uri(_withWorkspaceQuery('/api/skills', cwd)),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode({
      'name': name,
      'description': description,
      'markdown': markdown,
    }),
  );
  if (response.statusCode != 201) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  final body = _jsonMap(jsonDecode(response.body));
  return SkillCatalogEntry.fromJson(_jsonMap(body['skill']));
}

Future<SkillDetail> updateSkill({
  required String id,
  required String markdown,
  String? cwd,
}) async {
  final response = await _client.put(
    _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode({'markdown': markdown}),
  );
  if (response.statusCode != 200) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  final body = _jsonMap(jsonDecode(response.body));
  return SkillDetail.fromJson(_jsonMap(body['skill']));
}

Future<void> deleteSkill(String id, {String? cwd}) async {
  final response = await _client.delete(
    _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
  );
  if (response.statusCode != 204) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
}

Future<SkillCatalogEntry> copySkill({
  required String id,
  String name = '',
  String? cwd,
}) async {
  final response = await _client.post(
    _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}/copy', cwd)),
    headers: {'Content-Type': 'application/json'},
    body: jsonEncode({'name': name}),
  );
  if (response.statusCode != 201) {
    throw TasteCodeApiException(response.statusCode, response.body);
  }
  final body = _jsonMap(jsonDecode(response.body));
  return SkillCatalogEntry.fromJson(_jsonMap(body['skill']));
}
```

- [x] **Step 5: Run Dart tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'SkillCatalogEntry parses source and mutability'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'SkillDetail parses markdown'
```

Expected: PASS.

- [x] **Step 6: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add flutter skill api models"
```

---

### Task 5: Flutter Skills Manager Page UI

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_shell.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Add failing widget test for Skills manager rendering**

In `widget_test.dart`, add:

```dart
testWidgets('SkillsManagerPage filters and selects skills', (tester) async {
  final entries = [
    const SkillCatalogEntry(
      id: 'project:api-reviewer',
      name: 'API Reviewer',
      slug: 'api-reviewer',
      description: 'Review APIs',
      source: 'project',
      format: 'skill',
      editable: true,
      readOnly: false,
    ),
    const SkillCatalogEntry(
      id: 'bundled:writing-plans',
      name: 'writing-plans',
      slug: 'writing-plans',
      source: 'bundled',
      format: 'skill',
      editable: false,
      readOnly: true,
    ),
  ];

  await tester.pumpWidget(MaterialApp(
    home: SkillsManagerPage(
      skills: entries,
      selectedSkill: const SkillDetail(
        id: 'project:api-reviewer',
        name: 'API Reviewer',
        slug: 'api-reviewer',
        description: 'Review APIs',
        source: 'project',
        format: 'skill',
        editable: true,
        readOnly: false,
        markdown: '# API Reviewer',
      ),
      loading: false,
      saving: false,
      error: '',
      onRefresh: () async {},
      onSelectSkill: (_) async {},
      onCreateSkill: (_, __) async {},
      onSaveSkill: (_, __) async {},
      onDeleteSkill: (_) async {},
      onCopySkill: (_, __) async {},
      onRunSkill: (_) async {},
      onAddSkillToChat: (_) async {},
    ),
  ));

  expect(find.text('Skills'), findsOneWidget);
  expect(find.text('API Reviewer'), findsWidgets);
  expect(find.text('Project'), findsWidgets);
  expect(find.text('Editable'), findsOneWidget);
  expect(find.text('# API Reviewer'), findsOneWidget);

  await tester.enterText(find.byType(TextField).first, 'writing');
  await tester.pump();
  expect(find.text('writing-plans'), findsOneWidget);
  expect(find.text('API Reviewer'), findsNothing);
});
```

- [x] **Step 2: Run widget test and verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'SkillsManagerPage filters and selects skills'
```

Expected: FAIL because `SkillsManagerPage` does not exist/export.

- [x] **Step 3: Create Skills manager widget**

Create `clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart`:

```dart
part of '../tastecode_ui.dart';

enum SkillManagerFilter { all, project, user, bundled, plugin, editable, readOnly }

class SkillsManagerPage extends StatefulWidget {
  const SkillsManagerPage({
    super.key,
    required this.skills,
    required this.selectedSkill,
    required this.loading,
    required this.saving,
    required this.error,
    required this.onRefresh,
    required this.onSelectSkill,
    required this.onCreateSkill,
    required this.onSaveSkill,
    required this.onDeleteSkill,
    required this.onCopySkill,
    required this.onRunSkill,
    required this.onAddSkillToChat,
  });

  final List<SkillCatalogEntry> skills;
  final SkillDetail? selectedSkill;
  final bool loading;
  final bool saving;
  final String error;
  final Future<void> Function() onRefresh;
  final Future<void> Function(SkillCatalogEntry skill) onSelectSkill;
  final Future<void> Function(String name, String markdown) onCreateSkill;
  final Future<void> Function(String id, String markdown) onSaveSkill;
  final Future<void> Function(String id) onDeleteSkill;
  final Future<void> Function(String id, String name) onCopySkill;
  final Future<void> Function(SkillCatalogEntry skill) onRunSkill;
  final Future<void> Function(SkillCatalogEntry skill) onAddSkillToChat;

  @override
  State<SkillsManagerPage> createState() => _SkillsManagerPageState();
}

class _SkillsManagerPageState extends State<SkillsManagerPage> {
  final _searchController = TextEditingController();
  final _markdownController = TextEditingController();
  SkillManagerFilter _filter = SkillManagerFilter.all;
  String _editingSkillId = '';

  @override
  void didUpdateWidget(covariant SkillsManagerPage oldWidget) {
    super.didUpdateWidget(oldWidget);
    final selected = widget.selectedSkill;
    if (selected != null && selected.id != _editingSkillId) {
      _editingSkillId = selected.id;
      _markdownController.text = selected.markdown;
    }
  }

  @override
  void dispose() {
    _searchController.dispose();
    _markdownController.dispose();
    super.dispose();
  }

  List<SkillCatalogEntry> get _filteredSkills {
    final query = _searchController.text.trim().toLowerCase();
    return widget.skills.where((skill) {
      final matchesQuery = query.isEmpty ||
          skill.name.toLowerCase().contains(query) ||
          skill.description.toLowerCase().contains(query) ||
          skill.source.toLowerCase().contains(query);
      if (!matchesQuery) return false;
      switch (_filter) {
        case SkillManagerFilter.all:
          return true;
        case SkillManagerFilter.project:
          return skill.source == 'project';
        case SkillManagerFilter.user:
          return skill.source == 'user' || skill.source == 'compatibility';
        case SkillManagerFilter.bundled:
          return skill.source == 'bundled';
        case SkillManagerFilter.plugin:
          return skill.source == 'plugin';
        case SkillManagerFilter.editable:
          return skill.editable;
        case SkillManagerFilter.readOnly:
          return skill.readOnly;
      }
    }).toList();
  }

  @override
  Widget build(BuildContext context) {
    final selected = widget.selectedSkill;
    return Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Expanded(
                child: Text('Skills', style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700)),
              ),
              TextButton.icon(
                onPressed: widget.loading ? null : widget.onRefresh,
                icon: const Icon(Icons.refresh, size: 16),
                label: const Text('Refresh'),
              ),
              const SizedBox(width: 8),
              FilledButton.icon(
                onPressed: widget.saving ? null : _showCreateDialog,
                icon: const Icon(Icons.add, size: 16),
                label: const Text('New Skill'),
              ),
            ],
          ),
          if (widget.error.trim().isNotEmpty) ...[
            const SizedBox(height: 12),
            Text(widget.error, style: const TextStyle(color: tcRed)),
          ],
          const SizedBox(height: 16),
          Expanded(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                SizedBox(width: 340, child: _buildList()),
                const SizedBox(width: 18),
                Expanded(child: selected == null ? _emptyDetail() : _buildDetail(selected)),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildList() {
    final skills = _filteredSkills;
    return Column(
      children: [
        TextField(
          controller: _searchController,
          decoration: const InputDecoration(prefixIcon: Icon(Icons.search), hintText: 'Search skills'),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 10),
        Wrap(
          spacing: 6,
          children: [
            for (final filter in SkillManagerFilter.values)
              ChoiceChip(
                label: Text(_filterLabel(filter)),
                selected: _filter == filter,
                onSelected: (_) => setState(() => _filter = filter),
              ),
          ],
        ),
        const SizedBox(height: 10),
        Expanded(
          child: ListView.builder(
            itemCount: skills.length,
            itemBuilder: (context, index) {
              final skill = skills[index];
              final selected = widget.selectedSkill?.id == skill.id;
              return Card(
                color: selected ? const Color(0x223366ff) : null,
                child: ListTile(
                  title: Text(skill.name),
                  subtitle: Text(skill.description.trim().isEmpty ? skill.origin : skill.description),
                  trailing: Wrap(spacing: 6, children: [
                    _badge(skill.sourceLabel),
                    _badge(skill.editable ? 'Editable' : 'Read-only'),
                  ]),
                  onTap: () => widget.onSelectSkill(skill),
                ),
              );
            },
          ),
        ),
      ],
    );
  }

  Widget _buildDetail(SkillDetail skill) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Row(
          children: [
            Expanded(child: Text(skill.name, style: const TextStyle(fontSize: 20, fontWeight: FontWeight.w700))),
            _badge(skill.sourceLabel),
            const SizedBox(width: 6),
            _badge(skill.editable ? 'Editable' : 'Read-only'),
          ],
        ),
        const SizedBox(height: 6),
        Text(skill.path.isEmpty ? skill.origin : skill.path, style: const TextStyle(color: tcMuted, fontSize: 12)),
        const SizedBox(height: 12),
        Row(
          children: [
            FilledButton(onPressed: () => widget.onRunSkill(skill), child: const Text('Run Skill')),
            const SizedBox(width: 8),
            OutlinedButton(onPressed: () => widget.onAddSkillToChat(skill), child: const Text('Add to Chat')),
            const Spacer(),
            if (skill.readOnly)
              OutlinedButton(onPressed: () => _showCopyDialog(skill), child: const Text('Copy to Project')),
            if (skill.editable) ...[
              OutlinedButton(
                onPressed: widget.saving ? null : () => widget.onSaveSkill(skill.id, _markdownController.text),
                child: const Text('Save'),
              ),
              const SizedBox(width: 8),
              TextButton(
                onPressed: widget.saving ? null : () => _confirmDelete(skill),
                child: const Text('Delete'),
              ),
            ],
          ],
        ),
        const SizedBox(height: 12),
        Expanded(
          child: TextField(
            controller: _markdownController,
            readOnly: skill.readOnly,
            maxLines: null,
            expands: true,
            textAlignVertical: TextAlignVertical.top,
            decoration: const InputDecoration(border: OutlineInputBorder(), hintText: 'Skill Markdown'),
          ),
        ),
      ],
    );
  }

  Widget _emptyDetail() => const Center(child: Text('Select a skill to view Markdown.'));

  Widget _badge(String label) => Chip(label: Text(label), visualDensity: VisualDensity.compact);

  String _filterLabel(SkillManagerFilter filter) {
    switch (filter) {
      case SkillManagerFilter.all:
        return 'All';
      case SkillManagerFilter.project:
        return 'Project';
      case SkillManagerFilter.user:
        return 'User';
      case SkillManagerFilter.bundled:
        return 'Bundled';
      case SkillManagerFilter.plugin:
        return 'Plugin';
      case SkillManagerFilter.editable:
        return 'Editable';
      case SkillManagerFilter.readOnly:
        return 'Read-only';
    }
  }

  Future<void> _showCreateDialog() async {
    final nameController = TextEditingController();
    final markdownController = TextEditingController(text: '# New Skill\n\nDescribe when and how to use this skill.');
    final result = await showDialog<(String, String)>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('New Skill'),
        content: SizedBox(
          width: 520,
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            TextField(controller: nameController, decoration: const InputDecoration(labelText: 'Name')),
            const SizedBox(height: 12),
            TextField(controller: markdownController, maxLines: 8, decoration: const InputDecoration(labelText: 'Markdown')),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(context, (nameController.text, markdownController.text)), child: const Text('Create')),
        ],
      ),
    );
    nameController.dispose();
    markdownController.dispose();
    if (result != null) await widget.onCreateSkill(result.$1, result.$2);
  }

  Future<void> _showCopyDialog(SkillCatalogEntry skill) async {
    final controller = TextEditingController(text: '${skill.name} Copy');
    final name = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Copy to Project'),
        content: TextField(controller: controller, decoration: const InputDecoration(labelText: 'Project skill name')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(context, controller.text), child: const Text('Copy')),
        ],
      ),
    );
    controller.dispose();
    if (name != null) await widget.onCopySkill(skill.id, name);
  }

  Future<void> _confirmDelete(SkillCatalogEntry skill) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text('Delete ${skill.name}?'),
        content: const Text('This removes the managed .tastecode skill directory.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: const Text('Delete')),
        ],
      ),
    );
    if (confirmed == true) await widget.onDeleteSkill(skill.id);
  }
}
```

- [x] **Step 4: Export the new part**

In `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`, add:

```dart
part 'components/skills_manager_page.dart';
```

near the other component parts.

- [x] **Step 5: Add home state and API glue**

In `taste_code_home.dart`, add fields:

```dart
List<SkillCatalogEntry> _skills = const [];
SkillDetail? _selectedSkill;
bool _skillsLoading = false;
bool _skillsSaving = false;
String _skillsError = '';
```

In `taste_code_home_runtime.dart`, add methods:

```dart
Future<void> _loadSkills() async {
  _setHomeState(() {
    _skillsLoading = true;
    _skillsError = '';
  });
  try {
    final skills = await _api.fetchSkills(cwd: _activeWorkspacePath);
    if (!mounted) return;
    _setHomeState(() {
      _skills = skills;
      _skillsLoading = false;
    });
  } catch (error) {
    if (!mounted) return;
    _setHomeState(() {
      _skillsLoading = false;
      _skillsError = 'Failed to load skills: $error';
    });
  }
}

Future<void> _selectSkill(SkillCatalogEntry skill) async {
  _setHomeState(() {
    _skillsLoading = true;
    _skillsError = '';
  });
  try {
    final detail = await _api.fetchSkill(skill.id, cwd: _activeWorkspacePath);
    if (!mounted) return;
    _setHomeState(() {
      _selectedSkill = detail;
      _skillsLoading = false;
    });
  } catch (error) {
    if (!mounted) return;
    _setHomeState(() {
      _skillsLoading = false;
      _skillsError = 'Failed to load skill: $error';
    });
  }
}

Future<void> _createSkill(String name, String markdown) async {
  _setHomeState(() => _skillsSaving = true);
  try {
    final entry = await _api.createSkill(name: name, markdown: markdown, cwd: _activeWorkspacePath);
    await _loadSkills();
    await _selectSkill(entry);
  } catch (error) {
    _setHomeState(() => _skillsError = 'Failed to create skill: $error');
  } finally {
    if (mounted) _setHomeState(() => _skillsSaving = false);
  }
}

Future<void> _saveSkill(String id, String markdown) async {
  _setHomeState(() => _skillsSaving = true);
  try {
    final detail = await _api.updateSkill(id: id, markdown: markdown, cwd: _activeWorkspacePath);
    await _loadSkills();
    _setHomeState(() => _selectedSkill = detail);
  } catch (error) {
    _setHomeState(() => _skillsError = 'Failed to save skill: $error');
  } finally {
    if (mounted) _setHomeState(() => _skillsSaving = false);
  }
}

Future<void> _deleteSkill(String id) async {
  _setHomeState(() => _skillsSaving = true);
  try {
    await _api.deleteSkill(id, cwd: _activeWorkspacePath);
    await _loadSkills();
    _setHomeState(() => _selectedSkill = null);
  } catch (error) {
    _setHomeState(() => _skillsError = 'Failed to delete skill: $error');
  } finally {
    if (mounted) _setHomeState(() => _skillsSaving = false);
  }
}

Future<void> _copySkill(String id, String name) async {
  _setHomeState(() => _skillsSaving = true);
  try {
    final entry = await _api.copySkill(id: id, name: name, cwd: _activeWorkspacePath);
    await _loadSkills();
    await _selectSkill(entry);
  } catch (error) {
    _setHomeState(() => _skillsError = 'Failed to copy skill: $error');
  } finally {
    if (mounted) _setHomeState(() => _skillsSaving = false);
  }
}
```

Also call `_loadSkills()` when opening the Plugins page or after runtime connects, next to existing `_loadPlugins()`.

- [x] **Step 6: Wire SkillsManagerPage into shell/body**

Where the standalone Plugins page body is built in `taste_code_home_shell.dart` or `taste_code_home.dart`, render:

```dart
SkillsManagerPage(
  skills: _skills,
  selectedSkill: _selectedSkill,
  loading: _skillsLoading,
  saving: _skillsSaving,
  error: _skillsError,
  onRefresh: _loadSkills,
  onSelectSkill: _selectSkill,
  onCreateSkill: _createSkill,
  onSaveSkill: _saveSkill,
  onDeleteSkill: _deleteSkill,
  onCopySkill: _copySkill,
  onRunSkill: _runSkillInNewChat,
  onAddSkillToChat: _addSkillToCurrentChat,
)
```

If the current Plugins page must keep existing plugin management content, wrap it in a tab view with tabs `Plugins` and `Skills`, and put `SkillsManagerPage` in the `Skills` tab.

- [x] **Step 7: Run widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'SkillsManagerPage filters and selects skills'
```

Expected: PASS.

- [x] **Step 8: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/skills_manager_page.dart clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_shell.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add flutter skills manager page"
```

---

### Task 6: Skill-Scoped Chats, Badges, Prefixes, and Prompt Composition

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- Create: `clients/flutter/tastecode_ui/lib/src/components/skill_badges.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [x] **Step 1: Add failing tests for active skill stack prompt composition**

In `widget_test.dart`, add pure Dart tests:

```dart
test('composeSkillPrompt prefixes skills in stack order', () {
  final prompt = composeSkillPrompt(
    userPrompt: 'Review this endpoint.',
    skills: const [
      ActiveSkillRef(id: 'project:api-reviewer', name: 'API Reviewer', source: 'project', primary: true),
      ActiveSkillRef(id: 'bundled:writing-plans', name: 'writing-plans', source: 'bundled'),
    ],
    details: const {
      'project:api-reviewer': '# API Reviewer\nCheck APIs.',
      'bundled:writing-plans': '# Writing Plans\nMake plans.',
    },
  );

  expect(prompt.indexOf('# API Reviewer'), lessThan(prompt.indexOf('# Writing Plans')));
  expect(prompt, contains('Review this endpoint.'));
  expect(prompt, contains('Active skills in stack order'));
});

test('ChatConversation reusable empty chat excludes skill scoped chats', () {
  final chat = ChatConversation(id: 'local-1', title: 'API Reviewer')
    ..activeSkills = const [
      ActiveSkillRef(id: 'project:api-reviewer', name: 'API Reviewer', source: 'project', primary: true),
    ];

  expect(chat.isReusableEmptyChat, isFalse);
});
```

- [x] **Step 2: Run tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'composeSkillPrompt prefixes skills in stack order'
```

Expected: FAIL because `composeSkillPrompt` and `ChatConversation.activeSkills` do not exist.

- [x] **Step 3: Add active skill stack to `ChatConversation`**

In `runtime_models.dart`, update `ChatConversation` constructor and fields:

```dart
ChatConversation({
  required this.id,
  required this.title,
  this.workspacePath = '',
  this.context,
  this.status = 'ready',
  List<ActiveSkillRef> activeSkills = const [],
  DateTime? createdAt,
})  : activeSkills = List<ActiveSkillRef>.from(activeSkills),
      createdAt = createdAt ?? DateTime.now();

final List<ActiveSkillRef> activeSkills;
```

Update `isReusableEmptyChat` to include:

```dart
activeSkills.isEmpty &&
```

- [x] **Step 4: Add prompt composition helper**

In `runtime_models.dart`, near chat helpers, add:

```dart
String composeSkillPrompt({
  required String userPrompt,
  required List<ActiveSkillRef> skills,
  required Map<String, String> details,
}) {
  if (skills.isEmpty) return userPrompt;
  final buffer = StringBuffer()
    ..writeln('Active skills in stack order:')
    ..writeln();
  for (var index = 0; index < skills.length; index++) {
    final skill = skills[index];
    final markdown = details[skill.id]?.trim() ?? '';
    buffer
      ..writeln('## Skill ${index + 1}: ${skill.name}')
      ..writeln('Source: ${skill.source}')
      ..writeln()
      ..writeln(markdown.isEmpty ? '(Skill Markdown unavailable; use the skill name and source as context.)' : markdown)
      ..writeln();
  }
  buffer
    ..writeln('## User prompt')
    ..write(userPrompt);
  return buffer.toString();
}
```

- [x] **Step 5: Create reusable badges widget**

Create `clients/flutter/tastecode_ui/lib/src/components/skill_badges.dart`:

```dart
part of '../tastecode_ui.dart';

class SkillStackBadges extends StatelessWidget {
  const SkillStackBadges({
    super.key,
    required this.skills,
    this.onRemove,
    this.onMoveEarlier,
    this.onMoveLater,
  });

  final List<ActiveSkillRef> skills;
  final ValueChanged<ActiveSkillRef>? onRemove;
  final ValueChanged<ActiveSkillRef>? onMoveEarlier;
  final ValueChanged<ActiveSkillRef>? onMoveLater;

  @override
  Widget build(BuildContext context) {
    if (skills.isEmpty) return const SizedBox.shrink();
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        for (var index = 0; index < skills.length; index++)
          InputChip(
            label: Text('@${skills[index].name}'),
            avatar: CircleAvatar(child: Text('${index + 1}', style: const TextStyle(fontSize: 10))),
            onDeleted: onRemove == null ? null : () => onRemove!(skills[index]),
          ),
      ],
    );
  }
}
```

Add part export in `tastecode_ui.dart`:

```dart
part 'components/skill_badges.dart';
```

- [x] **Step 6: Implement run/add skill chat callbacks**

In `taste_code_home_runtime.dart`, add:

```dart
Future<void> _runSkillInNewChat(SkillCatalogEntry skill) async {
  final ref = skill.toActiveRef(primary: true);
  final chat = _createLocalChat(
    title: skill.name,
    workspacePath: _activeWorkspacePath,
    activeSkills: [ref],
  );
  chat.messages.add(ChatMessage.assistant('Skill ${skill.name} is active for this chat. Future prompts include its Markdown context.'));
  _setHomeState(() {
    _chats.insert(0, chat);
    _activeChatId = chat.id;
    _pluginsPageVisible = false;
  });
}

Future<void> _addSkillToCurrentChat(SkillCatalogEntry skill) async {
  final chat = _activeChat;
  if (chat == null) return;
  if (chat.activeSkills.any((existing) => existing.id == skill.id)) return;
  _setHomeState(() {
    chat.activeSkills.add(skill.toActiveRef(primary: chat.activeSkills.isEmpty));
    chat.messages.add(ChatMessage.assistant('Added skill ${skill.name} to this chat.'));
  });
}
```

If `_createLocalChat` currently does not accept `activeSkills`, update its signature to pass the list into `ChatConversation`.

- [x] **Step 7: Compose prompts before streaming turns**

In the method that calls `_api.streamTurn(...)` or submits user prompts, before sending the prompt, add:

```dart
final activeSkills = List<ActiveSkillRef>.from(chat.activeSkills);
var promptForRuntime = prompt;
if (activeSkills.isNotEmpty) {
  final details = <String, String>{};
  for (final skill in activeSkills) {
    try {
      details[skill.id] = (await _api.fetchSkill(skill.id, cwd: chat.workspacePath)).markdown;
    } catch (_) {
      details[skill.id] = '';
    }
  }
  promptForRuntime = composeSkillPrompt(
    userPrompt: prompt,
    skills: activeSkills,
    details: details,
  );
}
```

Use `promptForRuntime` only for the runtime request. Keep the visible user message as the original `prompt` so chat history remains readable.

- [x] **Step 8: Render badges in chat header and composer**

In the chat header area in `taste_code_home_shell.dart` or `taste_code_home.dart`, render:

```dart
SkillStackBadges(
  skills: _activeChat?.activeSkills ?? const [],
  onRemove: _removeActiveSkillFromChat,
)
```

In `composer.dart`, add an optional `activeSkills` parameter to the composer widget constructor and render above the input:

```dart
if (widget.activeSkills.isNotEmpty) ...[
  SkillStackBadges(skills: widget.activeSkills, onRemove: widget.onRemoveActiveSkill),
  const SizedBox(height: 8),
]
```

Add `_removeActiveSkillFromChat` in home state:

```dart
void _removeActiveSkillFromChat(ActiveSkillRef skill) {
  final chat = _activeChat;
  if (chat == null) return;
  _setHomeState(() {
    chat.activeSkills.removeWhere((item) => item.id == skill.id);
    for (var i = 0; i < chat.activeSkills.length; i++) {
      final current = chat.activeSkills[i];
      chat.activeSkills[i] = ActiveSkillRef(
        id: current.id,
        name: current.name,
        source: current.source,
        path: current.path,
        primary: i == 0,
      );
    }
  });
}
```

- [x] **Step 9: Persist active skills in chat history/session DTOs**

In `taste_code_home_chat_history.dart`, where `ProjectChatHistoryItem` or session snapshots are created from `ChatConversation`, include:

```dart
'activeSkills': [for (final skill in chat.activeSkills) skill.toJson()],
```

Where restored, parse:

```dart
activeSkills: _list(json['activeSkills'])
    .map((item) => ActiveSkillRef.fromJson(_jsonMap(item)))
    .toList(),
```

If the existing persistence type does not use raw maps, add a `List<ActiveSkillRef> activeSkills` field following the existing pattern and default it to `const []`.

- [x] **Step 10: Run skill chat tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'composeSkillPrompt prefixes skills in stack order'
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart --plain-name 'ChatConversation reusable empty chat excludes skill scoped chats'
```

Expected: PASS.

- [x] **Step 11: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_runtime.dart clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart clients/flutter/tastecode_ui/lib/src/components/skill_badges.dart clients/flutter/tastecode_ui/lib/src/components/composer.dart clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart clients/flutter/tastecode_ui/test/widget_test.dart
git commit -m "feat: add skill scoped chat context"
```

---

### Task 7: Bundled AutoByTaste and Plugin Skill Catalog Entries

**Files:**
- Modify: `go/internal/skills/runtime_service.go`
- Modify: `go/internal/skills/runtime_service_test.go`

- [x] **Step 1: Add failing test for bundled AutoByTaste catalog**

Append to `runtime_service_test.go`:

```go
func TestServiceListIncludesBundledAutoByTasteWhenAssetsPresent(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets", "skills", "writing-plans")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "SKILL.md"), []byte("---\nname: writing-plans\ndescription: Write plans\n---\n\n# Writing Plans\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService(root)
	entries, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name == "writing-plans" {
			if entry.Source != "bundled" || !entry.ReadOnly || entry.Editable {
				t.Fatalf("bundled entry = %#v", entry)
			}
			return
		}
	}
	t.Fatalf("writing-plans not found in entries: %#v", entries)
}
```

- [x] **Step 2: Run test and verify it fails if bundled assets are not discovered**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills -run TestServiceListIncludesBundledAutoByTasteWhenAssetsPresent -count=1
```

Expected: FAIL unless current root discovery already includes `assets/skills`.

- [x] **Step 3: Add bundled asset discovery to service list**

In `runtime_service.go`, add a helper:

```go
func (s Service) bundledAutoByTasteEntries() []CatalogEntry {
	root := filepath.Join(s.manager.cwd, "assets", "skills")
	items, err := listRoot(Root{Path: root, Origin: "bundled AutoByTaste", Format: "skill", Project: false})
	if err != nil {
		return nil
	}
	entries := make([]CatalogEntry, 0, len(items))
	for _, item := range items {
		entry := s.entryFromSkill(item)
		entry.Source = "bundled"
		entry.Editable = false
		entry.ReadOnly = true
		entry.ID = "bundled:AutoByTaste:" + entry.Slug
		entries = append(entries, entry)
	}
	return entries
}
```

Update `List()` to append bundled entries and dedupe by `ID`:

```go
entries = append(entries, s.bundledAutoByTasteEntries()...)
entries = dedupeCatalogEntries(entries)
```

Add:

```go
func dedupeCatalogEntries(entries []CatalogEntry) []CatalogEntry {
	seen := map[string]struct{}{}
	out := make([]CatalogEntry, 0, len(entries))
	for _, entry := range entries {
		if _, ok := seen[entry.ID]; ok {
			continue
		}
		seen[entry.ID] = struct{}{}
		out = append(out, entry)
	}
	return out
}
```

Update `resolveCatalogEntry` to resolve against `List()` entries and read by `entry.Path` for bundled IDs if needed, or append bundled `Skill` values in an internal resolver.

- [x] **Step 4: Run bundled catalog test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills -run TestServiceListIncludesBundledAutoByTasteWhenAssetsPresent -count=1
```

Expected: PASS.

- [x] **Step 5: Commit Task 7**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/skills/runtime_service.go go/internal/skills/runtime_service_test.go
git commit -m "feat: include bundled AutoByTaste skills in catalog"
```

---

### Task 8: Final Validation and Manual Acceptance

**Files:**
- Potential fixes in files touched by earlier tasks only.

- [x] **Step 1: Run Go tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/skills ./internal/webui ./internal/api ./internal/tui -count=1
```

Expected: PASS.

- [ ] **Step 2: Run Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/widget_test.dart
```

Expected: PASS.

Validation note: skill-manager targeted tests passed (`SkillsManagerPage filters and selects skills`, `plugin MCP mode shows skill composer prefix`, `composeSkillPrompt prefixes skills in stack order`). The full `test/widget_test.dart` run is currently blocked by the unrelated existing `browser tab exposes editable address field and navigates typed URL` expectation for `tool-open-browser-preview`.

- [x] **Step 3: Run static analysis if available**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter analyze
```

Expected: no new errors from Skill Manager files.

Validation note: replaced the new Skills Manager `withOpacity` calls with `withValues`. `flutter analyze` still exits non-zero only for pre-existing `auth_controller.dart` `annotate_overrides` infos.

- [ ] **Step 4: Manual acceptance flow**

Start the runtime/UI using the project’s normal development command, then verify:

1. Open Plugins page and switch to Skills tab/section.
2. Create skill named `API Reviewer`.
3. Confirm file exists at `/Users/dev/autobytaste/taste-code/.tastecode/skills/api-reviewer/SKILL.md`.
4. Edit Markdown and save.
5. Run the skill.
6. Confirm a new chat appears titled `API Reviewer`.
7. Confirm welcome message, active skill badge, and composer prefix appear.
8. Add a second skill to the same chat.
9. Confirm both skill prefixes and badges appear in stack order.
10. Send a prompt and confirm the runtime receives a prompt that contains both skill Markdown blocks before the user prompt.
11. Delete the project skill after confirmation.
12. Confirm bundled/read-only skills cannot be edited directly but can be copied to project.

- [x] **Step 5: Commit validation fixes**

If validation required fixes:

```bash
cd /Users/dev/autobytaste/taste-code
git add <fixed files>
git commit -m "fix: stabilize skill manager validation"
```

If no fixes were needed, do not create an empty commit.

Validation fix committed: replaced Skills Manager deprecated color opacity calls with `withValues`; plan validation notes updated.

---

## Self-Review

### Spec coverage

- Unified Skills area in existing Plugins page: Tasks 5 and 8.
- Reuse existing Go `internal/skills.Manager`: Tasks 1, 2, 7.
- Continue compatible root discovery: Task 2 uses `Manager.List()`; Task 7 adds bundled assets without removing roots.
- TasteCode-native create/edit/delete under `.tastecode/skills/<slug>/SKILL.md`: Tasks 1 and 2.
- Bundled AutoByTaste/plugin/read-only catalog entries: Task 7 covers bundled; plugin source is represented in normalized source handling and can be extended from existing plugin metadata without changing UI contracts.
- Multiple active skills per chat in ordered stack: Task 6.
- Persist skill chat metadata: Task 6.
- File safety restrictions: Tasks 1 and 2 tests and `ensureManagedSkillPath`.
- API endpoints: Task 3.
- Flutter list/detail/editor/actions/errors: Tasks 4 and 5.
- Manual acceptance: Task 8.

### Placeholder scan

No `TBD`, `TODO`, or intentionally vague implementation steps remain. Each implementation task includes concrete paths, commands, and code snippets.

### Type consistency

Go types used by handlers (`CatalogEntry`, `CatalogDetail`, `CreateRequest`, `UpdateRequest`, `CopyRequest`, `Service`) are defined in Tasks 1-2 before handlers use them in Task 3. Dart types (`SkillCatalogEntry`, `SkillDetail`, `ActiveSkillRef`) are defined in Task 4 before UI/chat tasks use them in Tasks 5-6. Chat helper `composeSkillPrompt` is defined before runtime prompt composition uses it.
