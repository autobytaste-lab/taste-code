// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	uiv1.UnimplementedTurnServiceServer
	uiv1.UnimplementedVoiceServiceServer
	server *Server
}

func newRuntimeGRPCServer(server *Server) *grpc.Server {
	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(server.grpcPairingAuthInterceptor),
		grpc.StreamInterceptor(server.grpcPairingAuthStreamInterceptor),
	)
	runtimeServer := &runtimeGRPCServer{server: server}
	uiv1.RegisterChatServiceServer(grpcServer, runtimeServer)
	uiv1.RegisterBrainConfigServiceServer(grpcServer, runtimeServer)
	uiv1.RegisterTurnServiceServer(grpcServer, runtimeServer)
	uiv1.RegisterVoiceServiceServer(grpcServer, runtimeServer)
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

func (s *Server) grpcPairingAuthStreamInterceptor(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	_, _ = srv, info
	if !s.requiresGRPCPairingAuth() {
		return handler(srv, stream)
	}
	token := grpcBearerToken(stream.Context())
	if s.validPairingToken(token) || s.validRuntimeAuthBearerToken(stream.Context(), token) {
		return handler(srv, stream)
	}
	return status.Error(codes.Unauthenticated, "runtime pairing token or signed-in session required")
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
	sort.SliceStable(rows, func(i, j int) bool {
		leftCreated := parseChatHistoryProtoTimestamp(rows[i].GetCreatedAt())
		rightCreated := parseChatHistoryProtoTimestamp(rows[j].GetCreatedAt())
		if !leftCreated.Equal(rightCreated) {
			return leftCreated.After(rightCreated)
		}
		leftUpdated := parseChatHistoryProtoTimestamp(rows[i].GetUpdated())
		rightUpdated := parseChatHistoryProtoTimestamp(rows[j].GetUpdated())
		if !leftUpdated.Equal(rightUpdated) {
			return leftUpdated.After(rightUpdated)
		}
		return rows[i].GetChatId() > rows[j].GetChatId()
	})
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
	view, err := s.server.chatHistoryConversationViewFull(chatID, workspaceRoot, req.GetFull())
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

func (s *runtimeGRPCServer) SubmitTurn(req *uiv1.SubmitTurnRequest, stream uiv1.TurnService_SubmitTurnServer) error {
	if s.server.cfg.SubmitChat == nil {
		return status.Error(codes.Internal, "chat submit handler is not configured")
	}
	turnReq := turnRequestFromProto(req)
	if strings.TrimSpace(turnReq.Input) == "" && !turnReq.Resume {
		return status.Error(codes.InvalidArgument, "input is required")
	}
	chatID := strings.TrimSpace(turnReq.ChatID)
	if chatID == "" {
		chatID = "default"
	}
	start := time.Now()
	workspaceRoot := firstNonEmpty(strings.TrimSpace(turnReq.WorkspaceRoot), strings.TrimSpace(s.server.cfg.CWD))
	hub, started := s.server.chatTurnHub(chatID, turnReq, workspaceRoot, start)
	if hub == nil {
		return status.Error(codes.NotFound, "chat turn is not available to resume; retry without resume to start a new turn")
	}
	if turnReq.Resume && !started {
		if err := stream.Send(turnEventToProto(streamEvent{Type: "heartbeat", DurationMS: time.Since(start).Milliseconds()})); err != nil {
			return grpcStreamSendError(err)
		}
	}
	events, unsubscribe := hub.Subscribe(turnReq.AfterSeq)
	defer unsubscribe()
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return nil
			}
			if err := stream.Send(turnEventToProto(event)); err != nil {
				return grpcStreamSendError(err)
			}
		case <-stream.Context().Done():
			return grpcStreamSendError(stream.Context().Err())
		}
	}
}

func (s *runtimeGRPCServer) StopTurn(ctx context.Context, req *uiv1.StopTurnRequest) (*uiv1.StopTurnResponse, error) {
	_ = ctx
	chatID := strings.TrimSpace(req.GetChatId())
	if chatID == "" {
		chatID = "default"
	}
	workspaceRoot := strings.TrimSpace(req.GetWorkspaceRoot())
	if workspaceRoot == "" {
		workspaceRoot = strings.TrimSpace(s.server.cfg.CWD)
	}
	return &uiv1.StopTurnResponse{Stopped: s.server.cancelTurn(chatID, workspaceRoot)}, nil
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

func parseChatHistoryProtoTimestamp(value string) time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed
	}
	return time.Time{}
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
			Role:                    message.Role,
			Text:                    message.Text,
			CreatedAt:               message.CreatedAt,
			Reasoning:               message.Reasoning,
			ConversationDisplayMode: message.ConversationDisplayMode,
			ElementsJson:            jsonPayload(message.Elements),
			ToolsJson:               jsonPayload(message.Tools),
			AttachmentsJson:         jsonPayload(message.Attachments),
			Id:                      message.ID,
			Seq:                     message.Seq,
		})
	}
	return &uiv1.ChatConversation{
		ChatId:             conversation.ChatID,
		SessionGroupId:     conversation.SessionGroupID,
		Title:              conversation.Title,
		Messages:           messages,
		ModelRoute:         chatModelRouteToProto(conversation.ModelRoute),
		LoadedThrough:      conversation.LoadedThrough,
		LoadedThroughSeq:   conversation.LoadedThroughSeq,
		Error:              conversation.Error,
		DisplayWindowFrom:  int32(conversation.DisplayWindowFrom),
		DisplayWindowTo:    int32(conversation.DisplayWindowTo),
		TotalMessages:      int32(conversation.TotalMessages),
		HasMoreBefore:      conversation.HasMoreBefore,
		Running:            conversation.Running,
		ActiveTurnStartSeq: conversation.ActiveTurnStartSeq,
		ActiveTurnLastSeq:  conversation.ActiveTurnLastSeq,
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

func chatModelRouteFromProto(route *uiv1.ChatModelRoute) ChatModelRoute {
	if route == nil {
		return ChatModelRoute{}
	}
	return ChatModelRoute{
		ProviderID:     route.GetProviderId(),
		ProviderLabel:  route.GetProviderLabel(),
		Model:          route.GetModel(),
		BaseURL:        route.GetBaseUrl(),
		ModelProfileID: route.GetModelProfileId(),
	}
}

func turnRequestFromProto(req *uiv1.SubmitTurnRequest) turnRequest {
	if req == nil {
		return turnRequest{}
	}
	attachments := make([]ChatAttachment, 0, len(req.GetAttachments()))
	for _, attachment := range req.GetAttachments() {
		attachments = append(attachments, turnAttachmentFromProto(attachment))
	}
	return turnRequest{
		Input:                     req.GetInput(),
		ChatID:                    req.GetChatId(),
		WorkspaceRoot:             req.GetWorkspaceRoot(),
		ModelRoute:                chatModelRouteFromProto(req.GetModelRoute()),
		Attachments:               attachments,
		TurnEconomyMode:           req.GetTurnEconomyMode(),
		TurnMode:                  req.GetTurnMode(),
		SteerPrompt:               req.GetSteerPrompt(),
		DangerouslyDisableSandbox: req.GetDangerouslyDisableSandbox(),
		Resume:                    req.GetResume(),
		AfterSeq:                  req.GetAfterSeq(),
	}
}

func turnAttachmentFromProto(attachment *uiv1.TurnAttachment) ChatAttachment {
	if attachment == nil {
		return ChatAttachment{}
	}
	return ChatAttachment{
		Type:        attachment.GetType(),
		Path:        attachment.GetPath(),
		Name:        attachment.GetName(),
		IsImage:     attachment.GetIsImage(),
		Temporary:   attachment.GetTemporary(),
		ID:          attachment.GetId(),
		Version:     attachment.GetVersion(),
		Kind:        attachment.GetKind(),
		Description: attachment.GetDescription(),
		Icon:        attachment.GetIcon(),
		Enabled:     attachment.GetEnabled(),
	}
}

func turnEventToProto(event streamEvent) *uiv1.SubmitTurnResponse {
	return &uiv1.SubmitTurnResponse{
		Seq:             event.Seq,
		Type:            event.Type,
		Text:            event.Text,
		Reasoning:       event.Reasoning,
		Status:          event.Status,
		FinishReason:    event.FinishReason,
		Tool:            toolDTOToProto(event.Tool),
		Ask:             askDTOToProto(event.Ask),
		Context:         contextDTOToProto(event.Context),
		TokenSpeed:      tokenSpeedDTOToProto(event.TokenSpeed),
		Compaction:      compactionDTOToProto(event.Compaction),
		Provider:        providerDTOToProto(event.Provider),
		ResultJson:      jsonPayload(event.Result),
		WorkforceJson:   jsonPayload(event.Workforce),
		AutobytasteJson: jsonPayload(event.AutoByTaste),
		UiErrorsJson:    jsonPayload(event.UIErrors),
		Error:           event.Error,
		DurationMs:      event.DurationMS,
	}
}

func toolDTOToProto(tool *toolDTO) *uiv1.TurnTool {
	if tool == nil {
		return nil
	}
	return &uiv1.TurnTool{
		Id:         tool.ID,
		Name:       tool.Name,
		Input:      tool.Input,
		Output:     tool.Output,
		ImagePaths: append([]string(nil), tool.ImagePaths...),
		ImageUrls:  append([]string(nil), tool.ImageURLs...),
		IsError:    tool.IsError,
		Running:    tool.Running,
	}
}

func askDTOToProto(ask *askDTO) *uiv1.TurnAsk {
	if ask == nil {
		return nil
	}
	return &uiv1.TurnAsk{
		Id:       ask.ID,
		Question: ask.Question,
		Options:  append([]string(nil), ask.Options...),
		Multiple: ask.Multiple,
	}
}

func contextDTOToProto(context *contextDTO) *uiv1.TurnContext {
	if context == nil {
		return nil
	}
	return &uiv1.TurnContext{
		Used:      context.Used,
		Max:       context.Max,
		RawUsed:   context.RawUsed,
		OverLimit: context.OverLimit,
	}
}

func tokenSpeedDTOToProto(speed *tokenSpeedDTO) *uiv1.TurnTokenSpeed {
	if speed == nil {
		return nil
	}
	return &uiv1.TurnTokenSpeed{
		OutputTokens:       speed.OutputTokens,
		TokensPerSecond:    speed.TokensPerSecond,
		PromptProcessingMs: speed.PromptProcessingMS,
		TimeToFirstTokenMs: speed.TimeToFirstTokenMS,
		DecodeMs:           speed.DecodeMS,
	}
}

func compactionDTOToProto(compaction *compactionDTO) *uiv1.TurnCompaction {
	if compaction == nil {
		return nil
	}
	return &uiv1.TurnCompaction{
		Reason:              compaction.Reason,
		TaskKind:            compaction.TaskKind,
		BackupId:            compaction.BackupID,
		RemovedMessageCount: int32(compaction.RemovedMessageCount),
		BeforeTokens:        int32(compaction.BeforeTokens),
		AfterTokens:         int32(compaction.AfterTokens),
	}
}

func providerDTOToProto(provider *providerDTO) *uiv1.TurnProvider {
	if provider == nil {
		return nil
	}
	return &uiv1.TurnProvider{
		Model:          provider.Model,
		Provider:       provider.Provider,
		ProviderHealth: provider.ProviderHealth,
		ProviderError:  provider.ProviderError,
		ContextMax:     provider.ContextMax,
	}
}

func jsonPayload(value any) string {
	if value == nil {
		return ""
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(payload)
}

func grpcStreamSendError(err error) error {
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "turn stream canceled")
	}
	return err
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
