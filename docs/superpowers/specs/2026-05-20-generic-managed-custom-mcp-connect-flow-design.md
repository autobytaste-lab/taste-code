# Generic Managed-vs-Custom MCP Connect Flow Design

Date: 2026-05-20

## Goal

Improve the generic beginner MCP/provider connect flow so users do not have to understand setup strategy before connecting a tool. When a provider supports a TasteCode-managed setup path, the connect dialog should recommend that path by default. User-managed custom setup remains available as an advanced option.

The first version is intentionally narrow: improve the UI recommendation and explanation using existing backend setup/auth behavior. It does not add new provider-specific automation, remember user preferences, or expand backend auth handling.

## Context

TasteCode already has a Go runtime and Flutter desktop UI with MCP/provider marketplace and connect surfaces. Recent work added beginner marketplace models and connect dialog behavior. The current next step is to make the shared connect decision clearer for beginners across providers.

Relevant existing areas include:

- Flutter MCP/provider marketplace and connect components under `clients/flutter/tastecode_ui/lib/src/components/`.
- Runtime data models in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.
- Go web/runtime MCP provider handlers under `go/internal/webui/`.
- Existing provider marketplace tests and runtime model tests.

The implementation should avoid broad refactors because the current workspace has many active changes. The design should fit existing component boundaries and preserve current backend behavior.

## Product Behavior and Scope

The connect dialog presents one recommended beginner path and one advanced path.

When a provider supports TasteCode-managed setup:

- Show TasteCode-managed setup as the default recommendation.
- Make the primary action outcome-oriented, for example **Connect with TasteCode**.
- Explain that TasteCode uses the built-in setup flow when available.
- Keep existing confirmation, auth, permission, or review steps intact.

When a provider requires user-managed setup:

- Do not show a managed recommendation.
- Show custom setup as the main path.
- Explain that this provider currently requires the user's own setup.

When metadata is missing or incomplete:

- Avoid guessing.
- Show a safe explanatory fallback.
- Prefer showing existing manual/custom instructions if they are available.

Out of scope for v1:

- New backend-managed auth automation.
- Provider-specific onboarding copy for top providers.
- Remembering a user's managed/custom preference.
- Changing permission semantics or silently connecting tools.

## UI Structure and Copy

The connect dialog should use beginner-facing language first and protocol details only where needed.

### Header

The header shows the provider name and icon when available. It includes a short sentence such as:

> TasteCode can help connect this tool for you.

### Recommended setup card

Rendered when managed setup is available.

- Label: **Recommended**
- Title: **TasteCode-managed setup**
- Description: "TasteCode uses the built-in setup flow for this provider when available."
- Primary button: **Connect with TasteCode**
- Reassurance text: "You can review permissions before anything is connected."

### Advanced setup disclosure

Rendered when custom setup is available. It is collapsed by default when managed setup is available.

- Label: **Advanced**
- Title: **Use your own setup**
- Description: "Choose this if you already manage your own MCP server, command, OAuth app, API key, or environment variables."

When expanded, the disclosure shows the existing custom setup controls or instructions. Existing validation and error behavior remains unchanged.

### Custom-only fallback

Rendered when managed setup is unavailable but custom setup is available.

Suggested copy:

> This provider currently requires your own setup.

The dialog then shows the custom setup controls as the main path rather than hiding them behind an advanced disclosure.

### Copy rules

The first screen should avoid protocol-first wording such as "MCP transport," "manifest," "server JSON," or "environment variable injection." Those details can appear inside advanced instructions only when required.

## Architecture and Data Flow

This is primarily a Flutter UI/model refinement with minimal backend dependency.

The Go runtime remains the source of provider capabilities and marketplace metadata. Flutter maps that metadata into a small connect-flow view model that can answer:

- Does this provider support TasteCode-managed setup?
- Is custom setup available?
- What action/copy should the managed path show?
- What existing custom setup instructions or controls should be shown?

Possible model fields or derived properties include:

- `supportsManagedSetup`
- `managedSetupLabel`
- `customSetupAvailable`
- existing setup/auth/manual details

If current metadata already distinguishes hosted, bundled, managed, template, or custom setup paths, Flutter can derive these properties without changing the wire contract. If not, add the smallest backward-compatible field to the runtime model and tests.

Rendering logic:

1. If `supportsManagedSetup == true`, render the recommended managed card plus collapsed advanced custom setup when custom setup is also available.
2. If `supportsManagedSetup == false` and custom setup is available, render custom setup as the primary path.
3. If neither path is available or metadata is incomplete, render a safe fallback with troubleshooting or existing manual details if present.

The backend should not implement new auth automation for this version. It only needs to provide enough metadata for the UI to make a correct recommendation.

## Error Handling and Edge Cases

The flow handles uncertainty conservatively.

- **Managed setup unavailable:** show custom setup directly and explain that user-managed setup is required.
- **Metadata incomplete:** do not recommend a path. Show neutral fallback copy and any available manual instructions.
- **Managed setup fails:** keep existing backend failure behavior, but use clearer visible copy where possible: "TasteCode-managed setup could not complete. You can try again or use your own setup."
- **Custom setup errors:** preserve existing validation and error behavior for missing commands, API keys, OAuth settings, or environment variables.
- **Permissions and safety:** do not imply silent connection. Existing review, confirmation, permission, and auth prompts remain unchanged.

The UI recommendation should simplify the choice without hiding risk.

## Testing Plan

### Runtime/model tests

- Provider metadata can represent managed setup availability.
- Providers without managed setup still deserialize and render safely.
- Older metadata without the new/derived capability behaves safely and does not produce a false managed recommendation.

### Flutter widget tests

- A provider with managed setup shows the recommended card, primary **Connect with TasteCode** action, and collapsed advanced setup.
- Expanding advanced setup reveals existing custom instructions or controls.
- A provider without managed setup shows custom setup as the main path.
- Missing or incomplete metadata shows a safe fallback rather than an incorrect recommendation.

### Regression checks

- Existing provider connect tests continue passing.
- Runtime model tests continue passing.
- The beginner marketplace/connect dialog remains usable with clear headings, button labels, and disclosure state.

## Acceptance Criteria

1. Beginners see TasteCode-managed setup as the default when it is available.
2. User-managed custom setup remains accessible as an advanced path.
3. Providers without managed setup are not misrepresented.
4. The feature does not require new backend auth automation.
5. Tests cover managed, custom-only, and fallback rendering paths.
6. Existing permission, confirmation, and auth semantics are preserved.

## Implementation Boundaries

Keep the implementation focused on the shared connect flow. Do not redesign the full marketplace, add provider-specific walkthroughs, or refactor unrelated plugin/MCP code. Any model changes should be additive and backward-compatible.
