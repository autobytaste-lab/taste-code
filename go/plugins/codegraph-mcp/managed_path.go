package main

import "path/filepath"

func managedRepoPath(reposDir, category, repoName string) (string, error) {
	categorySlug := slug(category)
	if categorySlug == "" {
		categorySlug = "default"
	}
	repoSlug := slug(repoName)
	if repoSlug == "" {
		repoSlug = "repo"
	}
	root, err := filepath.Abs(reposDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, categorySlug, repoSlug), nil
}
