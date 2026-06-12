# Plugin MCP Provider-First Builder Design

## Purpose

Update TasteCode's AutoByTaste Plugin MCP Builder so its default mental model is provider-first:

> An MCP server provides tools, resources, and prompts. TasteCode configures, discovers, verifies, and optionally wraps that provider.

The current builder guidance and behavior still lean toward generating a TasteCode plugin bundle as the primary artifact. That is useful for workflow/helper integrations, but it is misleading when a repository already contains a native MCP server. In native MCP cases, the builder should produce an MCP provider report/setup guide by default. A TasteCode plugin bundle should be generated only when explicitly requested or when no native MCP server exists and the repository is merely a wrapper candidate.

## Scope

In scope:

- Revise `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md` to describe MCP servers as the tool providers and TasteCode plugins as optional helper/wrapper UX.
- Update `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py` so `plugin_mcp_build` defaults to provider-report output for `native_mcp` repositories.
- Add a schema option such as `bundle` to request optional plugin bundle generation for native MCP repositories.
- Preserve existing explicit bundle-generation actions.
- Update focused tests for manifest schema, native-MCP default output, native-MCP bundle opt-in, wrapper-candidate fallback output, status listing, and skill guidance.

Out of scope:

- New Flutter UI.
- Full MCP runtime rewrites.
- Automatic installation into `go/plugins`.
- Live credential handling beyond existing redacted acceptance semantics.
- Replacing existing action names or strategy names.

## Current Context

Relevant files:

- `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`
- `go/plugins/AutoByTaste/tools/plugin_mcp_builder.py`
- `go/plugins/AutoByTaste/tools/plugin_mcp_builder_test.py`
- `go/plugins/AutoByTaste/tools/AutoByTaste.py`
- `go/plugins/AutoByTaste/tools/AutoByTaste_test.py`
- `go/plugins/AutoByTaste/plugin.json`

Existing builder actions:

- `plugin_mcp_analyze_repo`
- `plugin_mcp_generate_bundle`
- `plugin_mcp_acceptance`
- `plugin_mcp_build`
- `plugin_mcp_status`

Existing strategies should remain compatible:

- `native_mcp`
- `wrapper_candidate`
- `unsupported`

## Design Overview

Separate the builder into three conceptual layers:

1. **Provider analysis**
   - Clones or updates the repository.
   - Detects runtime, native MCP evidence, wrapper/API/CLI evidence, required secrets, recommended startup command, and smoke-test hints.
   - Keeps current strategy names for compatibility.

2. **Provider report**
   - New primary artifact for `native_mcp` builds.
   - Describes the MCP server as the source of tools/resources/prompts.
   - Includes suggested TasteCode `mcpServers` config, transport, command, args, secret prompts, expected discovery path, smoke tests, acceptance states, and recovery steps.

3. **Plugin bundle generation**
   - Explicit or fallback path.
   - For `native_mcp`, only runs when the user requests a bundle, for example with `bundle: true`.
   - For `wrapper_candidate`, remains the default artifact because no native MCP provider was detected.
   - For `unsupported`, no bundle is generated.

## Artifact Model

For native MCP builds, write provider artifacts under the existing run directory:

- `.tastecode/plugin-mcp-builder/runs/<run_id>/analysis.json`
- `.tastecode/plugin-mcp-builder/runs/<run_id>/provider-report.json`
- optionally `.tastecode/plugin-mcp-builder/runs/<run_id>/provider-guide.md`
- `.tastecode/plugin-mcp-builder/runs/<run_id>/summary.json`

A native-MCP `summary.json` should not require `plugin_path`. It should include fields such as:

- `run_id`
- `state`
- `strategy: native_mcp`
- `analysis_path`
- `provider_report_path`
- optional `provider_guide_path`
- optional `plugin_path` only when a bundle was requested and generated
- `next_steps`

For wrapper candidates, the existing generated plugin bundle path remains valid, but the summary should make the fallback nature explicit:

- `strategy: wrapper_candidate`
- `plugin_path`
- `analysis_path`
- `acceptance_path`
- `artifact_role: fallback_wrapper_plugin` or equivalent explanatory field
- `next_steps` explaining that no native MCP provider was found

## Behavior

### `plugin_mcp_analyze_repo`

Keep the existing basic behavior. The response should continue to return `strategy`, `confidence`, `detected_runtime`, `evidence`, `recommended_command`, `required_secrets`, and `recommended_smoke_tests`.

Provider-first wording can be added in non-breaking fields, but the existing fields should not be renamed.

### `plugin_mcp_build` for `native_mcp`

Default behavior:

1. Clone or update the repository.
2. Analyze it.
3. Build a provider report from the analysis.
4. Run provider-oriented acceptance:
   - static validation of the proposed provider config/report shape,
   - optional live raw protocol acceptance for `initialize`, `tools/list`, and smoke calls,
   - TasteCode runtime acceptance skipped unless a live app context is available.
5. Save provider artifacts and summary.
6. Do not generate a TasteCode plugin bundle unless explicitly requested.

If `bundle: true` is provided:

1. Run the default provider-report path first.
2. Generate the lightweight setup/status plugin bundle as an optional artifact.
3. Include the bundle path in the summary.
4. If bundle generation fails after the provider report succeeds, preserve provider artifacts and return a degraded/partial state with recovery steps.

### `plugin_mcp_build` for `wrapper_candidate`

Default behavior:

1. Clone or update the repository.
2. Analyze it.
3. Generate the current TasteCode plugin-style wrapper draft.
4. Run bundle-oriented acceptance.
5. Mark the output as fallback/secondary because no native MCP server was detected.

### `plugin_mcp_generate_bundle`

Keep this action available. It remains the explicit path for users or agents who want a TasteCode plugin bundle from a saved `analysis.json`, including native MCP analyses.

### `plugin_mcp_status`

Status listing must support both run shapes:

- provider-report runs with no `plugin_path`,
- plugin-bundle runs with `plugin_path`,
- hybrid runs with both provider and bundle artifacts.

It should not assume every successful run generated a plugin bundle.

## Skill Guidance Changes

Rewrite the `tastecode-plugin-mcp-builder` skill so the leading guidance says:

> Prefer MCP server provider mode when a repository already provides an MCP server. The MCP server is the source of tools, resources, and prompts. TasteCode's role is configuration, discovery, verification, setup guidance, and optional UX wrapping.

Concrete guidance changes:

- Replace default language like “build a Plugin MCP integration” with “connect an MCP tool provider.”
- Classify targets as:
  - **Native MCP provider**: produce setup/provider report first.
  - **Wrapper candidate**: draft a TasteCode plugin wrapper only because no native MCP provider exists.
  - **Unsupported**: report missing MCP/API/CLI evidence and recovery steps.
- State that MCP tools come from MCP `tools/list`.
- State that MCP resources come from MCP resource discovery.
- State that TasteCode plugin tools should not duplicate MCP server tools unless they are setup/status/helper actions.
- Move plugin contract language under an “optional helper/wrapper plugin” framing.
- Update success criteria for native MCP providers:
  - settings or preset is described,
  - MCP discovery works,
  - `__list_tools` or equivalent succeeds,
  - acceptance report documents provider readiness,
  - plugin tab visibility is not required unless a helper plugin is generated.

## Acceptance and Error Handling

Provider-first acceptance should use the same layer states as the current builder:

- `ready`
- `blocked`
- `degraded`
- `failed`
- `skipped`

Native MCP provider report acceptance:

- Static layer validates provider report/config shape and confirms no embedded secret values.
- Raw protocol layer is skipped unless `live: true` is set and required dependencies/secrets are available.
- TasteCode runtime layer is skipped unless a live TasteCode app context is available.

Error handling requirements:

- Missing startup command evidence for a native MCP repo should produce a provider report with blocked recovery steps, not silently generate a plugin bundle.
- Missing secrets must be represented as secret prompts/specs, never as secret values.
- `bundle: true` failures should not discard a successful provider report.
- Unsupported repositories should return actionable analysis evidence and next steps.

## Testing Plan

Update or add tests without requiring live external services or credentials.

1. **Manifest schema**
   - Add optional `bundle` input to `go/plugins/AutoByTaste/plugin.json`.
   - Test that the schema exposes it.

2. **Native MCP default build**
   - Update the existing native-MCP build test.
   - Assert default output includes `provider_report_path` and no `plugin_path`.
   - Assert skipped live layers produce a degraded state when appropriate.

3. **Native MCP bundle opt-in**
   - Add a test for `plugin_mcp_build` with `bundle: true`.
   - Assert output includes both provider report and plugin bundle artifacts.

4. **Wrapper candidate default build**
   - Add or update a test confirming wrapper candidates still generate a plugin bundle.
   - Assert the summary labels the artifact as fallback/secondary.

5. **Status listing**
   - Ensure `plugin_mcp_status` lists provider-report runs that lack `plugin_path`.

6. **Skill guidance**
   - Add or update tests asserting the skill includes provider-first language, including “MCP server is the tool provider” or equivalent, and “TasteCode plugin is optional/helper” or equivalent.

## Compatibility

Preserve:

- existing action names,
- existing strategy names,
- explicit bundle generation through `plugin_mcp_generate_bundle`,
- current wrapper-candidate bundle behavior,
- redaction and secret-safety behavior.

Intentional semantic change:

- A default `plugin_mcp_build` for a `native_mcp` repository returns a provider report/setup guide rather than a TasteCode plugin bundle.

## Open Decisions Resolved

- Native MCP default: provider report/setup guide only.
- Native MCP plugin bundle: opt-in with an explicit input such as `bundle: true`.
- Wrapper candidate default: keep current TasteCode plugin-style wrapper draft, but label it fallback/secondary.
- Skill direction: update both guidance and builder behavior so agents and artifacts consistently treat the MCP server as the tool provider.
