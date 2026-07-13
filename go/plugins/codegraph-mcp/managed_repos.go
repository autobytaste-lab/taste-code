// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ManagedRepoSyncResult struct {
	ReposDir   string        `json:"repos_dir"`
	Added      []RepoRecord  `json:"added,omitempty"`
	Updated    []RepoRecord  `json:"updated,omitempty"`
	Indexed    []IndexResult `json:"indexed,omitempty"`
	Skipped    []string      `json:"skipped,omitempty"`
	Categories []string      `json:"categories,omitempty"`
	Count      int           `json:"count"`
}

func (r *Runtime) syncManagedRepos(index bool) (ManagedRepoSyncResult, error) {
	out := ManagedRepoSyncResult{ReposDir: r.cfg.ReposDir}
	if r.registry == nil {
		return out, os.ErrInvalid
	}
	if strings.TrimSpace(r.cfg.ReposDir) == "" {
		return out, nil
	}
	root, err := filepath.Abs(r.cfg.ReposDir)
	if err != nil {
		return out, err
	}
	out.ReposDir = root
	if err := os.MkdirAll(root, 0o755); err != nil {
		return out, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return out, err
	}
	categorySet := map[string]bool{}
	for _, categoryEntry := range entries {
		if !categoryEntry.IsDir() || shouldSkipDir(categoryEntry.Name()) {
			continue
		}
		category := categoryEntry.Name()
		categoryPath := filepath.Join(root, category)
		repoEntries, err := os.ReadDir(categoryPath)
		if err != nil {
			out.Skipped = append(out.Skipped, category+": "+err.Error())
			continue
		}
		for _, repoEntry := range repoEntries {
			if !repoEntry.IsDir() || shouldSkipDir(repoEntry.Name()) {
				continue
			}
			repoPath := filepath.Join(categoryPath, repoEntry.Name())
			if !looksLikeRepository(repoPath) {
				out.Skipped = append(out.Skipped, filepath.ToSlash(filepath.Join(category, repoEntry.Name()))+": no repository markers or supported source files")
				continue
			}
			categorySet[category] = true
			name := category + "/" + repoEntry.Name()
			repo, added, err := r.registry.UpsertManagedRepo(AddRepoInput{Name: name, Path: repoPath, Category: category, Managed: true})
			if err != nil {
				out.Skipped = append(out.Skipped, filepath.ToSlash(filepath.Join(category, repoEntry.Name()))+": "+err.Error())
				continue
			}
			if added {
				out.Added = append(out.Added, repo)
			} else {
				out.Updated = append(out.Updated, repo)
			}
			out.Count++
			if index && r.indexer != nil {
				indexed, err := r.indexer.IndexRepo(repo.ID, true)
				if err != nil {
					out.Skipped = append(out.Skipped, name+": index failed: "+err.Error())
					continue
				}
				out.Indexed = append(out.Indexed, indexed)
			}
		}
	}
	for category := range categorySet {
		out.Categories = append(out.Categories, category)
	}
	sort.Strings(out.Categories)
	return out, nil
}

func looksLikeRepository(path string) bool {
	if stat, err := os.Stat(filepath.Join(path, ".git")); err == nil && stat.IsDir() {
		return true
	}
	markers := []string{"go.mod", "package.json", "pyproject.toml", "Cargo.toml", "README.md", "README.mdx"}
	for _, marker := range markers {
		if _, err := os.Stat(filepath.Join(path, marker)); err == nil {
			return true
		}
	}
	found := false
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil || found {
			return nil
		}
		if d.IsDir() {
			if p != path && shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if languageForPath(p) != "" {
			found = true
		}
		return nil
	})
	return found
}

type RegisterRepoResult struct {
	Repo     RepoRecord   `json:"repo"`
	Indexed  *IndexResult `json:"indexed,omitempty"`
	Imported bool         `json:"imported"`
	Source   string       `json:"source,omitempty"`
}

func copyRepositoryDir(src, dst string, overwrite bool) error {
	src, err := filepath.Abs(strings.TrimSpace(src))
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("source_not_readable: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source_not_directory: %s", src)
	}
	if stat, err := os.Stat(dst); err == nil {
		if !stat.IsDir() {
			return fmt.Errorf("destination_exists_not_directory: %s", dst)
		}
		if !overwrite {
			return fmt.Errorf("destination_exists: %s", dst)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, info.Mode().Perm())
		}
		name := entry.Name()
		if entry.IsDir() {
			if shouldSkipDir(name) && name != "/Users/dev/autobytaste/taste-code/.git" {
				return filepath.SkipDir
			}
			entryInfo, err := entry.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(filepath.Join(dst, rel), entryInfo.Mode().Perm())
		}
		if shouldSkipFile(name) {
			return nil
		}
		return copyFile(path, filepath.Join(dst, rel), overwrite)
	})
}

func copyFile(src, dst string, overwrite bool) error {
	if _, err := os.Stat(dst); err == nil && !overwrite {
		return nil
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
