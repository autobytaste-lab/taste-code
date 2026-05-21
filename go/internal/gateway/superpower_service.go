package gateway

import (
	"context"
	"strings"
	"sync"
	"time"
)

type SuperpowerMilestoneRequest struct {
	Milestone  string `json:"milestone"`
	Note       string `json:"note,omitempty"`
	SpecPath   string `json:"spec_path,omitempty"`
	SpecCommit string `json:"spec_commit,omitempty"`
}

type SuperpowerRunRequest struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
	Mode  string `json:"mode,omitempty"`
}

type SuperpowerEvent struct {
	Type      string                 `json:"type"`
	ProjectID ProjectID              `json:"project_id"`
	State     SuperpowerProjectState `json:"state"`
	CreatedAt time.Time              `json:"created_at"`
}

type SuperpowerService struct {
	mu          sync.Mutex
	repo        SuperpowerRepository
	catalog     *SuperpowerCatalog
	audit       *AuditService
	clock       Clock
	subscribers map[ProjectID]map[chan SuperpowerEvent]struct{}
}

// NewSuperpowerService constructs and returns superpower service.
func NewSuperpowerService(repo SuperpowerRepository, catalog *SuperpowerCatalog, audit *AuditService, clock Clock) *SuperpowerService {
	if catalog == nil {
		catalog = NewBundledSuperpowerCatalog()
	}
	if clock == nil {
		clock = time.Now
	}
	return &SuperpowerService{repo: repo, catalog: catalog, audit: audit, clock: clock, subscribers: map[ProjectID]map[chan SuperpowerEvent]struct{}{}}
}

// SuperpowerService.GetProjectState returns project state for the SuperpowerService receiver.
func (s *SuperpowerService) GetProjectState(ctx context.Context, projectID ProjectID) (SuperpowerProjectState, error) {
	state, ok, err := s.repo.GetSuperpowerState(ctx, projectID)
	if err != nil {
		return SuperpowerProjectState{}, err
	}
	if !ok {
		return SuperpowerProjectState{ProjectID: projectID, Status: SuperpowerStatusInactive, Milestones: map[string]bool{}, AvailableActions: s.catalog.Actions(), UpdatedAt: s.clock().UTC()}, nil
	}
	state.AvailableActions = s.catalog.Actions()
	if state.Milestones == nil {
		state.Milestones = map[string]bool{}
	}
	return state, nil
}

// SuperpowerService.StartProjectWorkflow starts project workflow for the SuperpowerService receiver.
func (s *SuperpowerService) StartProjectWorkflow(ctx context.Context, projectID ProjectID, skill, args string) (SuperpowerProjectState, error) {
	return s.StartProjectWorkflowWithMode(ctx, projectID, skill, args, "")
}

// SuperpowerService.StartProjectWorkflowWithMode starts project workflow with mode for the
// SuperpowerService receiver.
func (s *SuperpowerService) StartProjectWorkflowWithMode(ctx context.Context, projectID ProjectID, skill, args, requestedMode string) (SuperpowerProjectState, error) {
	trimmedSkill := strings.TrimSpace(skill)
	requirement := strings.TrimSpace(args)
	mode := strings.TrimSpace(strings.ToLower(requestedMode))
	if trimmedSkill == "transformer" || trimmedSkill == "transform" || trimmedSkill == "auto" {
		mode = "transformer"
		trimmedSkill = "brainstorming"
	}
	if mode == "transform" || mode == "auto" {
		mode = "transformer"
	}
	if mode == "transformer" && trimmedSkill == "" {
		trimmedSkill = "brainstorming"
	}
	workflow, ok := s.catalog.Workflow(trimmedSkill)
	if !ok {
		return SuperpowerProjectState{}, SuperpowerValidationError{Code: "superpower_skill_unsupported", Message: "requested Superpower skill is not bundled or supported in v1"}
	}
	now := s.clock().UTC()
	milestones := map[string]bool{}
	for _, milestone := range workflow.Milestones {
		milestones[milestone.ID] = false
	}
	state := SuperpowerProjectState{
		ProjectID:        projectID,
		Active:           true,
		Skill:            workflow.Skill,
		Status:           SuperpowerStatusActive,
		Blocked:          true,
		Requirement:      requirement,
		Milestones:       milestones,
		NextRequired:     workflow.Milestones[0].ID,
		AvailableActions: s.catalog.Actions(),
		UpdatedAt:        now,
	}
	if mode == "transformer" {
		state.Mode = "transformer"
		state.AutoClearSpecGate = true
		state.WorkflowStage = "spec"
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
	}
	if err := s.repo.SaveSuperpowerState(ctx, state); err != nil {
		return SuperpowerProjectState{}, err
	}
	s.recordAudit(ctx, projectID, "start", workflow.Skill, "success")
	s.publish(projectID, "superpower_state_changed", state)
	return state, nil
}

// SuperpowerService.RunProjectSkill runs project skill for the SuperpowerService receiver.
func (s *SuperpowerService) RunProjectSkill(ctx context.Context, projectID ProjectID, skill, args string) (SuperpowerProjectState, error) {
	trimmed := strings.TrimSpace(skill)
	if trimmed == "brainstorming" {
		return s.StartProjectWorkflow(ctx, projectID, trimmed, args)
	}
	for _, action := range s.catalog.Actions() {
		if action.Skill == trimmed {
			state, err := s.GetProjectState(ctx, projectID)
			if err != nil {
				return SuperpowerProjectState{}, err
			}
			s.recordAudit(ctx, projectID, "run", trimmed, "success")
			s.publish(projectID, "superpower_action_completed", state)
			return state, nil
		}
	}
	return SuperpowerProjectState{}, SuperpowerValidationError{Code: "superpower_skill_unsupported", Message: "requested Superpower skill is not bundled or supported in v1"}
}

// SuperpowerService.RequestMilestone implements the request milestone operation for the
// SuperpowerService receiver.
func (s *SuperpowerService) RequestMilestone(ctx context.Context, projectID ProjectID, req SuperpowerMilestoneRequest) (SuperpowerProjectState, error) {
	state, err := s.GetProjectState(ctx, projectID)
	if err != nil {
		return SuperpowerProjectState{}, err
	}
	workflow, ok := s.catalog.Workflow(state.Skill)
	if !ok || !state.Active {
		return SuperpowerProjectState{}, SuperpowerValidationError{Code: "superpower_skill_unsupported", Message: "no active bundled Superpower workflow is available"}
	}
	milestone, ok := workflow.Milestone(strings.TrimSpace(req.Milestone))
	if !ok {
		return SuperpowerProjectState{}, SuperpowerValidationError{Code: "superpower_milestone_unknown", Message: "unknown Superpower milestone", Milestone: req.Milestone}
	}
	missing := missingPrerequisites(state, milestone.Prerequisites)
	if len(missing) > 0 {
		return SuperpowerProjectState{}, SuperpowerValidationError{Code: "superpower_milestone_blocked", Message: "milestone prerequisites are not complete", Milestone: milestone.ID, MissingPrerequisites: missing}
	}
	if milestone.ArtifactEvidence && !hasEvidence(milestone.ID, req) {
		return SuperpowerProjectState{}, SuperpowerValidationError{Code: "superpower_evidence_required", Message: "this milestone requires spec path, commit hash, or self-review evidence", Milestone: milestone.ID}
	}
	if state.Milestones == nil {
		state.Milestones = map[string]bool{}
	}
	state.Milestones[milestone.ID] = true
	if strings.TrimSpace(req.SpecPath) != "" {
		state.SpecPath = strings.TrimSpace(req.SpecPath)
	}
	if strings.TrimSpace(req.SpecCommit) != "" {
		state.SpecCommit = strings.TrimSpace(req.SpecCommit)
	}
	state.LastError = nil
	state.UpdatedAt = s.clock().UTC()
	recomputeSuperpowerState(&state, workflow)
	if err := s.repo.SaveSuperpowerState(ctx, state); err != nil {
		return SuperpowerProjectState{}, err
	}
	s.recordAudit(ctx, projectID, "milestone", milestone.ID, "success")
	s.publish(projectID, "superpower_state_changed", state)
	return state, nil
}

// SuperpowerService.ApproveUserReview implements the approve user review operation for the
// SuperpowerService receiver.
func (s *SuperpowerService) ApproveUserReview(ctx context.Context, projectID ProjectID, note string) (SuperpowerProjectState, error) {
	return s.RequestMilestone(ctx, projectID, SuperpowerMilestoneRequest{Milestone: "user_review_approved", Note: note})
}

// SuperpowerService.SubscribeProject implements the subscribe project operation for the
// SuperpowerService receiver.
func (s *SuperpowerService) SubscribeProject(ctx context.Context, projectID ProjectID) (<-chan SuperpowerEvent, func()) {
	ch := make(chan SuperpowerEvent, 8)
	s.mu.Lock()
	if s.subscribers[projectID] == nil {
		s.subscribers[projectID] = map[chan SuperpowerEvent]struct{}{}
	}
	s.subscribers[projectID][ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subscribers[projectID], ch)
			s.mu.Unlock()
			close(ch)
		})
	}
	go func() {
		<-ctx.Done()
		cancel()
	}()
	return ch, cancel
}

// SuperpowerService.publish implements the publish operation for the SuperpowerService receiver.
func (s *SuperpowerService) publish(projectID ProjectID, typ string, state SuperpowerProjectState) {
	event := SuperpowerEvent{Type: typ, ProjectID: projectID, State: cloneSuperpowerState(state), CreatedAt: s.clock().UTC()}
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subscribers[projectID] {
		select {
		case ch <- event:
		default:
		}
	}
}

// SuperpowerService.recordAudit implements the record audit operation for the
// SuperpowerService receiver.
func (s *SuperpowerService) recordAudit(ctx context.Context, projectID ProjectID, action, target, result string) {
	if s.audit == nil {
		return
	}
	_, _ = s.audit.Record(ctx, AuditEvent{Type: AuditSuperpowerOperation, ProjectID: projectID, Target: target, Result: result, Details: map[string]any{"action": action}})
}

// missingPrerequisites implements the missing prerequisites operation.
func missingPrerequisites(state SuperpowerProjectState, prerequisites []string) []string {
	missing := []string{}
	for _, prerequisite := range prerequisites {
		if !state.Milestones[prerequisite] {
			missing = append(missing, prerequisite)
		}
	}
	return missing
}

// hasEvidence implements the has evidence operation.
func hasEvidence(milestone string, req SuperpowerMilestoneRequest) bool {
	switch milestone {
	case "spec_written":
		path := strings.TrimSpace(req.SpecPath)
		return strings.HasPrefix(path, "docs/superpowers/specs/") && strings.HasSuffix(path, "-design.md")
	case "spec_committed":
		return strings.TrimSpace(req.SpecCommit) != ""
	case "spec_self_reviewed":
		return strings.TrimSpace(req.Note) != ""
	default:
		return true
	}
}

// recomputeSuperpowerState implements the recompute superpower state operation.
func recomputeSuperpowerState(state *SuperpowerProjectState, workflow SuperpowerWorkflow) {
	if state.Mode == "transformer" && state.AutoClearSpecGate && state.Milestones["spec_written"] && state.Milestones["spec_committed"] && state.Milestones["spec_self_reviewed"] {
		state.Milestones["user_review_approved"] = true
		state.Milestones["writing_plans_ready"] = true
		state.Status = SuperpowerStatusCleared
		state.Blocked = false
		state.NextRequired = "writing_plans_ready"
		state.WorkflowStage = "planning"
		return
	}
	if state.Milestones["user_review_approved"] {
		state.Milestones["writing_plans_ready"] = true
		state.Status = SuperpowerStatusCleared
		state.Blocked = false
		state.NextRequired = "writing_plans_ready"
		return
	}
	if state.Milestones["spec_committed"] && state.Milestones["spec_self_reviewed"] {
		state.Status = SuperpowerStatusActive
		state.Blocked = true
		state.NextRequired = "user_review_approved"
		return
	}
	state.Status = SuperpowerStatusActive
	state.Blocked = true
	for _, milestone := range workflow.Milestones {
		if !state.Milestones[milestone.ID] {
			state.NextRequired = milestone.ID
			return
		}
	}
}

// SuperpowerValidationError.Error returns the error message for this error value.
func (e SuperpowerValidationError) Error() string { return e.Message }

// SuperpowerValidationError.GatewayError implements the gateway error operation for the
// SuperpowerValidationError receiver.
func (e SuperpowerValidationError) GatewayError(requestID string) GatewayError {
	return GatewayError{Code: e.Code, Message: e.Message, RequestID: requestID, Details: map[string]any{"milestone": e.Milestone, "missing_prerequisites": e.MissingPrerequisites}}
}
