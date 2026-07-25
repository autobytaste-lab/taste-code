// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

// tastecode-licensegen is a DEVELOPMENT-ONLY tool for generating license
// signing keypairs and minting test licenses.
//
// !!! THIS TOOL IS NOT SHIPPED IN PRODUCTION BUILDS !!!
//
// It exists so developers can exercise the full sign → activate → verify cycle
// locally without standing up the hosted licensing server (Phase 3). The dev
// keypair it generates is committed under go/internal/license/testdata/ and is
// embedded into the runtime's trusted keyring for development builds only.
// Production builds substitute a release-only public key and never carry the
// matching private key.
//
// Usage:
//
//	# Generate a fresh dev keypair, writing both files into testdata/.
//	go run ./cmd/tastecode-licensegen keygen
//
//	# Mint a license bound to a device thumbprint and print it to stdout.
//	# (Get the thumbprint from the app's /api/license/status endpoint.)
//	go run ./cmd/tastecode-licensegen issue \
//	    --device-thumbprint=base64url... \
//	    --plan=individual --seats=1 \
//	    --features=local_runtime,agents \
//	    --ttl=72h --grace=336h
//
//	# Show the device thumbprint an already-running app would use. Requires
//	# the app's .tastecode/license/ directory to have been initialized.
//	go run ./cmd/tastecode-licensegen device-info --workspace=/path/to/cwd
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/license"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "keygen":
		cmdKeygen(os.Args[2:])
	case "issue":
		cmdIssue(os.Args[2:])
	case "device-info":
		cmdDeviceInfo(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `tastecode-licensegen — development license tool (NOT shipped in production)

Subcommands:
  keygen                Generate a fresh Ed25519 keypair and write the public
                        key into internal/license/testdata/trusted_pubkeys.hex
                        and the private key into dev_signing_key.hex. This
                        REPLACES the embedded dev key — re-build the runtime
                        after running it.
  issue                 Mint a signed license for a device thumbprint.
  device-info           Print the device thumbprint + fingerprint for a
                        workspace's existing device identity.

Run "tastecode-licensegen <subcommand> -h" for subcommand flags.
`)
}

// cmdKeygen generates a new dev keypair and writes both files. The runtime
// must be rebuilt for the new public key to take effect in DefaultKeyring.
func cmdKeygen(args []string) {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	kid := fs.String("kid", "v1", "key ID to register the new key under")
	out := fs.String("out", defaultTestdataDir(), "testdata directory to write key files into")
	_ = fs.Parse(args)

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fail("generate keypair: %v", err)
	}
	pubPath := filepath.Join(*out, "trusted_pubkeys.hex")
	privPath := filepath.Join(*out, "dev_signing_key.hex")

	pubFile := buildPubkeyFile(*kid, pub)
	if err := os.WriteFile(pubPath, []byte(pubFile), 0o644); err != nil {
		fail("write %s: %v", pubPath, err)
	}
	privFile := buildPrivkeyFile(priv)
	if err := os.WriteFile(privPath, []byte(privFile), 0o600); err != nil {
		fail("write %s: %v", privPath, err)
	}

	fmt.Printf("Generated dev keypair (kid=%s):\n", *kid)
	fmt.Printf("  public  (embedded):  %s\n", pubPath)
	fmt.Printf("  private (sign only): %s  [mode 0600]\n", privPath)
	fmt.Printf("  public  hex:         %s\n", hex.EncodeToString(pub))
	fmt.Println()
	fmt.Println("Rebuild the runtime so the new public key is embedded:")
	fmt.Println("  go build ./...")
}

// cmdIssue mints a license using the dev signing key committed in testdata.
func cmdIssue(args []string) {
	fs := flag.NewFlagSet("issue", flag.ExitOnError)
	deviceTP := fs.String("device-thumbprint", "", "base64url SHA-256 thumbprint of the device public key (REQUIRED)")
	licenseID := fs.String("license-id", "lic_dev_"+nowID(), "license id")
	seatID := fs.String("seat-id", "seat_dev", "seat id")
	deviceID := fs.String("device-id", "dev_dev", "device id")
	account := fs.String("account", "acc_dev", "account id (sub)")
	plan := fs.String("plan", "individual", "plan name")
	seats := fs.Int("seats", 1, "seat count")
	featuresStr := fs.String("features", "local_runtime,agents,plugins,mobile_pairing", "comma-separated feature flags")
	ttl := fs.Duration("ttl", 72*time.Hour, "license validity (hard expiry)")
	grace := fs.Duration("grace", 14*24*time.Hour, "offline grace period beyond expiry")
	status := fs.String("status", "active", "license status")
	kid := fs.String("kid", "v1", "signing key id (must match trusted_pubkeys.hex)")
	privPath := fs.String("signing-key", filepath.Join(defaultTestdataDir(), "dev_signing_key.hex"), "path to dev signing key (hex)")
	_ = fs.Parse(args)

	if strings.TrimSpace(*deviceTP) == "" {
		fs.PrintDefaults()
		fail("--device-thumbprint is required (run 'device-info' on the target device to get it)")
	}

	priv, err := loadPrivkeyFile(*privPath)
	if err != nil {
		fail("load signing key: %v", err)
	}

	now := time.Now().UTC()
	features := parseFeatures(*featuresStr)
	claims := license.Claims{
		Issuer:                 license.Issuer,
		Audience:               license.Audience,
		Subject:                *account,
		LicenseID:              *licenseID,
		SeatID:                 *seatID,
		DeviceID:               *deviceID,
		DevicePubkeyThumbprint: *deviceTP,
		Plan:                   *plan,
		SeatCount:              *seats,
		Features:               features,
		Status:                 *status,
		IssuedAt:               now.Unix(),
		ExpiresAt:              now.Add(*ttl).Unix(),
		OfflineGraceUntil:      now.Add(*ttl + *grace).Unix(),
		Nonce:                  "dev_" + randHex(8),
	}

	token, err := license.Sign(claims, *kid, priv)
	if err != nil {
		fail("sign: %v", err)
	}
	fmt.Println(token)
}

// cmdDeviceInfo prints the device thumbprint for a workspace. Useful for
// figuring out what to pass to --device-thumbprint when issuing a license.
func cmdDeviceInfo(args []string) {
	fs := flag.NewFlagSet("device-info", flag.ExitOnError)
	workspace := fs.String("workspace", ".", "workspace root containing .tastecode/")
	_ = fs.Parse(args)

	store := license.NewMemorySecretStore() // device-info must not mutate the keychain
	identity, err := license.LoadOrCreateDeviceIdentity(store)
	if err != nil {
		fail("load identity: %v", err)
	}
	// Re-gather real OS fingerprint inputs (the memory store has empty
	// install_id/secret, which is fine for printing the structure).
	fmt.Printf("Workspace: %s\n", absPath(*workspace))
	fmt.Printf("Device public key thumbprint: %s\n", identity.Thumbprint)
	fmt.Printf("Device fingerprint hash:      %s\n", identity.Fingerprint.Hash)
	fmt.Println()
	fmt.Println("Pass the thumbprint to 'issue --device-thumbprint=...' to mint a license")
	fmt.Println("bound to this device. NOTE: in production the thumbprint comes from the")
	fmt.Println("real keychain, not an ephemeral memory store — run this inside the app via")
	fmt.Println("GET /api/license/status instead.")
}

// --- helpers ---

func defaultTestdataDir() string {
	// Resolve relative to this file's package. The tool is run via
	// `go run ./cmd/tastecode-licensegen` from the go/ module root.
	wd, err := os.Getwd()
	if err != nil {
		return "internal/license/testdata"
	}
	return filepath.Join(wd, "internal", "license", "testdata")
}

func buildPubkeyFile(kid string, pub ed25519.PublicKey) string {
	var b strings.Builder
	b.WriteString("# Trusted TasteCode license-signing public keys.\n")
	b.WriteString("# Format: kid=hex(ed25519_public_key). DEVELOPMENT KEY — do not ship.\n\n")
	fmt.Fprintf(&b, "%s=%s\n", kid, hex.EncodeToString(pub))
	return b.String()
}

func buildPrivkeyFile(priv ed25519.PrivateKey) string {
	var b strings.Builder
	b.WriteString("# !!! DEVELOPMENT SIGNING KEY — DO NOT SHIP !!!\n")
	b.WriteString("# hex(ed25519_private_key) matching the dev public key in trusted_pubkeys.hex.\n\n")
	b.WriteString(hex.EncodeToString(priv))
	b.WriteString("\n")
	return b.String()
}

func loadPrivkeyFile(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	hexStr := stripComments(string(data))
	raw, err := hex.DecodeString(hexStr)
	if err != nil {
		return nil, err
	}
	if len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("private key wrong size: %d", len(raw))
	}
	return ed25519.PrivateKey(raw), nil
}

func stripComments(s string) string {
	var out strings.Builder
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out.WriteString(line)
	}
	return out.String()
}

func parseFeatures(s string) []license.FeatureFlag {
	var out []license.FeatureFlag
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		out = append(out, license.FeatureFlag(f))
	}
	return out
}

func nowID() string {
	return time.Now().UTC().Format("20060102_150405")
}

func randHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "tastecode-licensegen: "+format+"\n", args...)
	os.Exit(1)
}
