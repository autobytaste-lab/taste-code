package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type PronunciationClient struct {
	modelURL   string
	token      string
	httpClient *http.Client
}

type InferenceResult struct {
	Transcript string
	Raw        any
}

func NewPronunciationClient(modelURL, token string, httpClient *http.Client) *PronunciationClient {
	return &PronunciationClient{modelURL: strings.TrimSpace(modelURL), token: strings.TrimSpace(token), httpClient: httpClient}
}

func (c *PronunciationClient) Infer(ctx context.Context, audio []byte, contentType string) (InferenceResult, error) {
	if strings.TrimSpace(c.modelURL) == "" {
		return InferenceResult{}, fmt.Errorf("model URL is empty")
	}
	if len(audio) == 0 {
		return InferenceResult{}, fmt.Errorf("audio payload is empty")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.modelURL, bytes.NewReader(audio))
	if err != nil {
		return InferenceResult{}, err
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return InferenceResult{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return InferenceResult{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return InferenceResult{}, fmt.Errorf("pronunciation model HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var raw any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &raw); err != nil {
			return InferenceResult{}, fmt.Errorf("decode pronunciation model response: %w", err)
		}
	}
	return InferenceResult{Transcript: extractTranscript(raw), Raw: raw}, nil
}

func extractTranscript(raw any) string {
	switch v := raw.(type) {
	case map[string]any:
		for _, key := range []string{"text", "transcription", "transcript", "generated_text", "label"} {
			if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		if arr, ok := v["chunks"].([]any); ok {
			var parts []string
			for _, item := range arr {
				if m, ok := item.(map[string]any); ok {
					if s, ok := m["text"].(string); ok && strings.TrimSpace(s) != "" {
						parts = append(parts, strings.TrimSpace(s))
					}
				}
			}
			return strings.Join(parts, " ")
		}
	case []any:
		for _, item := range v {
			if transcript := extractTranscript(item); transcript != "" {
				return transcript
			}
		}
	case string:
		return strings.TrimSpace(v)
	}
	return ""
}
