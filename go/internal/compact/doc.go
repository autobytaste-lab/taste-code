// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package compact defines the threshold configuration used by the compaction
// engine to decide when a session has grown large enough to trigger summarization.
// Thresholds are tiered (small / medium / large) so that long-running sessions
// compact more frequently than short ones, keeping context windows manageable.
//
// # File layout
//
//	threshold.go  — ThresholdConfig: small/medium/large token thresholds and dynamic fallback logic
package compact
