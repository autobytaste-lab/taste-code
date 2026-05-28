package voice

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
	ServerName    = "voice-mcp"
	ServerCommand = "./bin/tastecode-voice-mcp"
)

var MCPToolNames = []string{"voice_list", "voice_search", "voice_load", "voice_plan", "voice_status"}

func NewServer(root, version string) *server.MCPServer {
	if version == "" {
		version = "0.1.0"
	}
	if root == "" {
		root = discoverRoot("voice")
	}
	store := NewStore(root)
	s := server.NewMCPServer(ServerName, version, server.WithToolCapabilities(false), server.WithRecovery())
	s.AddTool(mcp.NewTool("voice_status", mcp.WithDescription("Inspect bundled Voice workflow assets.")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		assets, _ := store.List(1000)
		return result(map[string]any{"state": "ready", "plugin_root": root, "asset_count": len(assets)})
	})
	s.AddTool(mcp.NewTool("voice_list", mcp.WithDescription("List bundled Voice assets."), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		assets, err := store.List(req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"assets": assets, "count": len(assets)})
	})
	s.AddTool(mcp.NewTool("voice_search", mcp.WithDescription("Search bundled Voice assets."), mcp.WithString("query", mcp.Required()), mcp.WithNumber("max_results")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		matches, err := store.Search(req.GetString("query", ""), req.GetInt("max_results", 20))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"matches": matches, "count": len(matches)})
	})
	s.AddTool(mcp.NewTool("voice_load", mcp.WithDescription("Load a bundled Voice asset."), mcp.WithString("name", mcp.Required())), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		asset, err := store.Load(req.GetString("name", ""))
		if err != nil {
			return nil, err
		}
		return result(map[string]any{"asset": asset})
	})
	s.AddTool(mcp.NewTool("voice_plan", mcp.WithDescription("Compose a local voice workflow plan from bundled guidance."), mcp.WithString("objective"), mcp.WithString("args"), mcp.WithString("input_path"), mcp.WithString("output_path"), mcp.WithString("engine")), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		objective := req.GetString("objective", req.GetString("args", ""))
		return result(map[string]any{"mode": "plan", "objective": objective, "input_path": req.GetString("input_path", ""), "output_path": req.GetString("output_path", ""), "engine": req.GetString("engine", ""), "message": "Use bundled Voice guidance to plan transcription, TTS, cloning, dubbing, separation, or extraction."})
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

func (s Store) List(max int) ([]Asset, error) {
	base := filepath.Join(s.root, "assets")
	var out []Asset
	filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		rel, _ := filepath.Rel(base, path)
		parts := strings.Split(rel, string(os.PathSeparator))
		typ := "reference"
		if len(parts) > 1 {
			typ = parts[0]
		}
		out = append(out, Asset{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Type: typ, Path: path})
		return nil
	})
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
	all, _ := s.List(1000)
	var matches []Asset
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
func (s Store) Load(name string) (Asset, error) {
	all, _ := s.List(1000)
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
