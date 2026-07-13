// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package types

import (
	"encoding/json"
	"testing"
)

// TestCumulativeUsage_Add verifies the behavior covered by cumulative usage add.
func TestCumulativeUsage_Add(t *testing.T) {
	c := CumulativeUsage{}
	c.Add(TokenUsage{InputTokens: 100, OutputTokens: 50, TotalTokens: 150})
	if c.InputTokens != 100 || c.OutputTokens != 50 || c.TotalTokens != 150 || c.TurnCount != 1 {
		t.Errorf("unexpected cumulative usage: %+v", c)
	}

	c.Add(TokenUsage{InputTokens: 200, OutputTokens: 100, TotalTokens: 300})
	if c.InputTokens != 300 || c.OutputTokens != 150 || c.TotalTokens != 450 || c.TurnCount != 2 {
		t.Errorf("unexpected cumulative usage after second add: %+v", c)
	}
}

// TestCumulativeUsage_Add_ZeroTotal verifies the behavior covered by cumulative usage add zero total.
func TestCumulativeUsage_Add_ZeroTotal(t *testing.T) {
	c := CumulativeUsage{}
	c.Add(TokenUsage{InputTokens: 100, OutputTokens: 50}) // TotalTokens == 0
	if c.TotalTokens != 150 {
		t.Errorf("expected total to be sum of input+output when TotalTokens is 0, got %d", c.TotalTokens)
	}
}

// TestCumulativeUsage_Add_CacheTokens verifies the behavior covered by cumulative usage add
// cache tokens.
func TestCumulativeUsage_Add_CacheTokens(t *testing.T) {
	c := CumulativeUsage{}
	c.Add(TokenUsage{
		InputTokens:    100,
		OutputTokens:   50,
		CacheReadInput: 20,
		CacheCreation:  10,
		TotalTokens:    180,
	})
	if c.CacheReadInput != 20 || c.CacheCreation != 10 {
		t.Errorf("cache tokens not accumulated: %+v", c)
	}
}

// TestCumulativeUsage_IsZero verifies the behavior covered by cumulative usage is zero.
func TestCumulativeUsage_IsZero(t *testing.T) {
	c := CumulativeUsage{}
	if !c.IsZero() {
		t.Error("empty cumulative usage should be zero")
	}

	c.Add(TokenUsage{InputTokens: 10})
	if c.IsZero() {
		t.Error("non-empty cumulative usage should not be zero")
	}
}

// TestCumulativeUsage_JSONRoundTrip verifies the behavior covered by cumulative usage json round trip.
func TestCumulativeUsage_JSONRoundTrip(t *testing.T) {
	c := CumulativeUsage{
		InputTokens:    500,
		OutputTokens:   250,
		CacheReadInput: 100,
		CacheCreation:  50,
		TotalTokens:    900,
		TurnCount:      3,
	}

	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded CumulativeUsage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.InputTokens != 500 || decoded.OutputTokens != 250 || decoded.TurnCount != 3 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestCumulativeUsage_JSONRoundTrip_NoCache verifies the behavior covered by cumulative usage
// json round trip no cache.
func TestCumulativeUsage_JSONRoundTrip_NoCache(t *testing.T) {
	c := CumulativeUsage{
		InputTokens:  100,
		OutputTokens: 50,
		TotalTokens:  150,
		TurnCount:    1,
	}

	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded CumulativeUsage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.InputTokens != 100 || decoded.OutputTokens != 50 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestTokenUsage_JSONRoundTrip verifies the behavior covered by token usage json round trip.
func TestTokenUsage_JSONRoundTrip(t *testing.T) {
	u := TokenUsage{
		InputTokens:    200,
		OutputTokens:   100,
		CacheReadInput: 50,
		CacheCreation:  25,
		TotalTokens:    375,
	}

	data, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded TokenUsage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.InputTokens != 200 || decoded.OutputTokens != 100 ||
		decoded.CacheReadInput != 50 || decoded.CacheCreation != 25 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestTokenUsage_JSONRoundTrip_NoCache verifies the behavior covered by token usage json round
// trip no cache.
func TestTokenUsage_JSONRoundTrip_NoCache(t *testing.T) {
	u := TokenUsage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15}

	data, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded TokenUsage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.InputTokens != 10 || decoded.OutputTokens != 5 {
		t.Errorf("round-trip failed: %+v", decoded)
	}
}

// TestCumulativeUsage_MultipleAdds verifies the behavior covered by cumulative usage multiple adds.
func TestCumulativeUsage_MultipleAdds(t *testing.T) {
	c := CumulativeUsage{}
	for i := uint32(1); i <= 5; i++ {
		c.Add(TokenUsage{InputTokens: i * 10, OutputTokens: i * 5})
	}
	if c.InputTokens != 150 || c.OutputTokens != 75 || c.TurnCount != 5 {
		t.Errorf("unexpected cumulative usage after 5 adds: %+v", c)
	}
}

// TestCumulativeUsage_LargeValues verifies the behavior covered by cumulative usage large values.
func TestCumulativeUsage_LargeValues(t *testing.T) {
	c := CumulativeUsage{}
	c.Add(TokenUsage{InputTokens: ^uint32(0), OutputTokens: ^uint32(0)})
	if c.InputTokens == 0 || c.OutputTokens == 0 {
		t.Error("large values should not overflow to zero")
	}
}
