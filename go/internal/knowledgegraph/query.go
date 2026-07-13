// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Query implements the query operation.
func Query(root, query string) (QueryResult, error) {
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return QueryResult{}, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return QueryResult{}, fmt.Errorf("query is required")
	}
	index := newGraphIndex(graph)
	resolved := index.resolve(query, 10)
	result := QueryResult{Query: query, Resolved: resolved}
	if len(resolved) == 0 {
		return result, nil
	}
	seenContains := map[string]bool{}
	seenFiles := map[string]bool{}
	seenTests := map[string]bool{}
	for _, node := range resolved {
		result.Callers = append(result.Callers, index.incoming(node.QualifiedName, "CALLS")...)
		result.Callees = append(result.Callees, index.outgoing(node.QualifiedName, "CALLS")...)
		result.Imports = append(result.Imports, index.outgoing(node.QualifiedName, "IMPORTS_FROM")...)
		result.Importers = append(result.Importers, index.incoming(node.QualifiedName, "IMPORTS_FROM")...)
		for _, child := range index.children(node.QualifiedName) {
			if !seenContains[child.QualifiedName] {
				result.Contains = append(result.Contains, child)
				seenContains[child.QualifiedName] = true
			}
		}
		if node.FilePath != "" && !seenFiles[node.FilePath] {
			if fileNode, ok := index.fileNodes[node.FilePath]; ok {
				result.Files = append(result.Files, fileNode)
			}
			seenFiles[node.FilePath] = true
		}
		for _, test := range index.relatedTests(node) {
			if !seenTests[test.QualifiedName] {
				result.Tests = append(result.Tests, test)
				seenTests[test.QualifiedName] = true
			}
		}
	}
	sortEdges(result.Callers)
	sortEdges(result.Callees)
	sortEdges(result.Imports)
	sortEdges(result.Importers)
	sortNodes(result.Contains)
	sortNodes(result.Files)
	sortNodes(result.Tests)
	return result, nil
}

// Impact implements the impact operation.
func Impact(root string, files []string, symbols []string, depth int) (ImpactResult, error) {
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return ImpactResult{}, err
	}
	if depth <= 0 {
		depth = 2
	}
	if depth > 5 {
		depth = 5
	}
	index := newGraphIndex(graph)
	result := ImpactResult{Depth: depth}
	seedSet := map[string]bool{}
	for _, file := range files {
		value := strings.TrimSpace(file)
		if value == "" {
			continue
		}
		seed := ImpactSeed{Kind: "file", Value: value}
		result.Seeds = append(result.Seeds, seed)
		nodes := index.resolveFile(value)
		if len(nodes) == 0 {
			result.MissingSeeds = append(result.MissingSeeds, seed)
			continue
		}
		for _, node := range nodes {
			seedSet[node.QualifiedName] = true
		}
	}
	for _, symbol := range symbols {
		value := strings.TrimSpace(symbol)
		if value == "" {
			continue
		}
		seed := ImpactSeed{Kind: "symbol", Value: value}
		result.Seeds = append(result.Seeds, seed)
		nodes := index.resolve(value, 10)
		if len(nodes) == 0 {
			result.MissingSeeds = append(result.MissingSeeds, seed)
			continue
		}
		for _, node := range nodes {
			seedSet[node.QualifiedName] = true
		}
	}
	if len(seedSet) == 0 {
		return result, nil
	}

	distances := map[string]int{}
	edgeSeen := map[int]bool{}
	queue := make([]string, 0, len(seedSet))
	for qn := range seedSet {
		distances[qn] = 0
		queue = append(queue, qn)
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		currentDistance := distances[current]
		if currentDistance >= depth {
			continue
		}
		for _, edge := range index.neighbors(current) {
			edgeSeen[edge.ID] = true
			next := edge.TargetQualified
			if next == current {
				next = edge.SourceQualified
			}
			if _, ok := index.nodes[next]; !ok {
				continue
			}
			if prior, ok := distances[next]; ok && prior <= currentDistance+1 {
				continue
			}
			distances[next] = currentDistance + 1
			queue = append(queue, next)
		}
	}

	for qn := range distances {
		if node, ok := index.nodes[qn]; ok {
			result.Nodes = append(result.Nodes, node)
			if node.IsTest {
				result.Tests = append(result.Tests, node)
			}
		}
	}
	for _, edge := range graph.Edges {
		if edgeSeen[edge.ID] {
			result.Edges = append(result.Edges, edge)
		}
	}
	result.Files = rankImpactFiles(result.Nodes, distances, seedSet)
	sortNodes(result.Nodes)
	sortNodes(result.Tests)
	sortEdges(result.Edges)
	return result, nil
}

// ReviewContextFor implements the review context for operation.
func ReviewContextFor(root string, files []string, symbols []string, depth int, maxFiles int) (ReviewContext, error) {
	impact, err := Impact(root, files, symbols, depth)
	if err != nil {
		return ReviewContext{}, err
	}
	if maxFiles <= 0 {
		maxFiles = 12
	}
	ctx := ReviewContext{}
	for i, file := range impact.Files {
		if i >= maxFiles {
			break
		}
		ctx.SuggestedReads = append(ctx.SuggestedReads, file.FilePath)
	}
	ctx.Impact = compactImpactForContext(impact, ctx.SuggestedReads, maxFiles*8, maxFiles*12)
	if len(impact.Tests) == 0 {
		ctx.RiskSignals = append(ctx.RiskSignals, "No directly related test nodes found in graph impact radius.")
	}
	if len(impact.MissingSeeds) > 0 {
		ctx.RiskSignals = append(ctx.RiskSignals, "Some requested files or symbols were not found in the graph.")
	}
	return ctx, nil
}

// compactImpactForContext implements the compact impact for context operation.
func compactImpactForContext(impact ImpactResult, suggestedReads []string, maxNodes int, maxEdges int) ImpactResult {
	if maxNodes <= 0 {
		maxNodes = 96
	}
	if maxEdges <= 0 {
		maxEdges = 144
	}
	allowedFiles := map[string]bool{}
	for _, file := range suggestedReads {
		if file != "" {
			allowedFiles[file] = true
		}
	}
	compact := impact
	if len(suggestedReads) > 0 {
		files := make([]ImpactFile, 0, len(suggestedReads))
		for _, file := range impact.Files {
			if allowedFiles[file.FilePath] {
				files = append(files, file)
			}
		}
		compact.Files = files
	}
	nodeSeen := map[string]bool{}
	compact.Nodes = make([]Node, 0, kgMinInt(len(impact.Nodes), maxNodes))
	compact.Tests = nil
	for _, node := range impact.Nodes {
		if len(allowedFiles) > 0 && !allowedFiles[node.FilePath] && !node.IsTest {
			continue
		}
		if nodeSeen[node.QualifiedName] {
			continue
		}
		compact.Nodes = append(compact.Nodes, node)
		nodeSeen[node.QualifiedName] = true
		if node.IsTest {
			compact.Tests = append(compact.Tests, node)
		}
		if len(compact.Nodes) >= maxNodes {
			break
		}
	}
	compact.Edges = make([]Edge, 0, kgMinInt(len(impact.Edges), maxEdges))
	for _, edge := range impact.Edges {
		if len(compact.Edges) >= maxEdges {
			break
		}
		if len(allowedFiles) > 0 && !allowedFiles[edge.FilePath] {
			continue
		}
		if !nodeSeen[edge.SourceQualified] && !nodeSeen[edge.TargetQualified] {
			continue
		}
		compact.Edges = append(compact.Edges, edge)
	}
	return compact
}

// kgMinInt implements the kg min int operation.
func kgMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RelatedContextFor implements the related context for operation.
func RelatedContextFor(root, query string, maxResults int, maxFiles int) (RelatedContext, error) {
	return RelatedContextForWithOptions(root, query, maxResults, maxFiles, RelatedContextOptions{})
}

// RelatedContextForWithOptions implements the related context for with options operation.
func RelatedContextForWithOptions(root, query string, maxResults int, maxFiles int, options RelatedContextOptions) (RelatedContext, error) {
	matches, err := Search(root, query, maxResults)
	if err != nil {
		return RelatedContext{}, err
	}
	modes := []string{"lexical"}
	warnings := []string{}
	if options.UseEmbeddings {
		semantic, semanticErr := SearchEmbeddingsWithOptions(root, query, options.Provider, options.Model, options.BaseURL, maxResults)
		if semanticErr != nil {
			warnings = append(warnings, "Semantic embedding search failed: "+semanticErr.Error())
		} else if semantic.Count > 0 {
			matches = mergeRelatedMatches(matches, semantic.Results, maxResults)
			modes = append([]string{"semantic"}, modes...)
		} else {
			warnings = append(warnings, "Semantic embeddings are configured but no matching embedding rows were found; run knowledge_graph_update or knowledge_graph_embed.")
		}
	}
	return relatedContextFromMatches(root, query, matches, maxResults, maxFiles, modes, warnings)
}

// relatedContextFromMatches implements the related context from matches operation.
func relatedContextFromMatches(root, query string, matches []SearchResult, maxResults int, maxFiles int, modes []string, warnings []string) (RelatedContext, error) {
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return RelatedContext{}, err
	}
	if maxFiles <= 0 {
		maxFiles = 12
	}
	index := newGraphIndex(graph)
	ctx := RelatedContext{Query: strings.TrimSpace(query), Matches: matches}
	maxExpandedNodes := maxFiles * 6
	if maxExpandedNodes < maxResults {
		maxExpandedNodes = maxResults
	}
	if maxExpandedNodes <= 0 {
		maxExpandedNodes = 48
	}
	nodeSeen := map[string]bool{}
	fileSeen := map[string]bool{}
	for _, match := range matches {
		if !nodeSeen[match.Node.QualifiedName] && len(ctx.ExpandedNodes) < maxExpandedNodes {
			ctx.ExpandedNodes = append(ctx.ExpandedNodes, match.Node)
			nodeSeen[match.Node.QualifiedName] = true
		}
		if match.Node.FilePath != "" && !fileSeen[match.Node.FilePath] && len(ctx.SuggestedReads) < maxFiles {
			ctx.SuggestedReads = append(ctx.SuggestedReads, match.Node.FilePath)
			fileSeen[match.Node.FilePath] = true
		}
		for _, edge := range index.neighbors(match.Node.QualifiedName) {
			for _, qn := range []string{edge.SourceQualified, edge.TargetQualified} {
				node, ok := index.nodes[qn]
				if !ok || nodeSeen[qn] {
					continue
				}
				if len(ctx.ExpandedNodes) >= maxExpandedNodes {
					continue
				}
				ctx.ExpandedNodes = append(ctx.ExpandedNodes, node)
				nodeSeen[qn] = true
				if node.FilePath != "" && !fileSeen[node.FilePath] && len(ctx.SuggestedReads) < maxFiles {
					ctx.SuggestedReads = append(ctx.SuggestedReads, node.FilePath)
					fileSeen[node.FilePath] = true
				}
			}
		}
	}
	sortNodes(ctx.ExpandedNodes)
	ctx.SearchModes = dedupeModes(modes)
	ctx.Warnings = warnings
	return ctx, nil
}

// mergeRelatedMatches implements the merge related matches operation.
func mergeRelatedMatches(lexical []SearchResult, semantic []SearchResult, limit int) []SearchResult {
	if limit <= 0 {
		limit = 20
	}
	type mergedResult struct {
		result SearchResult
		score  float64
		modes  map[string]bool
	}
	merged := map[string]*mergedResult{}
	add := func(results []SearchResult, mode string, base float64) {
		for i, result := range results {
			key := result.Node.QualifiedName
			if key == "" {
				key = result.Node.FilePath
			}
			if key == "" {
				continue
			}
			item := merged[key]
			if item == nil {
				item = &mergedResult{result: result, modes: map[string]bool{}}
				merged[key] = item
			}
			rankBoost := base / float64(i+1)
			item.score += rankBoost
			if mode == "lexical" {
				item.score += result.Score / 20
			} else {
				item.score += result.Score
			}
			item.modes[mode] = true
			if result.Score > item.result.Score {
				item.result = result
			}
		}
	}
	add(semantic, "semantic", 120)
	add(lexical, "lexical", 90)
	items := make([]mergedResult, 0, len(merged))
	for _, item := range merged {
		if item.modes["semantic"] && item.modes["lexical"] {
			item.result.Match = "semantic+lexical"
		} else if item.modes["semantic"] {
			item.result.Match = "semantic"
		}
		item.result.Score = item.score
		items = append(items, *item)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].score == items[j].score {
			return items[i].result.Node.QualifiedName < items[j].result.Node.QualifiedName
		}
		return items[i].score > items[j].score
	})
	if len(items) > limit {
		items = items[:limit]
	}
	results := make([]SearchResult, 0, len(items))
	for _, item := range items {
		results = append(results, item.result)
	}
	return results
}

// dedupeModes implements the dedupe modes operation.
func dedupeModes(modes []string) []string {
	seen := map[string]bool{}
	deduped := []string{}
	for _, mode := range modes {
		mode = strings.TrimSpace(mode)
		if mode == "" || seen[mode] {
			continue
		}
		seen[mode] = true
		deduped = append(deduped, mode)
	}
	return deduped
}

// ArchitectureOverviewFor implements the architecture overview for operation.
func ArchitectureOverviewFor(root string, maxCommunities int, maxHubs int) (ArchitectureOverview, error) {
	graph, err := LoadGraphDefault(root)
	if err != nil {
		return ArchitectureOverview{}, err
	}
	if maxCommunities <= 0 {
		maxCommunities = 12
	}
	if maxHubs <= 0 {
		maxHubs = 12
	}
	index := newGraphIndex(graph)
	overview := ArchitectureOverview{
		Root:      graph.Root,
		BuiltAt:   graph.BuiltAt,
		Languages: cloneStringIntMap(graph.Languages),
		Stats: map[string]int{
			"nodes": len(graph.Nodes),
			"edges": len(graph.Edges),
			"files": len(graph.FileHashes),
		},
	}
	overview.Communities = architectureCommunities(graph, maxCommunities)
	overview.Hubs = architectureHubs(graph, index, maxHubs)
	overview.EntryPoints = architectureEntryPoints(graph)
	return overview, nil
}

type graphIndex struct {
	nodes      map[string]Node
	fileNodes  map[string]Node
	byFile     map[string][]Node
	out        map[string][]Edge
	in         map[string][]Edge
	contains   map[string][]Node
	testsByDir map[string][]Node
	allNodes   []Node
}

// newGraphIndex implements the new graph index operation.
func newGraphIndex(graph *Graph) *graphIndex {
	index := &graphIndex{
		nodes:      map[string]Node{},
		fileNodes:  map[string]Node{},
		byFile:     map[string][]Node{},
		out:        map[string][]Edge{},
		in:         map[string][]Edge{},
		contains:   map[string][]Node{},
		testsByDir: map[string][]Node{},
		allNodes:   graph.Nodes,
	}
	for _, node := range graph.Nodes {
		index.nodes[node.QualifiedName] = node
		if node.Kind == "File" {
			index.fileNodes[node.FilePath] = node
		}
		if node.FilePath != "" {
			index.byFile[node.FilePath] = append(index.byFile[node.FilePath], node)
		}
		if node.IsTest {
			index.testsByDir[filepath.Dir(node.FilePath)] = append(index.testsByDir[filepath.Dir(node.FilePath)], node)
		}
	}
	for _, edge := range graph.Edges {
		index.out[edge.SourceQualified] = append(index.out[edge.SourceQualified], edge)
		index.in[edge.TargetQualified] = append(index.in[edge.TargetQualified], edge)
		if edge.Kind == "CONTAINS" {
			if child, ok := index.nodes[edge.TargetQualified]; ok {
				index.contains[edge.SourceQualified] = append(index.contains[edge.SourceQualified], child)
			}
		}
	}
	return index
}

// graphIndex.resolve implements the resolve operation for the graphIndex receiver.
func (i *graphIndex) resolve(query string, limit int) []Node {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	if limit <= 0 {
		limit = 10
	}
	type scored struct {
		node  Node
		score float64
	}
	scoredNodes := []scored{}
	for _, node := range i.allNodes {
		score, _ := scoreNode(node, query)
		if strings.ToLower(node.QualifiedName) == query {
			score = 120
		}
		if score <= 0 {
			continue
		}
		scoredNodes = append(scoredNodes, scored{node: node, score: score})
	}
	sort.Slice(scoredNodes, func(a, b int) bool {
		if scoredNodes[a].score == scoredNodes[b].score {
			return scoredNodes[a].node.QualifiedName < scoredNodes[b].node.QualifiedName
		}
		return scoredNodes[a].score > scoredNodes[b].score
	})
	if len(scoredNodes) > limit {
		scoredNodes = scoredNodes[:limit]
	}
	nodes := make([]Node, 0, len(scoredNodes))
	for _, scoredNode := range scoredNodes {
		nodes = append(nodes, scoredNode.node)
	}
	return nodes
}

// graphIndex.resolveFile implements the resolve file operation for the graphIndex receiver.
func (i *graphIndex) resolveFile(path string) []Node {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	results := []Node{}
	for filePath, nodes := range i.byFile {
		if filePath == path || strings.HasSuffix(filePath, path) || strings.HasSuffix(filePath, filepath.Clean(path)) {
			results = append(results, nodes...)
		}
	}
	sortNodes(results)
	return results
}

// graphIndex.outgoing implements the outgoing operation for the graphIndex receiver.
func (i *graphIndex) outgoing(qn, kind string) []Edge {
	return filterEdgesByKind(i.out[qn], kind)
}

// graphIndex.incoming implements the incoming operation for the graphIndex receiver.
func (i *graphIndex) incoming(qn, kind string) []Edge {
	return filterEdgesByKind(i.in[qn], kind)
}

// graphIndex.children implements the children operation for the graphIndex receiver.
func (i *graphIndex) children(qn string) []Node {
	nodes := append([]Node(nil), i.contains[qn]...)
	sortNodes(nodes)
	return nodes
}

// graphIndex.neighbors implements the neighbors operation for the graphIndex receiver.
func (i *graphIndex) neighbors(qn string) []Edge {
	edges := append([]Edge{}, i.out[qn]...)
	edges = append(edges, i.in[qn]...)
	return edges
}

// graphIndex.relatedTests implements the related tests operation for the graphIndex receiver.
func (i *graphIndex) relatedTests(node Node) []Node {
	tests := append([]Node(nil), i.testsByDir[filepath.Dir(node.FilePath)]...)
	sortNodes(tests)
	return tests
}

// filterEdgesByKind implements the filter edges by kind operation.
func filterEdgesByKind(edges []Edge, kind string) []Edge {
	filtered := []Edge{}
	for _, edge := range edges {
		if kind == "" || edge.Kind == kind {
			filtered = append(filtered, edge)
		}
	}
	return filtered
}

// rankImpactFiles implements the rank impact files operation.
func rankImpactFiles(nodes []Node, distances map[string]int, seeds map[string]bool) []ImpactFile {
	files := map[string]*ImpactFile{}
	for _, node := range nodes {
		if node.FilePath == "" {
			continue
		}
		item := files[node.FilePath]
		if item == nil {
			item = &ImpactFile{FilePath: node.FilePath, MinDistance: 999}
			files[node.FilePath] = item
		}
		distance := distances[node.QualifiedName]
		if distance < item.MinDistance {
			item.MinDistance = distance
		}
		score := 100.0 / float64(distance+1)
		reason := "impacted symbol"
		if seeds[node.QualifiedName] {
			score += 100
			reason = "seed"
		}
		if node.IsTest {
			score += 40
			reason = "related test"
		}
		item.Score += score
		if !containsString(item.Reasons, reason) {
			item.Reasons = append(item.Reasons, reason)
		}
	}
	results := make([]ImpactFile, 0, len(files))
	for _, file := range files {
		if file.MinDistance == 999 {
			file.MinDistance = 0
		}
		sort.Strings(file.Reasons)
		results = append(results, *file)
	}
	sort.Slice(results, func(a, b int) bool {
		if results[a].Score == results[b].Score {
			return results[a].FilePath < results[b].FilePath
		}
		return results[a].Score > results[b].Score
	})
	return results
}

// sortNodes implements the sort nodes operation.
func sortNodes(nodes []Node) {
	sort.Slice(nodes, func(i, j int) bool {
		return nodes[i].QualifiedName < nodes[j].QualifiedName
	})
}

// sortEdges implements the sort edges operation.
func sortEdges(edges []Edge) {
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Kind == edges[j].Kind {
			if edges[i].SourceQualified == edges[j].SourceQualified {
				return edges[i].TargetQualified < edges[j].TargetQualified
			}
			return edges[i].SourceQualified < edges[j].SourceQualified
		}
		return edges[i].Kind < edges[j].Kind
	})
}

// containsString implements the contains string operation.
func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// architectureCommunities implements the architecture communities operation.
func architectureCommunities(graph *Graph, limit int) []GraphCommunity {
	type mutableCommunity struct {
		name       string
		files      map[string]bool
		nodes      int
		edges      int
		languages  map[string]bool
		sampleFile []string
	}
	communities := map[string]*mutableCommunity{}
	for _, node := range graph.Nodes {
		if node.FilePath == "" {
			continue
		}
		name := communityName(graph.Root, node.FilePath)
		c := communities[name]
		if c == nil {
			c = &mutableCommunity{name: name, files: map[string]bool{}, languages: map[string]bool{}}
			communities[name] = c
		}
		c.nodes++
		c.files[node.FilePath] = true
		if node.Language != "" {
			c.languages[node.Language] = true
		}
	}
	for _, edge := range graph.Edges {
		name := communityName(graph.Root, edge.FilePath)
		if c := communities[name]; c != nil {
			c.edges++
		}
	}
	results := make([]GraphCommunity, 0, len(communities))
	for _, c := range communities {
		files := make([]string, 0, len(c.files))
		for file := range c.files {
			files = append(files, displayPath(graph.Root, file))
		}
		sort.Strings(files)
		languages := make([]string, 0, len(c.languages))
		for language := range c.languages {
			languages = append(languages, language)
		}
		sort.Strings(languages)
		sampleFiles := files
		if len(sampleFiles) > 5 {
			sampleFiles = sampleFiles[:5]
		}
		results = append(results, GraphCommunity{
			Name:        c.name,
			FileCount:   len(c.files),
			NodeCount:   c.nodes,
			EdgeCount:   c.edges,
			Languages:   languages,
			SampleFiles: append([]string(nil), sampleFiles...),
		})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].NodeCount == results[j].NodeCount {
			return results[i].Name < results[j].Name
		}
		return results[i].NodeCount > results[j].NodeCount
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

// architectureHubs implements the architecture hubs operation.
func architectureHubs(graph *Graph, index *graphIndex, limit int) []GraphHub {
	degrees := map[string]*GraphHub{}
	for _, edge := range graph.Edges {
		if node, ok := index.nodes[edge.SourceQualified]; ok {
			hub := degrees[node.QualifiedName]
			if hub == nil {
				hub = &GraphHub{Node: node}
				degrees[node.QualifiedName] = hub
			}
			hub.OutDegree++
			hub.TotalDegree++
		}
		if node, ok := index.nodes[edge.TargetQualified]; ok {
			hub := degrees[node.QualifiedName]
			if hub == nil {
				hub = &GraphHub{Node: node}
				degrees[node.QualifiedName] = hub
			}
			hub.InDegree++
			hub.TotalDegree++
		}
	}
	hubs := make([]GraphHub, 0, len(degrees))
	for _, hub := range degrees {
		if hub.TotalDegree > 1 && hub.Node.Kind != "File" {
			hubs = append(hubs, *hub)
		}
	}
	sort.Slice(hubs, func(i, j int) bool {
		if hubs[i].TotalDegree == hubs[j].TotalDegree {
			return hubs[i].Node.QualifiedName < hubs[j].Node.QualifiedName
		}
		return hubs[i].TotalDegree > hubs[j].TotalDegree
	})
	if len(hubs) > limit {
		hubs = hubs[:limit]
	}
	return hubs
}

// architectureEntryPoints implements the architecture entry points operation.
func architectureEntryPoints(graph *Graph) []Node {
	entryNames := map[string]bool{"main": true, "handler": true, "server": true, "app": true, "index": true}
	entries := []Node{}
	for _, node := range graph.Nodes {
		lower := strings.ToLower(node.Name)
		if node.Kind == "Function" && entryNames[lower] {
			entries = append(entries, node)
			continue
		}
		if node.Kind == "File" {
			base := strings.TrimSuffix(strings.ToLower(filepath.Base(node.FilePath)), filepath.Ext(node.FilePath))
			if entryNames[base] {
				entries = append(entries, node)
			}
		}
	}
	sortNodes(entries)
	if len(entries) > 20 {
		entries = entries[:20]
	}
	return entries
}

// communityName implements the community name operation.
func communityName(root, filePath string) string {
	rel := displayPath(root, filePath)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) <= 1 {
		return "."
	}
	return parts[0]
}
