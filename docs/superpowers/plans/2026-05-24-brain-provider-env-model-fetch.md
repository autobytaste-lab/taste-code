# Brain Provider Env Model Fetch Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make Brain page and Provider Settings model fetching use the backend process environment variable named by `apiKeyEnv`, without requiring the UI to paste or store raw API keys.

**Architecture:** Flutter sends provider metadata, including `apiKeyEnv`, to the Go backend. The backend resolves the environment variable from its own process environment and applies the resolved key only to the model-list request. Missing environment variables produce clear secret-safe errors.

**Tech Stack:** Flutter/Dart UI, Go backend, Go unit tests, Flutter unit tests.

---

## File Structure

Expected modified/tested files:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart`
  - Carries `apiKeyEnv` in provider choice and model-fetch request DTOs.
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`
  - Brain/provider switch path fetches models with selected provider config.
- `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`
  - Manual/auto model fetch sends selected `apiKeyEnv`; does not require pasted key.
- `go/internal/webui/api_types.go`
  - Model-fetch request type accepts `apiKeyEnv`.
- `go/internal/webui/provider_handlers.go`
  - Model-fetch handler passes `apiKeyEnv` into provider/model suggestion flow.
- `go/internal/config/workspace_settings.go`
  - Provider choices preserve `apiKeyEnv`.
- `go/internal/api/model_suggestions.go`
  - Model suggestion/listing path resolves `apiKeyEnv`.
- `go/internal/api/client.go`
  - Provider API key logic uses resolved env key for request headers.
- Tests:
  - `go/internal/api/*_test.go`
  - `go/internal/webui/server_test.go` or provider handler test file
  - `go/internal/config/workspace_settings_test.go`
  - `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

---

### Task 1: Backend request type carries `apiKeyEnv`

**Files:**
- Modify: `go/internal/webui/api_types.go`
- Modify: `go/internal/webui/provider_handlers.go`
- Test: `go/internal/webui/server_test.go` or provider handler test file

- [ ] **Step 1: Add or confirm `apiKeyEnv` on the model-fetch request struct**

Expected shape:

```go
type providerModelFetchRequest struct {
    ID        string `json:"id"`
    Type      string `json:"type"`
    BaseURL   string `json:"baseUrl"`
    OpenAIAPI string `json:"openAIAPI"`
    Auth      string `json:"auth"`
    APIKeyEnv string `json:"apiKeyEnv"`
    Model     string `json:"model"`
}
```

- [ ] **Step 2: Ensure request handling forwards `APIKeyEnv`**

When building the model suggestion/provider request, include:

```go
APIKeyEnv: req.APIKeyEnv,
```

- [ ] **Step 3: Add a request decoding/forwarding test**

Use JSON containing:

```json
{
  "id": "openai",
  "type": "openai-compatible",
  "baseUrl": "https://api.openai.com/v1",
  "auth": "api_key",
  "apiKeyEnv": "OPENAI_API_KEY"
}
```

Assert the backend path receives or preserves `OPENAI_API_KEY`.

- [ ] **Step 4: Run webui tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui
```

Expected: PASS.

- [ ] **Step 5: Commit Task 1**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/webui/api_types.go /Users/dev/autobytaste/taste-code/go/internal/webui/provider_handlers.go go/internal/webui/*_test.go
git commit -m "feat: carry provider api key env in model fetch requests"
```

---

### Task 2: Backend resolves `apiKeyEnv` for model listing

**Files:**
- Modify: `go/internal/api/model_suggestions.go`
- Modify: `go/internal/api/client.go`
- Test: `go/internal/api/*_test.go`

- [ ] **Step 1: Add or reuse a helper that resolves provider API keys**

Expected helper behavior:

```go
func resolveProviderAPIKey(apiKey string, apiKeyEnv string) (string, error) {
    if strings.TrimSpace(apiKey) != "" {
        return strings.TrimSpace(apiKey), nil
    }

    envName := strings.TrimSpace(apiKeyEnv)
    if envName == "" {
        return "", nil
    }

    value := strings.TrimSpace(os.Getenv(envName))
    if value == "" {
        return "", fmt.Errorf("%s is not set in the TasteCode backend environment", envName)
    }

    return value, nil
}
```

- [ ] **Step 2: Use helper for model-listing requests where `auth == api_key`**

The resolved key is applied to request headers or provider client configuration only for the outgoing model-list call.

- [ ] **Step 3: Add success test**

```go
func TestResolveProviderAPIKeyUsesEnv(t *testing.T) {
    t.Setenv("OPENAI_API_KEY", "test-secret")

    key, err := resolveProviderAPIKey("", "OPENAI_API_KEY")
    if err != nil {
        t.Fatal(err)
    }
    if key != "test-secret" {
        t.Fatalf("expected env key, got %q", key)
    }
}
```

- [ ] **Step 4: Add missing-env test**

```go
func TestResolveProviderAPIKeyMissingEnvReturnsClearError(t *testing.T) {
    t.Setenv("OPENAI_API_KEY", "")

    _, err := resolveProviderAPIKey("", "OPENAI_API_KEY")
    if err == nil {
        t.Fatal("expected error")
    }
    if !strings.Contains(err.Error(), "OPENAI_API_KEY is not set in the TasteCode backend environment") {
        t.Fatalf("unexpected error: %v", err)
    }
}
```

- [ ] **Step 5: Run api tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/api
```

Expected: PASS.

- [ ] **Step 6: Commit Task 2**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/api/model_suggestions.go /Users/dev/autobytaste/taste-code/go/internal/api/client.go go/internal/api/*_test.go
git commit -m "feat: resolve provider api key env for model fetch"
```

---

### Task 3: Provider choices preserve `apiKeyEnv`

**Files:**
- Modify: `go/internal/config/workspace_settings.go`
- Test: `go/internal/config/workspace_settings_test.go`

- [ ] **Step 1: Confirm provider settings keep `apiKeyEnv`**

Expected field shape:

```go
APIKeyEnv string `json:"apiKeyEnv,omitempty"`
```

- [ ] **Step 2: Ensure provider choices returned to Flutter include `apiKeyEnv`**

When converting provider settings to choices, assign:

```go
APIKeyEnv: provider.APIKeyEnv,
```

- [ ] **Step 3: Add preservation test**

Use provider config with:

```json
{
  "providers": [
    {
      "id": "openai",
      "auth": "api_key",
      "apiKeyEnv": "OPENAI_API_KEY"
    }
  ]
}
```

Assert:

```go
if got.APIKeyEnv != "OPENAI_API_KEY" {
    t.Fatalf("expected apiKeyEnv OPENAI_API_KEY, got %q", got.APIKeyEnv)
}
```

- [ ] **Step 4: Run config tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/config
```

Expected: PASS.

- [ ] **Step 5: Commit Task 3**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings.go /Users/dev/autobytaste/taste-code/go/internal/config/workspace_settings_test.go
git commit -m "feat: preserve provider api key env in settings"
```

---

### Task 4: Flutter DTOs serialize `apiKeyEnv`

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Confirm `RuntimeProviderChoice` has `apiKeyEnv`**

Expected field:

```dart
final String apiKeyEnv;
```

- [ ] **Step 2: Confirm `RuntimeProviderChoice.fromJson` reads env key**

Expected parsing:

```dart
apiKeyEnv: _string(json['apiKeyEnv'] ?? json['api_key_env']),
```

- [ ] **Step 3: Confirm `RuntimeProviderModelFetchRequest.toJson()` includes env key and omits raw key when absent**

Expected serialization:

```dart
'apiKeyEnv': apiKeyEnv.trim(),
```

- [ ] **Step 4: Add serialization test**

```dart
test('RuntimeProviderModelFetchRequest serializes apiKeyEnv', () {
  final request = RuntimeProviderModelFetchRequest(
    id: 'openai',
    type: 'openai-compatible',
    baseUrl: 'https://api.openai.com/v1',
    auth: 'api_key',
    apiKeyEnv: 'OPENAI_API_KEY',
  );

  expect(request.toJson()['apiKeyEnv'], 'OPENAI_API_KEY');
  expect(request.toJson().containsKey('apiKey'), isFalse);
});
```

- [ ] **Step 5: Add provider choice parse test**

```dart
test('RuntimeProviderChoice parses apiKeyEnv', () {
  final choice = RuntimeProviderChoice.fromJson({
    'id': 'openai',
    'type': 'openai-compatible',
    'model': 'gpt-4o-mini',
    'baseUrl': 'https://api.openai.com/v1',
    'openAIAPI': '',
    'apiKeyEnv': 'OPENAI_API_KEY',
    'auth': 'api_key',
    'local': false,
    'conversationDisplay': 'codex',
  });

  expect(choice.apiKeyEnv, 'OPENAI_API_KEY');
});
```

- [ ] **Step 6: Run Flutter DTO tests**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit Task 4**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: serialize provider api key env in flutter model fetch"
```

---

### Task 5: Brain provider switch uses selected provider config

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart`

- [ ] **Step 1: Ensure provider switch fetches models with selected `RuntimeProviderChoice`**

Expected helper shape:

```dart
Future<List<String>> _fetchModelsForProviderChoice(
  RuntimeProviderChoice choice,
) async {
  if (choice.baseUrl.trim().isEmpty) {
    return _api.fetchProviderModels();
  }

  return _api.fetchProviderModelsForConfig(
    RuntimeProviderModelFetchRequest(
      id: choice.id,
      type: choice.type.trim().isEmpty
          ? 'openai-compatible'
          : choice.type,
      baseUrl: choice.baseUrl,
      openAIAPI: choice.openAIAPI,
      auth: choice.auth,
      apiKeyEnv: choice.apiKeyEnv,
      model: choice.model,
    ),
  );
}
```

- [ ] **Step 2: Ensure `_switchProvider` calls that helper after switching provider**

The selected choice, not default provider settings, must be used for the fetch.

- [ ] **Step 3: Ensure provider refresh does not clear fresh model choices**

`_loadProviders(refreshModels: false)` should not clear model choices after a provider switch fetched fresh models.

- [ ] **Step 4: Run Flutter analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only existing unrelated warnings.

- [ ] **Step 5: Commit Task 5**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/app/taste_code_home_settings.dart
git commit -m "feat: fetch brain provider models with selected provider config"
```

---

### Task 6: Provider Settings manual/auto fetch uses env metadata

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart`

- [ ] **Step 1: Ensure model fetch applies selected field changes before request creation**

Call:

```dart
_applySelectedFieldChanges();
```

before building the model-fetch request.

- [ ] **Step 2: Ensure fetch request uses current form values**

Expected request shape:

```dart
final models = await fetch(RuntimeProviderModelFetchRequest(
  id: provider.id,
  type: _selectedType.trim(),
  baseUrl: baseUrl,
  openAIAPI: provider.openAIAPI,
  auth: _selectedAuth.trim(),
  apiKeyEnv: _apiKeyEnvController.text.trim(),
  oauthProvider: provider.oauthProvider,
  oauthTokenEnv: provider.oauthTokenEnv,
  oauthTokenPath: provider.oauthTokenPath,
  model: provider.model,
));
```

- [ ] **Step 3: Confirm env-only model fetching does not require `_apiKeyController.text`**

No check should block fetch just because the raw API key field is empty when `apiKeyEnv` is set.

- [ ] **Step 4: Update `_modelFetchKey` to include env metadata**

The key should change when any of these change:

```dart
_selectedType.trim()
_selectedAuth.trim()
_effectiveBaseUrl(provider).trim()
_apiKeyEnvController.text.trim()
```

- [ ] **Step 5: Run Flutter analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: PASS or only existing unrelated warnings.

- [ ] **Step 6: Commit Task 6**

```bash
cd /Users/dev/autobytaste/taste-code
git add /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/provider_settings_panel.dart
git commit -m "feat: fetch provider settings models using api key env metadata"
```

---

### Task 7: End-to-end verification

**Files:**
- No required code changes unless tests reveal defects.

- [ ] **Step 1: Run targeted Go tests**

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/api ./internal/config ./internal/webui
```

Expected: PASS.

- [ ] **Step 2: Run targeted Flutter tests and analyzer**

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
flutter analyze
```

Expected: PASS or analyzer only existing unrelated warnings.

- [ ] **Step 3: Manual verification procedure**

```bash
export OPENAI_API_KEY="real-or-test-key"
```

Start TasteCode backend/UI, configure Provider with:

```text
auth: api_key
apiKeyEnv: OPENAI_API_KEY
baseUrl: https://api.openai.com/v1
```

Expected:
- Provider Settings “fetch models” works without pasted key.
- Brain page provider switch fetches models.
- No raw key appears in UI state, request logs, settings, or errors.

- [ ] **Step 4: Commit any final fixes**

```bash
cd /Users/dev/autobytaste/taste-code
git status --short
git add <changed-files>
git commit -m "test: verify provider env model fetching"
```
