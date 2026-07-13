// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BranchLockIntent describes a lane's intent to lock a branch. DetectBranchLockCollisions finds overlapping lane intents on the same branch prefix, returning collision details for resolution.
package git

import (
	"fmt"
	"strings"
)

// BranchLockIntent describes a lane's intent to lock a branch.
type BranchLockIntent struct {
	LaneID     string // The lane requesting the lock
	Prefix     string // Branch prefix (e.g., "claude/lane-a")
	BranchName string // Full branch name
}

// DetectBranchLockCollisions checks if multiple lanes have conflicting branch locks.
func DetectBranchLockCollisions(intents []BranchLockIntent) ([]BranchLockCollision, error) {
	var collisions []BranchLockCollision

	for i := 0; i < len(intents); i++ {
		for j := i + 1; j < len(intents); j++ {
			a := intents[i]
			b := intents[j]

			// Collisions occur when two lanes target the same branch prefix
			if a.Prefix == b.Prefix && a.LaneID != b.LaneID {
				collisions = append(collisions, BranchLockCollision{
					LaneA:   a.LaneID,
					LaneB:   b.LaneID,
					Prefix:  a.Prefix,
					BranchA: a.BranchName,
					BranchB: b.BranchName,
				})
			}
		}
	}

	return collisions, nil
}

// BranchLockCollision represents a detected conflict between two lanes.
type BranchLockCollision struct {
	LaneA   string // First lane ID
	LaneB   string // Second lane ID
	Prefix  string // Shared branch prefix
	BranchA string // Full branch name for lane A
	BranchB string // Full branch name for lane B
}

// String returns a human-readable description of the collision.
func (c BranchLockCollision) String() string {
	return fmt.Sprintf("branch lock collision: lanes %s and %s both target prefix %q (%s vs %s)",
		c.LaneA, c.LaneB, c.Prefix, c.BranchA, c.BranchB)
}

// HasCollisions returns true if any collisions were detected.
func HasCollisions(intents []BranchLockIntent) bool {
	collisions, _ := DetectBranchLockCollisions(intents)
	return len(collisions) > 0
}

// ExtractLanePrefix extracts the lane prefix from a branch name.
// For "claude/lane-a/some-feature", returns "claude/lane-a".
func ExtractLanePrefix(branchName string) string {
	parts := strings.SplitN(branchName, "/", 3)
	if len(parts) >= 2 && parts[0] == "claude" {
		return parts[0] + "/" + parts[1]
	}
	return branchName
}
