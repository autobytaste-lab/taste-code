// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// HTTPHandler returns an http.Handler exposing the licensing API. Both the
// production binary (cmd/tastecode-license-server) and tests use it, so the
// handler logic lives in the domain package rather than being duplicated.
//
// Routes:
//
//	POST /v1/licenses/activate
//	POST /v1/licenses/refresh
//	POST /v1/licenses/deactivate
//	GET  /v1/plans
//	POST /v1/admin/seats          (requires adminToken)
//	GET  /v1/health
func HTTPHandler(svc *Service, repo Repository, fraud *FraudDetector, stripeClient *StripeClient, adminToken string) http.Handler {
	h := &httpHandler{svc: svc, repo: repo, fraud: fraud, stripeClient: stripeClient, adminToken: adminToken}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/licenses/activate", h.handleActivate)
	mux.HandleFunc("/v1/licenses/refresh", h.handleRefresh)
	mux.HandleFunc("/v1/licenses/deactivate", h.handleDeactivate)
	mux.HandleFunc("/v1/plans", h.handleListPlans)
	mux.HandleFunc("/v1/admin/seats", h.handleAdminCreateSeat)
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Stripe routes
	if stripeClient != nil {
		mux.HandleFunc("/v1/webhook/stripe", h.handleStripeWebhook)
		mux.HandleFunc("/v1/checkout", h.handleCheckout)
		mux.HandleFunc("/v1/portal", h.handlePortal)
	}
	return withCORS(mux)
}

type httpHandler struct {
	svc          *Service
	repo         Repository
	fraud        *FraudDetector
	stripeClient *StripeClient
	adminToken   string
}

func (h *httpHandler) handleActivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		ActivationKey          string `json:"activation_key"`
		DevicePublicKey        string `json:"device_public_key"`
		DevicePubkeyThumbprint string `json:"device_pubkey_thumbprint"`
		DeviceFingerprintHash  string `json:"device_fingerprint_hash"`
		DeviceName             string `json:"device_name"`
		Platform               string `json:"platform"`
		AppVersion             string `json:"app_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "invalid request body", "invalid_request")
		return
	}
	ip := clientIP(r)
	if err := h.fraud.Check(ip, req.DevicePubkeyThumbprint); err != nil {
		if errors.Is(err, ErrTooManyAttempts) {
			writeHTTPError(w, http.StatusTooManyRequests, "too many activation attempts; try again later", "rate_limited")
			return
		}
		writeHTTPError(w, http.StatusInternalServerError, err.Error(), "")
		return
	}
	res, err := h.svc.Activate(r.Context(), ActivateRequest{
		ActivationKey:          req.ActivationKey,
		DevicePublicKey:        req.DevicePublicKey,
		DevicePubkeyThumbprint: req.DevicePubkeyThumbprint,
		DeviceFingerprintHash:  req.DeviceFingerprintHash,
		DeviceName:             req.DeviceName,
		Platform:               req.Platform,
		AppVersion:             req.AppVersion,
		RemoteAddr:             ip,
		UserAgent:              r.UserAgent(),
	})
	if err != nil {
		writeDomainHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"license_token": res.LicenseToken,
		"refresh_after": res.RefreshAfter.UTC().Format(time.RFC3339),
		"server_time":   res.ServerTime.UTC().Format(time.RFC3339),
		"device_id":     string(res.DeviceID),
		"license_id":    res.LicenseID,
	})
}

func (h *httpHandler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		DeviceID               string `json:"device_id"`
		DevicePubkeyThumbprint string `json:"device_pubkey_thumbprint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "invalid request body", "invalid_request")
		return
	}
	res, err := h.svc.Refresh(r.Context(), RefreshInput{
		DeviceID:               DeviceID(req.DeviceID),
		DevicePubkeyThumbprint: req.DevicePubkeyThumbprint,
		RemoteAddr:             clientIP(r),
	})
	if err != nil {
		writeDomainHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"license_token": res.LicenseToken,
		"refresh_after": res.RefreshAfter.UTC().Format(time.RFC3339),
		"server_time":   res.ServerTime.UTC().Format(time.RFC3339),
		"device_id":     string(res.DeviceID),
		"license_id":    res.LicenseID,
	})
}

func (h *httpHandler) handleDeactivate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		DeviceID               string `json:"device_id"`
		DevicePubkeyThumbprint string `json:"device_pubkey_thumbprint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "invalid request body", "invalid_request")
		return
	}
	if err := h.svc.Deactivate(r.Context(), DeactivateInput{
		DeviceID:               DeviceID(req.DeviceID),
		DevicePubkeyThumbprint: req.DevicePubkeyThumbprint,
	}); err != nil {
		writeDomainHTTPError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deactivated"})
}

func (h *httpHandler) handleListPlans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	plans, err := h.repo.ListPlans(r.Context())
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plans": plans})
}

// handleAdminCreateSeat creates an available seat and returns its id, which
// doubles as the activation key in the MVP. Protected by adminToken.
func (h *httpHandler) handleAdminCreateSeat(w http.ResponseWriter, r *http.Request) {
	if h.adminToken == "" {
		writeHTTPError(w, http.StatusNotFound, "admin routes disabled", "")
		return
	}
	if !validBearer(r, h.adminToken) {
		writeHTTPError(w, http.StatusUnauthorized, "admin token required", "unauthorized")
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		SubscriptionID string `json:"subscription_id"`
		AccountID      string `json:"account_id"`
		AssignedEmail  string `json:"assigned_email"`
		DeviceLimit    int    `json:"device_limit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "invalid request body", "invalid_request")
		return
	}
	now := time.Now().UTC()
	seat := Seat{
		ID:             SeatID("seat-" + randomToken(9)),
		AccountID:      AccountID(req.AccountID),
		SubscriptionID: SubscriptionID(req.SubscriptionID),
		AssignedEmail:  req.AssignedEmail,
		Status:         SeatStatusAvailable,
		DeviceLimit:    req.DeviceLimit,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := h.repo.SaveSeat(r.Context(), seat); err != nil {
		writeHTTPError(w, http.StatusInternalServerError, err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"seat_id":        string(seat.ID),
		"activation_key": string(seat.ID),
		"assigned_email": seat.AssignedEmail,
	})
}

// --- error mapping ---

func writeDomainHTTPError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrMissingActivationKey),
		errors.Is(err, ErrMissingDeviceThumbprint),
		errors.Is(err, ErrMissingDevicePublicKey):
		writeHTTPError(w, http.StatusBadRequest, err.Error(), "invalid_request")
	case errors.Is(err, ErrActivationKeyNotFound),
		errors.Is(err, ErrSeatNotFound),
		errors.Is(err, ErrSubscriptionNotFound),
		errors.Is(err, ErrDeviceNotFound):
		writeHTTPError(w, http.StatusNotFound, err.Error(), "not_found")
	case errors.Is(err, ErrSeatSuspended),
		errors.Is(err, ErrDeviceBlocked),
		errors.Is(err, ErrDeviceThumbprintMismatch):
		writeHTTPError(w, http.StatusForbidden, err.Error(), "forbidden")
	case errors.Is(err, ErrSubscriptionNotActive):
		writeHTTPError(w, http.StatusPaymentRequired, err.Error(), "subscription_not_active")
	case errors.Is(err, ErrDeviceLimitReached),
		errors.Is(err, ErrDeviceBoundElsewhere):
		writeHTTPError(w, http.StatusConflict, err.Error(), "conflict")
	case errors.Is(err, ErrPlanNotFound):
		writeHTTPError(w, http.StatusInternalServerError, err.Error(), "config_error")
	default:
		writeHTTPError(w, http.StatusInternalServerError, err.Error(), "internal")
	}
}

// --- HTTP helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeHTTPError(w http.ResponseWriter, status int, message, reason string) {
	writeJSON(w, status, map[string]string{"error": message, "reason": reason})
}

func writeMethodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeHTTPError(w, http.StatusMethodNotAllowed, "method not allowed", "")
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); xff != "" {
		return xff
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return strings.Trim(host, "[]")
}

func validBearer(r *http.Request, token string) bool {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(auth, "Bearer ") {
		return false
	}
	return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")) == token
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Stripe handlers ---

func (h *httpHandler) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if h.stripeClient == nil {
		writeHTTPError(w, http.StatusServiceUnavailable, "stripe not configured", "internal_error")
		return
	}

	// Read the full body for verification and processing
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeHTTPError(w, http.StatusBadRequest, "unreadable body", "invalid_request")
		return
	}

	// Verify signature
	sigHeader := r.Header.Get("Stripe-Signature")
	if sigHeader == "" {
		writeHTTPError(w, http.StatusBadRequest, "missing stripe signature", "invalid_request")
		return
	}

	err = h.stripeClient.VerifySignature(body, sigHeader)
	if err != nil {
		log.Printf("stripe: webhook signature failed: %v", err)
		writeHTTPError(w, http.StatusUnauthorized, "invalid signature", "invalid_request")
		return
	}

	// Process the webhook event (HandleWebhook handles idempotency internally)
	_, statusCode, msg := h.stripeClient.HandleWebhook(r.Context(), h.repo, h.svc, io.NopCloser(bytes.NewBuffer(body)))
	if msg == "already_processed" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": "already processed"})
		return
	}
	if msg != "" && statusCode >= 400 {
		writeHTTPError(w, statusCode, msg, "stripe_error")
		return
	}
	w.WriteHeader(statusCode)
}

func (h *httpHandler) handleCheckout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if h.stripeClient == nil {
		writeHTTPError(w, http.StatusServiceUnavailable, "stripe not configured", "internal_error")
		return
	}

	var req struct {
		AccountID string `json:"account_id"`
		PlanID    string `json:"plan_id"`
		SeatCount int    `json:"seat_count"`
		Redirect  string `json:"redirect_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "invalid request body", "invalid_request")
		return
	}

	if req.AccountID == "" || req.PlanID == "" {
		writeHTTPError(w, http.StatusBadRequest, "account_id and plan_id are required", "invalid_request")
		return
	}
	if req.SeatCount < 1 {
		req.SeatCount = 1
	}

	url, err := h.stripeClient.CheckoutSession(r.Context(), req.AccountID, req.PlanID, req.SeatCount, req.Redirect)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "checkout creation failed: "+err.Error(), "internal_error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"checkout_url": url})
}

func (h *httpHandler) handlePortal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if h.stripeClient == nil {
		writeHTTPError(w, http.StatusServiceUnavailable, "stripe not configured", "internal_error")
		return
	}

	var req struct {
		CustomerID string `json:"customer_id"`
		Redirect   string `json:"redirect_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHTTPError(w, http.StatusBadRequest, "invalid request body", "invalid_request")
		return
	}

	if req.CustomerID == "" {
		writeHTTPError(w, http.StatusBadRequest, "customer_id is required", "invalid_request")
		return
	}

	url, err := h.stripeClient.PortalSession(r.Context(), req.CustomerID, req.Redirect)
	if err != nil {
		writeHTTPError(w, http.StatusInternalServerError, "portal creation failed: "+err.Error(), "internal_error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"portal_url": url})
}
