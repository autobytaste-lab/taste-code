// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// SecretStore persists small blobs (the device private key, install ID, and
// install secret) in the host's secure storage: macOS Keychain, Windows DPAPI,
// Linux Secret Service, with an encrypted-file fallback. The concrete backend
// is selected at the call site (see NewKeychainSecretStore).
type SecretStore interface {
	// Get returns the value for key. A missing key returns ("", false, nil).
	// Any other failure returns ("", false, err).
	Get(key string) (string, bool, error)
	// Set stores value under key, overwriting any prior value.
	Set(key, value string) error
	// Delete removes the value for key. Missing keys are not an error.
	Delete(key string) error
}

// Secret-store key names. Namespaced under "tastecode.license.*" to avoid
// collision with the runtime auth token store ("tastecode.runtimeAuthToken").
const (
	keyDevicePrivateKey = "tastecode.license.device_private_key" // hex(ed25519 private key)
	keyInstallID        = "tastecode.license.install_id"          // uuid string
	keyInstallSecret    = "tastecode.license.install_secret"      // base64url random 32B
)

// DeviceIdentity bundles the material that uniquely identifies this install:
// the Ed25519 keypair, the public-key thumbprint used for license binding, the
// random install ID/secret that anchor the fingerprint across hardware changes,
// and the computed Fingerprint.
type DeviceIdentity struct {
	PrivateKey     ed25519.PrivateKey
	PublicKey      ed25519.PublicKey
	Thumbprint     string // base64url SHA-256 of PublicKey
	InstallID      string
	InstallSecret  string
	Fingerprint    Fingerprint
}

// LoadOrCreateDeviceIdentity returns the persisted device identity, creating
// and persisting it on first run. The private key never leaves SecretStore in
// plaintext: it is only returned in memory to the caller, never written to disk
// unencrypted.
//
// If a partial identity exists (e.g. install_id but no key), the missing parts
// are generated and persisted without disturbing the existing parts, so a
// keychain reset does not need to nuke install identity unless desired.
func LoadOrCreateDeviceIdentity(store SecretStore) (DeviceIdentity, error) {
	if store == nil {
		return DeviceIdentity{}, errors.New("license: nil SecretStore")
	}

	privateHex, _, err := store.Get(keyDevicePrivateKey)
	if err != nil {
		return DeviceIdentity{}, fmt.Errorf("license: read device key: %w", err)
	}

	var (
		priv ed25519.PrivateKey
		pub  ed25519.PublicKey
	)
	if privateHex != "" {
		raw, err := hex.DecodeString(privateHex)
		if err != nil || len(raw) != ed25519.PrivateKeySize {
			// Corrupt or wrong-size stored key. Refuse to silently overwrite:
			// surface the error so the operator can decide whether to wipe.
			return DeviceIdentity{}, fmt.Errorf("license: stored device key is corrupt (len=%d)", len(raw))
		}
		priv = ed25519.PrivateKey(raw)
		pub = priv.Public().(ed25519.PublicKey)
	} else {
		pub, priv, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return DeviceIdentity{}, fmt.Errorf("license: generate keypair: %w", err)
		}
		if err := store.Set(keyDevicePrivateKey, hex.EncodeToString(priv)); err != nil {
			return DeviceIdentity{}, fmt.Errorf("license: persist device key: %w", err)
		}
	}

	installID, err := loadOrCreateRandom(store, keyInstallID, newInstallID)
	if err != nil {
		return DeviceIdentity{}, fmt.Errorf("license: install id: %w", err)
	}
	installSecret, err := loadOrCreateRandom(store, keyInstallSecret, newInstallSecret)
	if err != nil {
		return DeviceIdentity{}, fmt.Errorf("license: install secret: %w", err)
	}

	osInput := GatherFingerprintInput()
	osInput.InstallID = installID
	osInput.InstallSecret = installSecret

	return DeviceIdentity{
		PrivateKey:    priv,
		PublicKey:     pub,
		Thumbprint:    PubkeyThumbprint(pub),
		InstallID:     installID,
		InstallSecret: installSecret,
		Fingerprint:   ComputeFingerprint(osInput),
	}, nil
}

// EraseDeviceIdentity removes all device-identity material from the store. Used
// by Deactivate to fully reset the install. After erasure, the next call to
// LoadOrCreateDeviceIdentity produces a brand-new identity.
func EraseDeviceIdentity(store SecretStore) error {
	if store == nil {
		return errors.New("license: nil SecretStore")
	}
	for _, k := range []string{keyDevicePrivateKey, keyInstallID, keyInstallSecret} {
		if err := store.Delete(k); err != nil {
			return fmt.Errorf("license: erase %s: %w", k, err)
		}
	}
	return nil
}

// loadOrCreateRandom returns the stored value for key, generating and
// persisting a fresh one via gen if absent. The gen callback lets us produce
// distinct formats (UUID vs random base64url) per slot.
func loadOrCreateRandom(store SecretStore, key string, gen func() (string, error)) (string, error) {
	if v, _, err := store.Get(key); err != nil {
		return "", err
	} else if v != "" {
		return v, nil
	}
	v, err := gen()
	if err != nil {
		return "", err
	}
	if err := store.Set(key, v); err != nil {
		return "", err
	}
	return v, nil
}

func newInstallID() (string, error) {
	return uuid.NewString(), nil
}

func newInstallSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// MemorySecretStore is an in-memory SecretStore. Useful for tests and for
// ephemeral runs that should not touch the keychain. NOT appropriate for
// production persistence (state is lost on exit).
type MemorySecretStore struct {
	data map[string]string
}

// NewMemorySecretStore returns an empty in-memory secret store.
func NewMemorySecretStore() *MemorySecretStore {
	return &MemorySecretStore{data: make(map[string]string)}
}

// Get implements SecretStore.
func (m *MemorySecretStore) Get(key string) (string, bool, error) {
	v, ok := m.data[key]
	return v, ok, nil
}

// Set implements SecretStore.
func (m *MemorySecretStore) Set(key, value string) error {
	m.data[key] = value
	return nil
}

// Delete implements SecretStore.
func (m *MemorySecretStore) Delete(key string) error {
	delete(m.data, key)
	return nil
}

var _ SecretStore = (*MemorySecretStore)(nil)
