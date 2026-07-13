// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"strings"
	"testing"
)

func floatPtr(v float64) *float64 { return &v }

func TestLoopBreakerConfigWithDefaults(t *testing.T) {
	cfg := LoopBreakerConfig{}.withDefaults()
	if cfg.RepeatThreshold != defaultBreakerRepeatThreshold {
		t.Errorf("RepeatThreshold = %d, want %d", cfg.RepeatThreshold, defaultBreakerRepeatThreshold)
	}
	if cfg.MaxInterventions != defaultBreakerMaxInterventions {
		t.Errorf("MaxInterventions = %d, want %d", cfg.MaxInterventions, defaultBreakerMaxInterventions)
	}
	if cfg.TempBump != defaultBreakerTempBump {
		t.Errorf("TempBump = %v, want %v", cfg.TempBump, defaultBreakerTempBump)
	}
	if cfg.TopPBump != defaultBreakerTopPBump {
		t.Errorf("TopPBump = %v, want %v", cfg.TopPBump, defaultBreakerTopPBump)
	}
	// Enabled is preserved as-is (zero value = false) so callers opt in.
	if cfg.Enabled {
		t.Errorf("Enabled = true, want false (preserved zero value)")
	}
	// An explicitly-enabled config is preserved.
	enabled := LoopBreakerConfig{Enabled: true}.withDefaults()
	if !enabled.Enabled {
		t.Errorf("Enabled = false, want true (preserved explicit value)")
	}
}

func TestLoopBreakerNoInterventionBelowThreshold(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.2), floatPtr(0.9))
	input := `{"path":"/a/b"}`
	for i := 0; i < 2; i++ {
		if iv := lb.Observe("read_file", input); iv != nil {
			t.Fatalf("iteration %d: unexpected intervention %#v", i+1, iv)
		}
	}
	if lb.Tripped() {
		t.Fatal("breaker should not be tripped below threshold")
	}
}

func TestLoopBreakerTripsAtThreshold(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.2), floatPtr(0.9))
	input := `{"path":"/a/b"}`
	// First two observations: same action, below threshold.
	lb.Observe("read_file", input)
	lb.Observe("read_file", input)
	// Third observation: trips.
	iv := lb.Observe("read_file", input)
	if iv == nil {
		t.Fatal("expected intervention at threshold, got nil")
	}
	if iv.HardStop {
		t.Error("first intervention should not be a hard stop")
	}
	if iv.RepeatToolName != "read_file" {
		t.Errorf("RepeatToolName = %q, want read_file", iv.RepeatToolName)
	}
	if iv.RepeatCount != 3 {
		t.Errorf("RepeatCount = %d, want 3", iv.RepeatCount)
	}
	if iv.InjectMessage == "" {
		t.Error("InjectMessage should not be empty on soft intervention")
	}
	if !strings.Contains(iv.InjectMessage, "read_file") {
		t.Errorf("InjectMessage should name the repeated tool: %q", iv.InjectMessage)
	}
	if !strings.Contains(strings.ToLower(iv.InjectMessage), "skip") || !strings.Contains(strings.ToLower(iv.InjectMessage), "conclusion") {
		t.Errorf("InjectMessage should instruct to skip and conclude: %q", iv.InjectMessage)
	}
}

func TestLoopBreakerBumpsSamplingClampedToOne(t *testing.T) {
	// baseTemp + interventions*TempBump should clamp at 1.0
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 1, MaxInterventions: 5, TempBump: 0.4, TopPBump: 0.5}, floatPtr(0.8), floatPtr(0.6))
	input := `{"q":"x"}`
	var iv *Intervention
	// Each Observe on the same key increments repeatStreak past threshold=1.
	for i := 0; i < 3; i++ {
		iv = lb.Observe("grep_search", input)
	}
	if iv == nil {
		t.Fatal("expected intervention")
	}
	if iv.NewTemp == nil {
		t.Fatal("expected NewTemp on intervention")
	}
	if *iv.NewTemp > 1.0 {
		t.Errorf("NewTemp = %v, must be clamped to <= 1.0", *iv.NewTemp)
	}
	if *iv.NewTemp != 1.0 {
		t.Errorf("NewTemp = %v, want 1.0 (clamped)", *iv.NewTemp)
	}
	if iv.NewTopP == nil {
		t.Fatal("expected NewTopP on intervention")
	}
	if *iv.NewTopP > 1.0 {
		t.Errorf("NewTopP = %v, must be clamped to <= 1.0", *iv.NewTopP)
	}
}

func TestLoopBreakerHardStopsAfterMaxInterventions(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 1, MaxInterventions: 2}, floatPtr(0.5), nil)
	input := `{"x":1}`
	// intervention 1 (soft)
	iv1 := lb.Observe("bash", input)
	if iv1 == nil || iv1.HardStop {
		t.Fatalf("intervention 1 = %+v, want soft", iv1)
	}
	// intervention 2 (soft)
	iv2 := lb.Observe("bash", input)
	if iv2 == nil || iv2.HardStop {
		t.Fatalf("intervention 2 = %+v, want soft", iv2)
	}
	// intervention 3 (hard stop — exceeds MaxInterventions=2)
	iv3 := lb.Observe("bash", input)
	if iv3 == nil {
		t.Fatal("expected hard-stop intervention")
	}
	if !iv3.HardStop {
		t.Errorf("expected HardStop=true on 3rd intervention, got %+v", iv3)
	}
	if lb.Interventions() != 3 {
		t.Errorf("Interventions() = %d, want 3", lb.Interventions())
	}
}

func TestLoopBreakerDifferentActionsDoNotTrip(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.5), nil)
	// Alternating distinct actions should never trip.
	for i := 0; i < 10; i++ {
		if i%2 == 0 {
			lb.Observe("read_file", `{"path":"a"}`)
		} else {
			lb.Observe("grep_search", `{"q":"b"}`)
		}
	}
	if lb.Tripped() {
		t.Fatal("breaker tripped on distinct actions")
	}
}

func TestLoopBreakerSameToolDifferentInputDoesNotTrip(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.5), nil)
	// Same tool name, different canonical input — not a repetition.
	for i := 0; i < 5; i++ {
		lb.Observe("read_file", `{"path":"file_`+string(rune('a'+i))+`"}`)
	}
	if lb.Tripped() {
		t.Fatal("breaker tripped when only tool name matched but input differed")
	}
}

func TestLoopBreakerResetClearsState(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 1}, floatPtr(0.5), nil)
	lb.Observe("bash", `{"cmd":"ls"}`)
	if !lb.Tripped() {
		t.Fatal("expected tripped before reset")
	}
	lb.Reset()
	if lb.Tripped() {
		t.Fatal("Reset should clear tripped state")
	}
	if lb.Interventions() != 0 {
		t.Errorf("Interventions() = %d after Reset, want 0", lb.Interventions())
	}
}

func TestLoopBreakerNilSafe(t *testing.T) {
	var lb *LoopBreaker
	if iv := lb.Observe("x", "y"); iv != nil {
		t.Errorf("nil breaker Observe = %+v, want nil", iv)
	}
	lb.Reset()
	if lb.Tripped() {
		t.Fatal("nil breaker Tripped() = true")
	}
	if lb.Interventions() != 0 {
		t.Errorf("nil breaker Interventions() = %d, want 0", lb.Interventions())
	}
}

func TestLoopBreakerEmptyInputResetsStreak(t *testing.T) {
	// Unfingerprintable input (empty) should not trigger a false positive
	// from the prior streak and should reset the streak counter.
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 2}, floatPtr(0.5), nil)
	lb.Observe("bash", `{"cmd":"ls"}`)
	// An empty-input observation should not trip and should reset.
	if iv := lb.Observe("bash", ""); iv != nil {
		t.Errorf("empty input should not intervene, got %+v", iv)
	}
	// Now the same action again should only set streak to 1, not trip.
	if iv := lb.Observe("bash", `{"cmd":"ls"}`); iv != nil {
		t.Errorf("after streak reset, first repeat should not trip, got %+v", iv)
	}
}

func TestLoopBreakerObserveThoughtTripsOnRepeatedText(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.3), nil)
	thought := "I need to read the config file before I can proceed."
	// Two observations: below threshold.
	if iv := lb.ObserveThought(thought); iv != nil {
		t.Fatalf("below-threshold thought returned intervention: %+v", iv)
	}
	if iv := lb.ObserveThought(thought); iv != nil {
		t.Fatalf("below-threshold thought returned intervention: %+v", iv)
	}
	if lb.Tripped() {
		t.Fatal("breaker should not trip below threshold")
	}
	// Third identical observation: trip.
	iv := lb.ObserveThought(thought)
	if iv == nil {
		t.Fatal("expected intervention for repeated thought at threshold")
	}
	if iv.HardStop {
		t.Error("first intervention should be soft")
	}
	if iv.RepeatKind != RepeatKindThought {
		t.Errorf("RepeatKind = %q, want %q", iv.RepeatKind, RepeatKindThought)
	}
	if iv.RepeatCount != 3 {
		t.Errorf("RepeatCount = %d, want 3", iv.RepeatCount)
	}
	if iv.RepeatSnippet == "" {
		t.Error("RepeatSnippet should be non-empty for a thought intervention")
	}
	if iv.InjectMessage == "" {
		t.Error("InjectMessage should be non-empty on soft intervention")
	}
	if !strings.Contains(strings.ToLower(iv.InjectMessage), "conclusion") {
		t.Errorf("thought InjectMessage should push toward a conclusion: %q", iv.InjectMessage)
	}
}

func TestLoopBreakerObserveThoughtIgnoresTrivialDifferences(t *testing.T) {
	// The breaker must treat case/whitespace/punctuation variants as the same
	// thought so trivial rephrasing does not mask a loop.
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.3), nil)
	variants := []string{
		"I need to read the config file.",
		"i NEED to READ the config FILE!",
		"i need to read the config, file...",
	}
	var iv *Intervention
	for _, v := range variants {
		iv = lb.ObserveThought(v)
	}
	if iv == nil {
		t.Fatal("expected intervention across punctuation/case variants")
	}
	if iv.RepeatCount != 3 {
		t.Errorf("RepeatCount = %d, want 3 (variants normalize to same key)", iv.RepeatCount)
	}
}

func TestLoopBreakerObserveThoughtDifferentTextResetsStreak(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.3), nil)
	lb.ObserveThought("thinking about step one")
	lb.ObserveThought("thinking about step one")
	// A different thought resets the streak; the original must not carry over.
	if iv := lb.ObserveThought("now considering a completely different idea"); iv != nil {
		t.Fatalf("different thought should not trip, got %+v", iv)
	}
	// Two more of the new thought stay below threshold.
	if iv := lb.ObserveThought("now considering a completely different idea"); iv != nil {
		t.Fatalf("streak 2 should not trip, got %+v", iv)
	}
	if lb.Tripped() {
		t.Fatal("breaker should not trip on distinct thoughts")
	}
}

func TestLoopBreakerThoughtAndToolStreaksAreIndependent(t *testing.T) {
	// A turn that alternates two distinct tools while repeating one thought
	// must still trip on the thought streak (and vice versa).
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 3}, floatPtr(0.3), nil)
	thought := "Let me check the same thing again."
	for i := 0; i < 3; i++ {
		// Alternate tool calls so the tool streak never exceeds 1.
		if i%2 == 0 {
			lb.Observe("read_file", `{"path":"a"}`)
		} else {
			lb.Observe("read_file", `{"path":"b"}`)
		}
		// Same thought every iteration.
		if iv := lb.ObserveThought(thought); iv != nil && i == 2 {
			// Third thought observation trips even though tools varied.
			if iv.RepeatKind != RepeatKindThought {
				t.Errorf("expected thought intervention, RepeatKind = %q", iv.RepeatKind)
			}
			return
		}
	}
	t.Fatal("expected a thought intervention despite varying tool calls")
}

func TestLoopBreakerObserveThoughtEmptyResetsStreak(t *testing.T) {
	lb := NewLoopBreaker(LoopBreakerConfig{Enabled: true, RepeatThreshold: 2}, floatPtr(0.3), nil)
	lb.ObserveThought("some reasoning here")
	// Empty / whitespace-only thought is not fingerprintable: resets streak.
	if iv := lb.ObserveThought("   "); iv != nil {
		t.Errorf("empty thought should not intervene, got %+v", iv)
	}
	// First real repeat after reset should not trip (streak back to 1).
	if iv := lb.ObserveThought("some reasoning here"); iv != nil {
		t.Errorf("after reset, first repeat should not trip, got %+v", iv)
	}
}

func TestLoopBreakerObserveThoughtNilSafe(t *testing.T) {
	var lb *LoopBreaker
	if iv := lb.ObserveThought("anything"); iv != nil {
		t.Errorf("nil breaker ObserveThought = %+v, want nil", iv)
	}
	// A disabled breaker also returns nil.
	on := NewLoopBreaker(LoopBreakerConfig{Enabled: false}, floatPtr(0.3), nil)
	if iv := on.ObserveThought("anything"); iv != nil {
		t.Errorf("disabled breaker ObserveThought = %+v, want nil", iv)
	}
}
