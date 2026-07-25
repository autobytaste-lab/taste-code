// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"
)

// ActivationClient talks to the hosted licensing server (Phase 3). It is an
// interface so the local runtime can run with a no-op client during local-only
// / development builds, and so tests can substitute a fake.
//
// All methods are network calls and may fail with a generic error; the manager
// treats network failures as "stay in current state, retry later" rather than
// "revoke the license".
type ActivationClient interface {
	// Activate exchanges an activation key (or checkout session token) for a
	// signed license token bound to the device's public key.
	Activate(ctx context.Context, req ActivationRequest) (ActivationResponse, error)
	// Refresh re-issues a license for an already-activated device.
	Refresh(ctx context.Context, req RefreshRequest) (ActivationResponse, error)
	// Deactivate informs the server that this device is releasing its seat.
	Deactivate(ctx context.Context, req DeactivateRequest) error
}

// ActivationRequest is sent to the licensing server on first activation.
type ActivationRequest struct {
	ActivationKey          string `json:"activation_key"`            // user-pasted code or checkout session token
	DevicePublicKey        string `json:"device_public_key"`         // base64url ed25519 public key
	DevicePubkeyThumbprint string `json:"device_pubkey_thumbprint"`
	DeviceFingerprintHash  string `json:"device_fingerprint_hash"`
	DeviceName             string `json:"device_name"`
	Platform               string `json:"platform"`
	AppVersion             string `json:"app_version"`
}

// RefreshRequest is sent to refresh an existing license.
type RefreshRequest struct {
	LicenseID              string `json:"license_id"`
	DeviceID               string `json:"device_id"`
	DevicePubkeyThumbprint string `json:"device_pubkey_thumbprint"`
}

// DeactivateRequest informs the server a device is releasing its seat.
type DeactivateRequest struct {
	LicenseID string `json:"license_id"`
	DeviceID  string `json:"device_id"`
}

// NoopActivationClient is an ActivationClient whose methods always return an
// error indicating no server is configured. It is the default when the runtime
// is built without a licensing-server URL (local-only / development).
type NoopActivationClient struct{}

// Activate implements ActivationClient.
func (NoopActivationClient) Activate(context.Context, ActivationRequest) (ActivationResponse, error) {
	return ActivationResponse{}, errors.New("license: no licensing server configured")
}

// Refresh implements ActivationClient.
func (NoopActivationClient) Refresh(context.Context, RefreshRequest) (ActivationResponse, error) {
	return ActivationResponse{}, errors.New("license: no licensing server configured")
}

// Deactivate implements ActivationClient.
func (NoopActivationClient) Deactivate(context.Context, DeactivateRequest) error {
	return errors.New("license: no licensing server configured")
}

// ManagerConfig parameterizes a Manager.
type ManagerConfig struct {
	// WorkspaceRoot is the directory under which .tastecode/license/ lives.
	WorkspaceRoot string
	// SecretStore persists the device keypair + install ID/secret. Required.
	SecretStore SecretStore
	// KeyResolver supplies the trusted signing public keys. Defaults to
	// DefaultKeyring (build-time embedded keys) when nil. Tests override this
	// to use a self-contained keypair; production overrides it to load keys
	// from a managed location.
	KeyResolver KeyResolver
	// ActivationClient talks to the licensing server. Defaults to
	// NoopActivationClient when nil (local-only mode: activation keys must be
	// pre-signed licenses pasted directly, not server-exchangeable codes).
	ActivationClient ActivationClient
	// ReplayCache records nonces observed on freshly-issued licenses so a
	// network-captured token cannot be replayed after its issuing session.
	// Defaults to the FileStore's replay cache when nil. Replay is checked
	// ONLY when a new token arrives from the activation client — not on local
	// cache loads, since the cached token is by definition the one we already
	// accepted.
	ReplayCache ReplayCache
	// Clock overrides time (tests). Defaults to SystemClock.
	Clock Clock
	// AppVersion is the running app version, used for version-range checks.
	AppVersion string
	// RefreshInterval is how often the background loop attempts a refresh when
	// a license is active. Defaults to 1 hour.
	RefreshInterval time.Duration
	// MinMatchingFingerprintComponents is the fuzzy-match threshold (see
	// Fingerprint.Matches). Defaults to 3.
	MinMatchingFingerprintComponents int
}

// Manager owns the local license lifecycle: it loads the device identity,
// loads/verifies the cached license, exposes status, and runs a background
// refresh loop. It is safe for concurrent use.
type Manager struct {
	cfg       ManagerConfig
	identity  DeviceIdentity
	store     *FileStore
	verifier  *Verifier

	mu          sync.RWMutex
	current     *Claims      // last successfully verified claims (nil if none)
	currentState LicenseStateKind
	refreshAfter *time.Time

	cancel context.CancelFunc
	done   chan struct{}
}

// NewManager initializes a Manager and loads the device identity. It does NOT
// start the background loop; call Start for that.
func NewManager(cfg ManagerConfig) (*Manager, error) {
	if cfg.SecretStore == nil {
		return nil, errors.New("license: ManagerConfig.SecretStore is required")
	}
	if cfg.WorkspaceRoot == "" {
		return nil, errors.New("license: ManagerConfig.WorkspaceRoot is required")
	}
	if cfg.ActivationClient == nil {
		cfg.ActivationClient = NoopActivationClient{}
	}
	if cfg.Clock == nil {
		cfg.Clock = SystemClock{}
	}
	if cfg.RefreshInterval <= 0 {
		cfg.RefreshInterval = time.Hour
	}
	if cfg.MinMatchingFingerprintComponents <= 0 {
		cfg.MinMatchingFingerprintComponents = 3
	}

	identity, err := LoadOrCreateDeviceIdentity(cfg.SecretStore)
	if err != nil {
		return nil, err
	}
	store := NewFileStore(cfg.WorkspaceRoot)
	if cfg.ReplayCache == nil {
		// Default to the file-backed cache so replay protection persists across
		// restarts in production. Tests pass an in-memory cache.
		cfg.ReplayCache = store
	}
	verifier := NewVerifier(VerifyOpts{
		KeyResolver:            cfg.KeyResolver,
		Clock:                  cfg.Clock,
		DevicePubkeyThumbprint: identity.Thumbprint,
		AppVersion:             cfg.AppVersion,
	})

	m := &Manager{
		cfg:      cfg,
		identity: identity,
		store:    store,
		verifier: verifier,
	}

	// Load and verify any cached license synchronously so Status() is correct
	// from the first call. A verification failure leaves the manager unlicensed
	// but does not return an error from NewManager — the app should still start
	// and show the activation gate.
	if token, _, err := store.Load(); err == nil && token != "" {
		if outcome, err := verifier.Verify(token); err == nil {
			m.current = outcome.Claims
			m.currentState = outcome.State
		} else {
			// Stale or invalid cache: surface in state but don't crash boot.
			m.currentState = classifyLoadError(err)
		}
	}
	if m.currentState == "" {
		m.currentState = StateUnlicensed
	}
	return m, nil
}

// Start launches the background refresh loop. It is safe to call multiple
// times; subsequent calls are no-ops. The loop runs until ctx is cancelled or
// Stop is called.
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return
	}
	loopCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.done = make(chan struct{})
	m.mu.Unlock()

	go m.refreshLoop(loopCtx)
}

// Stop cancels the background loop and waits for it to exit. Safe to call
// multiple times; subsequent calls are no-ops.
func (m *Manager) Stop() {
	m.mu.Lock()
	cancel := m.cancel
	done := m.done
	m.cancel = nil
	m.done = nil
	m.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	if done != nil {
		<-done
	}
}

// Identity returns the local device identity. The private key never leaves the
// process.
func (m *Manager) Identity() DeviceIdentity { return m.identity }

// Activate exchanges an activation key for a signed license and stores it.
// On success the manager is in StateLicensed (or StateGrace if the issued
// license is already within its grace window — unusual, but possible if the
// server's clock differs markedly).
//
// Activation supports two input shapes:
//  1. A directly-pasted signed license token (the local-only / development
//     path: no server round-trip). These look like "h.p.s" (three base64url
//     segments). If the input parses as such a token, it MUST verify — a
//     well-formed-but-invalid token is returned as an error rather than being
//     retried against the server, so a wrong-device or tampered token surfaces
//     its real reason instead of "server unreachable".
//  2. A short activation code (e.g. "XXXX-XXXX-XXXX") that the licensing
//     server exchanges for a signed license. These do not look like tokens
//     and are forwarded to the ActivationClient.
func (m *Manager) Activate(ctx context.Context, activationKey string) error {
	if looksLikeLicenseToken(activationKey) {
		// The input is structurally a license token. Whether it verifies or
		// not, this is the path we commit to: a tampered or wrong-device token
		// returns its real error rather than being retried as a code.
		outcome, err := m.verifier.Verify(activationKey)
		if err != nil {
			return err
		}
		if err := m.recordFreshNonce(outcome.Claims); err != nil {
			return err
		}
		return m.installFromOutcome(outcome, activationKey, nil)
	}

	resp, err := m.cfg.ActivationClient.Activate(ctx, ActivationRequest{
		ActivationKey:          activationKey,
		DevicePublicKey:        encodeSegment(m.identity.PublicKey),
		DevicePubkeyThumbprint: m.identity.Thumbprint,
		DeviceFingerprintHash:  m.identity.Fingerprint.Hash,
		DeviceName:             deviceName(),
		Platform:               platformName(),
		AppVersion:             m.cfg.AppVersion,
	})
	if err != nil {
		return fmt.Errorf("license: activate: %w", err)
	}
	outcome, err := m.verifier.Verify(resp.LicenseToken)
	if err != nil {
		return fmt.Errorf("license: server-issued token rejected: %w", err)
	}
	if err := m.recordFreshNonce(outcome.Claims); err != nil {
		return err
	}
	refreshAfter := resp.RefreshAfter.UTC()
	return m.installFromOutcome(outcome, resp.LicenseToken, &refreshAfter)
}

// Refresh forces a refresh against the licensing server now. Returns nil if
// the refresh succeeded and the new token verified.
func (m *Manager) Refresh(ctx context.Context) error {
	m.mu.RLock()
	current := m.current
	m.mu.RUnlock()
	if current == nil {
		return errors.New("license: no license to refresh")
	}
	resp, err := m.cfg.ActivationClient.Refresh(ctx, RefreshRequest{
		LicenseID:              current.LicenseID,
		DeviceID:               current.DeviceID,
		DevicePubkeyThumbprint: m.identity.Thumbprint,
	})
	if err != nil {
		return fmt.Errorf("license: refresh: %w", err)
	}
	outcome, err := m.verifier.Verify(resp.LicenseToken)
	if err != nil {
		return fmt.Errorf("license: refreshed token rejected: %w", err)
	}
	if err := m.recordFreshNonce(outcome.Claims); err != nil {
		return err
	}
	refreshAfter := resp.RefreshAfter.UTC()
	return m.installFromOutcome(outcome, resp.LicenseToken, &refreshAfter)
}

// looksLikeLicenseToken reports whether s is structurally a compact license
// token (three non-empty base64url segments separated by dots). It is a
// cheap heuristic used by Activate to decide between the direct-token path
// and the server-exchange path. False positives are harmless: a non-token
// string that happens to have three dot-separated segments will simply fail
// verification and return its real error.
func looksLikeLicenseToken(s string) bool {
	if len(s) < 40 {
		// A real token is at least header(~40) + "." + payload(~200) + "." +
		// signature(43) ≈ 290 chars. Short activation codes are far smaller.
		return false
	}
	dots := 0
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			if i == start {
				return false // empty segment
			}
			dots++
			start = i + 1
		}
	}
	if start == len(s) {
		return false // trailing empty segment
	}
	return dots == 2
}

// recordFreshNonce rejects a freshly-arrived token whose nonce was already
// observed for its license. This is the network-boundary replay check: a
// network-captured license cannot be re-used to activate after its issuing
// session has ended. Local cache loads bypass this check (they go straight
// through Verifier.Verify in NewManager), because the cached token is, by
// definition, the one we previously accepted.
func (m *Manager) recordFreshNonce(claims *Claims) error {
	if claims == nil || claims.Nonce == "" || m.cfg.ReplayCache == nil {
		return nil
	}
	expiresAt := time.Unix(claims.ExpiresAt, 0).UTC()
	seen, err := m.cfg.ReplayCache.Seen(claims.LicenseID, claims.Nonce, expiresAt)
	if err != nil {
		return fmt.Errorf("license: replay cache: %w", err)
	}
	if seen {
		return &VerifyError{Reason: ErrReplayNonce}
	}
	return nil
}

// Deactivate wipes the local cache and notifies the server. After this call
// the manager is StateUnlicensed and the device identity is erased, so a fresh
// activation produces a brand-new keypair.
func (m *Manager) Deactivate(ctx context.Context) error {
	m.mu.RLock()
	current := m.current
	m.mu.RUnlock()

	// Notify server best-effort. A network failure here must not strand the
	// user: we still wipe locally and let the server-side seat eventually time
	// out / be reclaimed via the admin portal. The device id alone is enough
	// for the server's Deactivate (it proved ownership by verifying a signed
	// license containing it); the thumbprint check is enforced only when the
	// admin portal supplies one.
	if current != nil {
		_ = m.cfg.ActivationClient.Deactivate(ctx, DeactivateRequest{
			LicenseID: current.LicenseID,
			DeviceID:  current.DeviceID,
		})
	}
	if err := m.store.Delete(); err != nil {
		return err
	}
	if err := EraseDeviceIdentity(m.cfg.SecretStore); err != nil {
		return err
	}
	// Reload identity (will regenerate) and rebuild the verifier to bind to the
	// new thumbprint.
	identity, err := LoadOrCreateDeviceIdentity(m.cfg.SecretStore)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.identity = identity
	m.verifier = NewVerifier(VerifyOpts{
		KeyResolver:            m.cfg.KeyResolver,
		Clock:                  m.cfg.Clock,
		DevicePubkeyThumbprint: identity.Thumbprint,
		AppVersion:             m.cfg.AppVersion,
	})
	m.current = nil
	m.currentState = StateUnlicensed
	m.refreshAfter = nil
	m.mu.Unlock()
	return nil
}

// Status returns a snapshot of the current license state for the API/UI.
func (m *Manager) Status() StatusResponse {
	m.mu.RLock()
	defer m.mu.RUnlock()
	resp := StatusResponse{
		State:      m.currentState,
		HasLicense: m.current != nil,
	}
	if m.current != nil {
		resp.Plan = m.current.Plan
		resp.SeatID = m.current.SeatID
		resp.DeviceID = m.current.DeviceID
		resp.Features = append([]FeatureFlag(nil), m.current.Features...)
		if m.current.ExpiresAt > 0 {
			t := time.Unix(m.current.ExpiresAt, 0).UTC()
			resp.ExpiresAt = &t
		}
		if m.current.OfflineGraceUntil > 0 {
			t := time.Unix(m.current.OfflineGraceUntil, 0).UTC()
			resp.GraceUntil = &t
		}
	}
	if m.refreshAfter != nil {
		t := *m.refreshAfter
		resp.RefreshAfter = &t
	}
	now := m.cfg.Clock.Now().UTC()
	resp.ServerTime = &now
	return resp
}

// HasFeature reports whether the current license grants feature f. Always
// returns false when no license is active or the state is not Licensed/Grace.
func (m *Manager) HasFeature(f FeatureFlag) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.current == nil {
		return false
	}
	switch m.currentState {
	case StateLicensed, StateGrace:
		return m.current.HasFeature(f)
	default:
		return false
	}
}

// installFromOutcome persists a freshly-verified token and updates state under
// the lock. Caller must have already verified the token.
func (m *Manager) installFromOutcome(outcome VerifyOutcome, token string, refreshAfter *time.Time) error {
	if err := m.store.Save(token, refreshAfter); err != nil {
		return err
	}
	m.mu.Lock()
	m.current = outcome.Claims
	m.currentState = outcome.State
	m.refreshAfter = refreshAfter
	m.mu.Unlock()
	return nil
}

// refreshLoop periodically refreshes the license while one is active.
func (m *Manager) refreshLoop(ctx context.Context) {
	defer close(m.done)
	t := time.NewTicker(m.cfg.RefreshInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// Skip when no license or when no server is configured (Refresh
			// would just return an error every tick).
			m.mu.RLock()
			hasLicense := m.current != nil
			m.mu.RUnlock()
			if !hasLicense {
				continue
			}
			if _, noop := m.cfg.ActivationClient.(NoopActivationClient); noop {
				continue
			}
			// A failed refresh is non-fatal: the cached license is still
			// locally valid until its own expiry.
			_ = m.Refresh(ctx)
		}
	}
}

// classifyLoadError maps a verifier error encountered at boot to a coarse
// state for the status snapshot.
func classifyLoadError(err error) LicenseStateKind {
	switch {
	case IsVerify(err, ErrExpired), IsVerify(err, ErrGraceExpired):
		return StateExpired
	case IsVerify(err, ErrWrongDevice), IsVerify(err, ErrBadSignature), IsVerify(err, ErrUnknownKey):
		// A bad-signature / wrong-device / unknown-key cache is unusable.
		return StateUnlicensed
	default:
		return StateUnlicensed
	}
}

// deviceName / platformName return human-readable metadata sent to the server.
// They live here (rather than in fingerprint.go) because they are user-facing
// labels, not fingerprint inputs.
func deviceName() string {
	host, _ := os.Hostname()
	if host == "" {
		return "TasteCode device"
	}
	return host
}

func platformName() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}
