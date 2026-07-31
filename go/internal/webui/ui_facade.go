// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

type ChatHistoryView struct {
	History []chatHistoryDTO
}

type ChatHistoryConversationView struct {
	Conversation chatConversationResponse
	Found        bool
}

type BrainConfigView struct {
	Response  settingsResponse
	Providers []ProviderChoice
}

func (s *Server) listChatHistoryView(ctx context.Context, workspaceRoot string, limit int) (ChatHistoryView, error) {
	history, err := s.chatHistorySummaries(ctx, workspaceRoot)
	if err != nil {
		return ChatHistoryView{}, err
	}
	if limit > 0 && len(history) > limit {
		history = history[:limit]
	}
	return ChatHistoryView{History: history}, nil
}

func (s *Server) chatHistoryConversationView(chatID string, workspaceRoot string) (ChatHistoryConversationView, error) {
	return s.chatHistoryConversationViewFull(chatID, workspaceRoot, false)
}

func (s *Server) chatHistoryConversationViewFull(chatID string, workspaceRoot string, full bool) (ChatHistoryConversationView, error) {
	trimmed := strings.TrimSpace(chatID)
	if trimmed == "" {
		return ChatHistoryConversationView{}, fmt.Errorf("chat id is required")
	}
	conversation, ok, err := s.loadChatHistoryConversationFull(trimmed, workspaceRoot, full)
	if err != nil {
		return ChatHistoryConversationView{}, err
	}
	boundary := s.activeTurnBoundaryForChat(trimmed, workspaceRoot)
	if !ok && boundary.Running {
		conversation = chatConversationResponse{
			ChatID:         canonicalChatHistoryID(trimmed),
			SessionGroupID: canonicalChatHistoryID(trimmed),
			Title:          "Chat history",
			Messages:       []chatMessageDTO{},
		}
		if conversation.ChatID == "" {
			conversation.ChatID = trimmed
		}
		if conversation.SessionGroupID == "" {
			conversation.SessionGroupID = conversation.ChatID
		}
		ok = true
	}
	if ok && boundary.Running {
		conversation.Running = true
		conversation.ActiveTurnStartSeq = boundary.StartSeq
		conversation.ActiveTurnLastSeq = boundary.LastSeq
		if conversation.LoadedThroughSeq < boundary.LastSeq {
			conversation.LoadedThroughSeq = boundary.LastSeq
		}
	}
	return ChatHistoryConversationView{Conversation: conversation, Found: ok}, nil
}

func (s *Server) archiveAllChatHistoryView(workspaceRoot string) (chatHistoryMutationResponse, error) {
	archived, err := s.archiveProjectChatHistory(workspaceRoot)
	if err != nil {
		return chatHistoryMutationResponse{}, err
	}
	s.invalidateChatSummaryCache(workspaceRoot, "")
	return chatHistoryMutationResponse{Archived: archived, Removed: archived}, nil
}

func (s *Server) archiveChatHistoryView(ctx context.Context, chatID string, workspaceRoot string) (chatHistoryMutationResponse, bool, error) {
	handle, ok, err := s.resolveChatHistoryHandle(ctx, chatID, workspaceRoot)
	if err != nil || !ok {
		return chatHistoryMutationResponse{}, ok, err
	}
	repo, err := s.chatHistoryRepository(ctx, workspaceRoot)
	if err != nil {
		return chatHistoryMutationResponse{}, false, err
	}
	if err := repo.Archive(ctx, handle); err != nil {
		return chatHistoryMutationResponse{}, false, err
	}
	s.invalidateChatSummaryCache(workspaceRoot, handle.ID)
	return chatHistoryMutationResponse{Archived: 1, Removed: 1}, true, nil
}

func (s *Server) brainConfigView() BrainConfigView {
	return s.brainConfigViewFromSettingsResponse(s.settingsResponse())
}

func (s *Server) brainConfigViewFromSettingsResponse(resp settingsResponse) BrainConfigView {
	providers := s.providersResponse()
	return BrainConfigView{
		Response:  resp,
		Providers: providers.Providers,
	}
}

func (s *Server) updateBrainConfigView(settings config.WorkspaceSettingsBody, scope string) (BrainConfigView, error) {
	activeRuntimeUpdate := activeRuntimeSettingsPresent(settings.ActiveRuntime)
	if _, err := config.ValidateWorkspaceSettingsPatch(config.WorkspaceSettingsPatch{Settings: settings}); err != nil {
		return BrainConfigView{}, err
	}
	settings, llmSettingsSaved, err := s.settingsWithLLMConfigInUserSettings(settings)
	if err != nil {
		return BrainConfigView{}, err
	}
	targetWorkspace, err := s.settingsWorkspaceForScope(scope)
	if err != nil {
		return BrainConfigView{}, err
	}
	view, err := config.SaveWorkspaceSettingsPatch(targetWorkspace, config.WorkspaceSettingsPatch{Settings: settings})
	if err != nil {
		return BrainConfigView{}, err
	}
	if llmSettingsSaved {
		if userView, loadErr := s.loadUserSettingsView(); loadErr == nil {
			view = userView
		}
	}
	if activeRuntimeUpdate {
		s.applyActiveRuntimeSettings(view)
	}
	return s.brainConfigViewFromSettingsResponse(s.settingsResponseFromWorkspaceView(view)), nil
}

func settingsResponseJSON(resp settingsResponse) string {
	data, err := json.Marshal(resp)
	if err != nil {
		return "{}"
	}
	return string(data)
}
