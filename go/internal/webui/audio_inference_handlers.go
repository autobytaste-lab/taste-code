// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import "net/http"

func (s *Server) audioInferenceManager() *AudioInferenceManager {
	if s.audioInference == nil {
		s.audioInference = NewAudioInferenceManager(resolveAudioInferenceConfig(s.cfg.CWD))
	}
	return s.audioInference
}

func (s *Server) handleAudioInferenceStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, s.audioInferenceManager().Status(r.Context()))
}

func (s *Server) handleAudioInferenceStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	writeJSON(w, http.StatusOK, s.audioInferenceManager().Start(r.Context()))
}

func (s *Server) handleAudioInferenceStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	writeJSON(w, http.StatusOK, s.audioInferenceManager().Stop(r.Context()))
}
