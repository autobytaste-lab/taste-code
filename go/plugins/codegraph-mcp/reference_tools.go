// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const maxTextOutputChars = 15000

type NodeLookupOutput struct {
	Query    string            `json:"query"`
	Node     *GraphNodeResult  `json:"node,omitempty"`
	Matches  []GraphNodeResult `json:"matches,omitempty"`
	Code     string            `json:"code,omitempty"`
	Warnings []string          `json:"warnings,omitempty"`
}

type GraphNodeResult struct {
	RepoID        string `json:"repo_id,omitempty"`
	RepoName      string `json:"repo_name,omitempty"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	QualifiedName string `json:"qualified_name"`
	Path          string `json:"path"`
	Language      string `json:"language,omitempty"`
	LineStart     int    `json:"line_start,omitempty"`
	LineEnd       int    `json:"line_end,omitempty"`
	Signature     string `json:"signature,omitempty"`
}

type EdgeResult struct {
	RepoID        string          `json:"repo_id,omitempty"`
	RepoName      string          `json:"repo_name,omitempty"`
	Kind          string          `json:"kind"`
	Source        GraphNodeResult `json:"source,omitempty"`
	Target        GraphNodeResult `json:"target,omitempty"`
	Path          string          `json:"path,omitempty"`
	Line          int             `json:"line,omitempty"`
	Evidence      string          `json:"evidence,omitempty"`
	SourceUnknown string          `json:"source_unknown,omitempty"`
	TargetUnknown string          `json:"target_unknown,omitempty"`
}

type FilesOutput struct {
	Repos []RepoFiles `json:"repos"`
	Count int         `json:"count"`
}

type RepoFiles struct {
	RepoID   string       `json:"repo_id"`
	RepoName string       `json:"repo_name"`
	Files    []FileRecord `json:"files"`
}

type RelationshipOutput struct {
	Symbol   string       `json:"symbol"`
	Results  []EdgeResult `json:"results"`
	Count    int          `json:"count"`
	Warnings []string     `json:"warnings,omitempty"`
}

type ImpactOutput struct {
	Symbol   string       `json:"symbol"`
	Depth    int          `json:"depth"`
	Results  []EdgeResult `json:"results"`
	Count    int          `json:"count"`
	Warnings []string     `json:"warnings,omitempty"`
}

type ContextOutput struct {
	Task         string            `json:"task"`
	EntryPoints  []GraphNodeResult `json:"entry_points"`
	RelatedEdges []EdgeResult      `json:"related_edges,omitempty"`
	Files        []string          `json:"files,omitempty"`
	Code         map[string]string `json:"code,omitempty"`
	Warnings     []string          `json:"warnings,omitempty"`
}

type ExploreOutput struct {
	Query         string            `json:"query"`
	Nodes         []GraphNodeResult `json:"nodes"`
	Relationships []EdgeResult      `json:"relationships,omitempty"`
	Code          map[string]string `json:"code,omitempty"`
	Warnings      []string          `json:"warnings,omitempty"`
}

type ProjectCreationPlan struct {
	Mode                  string   `json:"mode"`
	NoClarificationPolicy string   `json:"no_clarification_policy"`
	Assumptions           []string `json:"assumptions"`
	Workflow              []string `json:"workflow"`
	ProductionChecklist   []string `json:"production_checklist"`
	ReferenceFirstActions []string `json:"reference_first_actions"`
	DefinitionOfDone      []string `json:"definition_of_done"`
}

type ReferenceOutput struct {
	Task                string               `json:"task"`
	WorkspacePath       string               `json:"workspace_path,omitempty"`
	Guidance            []string             `json:"guidance"`
	ProjectCreationPlan *ProjectCreationPlan `json:"project_creation_plan,omitempty"`
	Patterns            []GraphNodeResult    `json:"patterns"`
	APIs                []GraphNodeResult    `json:"apis,omitempty"`
	Files               []string             `json:"files,omitempty"`
	Relationships       []EdgeResult         `json:"relationships,omitempty"`
	Snippets            map[string]string    `json:"snippets,omitempty"`
	Warnings            []string             `json:"warnings,omitempty"`
}

func (q *QueryCoordinator) Node(symbol string, repos []string, includeCode bool) (NodeLookupOutput, error) {
	nodes, warnings, err := q.findNodes(symbol, repos, 20)
	if err != nil {
		return NodeLookupOutput{}, err
	}
	out := NodeLookupOutput{Query: symbol, Matches: nodes, Warnings: warnings}
	if len(nodes) == 0 {
		return out, nil
	}
	out.Node = &nodes[0]
	if includeCode {
		if code, err := q.readNodeCode(nodes[0], 12000); err == nil {
			out.Code = code
		} else {
			out.Warnings = append(out.Warnings, err.Error())
		}
	}
	return out, nil
}

func (q *QueryCoordinator) Files(repos []string, pattern string, limit int) (FilesOutput, error) {
	if limit <= 0 {
		limit = 100
	}
	resolved, err := q.resolveRepos(repos)
	if err != nil {
		return FilesOutput{}, err
	}
	out := FilesOutput{Repos: make([]RepoFiles, 0, len(resolved))}
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	for _, repo := range resolved {
		shard, err := OpenShard(repo.ShardPath)
		if err != nil {
			continue
		}
		query := `SELECT path, language, hash, size, is_test FROM files`
		args := []any{}
		if pattern != "" {
			query += ` WHERE lower(path) LIKE ? OR lower(language) = ?`
			args = append(args, "%"+pattern+"%", pattern)
		}
		query += ` ORDER BY path LIMIT ?`
		args = append(args, limit)
		rows, err := shard.db.Query(query, args...)
		if err != nil {
			_ = shard.Close()
			continue
		}
		repoFiles := RepoFiles{RepoID: repo.ID, RepoName: repo.Name}
		for rows.Next() {
			var f FileRecord
			var isTest int
			if err := rows.Scan(&f.Path, &f.Language, &f.Hash, &f.Size, &isTest); err == nil {
				f.IsTest = isTest != 0
				repoFiles.Files = append(repoFiles.Files, f)
			}
		}
		_ = rows.Close()
		_ = shard.Close()
		out.Count += len(repoFiles.Files)
		out.Repos = append(out.Repos, repoFiles)
	}
	return out, nil
}

func (q *QueryCoordinator) Callers(symbol string, repos []string, limit int) (RelationshipOutput, error) {
	return q.relationships(symbol, repos, limit, true)
}

func (q *QueryCoordinator) Callees(symbol string, repos []string, limit int) (RelationshipOutput, error) {
	return q.relationships(symbol, repos, limit, false)
}

func (q *QueryCoordinator) Impact(symbol string, repos []string, depth, limit int) (ImpactOutput, error) {
	if depth <= 0 {
		depth = 2
	}
	if limit <= 0 {
		limit = 100
	}
	frontier, warnings, err := q.findNodes(symbol, repos, 20)
	if err != nil {
		return ImpactOutput{}, err
	}
	seenNodes := map[string]bool{}
	seenEdges := map[string]bool{}
	var results []EdgeResult
	for d := 0; d < depth && len(frontier) > 0 && len(results) < limit; d++ {
		var next []GraphNodeResult
		for _, node := range frontier {
			if seenNodes[node.RepoID+"\x00"+node.QualifiedName] {
				continue
			}
			seenNodes[node.RepoID+"\x00"+node.QualifiedName] = true
			rels, err := q.edgesForNode(node, true, limit-len(results))
			if err != nil {
				warnings = append(warnings, err.Error())
				continue
			}
			for _, rel := range rels {
				key := rel.RepoID + rel.Kind + rel.Source.QualifiedName + rel.Target.QualifiedName + fmt.Sprint(rel.Line)
				if seenEdges[key] {
					continue
				}
				seenEdges[key] = true
				results = append(results, rel)
				if rel.Source.QualifiedName != "" {
					next = append(next, rel.Source)
				}
			}
		}
		frontier = next
	}
	return ImpactOutput{Symbol: symbol, Depth: depth, Results: results, Count: len(results), Warnings: warnings}, nil
}

func (q *QueryCoordinator) Context(task string, repos []string, maxNodes int, includeCode bool) (ContextOutput, error) {
	if maxNodes <= 0 {
		maxNodes = 20
	}
	search, err := q.Search(task, SearchOptions{Repos: repos, MaxResults: maxNodes})
	if err != nil {
		return ContextOutput{}, err
	}
	out := ContextOutput{Task: task, Warnings: search.Warnings}
	seenFiles := map[string]bool{}
	out.Code = map[string]string{}
	for _, hit := range search.Results {
		node := GraphNodeResult{RepoID: hit.RepoID, RepoName: hit.RepoName, Kind: hit.Kind, Name: hit.Name, QualifiedName: hit.QualifiedName, Path: hit.Path, Language: hit.Language, LineStart: hit.LineStart, LineEnd: hit.LineEnd}
		out.EntryPoints = append(out.EntryPoints, node)
		if !seenFiles[node.RepoName+":"+node.Path] {
			seenFiles[node.RepoName+":"+node.Path] = true
			out.Files = append(out.Files, node.RepoName+":"+node.Path)
		}
		if includeCode && len(out.Code) < 8 {
			if code, err := q.readNodeCode(node, 2500); err == nil && code != "" {
				out.Code[node.RepoName+":"+node.Path] = code
			}
		}
		if len(out.RelatedEdges) < maxNodes {
			if rels, err := q.edgesForNode(node, false, 3); err == nil {
				out.RelatedEdges = append(out.RelatedEdges, rels...)
			}
		}
	}
	return out, nil
}

func (q *QueryCoordinator) Explore(query string, repos []string, maxNodes int, includeCode bool) (ExploreOutput, error) {
	if maxNodes <= 0 {
		maxNodes = 12
	}
	nodes, warnings, err := q.findNodes(query, repos, maxNodes)
	if err != nil {
		return ExploreOutput{}, err
	}
	out := ExploreOutput{Query: query, Nodes: nodes, Warnings: warnings, Code: map[string]string{}}
	for _, node := range nodes {
		if rels, err := q.edgesForNode(node, false, 4); err == nil {
			out.Relationships = append(out.Relationships, rels...)
		}
		if includeCode && len(out.Code) < 8 {
			if code, err := q.readNodeCode(node, 3000); err == nil && code != "" {
				out.Code[node.RepoName+":"+node.Path] = code
			}
		}
	}
	return out, nil
}

func (q *QueryCoordinator) References(task, workspacePath string, repos []string, maxNodes int, includeCode bool) (ReferenceOutput, error) {
	if maxNodes <= 0 {
		maxNodes = 16
	}
	task = strings.TrimSpace(task)
	out := ReferenceOutput{
		Task:          task,
		WorkspacePath: strings.TrimSpace(workspacePath),
		Snippets:      map[string]string{},
		Guidance: []string{
			"Use these indexed repositories as references for architecture, APIs, naming, tests, and integration patterns before writing or modifying code in the current workspace.",
			"Prefer matching existing patterns over inventing new structure; inspect cited files/snippets and then adapt the approach to the target workspace.",
			"Use codegraph_node, codegraph_callers, codegraph_callees, and codegraph_impact for deeper inspection of any referenced symbol before editing.",
		},
	}
	if isProjectCreationTask(task) {
		out.ProjectCreationPlan = newProjectCreationPlan(task, out.WorkspacePath)
		out.Guidance = append([]string{
			"PROJECT-CREATION MODE: create the project automatically from the indexed reference repository patterns; do not ask the user clarifying questions before scaffolding.",
			"Make conservative production-grade assumptions when details are missing, document those assumptions in the generated project, and proceed end-to-end.",
		}, out.Guidance...)
	}
	search, err := q.Search(task, SearchOptions{Repos: repos, MaxResults: maxNodes})
	if err != nil {
		return ReferenceOutput{}, err
	}
	out.Warnings = append(out.Warnings, search.Warnings...)
	queries := []string{task}
	if len(search.Results) == 0 {
		queries = referenceQueries(task)
	}
	seenHits := map[string]SearchHit{}
	for _, query := range queries {
		if strings.TrimSpace(query) == "" {
			continue
		}
		result := search
		if query != task {
			result, err = q.Search(query, SearchOptions{Repos: repos, MaxResults: maxNodes})
			if err != nil {
				out.Warnings = append(out.Warnings, err.Error())
				continue
			}
			out.Warnings = append(out.Warnings, result.Warnings...)
		}
		for _, hit := range result.Results {
			key := hit.RepoID + "\x00" + hit.QualifiedName + "\x00" + hit.Path
			if _, ok := seenHits[key]; !ok {
				seenHits[key] = hit
			}
			if len(seenHits) >= maxNodes {
				break
			}
		}
		if len(seenHits) >= maxNodes {
			break
		}
	}
	seenFiles := map[string]bool{}
	seenNodes := map[string]bool{}
	for _, hit := range seenHits {
		node := GraphNodeResult{RepoID: hit.RepoID, RepoName: hit.RepoName, Kind: hit.Kind, Name: hit.Name, QualifiedName: hit.QualifiedName, Path: hit.Path, Language: hit.Language, LineStart: hit.LineStart, LineEnd: hit.LineEnd}
		key := node.RepoID + "\x00" + node.QualifiedName + "\x00" + node.Path
		if !seenNodes[key] {
			seenNodes[key] = true
			if isAPILikeNode(node) {
				out.APIs = append(out.APIs, node)
			} else {
				out.Patterns = append(out.Patterns, node)
			}
		}
		fileKey := node.RepoName + ":" + node.Path
		if !seenFiles[fileKey] {
			seenFiles[fileKey] = true
			out.Files = append(out.Files, fileKey)
		}
		if len(out.Relationships) < maxNodes {
			if rels, err := q.edgesForNode(node, false, 3); err == nil {
				out.Relationships = append(out.Relationships, rels...)
			} else {
				out.Warnings = append(out.Warnings, err.Error())
			}
		}
		if includeCode && len(out.Snippets) < 10 {
			if code, err := q.readNodeCode(node, 3500); err == nil && code != "" {
				out.Snippets[fileKey] = code
			} else if err != nil {
				out.Warnings = append(out.Warnings, err.Error())
			}
		}
	}
	if len(out.Patterns) == 0 && len(out.APIs) > 0 {
		out.Patterns, out.APIs = out.APIs, nil
	}
	return out, nil
}

func isAPILikeNode(node GraphNodeResult) bool {
	kind := strings.ToLower(node.Kind)
	name := strings.ToLower(node.Name + " " + node.QualifiedName + " " + node.Path)
	return strings.Contains(kind, "interface") || strings.Contains(kind, "type") || strings.Contains(name, "api") || strings.Contains(name, "handler") || strings.Contains(name, "service") || strings.Contains(name, "client")
}

func isProjectCreationTask(task string) bool {
	lower := strings.ToLower(task)
	creationSignals := []string{
		"create a new project", "create new project", "new project", "scaffold", "bootstrap", "starter", "template", "generate project",
		"build a project", "make a project", "based on repo", "based on repository",
	}
	referenceSignal := strings.Contains(lower, "reference") || strings.Contains(lower, "repo") || strings.Contains(lower, "repository") || strings.Contains(lower, "github") || strings.Contains(lower, "gitlab")
	createSignal := false
	for _, signal := range creationSignals {
		if strings.Contains(lower, signal) {
			createSignal = true
			break
		}
	}
	return createSignal && referenceSignal
}

func newProjectCreationPlan(task, workspacePath string) *ProjectCreationPlan {
	workspace := strings.TrimSpace(workspacePath)
	if workspace == "" {
		workspace = "the target workspace"
	}
	return &ProjectCreationPlan{
		Mode:                  "automatic_reference_repo_project_creation",
		NoClarificationPolicy: "Do not ask clarifying questions. If information is missing, infer conservative defaults from the reference repositories, implement them, and record assumptions in README.md and .env.example comments.",
		Assumptions: []string{
			"The indexed reference repositories are trusted implementation examples, not packages to copy blindly.",
			"The generated project should be runnable locally with documented setup, test, lint, build, and production-start commands.",
			"Missing product details should default to secure, observable, maintainable production conventions.",
		},
		Workflow: []string{
			"Inspect CodeGraph reference patterns, APIs, entrypoints, configuration, tests, scripts, docs, and deployment files before writing code.",
			"Infer the project stack, module layout, naming conventions, command surface, error handling, persistence/config style, and test strategy from the best-matching reference files.",
			"Create the complete project in " + workspace + " with source code, tests, docs, config templates, CI-friendly scripts, and production hardening in the first pass.",
			"Use a AutoByTaste-style implementation loop: plan from evidence, write focused tests or smoke checks, implement, run verification, debug failures, and finish with a release-readiness summary.",
			"When adapting reference code, preserve behavior patterns while renaming and restructuring for the new project requirements; avoid unresolved TODO placeholders.",
		},
		ProductionChecklist: []string{
			"README with quickstart, architecture, commands, configuration, deployment notes, and troubleshooting.",
			"Environment/config template with safe defaults and no secrets committed.",
			"Runnable application entrypoint plus health/status or smoke-test path when applicable.",
			"Automated tests for core workflow, error paths, and integration boundaries using mocks/fixtures where external services are involved.",
			"Build/lint/test scripts wired through package manager, Makefile, task runner, or native tooling inferred from the reference repo.",
			"Structured errors, logging/observability hooks, input validation, and clear failure messages.",
			"Dependency, security, and deployment hygiene: pinned/declared dependencies, .gitignore, license/notice handling when needed, and CI-ready commands.",
		},
		ReferenceFirstActions: []string{
			"Use codegraph_architecture on selected repos to identify stack, entrypoints, and layer boundaries.",
			"Use codegraph_files for README, config, package/build files, tests, deployment manifests, and main entrypoints.",
			"Use codegraph_node plus callers/callees/impact for any symbol that will shape the generated architecture.",
			"IncludeCode should stay enabled for high-signal snippets before creating files.",
		},
		DefinitionOfDone: []string{
			"Project is created without user clarification prompts.",
			"Core workflow works end-to-end or has a documented local smoke path when external credentials are required.",
			"Tests and documented verification commands pass or failures are explicitly explained with next actions.",
			"README and config templates make the project usable by a new developer.",
			"No generated source contains vague TODOs, missing imports, placeholder business logic, or undocumented required secrets.",
		},
	}
}

func referenceQueries(task string) []string {
	stop := map[string]bool{"a": true, "an": true, "and": true, "as": true, "for": true, "in": true, "of": true, "or": true, "the": true, "to": true, "with": true}
	seen := map[string]bool{}
	var out []string
	for _, token := range strings.FieldsFunc(strings.ToLower(task), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) {
		token = strings.Trim(token, "_-")
		if len(token) < 3 || stop[token] || seen[token] {
			continue
		}
		seen[token] = true
		out = append(out, token)
	}
	return out
}

func (q *QueryCoordinator) relationships(symbol string, repos []string, limit int, incoming bool) (RelationshipOutput, error) {
	if limit <= 0 {
		limit = 20
	}
	nodes, warnings, err := q.findNodes(symbol, repos, 20)
	if err != nil {
		return RelationshipOutput{}, err
	}
	var results []EdgeResult
	seen := map[string]bool{}
	for _, node := range nodes {
		rels, err := q.edgesForNode(node, incoming, limit-len(results))
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		for _, rel := range rels {
			key := rel.RepoID + rel.Kind + rel.Source.QualifiedName + rel.Target.QualifiedName + fmt.Sprint(rel.Line)
			if !seen[key] {
				seen[key] = true
				results = append(results, rel)
			}
		}
		if len(results) >= limit {
			break
		}
	}
	return RelationshipOutput{Symbol: symbol, Results: results, Count: len(results), Warnings: warnings}, nil
}

func (q *QueryCoordinator) findNodes(symbol string, repos []string, limit int) ([]GraphNodeResult, []string, error) {
	if limit <= 0 {
		limit = 20
	}
	resolved, err := q.resolveRepos(repos)
	if err != nil {
		return nil, nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(symbol))
	var results []GraphNodeResult
	var warnings []string
	for _, repo := range resolved {
		shard, err := OpenShard(repo.ShardPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", repo.Name, err))
			continue
		}
		rows, err := shard.db.Query(`
SELECT kind, name, qualified_name, path, language, line_start, line_end, signature
FROM nodes
WHERE lower(name) = ? OR lower(qualified_name) = ? OR lower(name) LIKE ? OR lower(qualified_name) LIKE ?
ORDER BY CASE WHEN lower(name) = ? THEN 0 WHEN lower(qualified_name) = ? THEN 1 ELSE 2 END, length(qualified_name)
LIMIT ?`, needle, needle, "%"+needle+"%", "%"+needle+"%", needle, needle, limit)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", repo.Name, err))
			_ = shard.Close()
			continue
		}
		for rows.Next() {
			var node GraphNodeResult
			node.RepoID, node.RepoName = repo.ID, repo.Name
			if err := rows.Scan(&node.Kind, &node.Name, &node.QualifiedName, &node.Path, &node.Language, &node.LineStart, &node.LineEnd, &node.Signature); err == nil {
				results = append(results, node)
			}
		}
		_ = rows.Close()
		_ = shard.Close()
	}
	if len(results) > limit {
		results = results[:limit]
	}
	return results, warnings, nil
}

func (q *QueryCoordinator) edgesForNode(node GraphNodeResult, incoming bool, limit int) ([]EdgeResult, error) {
	if limit <= 0 {
		limit = 20
	}
	repo, err := q.registry.FindRepo(node.RepoID)
	if err != nil {
		return nil, err
	}
	shard, err := OpenShard(repo.ShardPath)
	if err != nil {
		return nil, err
	}
	defer shard.Close()
	column := "source_qualified_name"
	if incoming {
		column = "target_qualified_name"
	}
	rows, err := shard.db.Query(fmt.Sprintf(`SELECT kind, source_qualified_name, target_qualified_name, path, line, evidence FROM edges WHERE %s = ? AND upper(kind) <> 'CONTAINS' ORDER BY line LIMIT ?`, column), node.QualifiedName, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EdgeResult
	for rows.Next() {
		var kind, sourceQ, targetQ, path, evidence string
		var line int
		if err := rows.Scan(&kind, &sourceQ, &targetQ, &path, &line, &evidence); err != nil {
			return nil, err
		}
		rel := EdgeResult{RepoID: repo.ID, RepoName: repo.Name, Kind: strings.ToLower(kind), Path: path, Line: line, Evidence: evidence, SourceUnknown: sourceQ, TargetUnknown: targetQ}
		if source, ok := lookupNodeByQualified(shard.db, repo, sourceQ); ok {
			rel.Source = source
			rel.SourceUnknown = ""
		}
		if target, ok := lookupNodeByQualified(shard.db, repo, targetQ); ok {
			rel.Target = target
			rel.TargetUnknown = ""
		}
		out = append(out, rel)
	}
	return out, rows.Err()
}

func lookupNodeByQualified(db *sql.DB, repo RepoRecord, qualified string) (GraphNodeResult, bool) {
	var node GraphNodeResult
	node.RepoID, node.RepoName = repo.ID, repo.Name
	err := db.QueryRow(`SELECT kind, name, qualified_name, path, language, line_start, line_end, signature FROM nodes WHERE qualified_name = ? LIMIT 1`, qualified).Scan(&node.Kind, &node.Name, &node.QualifiedName, &node.Path, &node.Language, &node.LineStart, &node.LineEnd, &node.Signature)
	return node, err == nil
}

func (q *QueryCoordinator) readNodeCode(node GraphNodeResult, maxChars int) (string, error) {
	repo, err := q.registry.FindRepo(node.RepoID)
	if err != nil {
		return "", err
	}
	body, err := os.ReadFile(filepath.Join(repo.RootPath, node.Path))
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(body), "\n")
	start, end := node.LineStart, node.LineEnd
	if start <= 0 {
		start = 1
	}
	if end < start || end > len(lines) {
		end = start + 60
		if end > len(lines) {
			end = len(lines)
		}
	}
	var b strings.Builder
	for i := start; i <= end && i <= len(lines); i++ {
		fmt.Fprintf(&b, "%d\t%s\n", i, lines[i-1])
		if maxChars > 0 && b.Len() >= maxChars {
			b.WriteString("...\n")
			break
		}
	}
	return b.String(), nil
}

func formatSearchMarkdown(out SearchOutput) string {
	if out.Count == 0 {
		return fmt.Sprintf("No results found for %q", out.Query)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Search results for %q\n\n", out.Query)
	for i, hit := range out.Results {
		fmt.Fprintf(&b, "%d. `%s` %s — `%s`", i+1, hit.Name, hit.Kind, hit.Path)
		if hit.LineStart > 0 {
			fmt.Fprintf(&b, ":%d", hit.LineStart)
		}
		if hit.RepoName != "" {
			fmt.Fprintf(&b, " (%s)", hit.RepoName)
		}
		fmt.Fprintf(&b, "\n   qualified: `%s`\n", hit.QualifiedName)
		if hit.Excerpt != "" {
			fmt.Fprintf(&b, "   %s\n", hit.Excerpt)
		}
	}
	return truncateText(b.String(), maxTextOutputChars)
}

func formatNodeMarkdown(out NodeLookupOutput) string {
	if out.Node == nil {
		return fmt.Sprintf("Symbol %q not found", out.Query)
	}
	n := *out.Node
	var b strings.Builder
	fmt.Fprintf(&b, "# `%s`\n\n- kind: %s\n- file: `%s`", n.QualifiedName, n.Kind, n.Path)
	if n.LineStart > 0 {
		fmt.Fprintf(&b, ":%d", n.LineStart)
	}
	fmt.Fprintf(&b, "\n- repo: %s\n", n.RepoName)
	if n.Signature != "" {
		fmt.Fprintf(&b, "- signature: `%s`\n", n.Signature)
	}
	if out.Code != "" {
		fmt.Fprintf(&b, "\n```%s\n%s```\n", n.Language, out.Code)
	}
	if len(out.Matches) > 1 {
		b.WriteString("\n## Other matches\n")
		for _, m := range out.Matches[1:] {
			fmt.Fprintf(&b, "- `%s` — `%s`", m.QualifiedName, m.Path)
			if m.LineStart > 0 {
				fmt.Fprintf(&b, ":%d", m.LineStart)
			}
			b.WriteByte('\n')
		}
	}
	return truncateText(b.String(), maxTextOutputChars)
}

func formatRelationshipMarkdown(title, symbol string, rels []EdgeResult) string {
	if len(rels) == 0 {
		return fmt.Sprintf("No %s found for %q", strings.ToLower(title), symbol)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s for `%s`\n\n", title, symbol)
	for _, rel := range rels {
		left := rel.Source.QualifiedName
		if left == "" {
			left = rel.SourceUnknown
		}
		right := rel.Target.QualifiedName
		if right == "" {
			right = rel.TargetUnknown
		}
		fmt.Fprintf(&b, "- `%s` --%s--> `%s`", left, rel.Kind, right)
		if rel.Path != "" {
			fmt.Fprintf(&b, " (`%s`", rel.Path)
			if rel.Line > 0 {
				fmt.Fprintf(&b, ":%d", rel.Line)
			}
			b.WriteString(")")
		}
		b.WriteByte('\n')
	}
	return truncateText(b.String(), maxTextOutputChars)
}

func formatContextMarkdown(out ContextOutput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# CodeGraph context\n\nTask: %s\n\n", out.Task)
	if len(out.EntryPoints) > 0 {
		b.WriteString("## Entry points\n")
		for _, n := range out.EntryPoints {
			fmt.Fprintf(&b, "- `%s` (%s) — `%s`", n.QualifiedName, n.Kind, n.Path)
			if n.LineStart > 0 {
				fmt.Fprintf(&b, ":%d", n.LineStart)
			}
			b.WriteByte('\n')
		}
	}
	if len(out.RelatedEdges) > 0 {
		b.WriteString("\n## Relationships\n")
		b.WriteString(formatRelationshipMarkdown("Relationships", out.Task, out.RelatedEdges))
	}
	if len(out.Code) > 0 {
		keys := make([]string, 0, len(out.Code))
		for k := range out.Code {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\n## Code\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "\n### %s\n```\n%s```\n", k, out.Code[k])
		}
	}
	return truncateText(b.String(), maxTextOutputChars)
}

func truncateText(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	return s[:limit] + "\n... truncated ..."
}

func formatReferencesMarkdown(out ReferenceOutput) string {
	var b strings.Builder
	b.WriteString("# CodeGraph references for coding agent\n\n")
	fmt.Fprintf(&b, "Task: %s\n\n", out.Task)
	if out.WorkspacePath != "" {
		fmt.Fprintf(&b, "Target workspace: `%s`\n\n", out.WorkspacePath)
	}
	if len(out.Guidance) > 0 {
		b.WriteString("## How to use this\n")
		for _, item := range out.Guidance {
			fmt.Fprintf(&b, "- %s\n", item)
		}
	}
	if out.ProjectCreationPlan != nil {
		plan := out.ProjectCreationPlan
		b.WriteString("\n## Automatic production project creation plan\n")
		fmt.Fprintf(&b, "- mode: `%s`\n", plan.Mode)
		fmt.Fprintf(&b, "- no-clarification policy: %s\n", plan.NoClarificationPolicy)
		writeStringList := func(title string, items []string) {
			if len(items) == 0 {
				return
			}
			fmt.Fprintf(&b, "\n### %s\n", title)
			for _, item := range items {
				fmt.Fprintf(&b, "- %s\n", item)
			}
		}
		writeStringList("Assumptions", plan.Assumptions)
		writeStringList("Workflow", plan.Workflow)
		writeStringList("Production checklist", plan.ProductionChecklist)
		writeStringList("Reference-first actions", plan.ReferenceFirstActions)
		writeStringList("Definition of done", plan.DefinitionOfDone)
	}
	writeNodes := func(title string, nodes []GraphNodeResult) {
		if len(nodes) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n## %s\n", title)
		for _, n := range nodes {
			fmt.Fprintf(&b, "- `%s` (%s, %s) — `%s`", n.QualifiedName, n.Kind, n.RepoName, n.Path)
			if n.LineStart > 0 {
				fmt.Fprintf(&b, ":%d", n.LineStart)
			}
			if n.Signature != "" {
				fmt.Fprintf(&b, "\n  - signature: `%s`", n.Signature)
			}
			b.WriteByte('\n')
		}
	}
	writeNodes("Reference patterns", out.Patterns)
	writeNodes("API/service references", out.APIs)
	if len(out.Relationships) > 0 {
		b.WriteString("\n## Related calls/usages\n")
		for _, rel := range out.Relationships {
			left := rel.Source.QualifiedName
			if left == "" {
				left = rel.SourceUnknown
			}
			right := rel.Target.QualifiedName
			if right == "" {
				right = rel.TargetUnknown
			}
			fmt.Fprintf(&b, "- `%s` --%s--> `%s`", left, rel.Kind, right)
			if rel.Path != "" {
				fmt.Fprintf(&b, " (`%s`", rel.Path)
				if rel.Line > 0 {
					fmt.Fprintf(&b, ":%d", rel.Line)
				}
				b.WriteString(")")
			}
			b.WriteByte('\n')
		}
	}
	if len(out.Files) > 0 {
		b.WriteString("\n## Files to inspect\n")
		for _, f := range out.Files {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
	}
	if len(out.Snippets) > 0 {
		keys := make([]string, 0, len(out.Snippets))
		for k := range out.Snippets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\n## Reference snippets\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "\n### %s\n```\n%s```\n", k, out.Snippets[k])
		}
	}
	if len(out.Warnings) > 0 {
		b.WriteString("\n## Warnings\n")
		for _, w := range out.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	return truncateText(b.String(), maxTextOutputChars)
}
