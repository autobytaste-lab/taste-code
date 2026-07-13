// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type SQLiteRepository struct {
	db *sql.DB
}

// OpenSQLiteRepository opens sq lite repository.
func OpenSQLiteRepository(path string) (*SQLiteRepository, error) {
	if path == "" {
		return nil, fmt.Errorf("sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	repo := &SQLiteRepository{db: db}
	if err := repo.applySchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return repo, nil
}

// SQLiteRepository.Close closes resources used by close for the SQLiteRepository receiver.
func (r *SQLiteRepository) Close() error { return r.db.Close() }

// SQLiteRepository.applySchema implements the apply schema operation for the SQLiteRepository
// receiver.
func (r *SQLiteRepository) applySchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS gateway_owner (id TEXT PRIMARY KEY, created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_devices (id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, label TEXT NOT NULL, credential_hash TEXT NOT NULL, created_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, revoked_at TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS gateway_projects (id TEXT PRIMARY KEY, workspace_path TEXT NOT NULL, display_name TEXT NOT NULL, trusted INTEGER NOT NULL, sandbox_profile TEXT NOT NULL, active_worker_id TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, last_opened_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_workers (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, state TEXT NOT NULL, pid INTEGER NOT NULL DEFAULT 0, resource_note TEXT NOT NULL DEFAULT '', started_at TEXT NOT NULL, last_used_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_sessions (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, tastecode_session TEXT NOT NULL, created_at TEXT NOT NULL, last_used_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_audit (id TEXT PRIMARY KEY, type TEXT NOT NULL, actor_id TEXT NOT NULL, device_id TEXT NOT NULL DEFAULT '', project_id TEXT NOT NULL DEFAULT '', session_id TEXT NOT NULL DEFAULT '', target TEXT NOT NULL, result TEXT NOT NULL, request_id TEXT NOT NULL, details TEXT NOT NULL DEFAULT '{}', created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS gateway_AutoByTaste_states (project_id TEXT PRIMARY KEY, active INTEGER NOT NULL, skill TEXT NOT NULL, status TEXT NOT NULL, blocked INTEGER NOT NULL, next_required TEXT NOT NULL DEFAULT '', milestones TEXT NOT NULL DEFAULT '{}', available_actions TEXT NOT NULL DEFAULT '[]', spec_path TEXT NOT NULL DEFAULT '', spec_commit TEXT NOT NULL DEFAULT '', last_error TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS runtime_users (id TEXT PRIMARY KEY, primary_email TEXT NOT NULL, display_name TEXT NOT NULL, avatar_url TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, disabled_at TEXT NOT NULL DEFAULT '')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS runtime_users_primary_email_idx ON runtime_users(primary_email)`,
		`CREATE TABLE IF NOT EXISTS runtime_identities (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, provider TEXT NOT NULL, provider_subject TEXT NOT NULL, email TEXT NOT NULL DEFAULT '', email_verified INTEGER NOT NULL DEFAULT 0, display_name TEXT NOT NULL DEFAULT '', avatar_url TEXT NOT NULL DEFAULT '', tailnet_user TEXT NOT NULL DEFAULT '', tailnet_device TEXT NOT NULL DEFAULT '', tailnet_node_id TEXT NOT NULL DEFAULT '', groups_json TEXT NOT NULL DEFAULT '[]', created_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, disabled_at TEXT NOT NULL DEFAULT '', UNIQUE(provider, provider_subject))`,
		`CREATE INDEX IF NOT EXISTS runtime_identities_user_id_idx ON runtime_identities(user_id)`,
		`CREATE TABLE IF NOT EXISTS runtime_auth_sessions (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, identity_id TEXT NOT NULL, token_hash TEXT NOT NULL, provider TEXT NOT NULL, user_agent TEXT NOT NULL DEFAULT '', remote_addr TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, expires_at TEXT NOT NULL, revoked_at TEXT NOT NULL DEFAULT '')`,
		`CREATE UNIQUE INDEX IF NOT EXISTS runtime_auth_sessions_token_hash_idx ON runtime_auth_sessions(token_hash)`,
		`CREATE INDEX IF NOT EXISTS runtime_auth_sessions_user_id_idx ON runtime_auth_sessions(user_id)`,
	}
	for _, stmt := range stmts {
		if _, err := r.db.Exec(stmt); err != nil {
			return err
		}
	}
	if err := r.ensureAutoByTastetateMetadataColumns(); err != nil {
		return err
	}
	return nil
}

// SQLiteRepository.ensureAutoByTastetateMetadataColumns implements the ensure AutoByTaste state
// metadata columns operation for the SQLiteRepository receiver.
func (r *SQLiteRepository) ensureAutoByTastetateMetadataColumns() error {
	rows, err := r.db.Query(`PRAGMA table_info(gateway_AutoByTaste_states)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue any
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, stmt := range []struct {
		column string
		sql    string
	}{
		{"mode", `ALTER TABLE gateway_AutoByTaste_states ADD COLUMN mode TEXT NOT NULL DEFAULT ''`},
		{"requirement", `ALTER TABLE gateway_AutoByTaste_states ADD COLUMN requirement TEXT NOT NULL DEFAULT ''`},
		{"auto_clear_spec_gate", `ALTER TABLE gateway_AutoByTaste_states ADD COLUMN auto_clear_spec_gate INTEGER NOT NULL DEFAULT 0`},
		{"workflow_stage", `ALTER TABLE gateway_AutoByTaste_states ADD COLUMN workflow_stage TEXT NOT NULL DEFAULT ''`},
		{"selected_skills", `ALTER TABLE gateway_AutoByTaste_states ADD COLUMN selected_skills TEXT NOT NULL DEFAULT '[]'`},
	} {
		if columns[stmt.column] {
			continue
		}
		if _, err := r.db.Exec(stmt.sql); err != nil {
			return err
		}
	}
	return nil
}

// encodeTime implements the encode time operation.
func encodeTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// decodeTime implements the decode time operation.
func decodeTime(s string) time.Time { t, _ := time.Parse(time.RFC3339Nano, s); return t }

// boolInt implements the bool int operation.
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// SQLiteRepository.SaveOwner persists data for owner for the SQLiteRepository receiver.
func (r *SQLiteRepository) SaveOwner(ctx context.Context, owner LocalUser) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_owner(id, created_at) VALUES(?, ?) ON CONFLICT(id) DO UPDATE SET created_at=excluded.created_at`, owner.ID, encodeTime(owner.CreatedAt))
	return err
}

// SQLiteRepository.GetOwner returns owner for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetOwner(ctx context.Context) (LocalUser, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, created_at FROM gateway_owner ORDER BY created_at LIMIT 1`)
	var id, created string
	if err := row.Scan(&id, &created); err != nil {
		if err == sql.ErrNoRows {
			return LocalUser{}, false, nil
		}
		return LocalUser{}, false, err
	}
	return LocalUser{ID: OwnerID(id), CreatedAt: decodeTime(created)}, true, nil
}

// SQLiteRepository.SaveDevice persists data for device for the SQLiteRepository receiver.
func (r *SQLiteRepository) SaveDevice(ctx context.Context, d PairedDevice) error {
	revoked := ""
	if d.RevokedAt != nil {
		revoked = encodeTime(*d.RevokedAt)
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_devices(id, owner_id, label, credential_hash, created_at, last_seen_at, revoked_at) VALUES(?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET label=excluded.label, credential_hash=excluded.credential_hash, last_seen_at=excluded.last_seen_at, revoked_at=excluded.revoked_at`, d.ID, d.OwnerID, d.Label, d.CredentialHash, encodeTime(d.CreatedAt), encodeTime(d.LastSeenAt), revoked)
	return err
}

// SQLiteRepository.GetDevice returns device for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetDevice(ctx context.Context, id DeviceID) (PairedDevice, bool, error) {
	devices, err := r.ListDevices(ctx)
	if err != nil {
		return PairedDevice{}, false, err
	}
	for _, d := range devices {
		if d.ID == id {
			return d, true, nil
		}
	}
	return PairedDevice{}, false, nil
}

// SQLiteRepository.ListDevices lists devices for the SQLiteRepository receiver.
func (r *SQLiteRepository) ListDevices(ctx context.Context) ([]PairedDevice, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, owner_id, label, credential_hash, created_at, last_seen_at, revoked_at FROM gateway_devices ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PairedDevice{}
	for rows.Next() {
		var id, owner, label, hash, created, lastSeen, revoked string
		if err := rows.Scan(&id, &owner, &label, &hash, &created, &lastSeen, &revoked); err != nil {
			return nil, err
		}
		var revokedAt *time.Time
		if revoked != "" {
			t := decodeTime(revoked)
			revokedAt = &t
		}
		out = append(out, PairedDevice{ID: DeviceID(id), OwnerID: OwnerID(owner), Label: label, CredentialHash: hash, CreatedAt: decodeTime(created), LastSeenAt: decodeTime(lastSeen), RevokedAt: revokedAt})
	}
	return out, rows.Err()
}

// SQLiteRepository.SaveProject persists data for project for the SQLiteRepository receiver.
func (r *SQLiteRepository) SaveProject(ctx context.Context, p Project) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_projects(id, workspace_path, display_name, trusted, sandbox_profile, active_worker_id, created_at, last_opened_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET workspace_path=excluded.workspace_path, display_name=excluded.display_name, trusted=excluded.trusted, sandbox_profile=excluded.sandbox_profile, active_worker_id=excluded.active_worker_id, last_opened_at=excluded.last_opened_at`, p.ID, p.WorkspacePath, p.DisplayName, boolInt(p.Trusted), p.SandboxProfile, p.ActiveWorkerID, encodeTime(p.CreatedAt), encodeTime(p.LastOpenedAt))
	return err
}

// SQLiteRepository.GetProject returns project for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetProject(ctx context.Context, id ProjectID) (Project, bool, error) {
	projects, err := r.ListProjects(ctx)
	if err != nil {
		return Project{}, false, err
	}
	for _, p := range projects {
		if p.ID == id {
			return p, true, nil
		}
	}
	return Project{}, false, nil
}

// SQLiteRepository.ListProjects lists projects for the SQLiteRepository receiver.
func (r *SQLiteRepository) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, workspace_path, display_name, trusted, sandbox_profile, active_worker_id, created_at, last_opened_at FROM gateway_projects ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var id, workspace, name, profile, worker, created, opened string
		var trusted int
		if err := rows.Scan(&id, &workspace, &name, &trusted, &profile, &worker, &created, &opened); err != nil {
			return nil, err
		}
		out = append(out, Project{ID: ProjectID(id), WorkspacePath: workspace, DisplayName: name, Trusted: trusted == 1, SandboxProfile: SandboxProfile(profile), ActiveWorkerID: WorkerID(worker), CreatedAt: decodeTime(created), LastOpenedAt: decodeTime(opened)})
	}
	return out, rows.Err()
}

// SQLiteRepository.SaveWorker persists data for worker for the SQLiteRepository receiver.
func (r *SQLiteRepository) SaveWorker(ctx context.Context, w WorkerRecord) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_workers(id, project_id, state, pid, resource_note, started_at, last_used_at) VALUES(?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET state=excluded.state, pid=excluded.pid, resource_note=excluded.resource_note, last_used_at=excluded.last_used_at`, w.ID, w.ProjectID, w.State, w.PID, w.ResourceNote, encodeTime(w.StartedAt), encodeTime(w.LastUsedAt))
	return err
}

// SQLiteRepository.GetWorker returns worker for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetWorker(ctx context.Context, id WorkerID) (WorkerRecord, bool, error) {
	workers, err := r.ListWorkers(ctx)
	if err != nil {
		return WorkerRecord{}, false, err
	}
	for _, w := range workers {
		if w.ID == id {
			return w, true, nil
		}
	}
	return WorkerRecord{}, false, nil
}

// SQLiteRepository.ListWorkers lists workers for the SQLiteRepository receiver.
func (r *SQLiteRepository) ListWorkers(ctx context.Context) ([]WorkerRecord, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, project_id, state, pid, resource_note, started_at, last_used_at FROM gateway_workers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkerRecord{}
	for rows.Next() {
		var id, project, state, note, started, used string
		var pid int
		if err := rows.Scan(&id, &project, &state, &pid, &note, &started, &used); err != nil {
			return nil, err
		}
		out = append(out, WorkerRecord{ID: WorkerID(id), ProjectID: ProjectID(project), State: WorkerState(state), PID: pid, ResourceNote: note, StartedAt: decodeTime(started), LastUsedAt: decodeTime(used)})
	}
	return out, rows.Err()
}

// SQLiteRepository.SaveSession persists data for session for the SQLiteRepository receiver.
func (r *SQLiteRepository) SaveSession(ctx context.Context, s GatewaySession) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_sessions(id, project_id, tastecode_session, created_at, last_used_at) VALUES(?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET tastecode_session=excluded.tastecode_session, last_used_at=excluded.last_used_at`, s.ID, s.ProjectID, s.TasteCodeSession, encodeTime(s.CreatedAt), encodeTime(s.LastUsedAt))
	return err
}

// SQLiteRepository.GetSession returns session for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetSession(ctx context.Context, id SessionID) (GatewaySession, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, project_id, tastecode_session, created_at, last_used_at FROM gateway_sessions WHERE id = ?`, id)
	var sid, project, tastecode, created, used string
	if err := row.Scan(&sid, &project, &tastecode, &created, &used); err != nil {
		if err == sql.ErrNoRows {
			return GatewaySession{}, false, nil
		}
		return GatewaySession{}, false, err
	}
	return GatewaySession{ID: SessionID(sid), ProjectID: ProjectID(project), TasteCodeSession: tastecode, CreatedAt: decodeTime(created), LastUsedAt: decodeTime(used)}, true, nil
}

// SQLiteRepository.ListSessions lists sessions for the SQLiteRepository receiver.
func (r *SQLiteRepository) ListSessions(ctx context.Context, projectID ProjectID) ([]GatewaySession, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, project_id, tastecode_session, created_at, last_used_at FROM gateway_sessions WHERE project_id = ? ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GatewaySession{}
	for rows.Next() {
		var id, project, tastecode, created, used string
		if err := rows.Scan(&id, &project, &tastecode, &created, &used); err != nil {
			return nil, err
		}
		out = append(out, GatewaySession{ID: SessionID(id), ProjectID: ProjectID(project), TasteCodeSession: tastecode, CreatedAt: decodeTime(created), LastUsedAt: decodeTime(used)})
	}
	return out, rows.Err()
}

// SQLiteRepository.InsertAuditEvent implements the insert audit event operation for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) InsertAuditEvent(ctx context.Context, e AuditEvent) error {
	details, _ := json.Marshal(e.Details)
	_, err := r.db.ExecContext(ctx, `INSERT INTO gateway_audit(id, type, actor_id, device_id, project_id, session_id, target, result, request_id, details, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, e.ID, e.Type, e.ActorID, e.DeviceID, e.ProjectID, e.SessionID, e.Target, e.Result, e.RequestID, string(details), encodeTime(e.CreatedAt))
	return err
}

// SQLiteRepository.ListAuditEvents lists audit events for the SQLiteRepository receiver.
func (r *SQLiteRepository) ListAuditEvents(ctx context.Context, limit int) ([]AuditEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, type, actor_id, device_id, project_id, session_id, target, result, request_id, details, created_at FROM gateway_audit ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var id, typ, actor, device, project, session, target, result, req, detailsJSON, created string
		if err := rows.Scan(&id, &typ, &actor, &device, &project, &session, &target, &result, &req, &detailsJSON, &created); err != nil {
			return nil, err
		}
		details := map[string]any{}
		_ = json.Unmarshal([]byte(detailsJSON), &details)
		out = append(out, AuditEvent{ID: id, Type: AuditEventType(typ), ActorID: OwnerID(actor), DeviceID: DeviceID(device), ProjectID: ProjectID(project), SessionID: SessionID(session), Target: target, Result: result, RequestID: req, Details: details, CreatedAt: decodeTime(created)})
	}
	return out, rows.Err()
}

// SQLiteRepository.DeleteAuditEventsBefore deletes audit events before for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) DeleteAuditEventsBefore(ctx context.Context, cutoff string) (int64, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM gateway_audit WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SQLiteRepository.SaveAutoByTastetate persists data for AutoByTaste state for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) SaveAutoByTastetate(ctx context.Context, state AutoByTasteProjectState) error {
	milestones, err := json.Marshal(state.Milestones)
	if err != nil {
		return err
	}
	actions, err := json.Marshal(state.AvailableActions)
	if err != nil {
		return err
	}
	selectedSkills, err := json.Marshal(state.SelectedSkills)
	if err != nil {
		return err
	}
	lastError := ""
	if state.LastError != nil {
		encoded, err := json.Marshal(state.LastError)
		if err != nil {
			return err
		}
		lastError = string(encoded)
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO gateway_AutoByTaste_states(project_id, active, skill, mode, requirement, auto_clear_spec_gate, workflow_stage, selected_skills, status, blocked, next_required, milestones, available_actions, spec_path, spec_commit, last_error, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(project_id) DO UPDATE SET active=excluded.active, skill=excluded.skill, mode=excluded.mode, requirement=excluded.requirement, auto_clear_spec_gate=excluded.auto_clear_spec_gate, workflow_stage=excluded.workflow_stage, selected_skills=excluded.selected_skills, status=excluded.status, blocked=excluded.blocked, next_required=excluded.next_required, milestones=excluded.milestones, available_actions=excluded.available_actions, spec_path=excluded.spec_path, spec_commit=excluded.spec_commit, last_error=excluded.last_error, updated_at=excluded.updated_at`, state.ProjectID, boolInt(state.Active), state.Skill, state.Mode, state.Requirement, boolInt(state.AutoClearSpecGate), state.WorkflowStage, string(selectedSkills), state.Status, boolInt(state.Blocked), state.NextRequired, string(milestones), string(actions), state.SpecPath, state.SpecCommit, lastError, encodeTime(state.UpdatedAt))
	return err
}

// SQLiteRepository.GetAutoByTastetate returns AutoByTaste state for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetAutoByTastetate(ctx context.Context, projectID ProjectID) (AutoByTasteProjectState, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT project_id, active, skill, mode, requirement, auto_clear_spec_gate, workflow_stage, selected_skills, status, blocked, next_required, milestones, available_actions, spec_path, spec_commit, last_error, updated_at FROM gateway_AutoByTaste_states WHERE project_id = ?`, projectID)
	var id, skill, mode, requirement, workflowStage, selectedSkillsJSON, status, nextRequired, milestonesJSON, actionsJSON, specPath, specCommit, lastErrorJSON, updated string
	var active, autoClearSpecGate, blocked int
	if err := row.Scan(&id, &active, &skill, &mode, &requirement, &autoClearSpecGate, &workflowStage, &selectedSkillsJSON, &status, &blocked, &nextRequired, &milestonesJSON, &actionsJSON, &specPath, &specCommit, &lastErrorJSON, &updated); err != nil {
		if err == sql.ErrNoRows {
			return AutoByTasteProjectState{}, false, nil
		}
		return AutoByTasteProjectState{}, false, err
	}
	milestones := map[string]bool{}
	if milestonesJSON != "" {
		if err := json.Unmarshal([]byte(milestonesJSON), &milestones); err != nil {
			return AutoByTasteProjectState{}, false, err
		}
	}
	actions := []AutoByTasteAction{}
	if actionsJSON != "" {
		if err := json.Unmarshal([]byte(actionsJSON), &actions); err != nil {
			return AutoByTasteProjectState{}, false, err
		}
	}
	selectedSkills := []string{}
	if selectedSkillsJSON != "" {
		if err := json.Unmarshal([]byte(selectedSkillsJSON), &selectedSkills); err != nil {
			return AutoByTasteProjectState{}, false, err
		}
	}
	var lastError *AutoByTasteValidationError
	if lastErrorJSON != "" {
		var decoded AutoByTasteValidationError
		if err := json.Unmarshal([]byte(lastErrorJSON), &decoded); err != nil {
			return AutoByTasteProjectState{}, false, err
		}
		lastError = &decoded
	}
	return AutoByTasteProjectState{ProjectID: ProjectID(id), Active: active == 1, Skill: skill, Mode: mode, Requirement: requirement, AutoClearSpecGate: autoClearSpecGate == 1, WorkflowStage: workflowStage, SelectedSkills: selectedSkills, Status: AutoByTastetatus(status), Blocked: blocked == 1, NextRequired: nextRequired, Milestones: milestones, AvailableActions: actions, SpecPath: specPath, SpecCommit: specCommit, LastError: lastError, UpdatedAt: decodeTime(updated)}, true, nil
}

// nullableTimeString implements the nullable time string operation.
func nullableTimeString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return encodeTime(*t)
}

// decodeNullableTime implements the decode nullable time operation.
func decodeNullableTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t := decodeTime(s)
	return &t
}

// SQLiteRepository.SaveRuntimeUser persists data for runtime user for the SQLiteRepository receiver.
func (r *SQLiteRepository) SaveRuntimeUser(ctx context.Context, user RuntimeUser) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO runtime_users(id, primary_email, display_name, avatar_url, created_at, last_seen_at, disabled_at) VALUES(?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET primary_email=excluded.primary_email, display_name=excluded.display_name, avatar_url=excluded.avatar_url, last_seen_at=excluded.last_seen_at, disabled_at=excluded.disabled_at`, user.ID, user.PrimaryEmail, user.DisplayName, user.AvatarURL, encodeTime(user.CreatedAt), encodeTime(user.LastSeenAt), nullableTimeString(user.DisabledAt))
	return err
}

// SQLiteRepository.GetRuntimeUser returns runtime user for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetRuntimeUser(ctx context.Context, id RuntimeUserID) (RuntimeUser, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, primary_email, display_name, avatar_url, created_at, last_seen_at, disabled_at FROM runtime_users WHERE id = ?`, id)
	return scanRuntimeUser(row)
}

// SQLiteRepository.GetRuntimeUserByEmail returns runtime user by email for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) GetRuntimeUserByEmail(ctx context.Context, email string) (RuntimeUser, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, primary_email, display_name, avatar_url, created_at, last_seen_at, disabled_at FROM runtime_users WHERE primary_email = ?`, email)
	return scanRuntimeUser(row)
}

type rowScanner interface{ Scan(dest ...any) error }

// scanRuntimeUser implements the scan runtime user operation.
func scanRuntimeUser(row rowScanner) (RuntimeUser, bool, error) {
	var id, email, display, avatar, created, seen, disabled string
	if err := row.Scan(&id, &email, &display, &avatar, &created, &seen, &disabled); err != nil {
		if err == sql.ErrNoRows {
			return RuntimeUser{}, false, nil
		}
		return RuntimeUser{}, false, err
	}
	return RuntimeUser{ID: RuntimeUserID(id), PrimaryEmail: email, DisplayName: display, AvatarURL: avatar, CreatedAt: decodeTime(created), LastSeenAt: decodeTime(seen), DisabledAt: decodeNullableTime(disabled)}, true, nil
}

// SQLiteRepository.SaveRuntimeIdentity persists data for runtime identity for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) SaveRuntimeIdentity(ctx context.Context, identity RuntimeIdentity) error {
	groups, err := json.Marshal(identity.Groups)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO runtime_identities(id, user_id, provider, provider_subject, email, email_verified, display_name, avatar_url, tailnet_user, tailnet_device, tailnet_node_id, groups_json, created_at, last_seen_at, disabled_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET user_id=excluded.user_id, email=excluded.email, email_verified=excluded.email_verified, display_name=excluded.display_name, avatar_url=excluded.avatar_url, tailnet_user=excluded.tailnet_user, tailnet_device=excluded.tailnet_device, tailnet_node_id=excluded.tailnet_node_id, groups_json=excluded.groups_json, last_seen_at=excluded.last_seen_at, disabled_at=excluded.disabled_at`, identity.ID, identity.UserID, identity.Provider, identity.ProviderSubject, identity.Email, boolInt(identity.EmailVerified), identity.DisplayName, identity.AvatarURL, identity.TailnetUser, identity.TailnetDevice, identity.TailnetNodeID, string(groups), encodeTime(identity.CreatedAt), encodeTime(identity.LastSeenAt), nullableTimeString(identity.DisabledAt))
	return err
}

// SQLiteRepository.GetRuntimeIdentity returns runtime identity for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetRuntimeIdentity(ctx context.Context, id RuntimeIdentityID) (RuntimeIdentity, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, user_id, provider, provider_subject, email, email_verified, display_name, avatar_url, tailnet_user, tailnet_device, tailnet_node_id, groups_json, created_at, last_seen_at, disabled_at FROM runtime_identities WHERE id = ?`, id)
	return scanRuntimeIdentity(row)
}

// SQLiteRepository.GetRuntimeIdentityByProviderSubject returns runtime identity by provider
// subject for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetRuntimeIdentityByProviderSubject(ctx context.Context, provider AuthProvider, subject string) (RuntimeIdentity, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, user_id, provider, provider_subject, email, email_verified, display_name, avatar_url, tailnet_user, tailnet_device, tailnet_node_id, groups_json, created_at, last_seen_at, disabled_at FROM runtime_identities WHERE provider = ? AND provider_subject = ?`, provider, subject)
	return scanRuntimeIdentity(row)
}

// SQLiteRepository.ListRuntimeIdentities lists runtime identities for the SQLiteRepository receiver.
func (r *SQLiteRepository) ListRuntimeIdentities(ctx context.Context, userID RuntimeUserID) ([]RuntimeIdentity, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, user_id, provider, provider_subject, email, email_verified, display_name, avatar_url, tailnet_user, tailnet_device, tailnet_node_id, groups_json, created_at, last_seen_at, disabled_at FROM runtime_identities WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RuntimeIdentity{}
	for rows.Next() {
		identity, _, err := scanRuntimeIdentity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, identity)
	}
	return out, rows.Err()
}

// scanRuntimeIdentity implements the scan runtime identity operation.
func scanRuntimeIdentity(row rowScanner) (RuntimeIdentity, bool, error) {
	var id, userID, provider, subject, email, display, avatar, tailUser, tailDevice, tailNode, groupsJSON, created, seen, disabled string
	var verified int
	if err := row.Scan(&id, &userID, &provider, &subject, &email, &verified, &display, &avatar, &tailUser, &tailDevice, &tailNode, &groupsJSON, &created, &seen, &disabled); err != nil {
		if err == sql.ErrNoRows {
			return RuntimeIdentity{}, false, nil
		}
		return RuntimeIdentity{}, false, err
	}
	groups := []string{}
	_ = json.Unmarshal([]byte(groupsJSON), &groups)
	return RuntimeIdentity{ID: RuntimeIdentityID(id), UserID: RuntimeUserID(userID), Provider: AuthProvider(provider), ProviderSubject: subject, Email: email, EmailVerified: verified == 1, DisplayName: display, AvatarURL: avatar, TailnetUser: tailUser, TailnetDevice: tailDevice, TailnetNodeID: tailNode, Groups: groups, CreatedAt: decodeTime(created), LastSeenAt: decodeTime(seen), DisabledAt: decodeNullableTime(disabled)}, true, nil
}

// SQLiteRepository.SaveRuntimeAuthSession persists data for runtime auth session for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) SaveRuntimeAuthSession(ctx context.Context, session RuntimeAuthSession) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO runtime_auth_sessions(id, user_id, identity_id, token_hash, provider, user_agent, remote_addr, created_at, last_seen_at, expires_at, revoked_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET token_hash=excluded.token_hash, user_agent=excluded.user_agent, remote_addr=excluded.remote_addr, last_seen_at=excluded.last_seen_at, expires_at=excluded.expires_at, revoked_at=excluded.revoked_at`, session.ID, session.UserID, session.IdentityID, session.TokenHash, session.Provider, session.UserAgent, session.RemoteAddr, encodeTime(session.CreatedAt), encodeTime(session.LastSeenAt), encodeTime(session.ExpiresAt), nullableTimeString(session.RevokedAt))
	return err
}

// SQLiteRepository.GetRuntimeAuthSession returns runtime auth session for the SQLiteRepository
// receiver.
func (r *SQLiteRepository) GetRuntimeAuthSession(ctx context.Context, id RuntimeAuthSessionID) (RuntimeAuthSession, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, user_id, identity_id, token_hash, provider, user_agent, remote_addr, created_at, last_seen_at, expires_at, revoked_at FROM runtime_auth_sessions WHERE id = ?`, id)
	return scanRuntimeAuthSession(row)
}

// SQLiteRepository.GetRuntimeAuthSessionByTokenHash returns runtime auth session by token hash
// for the SQLiteRepository receiver.
func (r *SQLiteRepository) GetRuntimeAuthSessionByTokenHash(ctx context.Context, tokenHash string) (RuntimeAuthSession, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, user_id, identity_id, token_hash, provider, user_agent, remote_addr, created_at, last_seen_at, expires_at, revoked_at FROM runtime_auth_sessions WHERE token_hash = ?`, tokenHash)
	return scanRuntimeAuthSession(row)
}

// SQLiteRepository.ListRuntimeAuthSessions lists runtime auth sessions for the
// SQLiteRepository receiver.
func (r *SQLiteRepository) ListRuntimeAuthSessions(ctx context.Context, userID RuntimeUserID) ([]RuntimeAuthSession, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, user_id, identity_id, token_hash, provider, user_agent, remote_addr, created_at, last_seen_at, expires_at, revoked_at FROM runtime_auth_sessions WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RuntimeAuthSession{}
	for rows.Next() {
		session, _, err := scanRuntimeAuthSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}

// scanRuntimeAuthSession implements the scan runtime auth session operation.
func scanRuntimeAuthSession(row rowScanner) (RuntimeAuthSession, bool, error) {
	var id, userID, identityID, tokenHash, provider, userAgent, remoteAddr, created, seen, expires, revoked string
	if err := row.Scan(&id, &userID, &identityID, &tokenHash, &provider, &userAgent, &remoteAddr, &created, &seen, &expires, &revoked); err != nil {
		if err == sql.ErrNoRows {
			return RuntimeAuthSession{}, false, nil
		}
		return RuntimeAuthSession{}, false, err
	}
	return RuntimeAuthSession{ID: RuntimeAuthSessionID(id), UserID: RuntimeUserID(userID), IdentityID: RuntimeIdentityID(identityID), TokenHash: tokenHash, Provider: AuthProvider(provider), UserAgent: userAgent, RemoteAddr: remoteAddr, CreatedAt: decodeTime(created), LastSeenAt: decodeTime(seen), ExpiresAt: decodeTime(expires), RevokedAt: decodeNullableTime(revoked)}, true, nil
}
