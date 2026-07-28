// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleChatActivityPageRejectsMissingCursor(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/chat-state/chat-1/activity?cwd=/tmp/work", nil)
	w := httptest.NewRecorder()

	s.handleChatActivityPage(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	if !strings.Contains(w.Body.String(), "cursor is required") {
		t.Fatalf("body = %q, want cursor error", w.Body.String())
	}
}

func TestHandleChatActivityPageRejectsMissingChatID(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/chat-state//activity?cursor=before:9", nil)
	w := httptest.NewRecorder()

	s.handleChatActivityPage(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
}

func TestHandleChatActivityPageReturnsNotFoundWhenNoActiveTurn(t *testing.T) {
	s := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/chat-state/chat-1/activity?cursor=before:9", nil)
	w := httptest.NewRecorder()

	s.handleChatActivityPage(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	var body chatActivityPageResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if body.Error == "" {
		t.Fatal("body.Error is empty, want client-safe error")
	}
}
