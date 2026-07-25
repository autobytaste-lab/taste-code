// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// serviceTestEnv wires a Service against a MemoryRepository with a known
// account/plan/subscription/seat, plus a test Ed25519 signer. The clock is
// backed by a mutable *time.Time so tests can advance time after construction.
type serviceTestEnv struct {
	repo   *MemoryRepository
	svc    *Service
	signer *Signer
	now    *time.Time
	seatID SeatID
}

func newServiceTestEnv(t *testing.T) serviceTestEnv {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewSignerFromHex("v1", hexEncode(priv))
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 7, 25, 12, 0, 0, 0, time.UTC)
	nowPtr := &now
	clock := func() time.Time { return *nowPtr }
	repo := NewMemoryRepository()

	// Seed: one account, one plan (1 seat, 1 device), one subscription,
	// one available seat whose id doubles as the activation key.
	account := Account{
		ID:        AccountID("acc_test"),
		Email:     "alice@example.com",
		Status:    AccountStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
	plan := Plan{
		ID:                PlanID("individual"),
		Name:              "Individual",
		SeatCount:         1,
		MaxDevicesPerSeat: 1,
		Features:          []string{"local_runtime", "agents"},
		OfflineGraceDays:  14,
	}
	sub := Subscription{
		ID:        SubscriptionID("sub_test"),
		AccountID: account.ID,
		PlanID:    plan.ID,
		Status:    SubscriptionStatusActive,
		SeatCount: 1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	seat := Seat{
		ID:             SeatID("seat_test"),
		AccountID:      account.ID,
		SubscriptionID: sub.ID,
		Status:         SeatStatusAvailable,
		DeviceLimit:    1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	for _, save := range []func() error{
		func() error { return repo.SaveAccount(context.Background(), account) },
		func() error { return repo.SavePlan(context.Background(), plan) },
		func() error { return repo.SaveSubscription(context.Background(), sub) },
		func() error { return repo.SaveSeat(context.Background(), seat) },
	} {
		if err := save(); err != nil {
			t.Fatal(err)
		}
	}

	svc, err := NewService(repo, signer, clock, ServiceConfig{TokenTTL: 3 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	_ = pub
	return serviceTestEnv{repo: repo, svc: svc, signer: signer, now: nowPtr, seatID: seat.ID}
}

// hexEncode/privKey are tiny helpers to avoid pulling encoding/hex into the
// test file's import list more than once.
func hexEncode(b []byte) string {
	const chars = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = chars[v>>4]
		out[i*2+1] = chars[v&0xf]
	}
	return string(out)
}

func sampleActivateRequest(thumbprint string) ActivateRequest {
	return ActivateRequest{
		ActivationKey:          "seat_test",
		DevicePublicKey:        "pk-sample",
		DevicePubkeyThumbprint: thumbprint,
		DeviceFingerprintHash:  "fp-sample",
		DeviceName:             "Alice MacBook",
		Platform:               "darwin/arm64",
		AppVersion:             "1.0.0",
		RemoteAddr:             "127.0.0.1",
	}
}

// --- Activate ---

func TestService_Activate_Success(t *testing.T) {
	env := newServiceTestEnv(t)
	res, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	if err != nil {
		t.Fatalf("activate: %v", err)
	}
	if res.LicenseToken == "" {
		t.Fatal("expected license token")
	}
	if res.DeviceID == "" {
		t.Fatal("expected device id")
	}
	// The returned token must verify with the signer's public key.
	claims, err := parseTokenForTest(res.LicenseToken, env.signer)
	if err != nil {
		t.Fatalf("verify issued token: %v", err)
	}
	if claims.DevicePubkeyThumbprint != "TP_A" {
		t.Errorf("claims thumbprint = %q, want TP_A", claims.DevicePubkeyThumbprint)
	}
	if claims.Plan != "individual" {
		t.Errorf("claims plan = %q", claims.Plan)
	}
	if !claims.HasFeature(license.FeatureAgents) {
		t.Errorf("expected FeatureAgents in %v", claims.Features)
	}

	// The seat should now be assigned.
	seat, _, _ := env.repo.GetSeat(context.Background(), env.seatID)
	if seat.Status != SeatStatusAssigned {
		t.Errorf("seat status = %q, want assigned", seat.Status)
	}
}

func TestService_Activate_ReactivatesKnownDevice(t *testing.T) {
	// Activating twice with the same thumbprint should NOT consume a second
	// seat/device slot — it refreshes the existing device.
	env := newServiceTestEnv(t)
	if _, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A")); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A")); err != nil {
		t.Fatalf("second activate (reactivation): %v", err)
	}
	devices, _ := env.repo.ListDevicesBySeat(context.Background(), env.seatID)
	if len(devices) != 1 {
		t.Errorf("expected 1 device after reactivation, got %d", len(devices))
	}
}

func TestService_Activate_RejectsUnknownKey(t *testing.T) {
	env := newServiceTestEnv(t)
	req := sampleActivateRequest("TP_A")
	req.ActivationKey = "seat-does-not-exist"
	_, err := env.svc.Activate(context.Background(), req)
	if !errors.Is(err, ErrActivationKeyNotFound) {
		t.Fatalf("expected ErrActivationKeyNotFound, got %v", err)
	}
}

func TestService_Activate_RejectsCanceledSubscription(t *testing.T) {
	env := newServiceTestEnv(t)
	// Flip the subscription to canceled and re-save.
	sub, _, _ := env.repo.GetSubscription(context.Background(), "sub_test")
	sub.Status = SubscriptionStatusCanceled
	_ = env.repo.SaveSubscription(context.Background(), sub)

	_, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	if !errors.Is(err, ErrSubscriptionNotActive) {
		t.Fatalf("expected ErrSubscriptionNotActive, got %v", err)
	}
}

func TestService_Activate_EnforcesDeviceLimit(t *testing.T) {
	// Plan allows 1 device per seat. Activating a second distinct device
	// must be rejected with ErrDeviceLimitReached.
	env := newServiceTestEnv(t)
	if _, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A")); err != nil {
		t.Fatal(err)
	}
	_, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_B"))
	if !errors.Is(err, ErrDeviceLimitReached) {
		t.Fatalf("expected ErrDeviceLimitReached for 2nd device, got %v", err)
	}
}

func TestService_Activate_RejectsBlockedDevice(t *testing.T) {
	env := newServiceTestEnv(t)
	// First activation registers the device.
	res, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	if err != nil {
		t.Fatal(err)
	}
	// Block it server-side.
	dev, _, _ := env.repo.GetDevice(context.Background(), res.DeviceID)
	dev.Status = DeviceStatusBlocked
	_ = env.repo.SaveDevice(context.Background(), dev)

	_, err = env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	if !errors.Is(err, ErrDeviceBlocked) {
		t.Fatalf("expected ErrDeviceBlocked, got %v", err)
	}
}

// --- Refresh ---

func TestService_Refresh_Success(t *testing.T) {
	env := newServiceTestEnv(t)
	act, err := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	if err != nil {
		t.Fatal(err)
	}
	// Advance time past the original token's expiry.
	*env.now = env.now.Add(4 * 24 * time.Hour)

	res, err := env.svc.Refresh(context.Background(), RefreshInput{
		DeviceID:               act.DeviceID,
		DevicePubkeyThumbprint: "TP_A",
	})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	// The new token must verify and have a fresh expiry.
	claims, err := parseTokenForTest(res.LicenseToken, env.signer)
	if err != nil {
		t.Fatalf("verify refreshed token: %v", err)
	}
	if claims.ExpiresAt <= env.now.Unix() {
		t.Errorf("refreshed token already expired")
	}
}

func TestService_Refresh_HonorsBlock(t *testing.T) {
	// A device blocked server-side must lose access at its next refresh.
	env := newServiceTestEnv(t)
	act, _ := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	dev, _, _ := env.repo.GetDevice(context.Background(), act.DeviceID)
	dev.Status = DeviceStatusBlocked
	_ = env.repo.SaveDevice(context.Background(), dev)

	_, err := env.svc.Refresh(context.Background(), RefreshInput{
		DeviceID:               act.DeviceID,
		DevicePubkeyThumbprint: "TP_A",
	})
	if !errors.Is(err, ErrDeviceBlocked) {
		t.Fatalf("expected ErrDeviceBlocked on refresh, got %v", err)
	}
}

func TestService_Refresh_HonorsCanceledSubscription(t *testing.T) {
	env := newServiceTestEnv(t)
	act, _ := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	sub, _, _ := env.repo.GetSubscription(context.Background(), "sub_test")
	sub.Status = SubscriptionStatusCanceled
	_ = env.repo.SaveSubscription(context.Background(), sub)

	_, err := env.svc.Refresh(context.Background(), RefreshInput{
		DeviceID:               act.DeviceID,
		DevicePubkeyThumbprint: "TP_A",
	})
	if !errors.Is(err, ErrSubscriptionNotActive) {
		t.Fatalf("expected ErrSubscriptionNotActive on refresh, got %v", err)
	}
}

func TestService_Refresh_RejectsThumbprintMismatch(t *testing.T) {
	env := newServiceTestEnv(t)
	act, _ := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))
	_, err := env.svc.Refresh(context.Background(), RefreshInput{
		DeviceID:               act.DeviceID,
		DevicePubkeyThumbprint: "SOMEONE_ELSE",
	})
	if !errors.Is(err, ErrDeviceThumbprintMismatch) {
		t.Fatalf("expected ErrDeviceThumbprintMismatch, got %v", err)
	}
}

// --- Deactivate ---

func TestService_Deactivate_Success(t *testing.T) {
	env := newServiceTestEnv(t)
	act, _ := env.svc.Activate(context.Background(), sampleActivateRequest("TP_A"))

	if err := env.svc.Deactivate(context.Background(), DeactivateInput{
		DeviceID:               act.DeviceID,
		DevicePubkeyThumbprint: "TP_A",
	}); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	// Device is deactivated.
	dev, _, _ := env.repo.GetDevice(context.Background(), act.DeviceID)
	if dev.Status != DeviceStatusDeactivated {
		t.Errorf("device status = %q, want deactivated", dev.Status)
	}
	if dev.DeactivatedAt == nil {
		t.Errorf("expected deactivated_at to be set")
	}

	// Seat is released back to available.
	seat, _, _ := env.repo.GetSeat(context.Background(), env.seatID)
	if seat.Status != SeatStatusAvailable {
		t.Errorf("seat status = %q, want available after deactivate", seat.Status)
	}

	// Prior issuance is revoked.
	_, found, _ := env.repo.LatestIssuanceForDevice(context.Background(), act.DeviceID)
	if found {
		t.Errorf("expected no active issuance after deactivate")
	}
}

// --- Repository round-trip (SQLite) ---

func TestSQLiteRepository_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	repo, err := OpenSQLiteRepository(dir + "/license.sqlite")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer repo.Close()

	ctx := context.Background()
	now := time.Now().UTC()
	if err := repo.SaveAccount(ctx, Account{ID: "acc_1", Email: "x@y.z", Status: AccountStatusActive, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	got, found, err := repo.GetAccount(ctx, "acc_1")
	if err != nil || !found {
		t.Fatalf("get account: found=%v err=%v", found, err)
	}
	if got.Email != "x@y.z" {
		t.Errorf("email = %q", got.Email)
	}

	// Unique email index: a second account with the same email must fail.
	if err := repo.SaveAccount(ctx, Account{ID: "acc_2", Email: "x@y.z", Status: AccountStatusActive, CreatedAt: now, UpdatedAt: now}); err == nil {
		t.Errorf("expected unique-email violation")
	}

	// Unique device thumbprint index. Seed the parent rows first so the
	// foreign-key constraints on devices are satisfied.
	if err := repo.SavePlan(ctx, Plan{ID: "plan_1", Name: "P", SeatCount: 1}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveSubscription(ctx, Subscription{ID: "sub_1", AccountID: "acc_1", PlanID: "plan_1", Status: SubscriptionStatusActive, SeatCount: 1, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveSeat(ctx, Seat{ID: "seat_1", AccountID: "acc_1", SubscriptionID: "sub_1", Status: SeatStatusAvailable, DeviceLimit: 1, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveDevice(ctx, Device{ID: "dev_1", AccountID: "acc_1", SeatID: "seat_1", PublicKey: "pk", PublicKeyThumbprint: "TP", Status: DeviceStatusActive, ActivatedAt: now, LastSeenAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveDevice(ctx, Device{ID: "dev_2", AccountID: "acc_1", SeatID: "seat_1", PublicKey: "pk2", PublicKeyThumbprint: "TP", Status: DeviceStatusActive, ActivatedAt: now, LastSeenAt: now}); err == nil {
		t.Errorf("expected unique-thumbprint violation")
	}
}

// parseTokenForTest verifies a token with the given signer's key, returning
// the parsed claims. Uses internal/license's ParseAndVerify directly.
func parseTokenForTest(token string, signer *Signer) (license.Claims, error) {
	kr := staticResolver{kid: signer.KeyID(), pub: signer.PublicKey()}
	_, claims, err := license.ParseAndVerify(token, kr)
	return claims, err
}

type staticResolver struct {
	kid string
	pub ed25519.PublicKey
}

func (r staticResolver) PublicKey(kid string) (ed25519.PublicKey, bool) {
	if kid == r.kid {
		return r.pub, true
	}
	return nil, false
}
