// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	commandspkg "github.com/autobytaste-lab/tastecode-go/internal/commands"
	"github.com/autobytaste-lab/tastecode-go/internal/tui"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

type gsdDiscoveryPrompt struct {
	Question string
	Options  []string
	Multiple bool
	Direct   bool
}

const gsdQuestionGenerationErrorAttempts = 3
const gsdQuestionMaxTokens = 2048

var gsdQuestionRetryDelay = 600 * time.Millisecond

// runGSDInteractiveDiscovery implements the run gsd interactive discovery operation.
func runGSDInteractiveDiscovery(ctx context.Context, initialOutput string, registry *commandspkg.CommandRegistry, client *api.Client, emit tui.BubbleREPLEmit, emitContext func(extraChars int)) error {
	if registry == nil || client == nil || emit == nil {
		return nil
	}
	output := strings.TrimRight(initialOutput, "\n")
	for step := 0; step < 32; step++ {
		prompt, ok := parseGSDDiscoveryPrompt(output)
		if !ok {
			return nil
		}
		if !prompt.Direct {
			generatedPrompt, err := generateGSDDiscoveryPrompt(ctx, client, output, prompt)
			if err != nil {
				return err
			}
			prompt = generatedPrompt
		}
		answer, err := askGSDDiscoveryAnswerViaTUI(ctx, prompt, emit)
		if err != nil {
			return err
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return nil
		}
		if emitContext != nil {
			emitContext(len(answer))
		}
		next, err := registry.Execute(gsdInternalAnswerCommand(answer))
		if err != nil {
			return err
		}
		output = strings.TrimRight(next, "\n")
		if emitContext != nil {
			emitContext(len(answer) + len(output))
		}
	}
	return fmt.Errorf("gsd discovery exceeded interactive step limit")
}

// gsdInternalAnswerCommand implements the gsd internal answer command operation.
func gsdInternalAnswerCommand(answer string) string {
	payload, err := json.Marshal(map[string]interface{}{
		"action": "new_project_answer",
		"answer": answer,
	})
	if err != nil {
		return `/plugin run gsd {"action":"new_project_answer","answer":""}`
	}
	return "/plugin run gsd " + string(payload)
}

// gsdOutputHasInteractivePrompt implements the gsd output has interactive prompt operation.
func gsdOutputHasInteractivePrompt(output string) bool {
	_, ok := parseGSDDiscoveryPrompt(output)
	return ok
}

// shouldRunDoctorLive implements the should run doctor live operation.
func shouldRunDoctorLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !strings.HasPrefix(lower, "/doctor") {
		return false
	}
	fields := strings.Fields(lower)
	if len(fields) >= 2 && (fields[1] == "help" || fields[1] == "--help" || fields[1] == "-h") {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if !strings.Contains(trimmed, "Session diagnostics") || !strings.Contains(trimmed, "Issues file") {
		return false
	}
	if strings.Contains(trimmed, "Status           missing") || strings.Contains(trimmed, "no grouped tool-error issues") {
		return false
	}
	return strings.Contains(trimmed, "Status           warning") || strings.Contains(trimmed, "grouped tool-error issues")
}

// buildDoctorLivePrompt implements the build doctor live prompt operation.
func buildDoctorLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live TasteCode doctor diagnostics repair now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nDoctor returned this diagnostics status:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the doctor output. Move the reported ~/.tastecode/doctor session issue into the active conversation and start fixing it now.\n")
	b.WriteString("- Read the referenced issues.json and events.jsonl files, then inspect the current repository/workspace paths implicated by the tool error.\n")
	b.WriteString("- Identify the repeated failure's root cause from the latest input, latest output, normalized error, fingerprint, tool name, and workspace root.\n")
	b.WriteString("- Apply only safe, local, targeted fixes when the cause is in this repository or TasteCode command/runtime code. If the issue is credentials, unavailable external service, a user command error, or unsafe to auto-fix, explain exactly why and provide the next command/user action.\n")
	b.WriteString("- Update the doctor fix_status.json file in the same diagnostics directory with status, fixed_issue/fixed_issues, updated_at, verification evidence, changed files, and remaining work when possible.\n")
	b.WriteString("- Run focused verification commands or tests for any code changes. Re-run /doctor or explain how the user can confirm the issue count stops increasing.\n")
	b.WriteString("- Finish with what was fixed, files changed, verification results, and any residual manual steps.\n")
	return b.String()
}

// shouldRunAutoByTasteLive implements the should run AutoByTaste live operation.
func shouldRunAutoByTasteLive(input string, output string) bool {
	if !isAutoByTastelashCommand(input) {
		return false
	}
	prompt := extractAutoByTastePrompt(output)
	if strings.TrimSpace(prompt) == "" {
		return false
	}
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(input)))
	if len(fields) < 2 {
		return false
	}
	switch fields[1] {
	case "run", "use", "skill", "bootstrap":
		return true
	default:
		// The shortcut treats an unknown first argument as a skill name.
		return fields[1] != "guide" && fields[1] != "list" && fields[1] != "search" && fields[1] != "find" && fields[1] != "load" && fields[1] != "show" && fields[1] != "read"
	}
}

// extractAutoByTastePrompt implements the extract AutoByTaste prompt operation.
func extractAutoByTastePrompt(output string) string {
	if prompt := extractAutoByTastePromptFromJSON(output); prompt != "" {
		return prompt
	}
	for offset := 0; offset < len(output); {
		index := strings.Index(output[offset:], "{")
		if index < 0 {
			break
		}
		offset += index
		if prompt := extractAutoByTastePromptFromJSON(output[offset:]); prompt != "" {
			return prompt
		}
		offset++
	}
	return ""
}

// extractAutoByTastePromptFromJSON implements the extract AutoByTaste prompt from json operation.
func extractAutoByTastePromptFromJSON(output string) string {
	var decoded struct {
		OK    bool `json:"ok"`
		Skill *struct {
			Prompt string `json:"prompt"`
		} `json:"skill"`
	}
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(output)))
	if err := decoder.Decode(&decoded); err != nil {
		return ""
	}
	if !decoded.OK || decoded.Skill == nil {
		return ""
	}
	return strings.TrimSpace(decoded.Skill.Prompt)
}

// buildAutoByTasteLivePrompt implements the build AutoByTaste live prompt operation.
func buildAutoByTasteLivePrompt(command string, output string) string {
	prompt := extractAutoByTastePrompt(output)
	if prompt == "" {
		prompt = strings.TrimSpace(output)
	}
	var b strings.Builder
	b.WriteString("Start live AutoByTaste mode now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\n")
	b.WriteString("Use the bundled AutoByTaste skill content below as the active workflow guidance. User instructions, repository instructions, and local TasteCode safety rules remain higher priority when they conflict.\n\n")
	b.WriteString(prompt)
	b.WriteString("\n\nTasteCode adaptation:\n")
	b.WriteString("- Treat this as a real skill invocation, not a static summary. Apply the skill to the user's task now.\n")
	b.WriteString("- Map Claude/Codex/Gemini-specific tool names in the upstream skill to the available TasteCode tools and slash commands.\n")
	b.WriteString("- If the skill requires a prerequisite skill, explicitly load or apply that prerequisite before continuing.\n")
	b.WriteString("- If the skill has hard gates, respect them and ask only the next required question instead of jumping to implementation.\n")
	b.WriteString("- If no task/context was provided, start with the bootstrap guidance and ask one focused question about what the user wants to build or fix.\n")
	return b.String()
}

// shouldRunGSDAutonomousLive implements the should run gsd autonomous live operation.
func shouldRunGSDAutonomousLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd start") ||
		strings.HasPrefix(lower, "/gsd run-auto") ||
		strings.HasPrefix(lower, "/gsd autonomous") ||
		strings.HasPrefix(lower, "/gsd action=autonomous_start") ||
		strings.HasPrefix(lower, "/gsd next") ||
		strings.HasPrefix(lower, "/gsd continue") ||
		strings.HasPrefix(lower, "/gsd resume") ||
		strings.HasPrefix(lower, "/gsd begin")) {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if strings.Contains(trimmed, "Status          complete") {
		return false
	}
	return strings.HasPrefix(trimmed, "GSD autonomous start") ||
		strings.HasPrefix(trimmed, "GSD next") ||
		strings.HasPrefix(trimmed, "GSD begin phase")
}

// shouldRunGSDImproveLive implements the should run gsd improve live operation.
func shouldRunGSDImproveLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd improve") ||
		strings.HasPrefix(lower, "/gsd improvement") ||
		strings.HasPrefix(lower, "/gsd improve-project") ||
		strings.HasPrefix(lower, "/gsd improve_project") ||
		strings.HasPrefix(lower, "/gsd action=improve") ||
		strings.HasPrefix(lower, "/gsd action=autonomous_improve") ||
		strings.HasPrefix(lower, "/gsd action=improve_project")) {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if strings.Contains(trimmed, "Status          complete") {
		return false
	}
	return strings.HasPrefix(trimmed, "GSD improve")
}

// shouldRunGSDWebsiteCopyLive implements the should run gsd website copy live operation.
func shouldRunGSDWebsiteCopyLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd copy") ||
		strings.HasPrefix(lower, "/gsd copy-website") ||
		strings.HasPrefix(lower, "/gsd copy_site") ||
		strings.HasPrefix(lower, "/gsd website-copy") ||
		strings.HasPrefix(lower, "/gsd site-copy") ||
		strings.HasPrefix(lower, "/gsd clone-website") ||
		strings.HasPrefix(lower, "/gsd reference-website") ||
		strings.HasPrefix(lower, "/gsd action=copy") ||
		strings.HasPrefix(lower, "/gsd action=copy_website") ||
		strings.HasPrefix(lower, "/gsd action=copy_site") ||
		strings.HasPrefix(lower, "/gsd action=website_copy") ||
		strings.HasPrefix(lower, "/gsd action=site_copy") ||
		strings.HasPrefix(lower, "/gsd action=clone_website") ||
		strings.HasPrefix(lower, "/gsd action=reference_website")) {
		return false
	}
	trimmed := strings.TrimSpace(output)
	return strings.HasPrefix(trimmed, "GSD website copy") &&
		!strings.Contains(trimmed, "Status          complete")
}

// shouldRunGSDDebugLive implements the should run gsd debug live operation.
func shouldRunGSDDebugLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd debug") ||
		strings.HasPrefix(lower, "/gsd debugger") ||
		strings.HasPrefix(lower, "/gsd action=debug") ||
		strings.HasPrefix(lower, "/gsd action=debugger")) {
		return false
	}
	if strings.HasPrefix(lower, "/gsd debug list") ||
		strings.HasPrefix(lower, "/gsd debug status") ||
		strings.HasPrefix(lower, "/gsd debugger list") ||
		strings.HasPrefix(lower, "/gsd debugger status") {
		return false
	}
	trimmed := strings.TrimSpace(output)
	if !strings.HasPrefix(trimmed, "GSD debug") {
		return false
	}
	return !strings.Contains(trimmed, "Mode            list") &&
		!strings.Contains(trimmed, "Mode            status")
}

// shouldRunGSDCodebaseMapLive implements the should run gsd codebase map live operation.
func shouldRunGSDCodebaseMapLive(input string, output string) bool {
	lower := strings.ToLower(strings.TrimSpace(input))
	if !(strings.HasPrefix(lower, "/gsd explore") ||
		strings.HasPrefix(lower, "/gsd scan") ||
		strings.HasPrefix(lower, "/gsd map") ||
		strings.HasPrefix(lower, "/gsd map-codebase") ||
		strings.HasPrefix(lower, "/gsd codebase") ||
		strings.HasPrefix(lower, "/gsd init-codebase") ||
		strings.HasPrefix(lower, "/gsd codebase-init") ||
		strings.HasPrefix(lower, "/gsd action=explore") ||
		strings.HasPrefix(lower, "/gsd action=scan") ||
		strings.HasPrefix(lower, "/gsd action=map") ||
		strings.HasPrefix(lower, "/gsd action=explore_codebase") ||
		strings.HasPrefix(lower, "/gsd action=map_codebase") ||
		strings.HasPrefix(lower, "/gsd action=codebase_explore")) {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(output), "GSD codebase explore")
}

// buildGSDCodebaseMapLivePrompt implements the build gsd codebase map live prompt operation.
func buildGSDCodebaseMapLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD codebase mapping now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this deterministic first-pass codebase scan:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output and do not stop at the static first-pass scan. Perform live codebase exploration now so the TUI shows assistant/tool activity.\n")
	b.WriteString("- Call codebase_explore first with the user's focus/flags to get a structured evidence map, then use targeted shell, read_file, grep_search, LSP, or graph follow-ups for gaps.\n")
	b.WriteString("- Use available shell, file, search, git, LSP, knowledge graph, agent, worker, and team tools to inspect real project files and current workspace state.\n")
	b.WriteString("- Refresh or deepen `.planning/codebase/` with evidence-backed findings. Keep the seven standard documents: STACK.md, STRUCTURE.md, ARCHITECTURE.md, INTEGRATIONS.md, TESTING.md, CONVENTIONS.md, and CONCERNS.md.\n")
	b.WriteString("- Prefer graph preflight when available: knowledge_graph_status, knowledge_graph_update if stale/missing and allowed, then knowledge_graph_architecture and knowledge_graph_related_context for likely entry points and important symbols.\n")
	b.WriteString("- If subagent/team tools are available, map in focused lanes: tech stack and integrations, architecture and structure, quality/testing conventions, and concerns/risks. Otherwise map sequentially in-context.\n")
	b.WriteString("- Include concrete file paths, commands, tests, package manifests, entry points, important modules, dependencies, runtime assumptions, TODO/FIXME evidence, and verification gaps.\n")
	b.WriteString("- Respect the user's focus/flags from the command. For existing documents, refresh stale or shallow sections rather than blindly preserving static content.\n")
	b.WriteString("- Finish with a concise summary of what was mapped, documents changed, confidence level, and recommended next GSD command.\n")
	return b.String()
}

// buildGSDDebugLivePrompt implements the build gsd debug live prompt operation.
func buildGSDDebugLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD debugging now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this debug state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD debug output. Start investigating the issue immediately from the user's description.\n")
	b.WriteString("- Treat the issue text as the initial symptom report. Infer likely reproduction paths from the workspace, routing, tests, logs, config, and recent planning artifacts.\n")
	b.WriteString("- Use available shell, file, search, git, knowledge graph, and runtime tools so the TUI shows live assistant/tool/edit activity.\n")
	b.WriteString("- Create or update a .planning/debug/<slug>.md session file with symptoms, hypotheses, evidence, eliminated causes, fix attempt, verification commands, and residual risks.\n")
	b.WriteString("- Run a graph preflight before broad reads when knowledge graph tools are available: knowledge_graph_status, knowledge_graph_update if the graph or embeddings are stale/missing and allowed, then knowledge_graph_related_context or knowledge_graph_review_context for likely affected files.\n")
	b.WriteString("- Follow a scientific debugging loop: reproduce or localize the failure, form hypotheses, test them, eliminate wrong causes, implement the smallest fix, and verify with targeted regression checks.\n")
	b.WriteString("- Ask the user only when a required external input is impossible to infer or reproduce locally. Do not ask generic setup questions before first analysis.\n")
	b.WriteString("- If the issue is fixed, record the fix and verification in the debug session. Do not reopen or mark roadmap phases incomplete just to debug a completed roadmap.\n")
	return b.String()
}

// buildGSDImproveLivePrompt implements the build gsd improve live prompt operation.
func buildGSDImproveLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD autonomous project improvement now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this improvement state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output. Start analyzing the project and building the selected improvement loop now.\n")
	b.WriteString("- Treat the provided objective as a seed, not a final answer. If no objective is specific enough, generate 3-5 candidate improvements from current project context, planning docs, code health, recent changes, and user value.\n")
	b.WriteString("- Use available shell, file, search, git, plugin, knowledge graph, agent, worker, and team tools so the TUI shows live assistant/tool/edit activity.\n")
	b.WriteString("- Run a graph preflight before broad reads when knowledge graph tools are available: knowledge_graph_status, knowledge_graph_update if the graph or embeddings are stale/missing and allowed, knowledge_graph_architecture, then knowledge_graph_related_context for likely improvement areas.\n")
	b.WriteString("- Use role perspectives explicitly: researcher for project and codebase facts, business analyst for user value, system engineer for runtime and operational constraints, software architect for design and tech stack fit, executor for implementation, QA for verification, and reviewer for code quality.\n")
	b.WriteString("- Pick one high-confidence objective using value, evidence, risk, effort, and fit. Ask the user only for an irreversible product choice or unavailable external information.\n")
	b.WriteString("- Create or update improvement artifacts in the referenced improvement directory: IDEAS.md, OBJECTIVE.md, PLAN.md, EXECUTION.md, QA.md, REVIEW.md, and SUMMARY.md as appropriate.\n")
	b.WriteString("- Keep implementation small and verifiable. If the improvement is too large for one session, add or update a ROADMAP.md phase and then use GSD autonomous execution for that phase.\n")
	b.WriteString("- Run tests or targeted checks, then do QA and review. Record commands, file evidence, defects found/fixed, residual risks, and satisfied/blocked/unverified status.\n")
	b.WriteString("- Finish by summarizing the chosen idea, files changed, verification evidence, and any follow-up phase or task created.\n")
	return b.String()
}

// buildGSDWebsiteCopyLivePrompt implements the build gsd website copy live prompt operation.
func buildGSDWebsiteCopyLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Start live GSD website copy implementation now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this website copy session state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output. Start analyzing the referenced website and current project now so the TUI shows assistant/tool/edit activity.\n")
	b.WriteString("- If the source URL is missing, ask one focused question for the URL. Otherwise attempt live analysis first using available web_fetch, web_search, shell/curl, file, search, git, LSP, knowledge graph, agent, worker, and team tools.\n")
	b.WriteString("- Fidelity target: make the implementation as similar as possible to the provided URL for layout, visual hierarchy, typography, spacing, color, component shape, motion, responsive behavior, interaction states, and feature flow.\n")
	b.WriteString("- Capture the reference before implementing: fetch the URL, inspect HTML/CSS/assets, and use browser automation or screenshots when available for desktop and mobile viewports. If browser tooling is unavailable, use web_fetch/curl output and record the limitation in the copy session.\n")
	b.WriteString("- Treat the website as a public reference for UX intent, information architecture, responsive layout, visual rhythm, style tokens, interaction states, accessibility cues, and feature behavior. Build a close original reproduction of the experience, not just a loose inspiration.\n")
	b.WriteString("- Do not copy proprietary source code, private assets, logos, trademarks, or protected copy unless the user explicitly owns or has rights to them. Recreate visuals with original code/assets or clearly replace restricted brand assets while preserving structure and visual intent.\n")
	b.WriteString("- Inspect the local codebase before changing files. Reuse the existing stack, routes, components, styling system, data flow, tests, and conventions whenever possible.\n")
	b.WriteString("- Create or update the referenced .planning/copy/<run>/COPY.md session with source analysis, screenshots or capture notes, style tokens, layout/component map, feature map, implementation plan, QA evidence, review findings, and residual fidelity gaps.\n")
	b.WriteString("- Implement the most relevant high-fidelity vertical slice first. Preserve the target page's information density, section order, breakpoints, hover/focus/empty/loading/error states, and animation timing where feasible.\n")
	b.WriteString("- Run targeted tests, lint/build checks, and visual or responsive verification where available. For frontend work, start the dev server and compare screenshots against the reference at desktop and mobile sizes; iterate on visible differences before final.\n")
	b.WriteString("- Finish with files changed, reference captures used, what was reproduced closely, verification evidence, and remaining gaps from the source website.\n")
	return b.String()
}

// buildGSDAutonomousLivePrompt implements the build gsd autonomous live prompt operation.
func buildGSDAutonomousLivePrompt(command string, output string) string {
	var b strings.Builder
	b.WriteString("Continue live GSD autonomous execution now.\n\n")
	b.WriteString("The user ran: ")
	b.WriteString(strings.TrimSpace(command))
	b.WriteString("\n\nGSD returned this phase state and execution guidance:\n")
	b.WriteString(strings.TrimSpace(output))
	b.WriteString("\n\nYour task:\n")
	b.WriteString("- Do not only summarize the GSD output. Start executing the current phase.\n")
	b.WriteString("- Use available shell, file, search, and plugin tools so the TUI shows live assistant/tool/edit activity.\n")
	b.WriteString("- Read the referenced planning and phase files before changing code.\n")
	b.WriteString("- Run a graph preflight before broad reads: knowledge_graph_status, knowledge_graph_update when the graph or embeddings are stale/missing and allowed, knowledge_graph_architecture for architecture/discovery, then knowledge_graph_related_context for the current task. Use knowledge_graph_impact and knowledge_graph_review_context for QA and review.\n")
	b.WriteString("- Treat GSD as having no local token budget cap for phase progress, but allow automatic context compaction when provider context pressure becomes high. Persist current progress into the phase artifacts and continue from the saved GSD state instead of stopping.\n")
	b.WriteString("- Implement the phase work in small verifiable steps.\n")
	b.WriteString("- Create or update phase artifacts in the phase directory: CONTEXT.md, PLAN.md, SUMMARY.md, and VERIFICATION.md as appropriate.\n")
	b.WriteString("- Run QA and code review checks for developed features before final verification when the relevant agents/tools are available. Require evidence for each plan item: files checked, commands run, result, residual risks, and satisfied/blocked/unverified status.\n")
	b.WriteString("- Do not claim absolute \"no bugs\". A phase can pass only when no blocking defects, failed checks, or unverified critical requirements remain in the reviewed scope.\n")
	b.WriteString("- When the phase is genuinely complete and verified, call the GSD plugin with action=complete_phase for the current phase, then action=autonomous_next.\n")
	b.WriteString("- If blocked by missing credentials, external access, or an irreversible product decision, ask one focused question.\n")
	return b.String()
}

// parseGSDDiscoveryPrompt implements the parse gsd discovery prompt operation.
func parseGSDDiscoveryPrompt(output string) (gsdDiscoveryPrompt, bool) {
	lines := strings.Split(output, "\n")
	var prompt gsdDiscoveryPrompt
	inOptions := false
	status := ""
	field := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "Status") {
			status = strings.TrimSpace(strings.TrimPrefix(trimmed, "Status"))
			inOptions = false
			continue
		}
		if strings.HasPrefix(trimmed, "Discovery field") {
			field = strings.TrimSpace(strings.TrimPrefix(trimmed, "Discovery field"))
			inOptions = false
			continue
		}
		if strings.HasPrefix(trimmed, "Ask") {
			prompt.Question = strings.TrimSpace(strings.TrimPrefix(trimmed, "Ask"))
			inOptions = false
			continue
		}
		if trimmed == "Recommended answers" {
			inOptions = true
			continue
		}
		if inOptions {
			if !strings.HasPrefix(trimmed, "- ") {
				inOptions = false
				continue
			}
			option := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
			option = stripNumberedAnswerPrefix(option)
			if option != "" {
				prompt.Options = append(prompt.Options, option)
			}
		}
	}
	prompt.Direct = status == "planning_choice" || field == "planning_strategy"
	prompt.Multiple = !prompt.Direct
	return prompt, prompt.Question != "" && len(prompt.Options) > 0
}

// sanitizeGSDDiscoveryOutput implements the sanitize gsd discovery output operation.
func sanitizeGSDDiscoveryOutput(output string) string {
	lines := strings.Split(output, "\n")
	sanitized := make([]string, 0, len(lines))
	inStaticOptions := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Ask") {
			sanitized = append(sanitized, "  Ask             generating with provider...")
			inStaticOptions = false
			continue
		}
		if trimmed == "Recommended answers" {
			sanitized = append(sanitized, "  Recommended answers")
			sanitized = append(sanitized, "    generating with provider...")
			inStaticOptions = true
			continue
		}
		if inStaticOptions {
			if strings.HasPrefix(trimmed, "- ") {
				continue
			}
			inStaticOptions = false
		}
		sanitized = append(sanitized, line)
	}
	return strings.TrimRight(strings.Join(sanitized, "\n"), "\n")
}

// generateGSDDiscoveryPrompt implements the generate gsd discovery prompt operation.
func generateGSDDiscoveryPrompt(ctx context.Context, client *api.Client, renderedState string, prompt gsdDiscoveryPrompt) (gsdDiscoveryPrompt, error) {
	if client == nil {
		return gsdDiscoveryPrompt{}, fmt.Errorf("generate gsd discovery prompt: provider client is not available")
	}
	agentPrompt := buildGSDDiscoveryAgentPrompt(renderedState, prompt)
	temperature := 0.2
	var lastErr error
	errorAttempts := 0
	for attempt := 1; ; attempt++ {
		text, err := client.GenerateText(ctx, []types.ConversationMessage{
			types.NewUserText(agentPrompt),
		}, api.SendOptions{
			MaxTokens:   gsdQuestionMaxTokens,
			Temperature: &temperature,
		})
		if err != nil {
			lastErr = err
			errorAttempts++
			if errorAttempts >= gsdQuestionGenerationErrorAttempts {
				return gsdDiscoveryPrompt{}, fmt.Errorf("generate gsd discovery prompt after %d provider errors: %w", errorAttempts, lastErr)
			}
		} else {
			errorAttempts = 0
			generated, ok := parseGeneratedGSDDiscoveryPrompt(text)
			if ok {
				return generated, nil
			}
		}
		select {
		case <-ctx.Done():
			return gsdDiscoveryPrompt{}, ctx.Err()
		case <-time.After(gsdQuestionRetryBackoff(attempt)):
		}
	}
}

// generateGSDDiscoveryQuestion implements the generate gsd discovery question operation.
func generateGSDDiscoveryQuestion(ctx context.Context, client *api.Client, renderedState string, prompt gsdDiscoveryPrompt) (string, error) {
	generated, err := generateGSDDiscoveryPrompt(ctx, client, renderedState, prompt)
	if err != nil {
		return "", err
	}
	return generated.Question, nil
}

// parseGeneratedGSDDiscoveryPrompt implements the parse generated gsd discovery prompt operation.
func parseGeneratedGSDDiscoveryPrompt(value string) (gsdDiscoveryPrompt, bool) {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "`")
	if strings.HasPrefix(value, "json") {
		value = strings.TrimSpace(strings.TrimPrefix(value, "json"))
	}
	start := strings.Index(value, "{")
	end := strings.LastIndex(value, "}")
	if start >= 0 && end > start {
		value = value[start : end+1]
	}
	var payload struct {
		Question           string   `json:"question"`
		RecommendedAnswers []string `json:"recommended_answers"`
		Options            []string `json:"options"`
	}
	if err := json.Unmarshal([]byte(value), &payload); err == nil {
		options := payload.RecommendedAnswers
		if len(options) == 0 {
			options = payload.Options
		}
		prompt := gsdDiscoveryPrompt{
			Question: cleanGeneratedGSDQuestion(payload.Question),
			Options:  cleanGeneratedGSDOptions(options),
		}
		return prompt, prompt.Question != "" && len(prompt.Options) > 0
	}
	question := cleanGeneratedGSDQuestion(value)
	if question == "" {
		return gsdDiscoveryPrompt{}, false
	}
	return gsdDiscoveryPrompt{Question: question}, false
}

// cleanGeneratedGSDOptions implements the clean generated gsd options operation.
func cleanGeneratedGSDOptions(options []string) []string {
	cleaned := make([]string, 0, len(options))
	seen := make(map[string]struct{}, len(options))
	for _, option := range options {
		option = cleanGeneratedGSDQuestion(option)
		option = strings.TrimSuffix(option, "?")
		option = strings.TrimSpace(option)
		if option == "" {
			continue
		}
		key := strings.ToLower(option)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, option)
		if len(cleaned) == 3 {
			break
		}
	}
	return cleaned
}

// gsdQuestionRetryBackoff implements the gsd question retry backoff operation.
func gsdQuestionRetryBackoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 10 {
		attempt = 10
	}
	return time.Duration(attempt) * gsdQuestionRetryDelay
}

// buildGSDDiscoveryAgentPrompt implements the build gsd discovery agent prompt operation.
func buildGSDDiscoveryAgentPrompt(renderedState string, prompt gsdDiscoveryPrompt) string {
	var b strings.Builder
	b.WriteString("You are a product planning agent inside TasteCode GSD new-project discovery.\n")
	b.WriteString("Create the next user-facing discovery prompt by reasoning from the objective, current discovery field, progress, and clarification.\n")
	b.WriteString("Generate both the question and 2-3 recommended answers from the project context. Do not reuse static questionnaire text or static recommendations.\n")
	b.WriteString("Output only compact JSON with this schema: {\"question\":\"...\",\"recommended_answers\":[\"...\",\"...\"]}. No markdown.\n")
	b.WriteString("The question must be concise and specific. Each recommended answer must be a plausible answer the user could select, specific to this project. The user may select one or more recommended answers.\n\n")
	b.WriteString("Current rendered GSD state:\n")
	b.WriteString(strings.TrimSpace(removeStaticGSDDiscoveryLines(renderedState)))
	return b.String()
}

// buildGSDQuestionAgentPrompt implements the build gsd question agent prompt operation.
func buildGSDQuestionAgentPrompt(renderedState string, prompt gsdDiscoveryPrompt) string {
	return buildGSDDiscoveryAgentPrompt(renderedState, prompt)
}

// removeStaticGSDDiscoveryLines implements the remove static gsd discovery lines operation.
func removeStaticGSDDiscoveryLines(output string) string {
	lines := strings.Split(output, "\n")
	filtered := make([]string, 0, len(lines))
	inStaticOptions := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Ask") {
			inStaticOptions = false
			continue
		}
		if trimmed == "Recommended answers" {
			inStaticOptions = true
			continue
		}
		if inStaticOptions {
			if strings.HasPrefix(trimmed, "- ") {
				continue
			}
			inStaticOptions = false
		}
		filtered = append(filtered, line)
	}
	return strings.TrimRight(strings.Join(filtered, "\n"), "\n")
}

// removeStaticGSDAskLine implements the remove static gsd ask line operation.
func removeStaticGSDAskLine(output string) string {
	lines := strings.Split(output, "\n")
	filtered := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "Ask") {
			continue
		}
		filtered = append(filtered, line)
	}
	return strings.TrimRight(strings.Join(filtered, "\n"), "\n")
}

// cleanGeneratedGSDQuestion implements the clean generated gsd question operation.
func cleanGeneratedGSDQuestion(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "`")
	lines := strings.Split(value, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "- ")
		line = strings.TrimPrefix(line, "* ")
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	value = strings.Join(cleaned, " ")
	value = strings.Trim(value, "\"'")
	return strings.TrimSpace(value)
}

// stripNumberedAnswerPrefix implements the strip numbered answer prefix operation.
func stripNumberedAnswerPrefix(value string) string {
	value = strings.TrimSpace(value)
	for idx, r := range value {
		if r < '0' || r > '9' {
			if r == '.' || r == ')' {
				return strings.TrimSpace(value[idx+1:])
			}
			return value
		}
	}
	return value
}

// askGSDDiscoveryAnswerViaTUI implements the ask gsd discovery answer via tui operation.
func askGSDDiscoveryAnswerViaTUI(ctx context.Context, prompt gsdDiscoveryPrompt, emit tui.BubbleREPLEmit) (string, error) {
	reply := make(chan string, 1)
	emit(tui.BubbleREPLStreamEvent{Ask: &tui.BubbleREPLAskPrompt{
		Question: prompt.Question,
		Options:  prompt.Options,
		Multiple: prompt.Multiple,
		Reply:    reply,
	}})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case answer := <-reply:
		return resolveAskUserQuestionAnswer(answer, prompt.Options), nil
	}
}
