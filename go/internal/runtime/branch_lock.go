// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// BranchLockIntent / BranchLockCollision detect module-level collisions between lane intents on the same branch, preventing multiple lanes from modifying overlapping modules concurrently.
package runtime

import "sort"

type BranchLockIntent struct {
	LaneID   string   `json:"laneId"`
	Branch   string   `json:"branch"`
	Worktree *string  `json:"worktree,omitempty"`
	Modules  []string `json:"modules,omitempty"`
}

type BranchLockCollision struct {
	Branch  string   `json:"branch"`
	Module  string   `json:"module"`
	LaneIDs []string `json:"laneIds"`
}

// DetectBranchLockCollisions finds module-level collisions between intents on the same branch.
func DetectBranchLockCollisions(intents []BranchLockIntent) []BranchLockCollision {
	var collisions []BranchLockCollision

	for i := range intents {
		left := &intents[i]
		for _, right := range intents[i+1:] {
			if left.Branch != right.Branch {
				continue
			}
			overlaps := overlappingModules(left.Modules, right.Modules)
			for _, modName := range overlaps {
				collisions = append(collisions, BranchLockCollision{
					Branch:  left.Branch,
					Module:  modName,
					LaneIDs: []string{left.LaneID, right.LaneID},
				})
			}
		}
	}

	sort.Slice(collisions, func(i, j int) bool {
		if collisions[i].Branch != collisions[j].Branch {
			return collisions[i].Branch < collisions[j].Branch
		}
		if collisions[i].Module != collisions[j].Module {
			return collisions[i].Module < collisions[j].Module
		}
		for k := range collisions[i].LaneIDs {
			if k >= len(collisions[j].LaneIDs) {
				break
			}
			if collisions[i].LaneIDs[k] != collisions[j].LaneIDs[k] {
				return collisions[i].LaneIDs[k] < collisions[j].LaneIDs[k]
			}
		}
		return false
	})

	// Deduplicate
	var deduped []BranchLockCollision
	for i, c := range collisions {
		if i == 0 || !branchLockCollisionEqual(c, collisions[i-1]) {
			deduped = append(deduped, c)
		}
	}
	return deduped
}

// branchLockCollisionEqual implements the branch lock collision equal operation.
func branchLockCollisionEqual(a, b BranchLockCollision) bool {
	if a.Branch != b.Branch || a.Module != b.Module || len(a.LaneIDs) != len(b.LaneIDs) {
		return false
	}
	for i := range a.LaneIDs {
		if a.LaneIDs[i] != b.LaneIDs[i] {
			return false
		}
	}
	return true
}

// overlappingModules implements the overlapping modules operation.
func overlappingModules(left, right []string) []string {
	var overlaps []string
	for _, l := range left {
		for _, r := range right {
			if modulesOverlap(l, r) {
				overlaps = append(overlaps, sharedScope(l, r))
			}
		}
	}
	sort.Strings(overlaps)
	var deduped []string
	for i, m := range overlaps {
		if i == 0 || m != overlaps[i-1] {
			deduped = append(deduped, m)
		}
	}
	return deduped
}

// modulesOverlap implements the modules overlap operation.
func modulesOverlap(left, right string) bool {
	return left == right || startsWithSlash(left, right) || startsWithSlash(right, left)
}

// startsWithSlash implements the starts with slash operation.
func startsWithSlash(prefix, full string) bool {
	return len(full) > len(prefix)+1 && full[:len(prefix)+1] == prefix+"/"
}

// sharedScope implements the shared scope operation.
func sharedScope(left, right string) string {
	if startsWithSlash(right, left) || left == right {
		return right
	}
	return left
}
