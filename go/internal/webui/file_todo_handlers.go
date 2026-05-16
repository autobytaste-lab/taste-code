package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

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

func pathWithinRoot(path string, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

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

func todoStorePath(baseDir, sessionID, persistencePath string) (string, error) {
	return sessionpkg.TodoStorePath(baseDir, sessionID, persistencePath)
}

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

func parseTodoStore(data []byte) ([]todoDTO, error) {
	var decoded interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, err
	}
	return collectTodoDTOs(decoded), nil
}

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

func firstListValue(values map[string]interface{}, keys ...string) interface{} {
	for _, key := range keys {
		if list, ok := values[key].([]interface{}); ok {
			return list
		}
	}
	return nil
}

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

func shouldSkipFileTreeEntry(name string) bool {
	switch name {
	case ".git", ".dart_tool", "build", "node_modules", "target", ".idea", ".vscode", ".DS_Store":
		return true
	default:
		return false
	}
}
