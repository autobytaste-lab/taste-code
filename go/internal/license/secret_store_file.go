// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FileSecretStore persists device-identity secrets (private key, install id,
// install secret) as a JSON file with restrictive permissions.
//
// This is the DEFAULT backend used by the desktop runtime today. It is a
// pragmatic fallback for the OS keychain: the file is mode 0600 in a 0700
// directory under the user config home, so it is protected by the OS file
// permissions and (on macOS) by the user's FileVault encryption. A future
// hardening pass (Phase 6) will add a real Keychain/DPAPI/Secret-Service
// backend and make it the preferred store.
//
// Security note: unlike the cached license token (which is signed and
// integrity-checked on load), the private key in this file is plaintext.
// Anyone who can read this file can impersonate this device. That is the same
// threat model as a stolen keychain entry, and is why the file is 0600/0700.
type FileSecretStore struct {
	mu   sync.Mutex
	path string
}

// NewFileSecretStore returns a FileSecretStore backed by the given file path.
// The parent directory is created lazily on first Set.
func NewFileSecretStore(path string) *FileSecretStore {
	return &FileSecretStore{path: path}
}

// DefaultSecretStorePath returns the canonical secret-store path for a config
// home directory: <configHome>/tastecode/license-secrets.json.
func DefaultSecretStorePath(configHome string) string {
	return filepath.Join(configHome, "tastecode", "license-secrets.json")
}

// secretFile is the on-disk shape. It is a flat string map so the format can
// grow without schema migrations.
type secretFile struct {
	Secrets map[string]string `json:"secrets"`
}

// load reads the file. A missing file returns an empty secret set (not an
// error), so first-run initialization is seamless.
func (s *FileSecretStore) load() (secretFile, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return secretFile{Secrets: map[string]string{}}, nil
		}
		return secretFile{}, fmt.Errorf("license secret store: read: %w", err)
	}
	var sf secretFile
	if err := json.Unmarshal(data, &sf); err != nil {
		// A corrupt store is non-fatal: reset to empty so the device can
		// re-initialize. The license cache (signed) remains authoritative.
		return secretFile{Secrets: map[string]string{}}, nil
	}
	if sf.Secrets == nil {
		sf.Secrets = map[string]string{}
	}
	return sf, nil
}

// save writes the file atomically with mode 0600.
func (s *FileSecretStore) save(sf secretFile) error {
	return atomicWriteJSON(s.path, sf, 0o600)
}

// Get implements SecretStore.
func (s *FileSecretStore) Get(key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sf, err := s.load()
	if err != nil {
		return "", false, err
	}
	v, ok := sf.Secrets[key]
	return v, ok, nil
}

// Set implements SecretStore.
func (s *FileSecretStore) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sf, err := s.load()
	if err != nil {
		return err
	}
	sf.Secrets[key] = value
	return s.save(sf)
}

// Delete implements SecretStore.
func (s *FileSecretStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sf, err := s.load()
	if err != nil {
		return err
	}
	delete(sf.Secrets, key)
	return s.save(sf)
}

var _ SecretStore = (*FileSecretStore)(nil)
