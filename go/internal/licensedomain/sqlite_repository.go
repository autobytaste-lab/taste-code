// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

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

// SQLiteRepository is the SQLite-backed Repository. Suitable for dev and
// single-tenant production deployments. Multi-tenant production should use a
// PostgreSQL backend (TODO: postgres_repository.go).
//
// Unlike internal/gateway, this repository enables foreign_keys and WAL mode:
// the licensing schema has genuine parent/child relationships (account →
// subscription → seat → device → issuance) that benefit from enforcement.
type SQLiteRepository struct {
	db *sql.DB
}

// OpenSQLiteRepository opens (or creates) the SQLite database at path, applies
// the schema, and returns a ready repository.
func OpenSQLiteRepository(path string) (*SQLiteRepository, error) {
	if path == "" {
		return nil, fmt.Errorf("licensedomain: sqlite path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("licensedomain: mkdir: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("licensedomain: open sqlite: %w", err)
	}
	// Single-writer concurrency works best for the modest write volume of a
	// license server; WAL gives readers non-blocking access.
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("licensedomain: set pragmas: %w", err)
	}
	repo := &SQLiteRepository{db: db}
	if err := repo.applySchema(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("licensedomain: apply schema: %w", err)
	}
	return repo, nil
}

// Close closes the underlying database connection.
func (r *SQLiteRepository) Close() error { return r.db.Close() }

// applySchema creates all tables if they do not exist. Idempotent — safe to
// call on every open.
func (r *SQLiteRepository) applySchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS license_accounts (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL,
			billing_customer_id TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS license_accounts_email_idx ON license_accounts(email)`,

		`CREATE TABLE IF NOT EXISTS license_plans (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			seat_count INTEGER NOT NULL,
			max_devices_per_seat INTEGER NOT NULL DEFAULT 1,
			features TEXT NOT NULL DEFAULT '[]',
			monthly_price_id TEXT NOT NULL DEFAULT '',
			annual_price_id TEXT NOT NULL DEFAULT '',
			trial_days INTEGER NOT NULL DEFAULT 0,
			offline_grace_days INTEGER NOT NULL DEFAULT 14
		)`,

		`CREATE TABLE IF NOT EXISTS license_subscriptions (
			id TEXT PRIMARY KEY,
			account_id TEXT NOT NULL REFERENCES license_accounts(id),
			billing_subscription_id TEXT NOT NULL DEFAULT '',
			plan_id TEXT NOT NULL REFERENCES license_plans(id),
			status TEXT NOT NULL,
			seat_count INTEGER NOT NULL,
			current_period_end TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS license_subscriptions_account_idx ON license_subscriptions(account_id)`,

		`CREATE TABLE IF NOT EXISTS license_seats (
			id TEXT PRIMARY KEY,
			account_id TEXT NOT NULL REFERENCES license_accounts(id),
			subscription_id TEXT NOT NULL REFERENCES license_subscriptions(id),
			assigned_email TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			device_limit INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS license_seats_subscription_idx ON license_seats(subscription_id)`,
		`CREATE INDEX IF NOT EXISTS license_seats_account_idx ON license_seats(account_id)`,

		`CREATE TABLE IF NOT EXISTS license_devices (
			id TEXT PRIMARY KEY,
			account_id TEXT NOT NULL REFERENCES license_accounts(id),
			seat_id TEXT NOT NULL REFERENCES license_seats(id),
			public_key TEXT NOT NULL,
			public_key_thumbprint TEXT NOT NULL,
			fingerprint_hash TEXT NOT NULL DEFAULT '',
			device_name TEXT NOT NULL DEFAULT '',
			platform TEXT NOT NULL DEFAULT '',
			app_version TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			activated_at TEXT NOT NULL,
			last_seen_at TEXT NOT NULL,
			deactivated_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS license_devices_thumbprint_idx ON license_devices(public_key_thumbprint)`,
		`CREATE INDEX IF NOT EXISTS license_devices_seat_idx ON license_devices(seat_id)`,
		`CREATE INDEX IF NOT EXISTS license_devices_account_idx ON license_devices(account_id)`,

		`CREATE TABLE IF NOT EXISTS license_issuances (
			id TEXT PRIMARY KEY,
			account_id TEXT NOT NULL REFERENCES license_accounts(id),
			seat_id TEXT NOT NULL REFERENCES license_seats(id),
			device_id TEXT NOT NULL REFERENCES license_devices(id),
			key_id TEXT NOT NULL,
			token_hash TEXT NOT NULL,
			nonce TEXT NOT NULL,
			issued_at TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			revoked_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS license_issuances_device_idx ON license_issuances(device_id)`,

		`CREATE TABLE IF NOT EXISTS license_audit (
			id TEXT PRIMARY KEY,
			account_id TEXT NOT NULL,
			actor_id TEXT NOT NULL DEFAULT '',
			event_type TEXT NOT NULL,
			metadata TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS license_audit_account_idx ON license_audit(account_id)`,

		`CREATE TABLE IF NOT EXISTS license_processed_events (id INTEGER PRIMARY KEY AUTOINCREMENT, event_id TEXT NOT NULL, event_type TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS license_processed_events_id_type_idx ON license_processed_events(event_id, event_type)`,
	}
	for _, stmt := range stmts {
		if _, err := r.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", firstLine(stmt), err)
		}
	}
	return nil
}

// firstLine returns the first line of a DDL statement for error context.
func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}

// --- encoding helpers (mirror gateway/sqlite_store.go) ---

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface{ Scan(dest ...any) error }

func encodeTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func decodeTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

func nullableTimeString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return encodeTime(*t)
}

func decodeNullableTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t := decodeTime(s)
	return &t
}

func encodeStringSlice(s []string) string {
	if len(s) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(s)
	return string(b)
}

func decodeStringSlice(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil
	}
	return out
}

// --- Account ---

func (r *SQLiteRepository) SaveAccount(ctx context.Context, a Account) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_accounts(id, email, billing_customer_id, status, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET email=excluded.email, billing_customer_id=excluded.billing_customer_id, status=excluded.status, updated_at=excluded.updated_at`, a.ID, a.Email, a.BillingCustomerID, a.Status, encodeTime(a.CreatedAt), encodeTime(a.UpdatedAt))
	return err
}

func (r *SQLiteRepository) GetAccount(ctx context.Context, id AccountID) (Account, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, email, billing_customer_id, status, created_at, updated_at FROM license_accounts WHERE id = ?`, id)
	return scanAccount(row)
}

func (r *SQLiteRepository) GetAccountByEmail(ctx context.Context, email string) (Account, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, email, billing_customer_id, status, created_at, updated_at FROM license_accounts WHERE email = ?`, email)
	return scanAccount(row)
}

func scanAccount(row rowScanner) (Account, bool, error) {
	var a Account
	var created, updated string
	if err := row.Scan(&a.ID, &a.Email, &a.BillingCustomerID, &a.Status, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return Account{}, false, nil
		}
		return Account{}, false, err
	}
	a.CreatedAt = decodeTime(created)
	a.UpdatedAt = decodeTime(updated)
	return a, true, nil
}

// --- Plan ---

func (r *SQLiteRepository) SavePlan(ctx context.Context, p Plan) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_plans(id, name, seat_count, max_devices_per_seat, features, monthly_price_id, annual_price_id, trial_days, offline_grace_days) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET name=excluded.name, seat_count=excluded.seat_count, max_devices_per_seat=excluded.max_devices_per_seat, features=excluded.features, monthly_price_id=excluded.monthly_price_id, annual_price_id=excluded.annual_price_id, trial_days=excluded.trial_days, offline_grace_days=excluded.offline_grace_days`, p.ID, p.Name, p.SeatCount, p.MaxDevicesPerSeat, encodeStringSlice(p.Features), p.MonthlyPriceID, p.AnnualPriceID, p.TrialDays, p.OfflineGraceDays)
	return err
}

func (r *SQLiteRepository) GetPlan(ctx context.Context, id PlanID) (Plan, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, name, seat_count, max_devices_per_seat, features, monthly_price_id, annual_price_id, trial_days, offline_grace_days FROM license_plans WHERE id = ?`, id)
	return scanPlan(row)
}

func (r *SQLiteRepository) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, seat_count, max_devices_per_seat, features, monthly_price_id, annual_price_id, trial_days, offline_grace_days FROM license_plans ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		p, _, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanPlan(row rowScanner) (Plan, bool, error) {
	var p Plan
	var features string
	if err := row.Scan(&p.ID, &p.Name, &p.SeatCount, &p.MaxDevicesPerSeat, &features, &p.MonthlyPriceID, &p.AnnualPriceID, &p.TrialDays, &p.OfflineGraceDays); err != nil {
		if err == sql.ErrNoRows {
			return Plan{}, false, nil
		}
		return Plan{}, false, err
	}
	p.Features = decodeStringSlice(features)
	return p, true, nil
}

// --- Subscription ---

func (r *SQLiteRepository) SaveSubscription(ctx context.Context, s Subscription) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_subscriptions(id, account_id, billing_subscription_id, plan_id, status, seat_count, current_period_end, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET billing_subscription_id=excluded.billing_subscription_id, plan_id=excluded.plan_id, status=excluded.status, seat_count=excluded.seat_count, current_period_end=excluded.current_period_end, updated_at=excluded.updated_at`, s.ID, s.AccountID, s.BillingSubscriptionID, s.PlanID, s.Status, s.SeatCount, nullableTimeString(s.CurrentPeriodEnd), encodeTime(s.CreatedAt), encodeTime(s.UpdatedAt))
	return err
}

func (r *SQLiteRepository) GetSubscription(ctx context.Context, id SubscriptionID) (Subscription, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, account_id, billing_subscription_id, plan_id, status, seat_count, current_period_end, created_at, updated_at FROM license_subscriptions WHERE id = ?`, id)
	return scanSubscription(row)
}

func (r *SQLiteRepository) ListSubscriptionsByAccount(ctx context.Context, accountID AccountID) ([]Subscription, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, billing_subscription_id, plan_id, status, seat_count, current_period_end, created_at, updated_at FROM license_subscriptions WHERE account_id = ? ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Subscription{}
	for rows.Next() {
		s, _, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func scanSubscription(row rowScanner) (Subscription, bool, error) {
	var s Subscription
	var periodEnd, created, updated string
	if err := row.Scan(&s.ID, &s.AccountID, &s.BillingSubscriptionID, &s.PlanID, &s.Status, &s.SeatCount, &periodEnd, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return Subscription{}, false, nil
		}
		return Subscription{}, false, err
	}
	s.CurrentPeriodEnd = decodeNullableTime(periodEnd)
	s.CreatedAt = decodeTime(created)
	s.UpdatedAt = decodeTime(updated)
	return s, true, nil
}

// --- Seat ---

func (r *SQLiteRepository) SaveSeat(ctx context.Context, s Seat) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_seats(id, account_id, subscription_id, assigned_email, status, device_limit, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET assigned_email=excluded.assigned_email, status=excluded.status, device_limit=excluded.device_limit, updated_at=excluded.updated_at`, s.ID, s.AccountID, s.SubscriptionID, s.AssignedEmail, s.Status, s.DeviceLimit, encodeTime(s.CreatedAt), encodeTime(s.UpdatedAt))
	return err
}

func (r *SQLiteRepository) GetSeat(ctx context.Context, id SeatID) (Seat, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, account_id, subscription_id, assigned_email, status, device_limit, created_at, updated_at FROM license_seats WHERE id = ?`, id)
	return scanSeat(row)
}

func (r *SQLiteRepository) ListSeatsBySubscription(ctx context.Context, subID SubscriptionID) ([]Seat, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, subscription_id, assigned_email, status, device_limit, created_at, updated_at FROM license_seats WHERE subscription_id = ? ORDER BY id`, subID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Seat{}
	for rows.Next() {
		s, _, err := scanSeat(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) ListSeatsByAccount(ctx context.Context, accountID AccountID) ([]Seat, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, subscription_id, assigned_email, status, device_limit, created_at, updated_at FROM license_seats WHERE account_id = ? ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Seat{}
	for rows.Next() {
		s, _, err := scanSeat(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) CountAssignedSeats(ctx context.Context, subID SubscriptionID) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM license_seats WHERE subscription_id = ? AND status != ?`, subID, SeatStatusAvailable).Scan(&n)
	return n, err
}

func scanSeat(row rowScanner) (Seat, bool, error) {
	var s Seat
	var created, updated string
	if err := row.Scan(&s.ID, &s.AccountID, &s.SubscriptionID, &s.AssignedEmail, &s.Status, &s.DeviceLimit, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return Seat{}, false, nil
		}
		return Seat{}, false, err
	}
	s.CreatedAt = decodeTime(created)
	s.UpdatedAt = decodeTime(updated)
	return s, true, nil
}

// --- Device ---

func (r *SQLiteRepository) SaveDevice(ctx context.Context, d Device) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_devices(id, account_id, seat_id, public_key, public_key_thumbprint, fingerprint_hash, device_name, platform, app_version, status, activated_at, last_seen_at, deactivated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET seat_id=excluded.seat_id, fingerprint_hash=excluded.fingerprint_hash, device_name=excluded.device_name, platform=excluded.platform, app_version=excluded.app_version, status=excluded.status, last_seen_at=excluded.last_seen_at, deactivated_at=excluded.deactivated_at`, d.ID, d.AccountID, d.SeatID, d.PublicKey, d.PublicKeyThumbprint, d.FingerprintHash, d.DeviceName, d.Platform, d.AppVersion, d.Status, encodeTime(d.ActivatedAt), encodeTime(d.LastSeenAt), nullableTimeString(d.DeactivatedAt))
	return err
}

func (r *SQLiteRepository) GetDevice(ctx context.Context, id DeviceID) (Device, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, account_id, seat_id, public_key, public_key_thumbprint, fingerprint_hash, device_name, platform, app_version, status, activated_at, last_seen_at, deactivated_at FROM license_devices WHERE id = ?`, id)
	return scanDevice(row)
}

func (r *SQLiteRepository) GetDeviceByPubkeyThumbprint(ctx context.Context, tp string) (Device, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, account_id, seat_id, public_key, public_key_thumbprint, fingerprint_hash, device_name, platform, app_version, status, activated_at, last_seen_at, deactivated_at FROM license_devices WHERE public_key_thumbprint = ?`, tp)
	return scanDevice(row)
}

func (r *SQLiteRepository) ListDevicesBySeat(ctx context.Context, seatID SeatID) ([]Device, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, seat_id, public_key, public_key_thumbprint, fingerprint_hash, device_name, platform, app_version, status, activated_at, last_seen_at, deactivated_at FROM license_devices WHERE seat_id = ? ORDER BY id`, seatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		d, _, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) ListDevicesByAccount(ctx context.Context, accountID AccountID) ([]Device, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, seat_id, public_key, public_key_thumbprint, fingerprint_hash, device_name, platform, app_version, status, activated_at, last_seen_at, deactivated_at FROM license_devices WHERE account_id = ? ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		d, _, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *SQLiteRepository) CountActiveDevices(ctx context.Context, seatID SeatID) (int, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM license_devices WHERE seat_id = ? AND status = ?`, seatID, DeviceStatusActive).Scan(&n)
	return n, err
}

func scanDevice(row rowScanner) (Device, bool, error) {
	var d Device
	var activated, seen, deactivated string
	if err := row.Scan(&d.ID, &d.AccountID, &d.SeatID, &d.PublicKey, &d.PublicKeyThumbprint, &d.FingerprintHash, &d.DeviceName, &d.Platform, &d.AppVersion, &d.Status, &activated, &seen, &deactivated); err != nil {
		if err == sql.ErrNoRows {
			return Device{}, false, nil
		}
		return Device{}, false, err
	}
	d.ActivatedAt = decodeTime(activated)
	d.LastSeenAt = decodeTime(seen)
	d.DeactivatedAt = decodeNullableTime(deactivated)
	return d, true, nil
}

// --- Issuance ---

func (r *SQLiteRepository) SaveIssuance(ctx context.Context, i Issuance) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_issuances(id, account_id, seat_id, device_id, key_id, token_hash, nonce, issued_at, expires_at, revoked_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET revoked_at=excluded.revoked_at`, i.ID, i.AccountID, i.SeatID, i.DeviceID, i.KeyID, i.TokenHash, i.Nonce, encodeTime(i.IssuedAt), encodeTime(i.ExpiresAt), nullableTimeString(i.RevokedAt))
	return err
}

func (r *SQLiteRepository) GetIssuance(ctx context.Context, id IssuanceID) (Issuance, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, account_id, seat_id, device_id, key_id, token_hash, nonce, issued_at, expires_at, revoked_at FROM license_issuances WHERE id = ?`, id)
	return scanIssuance(row)
}

func (r *SQLiteRepository) LatestIssuanceForDevice(ctx context.Context, deviceID DeviceID) (Issuance, bool, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id, account_id, seat_id, device_id, key_id, token_hash, nonce, issued_at, expires_at, revoked_at FROM license_issuances WHERE device_id = ? AND revoked_at = '' ORDER BY issued_at DESC LIMIT 1`, deviceID)
	return scanIssuance(row)
}

func (r *SQLiteRepository) RevokeIssuancesForDevice(ctx context.Context, deviceID DeviceID, at time.Time) error {
	_, err := r.db.ExecContext(ctx, `UPDATE license_issuances SET revoked_at = ? WHERE device_id = ? AND revoked_at = ''`, encodeTime(at), deviceID)
	return err
}

func scanIssuance(row rowScanner) (Issuance, bool, error) {
	var i Issuance
	var issued, expires, revoked string
	if err := row.Scan(&i.ID, &i.AccountID, &i.SeatID, &i.DeviceID, &i.KeyID, &i.TokenHash, &i.Nonce, &issued, &expires, &revoked); err != nil {
		if err == sql.ErrNoRows {
			return Issuance{}, false, nil
		}
		return Issuance{}, false, err
	}
	i.IssuedAt = decodeTime(issued)
	i.ExpiresAt = decodeTime(expires)
	i.RevokedAt = decodeNullableTime(revoked)
	return i, true, nil
}

// --- Audit ---

func (r *SQLiteRepository) SaveAuditEvent(ctx context.Context, e AuditEvent) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO license_audit(id, account_id, actor_id, event_type, metadata, created_at) VALUES(?, ?, ?, ?, ?, ?)`, e.ID, e.AccountID, e.ActorID, e.EventType, e.Metadata, encodeTime(e.CreatedAt))
	return err
}

func (r *SQLiteRepository) ListAuditEventsByAccount(ctx context.Context, accountID AccountID, limit int) ([]AuditEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, account_id, actor_id, event_type, metadata, created_at FROM license_audit WHERE account_id = ? ORDER BY created_at DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		var created string
		if err := rows.Scan(&e.ID, &e.AccountID, &e.ActorID, &e.EventType, &e.Metadata, &created); err != nil {
			return nil, err
		}
		e.CreatedAt = decodeTime(created)
		out = append(out, e)
	}
	return out, rows.Err()
}

// MarkProcessed records a webhook event ID as processed, returning already=true
// if it was previously recorded. This provides idempotency for Stripe/Paddle
// webhook redeliveries.
func (r *SQLiteRepository) MarkProcessed(ctx context.Context, eventID, eventType string) (already bool, err error) {
	var created string
	err = r.db.QueryRowContext(ctx, `SELECT created_at FROM license_processed_events WHERE event_id = ? AND event_type = ?`, eventID, eventType).Scan(&created)
	if err == nil {
		return true, nil // already processed
	}
	if err != sql.ErrNoRows {
		return false, err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO license_processed_events(event_id, event_type, created_at) VALUES(?, ?, ?)`, eventID, eventType, encodeTime(time.Now().UTC()))
	return false, err
}

// Compile-time check that SQLiteRepository satisfies Repository.
var _ Repository = (*SQLiteRepository)(nil)
