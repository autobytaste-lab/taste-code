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

func backupIDFromPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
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
func estimateTextTokens(charCount int) int {
	if charCount <= 0 {
		return 0
	}
	return charCount/4 + 1
}
func saturatingAddUint32(a, b uint32) uint32 {
	sum := uint64(a) + uint64(b)
	if sum > uint64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(sum)
}
func maxUint32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}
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
func unstreamedAssistantOutput(summaryTexts []string, streamedTexts []string) string {
	used := make([]bool, len(streamedTexts))
	var out strings.Builder
	for _, text := range summaryTexts {
		if assistantTextWasStreamed(text, streamedTexts, used) {
			continue
		}
		out.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			out.WriteString("\n")
		}
	}
	return strings.TrimRight(out.String(), "\n")
}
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
	return false
}
func normalizeAssistantTextForMatch(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}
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
func imagePathsFromConversationMessage(msg types.ConversationMessage) []string {
	var paths []string
	for _, block := range msg.Blocks {
		if block.Type == "image" && strings.TrimSpace(block.Path) != "" {
			paths = append(paths, strings.TrimSpace(block.Path))
		}
	}
	return paths
}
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
