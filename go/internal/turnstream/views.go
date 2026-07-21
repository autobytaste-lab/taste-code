package turnstream

type TurnViews struct {
	Turn       TurnStateView            `json:"turn"`
	Assistants map[string]AssistantView `json:"assistants"`
	Tools      map[string]ToolView      `json:"tools"`
	Metrics    MetricsView              `json:"metrics"`
	Errors     []ProjectionError        `json:"errors,omitempty"`
}

type TurnStateView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	WorkspaceID           string `json:"workspaceID"`
	SessionID             string `json:"sessionID"`
	TurnID                string `json:"turnID"`
	Status                string `json:"status"`
}

type AssistantView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	AssistantMessageID    string `json:"assistantMessageID"`
	Text                  string `json:"text"`
	TypedParts            []Part `json:"typedParts"`
	FinishReason          string `json:"finishReason,omitempty"`
}

type Part struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type ToolView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	ToolCallID            string `json:"toolCallID"`
	Name                  string `json:"name,omitempty"`
	Status                string `json:"status"`
	Input                 string `json:"input,omitempty"`
	Output                string `json:"output,omitempty"`
	IsError               bool   `json:"isError,omitempty"`
}

type MetricsView struct {
	ViewVersion           uint64 `json:"viewVersion"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
	OutputTokens          int64  `json:"outputTokens,omitempty"`
	TokensPerSecond       int64  `json:"tokensPerSecond,omitempty"`
	DurationMS            int64  `json:"durationMs,omitempty"`
}

type ProjectionError struct {
	EventID string `json:"eventID"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

type ViewInvalidation struct {
	Type                  string `json:"type"`
	WorkspaceID           string `json:"workspaceID"`
	SessionID             string `json:"sessionID"`
	TurnID                string `json:"turnID"`
	View                  string `json:"view"`
	AssistantMessageID    string `json:"assistantMessageID,omitempty"`
	ToolCallID            string `json:"toolCallID,omitempty"`
	Version               uint64 `json:"version"`
	DerivedThroughEventID string `json:"derivedThroughEventID"`
	UpdatedAt             string `json:"updatedAt"`
}

type AssistantDeltaPayload struct {
	Text string `json:"text"`
}
