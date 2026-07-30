// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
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

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	var body chatActivityPageResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
}

func TestActivityPageBeforeSeq(t *testing.T) {
	// build deterministic activity list: seqs 1..20
	activity := make([]chatMessageDTO, 20)
	for i := range activity {
		activity[i] = chatMessageDTO{ID: fmt.Sprintf("item-%d", i+1), Seq: int64(i + 1)}
	}

	t.Run("empty activity returns empty page", func(t *testing.T) {
		page := activityPageBeforeSeq(nil, 5, 8)
		if len(page.Items) != 0 || page.HasOlderActivity {
			t.Fatalf("unexpected page: %+v", page)
		}
	})

	t.Run("no older before first seq", func(t *testing.T) {
		page := activityPageBeforeSeq(activity, 1, 8)
		if len(page.Items) != 0 || page.HasOlderActivity {
			t.Fatalf("unexpected page: %+v", page)
		}
	})

	t.Run("first page returns items [5..12] with cursor before:5", func(t *testing.T) {
		page := activityPageBeforeSeq(activity, 13, 8)
		if len(page.Items) != 8 || !page.HasOlderActivity || page.OlderActivityCursor != "before:5" {
			t.Fatalf("unexpected first page: items=%d hasOlder=%v cursor=%q", len(page.Items), page.HasOlderActivity, page.OlderActivityCursor)
		}
	})

	t.Run("second page uses cursor before:5 and returns [1..4]", func(t *testing.T) {
		page := activityPageBeforeSeq(activity, 5, 8)
		if len(page.Items) != 4 || page.HasOlderActivity || page.OlderActivityCursor != "" {
			t.Fatalf("unexpected second page: items=%d hasOlder=%v cursor=%q", len(page.Items), page.HasOlderActivity, page.OlderActivityCursor)
		}
	})

	t.Run("cursor beyond all seqs returns newest page with older cursor", func(t *testing.T) {
		page := activityPageBeforeSeq(activity, 100, 8)
		if len(page.Items) != 8 || !page.HasOlderActivity || page.OlderActivityCursor != "before:13" {
			t.Fatalf("unexpected tail page: items=%d hasOlder=%v cursor=%q", len(page.Items), page.HasOlderActivity, page.OlderActivityCursor)
		}
	})

	t.Run("limit larger than activity returns all with no older", func(t *testing.T) {
		page := activityPageBeforeSeq(activity, 50, 100)
		if len(page.Items) != 20 || page.HasOlderActivity {
			t.Fatalf("unexpected large limit page: items=%d hasOlder=%v cursor=%q", len(page.Items), page.HasOlderActivity, page.OlderActivityCursor)
		}
	})
}

func TestParseActivityCursor(t *testing.T) {
	for name, tc := range map[string]struct {
		input   string
		wantSeq int64
		wantErr bool
	}{
		"valid":          {"before:12", 12, false},
		"leading space":  {" before:7 ", 7, false},
		"missing prefix": {"12", 0, true},
		"non-int":        {"before:abc", 0, true},
		"zero seq":       {"before:0", 0, true},
		"negative seq":   {"before:-3", 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			seq, err := parseActivityCursor(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("parse error = %v, wantErr=%v", err, tc.wantErr)
			}
			if seq != tc.wantSeq {
				t.Fatalf("seq=%d, want=%d", seq, tc.wantSeq)
			}
		})
	}
}
