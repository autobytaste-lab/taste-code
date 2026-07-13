// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"testing"
	"time"
)

// TestAuthServiceBootstrapPairValidateRevoke verifies the behavior covered by auth service
// bootstrap pair validate revoke.
func TestAuthServiceBootstrapPairValidateRevoke(t *testing.T) {
	ctx := context.Background()
	repo := NewMemoryRepository()
	clock := func() time.Time { return time.Unix(1700000000, 0).UTC() }
	auth := NewAuthService(repo, clock)

	owner, err := auth.BootstrapOwner(ctx)
	if err != nil {
		t.Fatalf("BootstrapOwner: %v", err)
	}
	if owner.ID == "" {
		t.Fatalf("owner id is empty")
	}

	pairing, err := auth.StartPairing(ctx, owner.ID, "iPhone")
	if err != nil {
		t.Fatalf("StartPairing: %v", err)
	}
	if pairing.Code == "" || pairing.PairingID == "" {
		t.Fatalf("pairing response missing fields: %#v", pairing)
	}

	credential, device, err := auth.CompletePairing(ctx, pairing.PairingID, pairing.Code)
	if err != nil {
		t.Fatalf("CompletePairing: %v", err)
	}
	if credential == "" || device.ID == "" {
		t.Fatalf("credential=%q device=%#v", credential, device)
	}
	if device.CredentialHash == credential {
		t.Fatalf("credential stored in plaintext")
	}

	validated, ok, err := auth.ValidateCredential(ctx, credential)
	if err != nil || !ok {
		t.Fatalf("ValidateCredential ok=%v err=%v", ok, err)
	}
	if validated.ID != device.ID {
		t.Fatalf("validated device = %q", validated.ID)
	}

	if err := auth.RevokeDevice(ctx, device.ID); err != nil {
		t.Fatalf("RevokeDevice: %v", err)
	}
	_, ok, err = auth.ValidateCredential(ctx, credential)
	if err != nil {
		t.Fatalf("ValidateCredential after revoke: %v", err)
	}
	if ok {
		t.Fatalf("revoked credential validated")
	}
}
