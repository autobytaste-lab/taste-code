package turnstream

import (
	"fmt"
	"strings"
)

const SchemaVersion = 1

const (
	CodecJSON        = "json"
	CodecCBOR        = "cbor"
	CodecMessagePack = "messagepack"
	CodecProtobuf    = "protobuf"
	CodecFlatBuffers = "flatbuffers"
)

const (
	ProducerModelStream = "model_stream"
	ProducerToolRunner  = "tool_runner"
	ProducerLifecycle   = "lifecycle"
	ProducerMetrics     = "metrics"
	ProducerUI          = "ui"
)

const (
	EventTurnStarted             = "turn.lifecycle.started"
	EventTurnCompleted           = "turn.lifecycle.completed"
	EventTurnFailed              = "turn.lifecycle.failed"
	EventTurnCancelled           = "turn.lifecycle.cancelled"
	EventUserInputSubmitted      = "user.input.submitted"
	EventAssistantMessageStarted = "assistant.message.started"
	EventAssistantContentDelta   = "assistant.content.delta"
	EventAssistantPartStarted    = "assistant.content.part.started"
	EventAssistantPartCompleted  = "assistant.content.part.completed"
	EventAssistantMessageDone    = "assistant.message.completed"
	EventToolCallStarted         = "tool.call.started"
	EventToolCallDelta           = "tool.call.delta"
	EventToolCallCompleted       = "tool.call.completed"
	EventToolCallFailed          = "tool.call.failed"
	EventProviderNativeDelta     = "provider.native.delta"
	EventProviderUsageReported   = "provider.usage.reported"
	EventProviderStopReported    = "provider.stop.reported"
	EventMetricTiming            = "metric.timing"
	EventMetricToken             = "metric.token"
	EventMetricBackpressure      = "metric.backpressure"
	EventHeartbeat               = "heartbeat"
	EventError                   = "error"
)

type Event struct {
	SchemaVersion       int    `json:"schemaVersion"`
	Codec               string `json:"codec"`
	EventID             string `json:"eventID"`
	WorkspaceID         string `json:"workspaceID"`
	SessionID           string `json:"sessionID"`
	TurnID              string `json:"turnID"`
	TurnEpoch           uint64 `json:"turnEpoch,omitempty"`
	ProducerID          string `json:"producerID"`
	ProducerType        string `json:"producerType"`
	ProducerPriority    int    `json:"producerPriority,omitempty"`
	ProducerSeq         uint64 `json:"producerSeq"`
	EventType           string `json:"eventType"`
	CreatedAt           string `json:"createdAt"`
	ObservedAt          string `json:"observedAt,omitempty"`
	CausalParentEventID string `json:"causalParentEventID,omitempty"`
	AssistantMessageID  string `json:"assistantMessageID,omitempty"`
	ToolCallID          string `json:"toolCallID,omitempty"`
	NativeProvider      string `json:"nativeProvider,omitempty"`
	NativePayloadCodec  string `json:"nativePayloadCodec,omitempty"`
	ContentHash         string `json:"contentHash,omitempty"`
	Payload             []byte `json:"payload"`
}

type EventIDParts struct {
	TurnEpoch           uint64
	LogicalTimeUnixNano int64
	ProducerPriority    int
	ProducerID          string
	ProducerSeq         uint64
	RandomSuffix        string
}

func NewEventID(parts EventIDParts) string {
	producerID := sanitizeIDPart(parts.ProducerID)
	suffix := sanitizeIDPart(parts.RandomSuffix)
	return fmt.Sprintf("%020d-%020d-%04d-%s-%020d-%s", parts.TurnEpoch, parts.LogicalTimeUnixNano, parts.ProducerPriority, producerID, parts.ProducerSeq, suffix)
}

func (e Event) Validate() error {
	if e.SchemaVersion == 0 {
		return fmt.Errorf("schemaVersion is required")
	}
	if strings.TrimSpace(e.Codec) == "" {
		return fmt.Errorf("codec is required")
	}
	if strings.TrimSpace(e.EventID) == "" {
		return fmt.Errorf("eventID is required")
	}
	if strings.TrimSpace(e.WorkspaceID) == "" {
		return fmt.Errorf("workspaceID is required")
	}
	if strings.TrimSpace(e.SessionID) == "" {
		return fmt.Errorf("sessionID is required")
	}
	if strings.TrimSpace(e.TurnID) == "" {
		return fmt.Errorf("turnID is required")
	}
	if strings.TrimSpace(e.ProducerID) == "" {
		return fmt.Errorf("producerID is required")
	}
	if strings.TrimSpace(e.ProducerType) == "" {
		return fmt.Errorf("producerType is required")
	}
	if e.ProducerSeq == 0 {
		return fmt.Errorf("producerSeq is required")
	}
	if strings.TrimSpace(e.EventType) == "" {
		return fmt.Errorf("eventType is required")
	}
	if strings.TrimSpace(e.CreatedAt) == "" {
		return fmt.Errorf("createdAt is required")
	}
	if e.Payload == nil {
		return fmt.Errorf("payload is required")
	}
	return nil
}

func (e Event) AssistantDeltaAuthorized(authorizedProducerID string) bool {
	if e.EventType != EventAssistantContentDelta {
		return true
	}
	return strings.TrimSpace(e.ProducerType) == ProducerModelStream && strings.TrimSpace(e.ProducerID) == strings.TrimSpace(authorizedProducerID)
}

func sanitizeIDPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "none"
	}
	value = strings.ReplaceAll(value, "/", "_")
	value = strings.ReplaceAll(value, " ", "_")
	return value
}
