// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// LaneEventName enum defines the typed event stream for lane lifecycle (Started → Ready → Blocked → Red → Green → CommitCreated → PrOpened → MergeReady → Finished/Failed → Merged). Each event carries timestamp and payload for audit trails.
package runtime

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// LaneEventName identifies the type of lane event.
type LaneEventName int

const (
	LaneStarted LaneEventName = iota
	LaneReady
	LanePromptMisdelivery
	LaneBlocked
	LaneRed
	LaneGreen
	LaneCommitCreated
	LanePrOpened
	LaneMergeReady
	LaneFinished
	LaneFailed
	LaneReconciled
	LaneMerged
	LaneSuperseded
	LaneClosed
	BranchStaleAgainstMain
	BranchWorkspaceMismatch
)

// LaneEventName.String returns the string representation used for display and logging.
func (e LaneEventName) String() string {
	switch e {
	case LaneStarted:
		return "lane.started"
	case LaneReady:
		return "lane.ready"
	case LanePromptMisdelivery:
		return "lane.prompt_misdelivery"
	case LaneBlocked:
		return "lane.blocked"
	case LaneRed:
		return "lane.red"
	case LaneGreen:
		return "lane.green"
	case LaneCommitCreated:
		return "lane.commit.created"
	case LanePrOpened:
		return "lane.pr.opened"
	case LaneMergeReady:
		return "lane.merge.ready"
	case LaneFinished:
		return "lane.finished"
	case LaneFailed:
		return "lane.failed"
	case LaneReconciled:
		return "lane.reconciled"
	case LaneMerged:
		return "lane.merged"
	case LaneSuperseded:
		return "lane.superseded"
	case LaneClosed:
		return "lane.closed"
	case BranchStaleAgainstMain:
		return "branch.stale_against_main"
	case BranchWorkspaceMismatch:
		return "branch.workspace_mismatch"
	default:
		return fmt.Sprintf("lane_event(%d)", e)
	}
}

// LaneEventStatus represents the status of a lane event.
type LaneEventStatus int

const (
	LaneRunning LaneEventStatus = iota
	LaneReadyStatus
	LaneBlockedStatus
	LaneRedStatus
	LaneGreenStatus
	LaneCompleted
	LaneFailedStatus
	LaneReconciledStatus
	LaneMergedStatus
	LaneSupersededStatus
	LaneClosedStatus
)

// LaneEventStatus.String returns the string representation used for display and logging.
func (s LaneEventStatus) String() string {
	switch s {
	case LaneRunning:
		return "running"
	case LaneReadyStatus:
		return "ready"
	case LaneBlockedStatus:
		return "blocked"
	case LaneRedStatus:
		return "red"
	case LaneGreenStatus:
		return "green"
	case LaneCompleted:
		return "completed"
	case LaneFailedStatus:
		return "failed"
	case LaneReconciledStatus:
		return "reconciled"
	case LaneMergedStatus:
		return "merged"
	case LaneSupersededStatus:
		return "superseded"
	case LaneClosedStatus:
		return "closed"
	default:
		return fmt.Sprintf("lane_status(%d)", s)
	}
}

// LaneFailureClass categorizes the type of lane failure.
type LaneFailureClass int

const (
	LaneFailurePromptDelivery LaneFailureClass = iota
	LaneFailureTrustGate
	LaneFailureBranchDivergence
	LaneFailureCompile
	LaneFailureTest
	LaneFailurePluginStartup
	LaneFailureMcpStartup
	LaneFailureMcpHandshake
	LaneFailureGatewayRouting
	LaneFailureToolRuntime
	LaneFailureWorkspaceMismatch
	LaneFailureInfra
)

// LaneFailureClass.String returns the string representation used for display and logging.
func (f LaneFailureClass) String() string {
	switch f {
	case LaneFailurePromptDelivery:
		return "prompt_delivery"
	case LaneFailureTrustGate:
		return "trust_gate"
	case LaneFailureBranchDivergence:
		return "branch_divergence"
	case LaneFailureCompile:
		return "compile"
	case LaneFailureTest:
		return "test"
	case LaneFailurePluginStartup:
		return "plugin_startup"
	case LaneFailureMcpStartup:
		return "mcp_startup"
	case LaneFailureMcpHandshake:
		return "mcp_handshake"
	case LaneFailureGatewayRouting:
		return "gateway_routing"
	case LaneFailureToolRuntime:
		return "tool_runtime"
	case LaneFailureWorkspaceMismatch:
		return "workspace_mismatch"
	case LaneFailureInfra:
		return "infra"
	default:
		return fmt.Sprintf("failure_class(%d)", f)
	}
}

// EventProvenance indicates the source of an event.
type EventProvenance int

const (
	EventLiveLane EventProvenance = iota
	EventTest
	EventHealthcheck
	EventReplay
	EventTransport
)

// EventProvenance.String returns the string representation used for display and logging.
func (p EventProvenance) String() string {
	switch p {
	case EventLiveLane:
		return "live_lane"
	case EventTest:
		return "test"
	case EventHealthcheck:
		return "healthcheck"
	case EventReplay:
		return "replay"
	case EventTransport:
		return "transport"
	default:
		return fmt.Sprintf("provenance(%d)", p)
	}
}

// WatcherAction indicates what action a watcher should take.
type WatcherAction int

const (
	WatcherAct WatcherAction = iota
	WatcherObserve
	WatcherIgnore
)

// WatcherAction.String returns the string representation used for display and logging.
func (a WatcherAction) String() string {
	switch a {
	case WatcherAct:
		return "act"
	case WatcherObserve:
		return "observe"
	case WatcherIgnore:
		return "ignore"
	default:
		return fmt.Sprintf("watcher_action(%d)", a)
	}
}

// SessionIdentity captures session metadata at creation time.
type SessionIdentity struct {
	Title             string
	Workspace         string
	Purpose           string
	PlaceholderReason *string
}

// NewSessionIdentity constructs and returns session identity.
func NewSessionIdentity(title, workspace, purpose string) SessionIdentity {
	return SessionIdentity{Title: title, Workspace: workspace, Purpose: purpose}
}

// SessionIdentity.WithPlaceholder implements the with placeholder operation for the
// SessionIdentity receiver.
func (s SessionIdentity) WithPlaceholder(reason string) SessionIdentity {
	s.PlaceholderReason = &reason
	return s
}

// LaneOwnership binds lane ownership and workflow scope.
type LaneOwnership struct {
	Owner         string
	WorkflowScope string
	WatcherAction WatcherAction
}

// LaneEventMetadata carries ordering, provenance, deduplication, and ownership info.
type LaneEventMetadata struct {
	Seq              uint64
	Provenance       EventProvenance
	SessionIdentity  *SessionIdentity
	Ownership        *LaneOwnership
	NudgeID          *string
	EventFingerprint *string
	TimestampMs      uint64
}

// NewLaneEventMetadata constructs and returns lane event metadata.
func NewLaneEventMetadata(seq uint64, provenance EventProvenance) LaneEventMetadata {
	return LaneEventMetadata{
		Seq:         seq,
		Provenance:  provenance,
		TimestampMs: uint64(time.Now().UnixMilli()),
	}
}

// LaneEventMetadata.WithSessionIdentity implements the with session identity operation for the
// LaneEventMetadata receiver.
func (m LaneEventMetadata) WithSessionIdentity(identity SessionIdentity) LaneEventMetadata {
	m.SessionIdentity = &identity
	return m
}

// LaneEventMetadata.WithOwnership implements the with ownership operation for the
// LaneEventMetadata receiver.
func (m LaneEventMetadata) WithOwnership(ownership LaneOwnership) LaneEventMetadata {
	m.Ownership = &ownership
	return m
}

// LaneEventMetadata.WithNudgeID implements the with nudge id operation for the
// LaneEventMetadata receiver.
func (m LaneEventMetadata) WithNudgeID(nudgeID string) LaneEventMetadata {
	m.NudgeID = &nudgeID
	return m
}

// LaneEventMetadata.WithFingerprint implements the with fingerprint operation for the
// LaneEventMetadata receiver.
func (m LaneEventMetadata) WithFingerprint(fingerprint string) LaneEventMetadata {
	m.EventFingerprint = &fingerprint
	return m
}

// LaneCommitProvenance carries commit provenance metadata.
type LaneCommitProvenance struct {
	Commit          string   `json:"commit"`
	Branch          string   `json:"branch"`
	Worktree        *string  `json:"worktree,omitempty"`
	CanonicalCommit *string  `json:"canonicalCommit,omitempty"`
	SupersededBy    *string  `json:"supersededBy,omitempty"`
	Lineage         []string `json:"lineage"`
}

// LaneEventBlocker describes what blocked a lane.
type LaneEventBlocker struct {
	FailureClass LaneFailureClass
	Detail       string
}

// LaneEvent represents a lane lifecycle event.
type LaneEvent struct {
	Event        LaneEventName
	Status       LaneEventStatus
	EmittedAt    string
	FailureClass *LaneFailureClass
	Detail       *string
	Data         map[string]interface{}
	Metadata     LaneEventMetadata
}

// NewLaneEvent creates a minimal lane event.
func NewLaneEvent(event LaneEventName, status LaneEventStatus, emittedAt string) LaneEvent {
	return LaneEvent{
		Event:     event,
		Status:    status,
		EmittedAt: emittedAt,
		Metadata:  NewLaneEventMetadata(0, EventLiveLane),
	}
}

// EventStarted creates a lane started event.
func EventStarted(emittedAt string) LaneEvent {
	return NewLaneEvent(LaneStarted, LaneRunning, emittedAt)
}

// EventFinished creates a lane finished event.
func EventFinished(emittedAt string, detail *string) LaneEvent {
	e := NewLaneEvent(LaneFinished, LaneCompleted, emittedAt)
	e.Detail = detail
	return e
}

// EventBlocked creates a blocked event from a blocker description.
func EventBlocked(emittedAt string, blocker *LaneEventBlocker) LaneEvent {
	e := NewLaneEvent(LaneBlocked, LaneBlockedStatus, emittedAt)
	if blocker != nil {
		e.FailureClass = &blocker.FailureClass
		e.Detail = &blocker.Detail
	}
	return e
}

// EventFailed creates a failed event from a blocker description.
func EventFailed(emittedAt string, blocker *LaneEventBlocker) LaneEvent {
	e := NewLaneEvent(LaneFailed, LaneFailedStatus, emittedAt)
	if blocker != nil {
		e.FailureClass = &blocker.FailureClass
		e.Detail = &blocker.Detail
	}
	return e
}

// EventCommitCreated creates a commit created event.
func EventCommitCreated(emittedAt string, detail *string, provenance LaneCommitProvenance) LaneEvent {
	e := NewLaneEvent(LaneCommitCreated, LaneCompleted, emittedAt)
	if detail != nil {
		e.Detail = detail
	}
	return e
}

// EventSuperseded creates a superseded event.
func EventSuperseded(emittedAt string, detail *string, provenance LaneCommitProvenance) LaneEvent {
	e := NewLaneEvent(LaneSuperseded, LaneSupersededStatus, emittedAt)
	if detail != nil {
		e.Detail = detail
	}
	return e
}

// WithFailureClass sets the failure class on an event.
func (e LaneEvent) WithFailureClass(fc LaneFailureClass) LaneEvent {
	e.FailureClass = &fc
	return e
}

// WithDetail sets the detail on an event.
func (e LaneEvent) WithDetail(detail string) LaneEvent {
	e.Detail = &detail
	return e
}

// WithData sets arbitrary data on an event.
func (e LaneEvent) WithData(data map[string]interface{}) LaneEvent {
	e.Data = data
	return e
}

// IsTerminalEvent returns true if the event is a terminal state.
func IsTerminalEvent(event LaneEventName) bool {
	switch event {
	case LaneFinished, LaneFailed, LaneSuperseded, LaneClosed, LaneMerged:
		return true
	default:
		return false
	}
}

// ComputeEventFingerprint generates a deterministic fingerprint for terminal events.
func ComputeEventFingerprint(event LaneEventName, status LaneEventStatus, data map[string]interface{}) string {
	h := sha256.New()
	fmt.Fprintf(h, "%d:%d", event, status)
	if data != nil {
		for k, v := range data {
			fmt.Fprintf(h, "%s=%v", k, v)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// DedupeTerminalEvents removes duplicate terminal events by fingerprint.
func DedupeTerminalEvents(events []LaneEvent) []LaneEvent {
	seen := make(map[string]bool)
	result := make([]LaneEvent, 0, len(events))
	for _, e := range events {
		if IsTerminalEvent(e.Event) && e.Metadata.EventFingerprint != nil {
			if seen[*e.Metadata.EventFingerprint] {
				continue
			}
			seen[*e.Metadata.EventFingerprint] = true
		}
		result = append(result, e)
	}
	return result
}

// DedupeSupersededCommitEvents removes superseded commit events by canonical commit.
func DedupeSupersededCommitEvents(events []LaneEvent) []LaneEvent {
	keep := make([]bool, len(events))
	for i := range keep {
		keep[i] = true
	}

	type keyData struct {
		canonical  string
		superseded bool
	}

	latestByKey := make(map[string]int)

	for i, e := range events {
		if e.Event != LaneCommitCreated || e.Data == nil {
			continue
		}
		commit, _ := e.Data["commit"].(string)
		canonical, _ := e.Data["canonicalCommit"].(string)
		supersededBy, _ := e.Data["supersededBy"].(string)

		key := canonical
		if key == "" {
			key = commit
		}

		if supersededBy != "" {
			keep[i] = false
			continue
		}

		if key != "" {
			if prev, ok := latestByKey[key]; ok {
				keep[prev] = false
			}
			latestByKey[key] = i
		}
	}

	result := make([]LaneEvent, 0)
	for i, e := range events {
		if keep[i] {
			result = append(result, e)
		}
	}
	return result
}
