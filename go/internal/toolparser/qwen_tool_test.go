// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package toolparser

import (
	"encoding/json"
	"testing"
)

func TestQwenToolParserExtractsDelimiterWrappedXML(t *testing.T) {
	text := "before " + QwenToolCallStartDelimiter + `<function_name>execute_command</function_name><parameters>{"command":"ls -la"}</parameters>` + QwenToolCallEndDelimiter + " after"
	result := (&QwenToolParser{}).ExtractToolCalls(text)
	if !result.ToolsCalled || len(result.ToolCalls) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if result.Content != "before  after" {
		t.Fatalf("content = %q", result.Content)
	}
	call := result.ToolCalls[0]
	if call.Name != "execute_command" {
		t.Fatalf("name = %q", call.Name)
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
		t.Fatalf("args JSON = %q: %v", call.Arguments, err)
	}
	if args["command"] != "ls -la" {
		t.Fatalf("args = %#v", args)
	}
}

func TestQwenToolParserHandlesMultipleCallsAndMalformedParameters(t *testing.T) {
	text := QwenToolCallStartDelimiter + `<function_name>get_weather</function_name><parameters>{"city":"NYC"}</parameters>` + QwenToolCallEndDelimiter +
		QwenToolCallStartDelimiter + `<function_name>get_time</function_name><parameters>{bad json</parameters>` + QwenToolCallEndDelimiter
	result := (&QwenToolParser{}).ExtractToolCalls(text)
	if len(result.ToolCalls) != 2 {
		t.Fatalf("calls = %+v", result.ToolCalls)
	}
	if result.ToolCalls[0].Name != "get_weather" || result.ToolCalls[1].Name != "get_time" {
		t.Fatalf("calls = %+v", result.ToolCalls)
	}
	if result.ToolCalls[1].Arguments != "{}" {
		t.Fatalf("malformed args = %q", result.ToolCalls[1].Arguments)
	}
}
