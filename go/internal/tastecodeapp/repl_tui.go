// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	runtimepkg "github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
)

// isInteractiveTerminal implements the is interactive terminal operation.
func isInteractiveTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// canOpenControllingTTY implements the can open controlling tty operation.
func canOpenControllingTTY() bool {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = tty.Close()
	return true
}

// slashCommandName implements the slash command name operation.
func slashCommandName(input string) string {
	fields := strings.Fields(strings.TrimSpace(input))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// isGSDSlashCommand implements the is gsd slash command operation.
func isGSDSlashCommand(input string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(input)))
	return len(fields) > 0 && fields[0] == "/gsd"
}

// isAutoByTastelashCommand implements the is AutoByTaste slash command operation.
func isAutoByTastelashCommand(input string) bool {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(input)))
	if len(fields) == 0 {
		return false
	}
	return fields[0] == "/autobytaste"
}

// shouldSuppressGSDStaticTUIOutput implements the should suppress gsd static tui output operation.
func shouldSuppressGSDStaticTUIOutput(input string, output string, interactive bool) bool {
	return interactive && isGSDSlashCommand(input) && gsdOutputHasInteractivePrompt(output)
}

// printLegacyReplBanner implements the print legacy repl banner operation.
func printLegacyReplBanner(model, provider, sessionID, autosavePath, reasoningEffort, theme, baseCommit string, allowBroadCwd bool) {
	fmt.Println(formatConnectedLine(model, provider))
	if reasoningEffort != "" {
		fmt.Printf("Reasoning effort: %s\n", reasoningEffort)
	}
	if theme != "" {
		fmt.Printf("Theme: %s\n", theme)
	}
	if baseCommit != "" {
		fmt.Printf("Base commit: %s\n", baseCommit)
	}
	if allowBroadCwd {
		fmt.Println("Broad cwd: allowed")
	}
	fmt.Printf("Session: %s\n", sessionID)
	fmt.Printf("Autosave: %s\n", autosavePath)
	fmt.Println("Type /help for commands, /exit to quit.")
}

// runLegacyReplLoop implements the run legacy repl loop operation.
func runLegacyReplLoop(ctx context.Context, submit func(context.Context, string, tui.BubbleREPLEmit) (tui.BubbleREPLSubmitResult, error)) {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())
		lowerInput := strings.ToLower(input)
		if lowerInput == "quit" || lowerInput == "exit" || lowerInput == "/quit" || lowerInput == "/exit" {
			break
		}
		if input == "" {
			continue
		}
		var streamed strings.Builder
		result, err := submit(ctx, input, func(event tui.BubbleREPLStreamEvent) {
			if event.Text == "" {
				return
			}
			streamed.WriteString(event.Text)
			fmt.Print(event.Text)
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			continue
		}
		printLegacyToolBlocks(result.Tools)
		if streamed.Len() > 0 {
			if !strings.HasSuffix(streamed.String(), "\n") {
				fmt.Println()
			}
			continue
		}
		if strings.TrimSpace(result.Output) != "" {
			fmt.Println(result.Output)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "input error: %v\n", err)
	}
}

// tuiContextWindow implements the tui context window operation.
func tuiContextWindow(rt *runtimepkg.ConversationRuntime, model string) tui.BubbleREPLContextWindow {
	if rt == nil {
		return tui.BubbleREPLContextWindow{Max: contextWindowMaxForModel(model)}
	}
	return tui.BubbleREPLContextWindow{
		Used: uint32FromNonNegativeInt(rt.ProviderContextEstimatedTokens()),
		Max:  contextWindowMaxForRuntime(rt, model),
	}
}

// estimatedTUIContextWindow implements the estimated tui context window operation.
func estimatedTUIContextWindow(rt *runtimepkg.ConversationRuntime, model string, extraChars int) tui.BubbleREPLContextWindow {
	contextWindow := tuiContextWindow(rt, model)
	contextWindow.Used = saturatingAddUint32(contextWindow.Used, uint32FromNonNegativeInt(estimateTextTokens(extraChars)))
	return contextWindow
}

// emitEstimatedTUIContextWindow implements the emit estimated tui context window operation.
func emitEstimatedTUIContextWindow(emit tui.BubbleREPLEmit, rt *runtimepkg.ConversationRuntime, model string, extraChars int) {
	if emit == nil {
		return
	}
	contextWindow := estimatedTUIContextWindow(rt, model, extraChars)
	emit(tui.BubbleREPLStreamEvent{ContextWindow: &contextWindow})
}

// contextWindowMaxForModel implements the context window max for model operation.
func contextWindowMaxForModel(model string) uint32 {
	if limit := api.GetModelTokenLimit(model); limit != nil {
		return limit.ContextWindowTokens
	}
	return defaultUnknownModelContextWindowTokens
}

// contextWindowMaxForClient returns the actual configured provider-facing
// context window when a model profile overrides the static model default.
func contextWindowMaxForClient(client *api.Client) uint32 {
	if client == nil {
		return defaultUnknownModelContextWindowTokens
	}
	if effective := client.EffectiveContextWindow(); effective > 0 {
		return effective
	}
	return contextWindowMaxForModel(client.Model())
}

// contextWindowMaxForRuntime returns the actual provider-facing window for a
// live runtime, falling back to the model registry default.
func contextWindowMaxForRuntime(rt *runtimepkg.ConversationRuntime, model string) uint32 {
	if rt != nil {
		if effective := rt.EffectiveContextWindow(); effective > 0 {
			return effective
		}
	}
	return contextWindowMaxForModel(model)
}

const defaultUnknownModelContextWindowTokens uint32 = 256_000
