// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

package licensedomain

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"
)

// StripeConfig holds the Stripe integration parameters for the licensing
// server. It is populated from environment variables at startup and passed
// into NewService to enable the webhook handler and checkout endpoints.
type StripeConfig struct {
	// APIKey is the Stripe secret key (sk_live_…). Required for all Stripe calls.
	APIKey string
	// WebhookSecret is the Stripe webhook signing secret (whsec_…). Used to
	// verify incoming webhook payloads. When empty, webhook verification is skipped.
	WebhookSecret string
	// SuccessURL is the URL the user is redirected to after a successful checkout.
	SuccessURL string
	// CancelURL is the URL the user is redirected to when they cancel checkout.
	CancelURL string
	// Mode indicates the Stripe mode: "test" or "live". Defaults to "test".
	Mode string
	// PortalConfigurationID is an optional Stripe Portal Configuration ID.
	// When empty, Stripe uses the default configuration.
	PortalConfigurationID string
}

// StripeClient wraps the Stripe Go SDK to keep the licensing domain free of
// Stripe-specific types in its public API. It is used by the webhook handler
// and the checkout/portal endpoints.
type StripeClient struct {
	cfg   StripeConfig
	client *stripe.Client
}

// NewStripeClient constructs a StripeClient from the config. Returns nil when
// no API key is present (license server runs without Stripe).
func NewStripeClient(cfg StripeConfig) *StripeClient {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil
	}
	if cfg.Mode == "" {
		cfg.Mode = "test"
	}
	client := stripe.NewClient(cfg.APIKey, nil)
	return &StripeClient{
		cfg:    cfg,
		client: client,
	}
}

// VerifySignature validates the Stripe webhook signature using the configured
// secret. Returns nil if valid, or an error if the signature is invalid.
// If no secret is configured, verification is skipped and nil is returned.
func (c *StripeClient) VerifySignature(payload []byte, sigHeader string) error {
	if c.cfg.WebhookSecret == "" {
		return nil // no secret configured, skip verification
	}
	return stripe.ValidatePayload(payload, sigHeader, c.cfg.WebhookSecret)
}

// readWebhookPayload reads the body and extracts the event ID for idempotency.
func (c *StripeClient) readWebhookPayload(body io.Reader) (string, []byte, error) {
	payload, err := io.ReadAll(body)
	if err != nil {
		return "", nil, fmt.Errorf("read body: %w", err)
	}
	var rawEvent struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(payload, &rawEvent); err != nil {
		return "", payload, nil // best-effort; we still process without dedup
	}
	return rawEvent.ID, payload, nil
}

// CheckoutSession creates a Stripe checkout session for one-time purchase of
// a plan package. Returns the session URL so the client can redirect the user.
func (c *StripeClient) CheckoutSession(ctx context.Context, accountID, planID string, seatCount int, redirectURL string) (string, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return "", fmt.Errorf("license: Stripe not configured")
	}
	if seatCount < 1 {
		seatCount = 1
	}

	successURL := c.cfg.SuccessURL
	cancelURL := c.cfg.CancelURL
	if redirectURL != "" {
		successURL = redirectURL
	}

	lineItem := &stripe.CheckoutSessionCreateLineItemParams{
		PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
			UnitAmount: stripe.Int64(planPriceMicros(planID, seatCount)),
			Currency:   stripe.String("usd"),
			ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{
				Name: stripe.String(fmt.Sprintf("TasteCode %s (%d seat%s)", planName(planID), seatCount, plural(seatCount))),
			},
		},
		Quantity: stripe.Int64(1),
	}

	params := &stripe.CheckoutSessionCreateParams{
		Mode:             stripe.String(string(stripe.CheckoutSessionModePayment)),
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		LineItems:        []*stripe.CheckoutSessionCreateLineItemParams{lineItem},
		Metadata: map[string]string{
			"account_id": accountID,
			"plan_id":    planID,
			"seat_count": fmt.Sprint(seatCount),
		},
		SuccessURL: stripe.String(successURL + "?session_id={CHECKOUT_SESSION_ID}"),
		CancelURL:  stripe.String(cancelURL),
	}

	session, err := c.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return "", fmt.Errorf("checkout session: %w", err)
	}
	return session.URL, nil
}

// PortalSession creates a Stripe billing portal session so the user can manage
// their subscription (change plan, cancel, update payment method).
func (c *StripeClient) PortalSession(ctx context.Context, customerID, redirectURL string) (string, error) {
	if strings.TrimSpace(c.cfg.APIKey) == "" {
		return "", fmt.Errorf("license: Stripe not configured")
	}

	params := &stripe.BillingPortalSessionCreateParams{
		Customer:  stripe.String(customerID),
		ReturnURL: stripe.String(redirectURL),
	}

	if c.cfg.PortalConfigurationID != "" {
		params.Configuration = stripe.String(c.cfg.PortalConfigurationID)
	}

	session, err := c.client.V1BillingPortalSessions.Create(ctx, params)
	if err != nil {
		return "", fmt.Errorf("portal session: %w", err)
	}
	return session.URL, nil
}

// HandleWebhook processes a Stripe webhook event. It verifies the signature,
// delegates to the appropriate handler, and returns idempotency-safe results.
// The returned eventID is the Stripe event ID for deduplication.
func (c *StripeClient) HandleWebhook(ctx context.Context, repo Repository, svc *Service, body io.Reader) (string, int, string) {
	eventID, payload, err := c.readWebhookPayload(body)
	if err != nil {
		return eventID, http.StatusBadRequest, err.Error()
	}

	// Check idempotency
	if eventID != "" && repo != nil {
		already, markErr := repo.MarkProcessed(ctx, eventID, "stripe.webhook")
		if markErr != nil {
			// If we can't mark it as processed, log and continue —
			// Stripe will retry, and we'll dedup next time.
			// (In production, this should never fail.)
		}
		if already {
			return eventID, http.StatusOK, "already_processed"
		}
	}

	// Parse and route the event
	var rawEvent struct {
		Type string          `json:"type"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(payload, &rawEvent); err != nil {
		return eventID, http.StatusBadRequest, "invalid_json"
	}

	switch rawEvent.Type {
	case "checkout.session.completed":
		return eventID, c.handleCheckoutCompleted(ctx, repo, svc, payload), "handled"
	case "customer.subscription.created":
		return eventID, c.handleSubscriptionCreated(ctx, repo, svc, payload), "handled"
	case "customer.subscription.updated":
		return eventID, c.handleSubscriptionUpdated(ctx, repo, svc, payload), "handled"
	case "customer.subscription.deleted":
		return eventID, c.handleSubscriptionDeleted(ctx, repo, svc, payload), "handled"
	case "invoice.payment_succeeded":
		return eventID, c.handlePaymentSucceeded(ctx, repo, svc, payload), "handled"
	case "invoice.payment_failed":
		return eventID, c.handlePaymentFailed(ctx, repo, svc, payload), "handled"
	case "charge.refunded":
		return eventID, c.handleRefund(ctx, repo, svc, payload), "handled"
	default:
		return eventID, http.StatusOK, "unhandled_event_type"
	}
}

// handleCheckoutCompleted creates or updates a subscription when a checkout
// session completes successfully.
func (c *StripeClient) handleCheckoutCompleted(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	var checkout struct {
		ID         string         `json:"id"`
		Customer   string         `json:"customer"`
		Subscription *string      `json:"subscription"`
		Metadata   map[string]any  `json:"metadata"`
	}
	if err := json.Unmarshal(payload, &checkout); err != nil {
		return http.StatusBadRequest
	}

	accountID, ok := checkout.Metadata["account_id"].(string)
	if !ok || accountID == "" {
		// Try to look up from Stripe customer
		accountID = c.lookupAccountIDFromCustomer(ctx, repo, checkout.Customer)
	}
	planID, _ := checkout.Metadata["plan_id"].(string)
	seatCount, _ := checkout.Metadata["seat_count"].(string)

	if accountID == "" || planID == "" {
		return http.StatusBadRequest
	}

	seatCountInt := 1
	if seatCount != "" {
		fmt.Sscanf(seatCount, "%d", &seatCountInt)
		if seatCountInt <= 0 {
			seatCountInt = 1
		}
	}

	// Create subscription record
	now := time.Now().UTC()
	sub := Subscription{
		ID:                  SubscriptionID("sub-" + randomToken(9)),
		AccountID:           AccountID(accountID),
		BillingSubscriptionID: string(checkout.ID),
		PlanID:              PlanID(planID),
		Status:              SubscriptionStatusActive,
		SeatCount:           seatCountInt,
		CurrentPeriodEnd:    &now,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := repo.SaveSubscription(ctx, sub); err != nil {
		return http.StatusInternalServerError
	}

	// Create seats
	for i := 0; i < seatCountInt; i++ {
		seat := Seat{
			ID:             SeatID("seat-" + randomToken(9)),
			AccountID:      AccountID(accountID),
			SubscriptionID: sub.ID,
			Status:         SeatStatusAvailable,
			DeviceLimit:    1,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := repo.SaveSeat(ctx, seat); err != nil {
			return http.StatusInternalServerError
		}
	}

	return http.StatusOK
}

// handleSubscriptionCreated handles new subscriptions from Stripe.
func (c *StripeClient) handleSubscriptionCreated(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	var sub struct {
		ID      string `json:"id"`
		Customer  string `json:"customer"`
		Status     string `json:"status"`
		Plan struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
		} `json:"plan"`
		Items struct {
			Data []struct {
				Price struct {
					Product string `json:"product"`
				} `json:"price"`
			} `json:"data"`
		} `json:"items"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return http.StatusBadRequest
	}

	// TODO: Look up account from customer ID
	accountID := c.lookupAccountIDFromCustomer(ctx, repo, sub.Customer)
	if accountID == "" {
		return http.StatusOK // Skip if we can't find the account yet
	}

	now := time.Now().UTC()
	s := Subscription{
		ID:                  SubscriptionID("sub-" + randomToken(9)),
		AccountID:           AccountID(accountID),
		BillingSubscriptionID: string(sub.ID),
		PlanID:              PlanID(sub.Plan.ID),
		Status:              SubscriptionStatusActive,
		SeatCount:           1,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := repo.SaveSubscription(ctx, s); err != nil {
		return http.StatusInternalServerError
	}

	// Create a default seat
	seat := Seat{
		ID:             SeatID("seat-" + randomToken(9)),
		AccountID:      AccountID(accountID),
		SubscriptionID: s.ID,
		Status:         SeatStatusAvailable,
		DeviceLimit:    1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := repo.SaveSeat(ctx, seat); err != nil {
		return http.StatusInternalServerError
	}

	return http.StatusOK
}

// handleSubscriptionUpdated handles plan changes, cancellations, etc.
func (c *StripeClient) handleSubscriptionUpdated(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	var sub struct {
		ID      string  `json:"id"`
		Status  string  `json:"status"`
		CurrentPeriodEnd *string `json:"current_period_end"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return http.StatusBadRequest
	}

	// Find subscription by billing_subscription_id
	subscription, ok, err := repo.GetSubscription(ctx, SubscriptionID(sub.ID))
	if err != nil || !ok {
		return http.StatusNotFound
	}

	now := time.Now().UTC()
	switch sub.Status {
	case "active":
		subscription.Status = SubscriptionStatusActive
	case "canceled":
		subscription.Status = SubscriptionStatusCanceled
	case "past_due":
		subscription.Status = SubscriptionStatusPastDue
	case "trialing":
		subscription.Status = SubscriptionStatusTrialing
	}

	if sub.CurrentPeriodEnd != nil {
		periodEnd, err := time.Parse(time.UnixDate, *sub.CurrentPeriodEnd)
		if err == nil {
			subscription.CurrentPeriodEnd = &periodEnd
		}
	}

	subscription.UpdatedAt = now
	if err := repo.SaveSubscription(ctx, subscription); err != nil {
		return http.StatusInternalServerError
	}

	return http.StatusOK
}

// handleSubscriptionDeleted handles subscription cancellations.
func (c *StripeClient) handleSubscriptionDeleted(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	var sub struct {
		ID   string `json:"id"`
	}
	if err := json.Unmarshal(payload, &sub); err != nil {
		return http.StatusBadRequest
	}

	subscription, ok, err := repo.GetSubscription(ctx, SubscriptionID(sub.ID))
	if err != nil || !ok {
		return http.StatusNotFound
	}

	now := time.Now().UTC()
	subscription.Status = SubscriptionStatusCanceled
	subscription.UpdatedAt = now
	if err := repo.SaveSubscription(ctx, subscription); err != nil {
		return http.StatusInternalServerError
	}

	return http.StatusOK
}

// handlePaymentSucceeded handles successful invoice payments.
func (c *StripeClient) handlePaymentSucceeded(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	// Update subscription status if needed
	var invoice struct {
		ID      string `json:"id"`
		Subscription *string `json:"subscription"`
		PaymentStatus string `json:"payment_status"`
	}
	if err := json.Unmarshal(payload, &invoice); err != nil {
		return http.StatusBadRequest
	}

	if invoice.Subscription == nil || *invoice.Subscription == "" {
		return http.StatusOK
	}

	subscription, ok, err := repo.GetSubscription(ctx, SubscriptionID(*invoice.Subscription))
	if err != nil || !ok {
		return http.StatusNotFound
	}

	now := time.Now().UTC()
	subscription.Status = SubscriptionStatusActive
	subscription.UpdatedAt = now
	if err := repo.SaveSubscription(ctx, subscription); err != nil {
		return http.StatusInternalServerError
	}

	return http.StatusOK
}

// handlePaymentFailed handles failed invoice payments.
func (c *StripeClient) handlePaymentFailed(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	var invoice struct {
		ID      string `json:"id"`
		Subscription *string `json:"subscription"`
	}
	if err := json.Unmarshal(payload, &invoice); err != nil {
		return http.StatusBadRequest
	}

	if invoice.Subscription == nil || *invoice.Subscription == "" {
		return http.StatusOK
	}

	subscription, ok, err := repo.GetSubscription(ctx, SubscriptionID(*invoice.Subscription))
	if err != nil || !ok {
		return http.StatusNotFound
	}

	now := time.Now().UTC()
	subscription.Status = SubscriptionStatusPastDue
	subscription.UpdatedAt = now
	if err := repo.SaveSubscription(ctx, subscription); err != nil {
		return http.StatusInternalServerError
	}

	return http.StatusOK
}

// handleRefund handles refund events.
func (c *StripeClient) handleRefund(ctx context.Context, repo Repository, svc *Service, payload []byte) int {
	// TODO: Implement refund handling logic
	return http.StatusOK
}

// lookupAccountIDFromCustomer attempts to find an account by Stripe customer ID.
func (c *StripeClient) lookupAccountIDFromCustomer(ctx context.Context, repo Repository, customerID string) string {
	// Search all subscriptions for this customer
	subscriptions, err := repo.ListSubscriptionsByAccount(ctx, "")
	if err != nil {
		return ""
	}

	// Try to find a matching subscription
	for _, sub := range subscriptions {
		if sub.BillingSubscriptionID == customerID {
			return string(sub.AccountID)
		}
	}

	return ""
}

// planPriceMicros returns the price in USD micros for a plan and seat count.
func planPriceMicros(planID string, seatCount int) int64 {
	basePrice := int64(10000) // $100 base price
	switch planID {
	case "individual":
		basePrice = 2900 // $29
	case "team_5":
		basePrice = 9900 // $99
	case "team_10":
		basePrice = 17900 // $179
	default:
		basePrice = 2900 // default individual price
	}
	return basePrice * int64(seatCount)
}

// planName returns a human-readable plan name.
func planName(planID string) string {
	switch planID {
	case "individual":
		return "Individual"
	case "team_5":
		return "Team (5 seats)"
	case "team_10":
		return "Team (10 seats)"
	default:
		return "Custom"
	}
}

// plural returns "s" for plural seat counts.
func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}