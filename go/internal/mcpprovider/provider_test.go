package mcpprovider

import "testing"

func TestVisibleResponseFiltersHiddenProvidersButPreservesFailures(t *testing.T) {
	input := Response{
		Providers: []Provider{
			{ID: "tastecode-builtin@builtin:status", DisplayName: "TasteCode: status", Origin: OriginBuiltinPlugin, UserVisible: false},
			{ID: "github@bundled:github", DisplayName: "GitHub", Origin: OriginBundledPlugin, UserVisible: true},
			{ID: "mcp:docs", DisplayName: "Docs", Origin: OriginManual},
		},
		Failures: []Failure{{Kind: "manifest", Error: "bad manifest"}},
	}

	out := VisibleResponse(input)

	if len(out.Providers) != 2 {
		t.Fatalf("visible providers len = %d: %+v", len(out.Providers), out.Providers)
	}
	if out.Providers[0].ID != "github@bundled:github" || out.Providers[1].ID != "mcp:docs" {
		t.Fatalf("unexpected visible provider order/content: %+v", out.Providers)
	}
	if len(out.Failures) != 1 || out.Failures[0].Error != "bad manifest" {
		t.Fatalf("failures should be preserved: %+v", out.Failures)
	}
}

func TestProviderUserVisibleDefaultsTrueForBackwardCompatibility(t *testing.T) {
	provider := Provider{ID: "legacy-provider", DisplayName: "Legacy"}
	if !providerUserVisible(provider) {
		t.Fatalf("providers without explicit visibility should remain visible: %+v", provider)
	}
}

func TestProviderUserVisibleHonorsExplicitHidden(t *testing.T) {
	provider := Provider{ID: "tastecode-builtin@builtin:status", DisplayName: "TasteCode: status", UserVisible: false}
	if providerUserVisible(provider) {
		t.Fatalf("explicitly hidden provider should not be visible: %+v", provider)
	}
}

func TestProviderVisibilityLeavesNonTasteCodeProviderClassesVisible(t *testing.T) {
	providers := []Provider{
		{ID: "github@bundled:github", Origin: OriginBundledPlugin, UserVisible: true},
		{ID: "mcp-client-docs", Origin: OriginMCPConnect, UserVisible: true},
		{ID: "mcp:docs", Origin: OriginManual, UserVisible: true},
		{ID: "mcp:github", Origin: OriginMarketplace, UserVisible: true},
		{ID: "custom-plugin@external:server", Origin: OriginExternalPlugin, UserVisible: true},
	}
	response := VisibleResponse(Response{Providers: providers})
	if len(response.Providers) != len(providers) {
		t.Fatalf("non-hidden provider classes should remain visible: %+v", response.Providers)
	}
	for i, provider := range response.Providers {
		if provider.ID != providers[i].ID {
			t.Fatalf("provider order changed at %d: got %q want %q", i, provider.ID, providers[i].ID)
		}
	}
}

func TestProviderVisibilityDoesNotHideThirdPartyBuiltinWithoutTasteCodeIdentity(t *testing.T) {
	provider := Provider{ID: "acme@builtin:server", DisplayName: "Acme", Origin: OriginBuiltinPlugin, UserVisible: true}
	response := VisibleResponse(Response{Providers: []Provider{provider}})
	if len(response.Providers) != 1 || response.Providers[0].ID != "acme@builtin:server" {
		t.Fatalf("third-party built-in provider with explicit visibility should remain visible: %+v", response.Providers)
	}
}
