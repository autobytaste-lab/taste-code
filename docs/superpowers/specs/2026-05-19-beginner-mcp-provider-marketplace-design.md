# Beginner-Friendly MCP Provider Marketplace Design

Date: 2026-05-19

## Goal

Make the MCP Provider Marketplace in TasteCode easy for complete beginners to use while keeping the product label "MCP Providers." The first version should optimize for this happy path:

> Browse marketplace → click Connect → sign in or paste a key only if asked → Done.

The design should make MCP feel like a useful app/tool connection system rather than a developer configuration surface.

## Current Context

The existing codebase already has most of the needed infrastructure:

- Flutter marketplace UI in `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`.
- MCP provider cards and detail widgets in `clients/flutter/tastecode_ui/lib/src/components/mcp_provider_widgets.dart`.
- Existing marketplace and manual/custom dialogs in `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart`.
- Runtime data models in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.
- Backend MCP provider handlers in `go/internal/webui/plugin_mcp_handlers.go`.

Existing backend support includes catalog fetch, template install, custom provider install, provider enable/disable, secret setting, OAuth start, retry, provider status, and doctor/readiness diagnostics.

## Product Experience

The MCP Providers tab should become a beginner-friendly marketplace without hiding the MCP name. The top of the page should briefly explain:

> MCP Providers let TasteCode connect to apps and tools, so it can search, read, deploy, or manage work for you.

The first browsing surface should be organized by use-case categories instead of raw provider/configuration lists. Example categories:

- Manage code
- Search the web
- Deploy apps
- Read documents
- Work with data
- Automation

Each category shows provider cards relevant to that job. Cards should make setup effort obvious first:

- **Sign in** with smaller technical detail: OAuth
- **Paste a key** with smaller technical detail: API key
- **Run locally** with smaller technical detail: local command

The existing raw/custom/manual MCP setup remains available, but it should move behind an **Advanced** action. Beginners should not see source commands, server keys, JSON, smoke tests, or transport names during the normal marketplace flow.

## Connect Flow

When the user clicks **Connect** on a provider card, TasteCode opens a focused setup modal or drawer. The setup UI shows one clear step at a time.

### Sign in providers

The modal shows a title such as:

> Connect GitHub

It has one primary action:

> Sign in with GitHub

After OAuth completes, TasteCode enables the provider, refreshes provider status, closes the modal, and shows the provider as **Connected**.

### Paste a key providers

The modal shows:

> Paste your API key

It includes one password-style input and one primary **Connect** button. The first version does not include long instructions, provider-specific key walkthroughs, or AI assistance for finding keys. It assumes the user already has the key.

### Run locally providers

The modal explains:

> This provider runs on your computer.

If TasteCode can install or start the provider automatically, the modal should expose that single action. If not, it should show a short plain-language message and keep command details collapsed behind an advanced disclosure.

### Success behavior

On success, the setup modal closes automatically. The provider card/status updates to **Connected**.

### Failure behavior

On failure, the modal stays open and shows one plain-language error plus a **Retry** button. Technical details are not shown by default.

Example:

> Could not connect GitHub. Please try again.

## Architecture and Component Boundaries

This design should build on the existing code instead of replacing it.

### Flutter UI boundaries

`_PluginMarketplacePage` should remain the orchestrator for provider loading, catalog loading, selected provider state, install actions, OAuth polling, status polling, and refresh actions.

New UI logic should be split into focused units:

1. **Marketplace category model**
   - Groups catalog templates into beginner-facing use-case categories.
   - Uses explicit template metadata when available.
   - Falls back to heuristics from provider key, display name, description, command, URL, and homepage.

2. **Beginner marketplace view**
   - Renders category sections and beginner-friendly provider cards.
   - Receives templates, installed providers, busy state, and callbacks as inputs.
   - Does not make backend calls directly.

3. **Setup flow modal/drawer**
   - Owns only setup-step UI for the selected provider.
   - Shows the proper beginner setup label: Sign in, Paste a key, or Run locally.
   - Delegates install, OAuth, secret, enable, retry, and refresh actions to `_PluginMarketplacePage` callbacks.

4. **Advanced entry point**
   - Existing custom/manual dialogs stay available behind **Advanced**.
   - Advanced users keep current capabilities without exposing them to beginners by default.

### Backend boundaries

The backend already supports the required operations. Backend changes should be minimal and additive.

If catalog metadata is insufficient, add or normalize fields such as:

- category/use-case tags
- setup type
- display name
- short beginner-facing description
- technical setup detail

The Flutter UI should not need to understand raw MCP server JSON to render the beginner flow.

## Data Flow

1. User opens **MCP Providers**.
2. Flutter fetches installed providers and marketplace catalog using existing callbacks.
3. UI groups marketplace templates into use-case categories.
4. User clicks **Connect**.
5. Setup modal opens for that provider.
6. Depending on setup type:
   - **Sign in** starts OAuth, then polls existing provider status.
   - **Paste a key** stores the secret through the existing secret/update flow, installs/enables the provider, then refreshes providers.
   - **Run locally** uses the existing template/custom install path where supported, with advanced command details hidden.
7. On success, the modal closes and the provider card shows **Connected**.
8. On failure, the modal stays open and shows one plain-language error with **Retry**.

## Error Handling

Beginner-facing errors should be short and action-oriented. Technical backend failures should map to simple categories:

- Missing credentials: “This provider needs a key before it can connect.”
- OAuth/sign-in expired: “Sign-in did not finish. Please try again.”
- Unreachable provider: “TasteCode could not reach this provider.”
- Local command/runtime problem: “This provider could not start on your computer.”
- Unknown error: “Could not connect this provider. Please try again.”

Only **Retry** is required in the beginner flow. Advanced diagnostic details can remain in provider detail and doctor surfaces, but they should not be default setup content.

## Testing Plan

The implementation plan should include:

- Flutter widget tests for category rendering, setup labels, connected state, success modal close, and simple failure messages.
- Model/unit tests for setup-type labeling and category fallback grouping.
- Backend tests only if new catalog metadata normalization is added.
- Regression checks that existing advanced/manual flows still open from **Advanced**.
- Regression checks that existing provider enable, retry, OAuth, secret setting, and status refresh behavior still works.

## Scope

In scope for the first implementation:

- Beginner-facing category browsing for marketplace providers.
- Friendly setup labels with smaller technical detail.
- One-step-at-a-time connect modal/drawer.
- Simple success and failure behavior.
- Advanced entry point for custom/manual MCP setup.

Out of scope for the first implementation:

- Renaming MCP Providers to Connected Apps, Tools Marketplace, or Integrations.
- Full provider-specific API key walkthroughs.
- AI chat helper for finding keys.
- Rebuilding backend MCP provider infrastructure.
- Removing existing advanced/manual MCP capabilities.
