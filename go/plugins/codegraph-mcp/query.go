// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"fmt"
	"sort"
)

type QueryCoordinator struct{ registry *Registry }

func NewQueryCoordinator(registry *Registry) *QueryCoordinator {
	return &QueryCoordinator{registry: registry}
}

func (q *QueryCoordinator) Search(query string, opts SearchOptions) (SearchOutput, error) {
	limit := opts.MaxResults
	if limit <= 0 {
		limit = 20
	}
	repos, err := q.resolveRepos(opts.Repos)
	if err != nil {
		return SearchOutput{}, err
	}
	var hits []SearchHit
	var warnings []string
	for _, repo := range repos {
		shard, err := OpenShard(repo.ShardPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", repo.Name, err))
			continue
		}
		repoHits, err := shard.Search(query, SearchOptions{Kinds: opts.Kinds, Languages: opts.Languages, MaxResults: limit})
		_ = shard.Close()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", repo.Name, err))
			continue
		}
		for _, hit := range repoHits {
			hit.RepoID = repo.ID
			hit.RepoName = repo.Name
			hits = append(hits, hit)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return SearchOutput{Query: query, Results: hits, Count: len(hits), Warnings: warnings}, nil
}

func (q *QueryCoordinator) Architecture(repos []string) (ArchitectureOutput, error) {
	resolved, err := q.resolveRepos(repos)
	if err != nil {
		return ArchitectureOutput{}, err
	}
	out := ArchitectureOutput{Repos: make([]RepoArchitecture, 0, len(resolved))}
	for _, repo := range resolved {
		arch := RepoArchitecture{RepoID: repo.ID, RepoName: repo.Name, Languages: map[string]int{}, FileCount: repo.FileCount, NodeCount: repo.NodeCount, DocumentCount: repo.DocumentCount}
		shard, err := OpenShard(repo.ShardPath)
		if err == nil {
			rows, err := shard.db.Query(`SELECT language, COUNT(*) FROM files GROUP BY language`)
			if err == nil {
				for rows.Next() {
					var language string
					var count int
					if scanErr := rows.Scan(&language, &count); scanErr == nil {
						arch.Languages[language] = count
					}
				}
				_ = rows.Close()
			}
			_ = shard.Close()
		}
		out.Repos = append(out.Repos, arch)
	}
	return out, nil
}

func (q *QueryCoordinator) ExportRegistry() ([]RepoRecord, error) { return q.registry.ListRepos() }

func (q *QueryCoordinator) resolveRepos(idsOrNames []string) ([]RepoRecord, error) {
	if len(idsOrNames) == 0 {
		return q.registry.ListRepos()
	}
	repos := make([]RepoRecord, 0, len(idsOrNames))
	for _, idOrName := range idsOrNames {
		repo, err := q.registry.FindRepo(idOrName)
		if err != nil {
			return nil, err
		}
		repos = append(repos, repo)
	}
	return repos, nil
}
