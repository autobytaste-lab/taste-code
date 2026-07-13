// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gsd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	ServerName    = "gsd-mcp"
	ServerCommand = "./bin/tastecode-gsd-mcp"
)

var MCPToolNames = []string{"gsd_list", "gsd_search", "gsd_load", "gsd_run", "gsd_status"}

func NewServer(root, version string) *server.MCPServer {
	if version == "" {
		version = "0.1.0"
	}
	if root == "" {
		root = discoverRoot("gsd")
	}
	s := server.NewMCPServer(ServerName, version, server.WithToolCapabilities(false), server.WithRecovery())
	store := NewStore(root)
	s.AddTool(mcp.NewTool("gsd_status", mcp.WithDescription("Inspect bundled GSD workflow assets.")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		assets, _ := store.List("", 1000)
		return result(map[string]any{"state": "ready", "plugin_root": root, "asset_count": len(assets), "tools": []string{"gsd_list", "gsd_search", "gsd_load", "gsd_run", "gsd_status"}})
	})
	s.AddTool(mcp.NewTool("gsd_list", mcp.WithDescription("List bundled GSD assets."), mcp.WithString("type"), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		assets, err := store.List(req.GetString("type", ""), req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"assets": assets, "count": len(assets)})
	})
	s.AddTool(mcp.NewTool("gsd_search", mcp.WithDescription("Search bundled GSD assets."), mcp.WithString("query", mcp.Required()), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		matches, err := store.Search(req.GetString("query", ""), req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"matches": matches, "count": len(matches)})
	})
	s.AddTool(mcp.NewTool("gsd_load", mcp.WithDescription("Load a bundled GSD asset."), mcp.WithString("name", mcp.Required()), mcp.WithString("type")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		asset, err := store.Load(req.GetString("name", ""), req.GetString("type", ""))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"asset": asset})
	})
	s.AddTool(mcp.NewTool("gsd_run", mcp.WithDescription("Compose guidance from a bundled GSD asset."), mcp.WithString("name"), mcp.WithString("args"), mcp.WithString("objective")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name := req.GetString("name", "")
		if name == "" {
			name = "autonomous"
		}
		asset, err := store.Load(name, "")
		if err != nil {
			return nil, err
		}
		args := req.GetString("args", "")
		if args == "" {
			args = req.GetString("objective", "")
		}
		return result(map[string]any{"mode": "run", "asset": asset, "args": args, "message": "Apply the bundled GSD workflow guidance to the current task."})
	})
	return s
}

type Store struct{ root string }

func NewStore(root string) Store { return Store{root: root} }

type Asset struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`
}

func (s Store) List(kind string, max int) ([]Asset, error) {
	base := filepath.Join(s.root, "assets")
	var out []Asset
	err := filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		rel, _ := filepath.Rel(base, path)
		parts := strings.Split(rel, string(os.PathSeparator))
		typ := "reference"
		if len(parts) > 1 {
			typ = parts[0]
		}
		if kind != "" && typ != kind {
			return nil
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		out = append(out, Asset{Name: name, Type: typ, Path: path})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type+out[i].Name < out[j].Type+out[j].Name })
	if max <= 0 {
		max = 20
	}
	if len(out) > max {
		out = out[:max]
	}
	return out, nil
}
func (s Store) Search(query string, max int) ([]Asset, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	var matches []Asset
	all, err := s.List("", 1000)
	if err != nil {
		return nil, err
	}
	for _, a := range all {
		b, _ := os.ReadFile(a.Path)
		if strings.Contains(strings.ToLower(a.Name+"\n"+string(b)), query) {
			matches = append(matches, a)
		}
	}
	if max <= 0 {
		max = 20
	}
	if len(matches) > max {
		matches = matches[:max]
	}
	return matches, nil
}
func (s Store) Load(name, kind string) (Asset, error) {
	all, err := s.List(kind, 1000)
	if err != nil {
		return Asset{}, err
	}
	for _, a := range all {
		if a.Name == name {
			b, err := os.ReadFile(a.Path)
			if err != nil {
				return Asset{}, err
			}
			a.Content = string(b)
			return a, nil
		}
	}
	return Asset{}, os.ErrNotExist
}
func discoverRoot(plugin string) string {
	wd, _ := os.Getwd()
	for _, c := range []string{wd, filepath.Join(wd, "plugins", plugin), filepath.Join(wd, "go", "plugins", plugin)} {
		if st, err := os.Stat(filepath.Join(c, "plugin.json")); err == nil && !st.IsDir() {
			return c
		}
	}
	return wd
}
func result(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultText(string(b)), nil
}
