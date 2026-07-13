// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package railway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestBeginAuthCreatesPKCEURLAndPendingState verifies the behavior covered by begin auth
// creates pkceurl and pending state.
func TestBeginAuthCreatesPKCEURLAndPendingState(t *testing.T) {
	client := NewClient(DefaultStorePath(t.TempDir()))

	out, err := client.BeginAuth(AuthStartInput{
		ClientID:    "client-test",
		RedirectURI: "http://127.0.0.1:3000/callback",
		State:       "state-test",
		Scopes:      []string{"openid", "project:member"},
	})
	if err != nil {
		t.Fatalf("BeginAuth: %v", err)
	}
	if !strings.HasPrefix(out.AuthURL, AuthorizationURL+"?") {
		t.Fatalf("auth url = %q", out.AuthURL)
	}
	for _, want := range []string{"client_id=client-test", "state=state-test", "code_challenge_method=S256", "prompt=consent"} {
		if !strings.Contains(out.AuthURL, want) {
			t.Fatalf("auth url missing %s: %s", want, out.AuthURL)
		}
	}
	if out.CodeVerifier == "" || out.CodeChallenge == "" {
		t.Fatalf("expected PKCE verifier/challenge: %#v", out)
	}
	if _, err := os.Stat(out.PendingPath); err != nil {
		t.Fatalf("pending file was not created: %v", err)
	}
}

// TestStatusReportsDisconnectedWithoutToken verifies the behavior covered by status reports
// disconnected without token.
func TestStatusReportsDisconnectedWithoutToken(t *testing.T) {
	t.Setenv("RAILWAY_API_TOKEN", "")
	client := NewClient(DefaultStorePath(t.TempDir()))

	status := client.Status()
	if status.Connected || !status.NeedsAuth {
		t.Fatalf("unexpected status: %#v", status)
	}
}

// TestStatusUsesTasteCodeManagedEnvToken verifies the behavior covered by status uses taste
// code managed env token.
func TestStatusUsesTasteCodeManagedEnvToken(t *testing.T) {
	t.Setenv("RAILWAY_API_TOKEN", "managed-token")
	client := NewClient(DefaultStorePath(t.TempDir()))

	status := client.Status()
	if !status.Connected || status.NeedsAuth || status.Mode != "tastecode_managed" {
		t.Fatalf("unexpected status: %#v", status)
	}
}

// TestGraphQLUsesStoredBearerToken verifies the behavior covered by graph ql uses stored bearer token.
func TestGraphQLUsesStoredBearerToken(t *testing.T) {
	t.Setenv("RAILWAY_API_TOKEN", "")
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		if payload["query"] != "query { me { name } }" {
			t.Fatalf("unexpected query: %#v", payload)
		}
		_, _ = w.Write([]byte(`{"data":{"me":{"name":"TasteCode"}}}`))
	}))
	defer server.Close()

	client := NewClient(DefaultStorePath(t.TempDir()))
	client.HTTPClient = server.Client()
	if err := client.SaveToken(&Token{
		AccessToken: "access-test",
		TokenType:   "Bearer",
		ExpiresAt:   time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}
	out, err := client.graphQLToURL(server.URL, GraphQLInput{Query: "query { me { name } }"})
	if err != nil {
		t.Fatalf("GraphQL: %v", err)
	}
	if gotAuth != "Bearer access-test" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	data := out["data"].(map[string]interface{})
	me := data["me"].(map[string]interface{})
	if me["name"] != "TasteCode" {
		t.Fatalf("unexpected output: %#v", out)
	}
}
