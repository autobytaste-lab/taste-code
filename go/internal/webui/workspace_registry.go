// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

// newWorkspaceRegistry implements the new workspace registry operation.
func newWorkspaceRegistry(configHome string) workspaceRegistry {
	return workspaceRegistry{configHome: webUIConfigHome(configHome)}
}

// workspaceRegistryPath implements the workspace registry path operation.
func workspaceRegistryPath(configHome string) string {
	return filepath.Join(webUIConfigHome(configHome), "workspaces.json")
}

// workspaceRegistry.List lists list for the workspaceRegistry receiver.
func (r workspaceRegistry) List() ([]WorkspaceEntry, error) {
	file, err := r.read()
	if err != nil {
		return nil, err
	}
	return sanitizeWorkspaceEntries(file.Workspaces), nil
}

// workspaceRegistry.Upsert implements the upsert operation for the workspaceRegistry receiver.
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

// workspaceRegistry.Remove removes remove for the workspaceRegistry receiver.
func (r workspaceRegistry) Remove(path string) (WorkspaceEntry, []WorkspaceEntry, bool, error) {
	cleanPath, err := normalizeWorkspaceRemovalPath(path)
	if err != nil {
		return WorkspaceEntry{}, nil, false, err
	}
	file, err := r.read()
	if err != nil {
		return WorkspaceEntry{}, nil, false, err
	}
	entries := sanitizeWorkspaceEntries(file.Workspaces)
	next := make([]WorkspaceEntry, 0, len(entries))
	var removedEntry WorkspaceEntry
	removed := false
	for _, existing := range entries {
		if sameFilesystemPath(existing.Path, cleanPath) {
			removedEntry = existing
			removed = true
			continue
		}
		next = append(next, existing)
	}
	if err := r.write(workspaceRegistryFile{Workspaces: next}); err != nil {
		return WorkspaceEntry{}, nil, false, err
	}
	return removedEntry, next, removed, nil
}

// workspaceRegistry.read implements the read operation for the workspaceRegistry receiver.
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

// workspaceRegistry.write implements the write operation for the workspaceRegistry receiver.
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

// normalizeWorkspaceEntry implements the normalize workspace entry operation.
func normalizeWorkspaceEntry(name string, path string) (WorkspaceEntry, error) {
	abs, err := normalizeWorkspaceRemovalPath(path)
	if err != nil {
		return WorkspaceEntry{}, err
	}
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

// normalizeWorkspaceRemovalPath implements the normalize workspace removal path operation.
func normalizeWorkspaceRemovalPath(path string) (string, error) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return "", fmt.Errorf("workspace path is required")
	}
	if !filepath.IsAbs(cleanPath) {
		return "", fmt.Errorf("workspace path must be absolute")
	}
	abs, err := filepath.Abs(cleanPath)
	if err != nil {
		return "", fmt.Errorf("resolve workspace path: %w", err)
	}
	return filepath.Clean(abs), nil
}

// sanitizeWorkspaceEntries implements the sanitize workspace entries operation.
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

// sameFilesystemPath implements the same filesystem path operation.
func sameFilesystemPath(a string, b string) bool {
	return filesystemPathKey(a) == filesystemPathKey(b)
}

// filesystemPathKey implements the filesystem path key operation.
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
