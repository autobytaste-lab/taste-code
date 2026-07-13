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

	b.WriteString("tastecode
")
	b.WriteString("
")
	b.WriteString("Usage:
")
	b.WriteString("  tastecode [--model MODEL] [--allowedTools TOOL[,TOOL...]]
")
	b.WriteString("      Start the interactive REPL
")
	b.WriteString("  tastecode web|gateway|desktop [--host HOST] [--port PORT] [--open] [--tunnel|--no-tunnel]
")
	b.WriteString("      Start the runtime API used by Flutter desktop, mobile, and web clients
")
	b.WriteString("  tastecode monitor --token KEY [--host HOST] [--port PORT] [--retention-days DAYS] [--pprof]
")
	b.WriteString("      Start central runtime monitor coordinator
")
	b.WriteString("  tastecode [--model MODEL] [--output-format text|json] prompt TEXT
")
	b.WriteString("      Send one prompt and exit
")
	b.WriteString("  tastecode [--model MODEL] [--output-format text|json] TEXT
")
	b.WriteString("      Shorthand non-interactive prompt mode
")
	b.WriteString("  tastecode --resume [SESSION.jsonl|session-id|latest] [/status] [/compact] [...]
")
	b.WriteString("      Inspect or maintain a saved session without entering the REPL
")
	b.WriteString("  tastecode help
")
	b.WriteString("      Alias for --help
")
	b.WriteString("  tastecode version
")
	b.WriteString("      Alias for --version
")
	b.WriteString("  tastecode status
")
	b.WriteString("      Show the current local workspace status snapshot
")
	b.WriteString("  tastecode sandbox
")
	b.WriteString("      Show the current sandbox isolation snapshot
")
	b.WriteString("  tastecode doctor [session-id|--session SESSION] [--agent allow|auto] [--fix allow|auto] [--report]
")
	b.WriteString("      Inspect grouped tool-error doctor diagnostics stored under ~/.tastecode/doctor
")
	b.WriteString("  tastecode auth [status|login|refresh]
")
	b.WriteString("      Manage Codex/ChatGPT OAuth login
")
	b.WriteString("  tastecode session [status|migrate|restore-jsonl|sources|export-jsonl]
")
	b.WriteString("      Inspect and move sessions between JSONL and SQLite backends
")
	b.WriteString("  tastecode acp [serve]
")
	b.WriteString("      Show ACP/Zed editor integration status (aliases: --acp, -acp)
")
	b.WriteString("  tastecode acpx [doctor|install-skill|repl|run] [acpx args...]
")
	b.WriteString("      Run ACP-compatible agents through openclaw/acpx
")
	b.WriteString("  tastecode web [--host 0.0.0.0] [--port 8765] [--open] [--public-url URL] [--no-tunnel]
")
	b.WriteString("      Serve HTTP/SSE/WebSocket runtime APIs for the Flutter client
")
	b.WriteString("  tastecode monitor --token KEY
")
	b.WriteString("      Serve monitor UI and ingest APIs
")
	b.WriteString("
")
	b.WriteString("Flags:
")
	b.WriteString("  --model MODEL              Override the active model
")
	b.WriteString("  --output-format FORMAT     Non-interactive output format: text or json
")
	b.WriteString("  --compact                  Strip tool call details; print only final assistant text (text mode)
")
	b.WriteString("  --permission-mode MODE     Set read-only, workspace-write, or danger-full-access
")
	b.WriteString("  --dangerously-skip-permissions  Skip all permission checks
")
	b.WriteString("  --allowedTools TOOLS       Restrict enabled tools (repeatable; comma-separated aliases supported)
")
	b.WriteString("  --base-commit COMMIT       Set the expected base commit for stale branch detection
")
	b.WriteString("  --reasoning-effort EFFORT  Set reasoning effort: none, minimal, low, medium, high, or xhigh
")
	b.WriteString("  --allow-broad-cwd          Allow running from home directory or filesystem root
")
	b.WriteString("  --theme THEME              Set the UI theme (e.g., dark, light)
")
	b.WriteString("  --version, -V              Print version and build information locally
")
	b.WriteString("
")
	b.WriteString("Interactive slash commands:
")
	b.WriteString(renderSlashCommandHelp())
	b.WriteString("
")
	b.WriteString("Session shortcuts:
")
	b.WriteString("  REPL turns auto-save to .tastecode/sessions/<session-id>.jsonl
")
	b.WriteString("  Use `latest` with --resume, /resume, or /session switch to target the newest saved session
")
	b.WriteString("  Use /session list in the REPL to browse managed sessions
")
	b.WriteString("
")
	b.WriteString("Examples:
")
	b.WriteString("  tastecode --model claude-opus \"summarize this repo\"
")
	b.WriteString("  tastecode --output-format json prompt \"explain src/main.rs\"
")
	b.WriteString("  tastecode --compact \"summarize Cargo.toml\" | wc -l
")
	b.WriteString("  tastecode --allowedTools read,glob \"summarize Cargo.toml\"
")
	b.WriteString("  tastecode --resume latest
")
	b.WriteString("  tastecode --resume latest /status /diff /export notes.txt
")
	b.WriteString("  tastecode session migrate --sqlite-path .tastecode/sessions.sqlite
")
	b.WriteString("  tastecode agents
")
	b.WriteString("  tastecode mcp show my-server
")
	b.WriteString("  tastecode acpx codex sessions new
")
	b.WriteString("  tastecode acpx codex \"fix the failing tests\"
")
	b.WriteString("  tastecode acpx repl claude -s frontend
")
	b.WriteString("  tastecode web --open
")
	b.WriteString("  tastecode monitor --token secret
")
	b.WriteString("  tastecode doctor
")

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
	b.WriteString("  /help                List available slash commands
")
	b.WriteString("  /status              Show current session status (model, usage, workspace)
")
	b.WriteString("  /sandbox             Show sandbox isolation status
")
	b.WriteString("  /compact             Compact the conversation to reduce context window usage
")
	b.WriteString("  /clear [--confirm]   Start a fresh session
")
	b.WriteString("  /cost                Show token usage and estimated cost for current session
")
	b.WriteString("  /resume <session>    Resume a saved session
")
	b.WriteString("  /config [section]    Show config (env, hooks, model, plugins)
")
	b.WriteString("  /mcp [list|show <server>|help]
")
	b.WriteString("                       Manage MCP servers
")
	b.WriteString("  /memory              Show discovered instruction files (CLAUDE.md, etc.)
")
	b.WriteString("  /init                Initialize tastecode in the current directory
")
	b.WriteString("  /diff                Show git diff of staged and unstaged changes
")
	b.WriteString("  /version             Print version information
")
	b.WriteString("  /export [file]       Export session as markdown transcript
")
	b.WriteString("  /session [list|switch <id>|fork [branch]|delete <id>]
")
	b.WriteString("                       Manage sessions
")
	b.WriteString("  /plugin [list|install <path>|enable <name>|disable <name>|uninstall <id>|update <id>]
")
	b.WriteString("                       Manage plugins (aliases: /plugins, /marketplace)
")
	b.WriteString("  /agents              List or manage agent configurations
")
	b.WriteString("  /skills [help|list|show <skill>|load <skill>|install <path>|remove <skill> --confirm|doctor]
")
	b.WriteString("                       Manage and invoke skills
")
	b.WriteString("  /thinking            Toggle extended thinking trace display
")
	b.WriteString("  /expand [on|off]     Show full tool output (bash/read/grep/…)
")
	b.WriteString("  /history [count]     Show prompt history
")
	b.WriteString("  /doctor [session-id] Run local diagnostics and inspect stored tool-error sessions
")
	b.WriteString("  /doctor --report      Print every grouped issue from every doctor diagnostics session
")
	b.WriteString("  /doctor --fix [session-id|all]
")
	b.WriteString("                       Start doctor auto-fix for a session, or all sessions with approval
")

	return b.String()
}
