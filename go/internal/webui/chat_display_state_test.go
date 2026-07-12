package webui

import (
	"testing"
	"time"
)

func TestChatDisplayTurnStateSkipsEmptyExtractedXMLTools(t *testing.T) {
	turn := activeTurn{ID: 1, StartedAt: time.Unix(0, 0)}
	events := []streamEvent{
		{
			Type: "tool",
			Tool: &toolDTO{
				ID:      "extracted_xml_0",
				Name:    "read_file",
				Running: true,
			},
		},
		{
			Type: "tool",
			Tool: &toolDTO{
				ID:      "call_read",
				Name:    "read_file",
				Input:   `{"path":"README.md"}`,
				Running: true,
			},
		},
		{
			Type: "done",
			Result: &submitResultDTO{
				Tools: []toolDTO{
					{
						ID:     "extracted_xml_1",
						Name:   "read_file",
						Output: "legacy extracted output",
					},
					{
						ID:     "call_read",
						Name:   "read_file",
						Input:  `{"path":"README.md"}`,
						Output: "real output",
					},
				},
			},
		},
	}

	state := chatDisplayTurnStateFromEvents(turn, events)
	if len(state.Tools) != 1 {
		t.Fatalf("tools = %#v; want only the real tool", state.Tools)
	}
	if got := state.Tools[0]; got.ID != "call_read" || got.Output != "real output" {
		t.Fatalf("tool = %#v; want completed real tool", got)
	}
}
