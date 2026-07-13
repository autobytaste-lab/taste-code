// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"net/http"

	mcpserver "github.com/mark3labs/mcp-go/server"
)

// Runtime holds the application wiring for the pronunciation plugin.
type Runtime struct {
	cfg    Config
	svc    PronunciationService
	client PythonClient

	apiLimiter     *tokenBucket
	audioLimiter   *tokenBucket
	dailyCheck     *dailyCounter
}

// NewRuntimeFromEnv creates a Runtime from environment variables.
func NewRuntimeFromEnv(version string) (*Runtime, error) {
	cfg, err := NewConfigFromEnv(version)
	if err != nil {
		return nil, err
	}
	return NewRuntime(cfg, nil), nil
}

// NewRuntime creates a Runtime with explicit config.
func NewRuntime(cfg Config, httpClient *http.Client) *Runtime {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: cfg.HTTPTimeout}
	}
	cl := NewPronunciationClient(cfg.ModelURL, cfg.HFToken, httpClient)
	r := &Runtime{
		cfg:    cfg,
		client: cl,
		svc:    NewPronunciationService(cfg, cl),
	}
	// Initialize rate limiters from config
	rps := cfg.HTTPRateLimitPerSecond
	burst := cfg.HTTPRateLimitBurst
	if rps <= 0 {
		rps = DefaultRatePerSecond
	}
	if burst <= 0 {
		burst = DefaultRateBurst
	}
	r.apiLimiter = newTokenBucket(rps, float64(burst))
	audioRPS := DefaultAudioRatePerSecond
	audioBurst := DefaultAudioRateBurst
	r.audioLimiter = newTokenBucket(audioRPS, float64(audioBurst))
	r.dailyCheck = &dailyCounter{maxDaily: 0} // 0 = unlimited
	return r
}

// NewServer creates an MCP server from the Runtime.
func (r *Runtime) NewServer() *mcpserver.MCPServer {
	return NewMCPServer(ServerName, r.cfg.Version, r.svc)
}

// pronunciationAssessment preserved for backward compatibility with tests.
type pronunciationAssessment struct {
	Score               int                     `json:"score"`
	RecognizedText      string                  `json:"recognized_text"`
	ExpectedText        string                  `json:"expected_text,omitempty"`
	Incorrect           []string                `json:"incorrect,omitempty"`
	MissingWords        []string                `json:"missing_words,omitempty"`
	UnexpectedWords     []string                `json:"unexpected_words,omitempty"`
	PhonemeDetails      []phonemeWordAssessment `json:"phoneme_details,omitempty"`
	IDAAnalysis         idaAnalysis             `json:"ida_analysis,omitempty"`
	IDADetails          []idaErrorDetail        `json:"ida_details,omitempty"`
	ProblemSummary      []string                `json:"problem_summary,omitempty"`
	Recommendations     []string                `json:"recommendations"`
	ModelOnlyAssessment bool                    `json:"model_only_assessment"`
}

type phonemeWordAssessment struct {
	ExpectedWord     string   `json:"expected_word"`
	ExpectedPhonemes []string `json:"expected_phonemes"`
	HeardWord        string   `json:"heard_word,omitempty"`
	HeardPhonemes    []string `json:"heard_phonemes,omitempty"`
	Status           string   `json:"status"`
	Issue            string   `json:"issue,omitempty"`
}

type idaAnalysis struct {
	Scheme        string           `json:"scheme"`
	Counts        idaErrorCounts   `json:"counts"`
	TotalErrors   int              `json:"total_errors"`
	Summary       []string         `json:"summary"`
	Details       []idaErrorDetail `json:"details"`
	TeachingFocus []string         `json:"teaching_focus"`
}

type idaErrorCounts struct {
	Insertions  int `json:"insertions"`
	Deletions   int `json:"deletions"`
	Alterations int `json:"alterations"`
}

type idaErrorDetail struct {
	Type             string   `json:"type"`
	Label            string   `json:"label"`
	ExpectedWord     string   `json:"expected_word,omitempty"`
	HeardWord        string   `json:"heard_word,omitempty"`
	ExpectedPhonemes []string `json:"expected_phonemes,omitempty"`
	HeardPhonemes    []string `json:"heard_phonemes,omitempty"`
	Severity         string   `json:"severity"`
	TeachingNote     string   `json:"teaching_note"`
}
