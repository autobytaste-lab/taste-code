package runtime

import (
	"regexp"
	"strings"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

type SuperpowerSourceType string

type SuperpowerGate string

type SuperpowerStatus string

type SuperpowerMilestone string

const (
	SuperpowerSourceBundled SuperpowerSourceType = "bundled"

	SuperpowerGateBrainstorming SuperpowerGate = "brainstorming_hard_gate"

	SuperpowerStatusInactive           SuperpowerStatus = "inactive"
	SuperpowerStatusActive             SuperpowerStatus = "active"
	SuperpowerStatusAwaitingUserReview SuperpowerStatus = "awaiting_user_review"
	SuperpowerStatusCleared            SuperpowerStatus = "cleared"

	MilestoneContextExplored             SuperpowerMilestone = "context_explored"
	MilestoneVisualCompanionDecided      SuperpowerMilestone = "visual_companion_decided"
	MilestoneClarifyingQuestionsComplete SuperpowerMilestone = "clarifying_questions_complete"
	MilestoneApproachesProposed          SuperpowerMilestone = "approaches_proposed"
	MilestoneDesignApproved              SuperpowerMilestone = "design_approved"
	MilestoneSpecWritten                 SuperpowerMilestone = "spec_written"
	MilestoneSpecCommitted               SuperpowerMilestone = "spec_committed"
	MilestoneSpecSelfReviewed            SuperpowerMilestone = "spec_self_reviewed"
	MilestoneUserReviewApproved          SuperpowerMilestone = "user_review_approved"
	MilestoneWritingPlansReady           SuperpowerMilestone = "writing_plans_ready"
)

var brainstormingMilestones = []SuperpowerMilestone{
	MilestoneContextExplored,
	MilestoneVisualCompanionDecided,
	MilestoneClarifyingQuestionsComplete,
	MilestoneApproachesProposed,
	MilestoneDesignApproved,
	MilestoneSpecWritten,
	MilestoneSpecCommitted,
	MilestoneSpecSelfReviewed,
	MilestoneUserReviewApproved,
	MilestoneWritingPlansReady,
}

type SuperpowerState struct {
	Active         bool                         `json:"active"`
	Skill          string                       `json:"skill,omitempty"`
	SourceType     SuperpowerSourceType         `json:"source_type,omitempty"`
	SourcePath     string                       `json:"source_path,omitempty"`
	Gate           SuperpowerGate               `json:"gate,omitempty"`
	Status         SuperpowerStatus             `json:"status"`
	Blocked        bool                         `json:"blocked"`
	Milestones     map[SuperpowerMilestone]bool `json:"milestones,omitempty"`
	NextRequired   string                       `json:"next_required,omitempty"`
	SpecPath       string                       `json:"spec_path,omitempty"`
	SpecCommit     string                       `json:"spec_commit,omitempty"`
	Message        string                       `json:"message,omitempty"`
	ActivatedAtMS  uint64                       `json:"activated_at_ms,omitempty"`
	UpdatedAtMS    uint64                       `json:"updated_at_ms,omitempty"`
	Degraded       bool                         `json:"degraded,omitempty"`
	DegradedReason string                       `json:"degraded_reason,omitempty"`
}

type SuperpowerPublicStatus = SuperpowerState

type SuperpowerBlockResult struct {
	Blocked      bool   `json:"blocked"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message,omitempty"`
	NextRequired string `json:"next_required,omitempty"`
}

func NewBundledBrainstormingSuperpowerState() SuperpowerState {
	now := uint64(time.Now().UnixMilli())
	state := SuperpowerState{
		Active:        true,
		Skill:         "brainstorming",
		SourceType:    SuperpowerSourceBundled,
		SourcePath:    "plugins/superpower/assets/skills/brainstorming/SKILL.md",
		Gate:          SuperpowerGateBrainstorming,
		Status:        SuperpowerStatusActive,
		Blocked:       true,
		Milestones:    map[SuperpowerMilestone]bool{},
		NextRequired:  string(MilestoneContextExplored),
		Message:       "Superpower brainstorming gate active; implementation is blocked until the spec is written, committed, self-reviewed, and approved.",
		ActivatedAtMS: now,
		UpdatedAtMS:   now,
	}
	for _, milestone := range brainstormingMilestones {
		state.Milestones[milestone] = false
	}
	return state
}

func (s SuperpowerState) IsActive() bool {
	return s.Active && s.Status != SuperpowerStatusInactive && s.Status != SuperpowerStatusCleared
}

func (s SuperpowerState) PublicStatus() SuperpowerPublicStatus {
	if s.Status == "" {
		s.Status = SuperpowerStatusInactive
	}
	return s
}

func (s *SuperpowerState) MarkMilestone(milestone SuperpowerMilestone) {
	if s == nil || !s.Active {
		return
	}
	if s.Milestones == nil {
		s.Milestones = map[SuperpowerMilestone]bool{}
	}
	s.Milestones[milestone] = true
	s.UpdatedAtMS = uint64(time.Now().UnixMilli())
	s.recomputeBrainstormingGate()
}

func (s SuperpowerState) MilestoneComplete(milestone SuperpowerMilestone) bool {
	return s.Milestones != nil && s.Milestones[milestone]
}

func (s *SuperpowerState) recomputeBrainstormingGate() {
	if s.Gate != SuperpowerGateBrainstorming {
		return
	}
	if s.MilestoneComplete(MilestoneUserReviewApproved) {
		if s.Milestones == nil {
			s.Milestones = map[SuperpowerMilestone]bool{}
		}
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = SuperpowerStatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.Message = "Superpower brainstorming gate cleared; writing-plans is allowed."
		return
	}
	if s.MilestoneComplete(MilestoneSpecCommitted) && s.MilestoneComplete(MilestoneSpecSelfReviewed) {
		s.Status = SuperpowerStatusAwaitingUserReview
		s.Blocked = true
		s.NextRequired = string(MilestoneUserReviewApproved)
		s.Message = "Waiting for user review approval of the committed Superpower spec."
		return
	}
	s.Status = SuperpowerStatusActive
	s.Blocked = true
	for _, milestone := range brainstormingMilestones {
		if !s.MilestoneComplete(milestone) {
			s.NextRequired = string(milestone)
			return
		}
	}
}

var implementationIntentPattern = regexp.MustCompile("(?i)(i['’]?ll|i will|let me|now)\\s+(implement|edit|modify|create|write code|patch|scaffold|build)|```diff|git apply|cat >|apply_patch")

func (s SuperpowerState) CheckAssistantText(text string) SuperpowerBlockResult {
	if !s.IsActive() || !s.Blocked || strings.TrimSpace(text) == "" {
		return SuperpowerBlockResult{}
	}
	if implementationIntentPattern.MatchString(text) {
		return SuperpowerBlockResult{
			Blocked:      true,
			Reason:       "superpower_gate_active",
			Message:      "Implementation is blocked by the active brainstorming Superpower gate.",
			NextRequired: s.NextRequired,
		}
	}
	return SuperpowerBlockResult{}
}

func (s SuperpowerState) CheckToolAllowed(toolName, input string) SuperpowerBlockResult {
	if !s.IsActive() || !s.Blocked {
		return SuperpowerBlockResult{}
	}
	name := strings.ToLower(strings.TrimSpace(toolName))
	if isAllowedBrainstormingTool(name, input) {
		return SuperpowerBlockResult{}
	}
	if isImplementationTool(name) {
		return SuperpowerBlockResult{
			Blocked:      true,
			Reason:       "superpower_gate_active",
			Message:      "Tool execution is blocked by the active brainstorming Superpower gate.",
			NextRequired: s.NextRequired,
		}
	}
	return SuperpowerBlockResult{}
}

func isImplementationTool(name string) bool {
	switch name {
	case "write_file", "edit_file", "notebook_edit", "bash", "agent", "team_create", "autonomous", "automation", "task_create", "run_task_packet", "worker_create":
		return true
	default:
		return false
	}
}

func isAllowedBrainstormingTool(name, input string) bool {
	switch name {
	case "todo_write", "read_file", "grep_search", "glob_search", "web_fetch", "web_search":
		return true
	case "write_file", "edit_file":
		return strings.Contains(input, "docs/superpowers/specs/") && strings.Contains(input, "-design.md")
	case "bash":
		lower := strings.ToLower(input)
		return strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/superpowers/specs/")
	default:
		return false
	}
}

func (s SuperpowerState) ToSessionState() *sessionpkg.SuperpowerState {
	milestones := map[string]bool{}
	for key, value := range s.Milestones {
		milestones[string(key)] = value
	}
	return &sessionpkg.SuperpowerState{
		Active:         s.Active,
		Skill:          s.Skill,
		SourceType:     string(s.SourceType),
		SourcePath:     s.SourcePath,
		Gate:           string(s.Gate),
		Status:         string(s.Status),
		Blocked:        s.Blocked,
		Milestones:     milestones,
		NextRequired:   s.NextRequired,
		SpecPath:       s.SpecPath,
		SpecCommit:     s.SpecCommit,
		Message:        s.Message,
		ActivatedAtMS:  s.ActivatedAtMS,
		UpdatedAtMS:    s.UpdatedAtMS,
		Degraded:       s.Degraded,
		DegradedReason: s.DegradedReason,
	}
}

func SuperpowerStateFromSession(in *sessionpkg.SuperpowerState) SuperpowerState {
	if in == nil {
		return SuperpowerState{Status: SuperpowerStatusInactive}
	}
	milestones := map[SuperpowerMilestone]bool{}
	for key, value := range in.Milestones {
		milestones[SuperpowerMilestone(key)] = value
	}
	status := SuperpowerStatus(in.Status)
	if status == "" {
		status = SuperpowerStatusInactive
	}
	return SuperpowerState{
		Active:         in.Active,
		Skill:          in.Skill,
		SourceType:     SuperpowerSourceType(in.SourceType),
		SourcePath:     in.SourcePath,
		Gate:           SuperpowerGate(in.Gate),
		Status:         status,
		Blocked:        in.Blocked,
		Milestones:     milestones,
		NextRequired:   in.NextRequired,
		SpecPath:       in.SpecPath,
		SpecCommit:     in.SpecCommit,
		Message:        in.Message,
		ActivatedAtMS:  in.ActivatedAtMS,
		UpdatedAtMS:    in.UpdatedAtMS,
		Degraded:       in.Degraded,
		DegradedReason: in.DegradedReason,
	}
}
