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
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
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
