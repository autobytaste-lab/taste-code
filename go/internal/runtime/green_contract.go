// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// GreenLevel enum (TargetedTests → Package → Workspace → MergeReady) defines test coverage depth required before merge. GreenContract specifies minimum level and verification commands per project type.
package runtime

import "fmt"

// GreenLevel represents the depth of test coverage required before merge.
type GreenLevel int

const (
	GreenTargetedTests GreenLevel = iota
	GreenPackage
	GreenWorkspace
	GreenMergeReady
)

// GreenLevel.String returns the string representation used for display and logging.
func (g GreenLevel) String() string {
	switch g {
	case GreenTargetedTests:
		return "targeted_tests"
	case GreenPackage:
		return "package"
	case GreenWorkspace:
		return "workspace"
	case GreenMergeReady:
		return "merge_ready"
	default:
		return fmt.Sprintf("green_level(%d)", g)
	}
}

// GreenContract defines the minimum test coverage level required.
type GreenContract struct {
	RequiredLevel GreenLevel
}

// NewGreenContract creates a contract requiring the given green level.
func NewGreenContract(level GreenLevel) GreenContract {
	return GreenContract{RequiredLevel: level}
}

// Evaluate checks if the observed level satisfies the contract.
func (c GreenContract) Evaluate(observed GreenLevel) GreenContractOutcome {
	if observed >= c.RequiredLevel {
		return GreenContractOutcomeSatisfied{
			RequiredLevel: c.RequiredLevel,
			ObservedLevel: observed,
		}
	}
	return GreenContractOutcomeUnsatisfied{
		RequiredLevel: c.RequiredLevel,
		ObservedLevel: &observed,
	}
}

// IsSatisfiedBy checks if a specific level satisfies the contract.
func (c GreenContract) IsSatisfiedBy(observed GreenLevel) bool {
	return observed >= c.RequiredLevel
}

// GreenContractOutcome is the result of evaluating a green contract.
type GreenContractOutcome interface {
	IsSatisfied() bool
}

// GreenContractOutcomeSatisfied means the required level was met or exceeded.
type GreenContractOutcomeSatisfied struct {
	RequiredLevel GreenLevel
	ObservedLevel GreenLevel
}

// GreenContractOutcomeSatisfied.IsSatisfied reports whether satisfied for the
// GreenContractOutcomeSatisfied receiver.
func (o GreenContractOutcomeSatisfied) IsSatisfied() bool { return true }

// GreenContractOutcomeUnsatisfied means the required level was not met.
type GreenContractOutcomeUnsatisfied struct {
	RequiredLevel GreenLevel
	ObservedLevel *GreenLevel
}

// GreenContractOutcomeUnsatisfied.IsSatisfied reports whether satisfied for the
// GreenContractOutcomeUnsatisfied receiver.
func (o GreenContractOutcomeUnsatisfied) IsSatisfied() bool { return false }
