// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"os"
	"runtime"
	"strings"
)

// Fingerprint is a stable, privacy-preserving hash describing the machine.
//
// Privacy posture: the fingerprint never contains raw hardware serial numbers.
// Each component is hashed (component name || value) before contributing to the
// final digest, so the serialized Fingerprint carries only an opaque hash plus
// the per-component hashes used for fuzzy matching when hardware changes.
type Fingerprint struct {
	// Hash is the canonical full fingerprint hash (base64url, unpadded). This
	// is the value compared against Claims.DeviceFingerprintHash for exact
	// matches.
	Hash string `json:"hash"`

	// Components is the weighted set of per-component hashes used for fuzzy
	// matching. Keys are component names ("os","arch","hostname","install_id",
	// "install_secret"); values are component-level SHA-256 digests (hex).
	// Values are themselves already hashes, so they reveal nothing about the
	// underlying hardware.
	Components map[string]string `json:"components"`
}

// FingerprintInput is the set of values gathered from the host and from secure
// storage, then hashed into a Fingerprint. Callers (e.g. keypair.go) populate
// this from the OS and from the keychain-backed install secret.
type FingerprintInput struct {
	OS            string // runtime.GOOS, e.g. "darwin"
	Arch          string // runtime.GOARCH, e.g. "arm64"
	Hostname      string // machine hostname (or "" if unavailable)
	InstallID     string // random UUID generated once, persisted in secure storage
	InstallSecret string // random secret generated once, persisted in secure storage
}

// GatherFingerprintInput collects OS-level inputs. InstallID and InstallSecret
// are NOT gathered here — they come from secure storage and are merged in by
// the caller (see keypair.go), so this function is safe to call before the
// keychain is initialized.
func GatherFingerprintInput() FingerprintInput {
	host, _ := os.Hostname()
	return FingerprintInput{
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		Hostname: host,
	}
}

// ComputeFingerprint hashes the inputs into a Fingerprint. Empty inputs
// contribute an empty-string hash so a missing component does not destabilize
// the result on machines where it is unavailable.
func ComputeFingerprint(in FingerprintInput) Fingerprint {
	components := map[string]string{
		"os":             hashComponent("os", in.OS),
		"arch":           hashComponent("arch", in.Arch),
		"hostname":       hashComponent("hostname", in.Hostname),
		"install_id":     hashComponent("install_id", in.InstallID),
		"install_secret": hashComponent("install_secret", in.InstallSecret),
	}
	final := sha256.New()
	// Stable iteration order matters for the digest: sort keys.
	for _, k := range sortedKeys(components) {
		final.Write([]byte(k))
		final.Write([]byte{0})
		final.Write([]byte(components[k]))
		final.Write([]byte{0})
	}
	sum := final.Sum(nil)
	return Fingerprint{
		Hash:       base64.RawURLEncoding.EncodeToString(sum),
		Components: components,
	}
}

// hashComponent returns the hex SHA-256 of "name\x00value". The name prefix
// prevents two different components from colliding when one's value equals
// another's name.
func hashComponent(name, value string) string {
	h := sha256.New()
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}

// Matches compares this fingerprint against an expected one with fuzzy
// tolerance. It returns true if the canonical hashes are equal OR if at least
// minMatchingComponents of the per-component hashes match.
//
// Fuzzy matching prevents legitimate users from being locked out when they
// change one piece of hardware or reinstall the OS. The install_id and
// install_secret components — which come from secure storage and do not change
// on hardware swaps — anchor identity across such changes.
func (f Fingerprint) Matches(expected Fingerprint, minMatchingComponents int) bool {
	if f.Hash == expected.Hash {
		return true
	}
	matches := 0
	for k, v := range f.Components {
		if ev, ok := expected.Components[k]; ok && ev == v {
			matches++
		}
	}
	return matches >= minMatchingComponents
}

// MatchesClaims is a convenience that compares against the bare hash carried in
// a license claim. It performs an exact-hash match only; for fuzzy matching
// against a stored Fingerprint, use Matches.
func (f Fingerprint) MatchesClaims(claimHash string) bool {
	return claimHash != "" && f.Hash == claimHash
}

// sortedKeys returns the keys of m in lexical order. Used for stable hashing.
func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	// Simple insertion sort — n is tiny (≈5).
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// HashFreeform returns the base64url SHA-256 of an arbitrary string. It is
// provided for callers (e.g. tests) that need to produce a claim hash without
// constructing a full Fingerprint.
func HashFreeform(s string) string {
	var h hash.Hash = sha256.New()
	h.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// String returns a short, human-readable summary for diagnostics. It never
// reveals raw component values — only the canonical hash and per-component hash
// prefixes.
func (f Fingerprint) String() string {
	parts := make([]string, 0, len(f.Components))
	for _, k := range sortedKeys(f.Components) {
		v := f.Components[k]
		if len(v) > 8 {
			v = v[:8]
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, v))
	}
	return fmt.Sprintf("fp(%s; %s)", shortHash(f.Hash), strings.Join(parts, ","))
}

func shortHash(s string) string {
	if len(s) > 10 {
		return s[:10]
	}
	return s
}
