# TasteCode - Setup Complete ✅

**Cloned & Built:** April 6, 2026  
**Location:** `/Users/dev/.openclaw/workspace/tastecode`

## Quick Start

### 1. Set Authentication (Required)

Choose one of these methods:

**Option A: Environment Variable (Recommended for testing)**
```bash
export ANTHROPIC_API_KEY="sk-ant-your-key-here"
# Add to ~/.zshrc or ~/.bashrc for persistence
echo 'export ANTHROPIC_API_KEY="sk-ant-your-key-here"' >> ~/.zshrc
source ~/.zshrc
```

**Option B: Interactive OAuth Login**
```bash
cd /Users/dev/.openclaw/workspace/tastecode/rust
./target/debug/tastecode login
# Follow the browser-based OAuth flow
```

### 2. Run the REPL (Interactive Mode)

```bash
cd /Users/dev/.openclaw/workspace/tastecode/rust
./target/debug/tastecode
```

**First command inside REPL:** `/doctor`  
(This verifies your setup and runs health checks)

### 3. One-Shot Commands

```bash
# Summarize repository:
./target/debug/tastecode "summarize this repository"

# Explain a specific file:
./target/debug/tastecode "explain rust/crates/runtime/src/lib.rs"

# JSON output for scripting:
./target/debug/tastecode --output-format json prompt "status"
```

## Common Commands

### Interactive REPL (after running `./target/debug/tastecode`)

- `/doctor` - Health check & diagnostic
- `/status` - Show current workspace status
- `/cost` - Track token usage and costs
- `/config` - View runtime configuration
- `/session` - Session management
- `/model` - Change active model
- `/permissions` - Modify permission mode
- `/help` - List all commands

### Permission Modes

```bash
./target/debug/tastecode --permission-mode read-only "read file.txt"
./target/debug/tastecode --permission-mode workspace-write "update README.md"
./target/debug/tastecode --permission-mode danger-full-access "run destructive command"
```

Available modes: `read-only`, `workspace-write`, `danger-full-access`

### Model Selection

Supported model aliases:
- `opus` → claude-opus-4-6
- `sonnet` → claude-sonnet-4-6  
- `haiku` → claude-haiku-4-5-20251213

```bash
./target/debug/tastecode --model sonnet "review this code"
```

## Session Management

Sessions are persisted in `.tastecode/sessions/` within the workspace.

```bash
# Resume latest session:
./target/debug/tastecode --resume latest

# Inspect a specific session:
./target/debug/tastecode --resume latest /status /diff
```

## Verification Tests

Run the test suite to verify everything works:

```bash
cd rust
cargo test --workspace
```

Or run the mock parity harness for Anthropic-compatible testing:

```bash
cd rust
./scripts/run_mock_parity_harness.sh
```

## Workspace Info

- **Binary location:** `rust/target/debug/tastecode` (37MB)
- **Git branch:** main (clean state)
- **OS:** macOS aarch64
- **Sandbox:** Not active on macOS (requires Linux with unshare)

## Next Steps

1. Set your API key or run `./target/debug/tastecode login`
2. Start the REPL: `./target/debug/tastecode`
3. Run `/doctor` to verify setup
4. Explore features and start using! 🦀

---

**Questions?** Check:
- [USAGE.md](rust/USAGE.md) - Full usage guide
- [README.md](README.md) - Project overview
- [PHILOSOPHY.md](PHILOSOPHY.md) - Project intent
- [ROADMAP.md](ROADMAP.md) - Active development roadmap

**Community:** [UltraWorkers Discord](https://discord.gg/5TUQKqFWd)
