// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"fmt"
	"strings"
	"sync"
	"unicode"
)

// RepeatKind labels what the breaker observed repeating. It is carried on an
// Intervention so callers (turn loop, telemetry, user-facing messages) can
// distinguish a repeated tool action from repeated assistant reasoning.
const (
	RepeatKindTool   = "tool"
	RepeatKindThought = "thought"
)

// LoopBreakerConfig configures the agent-loop circuit breaker. The breaker
// detects when the agent repeats the same action (same tool name and
// canonical input) across iterations and intervenes by injecting a steering
// prompt and temporarily nudging the sampling temperature/top_p to help the
// model escape the local minimum.
type LoopBreakerConfig struct {
	// RepeatThreshold is the number of consecutive times the same action must
	// recur before an intervention fires. Defaults to 3.
	RepeatThreshold int
	// MaxInterventions is the number of interventions allowed before the
	// breaker hard-stops the turn with an error. Defaults to 2.
	MaxInterventions int
	// TempBump is added to the configured temperature (clamped to <=1.0) on
	// each intervention. Defaults to 0.15.
	TempBump float64
	// TopPBump adjusts top_p (clamped to <=1.0) on each intervention. A value
	// of 0 leaves top_p untouched. Defaults to 0.05.
	TopPBump float64
	// Enabled toggles the breaker off entirely. Defaults to true.
	Enabled bool
}

const (
	defaultBreakerRepeatThreshold  = 3
	defaultBreakerMaxInterventions = 2
	defaultBreakerTempBump         = 0.15
	defaultBreakerTopPBump         = 0.05
)

// withDefaults returns a copy of cfg with zero values replaced by defaults.
// Enabled is preserved as-is so callers can explicitly disable the breaker.
func (cfg LoopBreakerConfig) withDefaults() LoopBreakerConfig {
	out := cfg
	if out.RepeatThreshold <= 0 {
		out.RepeatThreshold = defaultBreakerRepeatThreshold
	}
	if out.MaxInterventions <= 0 {
		out.MaxInterventions = defaultBreakerMaxInterventions
	}
	if out.TempBump == 0 {
		out.TempBump = defaultBreakerTempBump
	}
	if out.TopPBump == 0 {
		out.TopPBump = defaultBreakerTopPBump
	}
	return out
}

// Intervention describes a breaker response to a detected repetition. A zero
// Intervention (or nil pointer) means "no action".
type Intervention struct {
	// InjectMessage is forwarded to the provider as a transient user message
	// for the next iteration only.
	InjectMessage string
	// NewTemp/NewTopP override the configured sampling parameters for the next
	// iteration to encourage the model to explore new directions.
	NewTemp *float64
	NewTopP *float64
	// RepeatToolName names the tool that triggered the intervention, for the
	// user-facing message. Empty for thought-repetition interventions.
	RepeatToolName string
	// RepeatKind labels whether the intervention was triggered by a repeated
	// tool action (RepeatKindTool) or repeated assistant thought/text
	// (RepeatKindThought). See the RepeatKind* constants.
	RepeatKind string
	// RepeatSnippet is a short preview of the repeated content — the tool name
	// for tool repetitions, or a truncated excerpt of the assistant text for
	// thought repetitions — for telemetry and user-facing messages.
	RepeatSnippet string
	// RepeatCount is how many consecutive times the action has recurred.
	RepeatCount int
	// HardStop ends the turn with an error once MaxInterventions is exceeded.
	HardStop bool
}

// thoughtSnippetMax is the maximum length of the preview excerpt stored on a
// thought-repetition Intervention (and surfaced in telemetry/messages).
const thoughtSnippetMax = 80

// LoopBreaker tracks repeated actions and repeated assistant thoughts within a
// single RunTurn and emits interventions when the repetition threshold is
// crossed. Tool actions and thoughts are tracked on independent streaks, so a
// turn that alternates between two different tools while repeating the same
// reasoning still trips on the reasoning streak.
type LoopBreaker struct {
	cfg     LoopBreakerConfig
	baseTemp *float64
	baseTopP *float64

	mu sync.Mutex
	// Tool-action streak.
	lastToolKey      string
	repeatToolStreak int
	// Thought/text streak (independent of the tool streak).
	lastThoughtKey      string
	repeatThoughtStreak int
	lastThoughtSnippet  string
	interventions       int
	tripped             bool
}

// NewLoopBreaker constructs a breaker bound to the runtime's configured
// temperature/top_p so interventions can nudge from those baselines.
func NewLoopBreaker(cfg LoopBreakerConfig, baseTemp, baseTopP *float64) *LoopBreaker {
	return &LoopBreaker{
		cfg:      cfg.withDefaults(),
		baseTemp: baseTemp,
		baseTopP: baseTopP,
	}
}

// Reset clears all per-turn state. Called at the start of each RunTurn.
func (lb *LoopBreaker) Reset() {
	if lb == nil {
		return
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.lastToolKey = ""
	lb.repeatToolStreak = 0
	lb.lastThoughtKey = ""
	lb.lastThoughtSnippet = ""
	lb.repeatThoughtStreak = 0
	lb.interventions = 0
	lb.tripped = false
}

// Observe records a pending tool use and returns an intervention if the same
// action has recurred past the configured threshold. A nil intervention means
// no action is needed. The key derivation reuses assistantToolUseDedupeKey so
// the breaker's notion of "same action" matches the existing in-batch dedupe.
func (lb *LoopBreaker) Observe(toolName, toolInput string) *Intervention {
	if lb == nil || !lb.cfg.Enabled {
		return nil
	}
	key := assistantToolUseDedupeKey(toolName, toolInput)
	if key == "" {
		// Cannot fingerprint (e.g. empty input) — reset streak to avoid a
		// false positive on the previous repeated action.
		lb.mu.Lock()
		lb.lastToolKey = ""
		lb.repeatToolStreak = 0
		lb.mu.Unlock()
		return nil
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if key == lb.lastToolKey {
		lb.repeatToolStreak++
	} else {
		lb.lastToolKey = key
		lb.repeatToolStreak = 1
	}
	return lb.escalateLocked(RepeatKindTool, toolName, toolName, lb.repeatToolStreak)
}

// ObserveThought records an assistant text/reasoning turn and returns an
// intervention if the same content has recurred past the configured threshold.
// The thought streak is tracked independently from the tool streak, so an agent
// that keeps emitting the same explanation without acting (or while acting
// differently each time) is still caught. text is normalized before comparison
// so trivial differences (case, whitespace, punctuation) don't mask a loop.
func (lb *LoopBreaker) ObserveThought(text string) *Intervention {
	if lb == nil || !lb.cfg.Enabled {
		return nil
	}
	key := thoughtDedupeKey(text)
	if key == "" {
		// Empty/non-fingerprintable thought — reset the streak rather than
		// risk a false positive on the next real thought.
		lb.mu.Lock()
		lb.lastThoughtKey = ""
		lb.lastThoughtSnippet = ""
		lb.repeatThoughtStreak = 0
		lb.mu.Unlock()
		return nil
	}
	snippet := thoughtSnippet(text)
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if key == lb.lastThoughtKey {
		lb.repeatThoughtStreak++
	} else {
		lb.lastThoughtKey = key
		lb.lastThoughtSnippet = snippet
		lb.repeatThoughtStreak = 1
	}
	return lb.escalateLocked(RepeatKindThought, "", lb.lastThoughtSnippet, lb.repeatThoughtStreak)
}

// escalateLocked builds and records an intervention once a streak has crossed
// the threshold. The lb.mu mutex must already be held by the caller. kind is
// RepeatKindTool or RepeatKindThought; snippet is a short preview of the
// repeated content (tool name for tools, text excerpt for thoughts).
func (lb *LoopBreaker) escalateLocked(kind, toolName, snippet string, streak int) *Intervention {
	if streak < lb.cfg.RepeatThreshold {
		return nil
	}
	// Threshold crossed — emit (or escalate) an intervention.
	lb.interventions++
	lb.tripped = true
	hardStop := lb.interventions > lb.cfg.MaxInterventions
	if hardStop {
		return &Intervention{
			InjectMessage:  "",
			RepeatToolName: toolName,
			RepeatKind:     kind,
			RepeatSnippet:  snippet,
			RepeatCount:    streak,
			HardStop:       true,
		}
	}
	temp, topP := lb.bumpedSampling()
	return &Intervention{
		InjectMessage:  lb.interventionMessage(kind, toolName, snippet, streak, lb.interventions),
		NewTemp:        temp,
		NewTopP:        topP,
		RepeatToolName: toolName,
		RepeatKind:     kind,
		RepeatSnippet:  snippet,
		RepeatCount:    streak,
		HardStop:       false,
	}
}

// bumpedSampling computes the temperature/top_p to use for the intervention
// iteration. Bumps accumulate from the configured baseline rather than the
// previous override, so successive interventions escalate sampling upward.
func (lb *LoopBreaker) bumpedSampling() (*float64, *float64) {
	var temp *float64
	if lb.baseTemp != nil {
		// Add TempBump once per intervention, clamped to <=1.0.
		bumped := *lb.baseTemp + float64(lb.interventions)*lb.cfg.TempBump
		if bumped > 1.0 {
			bumped = 1.0
		}
		temp = &bumped
	}
	var topP *float64
	if lb.baseTopP != nil && lb.cfg.TopPBump > 0 {
		bumped := *lb.baseTopP + float64(lb.interventions)*lb.cfg.TopPBump
		if bumped > 1.0 {
			bumped = 1.0
		}
		topP = &bumped
	}
	return temp, topP
}

// interventionMessage builds the steering text injected (as a transient
// system message) on a soft intervention. The wording depends on whether the
// breaker caught a repeated tool action or repeated assistant reasoning.
func (lb *LoopBreaker) interventionMessage(kind, toolName, snippet string, repeatCount, intervention int) string {
	max := lb.cfg.MaxInterventions
	switch kind {
	case RepeatKindThought:
		preview := truncateSnippet(snippet)
		return fmt.Sprintf(
			"You are repeating the same reasoning (%q — %d consecutive times, intervention %d of %d). "+
				"This indicates a stuck loop. Stop restating this point and draw a conclusion based on the facts you already have. "+
				"If a different step is genuinely required, take that step rather than rephrasing the same thought.",
			preview, repeatCount, intervention, max,
		)
	default: // RepeatKindTool
		return fmt.Sprintf(
			"You are repeating the same action (%q — %d consecutive times, intervention %d of %d). "+
				"This indicates a stuck loop. Skip this step and draw a conclusion based on the data you already have. "+
				"If a different action is genuinely required, change your approach rather than re-running the identical call.",
			toolName, repeatCount, intervention, max,
		)
	}
}

// thoughtDedupeKey derives a fingerprint for assistant text/reasoning so the
// breaker can detect when the model emits near-identical thoughts across
// iterations. The text is lowercased and stripped of whitespace/punctuation so
// trivial rephrasing (formatting, casing) does not mask a loop; long inputs are
// truncated before hashing-ish comparison so a runaway stream does not inflate
// the key. Returns "" for empty/whitespace-only input.
func thoughtDedupeKey(text string) string {
	var b strings.Builder
	b.Grow(256)
	var n int
	for _, r := range text {
		if unicode.IsSpace(r) {
			continue
		}
		if unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		// Lowercase ASCII letters; leave other runes (digits, letters in other
		// scripts) as-is to remain locale-safe.
		if r >= 'A' && r <= 'Z' {
			r = r + ('a' - 'A')
		}
		b.WriteRune(r)
		n++
		if n >= 256 {
			break
		}
	}
	if n == 0 {
		return ""
	}
	return b.String()
}

// thoughtSnippet returns a single-line, length-capped preview of an assistant
// thought for telemetry and the intervention message.
func thoughtSnippet(text string) string {
	oneLine := strings.Join(strings.Fields(text), " ")
	return truncateSnippet(oneLine)
}

func truncateSnippet(s string) string {
	if len(s) <= thoughtSnippetMax {
		return s
	}
	return s[:thoughtSnippetMax-1] + "…"
}

// Tripped reports whether the breaker has fired at least once during the
// current turn. Useful for telemetry.
func (lb *LoopBreaker) Tripped() bool {
	if lb == nil {
		return false
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return lb.tripped
}

// Interventions returns the number of interventions emitted this turn.
func (lb *LoopBreaker) Interventions() int {
	if lb == nil {
		return 0
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	return lb.interventions
}
