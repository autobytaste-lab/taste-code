// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

// Command tastecode-license-server runs the hosted TasteCode licensing
// server. It exposes the activation/refresh/deactivation API consumed by the
// desktop runtime's license.HTTPActivationClient.
//
// Configuration is via environment variables:
//
//	TASTECODE_LICENSE_ADDR               listen address (default :8790)
//	TASTECODE_LICENSE_DB_PATH            SQLite database path (default ./license.sqlite)
//	TASTECODE_LICENSE_SIGNING_KEY        hex Ed25519 private key (REQUIRED)
//	TASTECODE_LICENSE_SIGNING_KEY_ID     kid stamped into tokens (default "v1")
//	TASTECODE_LICENSE_ADMIN_TOKEN        bearer token for /v1/admin/* routes (REQUIRED)
//	TASTECODE_LICENSE_TOKEN_TTL          license validity duration (default 72h)
//
// This is the Phase 3 MVP: SQLite-backed, single-process, no payments. Phase 4
// adds Stripe; Phase 5 adds the admin portal UI; a future Postgres backend
// covers multi-tenant scale.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/licensedomain"
)

func main() {
	addr := flag.String("addr", envOr("TASTECODE_LICENSE_ADDR", ":8790"), "listen address")
	dbPath := flag.String("db", envOr("TASTECODE_LICENSE_DB_PATH", "./license.sqlite"), "SQLite database path")
	flag.Parse()

	repo, err := licensedomain.OpenSQLiteRepository(*dbPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer repo.Close()

	signer, err := licensedomain.NewSignerFromEnv()
	if err != nil {
		log.Fatalf("signer: %v", err)
	}

	ttl := parseDuration(envOr("TASTECODE_LICENSE_TOKEN_TTL", "72h"), 72*time.Hour)
	svc, err := licensedomain.NewService(repo, signer, nil, licensedomain.ServiceConfig{TokenTTL: ttl})
	if err != nil {
		log.Fatalf("service: %v", err)
	}
	fraud := licensedomain.NewFraudDetector(licensedomain.DefaultFraudConfig())

	// Wire up Stripe if configured
	var stripeClient *licensedomain.StripeClient
	stripeAPIKey := strings.TrimSpace(os.Getenv("STRIPE_API_KEY"))
	stripeWebhookSecret := strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET"))
	stripeMode := strings.TrimSpace(envOr("STRIPE_MODE", "test"))

	if stripeAPIKey != "" {
		stripeCfg := licensedomain.StripeConfig{
			APIKey:        stripeAPIKey,
			WebhookSecret: stripeWebhookSecret,
			SuccessURL:    envOr("STRIPE_SUCCESS_URL", "https://app.tastecode.ai/license/success"),
			CancelURL:     envOr("STRIPE_CANCEL_URL", "https://app.tastecode.ai/license/cancel"),
			Mode:          stripeMode,
		}
		stripeClient = licensedomain.NewStripeClient(stripeCfg)
		log.Printf("Stripe configured (mode: %s)", stripeCfg.Mode)
	} else {
		log.Printf("Stripe not configured (set STRIPE_API_KEY)")
	}

	adminToken := strings.TrimSpace(os.Getenv("TASTECODE_LICENSE_ADMIN_TOKEN"))
	if adminToken == "" {
		log.Printf("WARNING: TASTECODE_LICENSE_ADMIN_TOKEN is not set; /v1/admin/* routes are disabled")
	}

	handler := licensedomain.HTTPHandler(svc, repo, fraud, stripeClient, adminToken)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("TasteCode license server listening on %s", *addr)
		log.Printf("  Signer kid: %s (thumbprint %s)", signer.KeyID(), signer.Thumbprint())
		log.Printf("  Database: %s", *dbPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func parseDuration(s string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(s)); err == nil {
		return d
	}
	return def
}
