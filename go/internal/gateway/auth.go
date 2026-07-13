// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

type ExternalIdentityInput struct {
	Provider        AuthProvider `json:"provider"`
	ProviderSubject string       `json:"provider_subject"`
	Email           string       `json:"email"`
	EmailVerified   bool         `json:"email_verified"`
	DisplayName     string       `json:"display_name"`
	AvatarURL       string       `json:"avatar_url,omitempty"`
	TailnetUser     string       `json:"tailnet_user,omitempty"`
	TailnetDevice   string       `json:"tailnet_device,omitempty"`
	TailnetNodeID   string       `json:"tailnet_node_id,omitempty"`
	Groups          []string     `json:"groups,omitempty"`
}

type RuntimeSessionResult struct {
	Token    string             `json:"token"`
	Session  RuntimeAuthSession `json:"session"`
	User     RuntimeUser        `json:"user"`
	Identity RuntimeIdentity    `json:"identity"`
}

// NewAuthService constructs and returns auth service.
func NewAuthService(repo Repository, clock Clock) *AuthService {
	if clock == nil {
		clock = time.Now
	}
	return &AuthService{repo: repo, clock: clock, pairings: map[string]PairingSession{}}
}

// AuthService.BootstrapOwner implements the bootstrap owner operation for the AuthService receiver.
func (s *AuthService) BootstrapOwner(ctx context.Context) (LocalUser, error) {
	if owner, ok, err := s.repo.GetOwner(ctx); err != nil || ok {
		return owner, err
	}
	owner := LocalUser{ID: OwnerID("owner-" + randomToken(9)), CreatedAt: s.clock().UTC()}
	return owner, s.repo.SaveOwner(ctx, owner)
}

// AuthService.StartPairing starts pairing for the AuthService receiver.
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

// AuthService.CompletePairing implements the complete pairing operation for the AuthService receiver.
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

// AuthService.ValidateCredential validates credential for the AuthService receiver.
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

// AuthService.RevokeDevice implements the revoke device operation for the AuthService receiver.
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

// AuthService.UpsertExternalIdentity implements the upsert external identity operation for the
// AuthService receiver.
func (s *AuthService) UpsertExternalIdentity(ctx context.Context, input ExternalIdentityInput) (RuntimeUser, RuntimeIdentity, error) {
	input.ProviderSubject = strings.TrimSpace(input.ProviderSubject)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	input.AvatarURL = strings.TrimSpace(input.AvatarURL)
	input.TailnetUser = strings.TrimSpace(input.TailnetUser)
	input.TailnetDevice = strings.TrimSpace(input.TailnetDevice)
	input.TailnetNodeID = strings.TrimSpace(input.TailnetNodeID)
	if input.Provider == "" {
		return RuntimeUser{}, RuntimeIdentity{}, fmt.Errorf("provider is required")
	}
	if input.ProviderSubject == "" {
		return RuntimeUser{}, RuntimeIdentity{}, fmt.Errorf("provider subject is required")
	}
	now := s.clock().UTC()
	if identity, ok, err := s.repo.GetRuntimeIdentityByProviderSubject(ctx, input.Provider, input.ProviderSubject); err != nil || ok {
		if err != nil {
			return RuntimeUser{}, RuntimeIdentity{}, err
		}
		identity.Email = input.Email
		identity.EmailVerified = input.EmailVerified
		identity.DisplayName = input.DisplayName
		identity.AvatarURL = input.AvatarURL
		identity.TailnetUser = input.TailnetUser
		identity.TailnetDevice = input.TailnetDevice
		identity.TailnetNodeID = input.TailnetNodeID
		identity.Groups = append([]string{}, input.Groups...)
		identity.LastSeenAt = now
		if err := s.repo.SaveRuntimeIdentity(ctx, identity); err != nil {
			return RuntimeUser{}, RuntimeIdentity{}, err
		}
		user, ok, err := s.repo.GetRuntimeUser(ctx, identity.UserID)
		if err != nil {
			return RuntimeUser{}, RuntimeIdentity{}, err
		}
		if !ok {
			return RuntimeUser{}, RuntimeIdentity{}, fmt.Errorf("runtime user not found")
		}
		user.LastSeenAt = now
		if user.DisplayName == "" && input.DisplayName != "" {
			user.DisplayName = input.DisplayName
		}
		if user.AvatarURL == "" && input.AvatarURL != "" {
			user.AvatarURL = input.AvatarURL
		}
		if err := s.repo.SaveRuntimeUser(ctx, user); err != nil {
			return RuntimeUser{}, RuntimeIdentity{}, err
		}
		return user, identity, nil
	}

	var user RuntimeUser
	if input.EmailVerified && input.Email != "" {
		if existing, ok, err := s.repo.GetRuntimeUserByEmail(ctx, input.Email); err != nil {
			return RuntimeUser{}, RuntimeIdentity{}, err
		} else if ok {
			user = existing
		}
	}
	if user.ID == "" {
		primaryEmail := input.Email
		if primaryEmail == "" {
			primaryEmail = string(input.Provider) + ":" + input.ProviderSubject
		}
		user = RuntimeUser{ID: RuntimeUserID("user-" + randomToken(9)), PrimaryEmail: primaryEmail, DisplayName: input.DisplayName, AvatarURL: input.AvatarURL, CreatedAt: now, LastSeenAt: now}
	} else {
		user.LastSeenAt = now
		if user.DisplayName == "" && input.DisplayName != "" {
			user.DisplayName = input.DisplayName
		}
		if user.AvatarURL == "" && input.AvatarURL != "" {
			user.AvatarURL = input.AvatarURL
		}
	}
	if err := s.repo.SaveRuntimeUser(ctx, user); err != nil {
		return RuntimeUser{}, RuntimeIdentity{}, err
	}
	identity := RuntimeIdentity{ID: RuntimeIdentityID("ident-" + randomToken(9)), UserID: user.ID, Provider: input.Provider, ProviderSubject: input.ProviderSubject, Email: input.Email, EmailVerified: input.EmailVerified, DisplayName: input.DisplayName, AvatarURL: input.AvatarURL, TailnetUser: input.TailnetUser, TailnetDevice: input.TailnetDevice, TailnetNodeID: input.TailnetNodeID, Groups: append([]string{}, input.Groups...), CreatedAt: now, LastSeenAt: now}
	if err := s.repo.SaveRuntimeIdentity(ctx, identity); err != nil {
		return RuntimeUser{}, RuntimeIdentity{}, err
	}
	return user, identity, nil
}

// AuthService.CreateRuntimeAuthSession creates runtime auth session for the AuthService receiver.
func (s *AuthService) CreateRuntimeAuthSession(ctx context.Context, user RuntimeUser, identity RuntimeIdentity, userAgent, remoteAddr string, ttl time.Duration) (RuntimeSessionResult, error) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	token := "tcsess_" + randomToken(32)
	now := s.clock().UTC()
	session := RuntimeAuthSession{ID: RuntimeAuthSessionID("sess-" + randomToken(9)), UserID: user.ID, IdentityID: identity.ID, TokenHash: hashCredential(token), Provider: identity.Provider, UserAgent: strings.TrimSpace(userAgent), RemoteAddr: strings.TrimSpace(remoteAddr), CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(ttl)}
	if err := s.repo.SaveRuntimeAuthSession(ctx, session); err != nil {
		return RuntimeSessionResult{}, err
	}
	return RuntimeSessionResult{Token: token, Session: session, User: user, Identity: identity}, nil
}

// AuthService.ValidateRuntimeAuthSession validates runtime auth session for the AuthService receiver.
func (s *AuthService) ValidateRuntimeAuthSession(ctx context.Context, token string) (RuntimeAuthSession, bool, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return RuntimeAuthSession{}, false, nil
	}
	session, ok, err := s.repo.GetRuntimeAuthSessionByTokenHash(ctx, hashCredential(token))
	if err != nil || !ok {
		return RuntimeAuthSession{}, ok, err
	}
	now := s.clock().UTC()
	if session.RevokedAt != nil || !now.Before(session.ExpiresAt) {
		return RuntimeAuthSession{}, false, nil
	}
	session.LastSeenAt = now
	_ = s.repo.SaveRuntimeAuthSession(ctx, session)
	return session, true, nil
}

// AuthService.RevokeRuntimeAuthSession implements the revoke runtime auth session operation
// for the AuthService receiver.
func (s *AuthService) RevokeRuntimeAuthSession(ctx context.Context, token string) error {
	session, ok, err := s.repo.GetRuntimeAuthSessionByTokenHash(ctx, hashCredential(token))
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	now := s.clock().UTC()
	session.RevokedAt = &now
	return s.repo.SaveRuntimeAuthSession(ctx, session)
}

// hashCredential implements the hash credential operation.
func hashCredential(credential string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(credential)))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// randomToken implements the random token operation.
func randomToken(bytesLen int) string {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}
