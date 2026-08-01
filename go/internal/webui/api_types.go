// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
	pluginpkg "github.com/autobytaste-lab/tastecode-go/internal/plugin"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

type sessionResponse struct {
	Model           string                             `json:"model"`
	Provider        string                             `json:"provider"`
	ProviderHealth  string                             `json:"providerHealth,omitempty"`
	ProviderError   string                             `json:"providerError,omitempty"`
	SessionID       string                             `json:"sessionId"`
	SessionBackend  string                             `json:"sessionBackend,omitempty"`
	SessionURI      string                             `json:"sessionUri,omitempty"`
	AutosavePath    string                             `json:"autosavePath,omitempty"`
	PermissionMode  string                             `json:"permissionMode,omitempty"`
	Theme           string                             `json:"theme,omitempty"`
	CWD             string                             `json:"cwd,omitempty"`
	BaseCommit      string                             `json:"baseCommit,omitempty"`
	ReasoningEffort string                             `json:"reasoningEffort,omitempty"`
	BroadCWDAllowed bool                               `json:"broadCwdAllowed,omitempty"`
	ContextUsed     uint32                             `json:"contextUsed"`
	ContextMax      uint32                             `json:"contextMax"`
	AutoByTaste     runtimepkg.AutoByTastePublicStatus `json:"AutoByTaste"`
}

type healthResponse struct {
	OK             bool   `json:"ok"`
	Status         string `json:"status"`
	RuntimeReady   bool   `json:"runtimeReady"`
	DesktopBundled bool   `json:"desktopBundled,omitempty"`
	SessionID      string `json:"sessionId,omitempty"`
	Provider       string `json:"provider,omitempty"`
	ProviderHealth string `json:"providerHealth,omitempty"`
	ProviderError  string `json:"providerError,omitempty"`
	CWD            string `json:"cwd,omitempty"`
	Timestamp      string `json:"timestamp"`
}

type gatewayStatusResponse struct {
	OK                  bool     `json:"ok"`
	Status              string   `json:"status"`
	RuntimeReady        bool     `json:"runtimeReady"`
	SessionID           string   `json:"sessionId,omitempty"`
	BaseURL             string   `json:"baseUrl"`
	PublicURL           string   `json:"publicUrl,omitempty"`
	LANURLs             []string `json:"lanUrls"`
	PairingAvailable    bool     `json:"pairingAvailable"`
	PairingCodeExpires  string   `json:"pairingCodeExpires,omitempty"`
	PairingAuthRequired bool     `json:"pairingAuthRequired"`
	CloudflareRequest   bool     `json:"cloudflareRequest"`
	TunnelConfigured    bool     `json:"tunnelConfigured"`
	TunnelHint          string   `json:"tunnelHint,omitempty"`
	PermissionMode      string   `json:"permissionMode,omitempty"`
	CWD                 string   `json:"cwd,omitempty"`
	Message             string   `json:"message"`
}

type pairingResponse struct {
	Code      string   `json:"code"`
	Token     string   `json:"token,omitempty"`
	ExpiresAt string   `json:"expiresAt"`
	BaseURL   string   `json:"baseUrl"`
	PublicURL string   `json:"publicUrl,omitempty"`
	LANURLs   []string `json:"lanUrls"`
	Message   string   `json:"message"`
}

type pairingVerifyRequest struct {
	Code string `json:"code"`
}

type turnRequest struct {
	Input                     string             `json:"input"`
	ChatID                    string             `json:"chatId,omitempty"`
	WorkspaceRoot             string             `json:"workspaceRoot,omitempty"`
	ModelRoute                ChatModelRoute     `json:"modelRoute,omitempty"`
	Attachments               []ChatAttachment   `json:"attachments,omitempty"`
	TurnEconomyMode           string             `json:"turnEconomyMode,omitempty"`
	TurnMode                  string             `json:"turnMode,omitempty"`
	SteerPrompt               string             `json:"steerPrompt,omitempty"`
	ThinkingMode              string             `json:"thinkingMode,omitempty"`
	InferenceParameters       map[string]float64 `json:"inferenceParameters,omitempty"`
	DangerouslyDisableSandbox bool               `json:"dangerouslyDisableSandbox,omitempty"`
	Resume                    bool               `json:"resume,omitempty"`
	AfterSeq                  int64              `json:"afterSeq,omitempty"`
}

type ChatAttachment struct {
	Type        string `json:"type,omitempty"`
	Path        string `json:"path,omitempty"`
	Name        string `json:"name,omitempty"`
	IsImage     bool   `json:"isImage,omitempty"`
	Temporary   bool   `json:"temporary,omitempty"`
	ID          string `json:"id,omitempty"`
	Version     string `json:"version,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Enabled     bool   `json:"enabled,omitempty"`
}

type turnStopRequest struct {
	ChatID        string `json:"chatId,omitempty"`
	WorkspaceRoot string `json:"workspaceRoot,omitempty"`
}

type workforceTeamStopRequest struct {
	TeamID           string `json:"team_id,omitempty"`
	TeamId           string `json:"teamId,omitempty"`
	DeleteAgentFiles bool   `json:"delete_agent_files,omitempty"`
}

type uiErrorRequest struct {
	Kind      string `json:"kind,omitempty"`
	Message   string `json:"message"`
	Stack     string `json:"stack,omitempty"`
	Library   string `json:"library,omitempty"`
	Context   string `json:"context,omitempty"`
	ChatID    string `json:"chatId,omitempty"`
	Route     string `json:"route,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
	Timestamp string `json:"timestamp,omitempty"`
}

type askRequest struct {
	Answer string `json:"answer"`
}

type workspacesResponse struct {
	Workspace  WorkspaceEntry   `json:"workspace,omitempty"`
	Workspaces []WorkspaceEntry `json:"workspaces"`
}

type workspaceRequest struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type settingsResponse struct {
	WebUI               config.WebUIConfig               `json:"webUI"`
	PermissionMode      string                           `json:"permissionMode"`
	SettingsPath        string                           `json:"settingsPath,omitempty"`
	RawJSON             string                           `json:"rawJson,omitempty"`
	ProjectSettingsPath string                           `json:"projectSettingsPath,omitempty"`
	ProjectRawJSON      string                           `json:"projectRawJson,omitempty"`
	UserSettingsPath    string                           `json:"userSettingsPath,omitempty"`
	UserRawJSON         string                           `json:"userRawJson,omitempty"`
	ValidationErrors    []config.SettingsValidationError `json:"validationErrors,omitempty"`
	Settings            config.WorkspaceSettingsBody     `json:"settings"`
	Secrets             map[string]config.SecretState    `json:"secrets"`
	RestartRequired     bool                             `json:"restartRequired"`
	Warnings            []string                         `json:"warnings,omitempty"`
	SchemaVersion       int                              `json:"schemaVersion"`
	ParseError          string                           `json:"parseError,omitempty"`
}

type settingsRequest struct {
	WebUI          *config.WebUIConfig           `json:"webUI,omitempty"`
	PermissionMode *string                       `json:"permissionMode,omitempty"`
	RawJSON        *string                       `json:"rawJson,omitempty"`
	Settings       *config.WorkspaceSettingsBody `json:"settings,omitempty"`
	SettingsScope  string                        `json:"settingsScope,omitempty"`
}

type settingsValidationResponse struct {
	OK     bool                             `json:"ok"`
	Errors []config.SettingsValidationError `json:"errors"`
}

type sessionPersistenceStatusResponse struct {
	Backend            string `json:"backend"`
	WorkspaceRoot      string `json:"workspaceRoot"`
	SQLitePath         string `json:"sqlitePath"`
	BadgerPath         string `json:"badgerPath,omitempty"`
	PostgresDsnEnv     string `json:"postgresDsnEnv"`
	PostgresConfigured bool   `json:"postgresConfigured"`
	ActiveSessions     int    `json:"activeSessions"`
	JSONLSessions      int    `json:"jsonlSessions"`
	SQLiteSessions     int    `json:"sqliteSessions"`
	BadgerSessions     int    `json:"badgerSessions,omitempty"`
	ActiveError        string `json:"activeError,omitempty"`
	JSONLError         string `json:"jsonlError,omitempty"`
	SQLiteError        string `json:"sqliteError,omitempty"`
	BadgerError        string `json:"badgerError,omitempty"`
}

type sessionPersistenceActionRequest struct {
	Action     string `json:"action"`
	SQLitePath string `json:"sqlitePath,omitempty"`
}

type sessionPersistenceActionResponse struct {
	Kind          string                           `json:"kind"`
	Action        string                           `json:"action"`
	WorkspaceRoot string                           `json:"workspaceRoot"`
	From          string                           `json:"from"`
	To            string                           `json:"to"`
	SQLitePath    string                           `json:"sqlitePath,omitempty"`
	Imported      int                              `json:"imported"`
	Skipped       int                              `json:"skipped"`
	Sources       int                              `json:"sources,omitempty"`
	Status        sessionPersistenceStatusResponse `json:"status"`
}

// ProviderChoice describes one selectable LLM provider profile for web clients.
type ProviderChoice struct {
	ID                  string                `json:"id"`
	Label               string                `json:"label"`
	Type                string                `json:"type,omitempty"`
	Provider            string                `json:"provider,omitempty"`
	Model               string                `json:"model,omitempty"`
	BaseURL             string                `json:"baseUrl,omitempty"`
	OpenAIAPI           string                `json:"openAIAPI,omitempty"`
	ToolCallParser      string                `json:"toolCallParser,omitempty"`
	Auth                string                `json:"auth,omitempty"`
	Local               bool                  `json:"local,omitempty"`
	ConversationDisplay string                `json:"conversationDisplay,omitempty"`
	Enabled             bool                  `json:"enabled"`
	Available           bool                  `json:"available"`
	Active              bool                  `json:"active"`
	Detail              string                `json:"detail,omitempty"`
	Usage               *ProviderUsageSummary `json:"usage,omitempty"`
}

// ProviderUsageSummary is the aggregated LLM token usage for one provider,
// sourced from the monitor store. All token counts are cumulative across the
// recorded session history; CostMicros is an estimated USD value (micros).
type ProviderUsageSummary struct {
	Provider     string `json:"provider"`
	InputTokens  uint64 `json:"inputTokens"`
	OutputTokens uint64 `json:"outputTokens"`
	TotalTokens  uint64 `json:"totalTokens"`
	Requests     uint64 `json:"requests"`
	CostMicros   int64  `json:"costMicros"`
	Models       uint64 `json:"models"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
}

// ProviderSwitchRequest asks the runtime to switch the active LLM provider.
type ProviderSwitchRequest struct {
	ID       string                         `json:"id"`
	Model    string                         `json:"model,omitempty"`
	BaseURL  string                         `json:"baseUrl,omitempty"`
	Endpoint *config.ProviderEndpointConfig `json:"-"`
}

// ProviderSwitchResult reports the active LLM provider after a switch.
type ProviderSwitchResult struct {
	ID                  string `json:"id"`
	Label               string `json:"label,omitempty"`
	Type                string `json:"type,omitempty"`
	Provider            string `json:"provider,omitempty"`
	Model               string `json:"model,omitempty"`
	BaseURL             string `json:"baseUrl,omitempty"`
	OpenAIAPI           string `json:"openAIAPI,omitempty"`
	ToolCallParser      string `json:"toolCallParser,omitempty"`
	Auth                string `json:"auth,omitempty"`
	Local               bool   `json:"local,omitempty"`
	ConversationDisplay string `json:"conversationDisplay,omitempty"`
	SettingsPath        string `json:"settingsPath,omitempty"`
	ContextMax          uint32 `json:"contextMax,omitempty"`
}

type ProviderAuthResult struct {
	Provider  string    `json:"provider"`
	Status    string    `json:"status"`
	Path      string    `json:"path,omitempty"`
	AccountID string    `json:"accountId,omitempty"`
	ExpiresAt time.Time `json:"expiresAt,omitempty"`
}

type providersResponse struct {
	Providers []ProviderChoice     `json:"providers"`
	Active    ProviderSwitchResult `json:"active"`
}

type providerModelsResponse struct {
	Models []string `json:"models"`
	Error  string   `json:"error,omitempty"`
}

type providerModelsRequest struct {
	ID             string `json:"id,omitempty"`
	Type           string `json:"type,omitempty"`
	BaseURL        string `json:"baseUrl,omitempty"`
	Auth           string `json:"auth,omitempty"`
	APIKey         string `json:"apiKey,omitempty"`
	OpenAIAPI      string `json:"openAIAPI,omitempty"`
	OAuthProvider  string `json:"oauthProvider,omitempty"`
	OAuthTokenEnv  string `json:"oauthTokenEnv,omitempty"`
	OAuthTokenPath string `json:"oauthTokenPath,omitempty"`
	Model          string `json:"model,omitempty"`
}

type providerModelProfileDTO struct {
	ID                   string   `json:"id"`
	Provider             string   `json:"provider"`
	Model                string   `json:"model"`
	Capabilities         []string `json:"capabilities,omitempty"`
	Responsibilities     []string `json:"responsibilities,omitempty"`
	Quality              int      `json:"quality,omitempty"`
	Speed                int      `json:"speed,omitempty"`
	Cost                 int      `json:"cost,omitempty"`
	ContextWindow        uint32   `json:"contextWindow,omitempty"`
	CompactContextWindow uint32   `json:"compactContextWindow,omitempty"`
	MaxOutputTokens      uint32   `json:"maxOutputTokens,omitempty"`
	Enabled              *bool    `json:"enabled,omitempty"`
}

type providerModelProfilesResponse struct {
	Models []providerModelProfileDTO `json:"models"`
}

type fileTreeResponse struct {
	CWD  string       `json:"cwd"`
	Root fileEntryDTO `json:"root"`
}

type fileContentResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type fileOpenRequest struct {
	Path          string `json:"path"`
	App           string `json:"app,omitempty"`
	WorkspaceRoot string `json:"workspaceRoot,omitempty"`
}

type fileOpenResponse struct {
	OK      bool   `json:"ok"`
	Path    string `json:"path"`
	App     string `json:"app,omitempty"`
	Message string `json:"message"`
}

type todosResponse struct {
	Todos   []todoDTO `json:"todos"`
	Source  string    `json:"source,omitempty"`
	Updated string    `json:"updated,omitempty"`
	Error   string    `json:"error,omitempty"`
}

type todoDTO struct {
	Content    string `json:"content"`
	ActiveForm string `json:"activeForm,omitempty"`
	Status     string `json:"status,omitempty"`
}

type pluginsResponse struct {
	Plugins  []pluginDTO  `json:"plugins"`
	Failures []failureDTO `json:"failures,omitempty"`
}

type pluginDTO struct {
	ID          string                      `json:"id"`
	Name        string                      `json:"name"`
	Version     string                      `json:"version,omitempty"`
	Description string                      `json:"description,omitempty"`
	Kind        string                      `json:"kind,omitempty"`
	Enabled     bool                        `json:"enabled"`
	State       string                      `json:"state,omitempty"`
	LastError   string                      `json:"lastError,omitempty"`
	ToolCount   int                         `json:"toolCount,omitempty"`
	Root        string                      `json:"root,omitempty"`
	UI          *pluginpkg.PluginUIManifest `json:"ui,omitempty"`
	MCP         pluginMCPSummaryDTO         `json:"mcp"`
	MCPClient   pluginMCPClientDTO          `json:"mcpClient,omitempty"`
	Service     *bundledServiceStatus       `json:"service,omitempty"`
}

type pluginMCPClientDTO struct {
	ClientKind              string `json:"clientKind,omitempty"`
	SourceURL               string `json:"sourceUrl,omitempty"`
	Intent                  string `json:"intent,omitempty"`
	ServerKey               string `json:"serverKey,omitempty"`
	TransportSummary        string `json:"transportSummary,omitempty"`
	AuthStatus              string `json:"authStatus,omitempty"`
	Status                  string `json:"status,omitempty"`
	LastTestResult          string `json:"lastTestResult,omitempty"`
	DiscoveredToolCount     int    `json:"discoveredToolCount,omitempty"`
	DiscoveredResourceCount int    `json:"discoveredResourceCount,omitempty"`
}

type pluginMCPSummaryDTO struct {
	DeclaredCount int                  `json:"declaredCount"`
	ReadyCount    int                  `json:"readyCount"`
	BlockedCount  int                  `json:"blockedCount"`
	FailedCount   int                  `json:"failedCount"`
	ToolCount     int                  `json:"toolCount,omitempty"`
	ToolNames     []string             `json:"toolNames,omitempty"`
	Tools         []pluginMCPToolDTO   `json:"tools,omitempty"`
	Servers       []pluginMCPServerDTO `json:"servers,omitempty"`
}

type pluginMCPToolDTO struct {
	Name        string `json:"name"`
	ServerName  string `json:"serverName,omitempty"`
	Description string `json:"description,omitempty"`
}

type pluginMCPStatusResponse struct {
	PluginID string               `json:"pluginId"`
	Servers  []pluginMCPServerDTO `json:"servers"`
	Summary  pluginMCPSummaryDTO  `json:"summary"`
}

type mcpProviderDetailResponse struct {
	Provider mcpproviderpkg.Provider `json:"provider"`
}

type mcpProviderApprovalRequest struct {
	ApprovalPolicy string `json:"approvalPolicy"`
}

type mcpProviderInstallTemplateRequest struct {
	Template    mcpproviderpkg.MarketplaceTemplate `json:"template"`
	Values      map[string]string                  `json:"values,omitempty"`
	SecretEnv   map[string]string                  `json:"secretEnv,omitempty"`
	Enabled     *bool                              `json:"enabled,omitempty"`
	PreviewOnly bool                               `json:"previewOnly,omitempty"`
}

type mcpProviderInstallTemplateResponse struct {
	ProviderID       string                                `json:"providerId,omitempty"`
	ServerKey        string                                `json:"serverKey,omitempty"`
	DisplayName      string                                `json:"displayName,omitempty"`
	ConfigPreview    string                                `json:"configPreview,omitempty"`
	Parameters       []mcpproviderpkg.MarketplaceParameter `json:"parameters,omitempty"`
	Missing          []mcpproviderpkg.MarketplaceParameter `json:"missing,omitempty"`
	Providers        mcpproviderpkg.Response               `json:"providers,omitempty"`
	Installed        bool                                  `json:"installed,omitempty"`
	ActivationStatus string                                `json:"activationStatus,omitempty"`
	Warning          *APIError                             `json:"warning,omitempty"`
	Error            *APIError                             `json:"error,omitempty"`
	Message          string                                `json:"message,omitempty"`
}

type mcpProviderInstallDeepLinkRequest struct {
	Link string `json:"link"`
}

type mcpProviderInstallCustomRequest struct {
	ServerKey      string            `json:"serverKey"`
	DisplayName    string            `json:"displayName,omitempty"`
	Description    string            `json:"description,omitempty"`
	URL            string            `json:"url"`
	Transport      string            `json:"transport,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	HeadersHelper  string            `json:"headersHelper,omitempty"`
	BearerToken    string            `json:"bearerToken,omitempty"`
	Enabled        *bool             `json:"enabled,omitempty"`
	ApprovalPolicy string            `json:"approvalPolicy,omitempty"`
}

type mcpProviderInstallCustomResponse struct {
	ProviderID       string                  `json:"providerId"`
	ServerKey        string                  `json:"serverKey"`
	DisplayName      string                  `json:"displayName"`
	Providers        mcpproviderpkg.Response `json:"providers"`
	Installed        bool                    `json:"installed"`
	ActivationStatus string                  `json:"activationStatus,omitempty"`
	Warning          *APIError               `json:"warning,omitempty"`
}

type mcpProviderInstallDeepLinkResponse struct {
	Template      mcpproviderpkg.MarketplaceTemplate    `json:"template"`
	ConfigPreview string                                `json:"configPreview,omitempty"`
	Parameters    []mcpproviderpkg.MarketplaceParameter `json:"parameters,omitempty"`
	Missing       []mcpproviderpkg.MarketplaceParameter `json:"missing,omitempty"`
}

type mcpDoctorResponse struct {
	Ready         bool                     `json:"ready"`
	ServerCount   int                      `json:"serverCount"`
	ReadyCount    int                      `json:"readyCount"`
	BlockedCount  int                      `json:"blockedCount"`
	DegradedCount int                      `json:"degradedCount"`
	Servers       []mcpReadinessDiagnostic `json:"servers"`
}

type mcpReadinessDiagnostic struct {
	ServerName    string                   `json:"server"`
	Ready         bool                     `json:"ready"`
	State         string                   `json:"state"`
	Phase         string                   `json:"phase,omitempty"`
	Transport     string                   `json:"transport,omitempty"`
	Auth          mcppkg.MCPAuthDiagnostic `json:"auth"`
	ToolCount     int                      `json:"toolCount"`
	PromptCount   int                      `json:"promptCount,omitempty"`
	ResourceCount int                      `json:"resourceCount"`
	RestartCount  int                      `json:"restartCount,omitempty"`
	LastError     string                   `json:"lastError,omitempty"`
	Reason        string                   `json:"reason,omitempty"`
	Unsupported   bool                     `json:"unsupported,omitempty"`
	PreviousState string                   `json:"previousState,omitempty"`
	PreviousPhase string                   `json:"previousPhase,omitempty"`
	PreviousError string                   `json:"previousError,omitempty"`
	NextAction    *mcpNextAction           `json:"nextAction,omitempty"`
}

type mcpNextAction struct {
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Command string `json:"command,omitempty"`
	EnvVar  string `json:"envVar,omitempty"`
	URL     string `json:"url,omitempty"`
	Message string `json:"message,omitempty"`
}

type pluginMCPServerDTO struct {
	DeclaredName    string                      `json:"declaredName"`
	RuntimeName     string                      `json:"runtimeName"`
	ConnectServer   string                      `json:"connectServer,omitempty"`
	Transport       string                      `json:"transport,omitempty"`
	URL             string                      `json:"url,omitempty"`
	AuthType        string                      `json:"authType,omitempty"`
	AuthSource      string                      `json:"authSource,omitempty"`
	Auth            *mcppkg.MCPAuthDiagnostic   `json:"auth,omitempty"`
	AuthRequired    bool                        `json:"authRequired,omitempty"`
	OAuthStatus     string                      `json:"oauthStatus,omitempty"`
	CanOAuthConnect bool                        `json:"canOAuthConnect,omitempty"`
	State           string                      `json:"state"`
	Phase           string                      `json:"phase,omitempty"`
	ToolCount       int                         `json:"toolCount,omitempty"`
	ResourceCount   int                         `json:"resourceCount,omitempty"`
	MissingSecrets  []pluginMCPMissingSecretDTO `json:"missingSecrets,omitempty"`
	SmokeTests      []pluginMCPSmokeDTO         `json:"smokeTests,omitempty"`
	Toolsets        []pluginMCPToolsetDTO       `json:"toolsets,omitempty"`
	DefaultToolsets []string                    `json:"defaultToolsets,omitempty"`
	ToolsetsSource  string                      `json:"toolsetsSource,omitempty"`
	ToolsetsHeader  string                      `json:"toolsetsHeader,omitempty"`
	ToolsHeader     string                      `json:"toolsHeader,omitempty"`
	ReadOnlyHeader  string                      `json:"readOnlyHeader,omitempty"`
	LockdownHeader  string                      `json:"lockdownHeader,omitempty"`
	InsidersHeader  string                      `json:"insidersHeader,omitempty"`
	Error           string                      `json:"error,omitempty"`
}

type pluginMCPToolsetDTO struct {
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Availability string `json:"availability,omitempty"`
	URL          string `json:"url,omitempty"`
	ReadOnlyURL  string `json:"readOnlyUrl,omitempty"`
	Default      bool   `json:"default,omitempty"`
	Special      bool   `json:"special,omitempty"`
}

type pluginMCPMissingSecretDTO struct {
	Key    string `json:"key"`
	Prompt string `json:"prompt,omitempty"`
	Scope  string `json:"scope"`
}

type pluginMCPSmokeDTO struct {
	Name  string `json:"name"`
	Tool  string `json:"tool"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

type pluginMCPSecretRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type pluginMCPOAuthBeginResponse struct {
	PluginID         string                 `json:"pluginId"`
	Server           string                 `json:"serverName"`
	ConnectServer    string                 `json:"connectServer"`
	Status           string                 `json:"status,omitempty"`
	AuthorizationURL string                 `json:"authorizationUrl,omitempty"`
	RedirectURI      string                 `json:"redirectUri,omitempty"`
	Message          string                 `json:"message,omitempty"`
	Opened           bool                   `json:"opened"`
	Auth             map[string]interface{} `json:"auth,omitempty"`
}

type tiktokMCPOAuthCallbackResponse struct {
	Received bool   `json:"received"`
	Code     string `json:"code,omitempty"`
	State    string `json:"state,omitempty"`
	Error    string `json:"error,omitempty"`
	Message  string `json:"message,omitempty"`
}

type pluginMCPGuideRequest struct {
	Source          string                             `json:"source"`
	ServerName      string                             `json:"serverName,omitempty"`
	RequiredSecrets map[string]string                  `json:"requiredSecrets,omitempty"`
	SmokeTests      []pluginpkg.PluginMcpSmokeTestSpec `json:"smokeTests,omitempty"`
	BundleName      string                             `json:"bundleName,omitempty"`
	Manifest        pluginpkg.PluginManifest           `json:"manifest,omitempty"`
}

type pluginMCPGuideResponse struct {
	PluginID     string                      `json:"pluginId"`
	ManifestPath string                      `json:"manifestPath"`
	SourceKind   string                      `json:"sourceKind"`
	ServerName   string                      `json:"serverName"`
	Setup        pluginMCPGuideSetupMetadata `json:"setup,omitempty"`
	Plugins      pluginsResponse             `json:"plugins"`
}

type failureDTO struct {
	PluginRoot string `json:"pluginRoot,omitempty"`
	Kind       string `json:"kind,omitempty"`
	Source     string `json:"source,omitempty"`
	Error      string `json:"error,omitempty"`
}

type pluginEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

type chatHistoryMutationRequest struct {
	Action string `json:"action"`
}

type chatHistoryCreateRequest struct {
	Action        string         `json:"action,omitempty"`
	WorkspaceRoot string         `json:"workspaceRoot,omitempty"`
	Title         string         `json:"title,omitempty"`
	ModelRoute    ChatModelRoute `json:"modelRoute,omitempty"`
}

type fileEntryDTO struct {
	Name     string         `json:"name"`
	Path     string         `json:"path"`
	IsDir    bool           `json:"isDir"`
	Size     int64          `json:"size,omitempty"`
	Modified string         `json:"modified,omitempty"`
	Children []fileEntryDTO `json:"children,omitempty"`
}

type sessionListResponse struct {
	Sessions []sessionDTO `json:"sessions"`
}

type sessionDTO struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	Backend  string `json:"backend,omitempty"`
	URI      string `json:"uri,omitempty"`
	Status   string `json:"status,omitempty"`
	Active   bool   `json:"active"`
	Size     int64  `json:"size,omitempty"`
	Modified string `json:"modified,omitempty"`
}

type chatHistoryResponse struct {
	History []chatHistoryDTO `json:"history"`
}

type chatHistoryMutationResponse struct {
	Archived int              `json:"archived,omitempty"`
	Removed  int              `json:"removed,omitempty"`
	History  []chatHistoryDTO `json:"history,omitempty"`
}

type chatHistoryDTO struct {
	ChatID         string         `json:"chatId,omitempty"`
	SessionGroupID string         `json:"sessionGroupId,omitempty"`
	Title          string         `json:"title"`
	Preview        string         `json:"preview,omitempty"`
	CreatedAt      string         `json:"createdAt,omitempty"`
	Updated        string         `json:"updated,omitempty"`
	TurnCount      int            `json:"turnCount,omitempty"`
	UserCount      int            `json:"userCount,omitempty"`
	AssistantCount int            `json:"assistantCount,omitempty"`
	MessageCount   int            `json:"messageCount,omitempty"`
	Active         bool           `json:"active,omitempty"`
	Running        bool           `json:"running"`
	Status         string         `json:"status"`
	ModelRoute     ChatModelRoute `json:"modelRoute,omitempty"`
}

type chatConversationResponse struct {
	ChatID             string           `json:"chatId"`
	SessionGroupID     string           `json:"sessionGroupId,omitempty"`
	Title              string           `json:"title"`
	Messages           []chatMessageDTO `json:"messages"`
	ModelRoute         ChatModelRoute   `json:"modelRoute,omitempty"`
	LoadedThrough      string           `json:"loadedThrough,omitempty"`
	LoadedThroughSeq   int64            `json:"loadedThroughSeq,omitempty"`
	Running            bool             `json:"running,omitempty"`
	ActiveTurnStartSeq int64            `json:"activeTurnStartSeq,omitempty"`
	ActiveTurnLastSeq  int64            `json:"activeTurnLastSeq,omitempty"`
	DisplayWindowFrom  int              `json:"displayWindowFrom,omitempty"`
	DisplayWindowTo    int              `json:"displayWindowTo,omitempty"`
	TotalMessages      int              `json:"totalMessages,omitempty"`
	HasMoreBefore      bool             `json:"hasMoreBefore,omitempty"`
	Error              string           `json:"error,omitempty"`
}

type chatActivityPagingDTO struct {
	HasOlderActivity    bool   `json:"hasOlderActivity"`
	OlderActivityCursor string `json:"olderActivityCursor,omitempty"`
	ActivityPageSize    int    `json:"activityPageSize"`
}

type chatActivityPageResponse struct {
	ChatID              string           `json:"chatId"`
	TurnID              uint64           `json:"turnId,omitempty"`
	Items               []chatMessageDTO `json:"items"`
	HasOlderActivity    bool             `json:"hasOlderActivity"`
	OlderActivityCursor string           `json:"olderActivityCursor,omitempty"`
	ActivityPageSize    int              `json:"activityPageSize"`
	Error               string           `json:"error,omitempty"`
}

type chatMessageDTO struct {
	ID                      string                  `json:"id,omitempty"`
	Seq                     int64                   `json:"seq,omitempty"`
	Role                    string                  `json:"role"`
	Text                    string                  `json:"text"`
	Reasoning               string                  `json:"reasoning,omitempty"`
	Elements                []chatMessageElementDTO `json:"elements,omitempty"`
	Tools                   []toolDTO               `json:"tools,omitempty"`
	ConversationDisplayMode string                  `json:"conversationDisplayMode,omitempty"`
	CreatedAt               string                  `json:"createdAt,omitempty"`
	// PromptCreatedAt is the authoritative send time for user messages. Some
	// stores (e.g. Badger KV) write the user-prompt row after the assistant
	// response, so CreatedAt on those rows is a row-write time rather than the
	// actual prompt time. The Flutter UI trusts a user row's timestamp for
	// chronological ordering only when this prompt-specific alias is present.
	PromptCreatedAt         string                  `json:"promptCreatedAt,omitempty"`
	Attachments             []ChatAttachment        `json:"attachments,omitempty"`
}

type chatMessageElementDTO struct {
	Kind      string   `json:"kind"`
	Text      string   `json:"text,omitempty"`
	Tool      *toolDTO `json:"tool,omitempty"`
	CreatedAt string   `json:"createdAt,omitempty"`
}

type diffResponse struct {
	Diff          string `json:"diff"`
	HasChanges    bool   `json:"hasChanges"`
	Truncated     bool   `json:"truncated,omitempty"`
	BaseRef       string `json:"baseRef,omitempty"`
	HeadRef       string `json:"headRef,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
	Warning       string `json:"warning,omitempty"`
	Error         string `json:"error,omitempty"`
}

type gitStatusResponse struct {
	Root           string             `json:"root,omitempty"`
	CurrentBranch  string             `json:"currentBranch,omitempty"`
	Head           string             `json:"head,omitempty"`
	Upstream       string             `json:"upstream,omitempty"`
	Ahead          int                `json:"ahead,omitempty"`
	Behind         int                `json:"behind,omitempty"`
	Dirty          bool               `json:"dirty"`
	ChangedFiles   int                `json:"changedFiles,omitempty"`
	Added          int                `json:"added,omitempty"`
	Removed        int                `json:"removed,omitempty"`
	Branches       []gitBranchDTO     `json:"branches"`
	ReviewComments []gitReviewComment `json:"reviewComments,omitempty"`
	Error          string             `json:"error,omitempty"`
}

type gitBranchDTO struct {
	Name       string `json:"name"`
	Current    bool   `json:"current,omitempty"`
	Remote     bool   `json:"remote,omitempty"`
	Upstream   string `json:"upstream,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Subject    string `json:"subject,omitempty"`
	Ahead      int    `json:"ahead,omitempty"`
	Behind     int    `json:"behind,omitempty"`
	LastCommit string `json:"lastCommit,omitempty"`
}

type gitCheckoutRequest struct {
	Branch string `json:"branch"`
}

type gitActionRequest struct {
	Action  string `json:"action"`
	Message string `json:"message,omitempty"`
	Target  string `json:"target,omitempty"`
	Tag     string `json:"tag,omitempty"`
}

type gitApplyPatchRequest struct {
	Patch   string `json:"patch"`
	Reverse bool   `json:"reverse,omitempty"`
}

type gitActionResponse struct {
	Action  string            `json:"action"`
	Message string            `json:"message,omitempty"`
	Output  string            `json:"output,omitempty"`
	Status  gitStatusResponse `json:"status"`
}

type gitReviewComment struct {
	ID        string `json:"id"`
	File      string `json:"file,omitempty"`
	Line      int    `json:"line,omitempty"`
	Body      string `json:"body"`
	Author    string `json:"author,omitempty"`
	State     string `json:"state,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type gitReviewCommentRequest struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line,omitempty"`
	Body   string `json:"body"`
	Author string `json:"author,omitempty"`
}

type logsResponse struct {
	Sources []logSourceDTO `json:"sources"`
	Lines   []logLineDTO   `json:"lines"`
	Error   string         `json:"error,omitempty"`
	Scope   logScopeDTO    `json:"scope,omitempty"`
}

type logScopeDTO struct {
	ChatID    string `json:"chatId,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Workspace string `json:"workspace,omitempty"`
}

type logSourceDTO struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Size     int64  `json:"size,omitempty"`
	Modified string `json:"modified,omitempty"`
	Error    string `json:"error,omitempty"`
}

type logLineDTO struct {
	Kind      string            `json:"kind"`
	Source    string            `json:"source"`
	Timestamp string            `json:"timestamp,omitempty"`
	Level     string            `json:"level,omitempty"`
	Message   string            `json:"message,omitempty"`
	ChatID    string            `json:"chatId,omitempty"`
	SessionID string            `json:"sessionId,omitempty"`
	Error     string            `json:"error,omitempty"`
	Fields    map[string]string `json:"fields,omitempty"`
	Line      string            `json:"line"`
}

type terminalListResponse struct {
	Terminals []terminalDTO `json:"terminals"`
}

type terminalDTO struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	CWD      string             `json:"cwd"`
	History  []terminalEventDTO `json:"history,omitempty"`
	Running  bool               `json:"running"`
	ExitCode int                `json:"exitCode,omitempty"`
}

type terminalCreateRequest struct {
	Name string `json:"name"`
	CWD  string `json:"cwd"`
}

type terminalRunRequest struct {
	Command string `json:"command"`
}

type terminalEventDTO struct {
	Command    string `json:"command"`
	Output     string `json:"output"`
	ExitCode   int    `json:"exitCode"`
	DurationMS int64  `json:"durationMs"`
	StartedAt  string `json:"startedAt"`
	Error      string `json:"error,omitempty"`
}

type terminalWSMessage struct {
	Type     string `json:"type"`
	Data     string `json:"data,omitempty"`
	Cols     int    `json:"cols,omitempty"`
	Rows     int    `json:"rows,omitempty"`
	ExitCode int    `json:"exitCode,omitempty"`
	Error    string `json:"error,omitempty"`
}

type streamEvent struct {
	Seq                   int64                               `json:"seq,omitempty"`
	Type                  string                              `json:"type"`
	ChatID                string                              `json:"chatId,omitempty"`
	Text                  string                              `json:"text,omitempty"`
	Reasoning             string                              `json:"reasoning,omitempty"`
	Status                string                              `json:"status,omitempty"`
	FinishReason          string                              `json:"finishReason,omitempty"`
	Tool                  *toolDTO                            `json:"tool,omitempty"`
	Ask                   *askDTO                             `json:"ask,omitempty"`
	Context               *contextDTO                         `json:"context,omitempty"`
	TokenSpeed            *tokenSpeedDTO                      `json:"tokenSpeed,omitempty"`
	Compaction            *compactionDTO                      `json:"compaction,omitempty"`
	Workforce             *workforceDTO                       `json:"workforce,omitempty"`
	Provider              *providerDTO                        `json:"provider,omitempty"`
	AutoByTaste           *runtimepkg.AutoByTastePublicStatus `json:"AutoByTaste,omitempty"`
	UIErrors              *uiErrorSummaryDTO                  `json:"uiErrors,omitempty"`
	Result                *submitResultDTO                    `json:"result,omitempty"`
	Error                 string                              `json:"error,omitempty"`
	DurationMS            int64                               `json:"durationMs,omitempty"`
	TurnID                string                              `json:"turnId,omitempty"`
	EventID               string                              `json:"eventId,omitempty"`
	View                  string                              `json:"view,omitempty"`
	ViewVersion           uint64                              `json:"viewVersion,omitempty"`
	AssistantMessageID    string                              `json:"assistantMessageId,omitempty"`
	DerivedThroughEventID string                              `json:"derivedThroughEventId,omitempty"`
}

type toolDTO struct {
	CreatedAt  string   `json:"createdAt,omitempty"`
	ID         string   `json:"id,omitempty"`
	Name       string   `json:"name"`
	Input      string   `json:"input,omitempty"`
	Output     string   `json:"output,omitempty"`
	ImagePaths []string `json:"imagePaths,omitempty"`
	ImageURLs  []string `json:"imageUrls,omitempty"`
	IsError    bool     `json:"isError,omitempty"`
	Running    bool     `json:"running,omitempty"`
}

type askDTO struct {
	ID       string   `json:"id"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
}

type contextDTO struct {
	Used      uint32 `json:"used"`
	Max       uint32 `json:"max"`
	RawUsed   uint32 `json:"rawUsed,omitempty"`
	OverLimit bool   `json:"overLimit,omitempty"`
}

type tokenSpeedDTO struct {
	OutputTokens       uint32  `json:"outputTokens"`
	TokensPerSecond    float64 `json:"tokensPerSecond"`
	PromptProcessingMS int64   `json:"promptProcessingMs"`
	TimeToFirstTokenMS int64   `json:"timeToFirstTokenMs"`
	DecodeMS           int64   `json:"decodeMs"`
}

type compactionDTO struct {
	Reason              string `json:"reason,omitempty"`
	TaskKind            string `json:"taskKind,omitempty"`
	BackupID            string `json:"backupId,omitempty"`
	RemovedMessageCount int    `json:"removedMessageCount,omitempty"`
	BeforeTokens        int    `json:"beforeTokens,omitempty"`
	AfterTokens         int    `json:"afterTokens,omitempty"`
}

type workforceDTO struct {
	Source string                      `json:"source,omitempty"`
	Teams  []tui.BubbleREPLTeamStatus  `json:"teams,omitempty"`
	Agents []tui.BubbleREPLAgentStatus `json:"agents,omitempty"`
}

type workforcePubSub struct {
	mu          sync.Mutex
	provider    func(workspaceRoot string) *tui.BubbleREPLWorkforceEvent
	onCompleted func(workspaceRoot string, team tui.BubbleREPLTeamStatus)
	topics      map[string]*workforceTopic
}

type workforceTopic struct {
	workspaceRoot  string
	subscribers    map[chan streamEvent]struct{}
	cancel         context.CancelFunc
	wake           chan struct{}
	lastKey        string
	completedTeams map[string]string
}

type AutoByTastePubSub struct {
	mu          sync.Mutex
	subscribers map[string]map[chan AutoByTasteProjectEvent]struct{}
}

type AutoByTasteProjectEvent struct {
	Type      string         `json:"type"`
	ProjectID string         `json:"project_id"`
	State     map[string]any `json:"state"`
}

// newAutoByTastePubSub implements the new AutoByTaste pub sub operation.
func newAutoByTastePubSub() *AutoByTastePubSub {
	return &AutoByTastePubSub{
		subscribers: make(map[string]map[chan AutoByTasteProjectEvent]struct{}),
	}
}

// AutoByTastePubSub.Subscribe implements the subscribe operation for the AutoByTastePubSub receiver.
func (h *AutoByTastePubSub) Subscribe(projectID string) (<-chan AutoByTasteProjectEvent, func()) {
	if h == nil {
		ch := make(chan AutoByTasteProjectEvent)
		close(ch)
		return ch, func() {}
	}
	key := strings.TrimSpace(projectID)
	ch := make(chan AutoByTasteProjectEvent, 16)
	h.mu.Lock()
	if h.subscribers[key] == nil {
		h.subscribers[key] = make(map[chan AutoByTasteProjectEvent]struct{})
	}
	h.subscribers[key][ch] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			if subscribers := h.subscribers[key]; subscribers != nil {
				delete(subscribers, ch)
				if len(subscribers) == 0 {
					delete(h.subscribers, key)
				}
			}
			close(ch)
			h.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// AutoByTastePubSub.Publish implements the publish operation for the AutoByTastePubSub receiver.
func (h *AutoByTastePubSub) Publish(projectID string, state map[string]any) {
	if h == nil {
		return
	}
	key := strings.TrimSpace(projectID)
	event := AutoByTasteProjectEvent{
		Type:      "AutoByTaste_state_changed",
		ProjectID: key,
		State:     state,
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subscribers[key] {
		select {
		case ch <- event:
		default:
		}
	}
}

// AutoByTastePubSub.PublishAll implements the publish all operation for the AutoByTastePubSub receiver.
func (h *AutoByTastePubSub) PublishAll(stateForProject func(projectID string) map[string]any) {
	if h == nil || stateForProject == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for projectID, subscribers := range h.subscribers {
		event := AutoByTasteProjectEvent{
			Type:      "AutoByTaste_state_changed",
			ProjectID: projectID,
			State:     stateForProject(projectID),
		}
		for ch := range subscribers {
			select {
			case ch <- event:
			default:
			}
		}
	}
}

// newWorkforcePubSub implements the new workforce pub sub operation.
func newWorkforcePubSub(provider func(workspaceRoot string) *tui.BubbleREPLWorkforceEvent, onCompleted func(workspaceRoot string, team tui.BubbleREPLTeamStatus)) *workforcePubSub {
	return &workforcePubSub{
		provider:    provider,
		onCompleted: onCompleted,
		topics:      make(map[string]*workforceTopic),
	}
}

type providerDTO struct {
	Model          string `json:"model,omitempty"`
	Provider       string `json:"provider,omitempty"`
	ProviderHealth string `json:"providerHealth,omitempty"`
	ProviderError  string `json:"providerError,omitempty"`
	ContextMax     uint32 `json:"contextMax,omitempty"`
}

type uiErrorDTO struct {
	ID        string `json:"id"`
	Kind      string `json:"kind,omitempty"`
	Message   string `json:"message"`
	Stack     string `json:"stack,omitempty"`
	Library   string `json:"library,omitempty"`
	Context   string `json:"context,omitempty"`
	ChatID    string `json:"chatId,omitempty"`
	Route     string `json:"route,omitempty"`
	UserAgent string `json:"userAgent,omitempty"`
	Timestamp string `json:"timestamp"`
}

type uiErrorSummaryDTO struct {
	Count           int          `json:"count"`
	Errors          []uiErrorDTO `json:"errors"`
	Summary         string       `json:"summary"`
	SuggestedPrompt string       `json:"suggestedPrompt"`
}

type uiErrorListResponse struct {
	Errors []uiErrorDTO `json:"errors"`
}

type submitResultDTO struct {
	ChatID      string          `json:"chatId,omitempty"`
	Output      string          `json:"output,omitempty"`
	Tools       []toolDTO       `json:"tools,omitempty"`
	Context     contextDTO      `json:"context"`
	Provider    *providerDTO    `json:"provider,omitempty"`
	TurnSummary *turnSummaryDTO `json:"turnSummary,omitempty"`
}

type turnSummaryDTO struct {
	ChangedFiles []turnChangedFileDTO `json:"changedFiles,omitempty"`
	GitDiff      string               `json:"gitDiff,omitempty"`
	Truncated    bool                 `json:"truncated,omitempty"`
	Error        string               `json:"error,omitempty"`
}

type turnChangedFileDTO struct {
	Path    string `json:"path"`
	Status  string `json:"status,omitempty"`
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
}
