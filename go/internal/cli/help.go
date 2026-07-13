// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// RenderHelp / RenderHelpTopic: generates user-facing help text matching Rust's output format. Includes usage examples, flags, sub-commands, and environment variable documentation.
package cli

import (
	"fmt"
	"strings"
)

// RenderHelp renders the full CLI help text, mirroring Rust's print_help_to.
func RenderHelp() string {
	var b strings.Builder

	b.WriteString("tastecode\n")
	b.WriteString("\n")
	b.WriteString("Usage:\n")
	b.WriteString("  tastecode [--model MODEL] [--allowedTools TOOL[,TOOL...]]\n")
	b.WriteString("      Start the interactive REPL\n")
	b.WriteString("  tastecode web|gateway|desktop [--host HOST] [--port PORT] [--open] [--tunnel|--no-tunnel]\n")
	b.WriteString("      Start the runtime API used by Flutter desktop, mobile, and web clients\n")
	b.WriteString("  tastecode monitor --token KEY [--host HOST] [--port PORT] [--retention-days DAYS] [--pprof]\n")
	b.WriteString("      Start central runtime monitor coordinator\n")
	b.WriteString("  tastecode [--model MODEL] [--output-format text|json] prompt TEXT\n")
	b.WriteString("      Send one prompt and exit\n")
	b.WriteString("  tastecode [--model MODEL] [--output-format text|json] TEXT\n")
	b.WriteString("      Shorthand non-interactive prompt mode\n")
	b.WriteString("  tastecode --resume [SESSION.jsonl|session-id|latest] [/status] [/compact] [...]\n")
	b.WriteString("      Inspect or maintain a saved session without entering the REPL\n")
	b.WriteString("  tastecode help\n")
	b.WriteString("      Alias for --help\n")
	b.WriteString("  tastecode version\n")
	b.WriteString("      Alias for --version\n")
	b.WriteString("  tastecode status\n")
	b.WriteString("      Show the current local workspace status snapshot\n")
	b.WriteString("  tastecode sandbox\n")
	b.WriteString("      Show the current sandbox isolation snapshot\n")
	b.WriteString("  tastecode doctor [session-id|--session SESSION] [--agent allow|auto] [--fix allow|auto] [--report]\n")
	b.WriteString("      Inspect grouped tool-error doctor diagnostics stored under ~/.tastecode/doctor\n")
	b.WriteString("  tastecode auth [status|login|refresh]\n")
	b.WriteString("      Manage Codex/ChatGPT OAuth login\n")
	b.WriteString("  tastecode session [status|migrate|restore-jsonl|sources|export-jsonl]\n")
	b.WriteString("      Inspect and move sessions between JSONL and SQLite backends\n")
	b.WriteString("  tastecode acp [serve]\n")
	b.WriteString("      Show ACP/Zed editor integration status (aliases: --acp, -acp)\n")
	b.WriteString("  tastecode acpx [doctor|install-skill|repl|run] [acpx args...]\n")
	b.WriteString("      Run ACP-compatible agents through openclaw/acpx\n")
	b.WriteString("  tastecode web [--host 0.0.0.0] [--port 8765] [--open] [--public-url URL] [--no-tunnel]\n")
	b.WriteString("      Serve HTTP/SSE/WebSocket runtime APIs for the Flutter client\n")
	b.WriteString("  tastecode monitor --token KEY\n")
	b.WriteString("      Serve monitor UI and ingest APIs\n")
	b.WriteString("\n")
	b.WriteString("Flags:\n")
	b.WriteString("  --model MODEL              Override the active model\n")
	b.WriteString("  --output-format FORMAT     Non-interactive output format: text or json\n")
	b.WriteString("  --compact                  Strip tool call details; print only final assistant text (text mode)\n")
	b.WriteString("  --permission-mode MODE     Set read-only, workspace-write, or danger-full-access\n")
	b.WriteString("  --dangerously-skip-permissions  Skip all permission checks\n")
	b.WriteString("  --allowedTools TOOLS       Restrict enabled tools (repeatable; comma-separated aliases supported)\n")
	b.WriteString("  --base-commit COMMIT       Set the expected base commit for stale branch detection\n")
	b.WriteString("  --reasoning-effort EFFORT  Set reasoning effort: none, minimal, low, medium, high, or xhigh\n")
	b.WriteString("  --allow-broad-cwd          Allow running from home directory or filesystem root\n")
	b.WriteString("  --theme THEME              Set the UI theme (e.g., dark, light)\n")
	b.WriteString("  --version, -V              Print version and build information locally\n")
	b.WriteString("\n")
	b.WriteString("Interactive slash commands:\n")
	b.WriteString(renderSlashCommandHelp())
	b.WriteString("\n")
	b.WriteString("Session shortcuts:\n")
	b.WriteString("  REPL turns auto-save to .tastecode/sessions/<session-id>.jsonl\n")
	b.WriteString("  Use `latest` with --resume, /resume, or /session switch to target the newest saved session\n")
	b.WriteString("  Use /session list in the REPL to browse managed sessions\n")
	b.WriteString("\n")
	b.WriteString("Examples:\n")
	b.WriteString("  tastecode --model claude-opus \"summarize this repo\"\n")
	b.WriteString("  tastecode --output-format json prompt \"explain src/main.rs\"\n")
	b.WriteString("  tastecode --compact \"summarize Cargo.toml\" | wc -l\n")
	b.WriteString("  tastecode --allowedTools read,glob \"summarize Cargo.toml\"\n")
	b.WriteString("  tastecode --resume latest\n")
	b.WriteString("  tastecode --resume latest /status /diff /export notes.txt\n")
	b.WriteString("  tastecode session migrate --sqlite-path .tastecode/sessions.sqlite\n")
	b.WriteString("  tastecode agents\n")
	b.WriteString("  tastecode mcp show my-server\n")
	b.WriteString("  tastecode acpx codex sessions new\n")
	b.WriteString("  tastecode acpx codex \"fix the failing tests\"\n")
	b.WriteString("  tastecode acpx repl claude -s frontend\n")
	b.WriteString("  tastecode web --open\n")
	b.WriteString("  tastecode monitor --token secret\n")
	b.WriteString("  tastecode doctor\n")

	return b.String()
}

// RenderHelpTopic renders help for a specific topic.
func RenderHelpTopic(topic string) string {
	switch topic {
	case "status":
		return `Status
  Usage            tastecode status
  Purpose          show the local workspace snapshot without entering the REPL
  Output           model, permissions, git state, config files, and sandbox status
  Related          /status · tastecode --resume latest /status`

	case "sandbox":
		return `Sandbox
  Usage            tastecode sandbox
  Purpose          inspect the resolved sandbox and isolation state for the current directory
  Output           namespace, network, filesystem, and fallback details
  Related          /sandbox · tastecode status`

	case "doctor":
		return `Doctor
  Usage            tastecode doctor [session-id]
                   tastecode doctor --session <session-id>
                   tastecode doctor [session-id] --agent allow|auto
                   tastecode doctor --report
  Purpose          inspect grouped failed tool-call diagnostics stored under ~/.tastecode/doctor/
  Output           session list when no session is provided; grouped issues for a selected session
  Agent            --agent allow starts a planning agent; --fix allow starts an auto-fix agent and writes fix_status.json
  Report           --report prints every grouped issue from every doctor diagnostics session
  Auto             --agent auto/--fix auto only starts when exactly one session exists
  Related          failed tool calls · ~/.tastecode/doctor/<session-id>/issues.json · fix_status.json`

	case "acp":
		return `ACP / Zed
  Usage            tastecode acp [serve]
  Aliases          tastecode --acp · tastecode -acp
  Purpose          explain the current editor-facing ACP/Zed launch contract without starting the runtime
  Status           ACP client workflows are available through tastecode acpx
  Related          tastecode acpx doctor · tastecode acpx codex sessions new`

	case "acpx":
		return `ACPX
  Usage            tastecode acpx [doctor|install-skill|repl|run] [acpx args...]
  Purpose          run coding agents through openclaw/acpx over Agent Client Protocol instead of PTY scraping
  Doctor           tastecode acpx doctor
  Skill            tastecode acpx install-skill
  REPL             tastecode acpx repl codex · tastecode acpx repl claude -s frontend
  Passthrough      tastecode acpx codex sessions new · tastecode acpx codex "fix tests"
  Reference        https://github.com/openclaw/acpx`

	case "auth":
		return `Auth
  Usage            tastecode auth [status|login|refresh] [--token-path PATH] [--manual]
  Purpose          manage Codex/ChatGPT OAuth credentials for OpenAI Responses API providers
  Login            opens OpenAI auth in a browser, listens on localhost:1455, and falls back to pasted redirect URLs
  Storage          CODEX_HOME/auth.json or ~/.codex/auth.json
  Related          providers with type chatgpt|codex and auth oauth`

	case "skills":
		return `Skills
  Usage            tastecode skills [list|show <skill>|load <skill> [args]|install <path>|remove <skill> --confirm|doctor|help]
  Purpose          manage project and user skills used by the Skill tool and /skills
  Install root     .claude/skills/<skill>/SKILL.md
  Lookup roots     project .claude/.tastecode/.codex/.agents/.omc, then user/global compatibility roots
  Examples         tastecode skills list · tastecode skills install ./my-skill · tastecode skills show reviewer
  Related          /skills · Skill tool`

	case "session":
		return `Session Persistence
  Usage            tastecode session status
                   tastecode session migrate [--sqlite-path PATH]
                   tastecode session restore-jsonl [--sqlite-path PATH] [--jsonl-data-dir DIR]
                   tastecode session sources <session-id> [--sqlite-path PATH]
                   tastecode session export-jsonl --session <id|latest> --output <file.jsonl>
  Purpose          inspect and move conversation sessions across JSONL and SQLite backends
  Migrate          imports existing workspace JSONL sessions into SQLite and records source files
  Restore          restores SQLite sessions into the workspace JSONL session store
  Export           writes a selected repository-backed session as portable JSONL
  Config           sessionPersistence.backend · sessionPersistence.sqlitePath`

	case "monitor":
		return `Monitor
  Usage            tastecode monitor --token KEY [--host HOST] [--port PORT] [--retention-days DAYS] [--store PATH] [--pprof]
  Purpose          start the central read-only runtime monitor coordinator
  Dashboard        /admin/monitor
  APIs             /admin/monitor/v1/runtimes · /admin/monitor/v1/runtime-stream · /admin/monitor/metrics
  Debug            /admin/monitor/debug/pprof/* when --pprof is set
  Defaults         host 127.0.0.1 · port 8775 · retention 30 days
  Security         requires Authorization: Bearer KEY for dashboard, APIs, and runtime ingest`

	case "web":
		return `Runtime API / Gateway
  Usage            tastecode web|gateway|desktop [--host HOST] [--port PORT] [--open] [--tunnel|--no-tunnel] [--public-url URL]
  Purpose          expose the same interactive runtime used by the TUI to Flutter desktop, mobile, and web clients
  Streaming        assistant text, tool calls, context window, provider switches, and ask_user_question prompts
  Defaults         host 0.0.0.0 · port 8765 · auto tunnel when cloudflared is installed
  Desktop          gateway and desktop are friendly aliases for macOS app/server-control flows
  Mobile           default LAN binding supports same-Wi-Fi iPhones; --tunnel forces Cloudflare; --no-tunnel is LAN/local only
  Examples         tastecode web · tastecode gateway --open · tastecode desktop --tunnel · tastecode web --public-url https://tastecode.example.com`

	default:
		return fmt.Sprintf("Unknown help topic: %s", topic)
	}
}

// renderSlashCommandHelp renders the shared slash command help text.
func renderSlashCommandHelp() string {
	var b strings.Builder
	b.WriteString("  /help                List available slash commands\n")
	b.WriteString("  /status              Show current session status (model, usage, workspace)\n")
	b.WriteString("  /sandbox             Show sandbox isolation status\n")
	b.WriteString("  /compact             Compact the conversation to reduce context window usage\n")
	b.WriteString("  /clear [--confirm]   Start a fresh session\n")
	b.WriteString("  /cost                Show token usage and estimated cost for current session\n")
	b.WriteString("  /resume <session>    Resume a saved session\n")
	b.WriteString("  /config [section]    Show config (env, hooks, model, plugins)\n")
	b.WriteString("  /mcp [list|show <server>|help]\n")
	b.WriteString("                       Manage MCP servers\n")
	b.WriteString("  /memory              Show discovered instruction files (CLAUDE.md, etc.)\n")
	b.WriteString("  /init                Initialize tastecode in the current directory\n")
	b.WriteString("  /diff                Show git diff of staged and unstaged changes\n")
	b.WriteString("  /version             Print version information\n")
	b.WriteString("  /export [file]       Export session as markdown transcript\n")
	b.WriteString("  /session [list|switch <id>|fork [branch]|delete <id>]\n")
	b.WriteString("                       Manage sessions\n")
	b.WriteString("  /plugin [list|install <path>|enable <name>|disable <name>|uninstall <id>|update <id>]\n")
	b.WriteString("                       Manage plugins (aliases: /plugins, /marketplace)\n")
	b.WriteString("  /agents              List or manage agent configurations\n")
	b.WriteString("  /skills [help|list|show <skill>|load <skill>|install <path>|remove <skill> --confirm|doctor]\n")
	b.WriteString("                       Manage and invoke skills\n")
	b.WriteString("  /thinking            Toggle extended thinking trace display\n")
	b.WriteString("  /expand [on|off]     Show full tool output (bash/read/grep/…)\n")
	b.WriteString("  /history [count]     Show prompt history\n")
	b.WriteString("  /doctor [session-id] Run local diagnostics and inspect stored tool-error sessions\n")
	b.WriteString("  /doctor --report      Print every grouped issue from every doctor diagnostics session\n")
	b.WriteString("  /doctor --fix [session-id|all]\n")
	b.WriteString("                       Start doctor auto-fix for a session, or all sessions with approval\n")

	return b.String()
}
