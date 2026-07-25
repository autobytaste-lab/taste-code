// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

// buildLicenseManager constructs the local license.Manager used for enforcement.
//
// It is gated by TASTECODE_LICENSE_DISABLED: when set to "1" the function
// returns nil, which the webui treats as "enforcement off — all routes
// allowed". This is the supported escape hatch for development / internal
// builds that should not require a license.
//
// When licensing is enabled the Manager is constructed from:
//   - WorkspaceRoot = workspaceRoot (the .tastecode/license cache lives here)
//   - SecretStore   = FileSecretStore under the user config home
//   - ActivationClient = HTTPActivationClient when TASTECODE_LICENSE_SERVER_URL
//     is set, otherwise NoopActivationClient (local-only mode: only directly-
//     pasted signed licenses are accepted)
//
// A construction failure is returned as an error so the caller can decide
// whether to abort startup or proceed without enforcement.
func buildLicenseManager(ctx context.Context, workspaceRoot string) (*license.Manager, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return nil, errors.New("license: workspace root is required")
	}
	if envBoolValue("TASTECODE_LICENSE_DISABLED") {
		return nil, nil
	}

	configHome := findUserConfigDir()
	secretStore := license.NewFileSecretStore(license.DefaultSecretStorePath(configHome))

	cfg := license.ManagerConfig{
		WorkspaceRoot: workspaceRoot,
		SecretStore:   secretStore,
		AppVersion:    appVersionFromEnv(),
	}

	if serverURL := strings.TrimSpace(os.Getenv("TASTECODE_LICENSE_SERVER_URL")); serverURL != "" {
		client, err := license.NewHTTPActivationClient(serverURL)
		if err != nil {
			return nil, fmt.Errorf("license: invalid TASTECODE_LICENSE_SERVER_URL: %w", err)
		}
		cfg.ActivationClient = client
	}

	mgr, err := license.NewManager(cfg)
	if err != nil {
		return nil, fmt.Errorf("license: init manager: %w", err)
	}

	// Register the default gate so premium call sites that use
	// license.RequireFeatureOr work without explicit wiring. This is the
	// bridge between the local Manager and any Go-side enforcement added
	// later (Phase 2.3 follow-up).
	license.SetDefaultGate(license.NewGate(mgr))

	// Start the background refresh loop. It stops when ctx is cancelled
	// (i.e. when the runtime shuts down).
	mgr.Start(ctx)
	return mgr, nil
}

// appVersionFromEnv returns the running app version for license version-range
// checks. It reads TASTECODE_APP_VERSION (typically injected at build time via
// -ldflags); an empty result disables version-range enforcement.
func appVersionFromEnv() string {
	return strings.TrimSpace(os.Getenv("TASTECODE_APP_VERSION"))
}

// envBoolValue reports whether the named env var is set to a truthy value
// ("1", "true", "yes"). It is the license-specific equivalent of webui.envBool
// to avoid an import cycle.
func envBoolValue(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
