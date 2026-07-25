// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFingerprint_Stable(t *testing.T) {
	in := FingerprintInput{
		OS:            "darwin",
		Arch:          "arm64",
		Hostname:      "alice-mac",
		InstallID:     "11111111-1111-1111-1111-111111111111",
		InstallSecret: "aaaa",
	}
	a := ComputeFingerprint(in)
	b := ComputeFingerprint(in)
	if a.Hash != b.Hash {
		t.Fatalf("fingerprint not stable: %q vs %q", a.Hash, b.Hash)
	}
}

func TestFingerprint_ChangesWhenInputChanges(t *testing.T) {
	base := FingerprintInput{OS: "darwin", Arch: "arm64", Hostname: "h", InstallID: "id", InstallSecret: "s"}
	a := ComputeFingerprint(base)
	b := ComputeFingerprint(FingerprintInput{OS: "linux", Arch: "arm64", Hostname: "h", InstallID: "id", InstallSecret: "s"})
	if a.Hash == b.Hash {
		t.Fatalf("fingerprint should differ when OS changes")
	}
}

func TestFingerprint_FuzzyMatchToleratesOneChange(t *testing.T) {
	// A real hardware swap (e.g. new hostname) should not lock the user out
	// provided install_id and install_secret (keychain-anchored) survive.
	original := ComputeFingerprint(FingerprintInput{
		OS: "darwin", Arch: "arm64", Hostname: "old-host",
		InstallID: "id", InstallSecret: "s",
	})
	afterSwap := ComputeFingerprint(FingerprintInput{
		OS: "darwin", Arch: "arm64", Hostname: "new-host",
		InstallID: "id", InstallSecret: "s",
	})
	// 4 of 5 components match — fuzzy threshold of 3 should pass.
	if !afterSwap.Matches(original, 3) {
		t.Fatalf("expected fuzzy match after hostname change")
	}
	// Exact hash should differ.
	if afterSwap.Matches(original, 5) {
		t.Fatalf("expected exact match to fail after hostname change")
	}
}

func TestFileStore_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(dir)

	token, _, err := s.Load()
	if err != nil {
		t.Fatalf("load on empty store: %v", err)
	}
	if token != "" {
		t.Fatalf("expected empty token, got %q", token)
	}

	ra := time.Date(2026, 7, 26, 0, 0, 0, 0, time.UTC)
	if err := s.Save("token-abc", &ra); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, refresh, err := s.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got != "token-abc" {
		t.Fatalf("token = %q", got)
	}
	if refresh == nil || !refresh.Equal(ra) {
		t.Fatalf("refresh = %v, want %v", refresh, ra)
	}

	// File modes must be restrictive.
	info, err := os.Stat(filepath.Join(dir, ".tastecode", "license", "license.json"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("license.json mode = %o, want 0600", mode)
	}

	if err := s.Delete(); err != nil {
		t.Fatalf("delete: %v", err)
	}
	got2, _, err := s.Load()
	if err != nil || got2 != "" {
		t.Fatalf("after delete: got=%q err=%v", got2, err)
	}
}

func TestFileStore_ReplayCache_SeenThenReplay(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(dir)

	// First sighting of nonce N under license L must record and return false.
	seen, err := s.Seen("lic_1", "nonce-N", testNow.Add(time.Hour))
	if err != nil {
		t.Fatalf("seen: %v", err)
	}
	if seen {
		t.Fatalf("first sighting should be unseen")
	}
	// Second sighting with same license+nonce must return true (replay).
	seen2, err := s.Seen("lic_1", "nonce-N", testNow.Add(time.Hour))
	if err != nil {
		t.Fatalf("seen2: %v", err)
	}
	if !seen2 {
		t.Fatalf("second sighting should be a replay")
	}
	// A different nonce under the same license is not a replay.
	seen3, err := s.Seen("lic_1", "nonce-M", testNow.Add(time.Hour))
	if err != nil || seen3 {
		t.Fatalf("different nonce should not be replay: seen=%v err=%v", seen3, err)
	}
}

func TestFileStore_ReplayCache_PersistsAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	s1 := NewFileStore(dir)
	if _, err := s1.Seen("lic_1", "nonce-X", testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// New store instance pointing at the same dir must see the same cache.
	s2 := NewFileStore(dir)
	seen, err := s2.Seen("lic_1", "nonce-X", testNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatalf("replay cache must persist across store instances")
	}
}
