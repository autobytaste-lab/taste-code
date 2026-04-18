# OpenClaw Integration Guide 🦀

**TasteCode is now ready to be controlled by OpenClaw!**

## How to Use TasteCode from OpenClaw

### Method 1: Direct Command Execution

You can run TasteCode commands directly through OpenClaw's exec tool:

```bash
# Start the interactive REPL
cd /Users/dev/.openclaw/workspace/tastecode/rust && ./target/debug/tastecode

# One-shot prompt (no REPL)
cd /Users/dev/.openclaw/workspace/tastecode/rust && ./target/debug/tastecode "summarize this repository"

# With specific model and permissions
cd /Users/dev/.openclaw/workspace/tastecode/rust && \
  ANTHROPIC_API_KEY="sk-ant-..." \
  ./target/debug/tastecode --model sonnet --permission-mode workspace-write "refactor the API module"
```

### Method 2: Session-Based Workflows

For longer tasks that need context persistence:

```bash
# Start a session (preserves state across commands)
cd /Users/dev/.openclaw/workspace/tastecode/rust && \
  ./target/debug/tastecode --resume latest "continue the previous task"

# Inspect existing sessions
./target/debug/tastecode --resume latest /status
```

### Method 3: Automated Scripting with JSON Output

For programmatic access and automation pipelines:

```bash
cd /Users/dev/.openclaw/workspace/tastecode/rust && \
  ./target/debug/tastecode --output-format json prompt "status" | jq .
```

## Recommended Workflow Patterns

### Pattern A: Quick Code Review
```bash
./target/debug/tastecode --model sonnet "review this diff and suggest improvements"
```

### Pattern B: Multi-Step Refactoring
1. Start REPL: `./target/debug/tastecode`
2. Run `/doctor` (first time)
3. Use interactive commands for iterative work
4. Sessions auto-save to `.tastecode/sessions/`

### Pattern C: Batch Processing
```bash
for file in src/**/*.rs; do
  ./target/debug/tastecode "explain $file" >> explanations.md
done
```

## Environment Setup Checklist

- ✅ **Repository cloned:** `/Users/dev/.openclaw/workspace/tastecode`
- ✅ **Built successfully:** Binary at `rust/target/debug/claw` (37MB)
- ⚠️ **Authentication required:** Set API key or run OAuth login

### Quick Authentication Setup

**Option A: Environment Variable**
```bash
export ANTHROPIC_API_KEY="sk-ant-your-key-here"
# Or add to ~/.zshrc for persistence
echo 'export ANTHROPIC_API_KEY="sk-ant-your-key-here"' >> ~/.zshrc
source ~/.zshrc
```

**Option B: OAuth Login (Interactive)**
```bash
cd /Users/dev/.openclaw/workspace/tastecode/rust
./target/debug/tastecode login
# Browser-based authentication flow
```

## Integration Examples

### Example 1: Code Analysis Pipeline

```bash
#!/bin/bash
# Analyze a repository with TasteCode

cd /Users/dev/.openclaw/workspace/tastecode/rust

export ANTHROPIC_API_KEY="sk-ant-..."

echo "=== Repository Overview ==="
./target/debug/tastecode prompt "summarize this repository structure"

echo -e "\n=== Key Files Analysis ==="
./target/debug/tastecode prompt "identify the 5 most critical files and explain their purpose"

echo -e "\n=== Technical Debt Review ==="
./target/debug/tastecode prompt --model sonnet "analyze code quality and identify potential technical debt"
```

### Example 2: Interactive Refactoring Session

```bash
# Start an interactive session that persists state
cd /Users/dev/.openclaw/workspace/tastecode/rust
./target/debug/tastecode

# Inside REPL (type these commands):
/doctor              # Health check first time
/model sonnet        # Use Sonnet model
/permissions workspace-write  # Allow file modifications
"Refactor the API module to use dependency injection"
```

### Example 3: Automated Testing with Mock Service

```bash
# Run tests against mock Anthropic service (no API key needed)
cd /Users/dev/.openclaw/workspace/tastecode/rust

cargo run -p mock-anthropic-service -- --bind 127.0.0.1:8443 &
./target/debug/tastecode --model haiku "test with mock service"

# Or run the full parity harness
./scripts/run_mock_parity_harness.sh
```

## Security Considerations

### Permission Modes

Always use the principle of least privilege:

- **`read-only`** - Safe for analysis, reading files only
- **`workspace-write`** - Required for modifications (recommended default)
- **`danger-full-access`** - Use with extreme caution; can execute arbitrary commands

```bash
# Safer approach: use read-only by default
./target/debug/tastecode --permission-mode read-only "read this file"

# Escalate only when needed
./target/debug/tastecode --permission-mode workspace-write "update the config"
```

### Sandbox Limitations

On macOS, sandbox isolation is not fully available (requires Linux with `unshare`). The system falls back to:
- Filesystem mode: `workspace-only`
- No namespace isolation

For better security on Linux systems, consider using Docker containers.

## Troubleshooting

### Issue: "No API key or saved OAuth credentials found"
**Solution:** Set `ANTHROPIC_API_KEY` environment variable or run `./target/debug/tastecode login`

### Issue: "Sandbox was requested but is not currently active"
**Status:** Expected on macOS. This is a warning, not an error. The system will use workspace-only mode safely.

### Issue: Commands hang or timeout
**Solution:** Check if you're in the correct directory (`rust/`) and that authentication is set up properly.

### Issue: Session not resuming
**Check:** Sessions are stored in `.tastecode/sessions/` within the workspace root. List them with:
```bash
ls -la /Users/dev/.openclaw/workspace/tastecode/.tastecode/sessions/
```

## Best Practices

1. **Always run `/doctor` first** after initial setup or when things seem off
2. **Use sessions for multi-step tasks** to maintain context and state
3. **Start with read-only permissions** and escalate only when needed
4. **Save important work regularly** - sessions auto-save but explicit saves are safer
5. **Review outputs before executing destructive commands** - especially with `danger-full-access`

## Getting Help

- **Full documentation:** Read [USAGE.md](rust/USAGE.md) in the repo
- **Project philosophy:** See [PHILOSOPHY.md](PHILOSOPHY.md)
- **Development roadmap:** Check [ROADMAP.md](ROADMAP.md)
- **Community support:** Join [UltraWorkers Discord](https://discord.gg/5TUQKqFWd)

## Next Steps

1. Set up your API key or OAuth authentication
2. Run the REPL and execute `/doctor` to verify setup
3. Start with simple prompts, then explore advanced features
4. Use sessions for complex multi-step workflows
5. Experiment with different permission modes based on task requirements

---

**Happy coding! 🦀✨**
