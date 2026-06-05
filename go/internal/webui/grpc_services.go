package webui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	uiv1 "github.com/autobytaste-lab/tastecode-go/internal/grpcui/uiv1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type runtimeGRPCServer struct {
	uiv1.UnimplementedChatServiceServer
	uiv1.UnimplementedBrainConfigServiceServer
	server *Server
}

func newRuntimeGRPCServer(server *Server) *grpc.Server {
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(server.grpcPairingAuthInterceptor))
	runtimeServer := &runtimeGRPCServer{server: server}
	uiv1.RegisterChatServiceServer(grpcServer, runtimeServer)
	uiv1.RegisterBrainConfigServiceServer(grpcServer, runtimeServer)
	return grpcServer
}

func (s *Server) grpcPairingAuthInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	_ = info
	if !s.requiresGRPCPairingAuth() {
		return handler(ctx, req)
	}
	token := grpcBearerToken(ctx)
	if s.validPairingToken(token) || s.validRuntimeAuthBearerToken(ctx, token) {
		return handler(ctx, req)
	}
	return nil, status.Error(codes.Unauthenticated, "runtime pairing token or signed-in session required")
}

func (s *Server) requiresGRPCPairingAuth() bool {
	if s.cfg.RuntimeConfig.FeatureConfig.AuthConfig.Required {
		return true
	}
	if s.cfg.RequirePairingAuth {
		return true
	}
	if envBool("TASTECODE_REQUIRE_PAIRING_AUTH") {
		return true
	}
	publicURL := strings.TrimSpace(firstNonEmpty(
		s.cfg.PublicBaseURL,
		os.Getenv("TASTECODE_PUBLIC_BASE_URL"),
		os.Getenv("TASTECODE_CLOUDFLARE_URL"),
	))
	return publicURL != "" && !isLoopbackURL(publicURL)
}

func grpcBearerToken(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	for _, value := range md.Get("authorization") {
		value = strings.TrimSpace(value)
		if len(value) >= len("Bearer ") && strings.EqualFold(value[:len("Bearer ")], "Bearer ") {
			return strings.TrimSpace(value[len("Bearer "):])
		}
	}
	return ""
}

func (s *Server) validRuntimeAuthBearerToken(ctx context.Context, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" || !strings.HasPrefix(token, "tcsess_") {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "/grpc", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return s.validRuntimeAuthToken(req)
}

func (s *runtimeGRPCServer) ListChatHistory(ctx context.Context, req *uiv1.ListChatHistoryRequest) (*uiv1.ListChatHistoryResponse, error) {
	workspaceRoot, ok := s.server.grpcChatHistoryWorkspaceRoot(req.GetWorkspaceRoot())
	if !ok {
		return &uiv1.ListChatHistoryResponse{}, nil
	}
	view, err := s.server.listChatHistoryView(ctx, workspaceRoot, int(req.GetLimit()))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	rows := make([]*uiv1.ChatHistoryRow, 0, len(view.History))
	for _, item := range view.History {
		rows = append(rows, chatHistoryDTOToProto(item))
	}
	return &uiv1.ListChatHistoryResponse{History: rows}, nil
}

func (s *runtimeGRPCServer) GetChat(ctx context.Context, req *uiv1.GetChatRequest) (*uiv1.GetChatResponse, error) {
	_ = ctx
	chatID := strings.TrimSpace(req.GetChatId())
	if chatID == "" {
		return nil, status.Error(codes.InvalidArgument, "chat id is required")
	}
	workspaceRoot, ok := s.server.grpcChatHistoryWorkspaceRoot(req.GetWorkspaceRoot())
	if !ok {
		return nil, status.Error(codes.NotFound, "chat history not found")
	}
	view, err := s.server.chatHistoryConversationView(chatID, workspaceRoot)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !view.Found {
		return nil, status.Error(codes.NotFound, "chat history not found")
	}
	return &uiv1.GetChatResponse{
		Conversation: chatConversationResponseToProto(view.Conversation),
	}, nil
}

func (s *runtimeGRPCServer) ArchiveChat(ctx context.Context, req *uiv1.ArchiveChatRequest) (*uiv1.ArchiveChatResponse, error) {
	chatID := strings.TrimSpace(req.GetChatId())
	if chatID == "" {
		return nil, status.Error(codes.InvalidArgument, "chat id is required")
	}
	workspaceRoot, ok := s.server.grpcChatHistoryWorkspaceRoot(req.GetWorkspaceRoot())
	if !ok {
		return nil, status.Error(codes.NotFound, "chat history not found")
	}
	result, found, err := s.server.archiveChatHistoryView(ctx, chatID, workspaceRoot)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !found {
		return nil, status.Error(codes.NotFound, "chat history not found")
	}
	return &uiv1.ArchiveChatResponse{Result: chatHistoryMutationResponseToProto(result)}, nil
}

func (s *runtimeGRPCServer) ArchiveAllChats(ctx context.Context, req *uiv1.ArchiveAllChatsRequest) (*uiv1.ArchiveAllChatsResponse, error) {
	_ = ctx
	workspaceRoot, ok := s.server.grpcChatHistoryWorkspaceRoot(req.GetWorkspaceRoot())
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "workspace root is invalid")
	}
	result, err := s.server.archiveAllChatHistoryView(workspaceRoot)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &uiv1.ArchiveAllChatsResponse{Result: chatHistoryMutationResponseToProto(result)}, nil
}

func (s *runtimeGRPCServer) GetBrainConfig(ctx context.Context, req *uiv1.GetBrainConfigRequest) (*uiv1.GetBrainConfigResponse, error) {
	_, _ = ctx, req
	configView, err := brainConfigViewToProto(s.server.brainConfigView())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &uiv1.GetBrainConfigResponse{Config: configView}, nil
}

func (s *runtimeGRPCServer) UpdateBrainConfig(ctx context.Context, req *uiv1.UpdateBrainConfigRequest) (*uiv1.UpdateBrainConfigResponse, error) {
	_ = ctx
	settingsJSON := strings.TrimSpace(req.GetSettings().GetJson())
	if settingsJSON == "" {
		return nil, status.Error(codes.InvalidArgument, "settings JSON is required")
	}
	var settings config.WorkspaceSettingsBody
	if err := json.Unmarshal([]byte(settingsJSON), &settings); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid settings JSON: "+err.Error())
	}
	view, err := s.server.updateBrainConfigView(settings, req.GetSettingsScope())
	if err != nil {
		return nil, grpcStatusFromSettingsError(err)
	}
	configView, err := brainConfigViewToProto(view)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &uiv1.UpdateBrainConfigResponse{Config: configView}, nil
}

func (s *runtimeGRPCServer) FetchProviderModels(ctx context.Context, req *uiv1.FetchProviderModelsRequest) (*uiv1.FetchProviderModelsResponse, error) {
	var result providerModelsResponse
	if strings.TrimSpace(req.GetProviderId()) == "" &&
		strings.TrimSpace(req.GetType()) == "" &&
		strings.TrimSpace(req.GetBaseUrl()) == "" {
		result = s.server.providerModels(ctx)
	} else {
		result = s.server.providerModelsForConfig(ctx, providerModelsRequest{
			ID:             req.GetProviderId(),
			Type:           req.GetType(),
			BaseURL:        req.GetBaseUrl(),
			Auth:           req.GetAuth(),
			APIKey:         req.GetApiKey(),
			OpenAIAPI:      req.GetOpenaiApi(),
			OAuthProvider:  req.GetOauthProvider(),
			OAuthTokenEnv:  req.GetOauthTokenEnv(),
			OAuthTokenPath: req.GetOauthTokenPath(),
			Model:          req.GetModel(),
		})
	}
	if strings.TrimSpace(result.Error) != "" {
		return nil, status.Error(codes.FailedPrecondition, result.Error)
	}
	return &uiv1.FetchProviderModelsResponse{Models: result.Models}, nil
}

func (s *runtimeGRPCServer) SwitchProvider(ctx context.Context, req *uiv1.SwitchProviderRequest) (*uiv1.SwitchProviderResponse, error) {
	_ = ctx
	if s.server.cfg.SwitchProvider == nil {
		return nil, status.Error(codes.NotFound, "provider switching is not configured")
	}
	id := strings.TrimSpace(req.GetId())
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "provider id is required")
	}
	result, err := s.server.cfg.SwitchProvider(ProviderSwitchRequest{
		ID:      id,
		Model:   strings.TrimSpace(req.GetModel()),
		BaseURL: strings.TrimSpace(req.GetBaseUrl()),
	})
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	s.server.applyProviderResult(result)
	return providerSwitchResultToProto(result), nil
}

func (s *Server) grpcChatHistoryWorkspaceRoot(root string) (string, bool) {
	root = firstNonEmpty(root, strings.TrimSpace(s.cfg.CWD))
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return filepath.Clean(root), true
	}
	return strings.TrimSpace(s.cfg.CWD), false
}

func chatHistoryDTOToProto(item chatHistoryDTO) *uiv1.ChatHistoryRow {
	return &uiv1.ChatHistoryRow{
		ChatId:         item.ChatID,
		SessionGroupId: item.SessionGroupID,
		Title:          item.Title,
		Preview:        item.Preview,
		CreatedAt:      item.CreatedAt,
		Updated:        item.Updated,
		TurnCount:      int32(item.TurnCount),
		UserCount:      int32(item.UserCount),
		AssistantCount: int32(item.AssistantCount),
		MessageCount:   int32(item.MessageCount),
		Active:         item.Active,
		Running:        item.Running,
		Status:         item.Status,
		ModelRoute:     chatModelRouteToProto(item.ModelRoute),
	}
}

func chatConversationResponseToProto(conversation chatConversationResponse) *uiv1.ChatConversation {
	messages := make([]*uiv1.ChatMessage, 0, len(conversation.Messages))
	for _, message := range conversation.Messages {
		messages = append(messages, &uiv1.ChatMessage{
			Role:      message.Role,
			Text:      message.Text,
			CreatedAt: message.CreatedAt,
		})
	}
	return &uiv1.ChatConversation{
		ChatId:           conversation.ChatID,
		SessionGroupId:   conversation.SessionGroupID,
		Title:            conversation.Title,
		Messages:         messages,
		ModelRoute:       chatModelRouteToProto(conversation.ModelRoute),
		LoadedThrough:    conversation.LoadedThrough,
		LoadedThroughSeq: conversation.LoadedThroughSeq,
		Error:            conversation.Error,
	}
}

func chatHistoryMutationResponseToProto(result chatHistoryMutationResponse) *uiv1.ChatHistoryMutationResponse {
	history := make([]*uiv1.ChatHistoryRow, 0, len(result.History))
	for _, item := range result.History {
		history = append(history, chatHistoryDTOToProto(item))
	}
	return &uiv1.ChatHistoryMutationResponse{
		Archived: int32(result.Archived),
		Removed:  int32(result.Removed),
		History:  history,
	}
}

func chatModelRouteToProto(route ChatModelRoute) *uiv1.ChatModelRoute {
	return &uiv1.ChatModelRoute{
		ProviderId:     route.ProviderID,
		ProviderLabel:  route.ProviderLabel,
		Model:          route.Model,
		BaseUrl:        route.BaseURL,
		ModelProfileId: route.ModelProfileID,
	}
}

func brainConfigViewToProto(view BrainConfigView) (*uiv1.BrainConfigView, error) {
	settingsJSON, err := json.Marshal(view.Response.Settings)
	if err != nil {
		return nil, err
	}
	secrets := make(map[string]*uiv1.SettingsSecretState, len(view.Response.Secrets))
	for key, secret := range view.Response.Secrets {
		secrets[key] = &uiv1.SettingsSecretState{
			Configured: secret.Configured,
			Source:     secret.Source,
		}
	}
	providers := make([]*uiv1.ProviderChoice, 0, len(view.Providers))
	for _, provider := range view.Providers {
		providers = append(providers, providerChoiceToProto(provider))
	}
	return &uiv1.BrainConfigView{
		Settings: &uiv1.JSONValue{
			Json: string(settingsJSON),
		},
		Secrets:       secrets,
		SchemaVersion: int32(view.Response.SchemaVersion),
		Warnings:      append([]string(nil), view.Response.Warnings...),
		Providers:     providers,
		RuntimeSettings: &uiv1.JSONValue{
			Json: settingsResponseJSON(view.Response),
		},
	}, nil
}

func providerChoiceToProto(choice ProviderChoice) *uiv1.ProviderChoice {
	return &uiv1.ProviderChoice{
		Id:                  choice.ID,
		Label:               choice.Label,
		Model:               choice.Model,
		BaseUrl:             choice.BaseURL,
		Active:              choice.Active,
		Enabled:             choice.Enabled,
		Type:                choice.Type,
		Provider:            choice.Provider,
		OpenaiApi:           choice.OpenAIAPI,
		Auth:                choice.Auth,
		Local:               choice.Local,
		Available:           choice.Available,
		ConversationDisplay: choice.ConversationDisplay,
		Detail:              choice.Detail,
	}
}

func providerSwitchResultToProto(result ProviderSwitchResult) *uiv1.SwitchProviderResponse {
	return &uiv1.SwitchProviderResponse{
		Id:           result.ID,
		Label:        result.Label,
		Provider:     result.Provider,
		Model:        result.Model,
		BaseUrl:      result.BaseURL,
		Auth:         result.Auth,
		SettingsPath: result.SettingsPath,
		ContextMax:   result.ContextMax,
	}
}

func grpcStatusFromSettingsError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*config.WorkspaceSettingsValidationError); ok {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}

func startGRPCRuntimeAPIServer(ctx context.Context, cfg Config, outWriter func(string, ...any)) func(context.Context) error {
	addr := strings.TrimSpace(cfg.GRPCAddr)
	if addr == "" {
		return nil
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		if outWriter != nil {
			outWriter("  gRPC runtime API unavailable: %v\n", err)
		}
		return nil
	}
	server := newRuntimeGRPCServer(newServer(cfg))
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()
	if outWriter != nil {
		outWriter("  gRPC %s\n", listener.Addr().String())
	}
	return func(shutdownCtx context.Context) error {
		stopped := make(chan struct{})
		go func() {
			server.GracefulStop()
			close(stopped)
		}()
		select {
		case <-stopped:
		case <-shutdownCtx.Done():
			server.Stop()
		}
		select {
		case err := <-done:
			if errors.Is(err, grpc.ErrServerStopped) {
				return nil
			}
			return err
		case <-time.After(100 * time.Millisecond):
			return nil
		}
	}
}
