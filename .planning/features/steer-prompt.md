# Feature Plan: Steer Prompt

> User attaches a prompt into the current turn loop — a per-turn instruction/context that steers the AI's behavior for just this turn, without modifying the permanent system prompt.

## 1. Problem Statement

When chatting with the AI, users often want to influence the model's behavior for a single turn — things like:
- "Be more concise and skip the preamble"
- "Focus on security review, don't change logic"
- "Use TypeScript only, no JavaScript"
- "Explain your reasoning step by step"
- "Follow the existing file's style exactly"
- Adding project-specific context that doesn't belong in the global system prompt

Currently, the only way to do this is to repeat it in the user input or modify the global system prompt. The "steer prompt" feature lets the user attach an instruction block that is **prepended to the conversation context** for a single turn, giving them explicit control over the AI's behavior.

## 2. Terminology

| Term | Definition |
|---|---|
| **Steer Prompt** | User-supplied, per-turn instruction text that is prepended to the conversation before the LLM request. Also called "turn instructions", "context prompt", or "sidecar prompt". |
| **Turn Loop** | The current active conversation turn — from `runChatTurn` through `RunTurn` and back. |
| **System Prompt** | The global, persistent system prompt assembled by `PromptBuilder` + context providers. Unchanged by steer prompts. |
| **Turn-Scoped Instructions** | The conceptual name for what the steer prompt becomes after it is injected. |

## 3. High-Level Design

```
User composes message + optional steer prompt
         │
         ▼
┌─ Flutter UI ──────────────────────────────────┐
│  MessageComposer with "Attach steer prompt"    │
│  toggle / inline section                        │
│                                                 │
│  [User message text]                            │
│  ──────────────────────────────────             │
│  ┌─ Steer prompt (collapsible) ──┐              │
│  │ Instructions / context...      │              │
│  └─────────────────────────────────┘             │
└─────────────────────────────────────────────────┘
         │
         ▼
┌─ Runtime API ─────────────────────────────────┐
│  streamTurn(input, ..., steerPrompt: string)   │
│                                                 │
│  turnRequest.steerPrompt  ──►  HTTP body        │
└───────────────────────────────────────────────┘
         │
         ▼
┌─ Go Backend ─────────────────────────────────┐
│  turnHandlers.turnRequest.steerPrompt          │
│       │                                        │
│       ▼                                        │
│  runChatTurn() ──► SubmitChat()                │
│       │                                        │
│       ▼                                        │
│  runTurnWithSteerPrompt()                      │
│       │                                        │
│       ▼                                        │
│  RunTurn(                                      │
│    userInput: "...",                            │
│    turnScopeInstructions: steerPrompt text      │
│  )                                             │
│       │                                        │
│       ▼                                        │
│  PromptBuilder.Build()                         │
│       → system prompt + [turn-scope section]   │
│       → user message                           │
│       → assistant history                      │
└───────────────────────────────────────────────┘
         │
         ▼
      LLM API call
         │
         ▼
    Response streamed back
```

## 4. Architecture Changes

### 4.1 Proto / gRPC Layer (new if using gRPC path)

Add `steer_prompt` to the turn request message:

```protobuf
message TurnRequest {
  string input = 1;
  optional string chat_id = 2;
  optional string workspace_root = 3;
  optional ChatModelRoute model_route = 4;
  repeated ChatAttachment attachments = 5;
  optional string turn_economy_mode = 6;
  optional string turn_mode = 7;
  optional string steer_prompt = 8;  // NEW
  optional ChatThinkingMode thinking_mode = 9;
  optional bool resume = 10;
  optional int64 after_seq = 11;
  optional bool dangerously_disable_sandbox = 12;
}
```

For HTTP/REST (already using JSON):

```json
{
  "input": "...",
  "chatId": "...",
  "workspaceRoot": "...",
  "modelRoute": {...},
  "attachments": [...],
  "turnEconomyMode": "",
  "turnMode": "",
  "steerPrompt": "Be concise, focus on security",  // NEW
  "thinkingMode": "general",
  "resume": false,
  "afterSeq": 0
}
```

### 4.2 Go Backend Changes

#### 4.2.1 `go/internal/webui/api_types.go`

Add `SteerPrompt` to `turnRequest`:

```go
type turnRequest struct {
    Input                     string           `json:"input"`
    ChatID                    string           `json:"chatId,omitempty"`
    WorkspaceRoot             string           `json:"workspaceRoot,omitempty"`
    ModelRoute                ChatModelRoute   `json:"modelRoute,omitempty"`
    Attachments               []ChatAttachment `json:"attachments,omitempty"`
    TurnEconomyMode           string           `json:"turnEconomyMode,omitempty"`
    TurnMode                  string           `json:"turnMode,omitempty"`
    SteerPrompt               string           `json:"steerPrompt,omitempty"`  // NEW
    DangerouslyDisableSandbox bool             `json:"dangerouslyDisableSandbox,omitempty"`
    Resume                    bool             `json:"resume,omitempty"`
    AfterSeq                  int64            `json:"afterSeq,omitempty"`
}
```

#### 4.2.2 `go/internal/webui/turn_handlers.go`

Modify `runChatTurn` to pass `SteerPrompt` through to `SubmitChat`:

```go
// In runChatTurn, pass steerPrompt to SubmitChat:
result, err := s.cfg.SubmitChat(
    turnCtx, chatID, workspaceRoot,
    req.Input, req.ModelRoute, req.Attachments,
    req.SteerPrompt,  // NEW
    emit,
)
```

Update the `SubmitChatFunc` signature:

```go
type SubmitChatFunc func(
    ctx context.Context,
    chatID string,
    workspaceRoot string,
    userInput string,
    modelRoute ChatModelRoute,
    attachments []ChatAttachment,
    steerPrompt string,  // NEW
    emit func(tui.BubbleREPLStreamEvent),
) (*tui.BubbleREPLSubmitResult, error)
```

Create a new helper function `runChatTurnWithSteerPrompt` that wraps the existing turn execution:

```go
// runChatTurnWithSteerPrompt wraps a turn with steer prompt injection.
// If steerPrompt is non-empty, it is prepended to the system prompt
// for this turn only, scoped with a markdown delimiter so the model
// understands it is turn-specific instructions.
func (s *Server) runChatTurnWithSteerPrompt(
    ctx context.Context,
    chatID string,
    workspaceRoot string,
    userInput string,
    modelRoute ChatModelRoute,
    attachments []ChatAttachment,
    steerPrompt string,
    emit func(tui.BubbleREPLStreamEvent),
) (*tui.BubbleREPLSubmitResult, error) {
    if strings.TrimSpace(steerPrompt) == "" {
        return s.cfg.SubmitChat(ctx, chatID, workspaceRoot, userInput, modelRoute, attachments, emit)
    }
    // Build an injected system prompt with the steer prompt prepended
    return s.runTurnWithInjectedSteer(ctx, chatID, workspaceRoot, userInput, steerPrompt, modelRoute, attachments, emit)
}
```

#### 4.2.3 `go/internal/prompt/builder.go`

Add turn-scope injection capability to `PromptBuilder`:

```go
// BuildWithTurnScope constructs a prompt that includes turn-scope
// instructions (the "steer prompt") in addition to the persistent system
// prompt and conversation messages.
func (b *PromptBuilder) BuildWithTurnScope(messages []Message, turnScopeInstructions string) (*PromptRequest, error) {
    system := b.systemPrompt
    if turnScopeInstructions != "" {
        system += "\n\n---\n\n## Turn-Scope Instructions\n" +
            "The following instructions apply ONLY to this turn. Do not persist them\n" +
            "across turns unless the user explicitly asks you to do so.\n\n" +
            strings.TrimSpace(turnScopeInstructions) + "\n"
    }
    return &PromptRequest{
        System:    system,
        Messages:  messages,
        MaxTokens: b.maxTokens,
    }, nil
}
```

#### 4.2.4 `go/internal/runtime/conversation.go`

Add `turnScopeInstructions` to `RunConfig` and `RunOption`:

```go
type RunConfig struct {
    SystemPrompt                     string
    TurnScopeInstructions            string  // NEW — steer prompt for this turn
    StreamCallback                   func(types.AssistantEvent)
    ProviderNoContentRecoveryHandler ProviderNoContentRecoveryHandler
}

// WithTurnScopeInstructions sets turn-scoped instructions for this turn.
func WithTurnScopeInstructions(instructions string) RunOption {
    return func(c *RunConfig) { c.TurnScopeInstructions = instructions }
}
```

Modify `RunTurn` to inject turn-scope instructions into the system prompt:

```go
// Inside RunTurn, before building the LLM request:
if runOpts.TurnScopeInstructions != "" {
    // The turn-scope instructions will be prepended to the system prompt
    // by the PromptBuilder when it constructs the request.
    r.session.TurnScopeInstructions = runOpts.TurnScopeInstructions
}
```

#### 4.2.5 Session state for turn-scope

Add to `go/internal/session/session.go`:

```go
// TurnScopeInstructions is the optional per-turn steer prompt that was
// attached to the current turn. It is cleared at the start of the next turn.
TurnScopeInstructions string `json:"turnScopeInstructions,omitempty"`
```

Add a setter on the session:

```go
func (s *Session) SetTurnScopeInstructions(text string) {
    if text == "" {
        s.TurnScopeInstructions = ""
        return
    }
    s.TurnScopeInstructions = strings.TrimSpace(text)
}
```

### 4.3 Flutter UI Changes

#### 4.3.1 `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart`

Add `steerPrompt` to `streamTurn`:

```dart
abstract interface class RuntimeTurnApiClient {
  Stream<RuntimeEvent> streamTurn(
    String input, {
    String? chatId,
    String? workspaceRoot,
    ChatModelRoute modelRoute = ChatModelRoute.empty,
    List<ChatAttachment> attachments = const [],
    String turnEconomyMode = '',
    String turnMode = '',
    String steerPrompt = '',  // NEW
    ChatThinkingMode thinkingMode = ChatThinkingMode.general,
    bool resume = false,
    int afterSeq = 0,
  });
  ...
}
```

Update the HTTP implementation in `TasteCodeApi`:

```dart
@override
Stream<RuntimeEvent> streamTurn(
  String input, {
  String? chatId,
  String? workspaceRoot,
  ChatModelRoute modelRoute = ChatModelRoute.empty,
  List<ChatAttachment> attachments = const [],
  String turnEconomyMode = '',
  String turnMode = '',
  String steerPrompt = '',  // NEW
  ChatThinkingMode thinkingMode = ChatThinkingMode.general,
  bool resume = false,
  int afterSeq = 0,
}) async* {
  final body = jsonEncode({
    'input': input,
    'chatId': chatId ?? '',
    'workspaceRoot': workspaceRoot ?? '',
    'modelRoute': modelRoute.toJson(),
    'attachments': attachments.map((a) => a.toJson()).toList(),
    'turnEconomyMode': turnEconomyMode,
    'turnMode': turnMode,
    'steerPrompt': steerPrompt,  // NEW
    'thinkingMode': thinkingMode.name,
    'resume': resume,
    'afterSeq': afterSeq,
    'dangerouslyDisableSandbox': false,
  });
  // ... existing HTTP streaming logic
}
```

Update the gRPC implementation in `TasteCodeGrpcApi`:

```dart
@override
Stream<RuntimeEvent> streamTurn(
  String input, {
  String? chatId,
  String? workspaceRoot,
  ChatModelRoute modelRoute = ChatModelRoute.empty,
  List<ChatAttachment> attachments = const [],
  String turnEconomyMode = '',
  String turnMode = '',
  String steerPrompt = '',  // NEW
  ChatThinkingMode thinkingMode = ChatThinkingMode.general,
  bool resume = false,
  int afterSeq = 0,
}) async* {
  final request = turnpb.StreamTurnRequest(
    input: input,
    chatId: chatId ?? '',
    workspaceRoot: workspaceRoot ?? '',
    modelRoute: _modelRouteToProto(modelRoute),
    attachments: attachments.map((a) => _attachmentToProto(a)).toList(),
    turnEconomyMode: turnEconomyMode,
    turnMode: turnMode,
    steerPrompt: steerPrompt,  // NEW
    thinkingMode: _thinkingModeToProto(thinkingMode),
    resume: resume,
    afterSeq: afterSeq,
  );
  // ... existing gRPC streaming logic
}
```

#### 4.3.2 Proto file update

Add to the turn proto definition:

```protobuf
message StreamTurnRequest {
  string input = 1;
  string chat_id = 2;
  string workspace_root = 3;
  ChatModelRoute model_route = 4;
  repeated ChatAttachment attachments = 5;
  string turn_economy_mode = 6;
  string turn_mode = 7;
  string steer_prompt = 8;  // NEW
  ChatThinkingMode thinking_mode = 9;
  bool resume = 10;
  int64 after_seq = 11;
  bool dangerously_disable_sandbox = 12;
}
```

Regenerate Dart protos:

```bash
cd clients/flutter/tastecode_ui && flutter pub run build_runner build --delete-conflicting-outputs
```

#### 4.3.3 Chat Message Composer UI

Create `clients/flutter/tastecode_ui/lib/src/ui/chat/message_composer.dart` (or extend existing):

```
┌─────────────────────────────────────────┐
│  User Message                          │
│  ┌───────────────────────────────────┐ │
│  │ Type your message...              │ │
│  │                                   │ │
│  └───────────────────────────────────┘ │
│                                          │
│  ┌─ Attach Steer Prompt ▼ ──────────┐  │
│  │ Instructions for this turn...     │  │
│  │                                   │  │
│  │ ───────────────────────────────── │  │
│  │ 💡 Tip: Be concise, focus on...   │  │
│  └───────────────────────────────────┘  │
│                                          │
│  [📎 Attach] [➤ Send]                  │
└─────────────────────────────────────────┘
```

Key UI elements:

```dart
class MessageComposerState extends State<MessageComposer> {
  final TextEditingController _messageController = TextEditingController();
  final TextEditingController _steerPromptController = TextEditingController();
  bool _showSteerPrompt = false;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        // Main message input
        ChatMessageInputField(
          controller: _messageController,
          onSend: _handleSubmit,
        ),
        
        // Steer prompt section (collapsible)
        AnimatedCrossFade(
          firstChild: SizedBox.shrink(),
          secondChild: SteerPromptInput(
            controller: _steerPromptController,
          ),
          crossFadeState: _showSteerPrompt
              ? CrossFadeState.showSecond
              : CrossFadeState.showFirst,
          duration: const Duration(milliseconds: 200),
        ),
        
        // Action bar
        Row(
          children: [
            IconButton(
              icon: const Icon(Icons.tune),
              onPressed: () => setState(() => _showSteerPrompt = !_showSteerPrompt),
            ),
            const Spacer(),
            IconButton(
              icon: const Icon(Icons.attach_file),
              onPressed: _attachFile,
            ),
            const Spacer(),
            FilledButton.icon(
              onPressed: _handleSubmit,
              icon: const Icon(Icons.send),
              label: const Text('Send'),
            ),
          ],
        ),
      ],
    );
  }

  Future<void> _handleSubmit() async {
    final message = _messageController.text.trim();
    if (message.isEmpty) return;
    
    final steerPrompt = _steerPromptController.text.trim();
    
    // Save steer prompt to recent prompts (persisted in settings)
    if (steerPrompt.isNotEmpty) {
      await _saveSteerPromptToHistory(steerPrompt);
    }
    
    await widget.onSend(
      message: message,
      steerPrompt: steerPrompt.isNotEmpty ? steerPrompt : null,
    );
    
    _messageController.clear();
    // Keep steer prompt for convenience (user can clear if desired)
  }
}

class SteerPromptInput extends StatelessWidget {
  final TextEditingController controller;
  
  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHighest,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: Theme.of(context).colorScheme.outlineVariant,
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.tune, 
                  color: Theme.of(context).colorScheme.secondary),
              const SizedBox(width: 8),
              Text(
                'Steer Prompt',
                style: Theme.of(context).textTheme.labelLarge,
              ),
              const Spacer(),
              Text(
                'Optional — influences this turn only',
                style: Theme.of(context).textTheme.bodySmall,
              ),
            ],
          ),
          const SizedBox(height: 8),
          TextField(
            controller: controller,
            maxLines: 4,
            minLines: 1,
            decoration: const InputDecoration(
              hintText: 'e.g. "Be concise", "Focus on security", "Use TypeScript"',
              border: InputBorder.none,
              contentPadding: EdgeInsets.all(8),
            ),
          ),
        ],
      ),
    );
  }
}
```

#### 4.3.4 Steer Prompt History

Users will want to reuse steer prompts. Persist recent steer prompts in local storage:

```dart
class SteerPromptStore {
  static const _key = 'tastecode_steer_prompts';
  static const _maxItems = 20;
  
  Future<List<String>> getRecent() async {
    final prefs = await SharedPreferences.getInstance();
    final json = prefs.getString(_key);
    if (json == null) return [];
    return (jsonDecode(json) as List).cast<String>();
  }
  
  Future<void> add(String prompt) async {
    var recent = await getRecent();
    recent = recent.where((p) => p != prompt).toList();
    recent.insert(0, prompt);
    if (recent.length > _maxItems) {
      recent = recent.sublist(0, _maxItems);
    }
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_key, jsonEncode(recent));
  }
  
  Future<void> remove(String prompt) async {
    var recent = await getRecent();
    recent.remove(prompt);
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString(_key, jsonEncode(recent));
  }
  
  Future<void> clear() async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove(_key);
  }
}
```

#### 4.3.5 Steer Prompt Quick Templates

Pre-populated common steer prompts as quick-access chips:

```dart
class SteerPromptTemplates {
  static const List<String> common = [
    'Be concise — skip the preamble and get straight to the answer.',
    'Focus on security review only. Do not change any logic.',
    'Use TypeScript only. No JavaScript.',
    'Explain your reasoning step by step before each tool call.',
    'Follow the existing file\'s style exactly.',
    'Review the code for potential bugs, edge cases, and improvements.',
    'Write tests first, then implementation.',
    'This is a refactor — do not change behavior.',
  ];
}
```

## 5. Data Flow (End-to-End)

### 5.1 Happy path

```
1. User types message "Fix the auth bug" + steer prompt "Focus on security, skip explanations"
2. Flutter sends POST /api/turn with { input: "Fix the auth bug", steerPrompt: "Focus on security..." }
3. Go backend receives turnRequest, extracts steerPrompt
4. SubmitChatFunc passes steerPrompt to runTurnWithSteerPrompt
5. PromptBuilder.BuildWithTurnScope() prepends turn-scope instructions to system prompt
6. LLM receives: [System Prompt + Turn-Scope] + [User Message] + [History]
7. LLM responds respecting the steer instructions
8. Response streamed back to Flutter
9. Turn-scope is cleared at the start of the next turn
```

### 5.2 Edge cases

| Scenario | Behavior |
|---|---|
| Empty steer prompt | No turn-scope injected; behaves identically to before |
| Steer prompt with only whitespace | Treated as empty; no injection |
| Very long steer prompt (>4K tokens) | Truncated with warning; still submitted |
| Steer prompt with markdown/formatting | Preserved as-is; model interprets normally |
| Multiple turns with steer prompts | Each turn's steer prompt is independent; cleared after turn completes |
| Resume turn with steer prompt | Steer prompt is ignored on resume; the original turn is continued |
| Concurrent turns | Each turn has its own steer prompt; no cross-contamination |

## 6. Implementation Phases

### Phase 1: Backend Core (Go) — ~2 hours

**Files to modify:**
- `go/internal/webui/api_types.go` — Add `SteerPrompt` to `turnRequest`
- `go/internal/webui/turn_handlers.go` — Pass steer prompt through `SubmitChat` → `SubmitChatFunc`
- `go/internal/prompt/builder.go` — Add `BuildWithTurnScope` method
- `go/internal/runtime/conversation.go` — Add `TurnScopeInstructions` to `RunConfig` and `RunOption`
- `go/internal/session/session.go` — Add `TurnScopeInstructions` field + setter

**Key code:**

```go
// turnRequest additions
type turnRequest struct {
    // ... existing fields ...
    SteerPrompt string `json:"steerPrompt,omitempty"`
}

// SubmitChatFunc signature update
type SubmitChatFunc func(
    ctx context.Context,
    chatID string,
    workspaceRoot string,
    userInput string,
    modelRoute ChatModelRoute,
    attachments []ChatAttachment,
    steerPrompt string,
    emit func(tui.BubbleREPLStreamEvent),
) (*tui.BubbleREPLSubmitResult, error)

// PromptBuilder addition
func (b *PromptBuilder) BuildWithTurnScope(messages []Message, turnScopeInstructions string) (*PromptRequest, error) {
    system := b.systemPrompt
    if strings.TrimSpace(turnScopeInstructions) != "" {
        system += "\n\n---\n\n## Turn-Scope Instructions\n" +
            "The following instructions apply ONLY to this turn. Do not persist them\n" +
            "across turns unless the user explicitly asks you to do so.\n\n" +
            strings.TrimSpace(turnScopeInstructions) + "\n"
    }
    return &PromptRequest{
        System:    system,
        Messages:  messages,
        MaxTokens: b.maxTokens,
    }, nil
}

// RunConfig additions
type RunConfig struct {
    SystemPrompt                      string
    TurnScopeInstructions             string
    StreamCallback                    func(types.AssistantEvent)
    ProviderNoContentRecoveryHandler  ProviderNoContentRecoveryHandler
}

func WithTurnScopeInstructions(instructions string) RunOption {
    return func(c *RunConfig) { c.TurnScopeInstructions = instructions }
}

// Session additions
func (s *Session) SetTurnScopeInstructions(text string) {
    if text == "" {
        s.TurnScopeInstructions = ""
        return
    }
    s.TurnScopeInstructions = strings.TrimSpace(text)
}
```

**Tests to add:**
- `go/internal/prompt/builder_test.go` — `TestBuildWithTurnScope` (empty, short, long, whitespace-only)
- `go/internal/runtime/conversation_test.go` — `TestRunTurnWithTurnScopeInstructions` (verifies system prompt contains steer text)
- `go/internal/webui/turn_handlers_test.go` — verify `SteerPrompt` is passed through

### Phase 2: Proto / gRPC Update — ~1 hour

**Files to modify:**
- Proto file (add `steer_prompt` field to `TurnRequest` / `StreamTurnRequest`)
- `clients/flutter/tastecode_ui/lib/src/generated/proto/...` — regenerate protos
- `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart` — gRPC path update

**Steps:**
1. Add `string steer_prompt = 8;` to the turn request proto message
2. Regenerate Dart protos: `cd clients/flutter/tastecode_ui && flutter pub run build_runner build --delete-conflicting-outputs`
3. Update `TasteCodeGrpcApi.streamTurn` to pass `steer_prompt`

### Phase 3: HTTP API Update — ~30 min

**Files to modify:**
- `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart` — HTTP path update

**Steps:**
1. Add `steerPrompt` parameter to `RuntimeTurnApiClient.streamTurn`
2. Update `TasteCodeApi.streamTurn` JSON body to include `steerPrompt`
3. Update the abstract interface

### Phase 4: Flutter UI — ~2 hours

**Files to create/modify:**
- `clients/flutter/tastecode_ui/lib/src/ui/chat/message_composer.dart` (new or extend existing)
- `clients/flutter/tastecode_ui/lib/src/ui/chat/steer_prompt_input.dart` (new)
- `clients/flutter/tastecode_ui/lib/src/data/steer_prompt_store.dart` (new)
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` (extend if needed)

**Key UI elements:**
1. `MessageComposer` — main input widget with steer prompt toggle
2. `SteerPromptInput` — collapsible steer prompt text field
3. `SteerPromptStore` — persistent store for recent steer prompts
4. Quick templates as chips above the steer prompt input

### Phase 5: Wire Up — ~1 hour

**Files to modify:**
- Chat screen / conversation view — pass steer prompt through to API client
- Any existing chat message sending functions

**Steps:**
1. Locate the chat screen that calls `streamTurn`
2. Add state for steer prompt text
3. Connect `MessageComposer` to the chat view
4. Pass `steerPrompt` from the composer to the API client call

### Phase 6: Testing & Polish — ~1 hour

1. Unit tests for `PromptBuilder.BuildWithTurnScope`
2. Integration test for the full HTTP → Go → LLM flow
3. UI smoke test for the Flutter composer
4. Verify no regression in existing turn behavior (empty steer prompt)
5. Test resume behavior — confirm steer prompt is ignored on resume

## 7. Validation Criteria

| # | Criterion | Verification |
|---|---|---|
| 1 | Empty steer prompt produces identical behavior to pre-feature | Same response, same logs, same flow |
| 2 | Non-empty steer prompt appears in the system prompt context | Check `turnLogTextPreview` or similar debug output |
| 3 | Steer prompt is turn-scoped (cleared next turn) | Two consecutive turns, only first has steer prompt effect |
| 4 | HTTP API accepts `steerPrompt` field | `curl` test with/without field |
| 5 | gRPC path also accepts steer prompt | Flutter gRPC mode test |
| 6 | Flutter UI renders steer prompt input correctly | Visual / widget test |
| 7 | Steer prompt history persists across sessions | Open app, add prompt, reopen app |
| 8 | Long steer prompts don't crash | 10K+ character input test |
| 9 | Resume ignores steer prompt | Send with steer, stop, resume — only original turn continues |
| 10 | No regression in existing tests | All existing tests pass |

## 8. Risks & Mitigations

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Proto regeneration breaks existing Dart code | Medium | High | Run full Flutter build after regeneration; add tests |
| Go backend breaking changes to `SubmitChatFunc` signature | High | Medium | Backward-compatible: default empty string = no change |
| Prompt builder token budget exceeded by steer prompt | Medium | Medium | Truncate at configurable limit; warn user |
| Session state threading complexity (turn-scope must clear per-turn) | Medium | High | Clear at start of `RunTurn`; add unit test |
| gRPC + HTTP parity issues | Medium | Low | Test both transport paths |
| UI regressions in chat composer | Low | Medium | Widget tests; visual regression check |

## 9. Future Enhancements (out of scope)

- **Steer prompt presets / saved templates** — user-defined named steer prompts
- **Steer prompt per-project defaults** — project-specific steer prompt configurations
- **Steer prompt history search** — find past steer prompts
- **Steer prompt suggested by AI** — AI suggests a steer prompt based on context
- **Steer prompt for batch operations** — apply steer prompt to multiple turns
- **Steer prompt templates marketplace** — share common steer prompts

## 10. Files Summary

| File | Action | Purpose |
|---|---|---|
| `go/internal/webui/api_types.go` | Modify | Add `SteerPrompt` to `turnRequest` |
| `go/internal/webui/turn_handlers.go` | Modify | Pass steer prompt through SubmitChat |
| `go/internal/prompt/builder.go` | Modify | Add `BuildWithTurnScope` |
| `go/internal/runtime/conversation.go` | Modify | Add `TurnScopeInstructions` to RunConfig |
| `go/internal/session/session.go` | Modify | Add `TurnScopeInstructions` field |
| Proto turn request message | Modify | Add `steer_prompt` field |
| `clients/flutter/tastecode_ui/lib/src/data/runtime_api_client.dart` | Modify | Add `steerPrompt` to streamTurn |
| `clients/flutter/tastecode_ui/lib/src/ui/chat/message_composer.dart` | Create | New composer with steer prompt |
| `clients/flutter/tastecode_ui/lib/src/ui/chat/steer_prompt_input.dart` | Create | New steer prompt input widget |
| `clients/flutter/tastecode_ui/lib/src/data/steer_prompt_store.dart` | Create | Persistent steer prompt history |
| `clients/flutter/tastecode_ui/lib/src/ui/chat/chat_screen.dart` | Modify | Wire up MessageComposer |