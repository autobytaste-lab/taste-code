// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	uiv1 "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestGRPCChatServiceListsCanonicalHistory(t *testing.T) {
	workspace := t.TempDir()
	sessionDir := testWebUISessionDir(t, workspace)
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := strings.Join([]string{
		`{"type":"session_meta","session_id":"chat","workspace_root":"` + filepath.ToSlash(workspace) + `"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Build a project dashboard"}]}}`,
		`{"type":"message","message":{"role":"assistant","blocks":[{"type":"text","text":"ok"}]}}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Add a review panel"}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}

	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		Submit:       noopSubmit,
		CWD:          workspace,
		AutosavePath: sessionPath,
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewChatServiceClient(conn)
	resp, err := client.ListChatHistory(ctx, &uiv1.ListChatHistoryRequest{
		WorkspaceRoot: workspace,
	})
	if err != nil {
		t.Fatalf("list chat history: %v", err)
	}
	if len(resp.GetHistory()) != 1 {
		t.Fatalf("history len = %d, want 1: %+v", len(resp.GetHistory()), resp.GetHistory())
	}
	item := resp.GetHistory()[0]
	if item.GetChatId() != "chat" ||
		item.GetSessionGroupId() != "chat" ||
		item.GetTitle() != "Build a project dashboard" ||
		item.GetPreview() != "Add a review panel" ||
		item.GetTurnCount() != 2 ||
		item.GetUserCount() != 2 ||
		item.GetAssistantCount() != 1 ||
		item.GetMessageCount() != 3 ||
		!item.GetActive() {
		t.Fatalf("unexpected history item: %+v", item)
	}
}

func TestGRPCChatServiceOrdersHistoryByCreatedAtDescending(t *testing.T) {
	workspace := t.TempDir()
	sessionDir := testWebUISessionDir(t, workspace)
	olderPath := filepath.Join(sessionDir, "older-created-active.jsonl")
	newerPath := filepath.Join(sessionDir, "newer-created.jsonl")

	olderSession := sessionpkg.New().WithWorkspaceRoot(workspace)
	olderSession.SessionID = "older-created-active"
	olderSession.CreatedAtMS = 1000
	olderSession.UpdatedAtMS = 9000
	if err := olderSession.PushMessage(types.NewUserText("Older created active chat")); err != nil {
		t.Fatalf("append older user message: %v", err)
	}
	if err := olderSession.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("ok")})); err != nil {
		t.Fatalf("append older assistant message: %v", err)
	}
	olderSession.CreatedAtMS = 1000
	olderSession.UpdatedAtMS = 9000
	if err := olderSession.SaveToPath(olderPath); err != nil {
		t.Fatalf("write older session: %v", err)
	}

	newerSession := sessionpkg.New().WithWorkspaceRoot(workspace)
	newerSession.SessionID = "newer-created"
	newerSession.CreatedAtMS = 5000
	newerSession.UpdatedAtMS = 5000
	if err := newerSession.PushMessage(types.NewUserText("Newer created chat")); err != nil {
		t.Fatalf("append newer user message: %v", err)
	}
	if err := newerSession.PushMessage(types.NewAssistant([]types.ContentBlock{types.NewTextBlock("ok")})); err != nil {
		t.Fatalf("append newer assistant message: %v", err)
	}
	newerSession.CreatedAtMS = 5000
	newerSession.UpdatedAtMS = 5000
	if err := newerSession.SaveToPath(newerPath); err != nil {
		t.Fatalf("write newer session: %v", err)
	}

	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		Submit:       noopSubmit,
		CWD:          workspace,
		AutosavePath: olderPath,
		SessionID:    "older-created-active",
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewChatServiceClient(conn)
	resp, err := client.ListChatHistory(ctx, &uiv1.ListChatHistoryRequest{
		WorkspaceRoot: workspace,
	})
	if err != nil {
		t.Fatalf("list chat history: %v", err)
	}
	if len(resp.GetHistory()) != 2 {
		t.Fatalf("history len = %d, want 2: %+v", len(resp.GetHistory()), resp.GetHistory())
	}
	if got := resp.GetHistory()[0].GetChatId(); got != "newer-created" {
		t.Fatalf("first chat id = %q, want newer-created; history=%+v", got, resp.GetHistory())
	}
	if !resp.GetHistory()[1].GetActive() {
		t.Fatalf("expected older-created-active to remain marked active: %+v", resp.GetHistory()[1])
	}
}

func TestGRPCChatServiceGetChatPreservesRichMessageDisplay(t *testing.T) {
	workspace := t.TempDir()
	sessionDir := testWebUISessionDir(t, workspace)
	sessionPath := filepath.Join(sessionDir, "chat.jsonl")
	raw := strings.Join([]string{
		`{"type":"session_meta","session_id":"chat","workspace_root":"` + filepath.ToSlash(workspace) + `"}`,
		`{"type":"message","message":{"role":"user","blocks":[{"type":"text","text":"Inspect project"}]}}`,
		`{"type":"message","message":{"role":"assistant","blocks":[{"type":"reasoning","text":"I will inspect first."},{"type":"text","text":"I will read README."},{"type":"tool_use","tool_use_id":"tool-1","tool_name":"read_file","input":"{\"path\":\"README.md\"}"},{"type":"text","text":"README is clear."}]}}`,
		"",
	}, "\n")
	if err := os.WriteFile(sessionPath, []byte(raw), 0o644); err != nil {
		t.Fatalf("write session: %v", err)
	}

	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		Submit:       noopSubmit,
		CWD:          workspace,
		AutosavePath: sessionPath,
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewChatServiceClient(conn)
	resp, err := client.GetChat(ctx, &uiv1.GetChatRequest{
		ChatId:        "chat",
		WorkspaceRoot: workspace,
		Full:          true,
	})
	if err != nil {
		t.Fatalf("get chat: %v", err)
	}
	messages := resp.GetConversation().GetMessages()
	if len(messages) != 2 {
		t.Fatalf("messages len = %d, want 2: %+v", len(messages), messages)
	}
	assistant := messages[1]
	if assistant.GetReasoning() != "I will inspect first." {
		t.Fatalf("reasoning = %q", assistant.GetReasoning())
	}
	if !strings.Contains(assistant.GetElementsJson(), `"kind":"reasoning"`) ||
		!strings.Contains(assistant.GetElementsJson(), `"README is clear."`) {
		t.Fatalf("elements json = %s", assistant.GetElementsJson())
	}
}

func TestChatConversationResponseToProtoPreservesRichMessageFields(t *testing.T) {
	proto := chatConversationResponseToProto(chatConversationResponse{
		ChatID: "chat",
		Title:  "Inspect project",
		Messages: []chatMessageDTO{{
			Role:                    "assistant",
			Text:                    "I will read README.\nREADME is clear.",
			Reasoning:               "I will inspect first.",
			ConversationDisplayMode: "codex",
			Elements: []chatMessageElementDTO{
				{Kind: "reasoning", Text: "I will inspect first."},
				{Kind: "text", Text: "I will read README."},
				{Kind: "tool", Tool: &toolDTO{ID: "tool-1", Name: "read_file", Input: `{"path":"README.md"}`}},
				{Kind: "text", Text: "README is clear."},
			},
			Tools: []toolDTO{{
				ID:    "tool-1",
				Name:  "read_file",
				Input: `{"path":"README.md"}`,
			}},
			Attachments: []ChatAttachment{{
				Type:    "plugin",
				ID:      "office",
				Name:    "Office",
				Version: "1.2.3",
				Enabled: true,
			}},
		}},
	})
	if len(proto.GetMessages()) != 1 {
		t.Fatalf("messages len = %d, want 1", len(proto.GetMessages()))
	}
	message := proto.GetMessages()[0]
	if message.GetReasoning() != "I will inspect first." ||
		message.GetConversationDisplayMode() != "codex" {
		t.Fatalf("message metadata = %+v", message)
	}
	if !strings.Contains(message.GetElementsJson(), `"kind":"tool"`) ||
		!strings.Contains(message.GetElementsJson(), `"README is clear."`) {
		t.Fatalf("elements json = %s", message.GetElementsJson())
	}
	if !strings.Contains(message.GetToolsJson(), `"name":"read_file"`) ||
		!strings.Contains(message.GetToolsJson(), `"path\":\"README.md\"`) {
		t.Fatalf("tools json = %s", message.GetToolsJson())
	}
	if !strings.Contains(message.GetAttachmentsJson(), `"type":"plugin"`) ||
		!strings.Contains(message.GetAttachmentsJson(), `"name":"Office"`) {
		t.Fatalf("attachments json = %s", message.GetAttachmentsJson())
	}
}

func TestGRPCChatServiceRequiresPairingAuthWhenEnabled(t *testing.T) {
	workspace := t.TempDir()
	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		Submit:             noopSubmit,
		CWD:                workspace,
		RequirePairingAuth: true,
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewChatServiceClient(conn)
	_, err = client.ListChatHistory(ctx, &uiv1.ListChatHistoryRequest{
		WorkspaceRoot: workspace,
	})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("status = %v, want Unauthenticated (err=%v)", status.Code(err), err)
	}
}

func TestGRPCBrainConfigServiceReturnsSettingsAndProviders(t *testing.T) {
	workspace := t.TempDir()
	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		Submit: noopSubmit,
		CWD:    workspace,
		ProviderChoices: func() []ProviderChoice {
			return []ProviderChoice{{
				ID:        "openai",
				Label:     "OpenAI",
				Type:      "openai-compatible",
				Provider:  "openai",
				Model:     "gpt-4.1",
				BaseURL:   "https://api.openai.com/v1",
				Enabled:   true,
				Available: true,
				Active:    true,
			}}
		},
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewBrainConfigServiceClient(conn)
	resp, err := client.GetBrainConfig(ctx, &uiv1.GetBrainConfigRequest{})
	if err != nil {
		t.Fatalf("get brain config: %v", err)
	}
	config := resp.GetConfig()
	if config.GetRuntimeSettings().GetJson() == "" {
		t.Fatalf("runtime settings JSON is empty")
	}
	if config.GetSettings().GetJson() == "" {
		t.Fatalf("workspace settings JSON is empty")
	}
	if config.GetSchemaVersion() <= 0 {
		t.Fatalf("schema version = %d, want > 0", config.GetSchemaVersion())
	}
	var provider *uiv1.ProviderChoice
	for _, candidate := range config.GetProviders() {
		if candidate.GetId() == "openai" {
			provider = candidate
			break
		}
	}
	if provider == nil {
		t.Fatalf("openai provider not found: %+v", config.GetProviders())
	}
	if provider.GetId() != "openai" ||
		provider.GetLabel() != "OpenAI" ||
		provider.GetType() != "openai-compatible" ||
		provider.GetBaseUrl() != "https://api.openai.com/v1" ||
		!provider.GetEnabled() ||
		!provider.GetAvailable() {
		t.Fatalf("unexpected provider: %+v", provider)
	}
}

func TestGRPCTurnServiceStreamsTypedEvents(t *testing.T) {
	workspace := t.TempDir()
	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		SubmitChat: func(ctx context.Context, chatID string, workspaceRoot string, input string, route ChatModelRoute, attachments []ChatAttachment, steerPrompt string, emit tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			if input != "hello" {
				t.Fatalf("input = %q, want hello", input)
			}
			if chatID != "chat-1" {
				t.Fatalf("chatID = %q, want chat-1", chatID)
			}
			if workspaceRoot != workspace {
				t.Fatalf("workspaceRoot = %q, want %q", workspaceRoot, workspace)
			}
			if route.ProviderID != "local" || route.Model != "qwen3" {
				t.Fatalf("route = %+v, want provider local model qwen3", route)
			}
			if len(attachments) != 1 || attachments[0].Path != "README.md" {
				t.Fatalf("attachments = %+v, want README.md", attachments)
			}
			emit(tui.BubbleREPLStreamEvent{Text: "hi"})
			emit(tui.BubbleREPLStreamEvent{ContextWindow: &tui.BubbleREPLContextWindow{Used: 10, Max: 100}})
			return tui.BubbleREPLSubmitResult{Output: "hi"}, nil
		},
		CWD: workspace,
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewTurnServiceClient(conn)
	stream, err := client.SubmitTurn(ctx, &uiv1.SubmitTurnRequest{
		Input:         "hello",
		ChatId:        "chat-1",
		WorkspaceRoot: workspace,
		ModelRoute: &uiv1.ChatModelRoute{
			ProviderId: "local",
			Model:      "qwen3",
		},
		Attachments: []*uiv1.TurnAttachment{{
			Type: "file",
			Path: "README.md",
			Name: "README.md",
		}},
		DangerouslyDisableSandbox: true,
	})
	if err != nil {
		t.Fatalf("submit turn: %v", err)
	}
	seen := map[string]*uiv1.SubmitTurnResponse{}
	for {
		event, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("recv turn event: %v", err)
		}
		seen[event.GetType()] = event
		if event.GetType() == "done" {
			break
		}
	}
	if seen["start"] == nil {
		t.Fatalf("start event not received: %+v", seen)
	}
	if text := seen["text"]; text == nil || text.GetText() != "hi" {
		t.Fatalf("text event = %+v, want hi", text)
	}
	if context := seen["context"]; context == nil ||
		context.GetContext().GetUsed() != 10 ||
		context.GetContext().GetMax() != 100 {
		t.Fatalf("context event = %+v, want used 10 max 100", context)
	}
	if done := seen["done"]; done == nil || done.GetResultJson() == "" {
		t.Fatalf("done event = %+v, want result JSON", done)
	}
}

func TestGRPCTurnServiceRequiresPairingAuthWhenEnabled(t *testing.T) {
	workspace := t.TempDir()
	listener := bufconn.Listen(1024 * 1024)
	grpcServer := newRuntimeGRPCServer(newServer(Config{
		SubmitChat: func(context.Context, string, string, string, ChatModelRoute, []ChatAttachment, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error) {
			return tui.BubbleREPLSubmitResult{}, nil
		},
		CWD:                workspace,
		RequirePairingAuth: true,
	}))
	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(grpcServer.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithInsecure(),
	)
	if err != nil {
		t.Fatalf("dial bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	client := uiv1.NewTurnServiceClient(conn)
	stream, err := client.SubmitTurn(ctx, &uiv1.SubmitTurnRequest{
		Input:  "hello",
		ChatId: "chat-1",
	})
	if err != nil {
		t.Fatalf("submit turn should create stream before auth error: %v", err)
	}
	_, err = stream.Recv()
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("status = %v, want Unauthenticated (err=%v)", status.Code(err), err)
	}
}
