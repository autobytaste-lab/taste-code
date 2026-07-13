// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Hash helpers for generating stable identifiers from workspace paths — produces 16-char hex digests used as session store directory names to ensure per-worktree isolation.
package types

// FNV-1a 64-bit hash constants.
const (
	fnvOffsetBasis uint64 = 0xcbf29ce484222325
	fnvPrime       uint64 = 0x00000100000001b3
)

// stableHashBytes computes a deterministic FNV-1a 64-bit hash of the given bytes.
func stableHashBytes(b []byte) uint64 {
	hash := fnvOffsetBasis
	for _, c := range b {
		hash ^= uint64(c)
		hash *= fnvPrime
	}
	return hash
}
