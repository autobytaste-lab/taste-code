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

type SuperpowerMode string

type SuperpowerWorkflowStage string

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

	SuperpowerModeSkill       SuperpowerMode = "skill"
	SuperpowerModeTransformer SuperpowerMode = "transformer"

	SuperpowerStageSpec           SuperpowerWorkflowStage = "spec"
	SuperpowerStagePlanning       SuperpowerWorkflowStage = "planning"
	SuperpowerStageImplementation SuperpowerWorkflowStage = "implementation"
	SuperpowerStageReview         SuperpowerWorkflowStage = "review"
	SuperpowerStageDebugging      SuperpowerWorkflowStage = "debugging"
	SuperpowerStageVerification   SuperpowerWorkflowStage = "verification"
	SuperpowerStageFinished       SuperpowerWorkflowStage = "finished"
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
	Active            bool                         `json:"active"`
	Skill             string                       `json:"skill,omitempty"`
	SourceType        SuperpowerSourceType         `json:"source_type,omitempty"`
	SourcePath        string                       `json:"source_path,omitempty"`
	Gate              SuperpowerGate               `json:"gate,omitempty"`
	Mode              SuperpowerMode               `json:"mode,omitempty"`
	Requirement       string                       `json:"requirement,omitempty"`
	AutoClearSpecGate bool                         `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     SuperpowerWorkflowStage      `json:"workflow_stage,omitempty"`
	SelectedSkills    []string                     `json:"selected_skills,omitempty"`
	Status            SuperpowerStatus             `json:"status"`
	Blocked           bool                         `json:"blocked"`
	Milestones        map[SuperpowerMilestone]bool `json:"milestones,omitempty"`
	NextRequired      string                       `json:"next_required,omitempty"`
	SpecPath          string                       `json:"spec_path,omitempty"`
	SpecCommit        string                       `json:"spec_commit,omitempty"`
	Message           string                       `json:"message,omitempty"`
	ActivatedAtMS     uint64                       `json:"activated_at_ms,omitempty"`
	UpdatedAtMS       uint64                       `json:"updated_at_ms,omitempty"`
	Degraded          bool                         `json:"degraded,omitempty"`
	DegradedReason    string                       `json:"degraded_reason,omitempty"`
}

type SuperpowerPublicStatus = SuperpowerState

type SuperpowerBlockResult struct {
	Blocked      bool   `json:"blocked"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message,omitempty"`
	NextRequired string `json:"next_required,omitempty"`
}

// NewBundledBrainstormingSuperpowerState constructs and returns bundled brainstorming
// superpower state.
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

// NewTransformerSuperpowerState constructs and returns transformer superpower state.
func NewTransformerSuperpowerState(requirement string) SuperpowerState {
	state := NewBundledBrainstormingSuperpowerState()
	state.Mode = SuperpowerModeTransformer
	state.Requirement = strings.TrimSpace(requirement)
	state.AutoClearSpecGate = true
	state.WorkflowStage = SuperpowerStageSpec
	state.SelectedSkills = []string{
		"using-superpowers",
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

// SuperpowerState.IsActive reports whether active for the SuperpowerState receiver.
func (s SuperpowerState) IsActive() bool {
	return s.Active && s.Status != SuperpowerStatusInactive && s.Status != SuperpowerStatusCleared
}

// SuperpowerState.PublicStatus implements the public status operation for the SuperpowerState
// receiver.
func (s SuperpowerState) PublicStatus() SuperpowerPublicStatus {
	if s.Status == "" {
		s.Status = SuperpowerStatusInactive
	}
	return s
}

// SuperpowerState.MarkMilestone implements the mark milestone operation for the
// SuperpowerState receiver.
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

// SuperpowerState.MilestoneComplete implements the milestone complete operation for the
// SuperpowerState receiver.
func (s SuperpowerState) MilestoneComplete(milestone SuperpowerMilestone) bool {
	return s.Milestones != nil && s.Milestones[milestone]
}

// SuperpowerState.transformerSpecReadyForAutoClear implements the transformer spec ready for
// auto clear operation for the SuperpowerState receiver.
func (s SuperpowerState) transformerSpecReadyForAutoClear() bool {
	return s.Mode == SuperpowerModeTransformer &&
		s.AutoClearSpecGate &&
		s.MilestoneComplete(MilestoneSpecWritten) &&
		s.MilestoneComplete(MilestoneSpecCommitted) &&
		s.MilestoneComplete(MilestoneSpecSelfReviewed)
}

// SuperpowerState.recomputeBrainstormingGate implements the recompute brainstorming gate
// operation for the SuperpowerState receiver.
func (s *SuperpowerState) recomputeBrainstormingGate() {
	if s.Gate != SuperpowerGateBrainstorming {
		return
	}
	if s.transformerSpecReadyForAutoClear() {
		if s.Milestones == nil {
			s.Milestones = map[SuperpowerMilestone]bool{}
		}
		s.Milestones[MilestoneUserReviewApproved] = true
		s.Milestones[MilestoneWritingPlansReady] = true
		s.Status = SuperpowerStatusCleared
		s.Blocked = false
		s.NextRequired = string(MilestoneWritingPlansReady)
		s.WorkflowStage = SuperpowerStagePlanning
		s.Message = "Transformer mode auto-cleared the spec gate; writing-plans is allowed."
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

var superpowerSpecPathPattern = regexp.MustCompile(`(?:^|[\"\s])((?:\.?/?[A-Za-z0-9._-]+/)*docs/superpowers/specs/[A-Za-z0-9._-]+-design\.md)`)
var gitCommitHashPattern = regexp.MustCompile(`(?i)\[[^\]]*\s([0-9a-f]{7,40})\]|\b([0-9a-f]{7,40})\b`)
var approvalTextPattern = regexp.MustCompile(`(?i)\b(approved|approve|looks good|lgtm|yes[,! ]+proceed|proceed|ship it)\b`)

// SuperpowerState.InferFromToolResult infers from tool result for the SuperpowerState receiver.
func (s *SuperpowerState) InferFromToolResult(toolName, input, output string) bool {
	if s == nil || !s.IsActive() {
		return false
	}
	changed := false
	name := strings.ToLower(strings.TrimSpace(toolName))
	combined := strings.Join([]string{input, output}, "\n")
	if (name == "write_file" || name == "edit_file") && strings.Contains(combined, "docs/superpowers/specs/") {
		if path := extractSuperpowerSpecPath(combined); path != "" {
			s.SpecPath = path
		}
		if !s.MilestoneComplete(MilestoneSpecWritten) {
			s.MarkMilestone(MilestoneSpecWritten)
			changed = true
		}
	}
	if name == "bash" {
		lower := strings.ToLower(combined)
		if strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/superpowers/specs/") {
			if path := extractSuperpowerSpecPath(combined); path != "" {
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

// SuperpowerState.InferFromUserText infers from user text for the SuperpowerState receiver.
func (s *SuperpowerState) InferFromUserText(text string) bool {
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

// extractSuperpowerSpecPath implements the extract superpower spec path operation.
func extractSuperpowerSpecPath(text string) string {
	match := superpowerSpecPathPattern.FindStringSubmatch(text)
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

// SuperpowerState.CheckAssistantText implements the check assistant text operation for the
// SuperpowerState receiver.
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

// SuperpowerState.CheckToolAllowed implements the check tool allowed operation for the
// SuperpowerState receiver.
func (s SuperpowerState) CheckToolAllowed(toolName, input string, activeModes ...PermissionMode) SuperpowerBlockResult {
	for _, mode := range activeModes {
		if mode == PermissionDangerFull || mode == PermissionAllow {
			return SuperpowerBlockResult{}
		}
	}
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
		return strings.Contains(input, "docs/superpowers/specs/") && strings.Contains(input, "-design.md")
	case "bash":
		lower := strings.ToLower(input)
		return strings.Contains(lower, "git commit") && strings.Contains(lower, "docs/superpowers/specs/")
	default:
		return false
	}
}

// SuperpowerState.ToSessionState implements the to session state operation for the
// SuperpowerState receiver.
func (s SuperpowerState) ToSessionState() *sessionpkg.SuperpowerState {
	milestones := map[string]bool{}
	for key, value := range s.Milestones {
		milestones[string(key)] = value
	}
	return &sessionpkg.SuperpowerState{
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

// SuperpowerStateFromSession implements the superpower state from session operation.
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
		Active:            in.Active,
		Skill:             in.Skill,
		SourceType:        SuperpowerSourceType(in.SourceType),
		SourcePath:        in.SourcePath,
		Gate:              SuperpowerGate(in.Gate),
		Mode:              SuperpowerMode(in.Mode),
		Requirement:       in.Requirement,
		AutoClearSpecGate: in.AutoClearSpecGate,
		WorkflowStage:     SuperpowerWorkflowStage(in.WorkflowStage),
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
