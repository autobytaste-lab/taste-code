# Team Agents

This directory stores reusable TasteCode team/autonomous-agent payloads.

## Codebase Analysis Team

Payload: `codebase-analysis-team.json`

Purpose: launch focused lanes for codebase analysis:

1. Stack and integrations
2. Architecture and entrypoints
3. Testing and quality
4. Risks and conventions

Recommended launch from the repository root:

```bash
cd /Users/dev/autobytaste/taste-code/go
go run ./cmd/tastecode --permission-mode workspace-write prompt \
  "Use the autonomous tool with the JSON payload in /Users/dev/autobytaste/taste-code/.planning/team-agents/codebase-analysis-team.json to analyze the codebase. Preserve unrelated changes and update only .planning/codebase docs if you write files."
```

The payload is intentionally read-mostly (`isolate_workspace: false`) and targets `.planning/codebase/*` as expected outputs.
