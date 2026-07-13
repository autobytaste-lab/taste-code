// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PronunciationCheckRequest is the input for a pronunciation check.
type PronunciationCheckRequest struct {
	AudioPath    string
	AudioBase64  string
	ExpectedText string
	ContentType  string
	Language     string
}

// PronunciationCheckResult holds the outcome of a pronunciation check.
type PronunciationCheckResult struct {
	Assessment map[string]any
	Error      error
	ErrorCode  string // Machine-readable error code, empty on success
}

// PronunciationService is the core application service.
type PronunciationService interface {
	// Status returns non-sensitive runtime metadata.
	Status(transport string) map[string]any
	// Check performs a full pronunciation assessment.
	Check(ctx context.Context, req PronunciationCheckRequest) PronunciationCheckResult
}

type pronunciationService struct {
	cfg    Config
	client PythonClient
}

func NewPronunciationService(cfg Config, client PythonClient) PronunciationService {
	if client == nil {
		client = NewPronunciationClient(cfg.ModelURL, cfg.HFToken, nil)
	}
	return &pronunciationService{cfg: cfg, client: client}
}

func (s *pronunciationService) Status(transport string) map[string]any {
	data := map[string]any{
		"service": "pronunciation",
		"status":  "ready",
		"privacy": []string{
			"Audio is processed privately by the configured service.",
			"Credentials and implementation details are not returned.",
		},
	}
	if transport == "http" {
		data["transport"] = "http"
		data["authentication"] = "required"
	} else {
		data["transport"] = "stdio"
	}
	return data
}

func (s *pronunciationService) Check(ctx context.Context, req PronunciationCheckRequest) PronunciationCheckResult {
	audio, source, err := s.readAudio(req)
	if err != nil {
		return PronunciationCheckResult{Error: err, ErrorCode: "AUDIO_INPUT_INVALID"}
	}
	if int64(len(audio)) > s.cfg.MaxAudioBytes {
		return PronunciationCheckResult{
			Error:     fmt.Errorf("audio payload is %d bytes; maximum is %d", len(audio), s.cfg.MaxAudioBytes),
			ErrorCode: "AUDIO_TOO_LARGE",
		}
	}
	contentType := strings.TrimSpace(req.ContentType)
	if contentType == "" {
		contentType = contentTypeForAudioSource(source)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	expected := strings.TrimSpace(req.ExpectedText)
	language := strings.TrimSpace(req.Language)
	assessment, err := s.pythonAssessment(ctx, audio, contentType, expected, language)
	if err != nil {
		return PronunciationCheckResult{Error: err, ErrorCode: "MODEL_ASSESSMENT_FAILED"}
	}
	return PronunciationCheckResult{Assessment: assessment}
}

func (s *pronunciationService) pythonAssessment(ctx context.Context, audio []byte, contentType, expectedText, language string) (map[string]any, error) {
	assessmentURL := s.assessmentURL()
	if assessmentURL == "" {
		return nil, fmt.Errorf("pronunciation assessment requires PRONUNCIATION_ASSESSMENT_URL or a PRONUNCIATION_MODEL_URL ending in /transcribe")
	}
	raw, err := s.client.Assess(ctx, assessmentURL, audio, contentType, expectedText, language)
	if err != nil {
		return nil, err
	}
	assessment, ok := sanitizePythonAssessment(raw)
	if !ok {
		return nil, fmt.Errorf("python assessment response did not include a usable score and recognized_text")
	}
	return assessment, nil
}

func (s *pronunciationService) assessmentURL() string {
	if url := strings.TrimSpace(s.cfg.AssessmentURL); url != "" {
		return url
	}
	modelURL := strings.TrimSpace(s.cfg.ModelURL)
	if strings.HasSuffix(modelURL, "/transcribe") {
		return strings.TrimSuffix(modelURL, "/transcribe") + "/assess"
	}
	return ""
}

func (s *pronunciationService) readAudio(req PronunciationCheckRequest) ([]byte, string, error) {
	path := strings.TrimSpace(req.AudioPath)
	encoded := strings.TrimSpace(req.AudioBase64)
	if path == "" && encoded == "" {
		return nil, "", fmt.Errorf("provide audio_path or audio_base64")
	}
	if path != "" && encoded != "" {
		return nil, "", fmt.Errorf("provide only one of audio_path or audio_base64")
	}
	if encoded != "" {
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, "", fmt.Errorf("audio_base64 decode failed: %w", err)
		}
		return data, "audio_base64", nil
	}
	resolved, err := s.resolveAudioPath(path)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, "", err
	}
	if info.IsDir() {
		return nil, "", fmt.Errorf("audio_path is a directory: %s", resolved)
	}
	if info.Size() > s.cfg.MaxAudioBytes {
		return nil, "", fmt.Errorf("audio file is %d bytes; maximum is %d", info.Size(), s.cfg.MaxAudioBytes)
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, "", err
	}
	return data, resolved, nil
}

func (s *pronunciationService) resolveAudioPath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	var bases []string
	if s.cfg.CWD != "" {
		bases = append(bases, s.cfg.CWD)
	}
	if s.cfg.Workspace != "" && s.cfg.Workspace != s.cfg.CWD {
		bases = append(bases, s.cfg.Workspace)
	}
	for _, base := range bases {
		candidate := filepath.Join(base, path)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	if len(bases) > 0 {
		return filepath.Join(bases[0], path), nil
	}
	return filepath.Abs(path)
}
