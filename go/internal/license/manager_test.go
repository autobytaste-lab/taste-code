// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"
)

// fakeActivationClient is a test ActivationClient that mints licenses using a
// known signer. It lets the Manager exercise the activate/refresh/deactivate
// flow without a real licensing server.
type fakeActivationClient struct {
	signer      testSigner
	deviceID    string
	licenseID   string
	refreshAfter time.Time
	serverTime  time.Time
	activateErr error
}

func (f *fakeActivationClient) Activate(_ context.Context, req ActivationRequest) (ActivationResponse, error) {
	if f.activateErr != nil {
		return ActivationResponse{}, f.activateErr
	}
	return f.issue(req.DevicePubkeyThumbprint), nil
}

func (f *fakeActivationClient) Refresh(_ context.Context, req RefreshRequest) (ActivationResponse, error) {
	return f.issue(req.DevicePubkeyThumbprint), nil
}

func (f *fakeActivationClient) Deactivate(context.Context, DeactivateRequest) error { return nil }

func (f *fakeActivationClient) issue(thumbprint string) ActivationResponse {
	claims := baseClaims(f.serverTime)
	claims.DevicePubkeyThumbprint = thumbprint
	claims.DeviceID = f.deviceID
	claims.LicenseID = f.licenseID
	claims.Nonce = randNonce()
	tok, _ := Sign(claims, f.signer.kid, f.signer.priv)
	return ActivationResponse{LicenseToken: tok, RefreshAfter: f.refreshAfter, ServerTime: f.serverTime}
}

func randNonce() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return "n_" + encodeSegment(buf)
}

func newTestManager(t *testing.T, opts ManagerConfig) *Manager {
	t.Helper()
	dir := t.TempDir()
	if opts.WorkspaceRoot == "" {
		opts.WorkspaceRoot = dir
	}
	if opts.SecretStore == nil {
		opts.SecretStore = NewMemorySecretStore()
	}
	if opts.Clock == nil {
		opts.Clock = fixedClock(testNow)
	}
	m, err := NewManager(opts)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return m
}

// newTestManagerWithSigner is the common case: build a manager that trusts the
// given signer's key under kid "v1". Returns the manager so the caller can
// inspect identity / status.
func newTestManagerWithSigner(t *testing.T, signer testSigner, extra ...func(*ManagerConfig)) *Manager {
	t.Helper()
	cfg := ManagerConfig{KeyResolver: signer.resolver()}
	for _, e := range extra {
		e(&cfg)
	}
	return newTestManager(t, cfg)
}

func TestManager_StartsUnlicensed(t *testing.T) {
	signer := newTestSigner(t, "v1")
	m := newTestManagerWithSigner(t, signer)
	if s := m.Status(); s.State != StateUnlicensed {
		t.Fatalf("state = %q, want unlicensed", s.State)
	}
	if m.HasFeature(FeatureAgents) {
		t.Fatalf("unlicensed manager should not grant features")
	}
}

func TestManager_ActivateWithPreSignedLicense(t *testing.T) {
	// Local-only path: the user pastes a license that is already signed and
	// bound to this device's thumbprint.
	signer := newTestSigner(t, "v1")
	m := newTestManagerWithSigner(t, signer)

	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = m.Identity().Thumbprint
	claims.AppMinVersion = ""
	claims.AppMaxVersion = ""
	tok := signer.sign(t, claims)

	if err := m.Activate(context.Background(), tok); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if s := m.Status(); s.State != StateLicensed {
		t.Fatalf("state = %q, want licensed", s.State)
	}
	if !m.HasFeature(FeatureAgents) {
		t.Fatalf("licensed manager should grant FeatureAgents")
	}
}

func TestManager_ActivateWithWrongDeviceToken_Rejected(t *testing.T) {
	// A license bound to a different device's thumbprint must be rejected
	// even if the signature is otherwise valid.
	signer := newTestSigner(t, "v1")
	m := newTestManagerWithSigner(t, signer)

	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = "SOMEONE_ELSES_DEVICE"
	tok := signer.sign(t, claims)

	if err := m.Activate(context.Background(), tok); err == nil {
		t.Fatalf("expected activation to fail for wrong-device token")
	}
	if s := m.Status(); s.State != StateUnlicensed {
		t.Fatalf("state = %q, want unlicensed after failed activate", s.State)
	}
}

func TestManager_ActivateViaServerClient(t *testing.T) {
	signer := newTestSigner(t, "v1")
	client := &fakeActivationClient{
		signer:       signer,
		deviceID:     "dev_1",
		licenseID:    "lic_1",
		refreshAfter: testNow.Add(time.Hour),
		serverTime:   testNow,
	}
	m := newTestManagerWithSigner(t, signer, func(c *ManagerConfig) {
		c.ActivationClient = client
	})

	if err := m.Activate(context.Background(), "ACTIVATION-CODE-12345"); err != nil {
		t.Fatalf("activate: %v", err)
	}
	s := m.Status()
	if s.State != StateLicensed {
		t.Fatalf("state = %q, want licensed", s.State)
	}
	if s.DeviceID != "dev_1" {
		t.Fatalf("device id = %q", s.DeviceID)
	}
	if s.RefreshAfter == nil {
		t.Fatalf("expected refresh_after to be set")
	}
}

func TestManager_PersistsLicenseAcrossInstances(t *testing.T) {
	// The cached license must survive a Manager restart, so an activated app
	// stays activated without re-prompting.
	signer := newTestSigner(t, "v1")
	store := NewMemorySecretStore()
	dir := t.TempDir()

	m1 := newTestManagerWithSigner(t, signer, func(c *ManagerConfig) {
		c.WorkspaceRoot = dir
		c.SecretStore = store
	})
	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = m1.Identity().Thumbprint
	claims.AppMinVersion = ""
	claims.AppMaxVersion = ""
	tok := signer.sign(t, claims)
	if err := m1.Activate(context.Background(), tok); err != nil {
		t.Fatalf("activate: %v", err)
	}

	// Second instance with the same store + dir reuses the same device key and
	// the cached license.
	m2, err := NewManager(ManagerConfig{
		WorkspaceRoot: dir,
		SecretStore:   store,
		KeyResolver:   signer.resolver(),
		Clock:         fixedClock(testNow),
	})
	if err != nil {
		t.Fatalf("NewManager m2: %v", err)
	}
	if s := m2.Status(); s.State != StateLicensed {
		t.Fatalf("state after restart = %q, want licensed", s.State)
	}
	if m2.Identity().Thumbprint != m1.Identity().Thumbprint {
		t.Fatalf("device identity should be preserved across restarts")
	}
}

func TestManager_DeactivateErasesIdentityAndCachesUnlicensed(t *testing.T) {
	signer := newTestSigner(t, "v1")
	m := newTestManagerWithSigner(t, signer)

	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = m.Identity().Thumbprint
	claims.AppMinVersion = ""
	claims.AppMaxVersion = ""
	tok := signer.sign(t, claims)
	if err := m.Activate(context.Background(), tok); err != nil {
		t.Fatalf("activate: %v", err)
	}
	prevThumbprint := m.Identity().Thumbprint

	if err := m.Deactivate(context.Background()); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if s := m.Status(); s.State != StateUnlicensed {
		t.Fatalf("state = %q, want unlicensed after deactivate", s.State)
	}
	// Deactivation must have produced a fresh device identity.
	if m.Identity().Thumbprint == prevThumbprint {
		t.Fatalf("deactivate should regenerate device identity")
	}
	// The old token is now bound to a thumbprint this device no longer has.
	if err := m.Activate(context.Background(), tok); err == nil {
		t.Fatalf("old token should be rejected for new device identity")
	}
}

func TestManager_GateReturnsTypedError(t *testing.T) {
	signer := newTestSigner(t, "v1")
	m := newTestManagerWithSigner(t, signer)
	g := NewGate(m)

	if err := g.RequireFeature(FeatureAgents); err == nil {
		t.Fatalf("expected error when unlicensed")
	} else if !IsRequireFeature(err) {
		t.Fatalf("expected RequireFeatureError, got %T", err)
	}

	// Activate then check the gate passes.
	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = m.Identity().Thumbprint
	claims.AppMinVersion = ""
	claims.AppMaxVersion = ""
	tok := signer.sign(t, claims)
	if err := m.Activate(context.Background(), tok); err != nil {
		t.Fatalf("activate: %v", err)
	}
	if err := g.RequireFeature(FeatureAgents); err != nil {
		t.Fatalf("expected gate to pass after licensing, got %v", err)
	}
}

func TestManager_NilGateAlwaysPasses(t *testing.T) {
	// A nil Gate represents "licensing not initialized" (dev builds) and must
	// always grant. This is the escape hatch.
	var g *Gate
	if err := g.RequireFeature(FeatureAgents); err != nil {
		t.Fatalf("nil gate should pass, got %v", err)
	}
}

func TestManager_NoopClientWhenUnset(t *testing.T) {
	// Confirm that ManagerConfig.ActivationClient == nil defaults to the
	// NoopActivationClient. Activating a non-license string with no server
	// configured must fail cleanly (no panic), with an error mentioning the
	// missing server.
	signer := newTestSigner(t, "v1")
	m := newTestManagerWithSigner(t, signer)
	err := m.Activate(context.Background(), "definitely-not-a-license")
	if err == nil {
		t.Fatalf("expected activate to fail with noop client and invalid token")
	}
}

// Compile-time guard that the fake satisfies ActivationClient.
var _ ActivationClient = (*fakeActivationClient)(nil)

// Suppress unused-import in case the test file is trimmed.
var _ = ed25519.PublicKeySize

// memReplayStore is an in-memory ReplayCache shared across Manager instances
// in a single test.
type memReplayStore struct {
	seen map[string]bool
}

func newMemReplayStore() *memReplayStore {
	return &memReplayStore{seen: make(map[string]bool)}
}

func (m *memReplayStore) Seen(licenseID, nonce string, _ time.Time) (bool, error) {
	k := licenseID + ":" + nonce
	if m.seen[k] {
		return true, nil
	}
	m.seen[k] = true
	return false, nil
}

func TestManager_RejectsReplayedFreshNonce(t *testing.T) {
	// Two attempts to activate the same token (same license + nonce) must
	// succeed once and fail the second time, because the second is a replay
	// of a network-captured token.
	signer := newTestSigner(t, "v1")
	replay := newMemReplayStore()

	m := newTestManagerWithSigner(t, signer, func(c *ManagerConfig) {
		c.ReplayCache = replay
	})
	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = m.Identity().Thumbprint
	claims.AppMinVersion = ""
	claims.AppMaxVersion = ""
	tok := signer.sign(t, claims)

	if err := m.Activate(context.Background(), tok); err != nil {
		t.Fatalf("first activate: %v", err)
	}
	if err := m.Activate(context.Background(), tok); err == nil {
		t.Fatalf("second activate with same nonce should be rejected as replay")
	} else if !IsVerify(err, ErrReplayNonce) {
		t.Fatalf("expected ErrReplayNonce, got %v", err)
	}
}

func TestManager_ReloadFromCacheBypassesReplay(t *testing.T) {
	// Loading our own cached license at boot must NOT be treated as a replay.
	// This is the regression that motivated moving replay out of the verifier.
	signer := newTestSigner(t, "v1")
	replay := newMemReplayStore()
	store := NewMemorySecretStore()
	dir := t.TempDir()

	m1 := newTestManagerWithSigner(t, signer, func(c *ManagerConfig) {
		c.WorkspaceRoot = dir
		c.SecretStore = store
		c.ReplayCache = replay
	})
	claims := baseClaims(testNow)
	claims.DevicePubkeyThumbprint = m1.Identity().Thumbprint
	claims.AppMinVersion = ""
	claims.AppMaxVersion = ""
	tok := signer.sign(t, claims)
	if err := m1.Activate(context.Background(), tok); err != nil {
		t.Fatalf("activate: %v", err)
	}

	// Second instance reloads the SAME token from cache. The nonce is already
	// in the replay store, but cache-load must bypass that check.
	m2, err := NewManager(ManagerConfig{
		WorkspaceRoot: dir,
		SecretStore:   store,
		KeyResolver:   signer.resolver(),
		ReplayCache:   replay,
		Clock:         fixedClock(testNow),
	})
	if err != nil {
		t.Fatalf("NewManager m2: %v", err)
	}
	if s := m2.Status(); s.State != StateLicensed {
		t.Fatalf("state after reload = %q, want licensed (cache load must bypass replay)", s.State)
	}
}
