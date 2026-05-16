# MCP Provider Manager User-Visible Provider Display

Date: 2026-05-16

## Goal

Update the MCP provider manager display so user-facing provider APIs show only MCP providers that users installed or configured, rather than TasteCode's bundled/built-in MCP providers. Built-in and bundled MCP providers must remain available internally for runtime/tool use; this is a display/API visibility change, not a runtime registration change.

## Decisions

- Apply the change to `/api/mcp/providers` and response payloads reused by provider-manager actions.
- Keep legacy manual MCP servers visible for compatibility.
- Keep marketplace-installed providers visible.
- Keep custom/deep-link-installed providers visible.
- Hide TasteCode bundled/built-in plugin MCP providers from user-facing provider-manager responses.
- Do not hide or disable providers inside the runtime, MCP manager, plugin manager, or internal lookup paths.

## Current Context

The relevant provider compilation flow is in Go:

- `go/internal/mcpprovider/provider.go` defines provider origins and `Compile`, which returns a complete `mcpprovider.Response`.
- `go/internal/webui/plugin_mcp_handlers.go` exposes `/api/mcp/providers` through `handleMCPProviders` and builds responses through `(*Server).mcpProvidersResponse()`.
- `mcpProvidersResponse()` currently returns the complete result of `mcpprovider.Compile(...)`.
- Marketplace and custom install handlers in `plugin_mcp_handlers.go` include `s.mcpProvidersResponse()` in their success payloads.
- Flutter renders the returned list in `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart` and `clients/flutter/tastecode_ui/lib/src/components/mcp_provider_widgets.dart`.

## Architecture

Keep `mcpprovider.Compile` complete and internal. It should continue to collect plugin-backed providers, MCP-connect providers, marketplace/manual config providers, failures, tool counts, and runtime status snapshots.

Add a small, explicit user-visible filtering boundary for provider-manager responses. The filter should take a `mcpprovider.Response` and return a response with hidden providers removed while preserving failures and provider ordering among visible items.

Suggested API shape:

```go
func UserVisibleResponse(response Response) Response
func UserVisibleProvider(provider Provider) bool
```

The function can live in `go/internal/mcpprovider/provider.go` or a focused new file in the same package, for example `visibility.go`. Keeping the logic in `mcpprovider` makes it reusable and testable without tying the rule to web handlers.

`(*Server).mcpProvidersResponse()` should continue to return the complete internal response for lifecycle actions and internal lookups. Add a separate method for display responses, for example:

```go
func (s *Server) userVisibleMCPProvidersResponse() mcpproviderpkg.Response {
    return mcpproviderpkg.UserVisibleResponse(s.mcpProvidersResponse())
}
```

Use the user-visible method for:

- `handleMCPProviders`
- marketplace install success payloads returned to Flutter
- custom install success payloads returned to Flutter
- provider action responses that refresh the provider manager UI after enable, retry, approval, secret, or OAuth actions

Keep internal paths such as `findMCPProvider`, lifecycle state application, runtime config resolution, and activation lookup on the complete response.

## Visibility Rules

Visible providers:

- `OriginMarketplace`
- `OriginManual`, including legacy manual servers and custom/deep-link remote installs currently represented as manual metadata
- Future explicit user-installed origins, once added intentionally

Hidden providers:

- `OriginBundledPlugin`
- `OriginBuiltinPlugin`
- Plugin-origin TasteCode providers that are part of the app instead of user-installed provider-manager entries

External plugin-origin providers should not be shown by default in `/api/mcp/providers` unless product requirements later distinguish user-installed plugins from bundled TasteCode plugin MCP providers. This keeps the provider manager focused on MCP marketplace/custom/manual installs rather than the broader plugin system.

`OriginMCPConnect` providers are hidden from `/api/mcp/providers` for this design. They may be runtime-capable, but they are not marketplace/custom/manual provider-manager entries under the current requirement. If a future MCP-connect flow becomes a user-facing marketplace/custom install path, it should add explicit installed-provider metadata or a new user-installed origin and update this visibility rule with tests.

Unknown future origins should require an explicit decision. The filter should avoid silently exposing new bundled/internal origins. A conservative default is to show only the known visible origins listed above, plus any explicitly approved user-installed origin.

## Data Flow

1. Plugin manager, runtime config, MCP manager, and plugin secrets feed into `mcpprovider.Compile`.
2. `Compile` returns the complete internal provider response.
3. WebUI provider-manager endpoints call the user-visible response wrapper before serializing JSON to Flutter.
4. Flutter receives only user-visible providers and renders them without additional filtering logic.
5. Runtime and lifecycle methods continue using the complete response so hidden providers remain functional internally.

Install flows remain unchanged except for response shaping:

- Marketplace install still writes MCP server config and installed-provider metadata with `OriginMarketplace`.
- Custom remote install still writes MCP server config and metadata with `OriginManual`.
- Both install handlers return a filtered provider response so Flutter sees the newly installed provider but not bundled/built-in TasteCode providers.

## Error Handling and Edge Cases

The filter is non-destructive. It must not mutate settings, remove secrets, change enabled state, stop MCP servers, or alter runtime registration.

Marketplace catalog, template rendering, install, activation, OAuth, retry, and secret errors keep their existing behavior. The only change is which providers appear in successful provider-manager response bodies.

Doctor/readiness responses can remain complete unless a separate user-facing surface displays raw doctor rows independently. Flutter currently associates diagnostics with providers it received, so hidden providers should not appear in the provider list even if doctor data remains complete.

Legacy manual MCP servers stay visible so existing users do not lose manageability for hand-authored MCP config.

## Testing

Add unit coverage around the visibility rule in `go/internal/mcpprovider`:

- A response containing bundled plugin, built-in plugin, marketplace, and manual providers returns only marketplace and manual providers.
- Failures are preserved.
- Provider order among visible providers is preserved.
- Unknown origins are handled according to the conservative rule chosen during implementation.

Add WebUI/API coverage around `/api/mcp/providers`:

- The endpoint response hides bundled/built-in plugin-origin providers.
- The endpoint still returns marketplace providers.
- The endpoint still returns manual legacy providers.

Add install-flow regression coverage where practical:

- Marketplace install success payload includes the installed marketplace provider in its `providers` response.
- Custom install success payload includes the installed manual/custom provider in its `providers` response.
- Built-in/bundled plugin providers are absent from these success payloads.

Runtime non-regression should be covered by ensuring internal helpers such as `findMCPProvider` and lifecycle application still use the complete response and can resolve hidden providers when needed.

Flutter widget tests are optional because the filtering belongs at the API boundary. Existing widgets should continue rendering whatever provider list they receive.

## Out of Scope

- Removing bundled/built-in TasteCode MCP providers from runtime registration.
- Disabling or uninstalling any MCP providers.
- Changing plugin marketplace display outside the MCP provider-manager response.
- Redesigning the Flutter MCP provider layout.
- Changing MCP catalog fetch behavior.

## Acceptance Criteria

- `/api/mcp/providers` no longer returns bundled/built-in TasteCode plugin MCP providers.
- `/api/mcp/providers` still returns marketplace-installed MCP providers.
- `/api/mcp/providers` still returns legacy manual MCP servers.
- Marketplace/custom install success payloads return user-visible provider lists and include the newly installed provider.
- Internal runtime/lifecycle paths still operate on the complete provider list.
- Tests document the visibility rule and prevent regressions.
