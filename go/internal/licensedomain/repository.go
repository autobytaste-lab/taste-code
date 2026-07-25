// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package licensedomain

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Repository is the persistence interface for the licensing domain. It is
// composed by embedding role-oriented sub-interfaces, mirroring
// internal/gateway/repository.go. Callers depend on the composed interface;
// tests depend on the in-memory implementation.
type Repository interface {
	AccountRepository
	PlanRepository
	SubscriptionRepository
	SeatRepository
	DeviceRepository
	IssuanceRepository
	AuditRepository
	ProcessedEventRepository
}

// AccountRepository persists accounts.
type AccountRepository interface {
	SaveAccount(context.Context, Account) error
	GetAccount(context.Context, AccountID) (Account, bool, error)
	GetAccountByEmail(context.Context, string) (Account, bool, error)
}

// PlanRepository persists configured plans.
type PlanRepository interface {
	SavePlan(context.Context, Plan) error
	GetPlan(context.Context, PlanID) (Plan, bool, error)
	ListPlans(context.Context) ([]Plan, error)
}

// SubscriptionRepository persists billing subscriptions.
type SubscriptionRepository interface {
	SaveSubscription(context.Context, Subscription) error
	GetSubscription(context.Context, SubscriptionID) (Subscription, bool, error)
	ListSubscriptionsByAccount(context.Context, AccountID) ([]Subscription, error)
}

// SeatRepository persists assignable seats.
type SeatRepository interface {
	SaveSeat(context.Context, Seat) error
	GetSeat(context.Context, SeatID) (Seat, bool, error)
	ListSeatsBySubscription(context.Context, SubscriptionID) ([]Seat, error)
	ListSeatsByAccount(context.Context, AccountID) ([]Seat, error)
	// CountAssignedSeats returns the number of non-available seats for a
	// subscription. Used to enforce seat limits during activation.
	CountAssignedSeats(context.Context, SubscriptionID) (int, error)
}

// DeviceRepository persists registered devices.
type DeviceRepository interface {
	SaveDevice(context.Context, Device) error
	GetDevice(context.Context, DeviceID) (Device, bool, error)
	GetDeviceByPubkeyThumbprint(context.Context, string) (Device, bool, error)
	ListDevicesBySeat(context.Context, SeatID) ([]Device, error)
	ListDevicesByAccount(context.Context, AccountID) ([]Device, error)
	// CountActiveDevices returns the number of active devices bound to a
	// seat. Used to enforce devices-per-seat limits.
	CountActiveDevices(context.Context, SeatID) (int, error)
}

// IssuanceRepository persists signed license token issuances.
type IssuanceRepository interface {
	SaveIssuance(context.Context, Issuance) error
	GetIssuance(context.Context, IssuanceID) (Issuance, bool, error)
	// LatestIssuanceForDevice returns the most recent non-revoked issuance
	// for a device, or (zero, false, nil) if none.
	LatestIssuanceForDevice(context.Context, DeviceID) (Issuance, bool, error)
	// RevokeIssuancesForDevice marks all non-revoked issuances for a device
	// as revoked at the given time. Used on deactivation and block.
	RevokeIssuancesForDevice(context.Context, DeviceID, time.Time) error
}

// AuditRepository persists append-only audit events.
type AuditRepository interface {
	SaveAuditEvent(context.Context, AuditEvent) error
	ListAuditEventsByAccount(context.Context, AccountID, int) ([]AuditEvent, error)
}

// ProcessedEventRepository deduplicates webhook deliveries. Payment providers
// (Stripe) redeliver events on any non-2xx response or network blip, so the
// processor must treat a repeated event id as a no-op. MarkProcessed returns
// already=true if the event was previously recorded.
type ProcessedEventRepository interface {
	// MarkProcessed records eventID as processed. Returns already=true if it
	// was already present (i.e. this is a redelivery). The implementation
	// must be concurrency-safe across processes when backed by a shared DB.
	MarkProcessed(ctx context.Context, eventID, eventType string) (already bool, err error)
}

// MemoryRepository is an in-memory Repository for tests. It uses a single
// sync.Mutex and sorts List* results by ID, matching the gateway convention.
// Not safe for production use: state is lost on process exit and there is no
// persistence.
type MemoryRepository struct {
	mu            sync.Mutex
	accounts      map[AccountID]Account
	plans         map[PlanID]Plan
	subscriptions map[SubscriptionID]Subscription
	seats         map[SeatID]Seat
	devices       map[DeviceID]Device
	issuances     map[IssuanceID]Issuance
	audit         []AuditEvent
}

// NewMemoryRepository returns an empty in-memory repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		accounts:      map[AccountID]Account{},
		plans:         map[PlanID]Plan{},
		subscriptions: map[SubscriptionID]Subscription{},
		seats:         map[SeatID]Seat{},
		devices:       map[DeviceID]Device{},
		issuances:     map[IssuanceID]Issuance{},
		audit:         []AuditEvent{},
	}
}

// --- Account ---

func (r *MemoryRepository) SaveAccount(_ context.Context, a Account) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.accounts[a.ID] = a
	return nil
}

func (r *MemoryRepository) GetAccount(_ context.Context, id AccountID) (Account, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.accounts[id]
	return a, ok, nil
}

func (r *MemoryRepository) GetAccountByEmail(_ context.Context, email string) (Account, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.accounts {
		if a.Email == email {
			return a, true, nil
		}
	}
	return Account{}, false, nil
}

// --- Plan ---

func (r *MemoryRepository) SavePlan(_ context.Context, p Plan) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plans[p.ID] = p
	return nil
}

func (r *MemoryRepository) GetPlan(_ context.Context, id PlanID) (Plan, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.plans[id]
	return p, ok, nil
}

func (r *MemoryRepository) ListPlans(_ context.Context) ([]Plan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Plan, 0, len(r.plans))
	for _, p := range r.plans {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// --- Subscription ---

func (r *MemoryRepository) SaveSubscription(_ context.Context, s Subscription) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.subscriptions[s.ID] = s
	return nil
}

func (r *MemoryRepository) GetSubscription(_ context.Context, id SubscriptionID) (Subscription, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.subscriptions[id]
	return s, ok, nil
}

func (r *MemoryRepository) ListSubscriptionsByAccount(_ context.Context, accountID AccountID) ([]Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Subscription, 0)
	for _, s := range r.subscriptions {
		if s.AccountID == accountID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// --- Seat ---

func (r *MemoryRepository) SaveSeat(_ context.Context, s Seat) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seats[s.ID] = s
	return nil
}

func (r *MemoryRepository) GetSeat(_ context.Context, id SeatID) (Seat, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.seats[id]
	return s, ok, nil
}

func (r *MemoryRepository) ListSeatsBySubscription(_ context.Context, subID SubscriptionID) ([]Seat, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Seat, 0)
	for _, s := range r.seats {
		if s.SubscriptionID == subID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) ListSeatsByAccount(_ context.Context, accountID AccountID) ([]Seat, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Seat, 0)
	for _, s := range r.seats {
		if s.AccountID == accountID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) CountAssignedSeats(_ context.Context, subID SubscriptionID) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, s := range r.seats {
		if s.SubscriptionID == subID && s.Status != SeatStatusAvailable {
			n++
		}
	}
	return n, nil
}

// --- Device ---

func (r *MemoryRepository) SaveDevice(_ context.Context, d Device) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.devices[d.ID] = d
	return nil
}

func (r *MemoryRepository) GetDevice(_ context.Context, id DeviceID) (Device, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.devices[id]
	return d, ok, nil
}

func (r *MemoryRepository) GetDeviceByPubkeyThumbprint(_ context.Context, tp string) (Device, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.devices {
		if d.PublicKeyThumbprint == tp {
			return d, true, nil
		}
	}
	return Device{}, false, nil
}

func (r *MemoryRepository) ListDevicesBySeat(_ context.Context, seatID SeatID) ([]Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Device, 0)
	for _, d := range r.devices {
		if d.SeatID == seatID {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) ListDevicesByAccount(_ context.Context, accountID AccountID) ([]Device, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Device, 0)
	for _, d := range r.devices {
		if d.AccountID == accountID {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *MemoryRepository) CountActiveDevices(_ context.Context, seatID SeatID) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, d := range r.devices {
		if d.SeatID == seatID && d.Status == DeviceStatusActive {
			n++
		}
	}
	return n, nil
}

// --- Issuance ---

func (r *MemoryRepository) SaveIssuance(_ context.Context, i Issuance) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.issuances[i.ID] = i
	return nil
}

func (r *MemoryRepository) GetIssuance(_ context.Context, id IssuanceID) (Issuance, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.issuances[id]
	return i, ok, nil
}

func (r *MemoryRepository) LatestIssuanceForDevice(_ context.Context, deviceID DeviceID) (Issuance, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var latest Issuance
	found := false
	for _, i := range r.issuances {
		if i.DeviceID != deviceID || i.RevokedAt != nil {
			continue
		}
		if !found || i.IssuedAt.After(latest.IssuedAt) {
			latest = i
			found = true
		}
	}
	return latest, found, nil
}

func (r *MemoryRepository) RevokeIssuancesForDevice(_ context.Context, deviceID DeviceID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, i := range r.issuances {
		if i.DeviceID == deviceID && i.RevokedAt == nil {
			i.RevokedAt = &at
			r.issuances[id] = i
		}
	}
	return nil
}

// --- Audit ---

func (r *MemoryRepository) SaveAuditEvent(_ context.Context, e AuditEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.audit = append(r.audit, e)
	return nil
}

func (r *MemoryRepository) ListAuditEventsByAccount(_ context.Context, accountID AccountID, limit int) ([]AuditEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]AuditEvent, 0)
	for _, e := range r.audit {
		if e.AccountID == accountID {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// --- Processed Events (webhook dedup) ---

func (r *MemoryRepository) MarkProcessed(_ context.Context, eventID, eventType string) (already bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.audit {
		if e.EventType == "billing.webhook" && e.Metadata != "" {
			// Simple dedup: check if this eventID was already recorded.
			// In production SQLite/Postgres this would be a proper unique constraint.
			if e.Metadata == eventID {
				return true, nil
			}
		}
	}
	// Record it as a processed event.
	r.audit = append(r.audit, AuditEvent{
		ID:        AuditID("proc-" + eventID),
		AccountID: "",
		ActorID:   "system",
		EventType: "billing.webhook",
		Metadata:  eventID,
		CreatedAt: time.Now().UTC(),
	})
	return false, nil
}

// Compile-time check that MemoryRepository satisfies Repository.
var _ Repository = (*MemoryRepository)(nil)
