# TasteCode Superpower Transformer Mode Completion Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Complete Transformer mode end-to-end so both CLI/TUI and Flutter `tastecode_ui` can start and observe the same Superpower Transformer workflow without GSD or a final manual spec-review gate.

**Architecture:** Preserve the existing runtime, gateway, plugin, and Flutter state contract. Fill the remaining completion gaps with tests first: plugin payload coverage, CLI activation/status coverage, Flutter API support for `mode`, and a Flutter Superpower panel affordance for starting Transformer mode with a requirement. Keep normal brainstorming behavior unchanged.

**Tech Stack:** Go runtime/command/gateway tests, Python unittest for bundled plugin tool, Flutter/Dart models and widget tests.

---

## File structure

- Modify: `go/internal/commands/slash_commands_test.go`
  - Add command-level tests proving Transformer subcommands activate runtime state and render Transformer status.
- Create: `go/plugins/superpower/tools/superpower_test.py`
  - Add subprocess tests for plugin `transformer`, `transform`, and `auto` workflow payloads.
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add optional `mode` to `TasteCodeApi.startProjectSuperpower` request bodies.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`
  - Convert the panel to a stateful widget with a Transformer requirement text field and start button when no workflow is active.
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Thread a new `onStartTransformerSuperpower(String requirement)` callback into `SuperpowerPanel`.
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Add `_startProjectTransformerSuperpower(String requirement)` and wire it into `ReviewPanel`.
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add API client request-body coverage for `mode: transformer`.
- Modify: `clients/flutter/tastecode_ui/test/superpower_panel_test.dart`
  - Add widget coverage for entering a Transformer requirement and invoking the callback.

Existing runtime/gateway/session tests already cover most state transitions. Do not refactor those paths unless a test fails.

---

### Task 1: Add CLI/TUI Transformer activation and status coverage

**Files:**
- Modify: `go/internal/commands/slash_commands_test.go`

- [ ] **Step 1: Add a failing command activation test**

Append this test after `TestSuperpowerRunBrainstormingActivatesRuntimeGate` in `go/internal/commands/slash_commands_test.go`:

```go
func TestSuperpowerTransformerActivatesRuntimeGate(t *testing.T) {
	workspace := t.TempDir()
	cfg := pluginpkg.NewManagerConfig(t.TempDir())
	cfg.BundledRoot = repoPluginsRoot(t)
	manager := pluginpkg.NewPluginManagerWithConfig(cfg)
	_, failures := manager.DiscoverConfigured()
	if len(failures) > 0 {
		t.Fatalf("discover bundled plugins failures: %+v", failures)
	}
	sess := session.New()
	rt := runtime.New(sess, nil)
	ctx := &CommandContext{
		CWD:           workspace,
		PluginManager: manager,
		ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
	}
	reg := NewCommandRegistry(ctx)

	out, err := reg.handleSuperpower(`transformer "build pairing recovery"`, ctx)
	if err != nil {
		t.Fatalf("handle transformer: %v", err)
	}
	if !strings.Contains(out, `"type": "superpower_transformer"`) {
		t.Fatalf("output missing transformer workflow: %s", out)
	}
	if !strings.Contains(out, "Do not use GSD") {
		t.Fatalf("output missing no-GSD policy: %s", out)
	}

	state := rt.SuperpowerState()
	if state.Skill != "brainstorming" || state.Mode != runtime.SuperpowerModeTransformer {
		t.Fatalf("unexpected transformer state: %+v", state)
	}
	if state.Requirement != "build pairing recovery" {
		t.Fatalf("requirement = %q", state.Requirement)
	}
	if !state.AutoClearSpecGate || state.WorkflowStage != runtime.SuperpowerStageSpec {
		t.Fatalf("transformer metadata missing: %+v", state)
	}
	if !state.Blocked || state.NextRequired != string(runtime.MilestoneContextExplored) {
		t.Fatalf("gate should start blocked at context exploration: %+v", state)
	}
}
```

- [ ] **Step 2: Add alias activation coverage**

Append this test after the previous test:

```go
func TestSuperpowerTransformerAliasActivation(t *testing.T) {
	for _, action := range []string{"transform", "auto"} {
		t.Run(action, func(t *testing.T) {
			workspace := t.TempDir()
			cfg := pluginpkg.NewManagerConfig(t.TempDir())
			cfg.BundledRoot = repoPluginsRoot(t)
			manager := pluginpkg.NewPluginManagerWithConfig(cfg)
			_, failures := manager.DiscoverConfigured()
			if len(failures) > 0 {
				t.Fatalf("discover bundled plugins failures: %+v", failures)
			}
			sess := session.New()
			rt := runtime.New(sess, nil)
			ctx := &CommandContext{
				CWD:           workspace,
				PluginManager: manager,
				ActiveRuntime: func() *runtime.ConversationRuntime { return rt },
			}
			reg := NewCommandRegistry(ctx)

			_, err := reg.handleSuperpower(action+` "build pairing recovery"`, ctx)
			if err != nil {
				t.Fatalf("handle %s: %v", action, err)
			}
			state := rt.SuperpowerState()
			if state.Mode != runtime.SuperpowerModeTransformer || state.Requirement != "build pairing recovery" {
				t.Fatalf("unexpected state for %s: %+v", action, state)
			}
		})
	}
}
```

- [ ] **Step 3: Add status rendering coverage**

Append this test after `TestSuperpowerStatusRendersActiveGate`:

```go
func TestSuperpowerStatusRendersTransformerMetadata(t *testing.T) {
	sess := session.New()
	rt := runtime.New(sess, nil)
	rt.SetSuperpowerState(runtime.NewTransformerSuperpowerState("build pairing recovery"))
	ctx := &CommandContext{ActiveRuntime: func() *runtime.ConversationRuntime { return rt }}
	reg := NewCommandRegistry(ctx)

	out, err := reg.handleSuperpower("status", ctx)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, want := range []string{
		"Superpower: brainstorming · gate active",
		"Mode: transformer",
		"Stage: spec",
		"Requirement: build pairing recovery",
		"Next required: context_explored",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("status missing %q:\n%s", want, out)
		}
	}
}
```

- [ ] **Step 4: Run the command tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestSuperpowerTransformerActivatesRuntimeGate|TestSuperpowerTransformerAliasActivation|TestSuperpowerStatusRendersTransformerMetadata' -count=1
```

Expected before implementation: any missing command behavior fails. If these tests already pass, keep them as regression coverage.

- [ ] **Step 5: Fix command behavior if needed**

If the tests fail, update `go/internal/commands/slash_commands.go` so `handleSuperpower` activates Transformer state for `transformer`, `transform`, and `auto` after successful plugin execution:

```go
if ctx != nil && ctx.ActiveRuntime != nil {
	if requirement, ok := superpowerRunActivatesTransformer(args); ok {
		if rt := ctx.ActiveRuntime(); rt != nil {
			rt.SetSuperpowerState(runtime.NewTransformerSuperpowerState(requirement))
		}
	} else if superpowerRunActivatesBrainstorming(args) {
		if rt := ctx.ActiveRuntime(); rt != nil {
			rt.SetSuperpowerState(runtime.NewBundledBrainstormingSuperpowerState())
		}
	}
}
```

Ensure `renderSuperpowerStatus` includes `Mode`, `Stage`, and `Requirement` when those fields are present.

- [ ] **Step 6: Re-run command tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run 'TestSuperpowerTransformerActivatesRuntimeGate|TestSuperpowerTransformerAliasActivation|TestSuperpowerStatusRendersTransformerMetadata' -count=1
```

Expected: PASS.

- [ ] **Step 7: Commit command coverage**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/internal/commands/slash_commands.go go/internal/commands/slash_commands_test.go
git commit -m "test: cover superpower transformer command activation"
```

---

### Task 2: Add bundled plugin Transformer payload tests

**Files:**
- Create: `go/plugins/superpower/tools/superpower_test.py`

- [ ] **Step 1: Create failing Python plugin tests**

Create `go/plugins/superpower/tools/superpower_test.py` with this content:

```python
#!/usr/bin/env python3
from __future__ import annotations

import json
import subprocess
import sys
import unittest
from pathlib import Path


TOOL = Path(__file__).with_name("superpower.py")


def run_tool(payload: dict) -> dict:
    proc = subprocess.run(
        [sys.executable, str(TOOL)],
        input=json.dumps(payload),
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if proc.returncode != 0:
        raise AssertionError(f"tool failed: stdout={proc.stdout!r} stderr={proc.stderr!r}")
    return json.loads(proc.stdout)


class SuperpowerTransformerWorkflowTest(unittest.TestCase):
    def test_transformer_workflow_payload(self) -> None:
        result = run_tool({"action": "transformer", "args": "build pairing recovery"})
        self.assertTrue(result["ok"])
        workflow = result["workflow"]
        self.assertEqual(workflow["type"], "superpower_transformer")
        self.assertEqual(workflow["mode"], "transformer")
        self.assertEqual(workflow["requirement"], "build pairing recovery")
        self.assertTrue(workflow["auto_clear_spec_gate"])
        self.assertIn("brainstorming", workflow["skills"])
        self.assertIn("writing-plans", workflow["skills"])
        self.assertFalse(workflow["policy"]["use_gsd"])
        self.assertFalse(workflow["policy"]["ask_user_for_final_spec_review"])
        self.assertTrue(workflow["policy"]["ask_user_for_blockers_only"])
        self.assertTrue(workflow["policy"]["verification_required"])
        self.assertIn("Do not use GSD", workflow["prompt"])
        self.assertIn("build pairing recovery", workflow["prompt"])

    def test_transformer_aliases_match_mode_and_policy(self) -> None:
        for action in ("transform", "auto"):
            with self.subTest(action=action):
                workflow = run_tool({"action": action, "args": "fix flaky login"})["workflow"]
                self.assertEqual(workflow["type"], "superpower_transformer")
                self.assertEqual(workflow["mode"], "transformer")
                self.assertEqual(workflow["requirement"], "fix flaky login")
                self.assertFalse(workflow["policy"]["use_gsd"])
                self.assertTrue(workflow["policy"]["verification_required"])

    def test_missing_requirement_stays_safe(self) -> None:
        workflow = run_tool({"action": "transformer"})["workflow"]
        self.assertEqual(workflow["type"], "superpower_transformer")
        self.assertEqual(workflow["mode"], "transformer")
        self.assertEqual(workflow["requirement"], "")
        self.assertIn("[missing requirement]", workflow["prompt"])
        self.assertIn("Ask the user only for clarification blockers", workflow["prompt"])


if __name__ == "__main__":
    unittest.main()
```

- [ ] **Step 2: Run the plugin tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
python3 /Users/dev/autobytaste/taste-code/go/plugins/superpower/tools/superpower_test.py
```

Expected before implementation: FAIL if the plugin does not emit the required Transformer workflow payload or safe missing-requirement prompt.

- [ ] **Step 3: Fix plugin payload if needed**

If tests fail, update `go/plugins/superpower/tools/superpower.py` so `transformer_workflow(args)` returns this shape:

```python
return {
    "type": "superpower_transformer",
    "requirement": requirement,
    "mode": "transformer",
    "auto_clear_spec_gate": True,
    "skills": TRANSFORMER_SKILLS,
    "policy": {
        "use_gsd": False,
        "ask_user_for_final_spec_review": False,
        "ask_user_for_blockers_only": True,
        "verification_required": True,
    },
    "prompt": prompt,
}
```

Ensure `main()` routes all three actions:

```python
elif action in {"transformer", "transform", "auto"}:
    ok({"workflow": transformer_workflow(str(data.get("args") or data.get("objective") or data.get("requirement") or ""))})
```

- [ ] **Step 4: Re-run plugin tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
python3 /Users/dev/autobytaste/taste-code/go/plugins/superpower/tools/superpower_test.py
```

Expected: PASS.

- [ ] **Step 5: Commit plugin coverage**

```bash
cd /Users/dev/autobytaste/taste-code
git add go/plugins/superpower/tools/superpower.py go/plugins/superpower/tools/superpower_test.py
git commit -m "test: cover superpower transformer plugin payload"
```

---

### Task 3: Add Flutter API support for starting Transformer mode

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] **Step 1: Add a failing API request-body test**

Append this test near the other `TasteCodeApi` tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

```dart
test('TasteCodeApi.startProjectSuperpower can request transformer mode', () async {
  final requests = <http.Request>[];
  final client = _RecordingClient((request) async {
    requests.add(request);
    return http.Response(
      jsonEncode({
        'project_id': 'proj-1',
        'active': true,
        'skill': 'brainstorming',
        'mode': 'transformer',
        'requirement': 'build pairing recovery',
        'auto_clear_spec_gate': true,
        'workflow_stage': 'spec',
        'status': 'active',
        'blocked': true,
        'next_required': 'context_explored',
        'milestones': {'context_explored': false},
        'available_actions': [],
      }),
      201,
    );
  });
  final api = TasteCodeApi(baseUrl: 'http://localhost:8765', client: client);

  final state = await api.startProjectSuperpower(
    'proj-1',
    skill: 'brainstorming',
    args: 'build pairing recovery',
    mode: 'transformer',
  );

  expect(state.isTransformer, isTrue);
  expect(state.requirement, 'build pairing recovery');
  expect(requests, hasLength(1));
  expect(requests.single.url.path, '/api/gateway/projects/proj-1/superpower/start');
  expect(jsonDecode(requests.single.body), {
    'skill': 'brainstorming',
    'args': 'build pairing recovery',
    'mode': 'transformer',
  });
});
```

If `_RecordingClient` does not exist in the file, add this helper near the bottom of `runtime_models_test.dart`:

```dart
class _RecordingClient extends http.BaseClient {
  _RecordingClient(this.handler);

  final Future<http.Response> Function(http.Request request) handler;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final finalized = request.finalize();
    final bytes = await finalized.toBytes();
    final copied = http.Request(request.method, request.url)
      ..headers.addAll(request.headers)
      ..bodyBytes = bytes;
    final response = await handler(copied);
    return http.StreamedResponse(
      Stream<List<int>>.value(response.bodyBytes),
      response.statusCode,
      headers: response.headers,
      request: request,
      reasonPhrase: response.reasonPhrase,
    );
  }
}
```

- [ ] **Step 2: Run the focused Flutter test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart --plain-name 'TasteCodeApi.startProjectSuperpower can request transformer mode'
```

Expected before implementation: FAIL because `startProjectSuperpower` does not accept a `mode` parameter.

- [ ] **Step 3: Add optional mode to the API method**

In `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, replace `startProjectSuperpower` with:

```dart
  Future<ProjectSuperpowerState> startProjectSuperpower(
    String projectId, {
    String skill = 'brainstorming',
    String args = '',
    String mode = '',
  }) async {
    final body = <String, String>{'skill': skill, 'args': args};
    if (mode.trim().isNotEmpty) {
      body['mode'] = mode.trim();
    }
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/superpower/start',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectSuperpowerState.fromJson(jsonDecode(response.body));
  }
```

- [ ] **Step 4: Re-run the focused Flutter test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart --plain-name 'TasteCodeApi.startProjectSuperpower can request transformer mode'
```

Expected: PASS.

- [ ] **Step 5: Commit Flutter API support**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart clients/flutter/tastecode_ui/test/runtime_models_test.dart
git commit -m "feat: allow ui to start transformer superpower mode"
```

---

### Task 4: Add Flutter Superpower panel Transformer start affordance

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`
- Modify: `clients/flutter/tastecode_ui/test/superpower_panel_test.dart`

- [ ] **Step 1: Add a failing widget test for Transformer start**

Append this test to `clients/flutter/tastecode_ui/test/superpower_panel_test.dart`:

```dart
testWidgets('Superpower panel starts transformer mode with requirement',
    (tester) async {
  const state = ProjectSuperpowerState.inactive();
  var startedRequirement = '';

  await tester.pumpWidget(MaterialApp(
    home: Scaffold(
      body: SuperpowerPanel(
        state: state,
        connected: true,
        busy: false,
        onStart: () async {},
        onStartTransformer: (requirement) async {
          startedRequirement = requirement;
        },
        onRequestMilestone: (_) async {},
        onApprove: () async {},
        onRefresh: () async {},
      ),
    ),
  ));

  expect(find.text('Start brainstorming'), findsOneWidget);
  expect(find.text('Start Transformer mode'), findsOneWidget);
  await tester.enterText(
    find.byKey(const ValueKey('superpower-transformer-requirement')),
    'build pairing recovery',
  );
  await tester.tap(find.text('Start Transformer mode'));
  await tester.pump();

  expect(startedRequirement, 'build pairing recovery');
});
```

Update the existing two `SuperpowerPanel` test constructions to include:

```dart
onStartTransformer: (_) async {},
```

- [ ] **Step 2: Run the failing widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_panel_test.dart --plain-name 'Superpower panel starts transformer mode with requirement'
```

Expected before implementation: FAIL because `SuperpowerPanel` does not have `onStartTransformer` and no Transformer input/button exists.

- [ ] **Step 3: Convert `SuperpowerPanel` to a stateful widget**

In `clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart`, replace the class header and fields with:

```dart
class SuperpowerPanel extends StatefulWidget {
  const SuperpowerPanel({
    super.key,
    required this.state,
    required this.connected,
    required this.busy,
    required this.onStart,
    required this.onStartTransformer,
    required this.onRequestMilestone,
    required this.onApprove,
    required this.onRefresh,
  });

  final ProjectSuperpowerState state;
  final bool connected;
  final bool busy;
  final Future<void> Function() onStart;
  final Future<void> Function(String requirement) onStartTransformer;
  final Future<void> Function(String milestone) onRequestMilestone;
  final Future<void> Function() onApprove;
  final Future<void> Function() onRefresh;

  static const milestoneLabels = <String, String>{
    'context_explored': 'Context explored',
    'visual_companion_decided': 'Visual companion decided',
    'clarifying_questions_complete': 'Clarifying questions complete',
    'approaches_proposed': 'Approaches proposed',
    'design_approved': 'Design approved',
    'spec_written': 'Spec written',
    'spec_committed': 'Spec committed',
    'spec_self_reviewed': 'Spec self-reviewed',
    'user_review_approved': 'User review approved',
    'writing_plans_ready': 'Writing plans ready',
  };

  @override
  State<SuperpowerPanel> createState() => _SuperpowerPanelState();
}

class _SuperpowerPanelState extends State<SuperpowerPanel> {
  final TextEditingController _transformerRequirementController =
      TextEditingController();

  @override
  void dispose() {
    _transformerRequirementController.dispose();
    super.dispose();
  }
```

Inside `_SuperpowerPanelState`, change all references:

- `state` to `widget.state`
- `connected` to `widget.connected`
- `busy` to `widget.busy`
- `onStart` to `widget.onStart`
- `onRequestMilestone` to `widget.onRequestMilestone`
- `onApprove` to `widget.onApprove`
- `onRefresh` to `widget.onRefresh`
- `_milestoneLabels` to `SuperpowerPanel.milestoneLabels`

- [ ] **Step 4: Replace `_startCard` with brainstorming and Transformer controls**

Replace `_startCard()` with:

```dart
  Widget _startCard() {
    final canStartTransformer =
        !widget.busy && _transformerRequirementController.text.trim().isNotEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ElevatedButton.icon(
          onPressed: widget.busy ? null : () => unawaited(widget.onStart()),
          icon: const Icon(Icons.play_arrow),
          label: const Text('Start brainstorming'),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const ValueKey('superpower-transformer-requirement'),
          controller: _transformerRequirementController,
          enabled: !widget.busy,
          minLines: 1,
          maxLines: 3,
          style: const TextStyle(color: _text, fontSize: 13),
          decoration: const InputDecoration(
            labelText: 'Transformer requirement',
            hintText: 'Describe what Transformer mode should build',
            border: OutlineInputBorder(),
          ),
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 8),
        OutlinedButton.icon(
          onPressed: canStartTransformer
              ? () => unawaited(widget.onStartTransformer(
                    _transformerRequirementController.text.trim(),
                  ))
              : null,
          icon: const Icon(Icons.auto_awesome),
          label: const Text('Start Transformer mode'),
        ),
      ],
    );
  }
```

- [ ] **Step 5: Re-run the widget test**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_panel_test.dart --plain-name 'Superpower panel starts transformer mode with requirement'
```

Expected: PASS.

- [ ] **Step 6: Run all Superpower panel widget tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_panel_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit panel affordance**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/src/components/superpower_panel.dart clients/flutter/tastecode_ui/test/superpower_panel_test.dart
git commit -m "feat: add transformer start control to superpower panel"
```

---

### Task 5: Wire Flutter Transformer start through ReviewPanel and main app state

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`

- [ ] **Step 1: Add callback field to ReviewPanel**

In `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, update the `ReviewPanel` constructor to require a new callback after `onStartSuperpower`:

```dart
    required this.onStartSuperpower,
    required this.onStartTransformerSuperpower,
```

Add the field near the existing Superpower callbacks:

```dart
  final Future<void> Function() onStartSuperpower;
  final Future<void> Function(String requirement) onStartTransformerSuperpower;
```

- [ ] **Step 2: Pass the callback to `SuperpowerPanel`**

In the `SuperpowerPanel(` construction in `review_panel.dart`, add:

```dart
                                onStartTransformer:
                                    onStartTransformerSuperpower,
```

Keep the existing `onStart: onStartSuperpower` unchanged.

- [ ] **Step 3: Add main app Transformer start method**

In `clients/flutter/tastecode_ui/lib/main.dart`, add this method immediately after `_startProjectSuperpower()`:

```dart
  Future<void> _startProjectTransformerSuperpower(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty || trimmedRequirement.isEmpty) {
      return;
    }
    setState(() => _superpowerBusy = true);
    try {
      final state = await _api.startProjectSuperpower(
        projectID,
        skill: 'brainstorming',
        args: trimmedRequirement,
        mode: 'transformer',
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _rightPanelVisible = true;
        _superpowerTabOpen = true;
        _reviewMode = ReviewPanelMode.superpower;
        _applyProjectSuperpowerState(state);
      });
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_transformer_start_failed',
          message: 'Transformer mode start failed',
        );
      });
    } finally {
      if (mounted) {
        setState(() => _superpowerBusy = false);
      }
    }
  }
```

- [ ] **Step 4: Wire main app into ReviewPanel**

In the `_buildReviewPanel()` `ReviewPanel(` call in `main.dart`, add:

```dart
      onStartTransformerSuperpower: _startProjectTransformerSuperpower,
```

Place it immediately after:

```dart
      onStartSuperpower: _startProjectSuperpower,
```

- [ ] **Step 5: Run static analysis for changed Flutter files**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no analyzer errors from the new callback wiring.

- [ ] **Step 6: Run Superpower Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_panel_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit Flutter wiring**

```bash
cd /Users/dev/autobytaste/taste-code
git add clients/flutter/tastecode_ui/lib/main.dart clients/flutter/tastecode_ui/lib/src/components/review_panel.dart
git commit -m "feat: wire transformer mode start in flutter ui"
```

---

### Task 6: Run end-to-end regression tests and fix completion gaps

**Files:**
- Modify only files needed by failing tests.

- [ ] **Step 1: Run Go Transformer-related tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/session ./internal/commands ./internal/gateway -run 'Superpower|Transformer|transformer' -count=1
```

Expected: PASS.

- [ ] **Step 2: Run bundled plugin tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
python3 /Users/dev/autobytaste/taste-code/go/plugins/superpower/tools/superpower_test.py
```

Expected: PASS.

- [ ] **Step 3: Run Flutter Superpower tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/runtime_models_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_panel_test.dart /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/superpower_state_lifecycle_test.dart
```

Expected: PASS.

- [ ] **Step 4: Run full Go tests for touched packages**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/runtime ./internal/session ./internal/commands ./internal/gateway ./internal/webui -count=1
```

Expected: PASS.

- [ ] **Step 5: Run Flutter analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter analyze
```

Expected: no analyzer errors.

- [ ] **Step 6: Manually smoke-test CLI/TUI command output**

Run the command test path instead of starting a live user workflow:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/commands -run TestSuperpowerTransformerActivatesRuntimeGate -count=1 -v
```

Expected output includes `PASS: TestSuperpowerTransformerActivatesRuntimeGate`.

- [ ] **Step 7: Inspect final diff for unrelated changes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code
git diff --stat
git diff --name-only
```

Expected: changes are limited to Transformer completion files and pre-existing working-tree changes that were intentionally preserved.

- [ ] **Step 8: Commit final fixes if any were needed**

If Task 6 required additional fixes, commit them:

```bash
cd /Users/dev/autobytaste/taste-code
git add go clients/flutter/tastecode_ui
git commit -m "fix: complete superpower transformer mode regressions"
```

If there were no additional fixes, do not create an empty commit.

---

## Self-review notes

- Spec coverage: the plan covers CLI/TUI start/status, plugin payload, Flutter API start support, Flutter UI start/status affordance, shared gateway/runtime state through existing tests, normal brainstorming regression through existing tests, and no-GSD policy through plugin tests.
- Placeholder scan: no TBD/TODO/fill-in-later steps are present.
- Type consistency: the plan uses existing `ProjectSuperpowerState`, `TasteCodeApi.startProjectSuperpower`, `SuperpowerPanel`, `ReviewPanel`, and `runtime.NewTransformerSuperpowerState` names. New callback names are consistent across panel, review panel, and main app wiring.
