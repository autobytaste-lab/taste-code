package gateway

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Clock func() time.Time

type PairingSession struct {
	PairingID string    `json:"pairing_id"`
	Code      string    `json:"code"`
	OwnerID   OwnerID   `json:"owner_id"`
	Label     string    `json:"label"`
	ExpiresAt time.Time `json:"expires_at"`
}

type AuthService struct {
	repo     Repository
	clock    Clock
	mu       sync.Mutex
	pairings map[string]PairingSession
}

func NewAuthService(repo Repository, clock Clock) *AuthService {
	if clock == nil {
		clock = time.Now
	}
	return &AuthService{repo: repo, clock: clock, pairings: map[string]PairingSession{}}
}

func (s *AuthService) BootstrapOwner(ctx context.Context) (LocalUser, error) {
	if owner, ok, err := s.repo.GetOwner(ctx); err != nil || ok {
		return owner, err
	}
	owner := LocalUser{ID: OwnerID("owner-" + randomToken(9)), CreatedAt: s.clock().UTC()}
	return owner, s.repo.SaveOwner(ctx, owner)
}

func (s *AuthService) StartPairing(_ context.Context, ownerID OwnerID, label string) (PairingSession, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = "paired device"
	}
	session := PairingSession{
		PairingID: "pair-" + randomToken(9),
		Code:      strings.ToUpper(randomToken(4)),
		OwnerID:   ownerID,
		Label:     label,
		ExpiresAt: s.clock().UTC().Add(5 * time.Minute),
	}
	s.mu.Lock()
	s.pairings[session.PairingID] = session
	s.mu.Unlock()
	return session, nil
}

func (s *AuthService) CompletePairing(ctx context.Context, pairingID, code string) (string, PairedDevice, error) {
	s.mu.Lock()
	session, ok := s.pairings[pairingID]
	if ok {
		delete(s.pairings, pairingID)
	}
	s.mu.Unlock()
	if !ok {
		return "", PairedDevice{}, fmt.Errorf("pairing code is invalid")
	}
	if s.clock().UTC().After(session.ExpiresAt) {
		return "", PairedDevice{}, fmt.Errorf("pairing code expired")
	}
	if !strings.EqualFold(strings.TrimSpace(code), session.Code) {
		return "", PairedDevice{}, fmt.Errorf("pairing code is invalid")
	}
	credential := "tcgw_" + randomToken(32)
	now := s.clock().UTC()
	device := PairedDevice{
		ID:             DeviceID("dev-" + randomToken(9)),
		OwnerID:        session.OwnerID,
		Label:          session.Label,
		CredentialHash: hashCredential(credential),
		CreatedAt:      now,
		LastSeenAt:     now,
	}
	if err := s.repo.SaveDevice(ctx, device); err != nil {
		return "", PairedDevice{}, err
	}
	return credential, device, nil
}

func (s *AuthService) ValidateCredential(ctx context.Context, credential string) (PairedDevice, bool, error) {
	hash := hashCredential(credential)
	devices, err := s.repo.ListDevices(ctx)
	if err != nil {
		return PairedDevice{}, false, err
	}
	for _, device := range devices {
		if device.CredentialHash == hash && device.RevokedAt == nil {
			device.LastSeenAt = s.clock().UTC()
			_ = s.repo.SaveDevice(ctx, device)
			return device, true, nil
		}
	}
	return PairedDevice{}, false, nil
}

func (s *AuthService) RevokeDevice(ctx context.Context, id DeviceID) error {
	device, ok, err := s.repo.GetDevice(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("device not found")
	}
	now := s.clock().UTC()
	device.RevokedAt = &now
	return s.repo.SaveDevice(ctx, device)
}

func hashCredential(credential string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(credential)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomToken(bytesLen int) string {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
