package turnstream

import "strings"

const Namespace = "turnstream"

func StreamEventKey(workspaceID, sessionID, turnID, eventID string) string {
	return StreamTurnPrefix(workspaceID, sessionID, turnID) + cleanKeyPart(eventID)
}

func StreamTurnPrefix(workspaceID, sessionID, turnID string) string {
	return "stream/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/event/"
}

func ViewTurnStateKey(workspaceID, sessionID, turnID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/state"
}

func ViewAssistantKey(workspaceID, sessionID, turnID, assistantMessageID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/assistant/" + cleanKeyPart(assistantMessageID)
}

func ViewToolKey(workspaceID, sessionID, turnID, toolCallID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/tools/" + cleanKeyPart(toolCallID)
}

func ViewMetricsKey(workspaceID, sessionID, turnID string) string {
	return "view/v1/ws/" + cleanKeyPart(workspaceID) + "/session/" + cleanKeyPart(sessionID) + "/turn/" + cleanKeyPart(turnID) + "/metrics"
}

func cleanKeyPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "default"
	}
	value = strings.ReplaceAll(value, "/", "_")
	value = strings.ReplaceAll(value, "\x00", "_")
	return value
}
