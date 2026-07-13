// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type SSEEvent struct {
	Event string `json:"event"`
	Data  any    `json:"data"`
}

// WriteSSE writes data for sse.
func WriteSSE(w http.ResponseWriter, event string, data any) error {
	w.Header().Set("Content-Type", "text/event-stream")
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	return err
}
