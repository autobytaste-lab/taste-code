// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"strings"
	"sync"
	"time"
)

type AutoByTasteMilestoneRequest struct {
	Milestone  string `json:"milestone"`
	Note       string `json:"note,omitempty"`
	SpecPath   string `json:"spec_path,omitempty"`
	SpecCommit string `json:"spec_commit,omitempty"`
}

type AutoByTasteRunRequest struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
	Mode  string `json:"mode,omitempty"`
}

type AutoByTasteEvent struct {
	Type      string                 `json:"type"`
	ProjectID ProjectID              `json:"project_id"`
	State     AutoByTasteProjectState `json:"state"`
	CreatedAt time.Time              `json:"created_at"`
}

type AutoByTasteervice struct {
	mu          sync.Mutex
	repo        AutoByTasteRepository
	catalog     *AutoByTasteCatalog
	audit       *AuditService
	clock       Clock
	subscribers map[ProjectID]map[chan AutoByTasteEvent]struct{}
}

// NewAutoByTasteervice constructs and returns AutoByTaste service.
func NewAutoByTasteervice(repo AutoByTasteRepository, catalog *AutoByTasteCatalog, audit *AuditService, clock Clock) *AutoByTasteervice {
	if catalog == nil {
		catalog = NewBundledAutoByTasteCatalog()
	}
	if clock == nil {
		clock = time.Now
	}
	return &AutoByTasteervice{repo: repo, catalog: catalog, audit: audit, clock: clock, subscribers: map[ProjectID]map[chan AutoByTasteEvent]struct{}{}}
}

// AutoByTasteervice.GetProjectState returns project state for the AutoByTasteervice receiver.
func (s *AutoByTasteervice) GetProjectState(ctx context.Context, projectID ProjectID) (AutoByTasteProjectState, error) {
	state, ok, err := s.repo.GetAutoByTastetate(ctx, projectID)
	if err != nil {
		return AutoByTasteProjectState{}, err
	}
	if !ok {
		return AutoByTasteProjectState{ProjectID: projectID, Status: AutoByTastetatusInactive, Milestones: map[string]bool{}, AvailableActions: s.catalog.Actions(), UpdatedAt: s.clock().UTC()}, nil
	}
	state.AvailableActions = s.catalog.Actions()
	if state.Milestones == nil {
		state.Milestones = map[string]bool{}
	}
	return state, nil
}

// AutoByTasteervice.StartProjectWorkflow starts project workflow for the AutoByTasteervice receiver.
func (s *AutoByTasteervice) StartProjectWorkflow(ctx context.Context, projectID ProjectID, skill, args string) (AutoByTasteProjectState, error) {
	return s.StartProjectWorkflowWithMode(ctx, projectID, skill, args, "")
}

// AutoByTasteervice.StartProjectWorkflowWithMode starts project workflow with mode for the
// AutoByTasteervice receiver.
func (s *AutoByTasteervice) StartProjectWorkflowWithMode(ctx context.Context, projectID ProjectID, skill, args, requestedMode string) (AutoByTasteProjectState, error) {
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
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Code: "AutoByTaste_skill_unsupported", Message: "requested AutoByTaste skill is not bundled or supported in v1"}
	}
	now := s.clock().UTC()
	milestones := map[string]bool{}
	for _, milestone := range workflow.Milestones {
		milestones[milestone.ID] = false
	}
	state := AutoByTasteProjectState{
		ProjectID:        projectID,
		Active:           true,
		Skill:            workflow.Skill,
		Status:           AutoByTastetatusActive,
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
	}
	if err := s.repo.SaveAutoByTastetate(ctx, state); err != nil {
		return AutoByTasteProjectState{}, err
	}
	s.recordAudit(ctx, projectID, "start", workflow.Skill, "success")
	s.publish(projectID, "AutoByTaste_state_changed", state)
	return state, nil
}

// AutoByTasteervice.RunProjectSkill runs project skill for the AutoByTasteervice receiver.
func (s *AutoByTasteervice) RunProjectSkill(ctx context.Context, projectID ProjectID, skill, args string) (AutoByTasteProjectState, error) {
	trimmed := strings.TrimSpace(skill)
	if trimmed == "brainstorming" {
		return s.StartProjectWorkflow(ctx, projectID, trimmed, args)
	}
	for _, action := range s.catalog.Actions() {
		if action.Skill == trimmed {
			state, err := s.GetProjectState(ctx, projectID)
			if err != nil {
				return AutoByTasteProjectState{}, err
			}
			s.recordAudit(ctx, projectID, "run", trimmed, "success")
			s.publish(projectID, "AutoByTaste_action_completed", state)
			return state, nil
		}
	}
	return AutoByTasteProjectState{}, AutoByTasteValidationError{Code: "AutoByTaste_skill_unsupported", Message: "requested AutoByTaste skill is not bundled or supported in v1"}
}

// AutoByTasteervice.RequestMilestone implements the request milestone operation for the
// AutoByTasteervice receiver.
func (s *AutoByTasteervice) RequestMilestone(ctx context.Context, projectID ProjectID, req AutoByTasteMilestoneRequest) (AutoByTasteProjectState, error) {
	state, err := s.GetProjectState(ctx, projectID)
	if err != nil {
		return AutoByTasteProjectState{}, err
	}
	workflow, ok := s.catalog.Workflow(state.Skill)
	if !ok || !state.Active {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Code: "AutoByTaste_skill_unsupported", Message: "no active bundled AutoByTaste workflow is available"}
	}
	milestone, ok := workflow.Milestone(strings.TrimSpace(req.Milestone))
	if !ok {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Code: "AutoByTaste_milestone_unknown", Message: "unknown AutoByTaste milestone", Milestone: req.Milestone}
	}
	missing := missingPrerequisites(state, milestone.Prerequisites)
	if len(missing) > 0 {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Code: "AutoByTaste_milestone_blocked", Message: "milestone prerequisites are not complete", Milestone: milestone.ID, MissingPrerequisites: missing}
	}
	if milestone.ArtifactEvidence && !hasEvidence(milestone.ID, req) {
		return AutoByTasteProjectState{}, AutoByTasteValidationError{Code: "AutoByTaste_evidence_required", Message: "this milestone requires spec path, commit hash, or self-review evidence", Milestone: milestone.ID}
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
	recomputeAutoByTastetate(&state, workflow)
	if err := s.repo.SaveAutoByTastetate(ctx, state); err != nil {
		return AutoByTasteProjectState{}, err
	}
	s.recordAudit(ctx, projectID, "milestone", milestone.ID, "success")
	s.publish(projectID, "AutoByTaste_state_changed", state)
	return state, nil
}

// AutoByTasteervice.ApproveUserReview implements the approve user review operation for the
// AutoByTasteervice receiver.
func (s *AutoByTasteervice) ApproveUserReview(ctx context.Context, projectID ProjectID, note string) (AutoByTasteProjectState, error) {
	return s.RequestMilestone(ctx, projectID, AutoByTasteMilestoneRequest{Milestone: "user_review_approved", Note: note})
}

// AutoByTasteervice.SubscribeProject implements the subscribe project operation for the
// AutoByTasteervice receiver.
func (s *AutoByTasteervice) SubscribeProject(ctx context.Context, projectID ProjectID) (<-chan AutoByTasteEvent, func()) {
	ch := make(chan AutoByTasteEvent, 8)
	s.mu.Lock()
	if s.subscribers[projectID] == nil {
		s.subscribers[projectID] = map[chan AutoByTasteEvent]struct{}{}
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

// AutoByTasteervice.publish implements the publish operation for the AutoByTasteervice receiver.
func (s *AutoByTasteervice) publish(projectID ProjectID, typ string, state AutoByTasteProjectState) {
	event := AutoByTasteEvent{Type: typ, ProjectID: projectID, State: cloneAutoByTastetate(state), CreatedAt: s.clock().UTC()}
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subscribers[projectID] {
		select {
		case ch <- event:
		default:
		}
	}
}

// AutoByTasteervice.recordAudit implements the record audit operation for the
// AutoByTasteervice receiver.
func (s *AutoByTasteervice) recordAudit(ctx context.Context, projectID ProjectID, action, target, result string) {
	if s.audit == nil {
		return
	}
	_, _ = s.audit.Record(ctx, AuditEvent{Type: AuditAutoByTasteOperation, ProjectID: projectID, Target: target, Result: result, Details: map[string]any{"action": action}})
}

// missingPrerequisites implements the missing prerequisites operation.
func missingPrerequisites(state AutoByTasteProjectState, prerequisites []string) []string {
	missing := []string{}
	for _, prerequisite := range prerequisites {
		if !state.Milestones[prerequisite] {
			missing = append(missing, prerequisite)
		}
	}
	return missing
}

// hasEvidence implements the has evidence operation.
func hasEvidence(milestone string, req AutoByTasteMilestoneRequest) bool {
	switch milestone {
	case "spec_written":
		path := strings.TrimSpace(req.SpecPath)
		return strings.HasPrefix(path, "docs/AutoByTaste/specs/") && strings.HasSuffix(path, "-design.md")
	case "spec_committed":
		return strings.TrimSpace(req.SpecCommit) != ""
	case "spec_self_reviewed":
		return strings.TrimSpace(req.Note) != ""
	default:
		return true
	}
}

// recomputeAutoByTastetate implements the recompute AutoByTaste state operation.
func recomputeAutoByTastetate(state *AutoByTasteProjectState, workflow AutoByTasteWorkflow) {
	if state.Mode == "transformer" && state.AutoClearSpecGate && state.Milestones["spec_written"] && state.Milestones["spec_committed"] && state.Milestones["spec_self_reviewed"] {
		state.Milestones["user_review_approved"] = true
		state.Milestones["writing_plans_ready"] = true
		state.Status = AutoByTastetatusCleared
		state.Blocked = false
		state.NextRequired = "writing_plans_ready"
		state.WorkflowStage = "planning"
		return
	}
	if state.Milestones["user_review_approved"] {
		state.Milestones["writing_plans_ready"] = true
		state.Status = AutoByTastetatusCleared
		state.Blocked = false
		state.NextRequired = "writing_plans_ready"
		return
	}
	if state.Milestones["spec_committed"] && state.Milestones["spec_self_reviewed"] {
		state.Status = AutoByTastetatusActive
		state.Blocked = true
		state.NextRequired = "user_review_approved"
		return
	}
	state.Status = AutoByTastetatusActive
	state.Blocked = true
	for _, milestone := range workflow.Milestones {
		if !state.Milestones[milestone.ID] {
			state.NextRequired = milestone.ID
			return
		}
	}
}

// AutoByTasteValidationError.Error returns the error message for this error value.
func (e AutoByTasteValidationError) Error() string { return e.Message }

// AutoByTasteValidationError.GatewayError implements the gateway error operation for the
// AutoByTasteValidationError receiver.
func (e AutoByTasteValidationError) GatewayError(requestID string) GatewayError {
	return GatewayError{Code: e.Code, Message: e.Message, RequestID: requestID, Details: map[string]any{"milestone": e.Milestone, "missing_prerequisites": e.MissingPrerequisites}}
}
