// Package git provides Git-aware helpers used by the runtime for lane isolation,
// branch-lock collision detection, stale-branch analysis, and system-prompt context injection.
//
// # File layout
//
//   branch_lock.go    — BranchLockIntent / DetectBranchLockCollisions: finds overlapping lane intents on the same branch
//   context.go        — Context / CommitEntry: gathers branch name, recent commits, staged files for system-prompt injection
//   stale_branch.go   — BranchFreshness / StaleBranchInfo: determines if a feature branch has fallen behind its base
//   workflow.go       — Engine: lane-based git workflow operations (branch creation, checkout, commit, push)
package git
