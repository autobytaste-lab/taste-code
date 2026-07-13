// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAudioInferenceStatusRoute(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: false, BaseURL: "http://127.0.0.1:8766"})}
	req := httptest.NewRequest(http.MethodGet, "/api/inference/audio/status", nil)
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", rr.Code, rr.Body.String())
	}
	var decoded audioInferenceStatus
	if err := json.Unmarshal(rr.Body.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.State != "disabled" {
		t.Fatalf("State = %q", decoded.State)
	}
}

func TestAudioInferenceStartRequiresPost(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:8766"})}
	req := httptest.NewRequest(http.MethodGet, "/api/inference/audio/start", nil)
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rr.Code)
	}
}

func TestAudioInferenceStopRequiresPost(t *testing.T) {
	s := &Server{audioInference: NewAudioInferenceManager(audioInferenceConfig{Enabled: true, BaseURL: "http://127.0.0.1:8766"})}
	req := httptest.NewRequest(http.MethodGet, "/api/inference/audio/stop", nil)
	rr := httptest.NewRecorder()
	s.routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rr.Code)
	}
}
