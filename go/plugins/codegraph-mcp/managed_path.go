// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
