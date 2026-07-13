// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

type ProjectService struct {
	repo  ProjectRepository
	clock Clock
}

// NewProjectService constructs and returns project service.
func NewProjectService(repo ProjectRepository, clock Clock) *ProjectService {
	if clock == nil {
		clock = time.Now
	}
	return &ProjectService{repo: repo, clock: clock}
}

// ProjectService.OpenProject opens project for the ProjectService receiver.
func (s *ProjectService) OpenProject(ctx context.Context, workspacePath, displayName string) (Project, error) {
	abs, err := filepath.Abs(strings.TrimSpace(workspacePath))
	if err != nil {
		return Project{}, err
	}
	if displayName == "" {
		displayName = filepath.Base(abs)
	}
	now := s.clock().UTC()
	project := Project{
		ID:             ProjectID("proj-" + randomToken(9)),
		WorkspacePath:  abs,
		DisplayName:    displayName,
		Trusted:        true,
		SandboxProfile: SandboxProfileMacOS,
		CreatedAt:      now,
		LastOpenedAt:   now,
	}
	return project, s.repo.SaveProject(ctx, project)
}

// ProjectService.ResolveProjectPath resolves project path for the ProjectService receiver.
func (s *ProjectService) ResolveProjectPath(ctx context.Context, projectID ProjectID, relativePath string) (string, error) {
	project, ok, err := s.repo.GetProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("project not found")
	}
	cleanRel := filepath.Clean(strings.TrimSpace(relativePath))
	if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return "", fmt.Errorf("path escapes project boundary")
	}
	root := filepath.Clean(project.WorkspacePath)
	canonicalRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		canonicalRoot = resolved
	}
	candidate := filepath.Join(root, cleanRel)
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("path escapes project boundary")
	}
	if err := verifyProjectPathWithinBoundary(candidate, canonicalRoot); err != nil {
		return "", err
	}
	return candidate, nil
}

// verifyProjectPathWithinBoundary implements the verify project path within boundary operation.
func verifyProjectPathWithinBoundary(candidate, canonicalRoot string) error {
	if resolved, err := filepath.EvalSymlinks(candidate); err == nil {
		if !gatewayPathWithinBase(resolved, canonicalRoot) {
			return fmt.Errorf("path escapes project boundary")
		}
		return nil
	}

	parent := filepath.Dir(candidate)
	for {
		resolvedParent, err := filepath.EvalSymlinks(parent)
		if err == nil {
			if !gatewayPathWithinBase(resolvedParent, canonicalRoot) {
				return fmt.Errorf("path escapes project boundary")
			}
			return nil
		}
		next := filepath.Dir(parent)
		if next == parent {
			return fmt.Errorf("resolve project path parent: %w", err)
		}
		parent = next
	}
}

// gatewayPathWithinBase implements the gateway path within base operation.
func gatewayPathWithinBase(path, base string) bool {
	cleanPath := filepath.Clean(path)
	cleanBase := filepath.Clean(base)
	if cleanPath == cleanBase {
		return true
	}
	rel, err := filepath.Rel(cleanBase, cleanPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
