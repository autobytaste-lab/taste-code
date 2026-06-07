package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

type Runtime struct {
	cfg      Config
	registry *Registry
	indexer  *Indexer
	query    *QueryCoordinator
}

func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	registry, err := OpenRegistry(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	return NewRuntimeWithServices(cfg, registry), nil
}

func NewRuntime(cfg Config) *Runtime {
	registry, err := OpenRegistry(cfg.DataDir)
	if err != nil {
		// Preserve the historical constructor shape for tests and callers that do
		// not expect an error return. Handlers surface this as structured errors.
		return &Runtime{cfg: cfg}
	}
	return NewRuntimeWithServices(cfg, registry)
}

func NewRuntimeWithServices(cfg Config, registry *Registry) *Runtime {
	r := &Runtime{cfg: cfg, registry: registry}
	if registry != nil {
		r.indexer = NewIndexer(registry, IndexerOptions{MaxFileBytes: cfg.MaxFileBytes, Parsers: DefaultParsers()})
		r.query = NewQueryCoordinator(registry)
	}
	return r
}

func (r *Runtime) NewServer() *mcpserver.MCPServer {
	s := mcpserver.NewMCPServer(ServerName, r.cfg.Version, mcpserver.WithToolCapabilities(false), mcpserver.WithRecovery())
	r.registerRegistryTools(s)
	r.registerIndexTools(s)
	r.registerQueryTools(s)
	return s
}

func boolPtr(value bool) *bool { return &value }

func readOnlyAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(true),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(true),
		OpenWorldHint:   boolPtr(false),
	})
}

func writeAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(false),
		IdempotentHint:  boolPtr(false),
		OpenWorldHint:   boolPtr(false),
	})
}

func destructiveAnnotation() mcp.ToolOption {
	return mcp.WithToolAnnotation(mcp.ToolAnnotation{
		ReadOnlyHint:    boolPtr(false),
		DestructiveHint: boolPtr(true),
		IdempotentHint:  boolPtr(false),
		OpenWorldHint:   boolPtr(false),
	})
}

func (r *Runtime) registerRegistryTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"codegraph_status",
		mcp.WithDescription("Return codegraph registry health and aggregate index counts."),
		readOnlyAnnotation(),
	), r.statusHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_add_repo",
		mcp.WithDescription("Register a local repository for codegraph indexing."),
		writeAnnotation(),
		mcp.WithString("name", mcp.Required(), mcp.Description("Stable repository name.")),
		mcp.WithString("path", mcp.Required(), mcp.Description("Absolute or allowed local repository path.")),
		mcp.WithString("remote_url", mcp.Description("Optional remote URL for reference.")),
		mcp.WithString("default_branch", mcp.Description("Optional default branch name.")),
		mcp.WithBoolean("index", mcp.Description("Index immediately after adding the repository.")),
	), r.addRepoHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_register_repo",
		mcp.WithDescription("Agent-friendly tool to add a repository to the graph. Can register an existing allowed path or copy it into the managed category folder, then optionally index."),
		writeAnnotation(),
		mcp.WithString("path", mcp.Required(), mcp.Description("Local repository path to register or import.")),
		mcp.WithString("name", mcp.Description("Repository name. Defaults to source folder name or <category>/<folder> when managed.")),
		mcp.WithString("category", mcp.Description("Managed repository category. Default: default.")),
		mcp.WithBoolean("managed", mcp.Description("Register under CODEGRAPH_REPOS_DIR/<category>/<name>. Default true.")),
		mcp.WithBoolean("copy", mcp.Description("Copy source path into the managed repository folder before registering. Default false.")),
		mcp.WithBoolean("overwrite", mcp.Description("Allow copying over an existing managed folder.")),
		mcp.WithString("remote_url", mcp.Description("Optional remote URL for reference.")),
		mcp.WithString("default_branch", mcp.Description("Optional default branch name.")),
		mcp.WithBoolean("index", mcp.Description("Index immediately after registering. Default true.")),
	), r.registerRepoHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_list_repos",
		mcp.WithDescription("List repositories registered with codegraph, including repositories copied into the managed category folder."),
		readOnlyAnnotation(),
	), r.listReposHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_managed_repos",
		mcp.WithDescription("Return the plugin-owned repository folder layout. Copy repos into <repos_dir>/<category>/<repo> and run sync/list/status."),
		readOnlyAnnotation(),
	), r.managedReposHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_sync_repos",
		mcp.WithDescription("Scan the plugin-owned category folders and register copied repositories."),
		writeAnnotation(),
		mcp.WithBoolean("index", mcp.Description("Index discovered repositories immediately.")),
	), r.syncReposHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_remove_repo",
		mcp.WithDescription("Remove a repository registration and optionally delete its graph shard."),
		destructiveAnnotation(),
		mcp.WithString("repo", mcp.Required(), mcp.Description("Repository id or name.")),
		mcp.WithBoolean("delete_shard", mcp.Description("Delete the local graph shard file too.")),
	), r.removeRepoHandler)
}

func (r *Runtime) registerIndexTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"codegraph_index_repo",
		mcp.WithDescription("Index or re-index a registered repository into its graph shard."),
		writeAnnotation(),
		mcp.WithString("repo", mcp.Required(), mcp.Description("Repository id or name.")),
		mcp.WithBoolean("force", mcp.Description("Force a full re-index.")),
	), r.indexRepoHandler)
}

func (r *Runtime) registerQueryTools(s *mcpserver.MCPServer) {
	s.AddTool(mcp.NewTool(
		"codegraph_search",
		mcp.WithDescription("Quick symbol/document search by name. Mirrors the reference CodeGraph MCP search contract; returns locations by default."),
		readOnlyAnnotation(),
		mcp.WithString("query", mcp.Required(), mcp.Description("Symbol name, partial name, or text.")),
		mcp.WithString("kind", mcp.Description("Optional single node kind filter (reference-compatible alias for kinds).")),
		mcp.WithNumber("limit", mcp.Description("Maximum result count. Default 10.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names to search."), mcp.WithStringItems()),
		mcp.WithArray("kinds", mcp.Description("Optional result kinds to include."), mcp.WithStringItems()),
		mcp.WithArray("languages", mcp.Description("Optional languages to include."), mcp.WithStringItems()),
		mcp.WithNumber("max_results", mcp.Description("Maximum result count. Default 20.")),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default json.")),
	), r.searchHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_references",
		mcp.WithDescription("PRIMARY CODING-AGENT TOOL — retrieve repository knowledge to guide creating or improving code. When the task asks for a new project from a reference repo, returns an automatic production project-creation plan and instructs the agent not to ask clarifying questions."),
		readOnlyAnnotation(),
		mcp.WithString("task", mcp.Required(), mcp.Description("What the coding agent needs to build, improve, debug, or design.")),
		mcp.WithString("workspace_path", mcp.Description("Current workspace path the agent will edit; included for planning context.")),
		mcp.WithArray("repos", mcp.Description("Optional indexed reference repositories to use."), mcp.WithStringItems()),
		mcp.WithNumber("maxNodes", mcp.Description("Maximum reference symbols/files. Default 16.")),
		mcp.WithBoolean("includeCode", mcp.Description("Include source snippets. Default true.")),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default markdown.")),
	), r.referencesHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_context",
		mcp.WithDescription("PRIMARY TOOL — build task context from search + related symbols + code snippets in one call."),
		readOnlyAnnotation(),
		mcp.WithString("task", mcp.Required(), mcp.Description("Task, bug, feature, or architecture question to build context for.")),
		mcp.WithNumber("maxNodes", mcp.Description("Maximum symbols to include. Default 20.")),
		mcp.WithBoolean("includeCode", mcp.Description("Include source snippets. Default true.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default markdown.")),
	), r.contextHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_node",
		mcp.WithDescription("Get details for one symbol, optionally including source code."),
		readOnlyAnnotation(),
		mcp.WithString("symbol", mcp.Required(), mcp.Description("Symbol name or qualified name.")),
		mcp.WithBoolean("includeCode", mcp.Description("Include source code. Default false.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default markdown.")),
	), r.nodeHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_callers",
		mcp.WithDescription("Find functions/methods or files that call/reference a symbol."),
		readOnlyAnnotation(),
		mcp.WithString("symbol", mcp.Required(), mcp.Description("Symbol name or qualified name.")),
		mcp.WithNumber("limit", mcp.Description("Maximum callers. Default 20.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default markdown.")),
	), r.callersHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_callees",
		mcp.WithDescription("Find symbols called/referenced by a symbol."),
		readOnlyAnnotation(),
		mcp.WithString("symbol", mcp.Required(), mcp.Description("Symbol name or qualified name.")),
		mcp.WithNumber("limit", mcp.Description("Maximum callees. Default 20.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default markdown.")),
	), r.calleesHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_impact",
		mcp.WithDescription("Analyze impact radius for changing a symbol."),
		readOnlyAnnotation(),
		mcp.WithString("symbol", mcp.Required(), mcp.Description("Symbol name or qualified name.")),
		mcp.WithNumber("depth", mcp.Description("Traversal depth. Default 2.")),
		mcp.WithNumber("limit", mcp.Description("Maximum relationships. Default 100.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
		mcp.WithString("format", mcp.Description("Output format: json or markdown. Default markdown.")),
	), r.impactHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_explore",
		mcp.WithDescription("Return several related symbols grouped with relationships and optional code snippets."),
		readOnlyAnnotation(),
		mcp.WithString("query", mcp.Required(), mcp.Description("Symbol/task query.")),
		mcp.WithNumber("maxNodes", mcp.Description("Maximum symbols. Default 12.")),
		mcp.WithBoolean("includeCode", mcp.Description("Include source snippets. Default true.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
	), r.exploreHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_files",
		mcp.WithDescription("List indexed files, optionally filtering by path substring."),
		readOnlyAnnotation(),
		mcp.WithString("pattern", mcp.Description("Optional path substring.")),
		mcp.WithNumber("limit", mcp.Description("Maximum files per repo. Default 100.")),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names."), mcp.WithStringItems()),
	), r.filesHandler)

	s.AddTool(mcp.NewTool(
		"codegraph_architecture",
		mcp.WithDescription("Summarize indexed repository architecture and language counts."),
		readOnlyAnnotation(),
		mcp.WithArray("repos", mcp.Description("Optional repository ids or names to summarize."), mcp.WithStringItems()),
	), r.architectureHandler)
}

func (r *Runtime) statusHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repos, err := r.repos()
	if err != nil {
		return errorResult("REGISTRY_UNAVAILABLE", err.Error(), nil)
	}
	counts := StatusCounts{RepoCount: len(repos)}
	for _, repo := range repos {
		if repo.Status == "failed" {
			counts.FailedRepoCount++
		}
		if repo.Status == "new" || repo.Status == "stale" {
			counts.StaleRepoCount++
		}
		counts.TotalFiles += repo.FileCount
	}
	return jsonResult(counts, false)
}

func (r *Runtime) addRepoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.registry == nil {
		return errorResult("REGISTRY_UNAVAILABLE", "registry is not initialized", nil)
	}
	name, err := req.RequireString("name")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	path, err := req.RequireString("path")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	if !r.pathAllowed(path) {
		return errorResult("PATH_NOT_ALLOWED", "repository path is outside CODEGRAPH_ALLOWED_ROOTS", map[string]any{"path": path, "allowed_roots": r.cfg.AllowedRoots})
	}
	repo, err := r.registry.AddRepo(AddRepoInput{Name: name, Path: path, RemoteURL: req.GetString("remote_url", ""), DefaultBranch: req.GetString("default_branch", "")})
	if err != nil {
		return errorResult("ADD_REPO_FAILED", err.Error(), nil)
	}
	if req.GetBool("index", false) {
		result, err := r.indexer.IndexRepo(repo.ID, true)
		if err != nil {
			return errorResult("INDEX_REPO_FAILED", err.Error(), map[string]any{"repo": repo})
		}
		return jsonResult(result, false)
	}
	return jsonResult(repo, false)
}

func (r *Runtime) registerRepoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.registry == nil {
		return errorResult("REGISTRY_UNAVAILABLE", "registry is not initialized", nil)
	}
	sourcePath, err := req.RequireString("path")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	absSource, err := filepath.Abs(strings.TrimSpace(sourcePath))
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	info, err := os.Stat(absSource)
	if err != nil {
		return errorResult("PATH_NOT_READABLE", err.Error(), map[string]any{"path": absSource})
	}
	if !info.IsDir() {
		return errorResult("PATH_NOT_DIRECTORY", "repository path must be a directory", map[string]any{"path": absSource})
	}
	if !looksLikeRepository(absSource) {
		return errorResult("NOT_A_REPOSITORY", "path does not look like a supported repository", map[string]any{"path": absSource})
	}

	managed := req.GetBool("managed", true)
	copyIntoManaged := req.GetBool("copy", false)
	category := req.GetString("category", "default")
	name := strings.TrimSpace(req.GetString("name", ""))
	if name == "" {
		name = filepath.Base(absSource)
	}
	registerPath := absSource
	imported := false
	if managed {
		if strings.TrimSpace(r.cfg.ReposDir) == "" {
			return errorResult("MANAGED_REPOS_UNAVAILABLE", "CODEGRAPH_REPOS_DIR is not configured", nil)
		}
		dst, err := managedRepoPath(r.cfg.ReposDir, category, name)
		if err != nil {
			return errorResult("INVALID_ARGUMENT", err.Error(), nil)
		}
		if copyIntoManaged {
			if err := copyRepositoryDir(absSource, dst, req.GetBool("overwrite", false)); err != nil {
				return errorResult("COPY_REPO_FAILED", err.Error(), map[string]any{"source": absSource, "destination": dst})
			}
			imported = true
		}
		registerPath = dst
		name = slug(category) + "/" + slug(name)
		if !looksLikeRepository(registerPath) {
			return errorResult("MANAGED_REPO_NOT_FOUND", "managed repo folder does not exist or is not a supported repository; set copy=true to import it", map[string]any{"path": registerPath})
		}
	} else if !r.pathAllowed(registerPath) {
		return errorResult("PATH_NOT_ALLOWED", "repository path is outside CODEGRAPH_ALLOWED_ROOTS", map[string]any{"path": registerPath, "allowed_roots": r.cfg.AllowedRoots})
	}

	input := AddRepoInput{Name: name, Path: registerPath, Category: category, Managed: managed, RemoteURL: req.GetString("remote_url", ""), DefaultBranch: req.GetString("default_branch", "")}
	var repo RepoRecord
	if managed {
		repo, _, err = r.registry.UpsertManagedRepo(input)
	} else {
		repo, err = r.registry.AddRepo(input)
	}
	if err != nil {
		return errorResult("REGISTER_REPO_FAILED", err.Error(), nil)
	}
	out := RegisterRepoResult{Repo: repo, Imported: imported, Source: absSource}
	if req.GetBool("index", true) {
		if r.indexer == nil {
			return errorResult("INDEXER_UNAVAILABLE", "indexer is not initialized", map[string]any{"repo": repo})
		}
		indexed, err := r.indexer.IndexRepo(repo.ID, true)
		if err != nil {
			return errorResult("INDEX_REPO_FAILED", err.Error(), map[string]any{"repo": repo})
		}
		out.Indexed = &indexed
	}
	return jsonResult(out, false)
}

func (r *Runtime) listReposHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	repos, err := r.repos()
	if err != nil {
		return errorResult("REGISTRY_UNAVAILABLE", err.Error(), nil)
	}
	return jsonResult(map[string]any{"repos": repos, "count": len(repos), "repos_dir": r.cfg.ReposDir}, false)
}

func (r *Runtime) managedReposHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	result, err := r.syncManagedRepos(false)
	if err != nil {
		return errorResult("MANAGED_REPOS_FAILED", err.Error(), nil)
	}
	return jsonResult(result, false)
}

func (r *Runtime) syncReposHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	result, err := r.syncManagedRepos(req.GetBool("index", false))
	if err != nil {
		return errorResult("SYNC_REPOS_FAILED", err.Error(), nil)
	}
	return jsonResult(result, false)
}

func (r *Runtime) removeRepoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.registry == nil {
		return errorResult("REGISTRY_UNAVAILABLE", "registry is not initialized", nil)
	}
	repoName, err := req.RequireString("repo")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	repo, err := r.registry.RemoveRepo(repoName, req.GetBool("delete_shard", false))
	if err != nil {
		return errorResult("REMOVE_REPO_FAILED", err.Error(), nil)
	}
	return jsonResult(repo, false)
}

func (r *Runtime) indexRepoHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.indexer == nil {
		return errorResult("INDEXER_UNAVAILABLE", "indexer is not initialized", nil)
	}
	repoName, err := req.RequireString("repo")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	result, err := r.indexer.IndexRepo(repoName, req.GetBool("force", false))
	if err != nil {
		return errorResult("INDEX_REPO_FAILED", err.Error(), nil)
	}
	return jsonResult(result, false)
}

func (r *Runtime) searchHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	query, err := req.RequireString("query")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	kinds := req.GetStringSlice("kinds", nil)
	if kind := strings.TrimSpace(req.GetString("kind", "")); kind != "" {
		kinds = append(kinds, kind)
	}
	limit := int(req.GetFloat("max_results", 0))
	if limit <= 0 {
		limit = int(req.GetFloat("limit", 20))
	}
	out, err := r.query.Search(query, SearchOptions{Repos: req.GetStringSlice("repos", nil), Kinds: kinds, Languages: req.GetStringSlice("languages", nil), MaxResults: limit})
	if err != nil {
		return errorResult("SEARCH_FAILED", err.Error(), nil)
	}
	if req.GetString("format", "json") == "markdown" {
		return mcp.NewToolResultText(formatSearchMarkdown(out)), nil
	}
	return jsonResult(out, false)
}

func (r *Runtime) referencesHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	task, err := req.RequireString("task")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	out, err := r.query.References(task, req.GetString("workspace_path", ""), req.GetStringSlice("repos", nil), int(req.GetFloat("maxNodes", 16)), req.GetBool("includeCode", true))
	if err != nil {
		return errorResult("REFERENCES_FAILED", err.Error(), nil)
	}
	if req.GetString("format", "markdown") == "json" {
		return jsonResult(out, false)
	}
	return mcp.NewToolResultText(formatReferencesMarkdown(out)), nil
}

func (r *Runtime) contextHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	task, err := req.RequireString("task")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	out, err := r.query.Context(task, req.GetStringSlice("repos", nil), int(req.GetFloat("maxNodes", 20)), req.GetBool("includeCode", true))
	if err != nil {
		return errorResult("CONTEXT_FAILED", err.Error(), nil)
	}
	if req.GetString("format", "markdown") == "json" {
		return jsonResult(out, false)
	}
	return mcp.NewToolResultText(formatContextMarkdown(out)), nil
}

func (r *Runtime) nodeHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	symbol, err := req.RequireString("symbol")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	out, err := r.query.Node(symbol, req.GetStringSlice("repos", nil), req.GetBool("includeCode", false))
	if err != nil {
		return errorResult("NODE_FAILED", err.Error(), nil)
	}
	if req.GetString("format", "markdown") == "json" {
		return jsonResult(out, false)
	}
	return mcp.NewToolResultText(formatNodeMarkdown(out)), nil
}

func (r *Runtime) callersHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return r.relationshipHandler(req, true)
}

func (r *Runtime) calleesHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return r.relationshipHandler(req, false)
}

func (r *Runtime) relationshipHandler(req mcp.CallToolRequest, callers bool) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	symbol, err := req.RequireString("symbol")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	limit := int(req.GetFloat("limit", 20))
	var out RelationshipOutput
	if callers {
		out, err = r.query.Callers(symbol, req.GetStringSlice("repos", nil), limit)
	} else {
		out, err = r.query.Callees(symbol, req.GetStringSlice("repos", nil), limit)
	}
	if err != nil {
		return errorResult("RELATIONSHIP_FAILED", err.Error(), nil)
	}
	if req.GetString("format", "markdown") == "json" {
		return jsonResult(out, false)
	}
	title := "Callees"
	if callers {
		title = "Callers"
	}
	return mcp.NewToolResultText(formatRelationshipMarkdown(title, symbol, out.Results)), nil
}

func (r *Runtime) impactHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	symbol, err := req.RequireString("symbol")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	out, err := r.query.Impact(symbol, req.GetStringSlice("repos", nil), int(req.GetFloat("depth", 2)), int(req.GetFloat("limit", 100)))
	if err != nil {
		return errorResult("IMPACT_FAILED", err.Error(), nil)
	}
	if req.GetString("format", "markdown") == "json" {
		return jsonResult(out, false)
	}
	return mcp.NewToolResultText(formatRelationshipMarkdown("Impact", symbol, out.Results)), nil
}

func (r *Runtime) exploreHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	query, err := req.RequireString("query")
	if err != nil {
		return errorResult("INVALID_ARGUMENT", err.Error(), nil)
	}
	out, err := r.query.Explore(query, req.GetStringSlice("repos", nil), int(req.GetFloat("maxNodes", 12)), req.GetBool("includeCode", true))
	if err != nil {
		return errorResult("EXPLORE_FAILED", err.Error(), nil)
	}
	return jsonResult(out, false)
}

func (r *Runtime) filesHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	out, err := r.query.Files(req.GetStringSlice("repos", nil), req.GetString("pattern", ""), int(req.GetFloat("limit", 100)))
	if err != nil {
		return errorResult("FILES_FAILED", err.Error(), nil)
	}
	return jsonResult(out, false)
}

func (r *Runtime) architectureHandler(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if r.query == nil {
		return errorResult("QUERY_UNAVAILABLE", "query coordinator is not initialized", nil)
	}
	out, err := r.query.Architecture(req.GetStringSlice("repos", nil))
	if err != nil {
		return errorResult("ARCHITECTURE_FAILED", err.Error(), nil)
	}
	return jsonResult(out, false)
}

func (r *Runtime) repos() ([]RepoRecord, error) {
	if r.registry == nil {
		return nil, errors.New("registry is not initialized")
	}
	if strings.TrimSpace(r.cfg.ReposDir) != "" {
		_, _ = r.syncManagedRepos(false)
	}
	return r.registry.ListRepos()
}

func (r *Runtime) pathAllowed(path string) bool {
	if len(r.cfg.AllowedRoots) == 0 {
		return true
	}
	absPath, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		absPath = strings.TrimSpace(path)
	}
	cleanPath := filepath.Clean(absPath)
	for _, root := range r.cfg.AllowedRoots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		absRoot, err := filepath.Abs(root)
		if err != nil {
			absRoot = root
		}
		cleanRoot := filepath.Clean(absRoot)
		if cleanPath == cleanRoot || strings.HasPrefix(cleanPath, strings.TrimRight(cleanRoot, string(filepath.Separator))+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
