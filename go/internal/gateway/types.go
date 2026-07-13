// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import "time"

type OwnerID string
type DeviceID string
type ProjectID string
type WorkerID string
type SessionID string
type RuntimeUserID string
type RuntimeIdentityID string
type RuntimeAuthSessionID string

type AuthProvider string

const (
	AuthProviderTailscale AuthProvider = "tailscale"
	AuthProviderGoogle    AuthProvider = "google"
	AuthProviderApple     AuthProvider = "apple"
	AuthProviderMicrosoft AuthProvider = "microsoft"
	AuthProviderGitHub    AuthProvider = "github"
	AuthProviderClerk     AuthProvider = "clerk"
	AuthProviderPairing   AuthProvider = "pairing"
	AuthProviderDev       AuthProvider = "dev"
)

type SandboxProfile string

const (
	SandboxProfileMacOS    SandboxProfile = "macos"
	SandboxProfileDegraded SandboxProfile = "degraded"
)

type WorkerState string

const (
	WorkerStateStarting WorkerState = "starting"
	WorkerStateReady    WorkerState = "ready"
	WorkerStateStopping WorkerState = "stopping"
	WorkerStateStopped  WorkerState = "stopped"
	WorkerStateDegraded WorkerState = "degraded"
)

type AuditEventType string

const (
	AuditPairingStarted      AuditEventType = "pairing_started"
	AuditPairingCompleted    AuditEventType = "pairing_completed"
	AuditPairingFailed       AuditEventType = "pairing_failed"
	AuditDeviceRevoked       AuditEventType = "device_revoked"
	AuditProjectOpened       AuditEventType = "project_opened"
	AuditWorkerStarted       AuditEventType = "worker_started"
	AuditWorkerStopped       AuditEventType = "worker_stopped"
	AuditFileOperation       AuditEventType = "file_operation"
	AuditToolOperation       AuditEventType = "tool_operation"
	AuditAutoByTasteOperation AuditEventType = "AutoByTaste_operation"
)

type LocalUser struct {
	ID        OwnerID   `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

type PairedDevice struct {
	ID             DeviceID   `json:"id"`
	OwnerID        OwnerID    `json:"owner_id"`
	Label          string     `json:"label"`
	CredentialHash string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	LastSeenAt     time.Time  `json:"last_seen_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
}

type Project struct {
	ID             ProjectID      `json:"id"`
	WorkspacePath  string         `json:"workspace_path"`
	DisplayName    string         `json:"display_name"`
	Trusted        bool           `json:"trusted"`
	SandboxProfile SandboxProfile `json:"sandbox_profile"`
	ActiveWorkerID WorkerID       `json:"active_worker_id,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	LastOpenedAt   time.Time      `json:"last_opened_at"`
}

type GatewaySession struct {
	ID               SessionID `json:"id"`
	ProjectID        ProjectID `json:"project_id"`
	TasteCodeSession string    `json:"tastecode_session"`
	CreatedAt        time.Time `json:"created_at"`
	LastUsedAt       time.Time `json:"last_used_at"`
}

type RuntimeUser struct {
	ID           RuntimeUserID `json:"id"`
	PrimaryEmail string        `json:"primary_email"`
	DisplayName  string        `json:"display_name"`
	AvatarURL    string        `json:"avatar_url,omitempty"`
	CreatedAt    time.Time     `json:"created_at"`
	LastSeenAt   time.Time     `json:"last_seen_at"`
	DisabledAt   *time.Time    `json:"disabled_at,omitempty"`
}

type RuntimeIdentity struct {
	ID              RuntimeIdentityID `json:"id"`
	UserID          RuntimeUserID     `json:"user_id"`
	Provider        AuthProvider      `json:"provider"`
	ProviderSubject string            `json:"provider_subject"`
	Email           string            `json:"email"`
	EmailVerified   bool              `json:"email_verified"`
	DisplayName     string            `json:"display_name"`
	AvatarURL       string            `json:"avatar_url,omitempty"`
	TailnetUser     string            `json:"tailnet_user,omitempty"`
	TailnetDevice   string            `json:"tailnet_device,omitempty"`
	TailnetNodeID   string            `json:"tailnet_node_id,omitempty"`
	Groups          []string          `json:"groups,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	LastSeenAt      time.Time         `json:"last_seen_at"`
	DisabledAt      *time.Time        `json:"disabled_at,omitempty"`
}

type RuntimeAuthSession struct {
	ID         RuntimeAuthSessionID `json:"id"`
	UserID     RuntimeUserID        `json:"user_id"`
	IdentityID RuntimeIdentityID    `json:"identity_id"`
	TokenHash  string               `json:"-"`
	Provider   AuthProvider         `json:"provider"`
	UserAgent  string               `json:"user_agent,omitempty"`
	RemoteAddr string               `json:"remote_addr,omitempty"`
	CreatedAt  time.Time            `json:"created_at"`
	LastSeenAt time.Time            `json:"last_seen_at"`
	ExpiresAt  time.Time            `json:"expires_at"`
	RevokedAt  *time.Time           `json:"revoked_at,omitempty"`
}

type WorkerRecord struct {
	ID           WorkerID    `json:"id"`
	ProjectID    ProjectID   `json:"project_id"`
	State        WorkerState `json:"state"`
	PID          int         `json:"pid,omitempty"`
	ResourceNote string      `json:"resource_note,omitempty"`
	StartedAt    time.Time   `json:"started_at"`
	LastUsedAt   time.Time   `json:"last_used_at"`
}

type AuditEvent struct {
	ID        string         `json:"id"`
	Type      AuditEventType `json:"type"`
	ActorID   OwnerID        `json:"actor_id"`
	DeviceID  DeviceID       `json:"device_id,omitempty"`
	ProjectID ProjectID      `json:"project_id,omitempty"`
	SessionID SessionID      `json:"session_id,omitempty"`
	Target    string         `json:"target"`
	Result    string         `json:"result"`
	RequestID string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

type GatewayError struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	RequestID string         `json:"request_id"`
	Details   map[string]any `json:"details,omitempty"`
}

type AutoByTastetatus string

const (
	AutoByTastetatusInactive AutoByTastetatus = "inactive"
	AutoByTastetatusActive   AutoByTastetatus = "active"
	AutoByTastetatusBlocked  AutoByTastetatus = "blocked"
	AutoByTastetatusCleared  AutoByTastetatus = "cleared"
)

type AutoByTasteourceType string

type AutoByTasteGate string

const (
	AutoByTasteourceBundled AutoByTasteourceType = "bundled"

	AutoByTasteGateBrainstorming AutoByTasteGate = "brainstorming_hard_gate"
)

type AutoByTasteAction struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Skill       string `json:"skill"`
	Description string `json:"description,omitempty"`
}

type AutoByTasteValidationError struct {
	Code                 string   `json:"code"`
	Message              string   `json:"message"`
	Milestone            string   `json:"milestone,omitempty"`
	MissingPrerequisites []string `json:"missing_prerequisites,omitempty"`
}

type AutoByTasteProjectState struct {
	ProjectID         ProjectID                  `json:"project_id"`
	Active            bool                       `json:"active"`
	Skill             string                     `json:"skill"`
	Mode              string                     `json:"mode,omitempty"`
	Requirement       string                     `json:"requirement,omitempty"`
	AutoClearSpecGate bool                       `json:"auto_clear_spec_gate,omitempty"`
	WorkflowStage     string                     `json:"workflow_stage,omitempty"`
	SelectedSkills    []string                   `json:"selected_skills,omitempty"`
	Status            AutoByTastetatus           `json:"status"`
	Blocked           bool                       `json:"blocked"`
	NextRequired      string                     `json:"next_required,omitempty"`
	Milestones        map[string]bool            `json:"milestones"`
	AvailableActions  []AutoByTasteAction         `json:"available_actions,omitempty"`
	SpecPath          string                     `json:"spec_path,omitempty"`
	SpecCommit        string                     `json:"spec_commit,omitempty"`
	LastError         *AutoByTasteValidationError `json:"last_error,omitempty"`
	UpdatedAt         time.Time                  `json:"updated_at"`
}
