// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"regexp"
	"strings"
	"time"

	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
)

type AutoByTasteourceType string

type AutoByTasteGate string

type AutoByTastetatus string

type AutoByTasteMilestone string

type AutoByTasteMode string

type AutoByTasteWorkflowStage string

const (
	AutoByTasteourceBundled AutoByTasteourceType = "bundled"

	AutoByTasteGateBrainstorming AutoByTasteGate = "brainstorming_hard_gate"

	AutoByTastetatusInactive           AutoByTastetatus = "inactive"
	AutoByTastetatusActive             AutoByTastetatus = "active"
	AutoByTastetatusAwaitingUserReview AutoByTastetatus = "awaiting_user_review"
	AutoByTastetatusCleared            AutoByTastetatus = "cleared"

	MilestoneContextExplored             AutoByTasteMilestone = "context_explored"
	MilestoneVisualCompanionDecided      AutoByTasteMilestone = "visual_companion_decided"
	MilestoneClarifyingQuestionsComplete AutoByTasteMilestone = "clarifying_questions_complete"
	MilestoneApproachesProposed          AutoByTasteMilestone = "approaches_proposed"
	MilestoneDesignApproved              AutoByTasteMilestone = "design_approved"
	MilestoneSpecWritten                 AutoByTasteMilestone = "spec_written"
	MilestoneSpecCommitted               AutoByTasteMilestone = "spec_committed"
	MilestoneSpecSelfReviewed            AutoByTasteMilestone = "spec_self_reviewed"
	MilestoneUserReviewApproved          AutoByTasteMilestone = "user_review_approved"
	MilestoneWritingPlansReady           AutoByTasteMilestone = "writing_plans_ready"

	AutoByTasteModeSkill       AutoByTasteMode = "skill"
	AutoByTasteModeTransformer AutoByTasteMode = "transformer"

	AutoByTastetageSpec           AutoByTasteWorkflowStage = "spec"
	AutoByTastetagePlanning       AutoByTasteWorkflowStage = "planning"
	AutoByTastetageImplementation AutoByTasteWorkflowStage = "implementation"
	AutoByTastetageReview         AutoByTasteWorkflowStage = "review"
	AutoByTastetageDebugging      AutoByTasteWorkflowStage = "debugging"
	AutoByTastetageVerification   AutoByTasteWorkflowStage = "verification"
	AutoByTastetageFinished       AutoByTasteWorkflowStage = "finished"
)

var brainstormingMilestones = []AutoByTasteMilestone{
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

type AutoByTastetate struct {
	Active            bool                         `json:"active"`
	Skill             string                       `json:"skill,omitempty"`
	SourceType        AutoByTasteourceType         `json:"source_type,omitempty"`
	SourcePath        string                       `json:"source_path,omitempty"`
	Gate              AutoByTasteGate               `json:"gate,omitempty"`
	Mode              AutoByTasteMode               `json:"mode,omitempty"`
	Requirement       string                       `json:"requirement,omitempty"`
	AutoClearSpecGate bool                         `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     AutoByTasteWorkflowStage      `json:"workflow_stage,omitempty"`
	SelectedSkills    []string                     `json:"selected_skills,omitempty"`
	Status            AutoByTastetatus             `json:"status"`
	Blocked           bool                         `json:"blocked"`
	Milestones        map[AutoByTasteMilestone]bool `json:"milestones,omitempty"`
	NextRequired      string                       `json:"next_required,omitempty"`
	SpecPath          string                       `json:"spec_path,omitempty"`
	SpecCommit        string                       `json:"spec_commit,omitempty"`
	Message           string                       `json:"message,omitempty"`
	ActivatedAtMS     uint64                       `json:"activated_at_ms,omitempty"`
	UpdatedAtMS       uint64                       `json:"updated_at_ms,omitempty"`
	Degraded          bool                         `json:"degraded,omitempty"`
	DegradedReason    string                       `json:"degraded_reason,omitempty"`
}

type AutoByTastePublicStatus = AutoByTastetate

type AutoByTasteBlockResult struct {
	Blocked      bool   `json:"blocked"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message,omitempty"`
	NextRequired string `json:"next_required,omitempty"`
}

// NewBundledBrainstormingAutoByTastetate constructs and returns bundled brainstorming
// AutoByTaste state.
func NewBundledBrainstormingAutoByTastetate() AutoByTastetate {
	now := uint64(time.Now().UnixMilli())
	state := AutoByTastetate{
		Active:        true,
		Skill:         "brainstorming",
		SourceType:    AutoByTasteourceBundled,
		SourcePath:    "plugins/AutoByTaste/assets/skills/brainstorming/SKILL.md",
		Gate:          AutoByTasteGateBrainstorming,
		Status:        AutoByTastetatusActive,
		Blocked:       true,
		Milestones:    map[AutoByTasteMilestone]bool{},
		NextRequired:  string(MilestoneContextExplored),
		Message:       "AutoByTaste brainstorming gate active; implementation is blocked until the spec is written, committed, self-reviewed, and approved.",
		ActivatedAtMS: now,
		UpdatedAtMS:   now,
	}
	for _, milestone := range brainstormingMilestones {
		state.Milestones[milestone] = false
	}
	return state
}

// NewTransformerAutoByTastetate constructs and returns transformer AutoByTaste state.
func NewTransformerAutoByTastetate(requirement string) AutoByTastetate {
	state := NewBundledBrainstormingAutoByTastetate()
	state.Mode = AutoByTasteModeTransformer
	state.Requirement = strings.TrimSpace(requirement)
	state.AutoClearSpecGate = true
	state.WorkflowStage = AutoByTastetageSpec
	state.SelectedSkills = []string{
		"using-AutoByTaste",
		"brainstorming",
		"writing-plans",
		"test-driven-development",
		"requesting-code-review",
		"receiving-code-review",
		"systematic-debugging",
		"verification-before-completion",
		"finishing-a-development-branch",
	}
	state.Message = "Transformer mode active; the final spec-review gate will auto-clear after spec commit and self-review."
	return state
}

// AutoByTastetate.IsActive reports whether active for the AutoByTastetate receiver.
func (s AutoByTastetate) IsActive() bool {
	return s.Active && s.Status != AutoByTastetatusInactive && s.Status != AutoByTastetatusCleared
}

// AutoByTastetate.PublicStatus implements the public status operation for the AutoByTastetate
// receiver.
func (s AutoByTastetate) PublicStatus() AutoByTastePublicStatus {
	if s.Status == "" {
		s.Status = AutoByTastetatusInactive
	}
	return s
}

// AutoByTastetate.MarkMilestone implements the mark milestone operation for the
// AutoByTastetate receiver.
func (s *AutoByTastetate) MarkMilestone(milestone AutoByTasteMilestone) {
	if s == nil || !s.Active {
		return
	}
	if s.Milestones == nil {
		s.Milestones = map[AutoByTasteMilestone]bool{}
	}
	s.Milestones[milestone] = true
	s.UpdatedAtMS = uint64(time.Now().UnixMilli())
	s.recomputeBrainstormingGate()
}

// AutoByTastetate.MilestoneComplete implements the milestone complete operation for the
// AutoByTastetate receiver.
func (s AutoByTastetate) MilestoneComplete(milestone AutoByTasteMilestone) bool {
	return s.Milestones != nil && s.Milestones[milestone]
}

// AutoByTastetate.transformerSpecReadyForAutoClear implements the transformer spec ready for
// auto clear operation for the AutoByTastetate receiver.
func (s AutoByTastetate) transformerSpecReadyForAutoClear() bool {
	return s.Mode == AutoByTasteModeTransformer &&
		s.AutoClearSpecGate &&
		s.MilestoneComplete(MilestoneSpecWritten) &&
		s.MilestoneComplete(MilestoneSpecCommitted) &&
		s.MilestoneComplete(MilestoneSpecSelfReviewed)
}

// AutoByTastetate.recomputeBrainstormingGate implements the recompute brainstorming gate
// operation for the AutoByTastetate receiver.
func (s *AutoByTastetate) recomputeBrainstormingGate() {
	if s.Gate != AutoByTasteGateBrainstorming {
		return
	}
	if s.transformerSpecReadyForAutoClear() {
		if s.Milestones == nil {
			s.Milestones = map[AutoByTasteMilestone]bool{}
		}
		s.Milestones[MilestoneUserReviewApproved] = true
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = AutoByTastetatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.WorkflowStage = AutoByTastetagePlanning
		s.Message = "Transformer mode auto-cleared the spec gate; writing-plans is allowed."
		return
	}
	if s.MilestoneComplete(MilestoneUserReviewApproved) {
		if s.Milestones == nil {
			s.Milestones = map[AutoByTasteMilestone]bool{}
		}
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = AutoByTastetatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.Message = "AutoByTaste brainstorming gate cleared; writing-plans is allowed."
		return
	}
	if s.MilestoneComplete(MilestoneSpecCommitted) && s.MilestoneComplete(MilestoneSpecSelfReviewed) {
		s.Status = AutoByTastetatusAwaitingUserReview
		s.Blocked = true
		s.NextRequired = string(MilestoneUserReviewApproved)
		s.Message = "Waiting for user review approval of the committed AutoByTaste spec."
		return
	}
	s.Status = AutoByTastetatusActive
	s.Blocked = true
	for _, milestone := range brainstormingMilestones {
		if !s.MilestoneComplete(milestone) {
			s.NextRequired = string(milestone)
			return
		}
	}
}

var implementationIntentPattern = regexp.MustCompile("(?i)(i['’]?ll|i will|let me|now)\\s+(implement|edit|modify|create|write code|patch|scaffold|build)|```diff|git apply|cat >|apply_patch")

var AutoByTastepecPathPattern = regexp.MustCompile(`(?:^|[\"\s])((?:\.?/?[A-Za-z0-9._-]+/)*docs/AutoByTaste/specs/[A-Za-z0-9._-]+-design\.md)`)
var gitCommitHashPattern = regexp.MustCompile(`(?i)\[[^\]]*\s([0-9a-f]{7,40})\]|\b([0-9a-f]{7,40})\b`)
var approvalTextPattern = regexp.MustCompile(`(?i)\b(approved|approve|looks good|lgtm|yes[,! ]+proceed|proceed|ship it)\b`)

// AutoByTastetate.InferFromToolResult infers from tool result for the AutoByTastetate receiver.
func (s *AutoByTastetate) InferFromToolResult(toolName, input, output string) bool {
	if s == nil || !s.IsActive() {
		return false
	}
	changed := false
	name := strings.ToLower(strings.TrimSpace(toolName))
	combined := strings.Join([]string{input, output}, "\n")
	if (name == "write_file" || name == "edit_file") && strings.Contains(combined, "docs/AutoByTaste/specs/") {
		if path := extractAutoByTastepecPath(combined); path != "" {
			s.SpecPath = path
		}
		if !s.MilestoneComplete(MilestoneSpecWritten) {
			s.MarkMilestone(MilestoneSpecWritten)
			changed = true
		}
	}
	if name == "bash" {
		lower := strings.ToLower(combined)
		if strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/AutoByTaste/specs/") {
			if path := extractAutoByTastepecPath(combined); path != "" {
				s.SpecPath = path
			}
			if hash := extractGitCommitHash(output); hash != "" {
				s.SpecCommit = hash
			}
			if !s.MilestoneComplete(MilestoneSpecCommitted) {
				s.MarkMilestone(MilestoneSpecCommitted)
				changed = true
			}
		}
		if strings.Contains(lower, "self-review") || strings.Contains(lower, "no placeholder issues found") || strings.Contains(lower, "completeness scan") {
			if !s.MilestoneComplete(MilestoneSpecSelfReviewed) {
				s.MarkMilestone(MilestoneSpecSelfReviewed)
				changed = true
			}
		}
	}
	if changed {
		s.UpdatedAtMS = uint64(time.Now().UnixMilli())
	}
	return changed
}

// AutoByTastetate.InferFromUserText infers from user text for the AutoByTastetate receiver.
func (s *AutoByTastetate) InferFromUserText(text string) bool {
	if s == nil || !s.IsActive() || strings.TrimSpace(text) == "" {
		return false
	}
	if !s.MilestoneComplete(MilestoneSpecWritten) || !s.MilestoneComplete(MilestoneSpecCommitted) || !s.MilestoneComplete(MilestoneSpecSelfReviewed) {
		return false
	}
	if !approvalTextPattern.MatchString(text) {
		return false
	}
	s.MarkMilestone(MilestoneUserReviewApproved)
	return true
}

// extractAutoByTastepecPath implements the extract AutoByTaste spec path operation.
func extractAutoByTastepecPath(text string) string {
	match := AutoByTastepecPathPattern.FindStringSubmatch(text)
	if len(match) < 2 {
		return ""
	}
	path := strings.Trim(match[1], "\"'`.,;:()[]{}")
	path = strings.TrimPrefix(path, "./")
	return path
}

// extractGitCommitHash implements the extract git commit hash operation.
func extractGitCommitHash(text string) string {
	match := gitCommitHashPattern.FindStringSubmatch(text)
	for i := 1; i < len(match); i++ {
		if match[i] != "" {
			return match[i]
		}
	}
	return ""
}

// AutoByTastetate.CheckAssistantText implements the check assistant text operation for the
// AutoByTastetate receiver.
func (s AutoByTastetate) CheckAssistantText(text string) AutoByTasteBlockResult {
	if !s.IsActive() || !s.Blocked || strings.TrimSpace(text) == "" {
		return AutoByTasteBlockResult{}
	}
	if implementationIntentPattern.MatchString(text) {
		return AutoByTasteBlockResult{
			Blocked:      true,
			Reason:       "AutoByTaste_gate_active",
			Message:      "Implementation is blocked by the active brainstorming AutoByTaste gate.",
			NextRequired: s.NextRequired,
		}
	}
	return AutoByTasteBlockResult{}
}

// AutoByTastetate.CheckToolAllowed implements the check tool allowed operation for the
// AutoByTastetate receiver.
func (s AutoByTastetate) CheckToolAllowed(toolName, input string, activeModes ...PermissionMode) AutoByTasteBlockResult {
	for _, mode := range activeModes {
		if mode == PermissionDangerFull || mode == PermissionAllow {
			return AutoByTasteBlockResult{}
		}
	}
	if !s.IsActive() || !s.Blocked {
		return AutoByTasteBlockResult{}
	}
	name := strings.ToLower(strings.TrimSpace(toolName))
	if isAllowedBrainstormingTool(name, input) {
		return AutoByTasteBlockResult{}
	}
	if isImplementationTool(name) {
		return AutoByTasteBlockResult{
			Blocked:      true,
			Reason:       "AutoByTaste_gate_active",
			Message:      "Tool execution is blocked by the active brainstorming AutoByTaste gate.",
			NextRequired: s.NextRequired,
		}
	}
	return AutoByTasteBlockResult{}
}

// isImplementationTool implements the is implementation tool operation.
func isImplementationTool(name string) bool {
	switch name {
	case "write_file", "edit_file", "notebook_edit", "bash", "powershell", "cmd", "agent", "team_create", "autonomous", "automation", "task_create", "run_task_packet", "worker_create":
		return true
	default:
		return false
	}
}

// isAllowedBrainstormingTool implements the is allowed brainstorming tool operation.
func isAllowedBrainstormingTool(name, input string) bool {
	switch name {
	case "todo_write", "read_file", "grep_search", "glob_search", "web_fetch", "web_search":
		return true
	case "write_file", "edit_file":
		return strings.Contains(input, "docs/AutoByTaste/specs/") && strings.Contains(input, "-design.md")
	case "bash":
		lower := strings.ToLower(input)
		return strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/AutoByTaste/specs/")
	default:
		return false
	}
}

// AutoByTastetate.ToSessionState implements the to session state operation for the
// AutoByTastetate receiver.
func (s AutoByTastetate) ToSessionState() *sessionpkg.AutoByTastetate {
	milestones := map[string]bool{}
	for key, value := range s.Milestones {
		milestones[string(key)] = value
	}
	return &sessionpkg.AutoByTastetate{
		Active:            s.Active,
		Skill:             s.Skill,
		SourceType:        string(s.SourceType),
		SourcePath:        s.SourcePath,
		Gate:              string(s.Gate),
		Mode:              string(s.Mode),
		Requirement:       s.Requirement,
		AutoClearSpecGate: s.AutoClearSpecGate,
		WorkflowStage:     string(s.WorkflowStage),
		SelectedSkills:    append([]string(nil), s.SelectedSkills...),
		Status:            string(s.Status),
		Blocked:           s.Blocked,
		Milestones:        milestones,
		NextRequired:      s.NextRequired,
		SpecPath:          s.SpecPath,
		SpecCommit:        s.SpecCommit,
		Message:           s.Message,
		ActivatedAtMS:     s.ActivatedAtMS,
		UpdatedAtMS:       s.UpdatedAtMS,
		Degraded:          s.Degraded,
		DegradedReason:    s.DegradedReason,
	}
}

// AutoByTastetateFromSession implements the AutoByTaste state from session operation.
func AutoByTastetateFromSession(in *sessionpkg.AutoByTastetate) AutoByTastetate {
	if in == nil {
		return AutoByTastetate{Status: AutoByTastetatusInactive}
	}
	milestones := map[AutoByTasteMilestone]bool{}
	for key, value := range in.Milestones {
		milestones[AutoByTasteMilestone(key)] = value
	}
	status := AutoByTastetatus(in.Status)
	if status == "" {
		status = AutoByTastetatusInactive
	}
	return AutoByTastetate{
		Active:            in.Active,
		Skill:             in.Skill,
		SourceType:        AutoByTasteourceType(in.SourceType),
		SourcePath:        in.SourcePath,
		Gate:              AutoByTasteGate(in.Gate),
		Mode:              AutoByTasteMode(in.Mode),
		Requirement:       in.Requirement,
		AutoClearSpecGate: in.AutoClearSpecGate,
		WorkflowStage:     AutoByTasteWorkflowStage(in.WorkflowStage),
		SelectedSkills:    append([]string(nil), in.SelectedSkills...),
		Status:            status,
		Blocked:           in.Blocked,
		Milestones:        milestones,
		NextRequired:      in.NextRequired,
		SpecPath:          in.SpecPath,
		SpecCommit:        in.SpecCommit,
		Message:           in.Message,
		ActivatedAtMS:     in.ActivatedAtMS,
		UpdatedAtMS:       in.UpdatedAtMS,
		Degraded:          in.Degraded,
		DegradedReason:    in.DegradedReason,
	}
}
