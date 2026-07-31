// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Todo persistence, session scoping, and Badger migration used by toolExecutor.
package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

// handleTodoWrite dispatches a TodoWrite tool call.
type todoItem struct {
	Content           string `json:"content"`
	ActiveForm        string `json:"activeForm"`
	Status            string `json:"status"`
	VerificationNudge *bool  `json:"verificationNudgeNeeded,omitempty"`
}

// todoItem.UnmarshalJSON unmarshals json for the todoItem receiver.
func (t *todoItem) UnmarshalJSON(data []byte) error {
	var raw struct {
		Content           string `json:"content"`
		ActiveForm        string `json:"activeForm"`
		ActiveFormSnake   string `json:"active_form"`
		Status            string `json:"status"`
		VerificationNudge *bool  `json:"verificationNudgeNeeded"`
		VerificationSnake *bool  `json:"verification_nudge_needed"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	t.Content = raw.Content
	t.ActiveForm = raw.ActiveForm
	if t.ActiveForm == "" {
		t.ActiveForm = raw.ActiveFormSnake
	}
	t.Status = strings.ReplaceAll(raw.Status, "-", "_")
	t.VerificationNudge = raw.VerificationNudge
	if t.VerificationNudge == nil {
		t.VerificationNudge = raw.VerificationSnake
	}
	return nil
}

type todoWriteOutput struct {
	OldTodos          []todoItem `json:"oldTodos"`
	NewTodos          []todoItem `json:"newTodos"`
	VerificationNudge *bool      `json:"verificationNudgeNeeded,omitempty"`
}

// toolExecutor.handleTodoWrite implements the handle todo write operation for the toolExecutor
// receiver.
func (t *toolExecutor) handleTodoWrite(input string) (string, error) {
	storePath, err := t.todoStorePath()
	if err != nil {
		return "", err
	}
	workspaceRoot, sessionID := t.todoPersistenceScope()
	return t.executeTodoWrite(storePath, workspaceRoot, sessionID, input)
}

// executeTodoWrite implements the execute todo write operation.
func executeTodoWrite(baseDir, input string) (string, error) {
	storePath, err := todoStorePath(baseDir)
	if err != nil {
		return "", err
	}
	workspaceRoot := strings.TrimSpace(baseDir)
	if workspaceRoot == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspaceRoot = cwd
		}
	}
	if workspaceRoot == "" {
		return "", fmt.Errorf("workspace root is required for todo badger store")
	}
	if badgerDisabled() {
		return "", fmt.Errorf("badger kv disabled; todo_write requires badger kv storage")
	}
	kv, err := openTodoKVStoreForWorkspace(workspaceRoot)
	if err != nil {
		return "", err
	}
	defer kv.Close()
	return executeTodoWriteWithStore(storePath, workspaceRoot, "", input, kv)
}

// executeTodoWriteAtPath implements the legacy JSON-file todo write path. New
// todo writes should use executeTodoWriteWithStore so Badger KV remains the
// canonical store; this helper is retained for legacy tests and rollback-only
// compatibility.
func executeTodoWriteAtPath(storePath, input string) (string, error) {
	var params struct {
		Todos []todoItem `json:"todos"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid TodoWrite input: %w", err)
	}

	// Validate todos.
	if len(params.Todos) == 0 {
		return "", fmt.Errorf("todos must not be empty")
	}
	for _, todo := range params.Todos {
		if strings.TrimSpace(todo.Content) == "" {
			return "", fmt.Errorf("todo content must not be empty")
		}
		if strings.TrimSpace(todo.ActiveForm) == "" {
			return "", fmt.Errorf("todo activeForm must not be empty")
		}
	}

	oldTodos := readPersistedTodos(storePath)
	incomingContents := make(map[string]struct{})
	for _, todo := range params.Todos {
		incomingContents[todoMergeKey(todo.Content)] = struct{}{}
	}

	persisted := append([]todoItem{}, params.Todos...)
	for _, oldTodo := range oldTodos {
		if _, replaced := incomingContents[todoMergeKey(oldTodo.Content)]; !replaced {
			persisted = append(persisted, oldTodo)
		}
	}

	if err := writePersistedTodos(storePath, persisted); err != nil {
		return "", err
	}

	output := todoWriteOutput{
		OldTodos: oldTodos,
		NewTodos: params.Todos,
	}

	allDone := true
	for _, todo := range params.Todos {
		if todo.Status != "completed" {
			allDone = false
			break
		}
	}
	if allDone && len(params.Todos) >= 3 {
		hasVerify := false
		for _, todo := range params.Todos {
			if strings.Contains(strings.ToLower(todo.Content), "verif") {
				hasVerify = true
				break
			}
		}
		if !hasVerify {
			v := true
			output.VerificationNudge = &v
		}
	}

	return toJSON(output)
}

// todoMergeKey implements the todo merge key operation.
func todoMergeKey(content string) string {
	return strings.TrimSpace(content)
}

// todoStorePath implements the todo store path operation.
func todoStorePath(baseDir string) (string, error) {
	return sessionpkg.TodoStorePath(baseDir, "", "")
}

func scopedTodoStorePath(workspaceRoot, sessionID, persistencePath string) (string, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		workspaceRoot = cwd
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = todoSessionIDFromPath(persistencePath)
	}
	if sessionID == "" {
		return filepath.Join(workspaceRoot, ".tastecode-todos.json"), nil
	}
	return filepath.Join(workspaceRoot, ".tastecode", "todos", sanitizeTodoStoreSessionID(sessionID), "tastecode-todos.json"), nil
}

func sanitizeTodoStoreSessionID(sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	var builder strings.Builder
	for _, r := range sessionID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	safe := strings.TrimSpace(builder.String())
	if safe == "" || safe == "." || safe == ".." {
		return "session"
	}
	return safe
}

// toolExecutor.todoStorePath implements the todo store path operation for the toolExecutor receiver.
func (t *toolExecutor) todoStorePath() (string, error) {
	if t == nil {
		return todoStorePath("")
	}
	baseDir := strings.TrimSpace(t.todoBaseDir)
	if baseDir == "" {
		baseDir = t.baseDir
	}
	return scopedTodoStorePath(baseDir, t.todoSessionID, t.todoSessionPath)
}

func (t *toolExecutor) todoPersistenceScope() (string, string) {
	if t == nil {
		return "", ""
	}
	workspaceRoot := strings.TrimSpace(t.todoBaseDir)
	if workspaceRoot == "" {
		workspaceRoot = strings.TrimSpace(t.baseDir)
	}
	if workspaceRoot == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspaceRoot = cwd
		}
	}
	sessionID := strings.TrimSpace(t.todoSessionID)
	if sessionID == "" {
		sessionID = todoSessionIDFromPath(t.todoSessionPath)
	}
	return workspaceRoot, sessionID
}

func todoSessionIDFromPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return strings.TrimSpace(base)
}

func (t *toolExecutor) executeTodoWrite(storePath, workspaceRoot, sessionID, input string) (string, error) {
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		return "", fmt.Errorf("workspace root is required for todo badger store")
	}
	if badgerDisabled() {
		return "", fmt.Errorf("badger kv disabled; todo_write requires badger kv storage")
	}
	if t != nil && t.todoKV != nil {
		return executeTodoWriteWithStore(storePath, workspaceRoot, sessionID, input, t.todoKV)
	}
	kv, err := t.todoKVStoreForWorkspace(workspaceRoot)
	if err != nil {
		return "", err
	}
	if kv == nil {
		return "", fmt.Errorf("todo badger kv store is unavailable")
	}
	defer kv.Close()
	return executeTodoWriteWithStore(storePath, workspaceRoot, sessionID, input, kv)
}

func (t *toolExecutor) todoKVStore() (*kvstore.Store, error) {
	workspaceRoot := ""
	if t != nil {
		workspaceRoot = strings.TrimSpace(t.todoBaseDir)
		if workspaceRoot == "" {
			workspaceRoot = strings.TrimSpace(t.baseDir)
		}
	}
	return t.todoKVStoreForWorkspace(workspaceRoot)
}

func (t *toolExecutor) todoKVStoreForWorkspace(workspaceRoot string) (*kvstore.Store, error) {
	if badgerDisabled() {
		return nil, fmt.Errorf("badger kv disabled")
	}
	if t != nil && t.todoKV != nil {
		return t.todoKV, nil
	}
	return openTodoKVStoreForWorkspace(workspaceRoot)
}

func openTodoKVStoreForWorkspace(workspaceRoot string) (*kvstore.Store, error) {
	if path := strings.TrimSpace(os.Getenv(runtimeBadgerPathEnv)); path != "" {
		return kvstore.Open(path)
	}
	workspaceRoot = strings.TrimSpace(workspaceRoot)
	if workspaceRoot == "" {
		return nil, fmt.Errorf("workspace root is required for todo badger store")
	}
	return kvstore.Open(kvstore.RuntimeBadgerPath(workspaceRoot))
}

// executeTodoWriteWithStore implements TodoWrite using Badger as canonical
// storage, with lazy migration from the legacy JSON file.
func executeTodoWriteWithStore(storePath, workspaceRoot, sessionID, input string, kv *kvstore.Store) (string, error) {
	var params struct {
		Todos []todoItem `json:"todos"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("invalid TodoWrite input: %w", err)
	}
	if len(params.Todos) == 0 {
		return "", fmt.Errorf("todos must not be empty")
	}
	for _, todo := range params.Todos {
		if strings.TrimSpace(todo.Content) == "" {
			return "", fmt.Errorf("todo content must not be empty")
		}
		if strings.TrimSpace(todo.ActiveForm) == "" {
			return "", fmt.Errorf("todo activeForm must not be empty")
		}
	}

	oldTodos := readPersistedTodosFromBadgerOrMigrate(storePath, workspaceRoot, sessionID, kv)
	incomingContents := make(map[string]struct{})
	for _, todo := range params.Todos {
		incomingContents[todoMergeKey(todo.Content)] = struct{}{}
	}

	persisted := append([]todoItem{}, params.Todos...)
	for _, oldTodo := range oldTodos {
		if _, replaced := incomingContents[todoMergeKey(oldTodo.Content)]; !replaced {
			persisted = append(persisted, oldTodo)
		}
	}

	if err := writePersistedTodosToBadger(workspaceRoot, sessionID, kv, persisted); err != nil {
		return "", err
	}

	output := todoWriteOutput{OldTodos: oldTodos, NewTodos: params.Todos}
	applyTodoVerificationNudge(&output, params.Todos)
	return toJSON(output)
}

func readPersistedTodosFromBadgerOrMigrate(storePath, workspaceRoot, sessionID string, kv *kvstore.Store) []todoItem {
	if kv == nil {
		return readPersistedTodos(storePath)
	}
	data, found, err := kv.Get(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID))
	if err == nil && found {
		var todos []todoItem
		if json.Unmarshal(data, &todos) == nil {
			return todos
		}
	}
	markerFound := false
	if _, found, err := kv.Get(runtimeMigrationNamespace, kvstore.SessionTodosMigrationMarkerKey(workspaceRoot, sessionID)); err == nil {
		markerFound = found
	}
	if markerFound {
		return nil
	}
	legacyTodos := readPersistedTodos(storePath)
	if len(legacyTodos) == 0 {
		_ = writeSessionTodosMigrationMarker(storePath, workspaceRoot, sessionID, kv, 0)
		return nil
	}
	if err := writePersistedTodosToBadger(workspaceRoot, sessionID, kv, legacyTodos); err != nil {
		return legacyTodos
	}
	_ = writeSessionTodosMigrationMarker(storePath, workspaceRoot, sessionID, kv, len(legacyTodos))
	return legacyTodos
}

func writePersistedTodosToBadger(workspaceRoot, sessionID string, kv *kvstore.Store, todos []todoItem) error {
	data, err := json.MarshalIndent(todos, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := kv.Put(kvstore.SessionTodosNamespace(workspaceRoot), kvstore.SessionTodoKey(sessionID), data); err != nil {
		return fmt.Errorf("write session todos to badger: %w", err)
	}
	return nil
}

func writeSessionTodosMigrationMarker(storePath, workspaceRoot, sessionID string, kv *kvstore.Store, records int) error {
	if kv == nil {
		return nil
	}
	marker := runtimeMigrationMarker{
		SourcePath: storePath,
		Version:    runtimeMigrationVersion,
		MigratedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Records:    records,
	}
	data, err := json.Marshal(marker)
	if err != nil {
		return err
	}
	return kv.Put(runtimeMigrationNamespace, kvstore.SessionTodosMigrationMarkerKey(workspaceRoot, sessionID), data)
}

func applyTodoVerificationNudge(output *todoWriteOutput, todos []todoItem) {
	if output == nil {
		return
	}
	allDone := true
	for _, todo := range todos {
		if todo.Status != "completed" {
			allDone = false
			break
		}
	}
	if allDone && len(todos) >= 3 {
		hasVerify := false
		for _, todo := range todos {
			if strings.Contains(strings.ToLower(todo.Content), "verif") {
				hasVerify = true
				break
			}
		}
		if !hasVerify {
			v := true
			output.VerificationNudge = &v
		}
	}
}

// readPersistedTodos implements the read persisted todos operation.
func readPersistedTodos(path string) []todoItem {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var todos []todoItem
	if err := json.Unmarshal(data, &todos); err != nil {
		return nil
	}
	return todos
}

// writePersistedTodos implements the write persisted todos operation.
func writePersistedTodos(path string, todos []todoItem) error {
	data, err := json.MarshalIndent(todos, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
