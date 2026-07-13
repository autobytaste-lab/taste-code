// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// backupIDFromPath implements the backup id from path operation.
func backupIDFromPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// uint32FromNonNegativeInt implements the uint 32 from non negative int operation.
func uint32FromNonNegativeInt(value int) uint32 {
	if value <= 0 {
		return 0
	}
	asUint := uint64(value)
	maxUint32 := uint64(^uint32(0))
	if asUint > maxUint32 {
		return ^uint32(0)
	}
	return uint32(asUint)
}

// estimateTextTokens implements the estimate text tokens operation.
func estimateTextTokens(charCount int) int {
	if charCount <= 0 {
		return 0
	}
	return charCount/4 + 1
}

// saturatingAddUint32 implements the saturating add uint 32 operation.
func saturatingAddUint32(a, b uint32) uint32 {
	sum := uint64(a) + uint64(b)
	if sum > uint64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(sum)
}

// maxUint32 implements the max uint 32 operation.
func maxUint32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}

// assistantSummaryTexts implements the assistant summary texts operation.
func assistantSummaryTexts(summary *types.TurnSummary) []string {
	if summary == nil {
		return nil
	}
	texts := make([]string, 0, len(summary.AssistantMessages))
	for _, msg := range summary.AssistantMessages {
		text := strings.TrimRight(msg.TextContent(), "\n")
		if strings.TrimSpace(text) != "" {
			texts = append(texts, text)
		}
	}
	return texts
}

// unstreamedAssistantOutput implements the unstreamed assistant output operation.
func unstreamedAssistantOutput(summaryTexts []string, streamedTexts []string) string {
	used := make([]bool, len(streamedTexts))
	var out strings.Builder
	for _, text := range summaryTexts {
		if assistantTextWasStreamed(text, streamedTexts, used) {
			continue
		}
		text = unstreamedAssistantTextSuffix(text, streamedTexts)
		if strings.TrimSpace(text) == "" {
			continue
		}
		out.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			out.WriteString("\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}

// assistantTextWasStreamed implements the assistant text was streamed operation.
func assistantTextWasStreamed(text string, streamedTexts []string, used []bool) bool {
	target := normalizeAssistantTextForMatch(text)
	if target == "" {
		return true
	}
	for i, streamed := range streamedTexts {
		if used[i] || normalizeAssistantTextForMatch(streamed) != target {
			continue
		}
		used[i] = true
		return true
	}
	for start := range streamedTexts {
		if used[start] {
			continue
		}
		var combined strings.Builder
		matched := false
		for end := start; end < len(streamedTexts); end++ {
			if used[end] {
				break
			}
			combined.WriteString(streamedTexts[end])
			current := normalizeAssistantTextForMatch(combined.String())
			if current == "" {
				continue
			}
			if current == target {
				for i := start; i <= end; i++ {
					used[i] = true
				}
				matched = true
				break
			}
			if !assistantTextMatchCouldStillGrow(current, target) {
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// assistantTextMatchCouldStillGrow implements the assistant text match could still grow operation.
func assistantTextMatchCouldStillGrow(current string, target string) bool {
	if current == "" || target == "" {
		return true
	}
	return strings.HasPrefix(target, current)
}

// unstreamedAssistantTextSuffix returns only the genuinely new tail of a final
// assistant summary when the provider repeats text that already arrived through
// stream deltas. Some OpenAI-compatible/vLLM servers include the full assistant
// message in the terminal summary even after streaming the same prefix; without
// this guard the web UI appends that full summary and visually duplicates the
// deltas.
func unstreamedAssistantTextSuffix(text string, streamedTexts []string) string {
	target := normalizeAssistantTextForMatch(text)
	if target == "" {
		return ""
	}
	bestPrefix := ""
	for start := range streamedTexts {
		var combined strings.Builder
		for end := start; end < len(streamedTexts); end++ {
			combined.WriteString(streamedTexts[end])
			candidate := normalizeAssistantTextForMatch(combined.String())
			if candidate == "" {
				continue
			}
			if strings.HasPrefix(target, candidate) && len(candidate) > len(bestPrefix) {
				bestPrefix = candidate
			}
			if !strings.HasPrefix(target, candidate) {
				break
			}
		}
	}
	if bestPrefix == "" || len(bestPrefix) >= len(target) {
		return text
	}
	return strings.TrimSpace(target[len(bestPrefix):])
}

// normalizeAssistantTextForMatch implements the normalize assistant text for match operation.
func normalizeAssistantTextForMatch(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// tuiToolBlocks implements the tui tool blocks operation.
func tuiToolBlocks(messages []types.ConversationMessage) []tui.BubbleREPLToolBlock {
	var blocks []tui.BubbleREPLToolBlock
	for _, msg := range messages {
		messageImagePaths := imagePathsFromConversationMessage(msg)
		for _, block := range msg.ToolResults() {
			imagePaths := append([]string(nil), messageImagePaths...)
			if len(imagePaths) == 0 {
				imagePaths = runtimepkg.ImagePathsForToolResult(block.ToolName, block.Output)
			}
			blocks = append(blocks, tui.BubbleREPLToolBlock{
				ToolUseID:  block.ToolUseID,
				Name:       block.ToolName,
				Output:     block.Output,
				ImagePaths: imagePaths,
				IsError:    block.IsError,
			})
		}
	}
	return blocks
}

// imagePathsFromConversationMessage implements the image paths from conversation message operation.
func imagePathsFromConversationMessage(msg types.ConversationMessage) []string {
	var paths []string
	for _, block := range msg.Blocks {
		if block.Type == "image" && strings.TrimSpace(block.Path) != "" {
			paths = append(paths, strings.TrimSpace(block.Path))
		}
	}
	return paths
}

// emitWorkforceEventsFromToolBlocks implements the emit workforce events from tool blocks operation.
func emitWorkforceEventsFromToolBlocks(blocks []tui.BubbleREPLToolBlock, emit tui.BubbleREPLEmit) {
	if emit == nil {
		return
	}
	for _, block := range blocks {
		if workforce, ok := tui.WorkforceEventFromToolResult(block.Name, block.Output); ok {
			emit(tui.BubbleREPLStreamEvent{Workforce: workforce})
		}
	}
}

// tuiWorkforceStatusProvider implements the tui workforce status provider operation.
func tuiWorkforceStatusProvider(cwd string) func() *tui.BubbleREPLWorkforceEvent {
	return func() *tui.BubbleREPLWorkforceEvent {
		executor := runtimepkg.NewToolExecutor(cwd)
		raw, err := executor.Execute(context.Background(), "team_list", `{}`)
		if err != nil {
			return nil
		}
		event, ok := tui.WorkforceEventFromToolResult("team_list", raw)
		if !ok {
			return nil
		}
		return event
	}
}

// printLegacyToolBlocks implements the print legacy tool blocks operation.
func printLegacyToolBlocks(tools []tui.BubbleREPLToolBlock) {
	for _, tool := range tools {
		name := strings.TrimSpace(tool.Name)
		if name == "" {
			name = "tool"
		}
		if tool.IsError {
			fmt.Printf("[tool error: %s]\n", name)
		} else {
			fmt.Printf("[tool: %s]\n", name)
		}
		if strings.TrimSpace(tool.Output) != "" {
			fmt.Println(strings.TrimRight(tool.Output, "\n"))
		}
	}
}

// askUserQuestionViaTUI implements the ask user question via tui operation.
func askUserQuestionViaTUI(ctx context.Context, input string, emit tui.BubbleREPLEmit) (string, error) {
	params, err := parseAskUserQuestionInput(input)
	if err != nil {
		return "", err
	}
	reply := make(chan string, 1)
	emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
		Question: params.Question,
		Options:  params.Options,
		Reply:    reply,
	}})
	var answer string
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer = <-reply:
	}
	resolved := resolveAskUserQuestionAnswer(answer, params.Options)
	return toJSONString(map[string]interface{}{
		"question": params.Question,
		"answer":   resolved,
		"status":   "answered",
	})
}
