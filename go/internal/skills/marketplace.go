// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package skills

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const defaultSkillMarketplaceRef = "main"

// MarketplaceCatalogRequest describes a remote or local Agent Skills catalog scan.
type MarketplaceCatalogRequest struct {
	Repository string `json:"repository"`
	Ref        string `json:"ref,omitempty"`
}

// MarketplaceInstallRequest installs selected remote or local Agent Skills.
type MarketplaceInstallRequest struct {
	Repository string   `json:"repository"`
	Ref        string   `json:"ref,omitempty"`
	Skills     []string `json:"skills"`
	Force      bool     `json:"force,omitempty"`
}

// MarketplaceCatalog describes one scanned Agent Skills repository.
type MarketplaceCatalog struct {
	Repository string                   `json:"repository"`
	Ref        string                   `json:"ref"`
	Source     string                   `json:"source"`
	Bundles    []MarketplaceSkillBundle `json:"bundles,omitempty"`
	Skills     []MarketplaceSkillEntry  `json:"skills"`
	Warnings   []string                 `json:"warnings,omitempty"`
}

// MarketplaceSkillBundle is one Claude Code plugin marketplace bundle.
type MarketplaceSkillBundle struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Source      string   `json:"source,omitempty"`
	Strict      bool     `json:"strict,omitempty"`
	Skills      []string `json:"skills"`
}

// MarketplaceSkillEntry is one importable Agent Skill discovered in a repository.
type MarketplaceSkillEntry struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	Description string   `json:"description,omitempty"`
	Repository  string   `json:"repository"`
	Ref         string   `json:"ref"`
	Path        string   `json:"path"`
	Bundle      string   `json:"bundle,omitempty"`
	License     string   `json:"license,omitempty"`
	HasScripts  bool     `json:"hasScripts"`
	HasAssets   bool     `json:"hasAssets"`
	Warnings    []string `json:"warnings,omitempty"`
}

// MarketplaceInstallResult summarizes installed skills.
type MarketplaceInstallResult struct {
	Installed []CatalogEntry `json:"installed"`
	Warnings  []string       `json:"warnings,omitempty"`
}

// MarketplaceService scans and installs Agent Skills from local paths and GitHub repositories.
type MarketplaceService struct {
	workspace string
	client    *http.Client
}

const tasteCodeSkillsCollectionRepository = "tastecode/skills"

// NewMarketplaceService creates a skill marketplace service for one workspace.
func NewMarketplaceService(workspace string) MarketplaceService {
	if strings.TrimSpace(workspace) == "" {
		if cwd, err := os.Getwd(); err == nil {
			workspace = cwd
		}
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	return MarketplaceService{
		workspace: workspace,
		client:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Catalog scans a repository for Agent Skills and optional Claude plugin marketplace bundles.
func (s MarketplaceService) Catalog(req MarketplaceCatalogRequest) (MarketplaceCatalog, error) {
	root, cleanup, resolved, err := s.materializeRepository(req.Repository, req.Ref)
	if err != nil {
		return MarketplaceCatalog{}, err
	}
	defer cleanup()
	return scanMarketplaceRoot(root, resolved)
}

// Install copies selected repository skill directories into the TasteCode project skill root.
func (s MarketplaceService) Install(req MarketplaceInstallRequest) (MarketplaceInstallResult, error) {
	if len(req.Skills) == 0 {
		return MarketplaceInstallResult{}, fmt.Errorf("at least one skill path or id is required")
	}
	root, cleanup, resolved, err := s.materializeRepository(req.Repository, req.Ref)
	if err != nil {
		return MarketplaceInstallResult{}, err
	}
	defer cleanup()

	catalog, err := scanMarketplaceRoot(root, resolved)
	if err != nil {
		return MarketplaceInstallResult{}, err
	}
	byID := map[string]MarketplaceSkillEntry{}
	byPath := map[string]MarketplaceSkillEntry{}
	byName := map[string]MarketplaceSkillEntry{}
	for _, entry := range catalog.Skills {
		byID[strings.ToLower(entry.ID)] = entry
		byPath[cleanMarketplacePath(entry.Path)] = entry
		byName[strings.ToLower(entry.Name)] = entry
		byName[strings.ToLower(entry.Slug)] = entry
	}

	service := NewService(s.workspace)
	installRoot := service.manager.TasteCodeProjectSkillsDir()
	if err := os.MkdirAll(installRoot, 0o755); err != nil {
		return MarketplaceInstallResult{}, fmt.Errorf("create skills root: %w", err)
	}

	var result MarketplaceInstallResult
	seen := map[string]struct{}{}
	for _, requested := range req.Skills {
		entry, ok := lookupMarketplaceSkill(requested, byID, byPath, byName)
		if !ok {
			return MarketplaceInstallResult{}, fmt.Errorf("unknown marketplace skill: %s", requested)
		}
		if _, ok := seen[entry.Path]; ok {
			continue
		}
		seen[entry.Path] = struct{}{}

		slug := slugify(entry.Name)
		if slug == "" {
			slug = slugify(entry.Slug)
		}
		if slug == "" || strings.Contains(slug, "..") || strings.ContainsAny(slug, `/\\`) {
			return MarketplaceInstallResult{}, fmt.Errorf("skill %q cannot be converted to a safe skill name", entry.Name)
		}
		sourceDir := filepath.Join(root, filepath.FromSlash(entry.Path))
		if err := ensureMarketplaceChild(root, sourceDir); err != nil {
			return MarketplaceInstallResult{}, err
		}
		targetDir := filepath.Join(installRoot, slug)
		if exists(targetDir) {
			if !req.Force {
				return MarketplaceInstallResult{}, fmt.Errorf("skill %q already exists at %s; set force to replace it", slug, targetDir)
			}
			if err := removeManagedSkillDir(installRoot, targetDir); err != nil {
				return MarketplaceInstallResult{}, err
			}
		}
		if err := copyDir(sourceDir, targetDir); err != nil {
			return MarketplaceInstallResult{}, fmt.Errorf("copy skill %s: %w", entry.Path, err)
		}
		if err := writeMarketplaceOrigin(targetDir, catalog, entry); err != nil {
			return MarketplaceInstallResult{}, err
		}
		installed, err := skillFromPath(targetDir, Root{Path: installRoot, Origin: "project .tastecode", Format: "skill", Project: true})
		if err != nil {
			return MarketplaceInstallResult{}, err
		}
		result.Installed = append(result.Installed, service.entryFromSkill(installed))
		result.Warnings = append(result.Warnings, entry.Warnings...)
	}
	result.Warnings = append(result.Warnings, catalog.Warnings...)
	result.Warnings = dedupeStrings(result.Warnings)
	return result, nil
}

// lookupMarketplaceSkill implements the lookup marketplace skill operation.
func lookupMarketplaceSkill(requested string, byID, byPath, byName map[string]MarketplaceSkillEntry) (MarketplaceSkillEntry, bool) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return MarketplaceSkillEntry{}, false
	}
	if entry, ok := byID[strings.ToLower(requested)]; ok {
		return entry, true
	}
	if entry, ok := byPath[cleanMarketplacePath(requested)]; ok {
		return entry, true
	}
	entry, ok := byName[strings.ToLower(requested)]
	return entry, ok
}

// scanMarketplaceRoot implements the scan marketplace root operation.
func scanMarketplaceRoot(root string, resolved repositoryRef) (MarketplaceCatalog, error) {
	catalog := MarketplaceCatalog{
		Repository: resolved.Repository,
		Ref:        resolved.Ref,
		Source:     resolved.Source,
	}
	bundleBySkill := map[string]string{}
	if resolved.Source == "tastecode" {
		catalog.Bundles = append(catalog.Bundles, MarketplaceSkillBundle{
			Name:        "TasteCode Skills",
			Description: "Curated skills bundled with TasteCode.",
			Source:      tasteCodeSkillsCollectionRepository,
		})
	}
	manifestPath := filepath.Join(root, ".claude-plugin", "marketplace.json")
	if data, err := os.ReadFile(manifestPath); err == nil {
		bundles, err := parseClaudePluginMarketplace(data)
		if err != nil {
			catalog.Warnings = append(catalog.Warnings, "failed to parse .claude-plugin/marketplace.json: "+err.Error())
		} else {
			catalog.Bundles = bundles
			for _, bundle := range bundles {
				for _, skillPath := range bundle.Skills {
					bundleBySkill[cleanMarketplacePath(skillPath)] = bundle.Name
				}
			}
		}
	}

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if name == ".git" || name == "node_modules" || name == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Name() != "SKILL.md" {
			return nil
		}
		skillDir := filepath.Dir(path)
		rel, err := filepath.Rel(root, skillDir)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		skill, err := skillFromPath(skillDir, Root{Path: root, Origin: "marketplace " + resolved.Repository, Format: "skill", Project: false})
		if err != nil {
			catalog.Warnings = append(catalog.Warnings, fmt.Sprintf("skipping %s: %v", rel, err))
			return nil
		}
		skillEntry := marketplaceEntryFromSkill(skill, rel, resolved)
		skillEntry.Bundle = bundleBySkill[cleanMarketplacePath(rel)]
		skillEntry.License = readMarketplaceLicense(skillDir)
		skillEntry.HasScripts, skillEntry.HasAssets = inspectMarketplaceSkillDir(skillDir)
		skillEntry.Warnings = marketplaceEntryWarnings(skillEntry)
		catalog.Skills = append(catalog.Skills, skillEntry)
		return nil
	})
	if err != nil {
		return MarketplaceCatalog{}, err
	}
	sort.Slice(catalog.Skills, func(i, j int) bool {
		if catalog.Skills[i].Bundle != catalog.Skills[j].Bundle {
			return catalog.Skills[i].Bundle < catalog.Skills[j].Bundle
		}
		if !strings.EqualFold(catalog.Skills[i].Name, catalog.Skills[j].Name) {
			return strings.ToLower(catalog.Skills[i].Name) < strings.ToLower(catalog.Skills[j].Name)
		}
		return catalog.Skills[i].Path < catalog.Skills[j].Path
	})
	if len(catalog.Skills) == 0 {
		catalog.Warnings = append(catalog.Warnings, "no SKILL.md files found")
	}
	catalog.Warnings = dedupeStrings(catalog.Warnings)
	return catalog, nil
}

// marketplaceEntryFromSkill implements the marketplace entry from skill operation.
func marketplaceEntryFromSkill(skill Skill, rel string, resolved repositoryRef) MarketplaceSkillEntry {
	name := strings.TrimSpace(skill.Name)
	if name == "" {
		name = filepath.Base(rel)
	}
	slug := slugify(name)
	if slug == "" {
		slug = slugify(filepath.Base(rel))
	}
	return MarketplaceSkillEntry{
		ID:          resolved.Repository + "@" + resolved.Ref + ":" + rel,
		Name:        name,
		Slug:        slug,
		Description: skill.Description,
		Repository:  resolved.Repository,
		Ref:         resolved.Ref,
		Path:        rel,
	}
}

// parseClaudePluginMarketplace implements the parse claude plugin marketplace operation.
func parseClaudePluginMarketplace(data []byte) ([]MarketplaceSkillBundle, error) {
	var raw struct {
		Plugins []struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Source      string   `json:"source"`
			Strict      bool     `json:"strict"`
			Skills      []string `json:"skills"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	bundles := make([]MarketplaceSkillBundle, 0, len(raw.Plugins))
	for _, plugin := range raw.Plugins {
		bundle := MarketplaceSkillBundle{
			Name:        strings.TrimSpace(plugin.Name),
			Description: strings.TrimSpace(plugin.Description),
			Source:      strings.TrimSpace(plugin.Source),
			Strict:      plugin.Strict,
			Skills:      make([]string, 0, len(plugin.Skills)),
		}
		for _, skill := range plugin.Skills {
			bundle.Skills = append(bundle.Skills, cleanMarketplacePath(skill))
		}
		if bundle.Name != "" || len(bundle.Skills) > 0 {
			bundles = append(bundles, bundle)
		}
	}
	return bundles, nil
}

// readMarketplaceLicense implements the read marketplace license operation.
func readMarketplaceLicense(skillDir string) string {
	for _, name := range []string{"LICENSE.txt", "LICENSE", "LICENSE.md"} {
		data, err := os.ReadFile(filepath.Join(skillDir, name))
		if err != nil {
			continue
		}
		license := strings.TrimSpace(string(data))
		if len(license) > 240 {
			license = strings.TrimSpace(license[:240]) + "..."
		}
		return license
	}
	return ""
}

// inspectMarketplaceSkillDir implements the inspect marketplace skill dir operation.
func inspectMarketplaceSkillDir(skillDir string) (bool, bool) {
	hasScripts := false
	hasAssets := false
	_ = filepath.WalkDir(skillDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || path == skillDir {
			return nil
		}
		name := strings.ToLower(entry.Name())
		if entry.IsDir() {
			switch name {
			case "scripts":
				hasScripts = true
			case "reference", "references", "examples", "assets", "templates":
				hasAssets = true
			case ".git", "node_modules", "__pycache__":
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		switch ext {
		case ".py", ".sh", ".js", ".ts", ".tsx", ".jsx", ".rb", ".go", ".rs":
			hasScripts = true
		}
		if name == "package.json" || name == "requirements.txt" || name == "pyproject.toml" {
			hasScripts = true
		}
		return nil
	})
	return hasScripts, hasAssets
}

// marketplaceEntryWarnings implements the marketplace entry warnings operation.
func marketplaceEntryWarnings(entry MarketplaceSkillEntry) []string {
	var warnings []string
	if entry.HasScripts {
		warnings = append(warnings, "contains executable scripts or dependency files; review before running agent-generated commands")
	}
	if strings.TrimSpace(entry.Description) == "" {
		warnings = append(warnings, "missing SKILL.md description frontmatter")
	}
	return warnings
}

// writeMarketplaceOrigin implements the write marketplace origin operation.
func writeMarketplaceOrigin(targetDir string, catalog MarketplaceCatalog, entry MarketplaceSkillEntry) error {
	origin := map[string]any{
		"source":      catalog.Source,
		"repository":  catalog.Repository,
		"ref":         catalog.Ref,
		"path":        entry.Path,
		"bundle":      entry.Bundle,
		"installedAt": time.Now().UTC().Format(time.RFC3339),
	}
	data, err := json.MarshalIndent(origin, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(targetDir, ".tastecode-origin.json"), append(data, '\n'), 0o644)
}

type repositoryRef struct {
	Repository string
	Ref        string
	Source     string
}

// MarketplaceService.materializeRepository implements the materialize repository operation for
// the MarketplaceService receiver.
func (s MarketplaceService) materializeRepository(repository string, ref string) (string, func(), repositoryRef, error) {
	repository = strings.TrimSpace(repository)
	if repository == "" {
		return "", func() {}, repositoryRef{}, fmt.Errorf("repository is required")
	}
	if strings.TrimSpace(ref) == "" {
		ref = defaultSkillMarketplaceRef
	}
	if local, ok := s.resolveTasteCodeSkillsCollection(repository); ok {
		return local, func() {}, repositoryRef{Repository: tasteCodeSkillsCollectionRepository, Ref: "bundled", Source: "tastecode"}, nil
	}
	if local, label, ok := resolveLocalMarketplaceRepository(repository); ok {
		return local, func() {}, repositoryRef{Repository: label, Ref: ref, Source: "local"}, nil
	}
	owner, repo, err := parseGitHubRepository(repository)
	if err != nil {
		return "", func() {}, repositoryRef{}, err
	}
	tmp, err := os.MkdirTemp("", "tastecode-skills-marketplace-*")
	if err != nil {
		return "", func() {}, repositoryRef{}, err
	}
	cleanup := func() { _ = os.RemoveAll(tmp) }
	root, err := s.downloadGitHubArchive(owner, repo, ref, tmp)
	if err != nil {
		cleanup()
		return "", func() {}, repositoryRef{}, err
	}
	return root, cleanup, repositoryRef{Repository: owner + "/" + repo, Ref: ref, Source: "github"}, nil
}

// MarketplaceService.resolveTasteCodeSkillsCollection implements the resolve taste code skills
// collection operation for the MarketplaceService receiver.
func (s MarketplaceService) resolveTasteCodeSkillsCollection(repository string) (string, bool) {
	normalized := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(repository, ".git")))
	normalized = strings.TrimPrefix(normalized, "https://github.com/")
	normalized = strings.TrimPrefix(normalized, "http://github.com/")
	normalized = strings.Trim(normalized, "/")
	if normalized != tasteCodeSkillsCollectionRepository {
		return "", false
	}
	for _, base := range NewService(s.workspace).bundledSkillBaseDirs() {
		for _, candidate := range []string{
			filepath.Join(base, "plugins", "tastecode", "assets", "skills"),
			filepath.Join(base, "plugins", "AutoByTaste", "assets", "skills"),
			filepath.Join(base, "assets", "skills"),
		} {
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				return filepath.Clean(candidate), true
			}
		}
	}
	return "", false
}

// resolveLocalMarketplaceRepository implements the resolve local marketplace repository operation.
func resolveLocalMarketplaceRepository(repository string) (string, string, bool) {
	if strings.HasPrefix(repository, "file://") {
		u, err := url.Parse(repository)
		if err != nil {
			return "", "", false
		}
		path, err := url.PathUnescape(u.Path)
		if err != nil {
			return "", "", false
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return filepath.Clean(path), "file://" + filepath.Clean(path), true
		}
		return "", "", false
	}
	if strings.HasPrefix(repository, ".") || filepath.IsAbs(repository) {
		path := repository
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return filepath.Clean(path), filepath.Clean(path), true
		}
	}
	return "", "", false
}

// parseGitHubRepository implements the parse git hub repository operation.
func parseGitHubRepository(repository string) (string, string, error) {
	repository = strings.TrimSpace(strings.TrimSuffix(repository, ".git"))
	if strings.HasPrefix(repository, "https://github.com/") || strings.HasPrefix(repository, "http://github.com/") {
		u, err := url.Parse(repository)
		if err != nil {
			return "", "", err
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 {
			return parts[0], strings.TrimSuffix(parts[1], ".git"), nil
		}
	}
	parts := strings.Split(strings.Trim(repository, "/"), "/")
	if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
		return parts[0], parts[1], nil
	}
	return "", "", fmt.Errorf("repository must be a local path, file:// URL, GitHub URL, or owner/name")
}

// MarketplaceService.downloadGitHubArchive implements the download git hub archive operation
// for the MarketplaceService receiver.
func (s MarketplaceService) downloadGitHubArchive(owner, repo, ref, dst string) (string, error) {
	archiveURL := fmt.Sprintf("https://codeload.github.com/%s/%s/zip/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(ref))
	resp, err := s.client.Get(archiveURL)
	if err != nil {
		return "", fmt.Errorf("download GitHub archive: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download GitHub archive: %s", resp.Status)
	}
	archivePath := filepath.Join(dst, "repo.zip")
	out, err := os.Create(archivePath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, io.LimitReader(resp.Body, 100<<20)); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	root, err := unzipMarketplaceArchive(archivePath, filepath.Join(dst, "repo"))
	if err != nil {
		return "", err
	}
	return root, nil
}

// unzipMarketplaceArchive implements the unzip marketplace archive operation.
func unzipMarketplaceArchive(archivePath string, dst string) (string, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	var top string
	for _, file := range reader.File {
		name := filepath.Clean(file.Name)
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return "", fmt.Errorf("unsafe archive path %s", file.Name)
		}
		parts := strings.Split(filepath.ToSlash(name), "/")
		if len(parts) > 0 && parts[0] != "" && top == "" {
			top = parts[0]
		}
		target := filepath.Join(dst, name)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, file.FileInfo().Mode().Perm()); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		in, err := file.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.FileInfo().Mode().Perm())
		if err != nil {
			_ = in.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, in)
		closeInErr := in.Close()
		closeOutErr := out.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeInErr != nil {
			return "", closeInErr
		}
		if closeOutErr != nil {
			return "", closeOutErr
		}
	}
	if top != "" {
		candidate := filepath.Join(dst, top)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return dst, nil
}

// cleanMarketplacePath implements the clean marketplace path operation.
func cleanMarketplacePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "./")
	path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
	path = strings.Trim(path, "/")
	if path == "." {
		return ""
	}
	return path
}

// ensureMarketplaceChild implements the ensure marketplace child operation.
func ensureMarketplaceChild(root, target string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil {
		return err
	}
	if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("refusing to access unmanaged marketplace path %s", target)
	}
	return nil
}

// dedupeStrings implements the dedupe strings operation.
func dedupeStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
