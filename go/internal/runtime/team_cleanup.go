package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

func cleanupTeamManagedWorktrees(team Team) []string {
	warnings := []string{}
	for _, agentID := range team.AgentIDs {
		agent, err := tools.LoadAgentManifest(agentID)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("agent %s cleanup skipped: %v", agentID, err))
			continue
		}
		warnings = append(warnings, cleanupManagedAgentWorktree(agent)...)
	}
	return warnings
}

func cleanupManagedAgentWorktree(agent *tools.AgentOutput) []string {
	if agent == nil || !agent.WorkspaceManaged || agent.WorkspaceMode != "git_worktree" || strings.TrimSpace(agent.WorkspaceDir) == "" {
		return nil
	}

	warnings := []string{}
	repo := strings.TrimSpace(agent.WorkspaceRepo)
	if repo == "" {
		repo = strings.TrimSpace(agent.WorkspaceDir)
	}

	if _, err := os.Stat(agent.WorkspaceDir); err == nil {
		cmd := exec.Command("git", "worktree", "remove", "--force", agent.WorkspaceDir)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			warnings = append(warnings, fmt.Sprintf("remove worktree %s failed: %v: %s", agent.WorkspaceDir, err, strings.TrimSpace(string(output))))
		}
	}

	if strings.TrimSpace(agent.WorkspaceBranch) != "" {
		cmd := exec.Command("git", "branch", "-D", agent.WorkspaceBranch)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			text := strings.TrimSpace(string(output))
			if !strings.Contains(text, "not found") && !strings.Contains(text, "branch not found") {
				warnings = append(warnings, fmt.Sprintf("delete branch %s failed: %v: %s", agent.WorkspaceBranch, err, text))
			}
		}
	}

	return warnings
}
