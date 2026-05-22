package plugintool

import (
	"strings"
	"testing"
)

func TestRedactSecretsMasksSecretLikeValues(t *testing.T) {
	input := `token="secret-token" api_key=abc123 password: hunter2 normal text`
	got := RedactSecrets(input)
	for _, leaked := range []string{"secret-token", "abc123", "hunter2"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("redacted text leaked %q: %q", leaked, got)
		}
	}
	if strings.Count(got, "[REDACTED]") < 3 {
		t.Fatalf("expected multiple redactions, got %q", got)
	}
}
