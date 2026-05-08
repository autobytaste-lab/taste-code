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

func NewProjectService(repo ProjectRepository, clock Clock) *ProjectService {
	if clock == nil {
		clock = time.Now
	}
	return &ProjectService{repo: repo, clock: clock}
}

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
	candidate := filepath.Join(project.WorkspacePath, cleanRel)
	rel, err := filepath.Rel(project.WorkspacePath, candidate)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("path escapes project boundary")
	}
	return candidate, nil
}
