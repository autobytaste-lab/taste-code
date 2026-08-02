// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

// Server.handleFiles implements the handle files operation for the Server receiver.
func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	settings := normalizeWebUISettings(s.cfg.Settings)
	depth := settings.FileTreeDefaultDepth
	if raw := strings.TrimSpace(r.URL.Query().Get("depth")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "depth must be a non-negative integer"})
			return
		}
		depth = min(parsed, settings.FileTreeMaxDepth)
	}
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	entry, err := buildFileEntryTree(root, "", depth)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fileTreeResponse{CWD: root, Root: entry})
}

// Server.handleFileContent implements the handle file content operation for the Server receiver.
func (s *Server) handleFileContent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	path := rawPath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(path, root) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is a directory"})
		return
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(realPath, realRoot) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fileContentResponse{
		Path:    filepath.ToSlash(path),
		Content: string(data),
	})
}

func (s *Server) resolveRequestWorkspaceFile(r *http.Request, rawPath string) (string, string, error) {
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		return "", "", fmt.Errorf("workspace cwd is not configured")
	}
	path, err := resolveWorkspacePath(root, rawPath)
	if err != nil {
		return "", "", err
	}
	if !pathWithinRoot(path, root) {
		return "", "", fmt.Errorf("path is outside workspace root")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", err
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", err
	}
	if !pathWithinRoot(realPath, realRoot) {
		return "", "", fmt.Errorf("path is outside workspace root")
	}
	return path, realPath, nil
}

func (s *Server) handleFileBytes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleFileBytesGet(w, r)
	case http.MethodPut:
		s.handleFileBytesPut(w, r)
	default:
		methodNotAllowed(w, "GET, PUT")
	}
}

func (s *Server) handleFileBytesGet(w http.ResponseWriter, r *http.Request) {
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	path, realPath, err := s.resolveRequestWorkspaceFile(r, rawPath)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "outside workspace") {
			status = http.StatusForbidden
		} else if os.IsNotExist(err) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	info, err := os.Stat(realPath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is a directory"})
		return
	}
	file, err := os.Open(realPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filepath.Base(path)))
	w.Header().Set("X-TasteCode-Path", filepath.ToSlash(realPath))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

func (s *Server) handleFileBytesPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path          string `json:"path"`
		WorkspaceRoot string `json:"workspaceRoot,omitempty"`
		ContentBase64 string `json:"contentBase64"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	root := strings.TrimSpace(req.WorkspaceRoot)
	if root != "" {
		root = normalizeRequestWorkspaceRoot(root)
	} else {
		root = s.requestWorkspaceRoot(r)
	}
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	path, err := resolveWorkspacePath(root, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(path, root) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.ContentBase64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "contentBase64 is invalid"})
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": filepath.ToSlash(path)})
}

var openWorkspacePathCommand = openWorkspacePath

// Server.handleFileOpen implements the handle file open operation for the Server receiver.
func (s *Server) handleFileOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var req fileOpenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	root := strings.TrimSpace(req.WorkspaceRoot)
	if root != "" {
		root = normalizeRequestWorkspaceRoot(root)
	} else {
		root = s.requestWorkspaceRoot(r)
	}
	if root == "" {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "workspace cwd is not configured"})
		return
	}
	path, err := resolveWorkspacePath(root, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(path, root) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if !pathWithinRoot(realPath, realRoot) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "path is outside workspace root"})
		return
	}
	app := normalizeOpenFileApp(req.App)
	if err := openWorkspacePathCommand(realPath, app, info.IsDir()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fileOpenResponse{
		OK:      true,
		Path:    filepath.ToSlash(realPath),
		App:     app,
		Message: openFileMessage(app),
	})
}

// normalizeRequestWorkspaceRoot implements the normalize request workspace root operation.
func normalizeRequestWorkspaceRoot(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	if root == "~" || strings.HasPrefix(root, "~/") {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			if root == "~" {
				root = home
			} else {
				root = filepath.Join(home, strings.TrimPrefix(root, "~/"))
			}
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return filepath.Clean(root)
}

// resolveWorkspacePath implements the resolve workspace path operation.
func resolveWorkspacePath(root string, rawPath string) (string, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	return filepath.Abs(path)
}

// normalizeOpenFileApp implements the normalize open file app operation.
func normalizeOpenFileApp(app string) string {
	switch strings.ToLower(strings.TrimSpace(app)) {
	case "", "default", "open", "os":
		return "default"
	case "code", "vscode", "visual studio code":
		return "vscode"
	case "finder", "files", "folder", "explorer", "reveal":
		return "finder"
	case "terminal", "term", "shell":
		return "terminal"
	default:
		return strings.TrimSpace(app)
	}
}

// openWorkspacePath implements the open workspace path operation.
func openWorkspacePath(path string, app string, isDir bool) error {
	switch app {
	case "vscode":
		if err := exec.Command("code", "-g", path).Start(); err == nil {
			return nil
		}
		if runtime.GOOS == "darwin" {
			return exec.Command("/usr/bin/open", "-a", "Visual Studio Code", path).Start()
		}
		return exec.Command("code", path).Start()
	case "finder":
		if runtime.GOOS == "darwin" {
			if isDir {
				return exec.Command("/usr/bin/open", path).Start()
			}
			return exec.Command("/usr/bin/open", "-R", path).Start()
		}
		if runtime.GOOS == "windows" {
			return exec.Command("explorer", path).Start()
		}
		return exec.Command("xdg-open", filepath.Dir(path)).Start()
	case "terminal":
		dir := path
		if !isDir {
			dir = filepath.Dir(path)
		}
		if runtime.GOOS == "darwin" {
			return exec.Command("/usr/bin/open", "-a", "Terminal", dir).Start()
		}
		if runtime.GOOS == "windows" {
			return exec.Command("cmd", "/c", "start", "cmd", "/K", "cd", "/d", dir).Start()
		}
		return exec.Command("x-terminal-emulator", "--working-directory", dir).Start()
	default:
		if runtime.GOOS == "darwin" {
			if app != "default" {
				return exec.Command("/usr/bin/open", "-a", app, path).Start()
			}
			return exec.Command("/usr/bin/open", path).Start()
		}
		if runtime.GOOS == "windows" {
			return exec.Command("cmd", "/c", "start", "", path).Start()
		}
		return exec.Command("xdg-open", path).Start()
	}
}

// openFileMessage implements the open file message operation.
func openFileMessage(app string) string {
	switch app {
	case "vscode":
		return "Opened in VS Code"
	case "finder":
		if runtime.GOOS == "darwin" {
			return "Revealed in Finder"
		}
		return "Opened file location"
	case "terminal":
		return "Opened terminal"
	default:
		return "Opened with system default app"
	}
}

// Server.handleImageAsset implements the handle image asset operation for the Server receiver.
func (s *Server) handleImageAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	root := s.requestWorkspaceRoot(r)
	if root == "" {
		http.Error(w, "workspace cwd is not configured", http.StatusInternalServerError)
		return
	}
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	path := rawPath
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !pathWithinRoot(absPath, root) {
		http.Error(w, "path is outside workspace root", http.StatusForbidden)
		return
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	realPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if !pathWithinRoot(realPath, realRoot) {
		http.Error(w, "path is outside workspace root", http.StatusForbidden)
		return
	}
	info, err := os.Stat(realPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if info.IsDir() {
		http.Error(w, "path is a directory", http.StatusBadRequest)
		return
	}
	ext := strings.ToLower(filepath.Ext(realPath))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".gif" && ext != ".webp" {
		http.Error(w, "unsupported image type", http.StatusUnsupportedMediaType)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, realPath)
}

// imageAssetURLs implements the image asset ur ls operation.
func imageAssetURLs(paths []string) []string {
	urls := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path != "" {
			urls = append(urls, "/api/image?path="+url.QueryEscape(path))
		}
	}
	return urls
}

// pathWithinRoot implements the path within root operation.
func pathWithinRoot(path string, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// Server.handleTodos implements the handle todos operation for the Server receiver.
func (s *Server) handleTodos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	path, err := s.todoStorePath(
		strings.TrimSpace(r.URL.Query().Get("chatId")),
		s.requestWorkspaceRoot(r),
	)
	if err != nil {
		writeJSON(w, http.StatusOK, todosResponse{Todos: []todoDTO{}, Error: err.Error()})
		return
	}
	chatID := strings.TrimSpace(r.URL.Query().Get("chatId"))
	workspaceRoot := firstNonEmpty(s.requestWorkspaceRoot(r), strings.TrimSpace(s.cfg.CWD))
	if todos, updated, source, ok, badgerErr := readTodoStoreFromBadger(workspaceRoot, firstNonEmpty(chatID, strings.TrimSpace(s.cfg.SessionID))); ok || badgerErr != nil {
		resp := todosResponse{
			Todos:   todos,
			Source:  source,
			Updated: updated,
		}
		if badgerErr != nil {
			resp.Error = badgerErr.Error()
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	todos, updated, err := readTodoStore(path)
	resp := todosResponse{
		Todos:   todos,
		Source:  filepath.ToSlash(path),
		Updated: updated,
	}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// Server.todoStorePath implements the todo store path operation for the Server receiver.
func (s *Server) todoStorePath(chatID string, workspaceRoot string) (string, error) {
	if s.cfg.TodoStorePath != nil {
		return s.cfg.TodoStorePath(chatID, workspaceRoot)
	}
	root := firstNonEmpty(workspaceRoot, strings.TrimSpace(s.cfg.CWD))
	sessionID := strings.TrimSpace(chatID)
	if sessionID == "" {
		sessionID = strings.TrimSpace(s.cfg.SessionID)
	}
	persistencePath := ""
	if sessionID == "" {
		persistencePath = strings.TrimSpace(s.cfg.AutosavePath)
	}
	return todoStorePath(root, sessionID, persistencePath)
}

// todoStorePath implements the todo store path operation.
func todoStorePath(baseDir, sessionID, persistencePath string) (string, error) {
	return sessionpkg.TodoStorePath(baseDir, sessionID, persistencePath)
}

func readTodoStoreFromBadger(workspaceRoot, sessionID string) ([]todoDTO, string, string, bool, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if webUIBadgerDisabled() || workspaceRoot == "" {
		return nil, "", "", false, nil
	}
	kv, source, err := openWebUITodoBadgerStore(workspaceRoot)
	if err != nil {
		return []todoDTO{}, "", source, false, err
	}
	defer kv.Close()
	data, found, err := kv.Get(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID))
	if err != nil {
		return []todoDTO{}, "", source, false, err
	}
	if !found {
		return nil, "", source, false, nil
	}
	todos, err := parseTodoStore(data)
	if err != nil {
		return []todoDTO{}, "", source, true, err
	}
	return todos, time.Now().UTC().Format(time.RFC3339), source, true, nil
}

func openWebUITodoBadgerStore(workspaceRoot string) (*kvstore.Store, string, error) {
	if path := strings.TrimSpace(os.Getenv("TASTECODE_BADGER_KV_PATH")); path != "" {
		kv, err := kvstore.Open(path)
		return kv, filepath.ToSlash(path), err
	}
	path := kvstore.RuntimeBadgerPath(workspaceRoot)
	kv, err := kvstore.Open(path)
	return kv, filepath.ToSlash(path), err
}

func webUIBadgerDisabled() bool {
	value := strings.TrimSpace(strings.ToLower(os.Getenv("TASTECODE_BADGER_KV_DISABLE")))
	return value == "1" || value == "true" || value == "yes" || value == "on"
}

// readTodoStore implements the read todo store operation.
func readTodoStore(path string) ([]todoDTO, string, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []todoDTO{}, "", nil
		}
		return []todoDTO{}, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return []todoDTO{}, info.ModTime().Format(time.RFC3339), err
	}
	todos, err := parseTodoStore(data)
	if err != nil {
		return []todoDTO{}, info.ModTime().Format(time.RFC3339), err
	}
	return todos, info.ModTime().Format(time.RFC3339), nil
}

// parseTodoStore implements the parse todo store operation.
func parseTodoStore(data []byte) ([]todoDTO, error) {
	var decoded interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, err
	}
	return collectTodoDTOs(decoded), nil
}

// collectTodoDTOs implements the collect todo dt os operation.
func collectTodoDTOs(value interface{}) []todoDTO {
	switch typed := value.(type) {
	case []interface{}:
		todos := make([]todoDTO, 0, len(typed))
		for _, item := range typed {
			todos = append(todos, collectTodoDTOs(item)...)
		}
		return todos
	case map[string]interface{}:
		if nested := firstListValue(typed, "todos", "tasks", "items", "plan"); nested != nil {
			return collectTodoDTOs(nested)
		}
		content := firstStringValue(typed, "content", "task", "title", "text", "step")
		if strings.TrimSpace(content) == "" {
			return nil
		}
		return []todoDTO{{
			Content:    strings.TrimSpace(content),
			ActiveForm: strings.TrimSpace(firstStringValue(typed, "activeForm", "active_form", "active")),
			Status:     normalizeTodoStatus(firstStringValue(typed, "status", "state")),
		}}
	case string:
		content := strings.TrimSpace(typed)
		if content == "" {
			return nil
		}
		return []todoDTO{{Content: content, Status: "pending"}}
	default:
		return nil
	}
}

// firstListValue implements the first list value operation.
func firstListValue(values map[string]interface{}, keys ...string) interface{} {
	for _, key := range keys {
		if list, ok := values[key].([]interface{}); ok {
			return list
		}
	}
	return nil
}

// firstStringValue implements the first string value operation.
func firstStringValue(values map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok && value != nil {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" {
				return text
			}
		}
	}
	return ""
}

// normalizeTodoStatus implements the normalize todo status operation.
func normalizeTodoStatus(status string) string {
	status = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(status, "-", "_")))
	switch {
	case status == "done" || status == "complete" || status == "completed":
		return "completed"
	case status == "active" || status == "running" || status == "in_progress":
		return "in_progress"
	default:
		return "pending"
	}
}

// buildFileEntryTree implements the build file entry tree operation.
func buildFileEntryTree(root string, rel string, depth int) (fileEntryDTO, error) {
	root = filepath.Clean(root)
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(path)
	if err != nil {
		return fileEntryDTO{}, err
	}
	name := info.Name()
	if rel == "" {
		name = filepath.Base(root)
	}
	entry := fileEntryDTO{
		Name:     name,
		Path:     filepath.ToSlash(rel),
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		Modified: info.ModTime().Format(time.RFC3339),
	}
	if !info.IsDir() || depth <= 0 {
		return entry, nil
	}
	children, err := os.ReadDir(path)
	if err != nil {
		return entry, nil
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].IsDir() != children[j].IsDir() {
			return children[i].IsDir()
		}
		return strings.ToLower(children[i].Name()) < strings.ToLower(children[j].Name())
	})
	for _, child := range children {
		if shouldSkipFileTreeEntry(child.Name()) {
			continue
		}
		childRel := child.Name()
		if rel != "" {
			childRel = filepath.ToSlash(filepath.Join(filepath.FromSlash(rel), child.Name()))
		}
		childEntry, childErr := buildFileEntryTree(root, childRel, depth-1)
		if childErr != nil {
			continue
		}
		entry.Children = append(entry.Children, childEntry)
		if len(entry.Children) >= 200 {
			break
		}
	}
	return entry, nil
}

// shouldSkipFileTreeEntry implements the should skip file tree entry operation.
func shouldSkipFileTreeEntry(name string) bool {
	switch name {
	case ".git", ".dart_tool", "build", "node_modules", "target", ".idea", ".vscode", ".DS_Store":
		return true
	default:
		return false
	}
}

// handleFileServe serves a file from the workspace with the correct MIME type for browser display.
// Unlike /api/file/bytes (which forces a download) and /api/file (which returns JSON), this endpoint
// streams the raw file content so that browsers can render images, PDFs, and other media inline.
// Query params: path (required, relative or absolute), workspaceRoot (optional).
func (s *Server) handleFileServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}

	root := s.requestWorkspaceRoot(r)
	if root == "" {
		http.Error(w, "workspace cwd is not configured", http.StatusInternalServerError)
		return
	}

	pathParam := strings.TrimSpace(r.URL.Query().Get("path"))
	if pathParam == "" {
		http.Error(w, "missing path parameter", http.StatusBadRequest)
		return
	}

	filePath, realPath, err := s.resolveRequestWorkspaceFile(r, pathParam)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "outside workspace") {
			status = http.StatusForbidden
		} else if os.IsNotExist(err) {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}

	info, err := os.Stat(realPath)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	file, err := os.Open(realPath)
	if err != nil {
		http.Error(w, "cannot open file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	contentType := detectMimeTypeForServe(filePath)

	w.Header().Set("Content-Type", contentType)

	_, _ = io.Copy(w, file)
}

// detectMimeTypeForServe determines the MIME type for inline browser display.
func detectMimeTypeForServe(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml; charset=utf-8"
	case ".ico":
		return "image/x-icon"
	case ".pdf":
		return "application/pdf"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogg":
		return "video/ogg"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}
