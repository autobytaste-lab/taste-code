// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Server.routes implements the routes operation for the Server receiver.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	s.registerCoreRoutes(mux)
	s.registerOpenClawRoutes(mux)
	s.registerAuthRoutes(mux)
	s.registerLicenseRoutes(mux)
	s.registerSettingsRoutes(mux)
	s.registerTailnetRoutes(mux)
	s.registerWorkspaceRoutes(mux)
	s.registerProviderRoutes(mux)
	s.registerFileRoutes(mux)
	s.registerSkillRoutes(mux)
	s.registerPluginRoutes(mux)
	s.registerServerManagerRoutes(mux)
	s.registerMCPRoutes(mux)
	s.registerChatHistoryRoutes(mux)
	s.registerGitRoutes(mux)
	s.registerRuntimeRoutes(mux)
	s.registerTurnStreamRoutes(mux)
	s.registerVLLMMonitorRoutes(mux)
	s.registerTerminalRoutes(mux)
	s.registerAdminRoutes(mux)
	return s.withFlutterWebFallback(mux)
}

// withFlutterWebFallback wraps the API mux and serves the Flutter web build
// output as static files for any non-API request (SPA fallback to index.html).
// If the build directory is not configured or does not exist, the fallback
// returns a simple informational 200 response.
func (s *Server) withFlutterWebFallback(apiMux *http.ServeMux) http.Handler {
	buildDir := strings.TrimSpace(s.cfg.FlutterWebBuildDir)
	fsys := loadFlutterWebBuildDir(buildDir)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Let all /api/ and known non-API paths (e.g. /callback) through to the mux.
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/callback") {
			apiMux.ServeHTTP(w, r)
			return
		}
		// If the Flutter web build is available, serve it.
		if fsys != nil {
			serveFlutterWebBuild(w, r, fsys)
			return
		}
		// Nothing to serve — let the API mux handle it (returns 404 for unmatched routes).
		apiMux.ServeHTTP(w, r)
	})
}

// loadFlutterWebBuildDir returns a filesystem rooted at buildDir if it contains index.html.
func loadFlutterWebBuildDir(buildDir string) fs.FS {
	if buildDir == "" {
		return nil
	}
	info, err := os.Stat(filepath.Join(buildDir, "index.html"))
	if err != nil || info.IsDir() {
		return nil
	}
	return os.DirFS(buildDir)
}

// serveFlutterWebBuild serves static files from the Flutter web build directory.
// It serves index.html as the SPA fallback for paths that don't match a file.
func serveFlutterWebBuild(w http.ResponseWriter, r *http.Request, fsys fs.FS) {
	// Clean the path and default to index.html for root.
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	// Try to open the requested path.
	f, err := fsys.Open(path)
	if err != nil {
		// SPA fallback: serve index.html for client-side routing.
		f, err = fsys.Open("index.html")
		if err != nil {
			http.Error(w, "Flutter web app not available", http.StatusServiceUnavailable)
			return
		}
		path = "index.html"
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		http.Error(w, "Flutter web app not available", http.StatusServiceUnavailable)
		return
	}
	// Read file content into memory so we can serve it with io.ReadSeeker support.
	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "Flutter web app not available", http.StatusServiceUnavailable)
		return
	}
	// Detect content type from the original extension to ensure correct MIME types.
	contentType := detectMimeType(path)
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	http.ServeContent(w, r, path, stat.ModTime(), bytes.NewReader(data))
}

// detectMimeType returns a MIME type for common Flutter web build file extensions.
func detectMimeType(path string) string {
	switch {
	case strings.HasSuffix(path, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(path, ".js"):
		return "application/javascript"
	case strings.HasSuffix(path, ".wasm"):
		return "application/wasm"
	case strings.HasSuffix(path, ".json"):
		return "application/json"
	case strings.HasSuffix(path, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(path, ".png"):
		return "image/png"
	case strings.HasSuffix(path, ".jpg"), strings.HasSuffix(path, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(path, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(path, ".ico"):
		return "image/x-icon"
	case strings.HasSuffix(path, ".map"):
		return "application/json"
	case strings.HasSuffix(path, ".dart"):
		return "text/plain; charset=utf-8"
	default:
		return ""
	}
}

// Server.registerOpenClawRoutes implements OpenClaw control/discovery routes.
func (s *Server) registerOpenClawRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/openclaw/manifest", s.handleOpenClawManifest)
	mux.HandleFunc("/api/openclaw/control", s.handleOpenClawControl)
}

// Server.registerCoreRoutes implements the register core routes operation for the Server receiver.
func (s *Server) registerCoreRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/api/gateway/status", s.handleGatewayStatus)
	mux.HandleFunc("/api/gateway/projects/", s.handleGatewayProjectAction)
	mux.HandleFunc("/api/session", s.handleSession)
	mux.HandleFunc("/api/pairing", s.handlePairing)
	mux.HandleFunc("/api/pairing/verify", s.handlePairingVerify)
	mux.HandleFunc("/api/mobile/push/register", s.handlePushRegister)
	mux.HandleFunc("/api/mobile/push/status", s.handlePushStatus)
	mux.HandleFunc("/api/attachments/upload", s.handleAttachmentUpload)
	mux.HandleFunc("/api/voice/upload", s.handleVoiceUpload)
	mux.HandleFunc("/api/transcriber/", s.handleVietnameseTranscriberProxy)
	mux.HandleFunc("/api/trellis/", s.handleTrellisProxy)
	mux.HandleFunc("/api/audio-inference/status", s.handleAudioInferenceStatus)
	mux.HandleFunc("/api/audio-inference/start", s.handleAudioInferenceStart)
	mux.HandleFunc("/api/audio-inference/stop", s.handleAudioInferenceStop)
	mux.HandleFunc("/api/audio-inference/speak", s.handleAudioInferenceSpeak)
}

// Server.registerAuthRoutes implements the register auth routes operation for the Server receiver.
func (s *Server) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/auth/providers", s.handleAuthProviders)
	mux.HandleFunc("/api/auth/me", s.handleAuthMe)
	mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("/api/auth/tailscale/login", s.handleTailscaleLogin)
	mux.HandleFunc("/api/auth/google/exchange", s.handleGoogleExchange)
	mux.HandleFunc("/api/auth/clerk/exchange", s.handleClerkExchange)
	mux.HandleFunc("/api/auth/dev/login", s.handleDevLogin)
	mux.HandleFunc("/api/auth/admin/login", s.handleAdminLogin)
}

// Server.registerSettingsRoutes implements the register settings routes operation for the
// Server receiver.
func (s *Server) registerSettingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/settings/validate", s.handleSettingsValidate)
	mux.HandleFunc("/api/settings/reset", s.handleSettingsReset)
	mux.HandleFunc("/api/session-persistence", s.handleSessionPersistence)
}

// Server.registerTailnetRoutes implements the register tailnet routes operation for the Server
// receiver.
func (s *Server) registerTailnetRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/tailscale/status", s.handleTailnetStatus)
	mux.HandleFunc("/api/tailscale/devices", s.handleTailnetDevices)
	mux.HandleFunc("/api/tailscale/devices/", s.handleTailnetDevice)
	mux.HandleFunc("/api/tailscale/users", s.handleTailnetUsers)
	mux.HandleFunc("/api/tailscale/users/", s.handleTailnetUser)
	mux.HandleFunc("/api/tailscale/keys", s.handleTailnetKeys)
	mux.HandleFunc("/api/tailscale/keys/", s.handleTailnetKey)
	mux.HandleFunc("/api/tailscale/policy", s.handleTailnetPolicy)
	mux.HandleFunc("/api/tailscale/policy/preview", s.handleTailnetPolicyPreview)
	mux.HandleFunc("/api/tailscale/settings", s.handleTailnetSettings)
}

// Server.registerWorkspaceRoutes implements the register workspace routes operation for the
// Server receiver.
func (s *Server) registerWorkspaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/workspaces", s.handleWorkspaces)
}

// Server.registerProviderRoutes implements the register provider routes operation for the
// Server receiver.
func (s *Server) registerProviderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/providers/model-profiles", s.handleProviderModelProfiles)
	mux.HandleFunc("/api/providers/model-profiles/", s.handleProviderModelProfile)
	mux.HandleFunc("/api/providers", s.handleProviders)
	mux.HandleFunc("/api/providers/models", s.handleProviderModels)
	mux.HandleFunc("/api/providers/switch", s.handleProviderSwitch)
	mux.HandleFunc("/api/providers/openai-gpt/oauth/login", s.handleCodexOAuthLogin)
	mux.HandleFunc("/api/providers/codex/oauth/login", s.handleCodexOAuthLogin)
}

// Server.registerFileRoutes implements the register file routes operation for the Server receiver.
func (s *Server) registerFileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/files", s.handleFiles)
	mux.HandleFunc("/api/file/bytes", s.handleFileBytes)
	mux.HandleFunc("/api/file", s.handleFileContent)
	mux.HandleFunc("/api/file/open", s.handleFileOpen)
	mux.HandleFunc("/api/file/serve", s.handleFileServe)
	mux.HandleFunc("/api/image", s.handleImageAsset)
	mux.HandleFunc("/api/todos", s.handleTodos)
}

// Server.registerSkillRoutes implements the register skill routes operation for the Server receiver.
func (s *Server) registerSkillRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/skills", s.handleSkills)
	mux.HandleFunc("/api/skills/doctor", s.handleSkillsDoctor)
	mux.HandleFunc("/api/skills/marketplace/catalog", s.handleSkillsMarketplaceCatalog)
	mux.HandleFunc("/api/skills/marketplace/install", s.handleSkillsMarketplaceInstall)
	mux.HandleFunc("/api/skills/", s.handleSkillAction)
}

// Server.registerPluginRoutes implements the register plugin routes operation for the Server receiver.
func (s *Server) registerPluginRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/plugins", s.handlePlugins)
	mux.HandleFunc("/api/plugins/mcp-guide", s.handlePluginMCPGuide)
	mux.HandleFunc("/api/plugins/", s.handlePluginAction)
}

// Server.registerServerManagerRoutes implements server manager marketplace routes.
func (s *Server) registerServerManagerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/server-manager/marketplaces", s.handleServerManagerMarketplaces)
}

// Server.registerMCPRoutes implements the register mcp routes operation for the Server receiver.
func (s *Server) registerMCPRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/callback", s.handleMcpOAuthCallback)
	mux.HandleFunc("/api/oauth/tiktok/callback/pending", s.handleTikTokMCPOAuthCallbackPending)
	mux.HandleFunc("/api/oauth/tiktok/callback", s.handleTikTokMCPOAuthCallback)
	mux.HandleFunc("/api/mcp/doctor", s.handleMCPDoctor)
	mux.HandleFunc("/api/mcp/providers/catalog", s.handleMCPProviderCatalog)
	mux.HandleFunc("/api/mcp/providers/install-template", s.handleMCPProviderInstallTemplate)
	mux.HandleFunc("/api/mcp/providers/install-custom", s.handleMCPProviderInstallCustom)
	mux.HandleFunc("/api/mcp/providers/install-deeplink", s.handleMCPProviderInstallDeepLink)
	mux.HandleFunc("/api/mcp/providers", s.handleMCPProviders)
	mux.HandleFunc("/api/mcp/providers/", s.handleMCPProviderAction)
}

// Server.registerChatHistoryRoutes implements the register chat history routes operation for
// the Server receiver.
func (s *Server) registerChatHistoryRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/chat-history", s.handleChatHistory)
	mux.HandleFunc("/api/chat-history/", s.handleChatHistoryItem)
	mux.HandleFunc("/api/chat-state/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/activity") {
			s.handleChatActivityPage(w, r)
			return
		}
		s.handleChatDisplayState(w, r)
	})
	mux.HandleFunc("/api/sessions", s.handleSessions)
}

// Server.registerGitRoutes implements the register git routes operation for the Server receiver.
func (s *Server) registerGitRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/diff", s.handleDiff)
	mux.HandleFunc("/api/git/status", s.handleGitStatus)
	mux.HandleFunc("/api/git/checkout", s.handleGitCheckout)
	mux.HandleFunc("/api/git/action", s.handleGitAction)
	mux.HandleFunc("/api/git/apply-patch", s.handleGitApplyPatch)
	mux.HandleFunc("/api/git/comments", s.handleGitComments)
}

// Server.registerRuntimeRoutes implements the register runtime routes operation for the Server
// receiver.
func (s *Server) registerRuntimeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/logs", s.handleLogs)
	mux.HandleFunc("/api/onboarding/status", s.handleOnboardingStatus)
	mux.HandleFunc("/api/ui/errors", s.handleUIErrors)
	mux.HandleFunc("/api/turn", s.handleTurn)
	mux.HandleFunc("/api/turn/stop", s.handleTurnStop)
	mux.HandleFunc("/api/voice/transcribe", s.handleVoiceTranscribe)
	mux.HandleFunc("/api/inference/audio/status", s.handleAudioInferenceStatus)
	mux.HandleFunc("/api/inference/audio/start", s.handleAudioInferenceStart)
	mux.HandleFunc("/api/inference/audio/stop", s.handleAudioInferenceStop)
	mux.HandleFunc("/api/inference/audio/speak", s.handleAudioInferenceSpeak)
	mux.HandleFunc("/api/workforce", s.handleWorkforce)
	mux.HandleFunc("/api/workforce/snapshot", s.handleWorkforceSnapshot)
	mux.HandleFunc("/api/workforce/events", s.handleWorkforceEvents)
	mux.HandleFunc("/api/workforce/team/stop", s.handleWorkforceTeamStop)
	mux.HandleFunc("/api/workforce/ledger/prune", s.handleWorkforceLedgerPrune)
	mux.HandleFunc("/api/ask/", s.handleAsk)
}

// Server.registerTerminalRoutes implements the register terminal routes operation for the
// Server receiver.
func (s *Server) registerTerminalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/terminals", s.handleTerminals)
	mux.HandleFunc("/api/terminals/", s.handleTerminalAction)
}

// Server.registerAdminRoutes implements the register admin routes operation for the Server receiver.
func (s *Server) registerAdminRoutes(mux *http.ServeMux) {
	if strings.TrimSpace(s.cfg.RuntimePprofToken) == "" {
		return
	}
	mux.HandleFunc("/admin/runtime/debug/pprof", s.handleRuntimePprof)
	mux.HandleFunc("/admin/runtime/debug/pprof/", s.handleRuntimePprof)
}

// Server.registerTurnStreamRoutes registers durable turn-stream view and replay APIs.
func (s *Server) registerTurnStreamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/turn/views/assistant", s.handleTurnAssistantView)
	mux.HandleFunc("/api/turn/views/state", s.handleTurnStateView)
	mux.HandleFunc("/api/turn/raw-events", s.handleTurnRawEvents)
}
