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
	"time"
)

// LicenseDir returns the directory holding the license cache for a given
// workspace root (typically <cwd>/.tastecode/license). Callers should create
// the directory with mode 0700 before writing.
func LicenseDir(workspaceRoot string) string {
	return filepath.Join(workspaceRoot, ".tastecode", "license")
}

// cachedLicense is the on-disk shape of the license cache. It carries the raw
// signed token plus a few derived fields used by the refresh loop.
type cachedLicense struct {
	Token       string    `json:"token"`
	StoredAt    time.Time `json:"stored_at"`
	RefreshAfter *time.Time `json:"refresh_after,omitempty"`
}

// FileStore persists the cached license token and the replay-nonce cache to
// disk under <root>/.tastecode/license/. Writes are atomic (tmp-file + rename)
// so a crash mid-write cannot corrupt the cache.
//
// The cache directory is created with mode 0700 and files with 0600. The
// cached token itself is signed and integrity-checked on load, so an attacker
// who can read these files gains nothing they could not gain from a network
// capture — the license is bound to this device's keypair either way.
type FileStore struct {
	mu       sync.Mutex
	root     string
	dir      string
	now      func() time.Time
}

// NewFileStore returns a FileStore rooted at the given workspace root. The
// cache directory is created lazily on first write.
func NewFileStore(workspaceRoot string) *FileStore {
	return &FileStore{
		root: workspaceRoot,
		dir:  LicenseDir(workspaceRoot),
		now:  time.Now,
	}
}

// licensePath / replayPath are the canonical file locations.
func (s *FileStore) licensePath() string { return filepath.Join(s.dir, "license.json") }
func (s *FileStore) replayPath() string  { return filepath.Join(s.dir, "replay_cache.json") }

// Load returns the cached license token and refresh metadata. Returns ("", nil)
// when no license is cached.
func (s *FileStore) Load() (token string, refreshAfter *time.Time, err error) {
	data, err := os.ReadFile(s.licensePath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil, nil
		}
		return "", nil, fmt.Errorf("license: read cache: %w", err)
	}
	var c cachedLicense
	if err := json.Unmarshal(data, &c); err != nil {
		return "", nil, fmt.Errorf("license: parse cache: %w", err)
	}
	return c.Token, c.RefreshAfter, nil
}

// Save persists the token and refresh metadata atomically.
func (s *FileStore) Save(token string, refreshAfter *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("license: mkdir cache: %w", err)
	}
	c := cachedLicense{Token: token, StoredAt: s.now().UTC()}
	if refreshAfter != nil {
		t := *refreshAfter
		c.RefreshAfter = &t
	}
	return atomicWriteJSON(s.licensePath(), c, 0o600)
}

// Delete removes the cached license. A missing cache is not an error.
func (s *FileStore) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.licensePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("license: delete cache: %w", err)
	}
	return nil
}

// replayEntry is one record in the replay cache. Entries are pruned once their
// owning license has been expired longer than a safety margin.
type replayEntry struct {
	LicenseID string    `json:"license_id"`
	Nonce     string    `json:"nonce"`
	ExpiresAt time.Time `json:"expires_at"`
	FirstSeen time.Time `json:"first_seen"`
}

// replayFile is the on-disk shape of replay_cache.json.
type replayFile struct {
	Entries []replayEntry `json:"entries"`
}

// Seen implements ReplayCache. It prunes expired entries on every call so the
// file does not grow without bound. Concurrent calls are serialized by s.mu.
func (s *FileStore) Seen(licenseID, nonce string, expiresAt time.Time) (bool, error) {
	if nonce == "" {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rf, err := s.loadReplay()
	if err != nil {
		return false, err
	}
	now := s.now()
	// Prune entries past expiry plus a 7-day safety margin. This bounds file
	// growth and also lets a legitimately-refreshed license (new nonce) succeed
	// even if an old token was replayed shortly after expiry.
	cutoff := now.Add(-7 * 24 * time.Hour)
	kept := rf.Entries[:0]
	for _, e := range rf.Entries {
		if e.ExpiresAt.After(cutoff) {
			kept = append(kept, e)
		}
	}
	rf.Entries = kept

	// Search for the nonce within its owning license.
	for _, e := range rf.Entries {
		if e.LicenseID == licenseID && e.Nonce == nonce {
			// Already observed — replay. Still persist the (now-pruned) file so
			// the prune takes effect.
			_ = s.saveReplay(rf)
			return true, nil
		}
	}

	rf.Entries = append(rf.Entries, replayEntry{
		LicenseID: licenseID,
		Nonce:     nonce,
		ExpiresAt: expiresAt.UTC(),
		FirstSeen: now.UTC(),
	})
	if err := s.saveReplay(rf); err != nil {
		return false, err
	}
	return false, nil
}

// loadReplay reads replay_cache.json. A missing file returns an empty set.
func (s *FileStore) loadReplay() (replayFile, error) {
	data, err := os.ReadFile(s.replayPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return replayFile{}, nil
		}
		return replayFile{}, fmt.Errorf("license: read replay cache: %w", err)
	}
	var rf replayFile
	if err := json.Unmarshal(data, &rf); err != nil {
		// A corrupt replay cache is non-fatal: reset it. Losing replay history
		// weakens protection slightly but is preferable to bricking activation.
		return replayFile{}, nil
	}
	return rf, nil
}

func (s *FileStore) saveReplay(rf replayFile) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("license: mkdir replay cache: %w", err)
	}
	return atomicWriteJSON(s.replayPath(), rf, 0o600)
}

// atomicWriteJSON marshals v to a temp file alongside path, then renames it
// into place. The temp file is created with the same mode as the final file.
// Mirrors the savePairedTokensLocked pattern in webui/auth_pairing_handlers.go.
func atomicWriteJSON(path string, v any, mode os.FileMode) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("create tmp: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod tmp: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write tmp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close tmp: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename tmp: %w", err)
	}
	cleanup = false
	return nil
}

var _ ReplayCache = (*FileStore)(nil)
