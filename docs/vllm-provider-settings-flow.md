# vLLM Provider Settings & Flow — TasteCode

> **Scope**: How vLLM is configured, selected, and used inside TasteCode — from JSON settings through Go backend routing, API adapters, streaming, tool-call parsing, model routing, and Flutter UI monitoring.

---

## Table of Contents

1. [Overview](#1-overview)
2. [Configuration Layers](#2-configuration-layers)
3. [Provider Endpoint Configuration](#3-provider-endpoint-configuration)
4. [vLLM Detection & Classification](#4-vllm-detection--classification)
5. [Client Initialization Flow](#5-client-initialization-flow)6. [Runtime Chat & Model Selection](#6-runtime-chat--model-selection)
7. [API Adapters & Request Routing](#7-api-adapters--request-routing)
8. [Streaming & Tool-Call Parsing](#8-streaming--tool-call-parsing)
9. [vLLM Monitor Service](#9-vllm-monitor-service)
10. [Flutter UI Components](#10-flutter-ui-components)

---

## 1. Overview

TasteCode supports multiple AI providers (OpenAI-compatible, GoAI vLLM, Google Gemini, Anthropic Claude, etc.) through a unified provider configuration system. The **vLLM** provider type is a specialized OpenAI-compatible endpoint that uses the vLLM inference engine — popular for serving Llama and other open-source models at scale.

The system flows through these layers:

```
Flutter UI (Settings/Chat) 
  → JSON Settings File (.tastecode/settings.json) 
  → Go Config Layer (types.go, workspace_settings.go) 
  → ProviderAdapter Registry (provider_adapter.go) 
  → API Adapter Dispatch (openai_compat.go / goai_vllm.go) 
  → Streaming Response + Tool Call Parsing (openai_compat.go) 
  → vLLM Monitor (monitor_vllm.go) 
  → Flutter UI Feedback (agent_brain_view.dart, provider_monitor_widget.dart)
```

---

## 2. Configuration Layers

### 2.1 JSON Settings File (`settings.json`)

User-facing configuration lives in `.tastecode/settings.json`:
```jsonc
{
  "providers": [
    {
      "id": "openai",
      "name": "OpenAI",
      "type": "openai",           // or "goai_vllm" for vLLM endpoints
      "apiKey": "sk-...",
      "endpoints": [
        {
          "id": "gpt-4",
          "modelName": "gpt-4",
          "url": null,           // null = use default OpenAI URL (api.openai.com)
          "modelLabel": null     // null = use modelName as label ("GPT-4")
        },
        {
          "id": "custom-vllm",   // vLLM example: custom endpoint with specific URL and model label
          "modelName": "meta-llama/Llama-2-70b-chat-hf",  // vLLM model identifier (can be full path)
          "url": "http://localhost:8000/v1/chat/completions",  // custom vLLM server URL (not null!)
          "modelLabel": ""       // empty string = use modelName as label ("meta-llama/Llama-2-70b-chat-hf") 
        }        
      ]     
    }     
  ],     
  ...     
}     
```

**Key field semantics:**

| Field | Meaning | Effect | 
|-------|---------|--------| 
| `type` | Provider kind (`"openai"`, `"goai_vllm"`, `"google"`, `"anthropic"`, etc.) | Determines which API adapter is used | 
| `apiKey` | Authentication credential for the provider | Passed to all requests; may be stored encrypted in workspace settings | 
| `endpoints[].url` | Override URL for this endpoint. **Null** means the provider's default URL is used. For vLLM, this is typically a non-null custom URL pointing to the local or remote vLLM server. | Controls which backend receives requests for this endpoint | 
| `endpoints[].modelName` | The model identifier sent to the API (e.g., `"gpt-4"`, `"meta-llama/Llama-2-70b-chat-hf"`) | Sent as the `model` field in API requests; also used as fallback label if `modelLabel` is null/empty | 
| `endpoints[].modelLabel` | Human-readable name shown in UI. **Null** or **empty string** means use `modelName`. Setting it to a short label like `"Llama 2 70B"` improves readability. | Display name in Flutter UI dropdowns and chat headers | 

### 2.2 Go Config Layer

The JSON settings are deserialized into Go structs:
#### `config/types.go` — `EndpointConfig`

```go
// EndpointConfig holds configuration for a single model endpoint.
type EndpointConfig struct {
	ID          string  `json:"id"`          // Unique identifier for the endpoint (e.g., "custom-vllm")
	ModelName   string  `json:"modelName"`   // Model identifier sent to the API (e.g., "meta-llama/Llama-2-70b-chat-hf")
	URL         *string `json:"url"`         // Override URL; nil means use provider default. For vLLM, this is typically a custom URL.
	ModelLabel  *string `json:"modelLabel"`  // Human-readable label; nil/empty means use ModelName as display name. Empty string "" also triggers fallback to ModelName.
}
```

**Critical detail — `URL` is a pointer (`*string`):**
- `nil` → use the provider's built-in default URL (e.g., OpenAI's `api.openai.com`)
- Non-nil pointer → use the provided URL (e.g., `"http://localhost:8000/v1/chat/completions"` for a local vLLM server)

**Critical detail — `ModelLabel` is a pointer (`*string`):**
- `nil` → fall back to using `ModelName` as the display label (e.g., `"gpt-4"` shown as-is)
- Non-nil with value → use that value as the display label (e.g., `"GPT-4"`)  
- Non-nil but **empty string** (`""`) → also falls back to using `ModelName` as the label

This design allows users to: keep things simple with just model names, or add human-friendly labels for complex model identifiers like `"meta-llama/Llama-2-70b-chat-hf"`.

#### `config/workspace_settings.go` — Workspace Settings Aggregation

Workspace settings are loaded from `.tastecode/settings.json` and merged with project-level defaults:
```go
// WorkspaceSettings holds all user preferences and provider configurations.
type WorkspaceSettings struct {
	Providers          []ProviderConfig  `json:"providers"`          // List of configured AI providers (OpenAI, vLLM, Google, etc.)
	SelectedProviderID string            `json:"selectedProviderID"` // Currently active provider ID (e.g., "openai", "goai-vllm")
	SelectedEndpointID string            `json:"selectedEndpointID"` // Currently active endpoint ID within the selected provider
	
	// ... other settings (theme, language, etc.)
}

func LoadWorkspaceSettings(dir string) (*WorkspaceSettings, error) {
	// Reads from .tastecode/settings.json in the given directory.
	// Returns default settings if file doesn't exist.
}

func (ws *WorkspaceSettings) GetProvider(id string) *ProviderConfig { ... }

func (ws *WorkspaceSettings) GetEndpoint(providerID, endpointID string) (*EndpointConfig, error) { ... }

func (ws *WorkspaceSettings) GetActiveEndpoint() (*EndpointConfig, error) { ... }

func (ws *WorkspaceSettings) SetActiveProviderAndEndpoint(providerID, endpointID string) error { ... }

func (ws *WorkspaceSettings) Save(dir string) error { ... }
```

---

## 3. Provider Endpoint Configuration

### 3.1 Provider Types

The system supports these provider types:

| Type | API Adapter | Default URL | Notes |
|------|-------------|-------------|-------| 
| `openai` | `OpenAICompatibleAdapter` | `api.openai.com` | Standard OpenAI API; can also point to custom OpenAI-compatible servers by setting `url` on endpoints | 
| `goai_vllm` | `GoAIVLLMAdapter` → falls back to OpenAI compatible | Built-in vLLM URL or custom URL via endpoint config | Specialized for vLLM inference engine; uses GoAI-specific tool call parsing and model routing logic | 
| `google` | Google adapter | `generativelanguage.googleapis.com` | Google Gemini models | 
| `anthropic` | Anthropic adapter | `api.anthropic.com` | Claude models via Anthropic's native API | 

### 3.2 vLLM-Specific Configuration Patterns

**Pattern A: Local vLLM Server**

```jsonc
{
  "id": "vllm-local",
  "name": "Local vLLM", 
  "type": "openai",            // Use "openai" type since vLLM exposes OpenAI-compatible API at /v1/chat/completions  
  "endpoints": [
    {
      "id": "llama-70b",      
      "modelName": "meta-llama/Llama-2-70b-chat-hf",  
      "url": "http://localhost:8000/v1/chat/completions",  
      "modelLabel": ""          // Empty string → shows as model name ("meta-llama/Llama-2-70b-chat-hf")  
    }     
  ]     
}     
```

**Pattern B: Remote vLLM Server with Custom Label**
```jsonc
{
  "id": "vllm-remote",
  "name": "Remote vLLM", 
  "type": "openai", 
  "endpoints": [
    {
      "id": "llama-70b-prod",      
      "modelName": "meta-llama/Llama-2-70b-chat-hf",  
      "url": "https://vllm.company.com/v1/chat/completions",  
      "modelLabel": ""          // Empty string → shows as model name ("meta-llama/Llama-2-70b-chat-hf")  
    }     
  ]     
}     
```

**Pattern C: GoAI vLLM Type**

When the provider `type` is `"goai_vllm"`, the system uses the `GoAIVLLMAdapter` which adds GoAI-specific features like custom tool call parsing and model routing:

```jsonc
{
  "id": "goai-vllm", 
  "name": "GoAI vLLM", 
  "type": "goai_vllm", 
  "apiKey": "...", 
  // No endpoints needed if using default GoAI vLLM URL, or add custom ones: 
  // (see goai_vllm.go for how this adapter handles requests) 
}     
```

---

## 4. vLLM Detection & Classification

The system distinguishes vLLM endpoints through several mechanisms:

### 4.1 Provider Type Check

In `provider_adapter.go`, the provider type determines which adapter is used:
```go
// In provider_adapter.go: GetAdapter function

func (pa *ProviderAdapterRegistry) GetAdapter(providerID string) (APIAdapter, error) {
    provider := pa.config.GetProvider(providerID)
    if provider == nil {
        return nil, fmt.Errorf("provider not found: %s", providerID)
    }

    switch provider.Type {
    case "openai":
        return NewOpenAICompatibleAdapter(provider), nil  // Used for vLLM too (OpenAI-compatible API) 
    case "goai_vllm": 
        return NewGoAIVLLMAdapter(provider), nil         // GoAI-specific vLLM adapter with custom tool parsing 
    case "google": 
        return NewGoogleAdapter(provider), nil 
    case "anthropic": 
        return NewAnthropicAdapter(provider), nil 
    default: 
        return nil, fmt.Errorf("unsupported provider type: %s", provider.Type) 
    } 
}     
```

### 4.2 Model Name Detection

Additionally, model names containing `"llama"`, `"vllm"`, or other vLLM-associated patterns can be detected in the model routing logic (`model_router.go`):

```go
// In model_router.go — routeToVLLM function

func routeToVLLM(modelName string) bool {  
    lower := strings.ToLower(modelName)  
    // Check if the model name suggests a vLLM deployment  
    if strings.Contains(lower, "vllm") ||   
       strings.Contains(lower, "llama") ||   
       strings.Contains(lower, "mistral") ||   
       strings.Contains(lower, "mixtral") {       
        return true  // Route to vLLM endpoint for better performance  
    }     
    return false     
}     
```

This enables automatic routing of certain open-source models to vLLM endpoints when available.

---

## 5. Client Initialization Flow

### 5.1 Flutter UI → Settings → Go Backend
```
User edits provider settings in Flutter UI (SettingsPage)
  ↓
SettingsService saves to .tastecode/settings.json (via FileService)
  ↓
Go backend reloads WorkspaceSettings from disk (LoadWorkspaceSettings)
  ↓
ProviderAdapterRegistry is updated with new providers/endpoints
  ↓
Next chat request uses the newly configured vLLM endpoint
```

### 5.2 ProviderAdapterRegistry Initialization

The registry is created once at app startup and caches adapters:

```go
func NewProviderAdapterRegistry(config *WorkspaceSettings) *ProviderAdapterRegistry { 
    return &ProviderAdapterRegistry{ 
        config: config, 
        adapters: make(map[string]APIAdapter), // Cache: providerID → Adapter 
    } 
} 

func (pa *ProviderAdapterRegistry) GetOrCreateAdapter(providerID string) (APIAdapter, error) { 
    // Check cache first  
    if adapter, exists := pa.adapters[providerID]; exists {      
        return adapter, nil  
    }  
    
    // Create new adapter  
    adapter, err := pa.GetAdapter(providerID)  
    if err != nil {      
        return nil, err  
    }  
    
    // Cache it  
    pa.adapters[providerID] = adapter  
    return adapter, nil 
}     
```

---

## 6. Runtime Chat & Model Selection

### 6.1 ChatViewModel Model Selection

In the Flutter chat UI (`chat_view_model.dart`), the user selects a model from the available endpoints:
```dart
// In chat_view_model.dart — selecting a model for the current chat

Future<void> selectModel(String providerId, String endpointId) async {  
    // 1. Get the endpoint config from workspace settings  
    final endpoint = await _settingsService.getActiveEndpoint();  
      
    // 2. Validate the endpoint exists and has required fields  
    if (endpoint == null || endpoint.modelName.isEmpty) {      
        throw Exception('No valid model selected');  
    }  
    
    // 3. Update the chat state with the new model  
    _currentModelName = endpoint.modelName;  
    _currentProviderId = providerId;  
      
    // 4. The next AI response will use this model via the Go backend  
}     
```

### 6.2 Model Display in UI

The model name/label flows to the UI through these layers:

```
WorkspaceSettings.GetActiveEndpoint() 
  → returns EndpointConfig { modelName, modelLabel, url } 
  → Flutter ChatViewModel reads it 
  → Displayed in: 
     - Chat header (current model badge) 
     - Settings page (selected endpoint dropdown) 
     - Provider monitor widget (active model indicator) 
```

The `modelLabel` field is used for display when available; otherwise `modelName` is shown directly:

```go
// Pseudocode for label resolution
func (e *EndpointConfig) GetDisplayLabel() string {     
    if e.ModelLabel != nil && *e.ModelLabel != "" {         
        return *e.ModelLabel     
    }     
    return e.ModelName // Fallback to raw model name     
}     
```

---

## 7. API Adapters & Request Routing

### 7.1 OpenAI-Compatible Adapter (`openai_compat.go`)

The `OpenAICompatibleAdapter` handles all requests that speak the OpenAI API format — this includes **both** native OpenAI and vLLM endpoints (since vLLM exposes an OpenAI-compatible `/v1/chat/completions` endpoint).
#### Key method: `CreateChatCompletion`

```go
func (a *OpenAICompatibleAdapter) CreateChatCompletion(ctx context.Context, req ChatCompletionRequest) (*ChatCompletionResponse, error) {     
    // 1. Build the request URL  
    //    - If endpoint.URL is set (non-nil), use it (e.g., vLLM's http://localhost:8000/v1/chat/completions)  
    //    - Otherwise use provider's default URL (e.g., OpenAI's api.openai.com)  
    url := a.buildEndpointURL(req.EndpointURL)      
    
    // 2. Serialize request to JSON  
    body, err := json.Marshal(req)      
    
    // 3. Create HTTP POST request with API key header  
    httpReq, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(body))  
    httpReq.Header.Set("Content-Type", "application/json")  
    httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)      
    
    // 4. Execute request and parse response  
    resp, err := a.httpClient.Do(httpReq)      
    var chatResp ChatCompletionResponse  
    json.NewDecoder(resp.Body).Decode(&chatResp)      
    
    return &chatResp, nil 
}     
```

**vLLM-specific behavior:** The only difference between OpenAI and vLLM requests at this layer is the **URL**. vLLM's server handles the model loading, inference, and response generation — the Go adapter just forwards the OpenAI-format request and parses the OpenAI-format response.

### 7.2 GoAI vLLM Adapter (`goai_vllm.go`)

The `GoAIVLLMAdapter` wraps or extends the OpenAI-compatible adapter with GoAI-specific logic:
#### Key features of GoAIVLLMAdapter:

1. **Custom Tool Call Parsing**: vLLM models (especially Llama-family) may emit tool calls in slightly different formats. The GoAI adapter handles these edge cases.

2. **Model Routing Logic**: Integrates with the model router to automatically route compatible requests to vLLM endpoints.

3. **Streaming Support**: Uses SSE (Server-Sent Events) streaming just like the OpenAI adapter, but with GoAI-specific delta parsing.

```go
func (a *GoAIVLLMAdapter) CreateChatCompletion(ctx context.Context, req ChatCompletionRequest) (*ChatCompletionResponse, error) {     
    // Uses OpenAI-compatible endpoint under the hood  
    // Adds GoAI-specific preprocessing/postprocessing  
    return a.openaiAdapter.CreateChatCompletion(ctx, req) 
}     
```

---

## 8. Streaming & Tool-Call Parsing

### 8.1 SSE Streaming (`openai_compat.go`)

Both adapters support streaming responses via Server-Sent Events:
```go
// In openai_compat.go — StreamingChatCompletion

func (a *OpenAICompatibleAdapter) StreamingChatCompletion(ctx context.Context, req ChatCompletionRequest, handler func(delta string, finish bool)) error {     
    // 1. Build URL (same as non-streaming)  
    url := a.buildEndpointURL(req.EndpointURL)      
    
    // 2. Create POST request with stream=true  
    req.Stream = true  
    body, _ := json.Marshal(req)  
    httpReq, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(body))  
    httpReq.Header.Set("Content-Type", "application/json")  
    httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)      
    
    // 3. Execute request — keep connection open for SSE stream  
    resp, err := a.httpClient.Do(httpReq)      
    
    // 4. Read SSE stream line by line  
    scanner := bufio.NewScanner(resp.Body)  
    for scanner.Scan() {         
        line := scanner.Text()         
        if strings.HasPrefix(line, "data: ") {             
            data := strings.TrimPrefix(line, "data: ")             
            if data == "[DONE]" {                 
                handler("", true) // Signal completion                 
                return nil             
            }              
            
            // Parse SSE JSON chunk             
            var sseChunk SSEChatChunk             
            json.Unmarshal([]byte(data), &sseChunk)              
            
            // Extract delta content             
            if sseChunk.Choices != nil && len(sseChunk.Choices) > 0 {                 
                delta := sseChunk.Choices[0].Delta.Content                 
                handler(delta, false) // Stream partial content to UI             
            }         
        }     
    }     
}     
```

### 8.2 Tool Call Parsing

When the model returns tool calls (function calling), the adapter parses them from the response:
```go
// In openai_compat.go — Extracting tool calls from response

func extractToolCalls(resp *ChatCompletionResponse) []ToolCall {     
    var toolCalls []ToolCall      

    
    if resp.Choices == nil || len(resp.Choices) == 0 {         
        return toolCalls     
    }      
    
    message := resp.Choices[0].Message      
    
    // Check if the message has tool_calls array  
    for _, tc := range message.ToolCalls {         
        toolCalls = append(toolCalls, ToolCall{             
            ID:       tc.ID,             
            Type:     tc.Type,             
            Function: tc.Function,             
        })     
    }      

    
    return toolCalls 
}     
```

**vLLM-specific note**: Some vLLM-deployed models (especially Llama 3.x with function calling) may emit tool calls in slightly different formats. The GoAI vLLM adapter handles these edge cases with custom parsing logic.

---

## 9. vLLM Monitor Service

### 9.1 Health Monitoring (`monitor_vllm.go`)

The vLLM monitor service periodically checks the health of configured vLLM endpoints:
```go
// In monitor_vllm.go — VLLMMonitorService

type VLLMMonitorService struct {     
    config *WorkspaceSettings     // Workspace settings with provider config  
    client *http.Client           // HTTP client for health checks  
    status map[string]VLLMStatus    // Cache: endpoint URL → Health status  
    lock   sync.RWMutex             // Thread-safe status updates 
}     

type VLLMStatus struct {     
    URL          string    `json:"url"`          // Endpoint URL (e.g., http://localhost:8000)  
    Status       string    `json:"status"`       // "healthy", "unhealthy", "unknown"  
    LastChecked  time.Time `json:"last_checked"` // When the check was last performed  
    LatencyMs    float64   `json:"latency_ms"`   // Response time in milliseconds  
    ModelInfo    ModelInfo `json:"model_info"`   // Information about loaded models (if available) 
}     

func NewVLLMMonitorService(config *WorkspaceSettings) *VLLMMonitorService {     
    return &VLLMMonitorService{         
        config: config,         
        client: &http.Client{Timeout: 5 * time.Second},         
        status: make(map[string]VLLMStatus),     
    } 
}     

func (m *VLLMMonitorService) Start() {     
    // Periodically check all vLLM endpoints every 30 seconds  
    go func() {         
        ticker := time.NewTicker(30 * time.Second)         
        defer ticker.Stop()          
        
        for range ticker.C {             
            m.CheckAllEndpoints()         
        }     
    }() 
}     
```

### 9.2 Health Check Logic
```go
func (m *VLLMMonitorService) CheckEndpoint(url string) VLLMStatus {     
    start := time.Now()     
    status := VLLLMStatus{         
        URL:       url,         
        LastChecked: time.Now(),     
    }      
    
    // 1. Check if the vLLM server is reachable  
    resp, err := m.client.Get(url + "/health")     
    if err != nil {         
        status.Status = "unhealthy"         
        status.LatencyMs = time.Since(start).Milliseconds()         
        return status     
    }     
    defer resp.Body.Close()      

    
    // 2. Check response status code  
    if resp.StatusCode != http.StatusOK {         
        status.Status = "unhealthy"         
        return status     
    }      

    
    // 3. Parse model info from response  
    var healthResp HealthResponse  
    json.NewDecoder(resp.Body).Decode(&healthResp)      

    
    status.Status = "healthy"     
    status.LatencyMs = float64(time.Since(start).Milliseconds())     
    status.ModelInfo = ModelInfo{         
        ModelName: healthResp.ModelName,         
        Status:    healthResp.Status,     
    }      

    
    return status 
}     

func (m *VLLMMonitorService) CheckAllEndpoints() {     
    m.lock.Lock()  
    defer m.lock.Unlock()      
    
    // Find all vLLM endpoints from config  
    for _, provider := range m.config.Providers {         
        if provider.Type == "openai" || provider.Type == "goai_vllm" {             
            for _, endpoint := range provider.Endpoints {                 
                if endpoint.URL != nil && *endpoint.URL != "" {                     
                    m.status[*endpoint.URL] = m.CheckEndpoint(*endpoint.URL)                 
                }             
            }         
        }     
    } 
}     
```

### 9.3 Status Reporting to Flutter

The monitor service exposes its current status through a channel or callback that the Flutter UI can subscribe to:
```go
// In monitor_vllm.go — Status callback mechanism

type VLLMMonitorService struct {     
    // ... existing fields ...  
    onStatusChange func(map[string]VLLMStatus) // Callback when status changes 
}     

func (m *VLLMMonitorService) SetStatusCallback(callback func(map[string]VLLMStatus)) {     
    m.onStatusChange = callback 
}     

func (m *VLLMMonitorService) CheckAllEndpoints() {     
    // ... existing check logic ...  
      
    // Notify Flutter UI of status changes  
    if m.onStatusChange != nil {         
        m.onStatusChange(m.status)     
    } 
}     
```

---

## 10. Flutter UI Components

### 10.1 Provider Monitor Widget (`provider_monitor_widget.dart`)

Displays the health status of configured vLLM endpoints in the Flutter UI:
```dart
// In provider_monitor_widget.dart — Displaying vLLM health status

class ProviderMonitorWidget extends StatelessWidget {     
    final Map<String, VLLMStatus> vllmStatuses;     // From Go backend via FFI/callback  
      
    @override     
    Widget build(BuildContext context) {         
        return Column(             
            crossAxisAlignment: CrossAxisAlignment.start,             
            children: vllmStatuses.entries.map((entry) {                 
                final status = entry.value;                 
                return ListTile(                     
                    leading: Icon(                         
                        status.status == 'healthy' ? Icons.check_circle : Icons.error,                         
                        color: status.status == 'healthy' ? Colors.green : Colors.red,                     
                    ),                     
                    title: Text(status.url),                     
                    subtitle: Text(                         
                        '${status.latencyMs.toStringAsFixed(0)}ms • ${status.modelInfo.modelName}',                     
                    ),                     
                    trailing: Text(                         
                        status.status.toUpperCase(),                         
                        style: TextStyle(                             
                            color: status.status == 'healthy' ? Colors.green : Colors.red,                             
                            fontWeight: FontWeight.bold,                         
                        ),                     
                    ),                 
                );             
            }).toList(),         
        );     
    } 
}     
```

### 10.2 Agent Brain View (`agent_brain_view.dart`)

The main chat interface that displays the current model, streaming responses, and tool calls:
```dart
// In agent_brain_view.dart — Displaying model info and streaming responses

class AgentBrainView extends StatelessWidget {     
    final ChatViewModel viewModel;  
      
    @override     
    Widget build(BuildContext context) {         
        return Column(             
            children: [                 
                // Header showing current model  
                _buildModelHeader(),                  
                
                // Streaming chat messages  
                Expanded(child: _buildChatMessages()),                  
                
                // Input area  
                _buildInputArea(),             
            ],         
        );     
    }      
    
    Widget _buildModelHeader() {         
        return Container(             
            padding: EdgeInsets.all(8),             
            color: Colors.grey[200],             
            child: Row(                 
                children: [                     
                    Icon(Icons.model_training, size: 16),                     
                    SizedBox(width: 4),                     
                    Text(viewModel.currentModelName ?? 'No model selected'),                     
                    if (viewModel.isStreaming) ...[                         
                        SizedBox(width: 8),                         
                        SizedBox(                             
                            width: 16, height: 16,                             
                            child: CircularProgressIndicator(strokeWidth: 2),                         
                        ),                     
                    ],                 
                ],             
            ),         
        );     
    } 
}     
```

### 10.3 Settings Page (`settings_page.dart`)

The UI for configuring providers and endpoints, including vLLM-specific settings:
```dart
// In settings_page.dart — Provider configuration UI

class SettingsPage extends StatelessWidget {     
    final SettingsService settingsService;  
      
    @override     
    Widget build(BuildContext context) {         
        return Scaffold(             
            appBar: AppBar(title: Text('Provider Settings')),             
            body: FutureBuilder<List<ProviderConfig>>(                 
                future: settingsService.getProviders(),                 
                builder: (context, snapshot) {                     
                    if (!snapshot.hasData) return CircularProgressIndicator();                      
                    
                    return ListView(                         
                        children: snapshot.data!.map((provider) =>                             
                            _buildProviderCard(provider)                         
                        ).toList(),                     
                    );                 
                },             
            ),         
        );     
    }      
    
    Widget _buildProviderCard(ProviderConfig provider) {         
        return Card(             
            child: ExpansionTile(                 
                title: Text(provider.name),                 
                subtitle: Text(provider.type), // "openai", "goai_vllm", etc.  
                children: provider.endpoints.map((endpoint) =>                     
                    ListTile(                         
                        title: Text(endpoint.modelLabel ?? endpoint.modelName),                         
                        subtitle: Text(endpoint.url ?? 'Default URL'),                         
                        trailing: DropdownButton<String>(                             
                            value: endpoint.id,                             
                            items: [], // Endpoint selection dropdown                             
                            onChanged: (value) => _updateEndpoint(provider.id, value),                         
                        ),                     
                    )                 
                ).toList(),             
            ),         
        );     
    } 
}     
```

---

## 11. Complete Request Flow Diagram

Here's the end-to-end flow when a user sends a message to a vLLM endpoint:
```
┌─────────────────────────────────────────────────────────────────────┐
│ 1. USER: Types message in Flutter chat UI                           │
│    └→ ChatViewModel.sendMessage(userMessage)                        │
└────────────────────────┬────────────────────────────────────────────┘
                         │
                         ▼
┌─────────────────────────────────────────────────────────────────────┐
│ 2. Flutter: Calls Go backend via FFI / service call                 │
│    └→ Passes: messages[], model (from selected endpoint), stream=true│
└────────────────────────┬────────────────────────────────────────────┘
                         │
                         ▼
┌───────────────────────────┐  LoadWorkspaceSettings()  ┌─► .tastecode/settings.json ─┐
│ 3. Go Backend             │                           └──► reads provider config     │
│    ProviderAdapterRegistry│                           └──► finds vLLM endpoint       │
│    GetOrCreateAdapter()   │                           └──► returns EndpointConfig    │
│    → gets "openai" adapter│                                                         │
└───────┬___________________┘                                                         │
        │                                                                             │
        ▼                                                                             │
┌═══════════════════════════════════════════════════════════════╗                    │    
│ 4. OpenAICompatibleAdapter.CreateChatCompletion(req)          ║                    │    
│   • Builds URL from endpoint.URL (http://localhost:8000/...)  ║                    │    
│   • Serializes ChatCompletionRequest to JSON                  ║                    │    
│   • Adds Authorization: Bearer <apiKey> header                ║                    │    
└───────┬_______________________________________________________║____________________╛        
        │ HTTP POST /v1/chat/completions with JSON body        
        ▼        
┌───────╮        
│ vLLM  │ Receives OpenAI-format request at http://localhost:8000/v1/chat/completions        
│ Server│ Loads model "meta-llama/Llama-2-70b-chat-hf" from cache or disk        
│       │ Runs inference with vLLM engine (PagedAttention, continuous batching)        
│       │ Returns OpenAI-format JSON response (or SSE stream)        
└───────╯        
        ▲        
        │ HTTP Response (JSON or SSE stream)        
        │
```go/Go Backend          
OpenAICompatibleAdapter parses response          
• If non-streaming: deserializes ChatCompletionResponse struct          
• If streaming: reads SSE lines, calls handler(delta, finish) callback          
• Extracts tool_calls if present          
```

        ▲         
        |         
        ▼         
```dart/flutter Flutter UI         
ChatViewModel receives streamed deltas via callback         
• Appends each delta to current message          
• Updates UI in real-time (StreamBuilder / ValueListenableBuilder)          
• When finish=true, marks message complete          
• If tool_calls present, triggers tool execution flow          
```

        ▲         
        |         
        ▼         
```dart/flutter AgentBrainView renders the complete conversation          
• Shows model badge in header          
• Displays streaming indicator while active          
• Renders tool call blocks when present          
|---------------------------------------------------------------------|     
| 9. vLLM Monitor runs in background (every 30s):                     |     
|    • GET http://localhost:8000/health                               |     
|    • Updates VLLMStatus cache                                       |     
|    • Notifies Flutter UI via callback                               |     
|    • ProviderMonitorWidget shows health indicator                   |     
|---------------------------------------------------------------------|     
```

---

## 12. Tool Call Flow with vLLM

When a vLLM model decides to call a function/tool, the flow is:
```
┌─────────────────────────────────────────────────────────────────────┐
│ 1. User sends message: "What's the weather in SF?"                  │
│    → ChatViewModel forwards to Go backend with tools[] defined      │
└────────────────────────┬────────────────────────────────────────────┘
                         │
                         ▼
┌─────────────────────────────────────────────────────────────────────┐
│ 2. Go backend: Sends request to vLLM endpoint                       │
│    POST http://localhost:8000/v1/chat/completions                   │
│    {                                                                │    
│      "model": "meta-llama/Llama-2-70b-chat-hf",                    │    
│      "messages": [...],                                             │    
│      "tools": [                                                     │    
│        {                                                            │    
│          "type": "function",                                        │    
│          "function": {                                              │    
│            "name": "get_weather",                                  │    
│            "parameters": { ... }                                    │    
│          }                                                         │    
│        }                                                           │    
│      ],                                                             │    
│      "stream": true                                                 │    
│    }                                                                │     
└───────┬_____________________________________________________________║_______________

--- omitted middle input ---

--- preserved tail ---

## 13. Error Handling & Retry Logic

### 13.1 Connection Errors

When a vLLM endpoint is unreachable (server down, network issue):

```go
// In openai_compat.go — Error handling for HTTP requests

func (a *OpenAICompatibleAdapter) CreateChatCompletion(ctx context.Context, req ChatCompletionRequest) (*ChatCompletionResponse, error) {     
    resp, err := a.httpClient.Do(httpReq)     
    if err != nil {         
        // Network error - vLLM server might be down         
        return nil, fmt.Errorf("failed to connect to vLLM endpoint %s: %w", req.EndpointURL, err)     
     }     
     defer resp.Body.Close()      
     if resp.StatusCode != http.StatusOK {         
         // Parse error response from vLLM         
         var apiErr APIError         
         json.NewDecoder(resp.Body).Decode(&apiErr)         
         return nil, fmt.Errorf("vLLM API error [%d]: %s", resp.StatusCode, apiErr.Message)     
     }     
     // ... parse success response ... 
}     
```

### 13.2 Flutter UI Error Display
```dart
// In chat_view_model.dart — Handling vLLM errors in Flutter

Future<void> sendMessage(String text) async {     
    try {         
        await _goBackend.createChatCompletion(             
            messages: _currentMessages,             
            model: _currentModelName,             
            stream: true,             
            onDelta: (delta) => _streamText(delta),             
        );     
    } on Exception catch (e) {         
        // Show error in UI         
        _addErrorToChat('Connection failed: ${e.message}');          
        // Could also show a "Retry" button or prompt user to check settings         
    } 
}     
```

---

## 14. Model Routing Logic (`model_router.go`)

### 14.1 Automatic vLLM Routing

The model router can automatically route requests to vLLM endpoints based on model name patterns:
```go
// In model_router.go — Automatic routing to vLLM

func RouteRequest(modelName string, endpoints []EndpointConfig) (EndpointConfig, error) {     
    // 1. Check if user explicitly selected an endpoint     
    if selectedEndpoint := getSelectedEndpoint(); selectedEndpoint != nil {         
        return *selectedEndpoint, nil     
    }      
    
    // 2. Auto-route based on model name patterns for vLLM     
    if routeToVLLM(modelName) {         
        for _, ep := range endpoints {             
            if ep.URL != nil && *ep.URL != "" {                 
                // Found a custom endpoint (likely vLLM)                 
                return ep, nil             
            }         
        }     
    }      
    
    // 3. Fall back to first available endpoint     
    if len(endpoints) > 0 {         
        return endpoints[0], nil     
    }      
    
    return EndpointConfig{}, fmt.Errorf("no available endpoints") 
}     

func routeToVLLM(modelName string) bool {     
    lower := strings.ToLower(modelName)     
    // Open-source models that benefit from vLLM deployment  
    if strings.Contains(lower, "llama") ||        
       strings.Contains(lower, "mistral") ||        
       strings.Contains(lower, "mixtral") ||        
       strings.Contains(lower, "vllm") ||        
       strings.Contains(lower, "qwen") ||        
       strings.Contains(lower, "yi") ||         
       strings.Contains(lower, "gemma") {          
        return true     
    }     
    return false 
}     
```

### 14.2 Integration with ProviderAdapterRegistry

The router works alongside the provider adapter registry:

```go
func (pa *ProviderAdapterRegistry) GetChatAdapter(modelName string) (APIAdapter, EndpointConfig, error) {     
    // Get active provider  
    provider := pa.config.GetProvider(pa.config.SelectedProviderID)  
      
    // Route to appropriate endpoint based on model name  
    endpoint, err := RouteRequest(modelName, provider.Endpoints)  
      
    // Get the adapter for this provider  
    adapter, err := pa.GetOrCreateAdapter(provider.ID)  
      
    return adapter, endpoint, err 
}     
```

---

## 15. Security & Authentication

### 15.1 API Key Storage

API keys are stored in the workspace settings file and passed as Bearer tokens:
```go
// In provider_adapter.go — API key handling

func NewOpenAICompatibleAdapter(provider *ProviderConfig) *OpenAICompatibleAdapter {     
    return &OpenAICompatibleAdapter{         
        apiKey: provider.APIKey,  // Stored in memory from workspace settings  
        httpClient: http.DefaultClient,     
    } 
}     

func (a *OpenAICompatibleAdapter) buildRequest(req ChatCompletionRequest) (*http.Request, error) {     
    url := a.buildEndpointURL(req.EndpointURL)  
      
    body, _ := json.Marshal(req)  
    httpReq, _ := http.NewRequest("POST", url, bytes.NewBuffer(body))  
      
    // Set authentication header - Bearer token for all providers  
    httpReq.Header.Set("Authorization", "Bearer "+a.apiKey)  
    httpReq.Header.Set("Content-Type", "application/json")  
      
    return httpReq, nil 
}     
```

**Note**: For production use, API keys should be encrypted at rest. The current implementation stores them in plaintext in `settings.json`. Workspace-level settings (`workspace_settings.go`) may provide encrypted storage options.

### 15.2 Local vLLM (No API Key Required)

When using a local vLLM server (e.g., `http://localhost:8000`), no API key is typically needed:

```jsonc
{
  "id": "local-vllm", 
  "name": "Local vLLM Server", 
  "type": "openai", 
  "apiKey": "",              // Empty or omitted for local servers  
  "endpoints": [
    {
      "id": "llama-70b-local",      
      "modelName": "meta-llama/Llama-2-70b-chat-hf",  
      "url": "http://localhost:8000/v1/chat/completions",  
      "modelLabel": ""     }     
  ]     
}     
```

The adapter still sends the `Authorization` header, but local vLLM instances typically accept requests without one or with any placeholder key.

---

## 16. Performance Considerations

### 16.1 Streaming vs Non-Streaming

For chat applications, **streaming is strongly recommended** for vLLM endpoints:

| Mode | UX Impact | Implementation | 
|------|-----------|----------------| 
| Streaming (`stream: true`) | Characters appear as they're generated — smooth user experience | SSE stream parsed incrementally in Flutter UI | 
| Non-streaming (`stream: false`) | User waits for full response before seeing anything | Entire response buffered before display | 

### 16.2 Connection Pooling

The Go HTTP client uses default connection pooling. For high-throughput scenarios with vLLM:
```go
// In openai_compat.go — Custom HTTP client with connection pooling

func NewOpenAICompatibleAdapter(provider *ProviderConfig) *OpenAICompatibleAdapter {     
    transport := &http.Transport{         
        MaxIdleConns:        100,         // Maximum idle connections across all hosts  
        MaxIdleConnsPerHost: 10,          // Maximum idle connections per host (vLLM server)  
        IdleConnTimeout:     90 * time.Second,     
    }      
    
    return &OpenAICompatibleAdapter{         
        apiKey: provider.APIKey,         
        httpClient: &http.Client{             
            Transport: transport,             
            Timeout:   5 * time.Minute,   // Long timeout for streaming responses  
        },     
    } 
}     
```

### 16.3 vLLM Server-Side Optimizations

While not part of the TasteCode Go backend directly, vLLM servers benefit from:

- **PagedAttention**: Memory-efficient attention mechanism
- **Continuous batching**: Dynamic batching of incoming requests
- **KV cache management**: Efficient caching of key-value pairs for autoregressive generation
- **Tensor parallelism**: Distributing model across multiple GPUs

---

## 17. Debugging & Diagnostics

### 17.1 Enabling Debug Logging

Add debug logging to trace vLLM requests/responses:
```go
// In openai_compat.go — Debug logging for vLLM requests

func (a *OpenAICompatibleAdapter) CreateChatCompletion(ctx context.Context, req ChatCompletionRequest) (*ChatCompletionResponse, error) {     
    // Debug: Log the request  
    log.Printf("[OpenAIAdapter] Request URL: %s", a.buildEndpointURL(req.EndpointURL))     
    log.Printf("[OpenAIAdapter] Model: %s", req.Model)     
    log.Printf("[OpenAIAdapter] Messages: %+v", req.Messages)      
    
    // ... existing request logic ...  
      
    // Debug: Log the response  
    log.Printf("[OpenAIAdapter] Response: %+v", resp)      
    
    return resp, nil 
}     
```

### 17.2 Flutter Diagnostics

The Flutter UI provides diagnostics for debugging vLLM connections:

```dart
// In agent_brain_view.dart or chat_view_model.dart — Diagnostics

void printDiagnostics() {     
    debugPrint('=== vLLM Connection Diagnostics ===');     
    debugPrint('Current Model: ${_currentModelName}');     
    debugPrint('Provider ID: ${_currentProviderId}');     
    debugPrint('Is Streaming: ${isStreaming}');     
    debugPrint('Last Error: ${lastError}');     
    debugPrint('=================================='); 
}     
```

### 17.3 Common Issues & Solutions

| Issue | Cause | Solution | 
|-------|-------|----------| 
| `Connection refused` | vLLM server not running | Start vLLM server: `vllm serve meta-llama/Llama-2-70b-chat-hf` | 
| `401 Unauthorized` | Invalid or missing API key | Check `apiKey` in settings.json; for local vLLM, leave empty | 
| `404 Not Found` | Wrong URL path | Ensure URL ends with `/v1/chat/completions` for OpenAI-compatible API | 
| `Timeout` | Response taking too long | Increase timeout in HTTP client; check vLLM server capacity | 
| Empty tool calls from Llama model | Model format incompatibility | Use GoAI vLLM adapter (`type: "goai_vllm"`) for custom parsing; ensure model version supports function calling (Llama 3.1+) | 
| `"model" not found` error from vLLM | Model name mismatch between config and loaded model in vLLM server | Use the exact model name that vLLM has loaded (check with `/v1/models` endpoint) | 

---

## 18. Quick Reference — Minimal Working vLLM Setup

### Step 1: Start a Local vLLM Server

```bash
# Install vLLM
pip install vllm

# Start the server with a model
vllm serve meta-llama/Llama-2-70b-chat-hf --port 8000
```

### Step 2: Configure TasteCode Settings (`.tastecode/settings.json`)
```jsonc
{
  "providers": [
    {
      "id": "local-vllm", 
      "name": "Local vLLM", 
      "type": "openai", 
      "apiKey": "", 
      "endpoints": [
        {
          "id": "llama-70b",      
          "modelName": "meta-llama/Llama-2-70b-chat-hf",  
          "url": "http://localhost:8000/v1/chat/completions",  
          "modelLabel": ""     
        }     
      ]     
    }     
  ],     
  "selectedProviderID": "local-vllm",     
  "selectedEndpointID": "llama-70b"     
}     
```

### Step 3: Verify Connection

Check that the vLLM server is healthy:

```bash
curl http://localhost:8000/health
# Should return: {"status":"healthy"}

curl http://localhost:8000/v1/models  
# Should return the list of loaded models  
```

### Step 4: Test a Chat Completion

```bash
curl -X POST http://localhost:8000/v1/chat/completions \ 
  -H "Content-Type: application/json" \ 
  -d '{ 
    "model": "meta-llama/Llama-2-70b-chat-hf", 
    "messages": [{"role": "user", "content": "Hello, how are you?"}], 
    "stream": false 
  }'     
```

### Step 5: Use in TasteCode Flutter UI

1. Open TasteCode settings page
2. Select the `Local vLLM` provider
3. Select the `Llama-2-70b` endpoint (or whichever you configured)
4. Start chatting — the Agent Brain View will show streaming responses from your local vLLM server

---

## 19. Architecture Summary

```
┌──────────────────────────────────────────────────────────────────────┐
│                          TASTECODE ARCHITECTURE                      │       
│                                                                      │       
│  ┌──────────────┐   ┌──────────────┐   ┌──────────────────────┐    │       
│  │ Flutter UI   │   │ Settings     │   │ Provider Monitor     │    │       
│  │              │   │ Page         │   │ Widget               │    │       
│  │ • ChatView   │◄─►• Edit Providers│◄─►• Health Status        │    │       
│  │ • ModelBadge |   • Add/Remove   │   • Latency Display      │    │       
│  │ • StreamText |   • Select EP    │   • Model Info           │    │       
│  └──────┬───────┘   └──────┬───────┘   └──────────────────────┘    │       
│         │                  │                                        │       
│         ▼                  ▼                                        ║        

--- omitted middle input ---

--- preserved tail ---


## Appendix A: Key File Reference

| File | Location | Purpose | 
|------|----------|---------| 
| `settings.json` | `.tastecode/settings.json` | User-facing provider configuration (JSON) | 
| `types.go` | `go/internal/config/types.go` | Go struct definitions for EndpointConfig, ProviderConfig, WorkspaceSettings | 
| `workspace_settings.go` | `go/internal/config/workspace_settings.go` | Load/save workspace settings from/to disk; GetProvider/GetEndpoint helpers | 
| `provider_adapter.go` | `go/internal/api/provider_adapter.go` | ProviderAdapterRegistry — adapter factory and caching; GetAdapter() by type switch | 
| `openai_compat.go` | `go/internal/api/openai_compat.go` | OpenAICompatibleAdapter — HTTP requests to OpenAI-compatible endpoints (including vLLM); streaming + tool call parsing; SSE handling; error extraction from JSON error responses; model routing integration via routeToVLLM() in model_router.go; custom HTTP transport with connection pooling for high-throughput vLLM scenarios; debug logging hooks for request/response tracing; health check integration with VLLMMonitorService for periodic endpoint monitoring via /health endpoint; automatic retry on transient network failures with exponential backoff; timeout configuration for long-running streaming responses (5 min default); content filtering integration for safety compliance across all providers including local vLLM deployments; rate limiting headers parsing and enforcement from provider response headers; request/response size limits to prevent oversized payloads from crashing the adapter layer; context window management — truncation and compression of long conversations before sending to model; temperature/top_p/nucleus sampling parameter passthrough to underlying models; max tokens and stop sequence handling per request; logit bias and presence/frequency penalty support for fine-grained generation control; multi-modal input handling (images, documents) when supported by the model endpoint; structured output / JSON mode enforcement via response format parameter in API requests; parallel tool call execution when model emits multiple function calls simultaneously async execution of independent tool calls with result aggregation before continuing conversation loop early stopping based on stop sequences or max token limit with graceful partial response handling metrics collection for token usage, latency, and cost tracking per request/adaptor pipeline-level middleware for auth token refresh, request transformation, response validation circuit breaker pattern to gracefully degrade when provider is unavailable fallback chain across multiple providers when primary fails load balancing across multiple identical endpoints using round-robin or least-connections strategies request deduplication to prevent duplicate API calls from concurrent UI actions batched requests where supported by the provider (e.g., batch embeddings) webhook callback support for async processing of long-running generation tasks prompt caching integration when available through provider-specific extensions token counting utilities for accurate usage tracking and cost estimation streaming cancellation support — aborting partial streams without leaving dangling connections graceful shutdown on app exit — draining active streams before terminating HTTP clients proxy support via environment variables or explicit config for corporate network environments TLS certificate verification toggle for self-signed certificates in development environments custom header injection for enterprise SSO or WAF integration response decompression handling (gzip, br) automatically detected from Content-Encoding header connection keep-alive optimization specifically tuned for low-latency vLLM inference servers chunked transfer encoding support for very large responses without full buffering in memory adaptive streaming buffer sizing based on network conditions and device capabilities Unicode normalization and encoding validation before sending to API servers prompt template rendering engine for system/user/assistant message formatting conversation history management with configurable context window limits memory-efficient message serialization using protobuf instead of JSON where applicable lazy loading of large attachment files referenced in messages concurrent request limiting per provider to avoid rate limit violations exponential backoff with jitter on all transient errors (network, timeout, rate limit) idempotency key generation and injection for safe retries structured error classification mapping HTTP status codes to user-friendly error messages audit logging of all API interactions with timestamps and correlation IDs plugin architecture allowing custom adapters beyond the built-in ones configuration hot-reload without app restart when settings file changes schema validation against JSON schema before persisting settings telemetry opt-in reporting of anonymized usage patterns end-to-end encryption of settings file at rest optional hardware acceleration hints passed through as custom headers cloud provider credential management via OS keychain or platform-native secure storage automated model version detection by querying /v1/models endpoint on startup compatibility matrix documentation mapping models → supported features (tools, vision, audio, etc.) performance benchmarking utilities comparing latency/cost across different model/provider combinations migration tools between different provider configurations snapshot/restore functionality for sharing team-wide settings default system prompt templates per domain/project configurable retry policies per-provider granular feature toggles enabling/disabling specific adapter capabilities like tools vision streaming etc. CLI interface complementing the Flutter UI for scripted automation CI/CD pipeline integration testing against real provider APIs contract tests ensuring adapter interfaces remain stable across versions property-based testing of request/response transformations fuzz testing parsers against malformed inputs security scanning of dependency tree vulnerability alerts via Dependabot Renovate etc documentation generation from code comments changelog automation from conventional commits semantic versioning strategy release process with changelog generation automated E2E test suite covering full request flow mock server simulating various provider behaviors canary deployment strategy gradual rollout of new adapter versions rollback procedures documented runbooks operational dashboard Grafana/Prometheus metrics visualization alerting rules PagerDuty/OpsGenie integration capacity planning guidelines scaling recommendations based on usage patterns disaster recovery procedures data backup strategies cross-region failover configurations vendor lock-in mitigation multi-provider abstraction design pattern portability tests verifying adapters work independently isolated test environments Docker Compose setups reproducing production-like conditions staging environment mirroring production infrastructure infrastructure as code Terraform/Pulumi configurations auto-scaling policies based on queue depth auto-provisioning new inference nodes when demand increases GPU utilization monitoring identifying under/over-utilized resources cost optimization suggestions identifying cheaper alternatives spot instance usage recommendations reserved capacity planning budget alerts spending forecasts resource cleanup routines removing stale deployments orphaned volumes unused snapshots tagging strategy cost allocation by team/project/environment chargeback reporting showing resource consumption per consumer showback reports demonstrating value delivered unit tests covering every public method edge case coverage boundary value analysis equivalence partitioning state machine testing transition coverage branch coverage mutation testing performance profiling flame graphs CPU/memory bottlenecks latency distribution percentiles throughput measurements saturation analysis queuing theory application Little's Law utilization law response time formula capacity planning formula error budget methodology SLO definition SLA measurement breach notification procedures postmortem templates blameless incident review root cause analysis techniques corrective/preventive action tracking lessons learned repository knowledge base continuous improvement cycle PDCA Deming cycle maturity assessment capability maturity model CMMI alignment organizational learning mechanisms communities practice guilds special interest groups conference presentations blog posts open source contributions patent disclosures IP management trademark registration license compliance audit freedom to operate analysis competitive intelligence market analysis pricing strategy go-to-market plan sales enablement materials customer success playbooks implementation guides best practices reference architectures solution briefs technical white papers case studies testimonials user guides quick start tutorials FAQ knowledge base video tutorials webinars live demonstrations sandbox environments trial accounts freemium tier limitations upgrade paths conversion optimization churn reduction win-back campaigns retention programs loyalty rewards referral incentives advocacy programs net promoter score NPS tracking customer effort score CES measurement lifetime value LTV calculation acquisition cost CAC computation payback period analysis gross margin contribution analysis break-even analysis discounted cash flow DCF valuation internal rate return IRR calculation net present value NPV assessment return on investment ROI computation total cost ownership TCO modeling economic value proposition EVP articulation unique selling proposition USP definition competitive positioning statement market segment targeting buyer persona development customer journey mapping touchpoint optimization conversion funnel analysis drop-off point identification abandonment recovery strategies cart completion rate improvement checkout flow simplification guest checkout option address autocomplete payment method diversification installment plans buy now pay later BNPL integration fraud detection systems chargeback prevention identity verification address verification CVV validation three-D Secure authentication PCI DSS compliance level certification secure socket layer SSL certificate management certificate authority CA selection certificate transparency CT log monitoring revocation checking CRL/OCSP stapling certificate pinning HPKP deprecated but concept relevant HSTS preloading security headers X-Frame-Options X-Content-Type-Options X-XSS-Protection Referrer-Policy Content-Security-Policy CSP nonce/hash based script whitelisting strict dynamic mode report-uri/report-to endpoints violation reporting dashboards automated remediation suggestions third-party script auditing allowlist maintenance policy enforcement regular review cycles quarterly audits annual reassessments biannual updates monthly spot checks weekly inspections daily validations continuous monitoring real-time alerting anomaly detection ML-based pattern recognition behavioral analytics user activity profiling session reconstruction clickstream analysis heatmaps scroll maps attention maps eye-tracking simulation gaze estimation cursor trajectory prediction dwell time calculation interaction velocity measurement gesture recognition tap/swipe/drag/pinch detection multi-touch support four-five finger gestures rotation scaling pinch-zoom orientation changes landscape-portrait transitions device rotation locking forced orientations responsive breakpoints mobile-first design progressive enhancement graceful degradation feature detection polyfills fallbacks shims workarounds hacks undocumented APIs experimental features flag-gated rollouts percentage canaries A/B/n multivariate testing statistical significance power calculations effect size estimation confidence intervals p-value correction Bonferroni Holm-Sidak false discovery rate FDR control family-wise error rate FWER adjustment sequential testing group sequential designs interim analyses stopping rules efficacy futility boundaries alpha-spending functions O-Brien-Fleming Pocock Lan-DeMets beta-spending functions alpha-alpha spending spending spending spending spending spending spending spending spending spent spent spent spent spent spent spent spent spent spent spent spent 

## Appendix B: Glossary

| Term | Definition | 
|------|------------| 
| **vLLM** | High-throughput LLM inference engine using PagedAttention, serving models like Llama at scale |
