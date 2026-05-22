package runtime

import (
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type TurnEconomyMode string

const (
	TurnEconomyOff          TurnEconomyMode = "off"
	TurnEconomyConservative TurnEconomyMode = "conservative"
	TurnEconomyBalanced     TurnEconomyMode = "balanced"
	TurnEconomyAggressive   TurnEconomyMode = "aggressive"
)

type TurnEconomyPolicy struct {
	mode TurnEconomyMode
}

func NewTurnEconomyPolicy(cfg config.TurnEconomyConfig) TurnEconomyPolicy {
	return TurnEconomyPolicy{mode: normalizeTurnEconomyMode(cfg.Mode)}
}

func normalizeTurnEconomyMode(mode string) TurnEconomyMode {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "off":
		return TurnEconomyOff
	case "conservative":
		return TurnEconomyConservative
	case "aggressive":
		return TurnEconomyAggressive
	case "", "balanced":
		return TurnEconomyBalanced
	default:
		return TurnEconomyBalanced
	}
}

func (p TurnEconomyPolicy) Mode() TurnEconomyMode {
	return p.mode
}

func (p TurnEconomyPolicy) Enabled() bool {
	return p.mode != TurnEconomyOff
}

func (p TurnEconomyPolicy) InitialGuidance() string {
	switch p.mode {
	case TurnEconomyOff:
		return ""
	case TurnEconomyConservative:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups when safe. Preserve quality over speed, and only synthesize when evidence is sufficient.`)
	case TurnEconomyAggressive:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups in one tool round when possible. After one useful evidence round, strongly prefer a final answer. Do not call more tools unless you can name the specific missing fact. If blocked, ask one focused follow-up.`)
	default:
		return strings.TrimSpace(`Turn economy guidance: Gather evidence efficiently. Batch independent read-only lookups when possible instead of inspecting one file at a time. After one useful evidence-gathering round, synthesize the answer unless a specific blocker remains. Do not call more tools unless you can name the specific missing fact. If blocked, ask one focused follow-up.`)
	}
}
