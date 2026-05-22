package runtime

import (
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

func TestNormalizeTurnEconomyModeDefaultsToBalanced(t *testing.T) {
	if got := normalizeTurnEconomyMode(""); got != TurnEconomyBalanced {
		t.Fatalf("normalizeTurnEconomyMode(empty) = %q, want %q", got, TurnEconomyBalanced)
	}
}

func TestTurnEconomyGuidanceByMode(t *testing.T) {
	if got := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "off"}).InitialGuidance(); got != "" {
		t.Fatalf("off guidance = %q, want empty", got)
	}
	balanced := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "balanced"}).InitialGuidance()
	for _, want := range []string{"Gather evidence efficiently", "Batch independent read-only", "After one useful evidence"} {
		if !strings.Contains(balanced, want) {
			t.Fatalf("balanced guidance missing %q:\n%s", want, balanced)
		}
	}
	aggressive := NewTurnEconomyPolicy(config.TurnEconomyConfig{Mode: "aggressive"}).InitialGuidance()
	if !strings.Contains(aggressive, "strongly prefer a final answer") {
		t.Fatalf("aggressive guidance missing final-answer pressure:\n%s", aggressive)
	}
}
