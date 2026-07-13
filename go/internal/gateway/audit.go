// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package gateway

import (
	"context"
	"strings"
	"time"
)

type AuditService struct {
	repo      AuditRepository
	clock     Clock
	retention time.Duration
}

// NewAuditService constructs and returns audit service.
func NewAuditService(repo AuditRepository, clock Clock, retention time.Duration) *AuditService {
	if clock == nil {
		clock = time.Now
	}
	if retention <= 0 {
		retention = 7 * 24 * time.Hour
	}
	return &AuditService{repo: repo, clock: clock, retention: retention}
}

// AuditService.Record implements the record operation for the AuditService receiver.
func (s *AuditService) Record(ctx context.Context, event AuditEvent) (AuditEvent, error) {
	if event.ID == "" {
		event.ID = "audit-" + randomToken(9)
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = s.clock().UTC()
	}
	event.Details = redactDetails(event.Details)
	if err := s.repo.InsertAuditEvent(ctx, event); err != nil {
		return AuditEvent{}, err
	}
	return event, nil
}

// AuditService.ListRecent lists recent for the AuditService receiver.
func (s *AuditService) ListRecent(ctx context.Context, limit int) ([]AuditEvent, error) {
	return s.repo.ListAuditEvents(ctx, limit)
}

// AuditService.Prune implements the prune operation for the AuditService receiver.
func (s *AuditService) Prune(ctx context.Context) (int64, error) {
	cutoff := s.clock().UTC().Add(-s.retention).Format(time.RFC3339Nano)
	return s.repo.DeleteAuditEventsBefore(ctx, cutoff)
}

// redactDetails implements the redact details operation.
func redactDetails(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := map[string]any{}
	for key, value := range in {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "token") || strings.Contains(lower, "credential") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") {
			out[key] = "[redacted]"
			continue
		}
		out[key] = value
	}
	return out
}
