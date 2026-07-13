// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Gradient-colored header bar rendering displaying session ID, model name, provider, and permission mode with gradient text effects using Lip Gloss color functions.
package tui

import (
	"fmt"
	"math"
	"strings"
)

// BeamHalf is the half-width of the gradient highlight beam in characters.
const BeamHalf = 5

// Package-level color constants used by multiple TUI components.
var (
	bulletColorHex = "\x1b[38;5;208m" // Orange ⏺
	dimStyleHex    = "\x1b[2m"
	resetHex       = "\x1b[0m"
)

// GradientToolHeader builds a gradient-masked header string: "⏺ Name(args)".
// Frame controls the beam center position. The beam sweeps left-to-right
// across the name characters and loops back. For a static (non-animated)
// render use GradientToolHeaderStatic.
func GradientToolHeader(displayName, args string, frame int) string {
	chars := []rune(displayName)
	length := len(chars)
	if length == 0 {
		length = 1
	}
	cycle := length + 2*BeamHalf
	beamCenter := (frame % cycle) - BeamHalf

	var colored strings.Builder
	colored.Grow(len(displayName) * 4)
	for i, ch := range chars {
		dist := absInt(i - beamCenter)
		t := 0.0
		if dist < BeamHalf {
			t = 1.0 - float64(dist)/5.0
		}
		r := lerpU8(180, 255, t)
		g := lerpU8(80, 195, t)
		b := lerpU8(0, 80, t)
		colored.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[1m%c\x1b[22m", r, g, b, ch))
	}
	colored.WriteString(resetHex)

	if args == "" {
		return bulletColorHex + " " + colored.String()
	}
	return fmt.Sprintf("%s %s%s(%s)%s", bulletColorHex, colored.String(), dimStyleHex, args, resetHex)
}

// GradientToolHeaderStatic is like GradientToolHeader but uses a fixed frame that
// positions the beam at the first character — a subtle left-glow for non-animated renders.
func GradientToolHeaderStatic(displayName, args string) string {
	return GradientToolHeader(displayName, args, BeamHalf)
}

// StreamingToolHeader animates a tool-name header line in-place while the tool input is streaming.
type StreamingToolHeader struct {
	active      bool
	displayName string
	frame       int
	lineSaved   bool
}

// NewStreamingToolHeader creates a new StreamingToolHeader.
func NewStreamingToolHeader() *StreamingToolHeader {
	return &StreamingToolHeader{}
}

// IsActive returns true if the header is currently animating.
func (s *StreamingToolHeader) IsActive() bool {
	return s.active
}

// Begin starts the animation with the tool's display name.
func (s *StreamingToolHeader) Begin(displayName string) {
	s.active = true
	s.displayName = displayName
	s.frame = 0
	s.lineSaved = false
}

// Tick advances one animation frame.
func (s *StreamingToolHeader) Tick() {
	if !s.active {
		return
	}
	s.frame++
}

// Finalize replaces the animated line with the fully-formed static gradient header.
func (s *StreamingToolHeader) Finalize(displayName, args string) string {
	s.active = false
	s.lineSaved = false
	return GradientToolHeader(displayName, args, s.frame)
}

// Header returns the current gradient header string for the active animation.
func (s *StreamingToolHeader) Header() string {
	if !s.active {
		return ""
	}
	return GradientToolHeader(s.displayName, "", s.frame)
}

// absInt implements the abs int operation.
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// LerpU8 linearly interpolates between a and b by t ∈ [0, 1].
func lerpU8(a, b uint8, t float64) uint8 {
	clamped := math.Max(0.0, math.Min(1.0, t))
	result := float64(a) + (float64(b)-float64(a))*clamped
	if result < 0 {
		result = 0
	}
	if result > 255 {
		result = 255
	}
	return uint8(result)
}
