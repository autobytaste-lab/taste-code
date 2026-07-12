package runtime

import (
	"fmt"
	"sync"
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
	// user-facing message.
	RepeatToolName string
	// RepeatCount is how many consecutive times the action has recurred.
	RepeatCount int
	// HardStop ends the turn with an error once MaxInterventions is exceeded.
	HardStop bool
}

// LoopBreaker tracks repeated actions within a single RunTurn and emits
// interventions when the repetition threshold is crossed.
type LoopBreaker struct {
	cfg     LoopBreakerConfig
	baseTemp *float64
	baseTopP *float64

	mu             sync.Mutex
	lastKey        string
	repeatStreak   int
	interventions  int
	tripped        bool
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
	lb.lastKey = ""
	lb.repeatStreak = 0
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
		lb.lastKey = ""
		lb.repeatStreak = 0
		lb.mu.Unlock()
		return nil
	}
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if key == lb.lastKey {
		lb.repeatStreak++
	} else {
		lb.lastKey = key
		lb.repeatStreak = 1
	}
	if lb.repeatStreak < lb.cfg.RepeatThreshold {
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
			RepeatCount:    lb.repeatStreak,
			HardStop:       true,
		}
	}
	temp, topP := lb.bumpedSampling()
	return &Intervention{
		InjectMessage:  lb.interventionMessage(toolName, lb.repeatStreak, lb.interventions),
		NewTemp:        temp,
		NewTopP:        topP,
		RepeatToolName: toolName,
		RepeatCount:    lb.repeatStreak,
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

func (lb *LoopBreaker) interventionMessage(toolName string, repeatCount, intervention int) string {
	return fmt.Sprintf(
		"You are repeating the same action (%q — %d consecutive times, intervention %d of %d). "+
			"This indicates a stuck loop. Skip this step and draw a conclusion based on the data you already have. "+
			"If a different action is genuinely required, change your approach rather than re-running the identical call.",
		toolName, repeatCount, intervention, lb.cfg.MaxInterventions,
	)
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
