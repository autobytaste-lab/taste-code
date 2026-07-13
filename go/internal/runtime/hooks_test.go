// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"strings"
	"testing"
)

// TestShellHookRunnerProvidesRustStyleHookEnvironmentAndPayload verifies the behavior covered
// by shell hook runner provides rust style hook environment and payload.
func TestShellHookRunnerProvidesRustStyleHookEnvironmentAndPayload(t *testing.T) {
	runner := NewShellHookRunner([]HookConfig{{
		On: "pre_tool_use",
		Command: `payload=$(cat)
case "$payload" in
  *'"hook_event_name":"PreToolUse"'*) ;;
  *) printf 'missing event: %s' "$payload" >&2; exit 1 ;;
esac
case "$payload" in
  *'"tool_input_json"'*) ;;
  *) printf 'missing input json: %s' "$payload" >&2; exit 1 ;;
esac
printf '%s|%s|%s' "$HOOK_EVENT" "$HOOK_TOOL_NAME" "$HOOK_TOOL_IS_ERROR"`,
	}})

	result := runner.RunPreToolUse("bash", `{"command":"git status"}`, NewHookAbortSignal())
	if result.Fail || result.Deny {
		t.Fatalf("hook should pass: %#v", result)
	}
	if len(result.Messages) != 1 || result.Messages[0] != "PreToolUse|bash|0" {
		t.Fatalf("unexpected hook messages: %#v", result.Messages)
	}
}

// TestShellHookRunnerDenyUsesStdoutMessage verifies the behavior covered by shell hook runner
// deny uses stdout message.
func TestShellHookRunnerDenyUsesStdoutMessage(t *testing.T) {
	runner := NewShellHookRunner([]HookConfig{{
		On:      "post_tool_use_failure",
		Command: `printf 'blocked by plugin hook'; exit 2`,
	}})

	result := runner.RunPostToolUseFailure("bash", `{"command":"rm -rf tmp"}`, "failed", NewHookAbortSignal())
	if !result.Deny || result.Fail {
		t.Fatalf("hook should deny without failing: %#v", result)
	}
	if len(result.Messages) != 1 || !strings.Contains(result.Messages[0], "blocked by plugin hook") {
		t.Fatalf("deny should surface stdout message: %#v", result.Messages)
	}
}
