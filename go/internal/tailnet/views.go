// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"time"

	tailscale "tailscale.com/client/tailscale/v2"
)

type DeviceView struct {
	ID                        string     `json:"id"`
	NodeID                    string     `json:"nodeId"`
	Name                      string     `json:"name"`
	Hostname                  string     `json:"hostname"`
	User                      string     `json:"user"`
	Addresses                 []string   `json:"addresses"`
	OS                        string     `json:"os"`
	ClientVersion             string     `json:"clientVersion"`
	Tags                      []string   `json:"tags"`
	Authorized                bool       `json:"authorized"`
	KeyExpiryDisabled         bool       `json:"keyExpiryDisabled"`
	Expires                   *time.Time `json:"expires,omitempty"`
	LastSeen                  *time.Time `json:"lastSeen,omitempty"`
	ConnectedToControl        bool       `json:"connectedToControl"`
	IsEphemeral               bool       `json:"isEphemeral"`
	IsExternal                bool       `json:"isExternal"`
	BlocksIncomingConnections bool       `json:"blocksIncomingConnections"`
	UpdateAvailable           bool       `json:"updateAvailable"`
	AdvertisedRoutes          []string   `json:"advertisedRoutes,omitempty"`
	EnabledRoutes             []string   `json:"enabledRoutes,omitempty"`
}

type UserView struct {
	ID                 string    `json:"id"`
	DisplayName        string    `json:"displayName"`
	LoginName          string    `json:"loginName"`
	TailnetID          string    `json:"tailnetId"`
	Created            time.Time `json:"created"`
	Type               string    `json:"type"`
	Role               string    `json:"role"`
	Status             string    `json:"status"`
	DeviceCount        int       `json:"deviceCount"`
	LastSeen           time.Time `json:"lastSeen"`
	CurrentlyConnected bool      `json:"currentlyConnected"`
}

type KeyView struct {
	ID          string     `json:"id"`
	KeyType     string     `json:"keyType"`
	Description string     `json:"description"`
	Created     time.Time  `json:"created"`
	Updated     time.Time  `json:"updated"`
	Expires     time.Time  `json:"expires"`
	Revoked     *time.Time `json:"revoked,omitempty"`
	Invalid     bool       `json:"invalid"`
	Scopes      []string   `json:"scopes,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	UserID      string     `json:"userId,omitempty"`
	Audience    string     `json:"audience,omitempty"`
	Issuer      string     `json:"issuer,omitempty"`
	Subject     string     `json:"subject,omitempty"`
}

type RawPolicyView struct {
	HuJSON string `json:"hujson"`
	ETag   string `json:"etag"`
}

type TailnetSettingsView struct {
	ACLsExternallyManagedOn                bool   `json:"aclsExternallyManagedOn"`
	ACLsExternalLink                       string `json:"aclsExternalLink"`
	DevicesApprovalOn                      bool   `json:"devicesApprovalOn"`
	DevicesAutoUpdatesOn                   bool   `json:"devicesAutoUpdatesOn"`
	DevicesKeyDurationDays                 int    `json:"devicesKeyDurationDays"`
	UsersApprovalOn                        bool   `json:"usersApprovalOn"`
	UsersRoleAllowedToJoinExternalTailnets string `json:"usersRoleAllowedToJoinExternalTailnets"`
	NetworkFlowLoggingOn                   bool   `json:"networkFlowLoggingOn"`
	RegionalRoutingOn                      bool   `json:"regionalRoutingOn"`
	PostureIdentityCollectionOn            bool   `json:"postureIdentityCollectionOn"`
	HTTPSEnabled                           bool   `json:"httpsEnabled"`
}

// deviceView implements the device view operation.
func deviceView(device tailscale.Device) DeviceView {
	return DeviceView{
		ID:                        device.ID,
		NodeID:                    device.NodeID,
		Name:                      device.Name,
		Hostname:                  device.Hostname,
		User:                      device.User,
		Addresses:                 append([]string{}, device.Addresses...),
		OS:                        device.OS,
		ClientVersion:             device.ClientVersion,
		Tags:                      append([]string{}, device.Tags...),
		Authorized:                device.Authorized,
		KeyExpiryDisabled:         device.KeyExpiryDisabled,
		Expires:                   timePtr(device.Expires.Time),
		LastSeen:                  tailscaleTimePtr(device.LastSeen),
		ConnectedToControl:        device.ConnectedToControl,
		IsEphemeral:               device.IsEphemeral,
		IsExternal:                device.IsExternal,
		BlocksIncomingConnections: device.BlocksIncomingConnections,
		UpdateAvailable:           device.UpdateAvailable,
		AdvertisedRoutes:          append([]string{}, device.AdvertisedRoutes...),
		EnabledRoutes:             append([]string{}, device.EnabledRoutes...),
	}
}

// userView implements the user view operation.
func userView(user tailscale.User) UserView {
	return UserView{
		ID:                 user.ID,
		DisplayName:        user.DisplayName,
		LoginName:          user.LoginName,
		TailnetID:          user.TailnetID,
		Created:            user.Created,
		Type:               string(user.Type),
		Role:               string(user.Role),
		Status:             string(user.Status),
		DeviceCount:        user.DeviceCount,
		LastSeen:           user.LastSeen,
		CurrentlyConnected: user.CurrentlyConnected,
	}
}

// keyView implements the key view operation.
func keyView(key tailscale.Key) KeyView {
	return KeyView{
		ID:          key.ID,
		KeyType:     key.KeyType,
		Description: key.Description,
		Created:     key.Created,
		Updated:     key.Updated,
		Expires:     key.Expires,
		Revoked:     timePtr(key.Revoked),
		Invalid:     key.Invalid,
		Scopes:      append([]string{}, key.Scopes...),
		Tags:        append([]string{}, key.Tags...),
		UserID:      key.UserID,
		Audience:    key.Audience,
		Issuer:      key.Issuer,
		Subject:     key.Subject,
	}
}

// tailnetSettingsView implements the tailnet settings view operation.
func tailnetSettingsView(settings tailscale.TailnetSettings) TailnetSettingsView {
	return TailnetSettingsView{
		ACLsExternallyManagedOn:                settings.ACLsExternallyManagedOn,
		ACLsExternalLink:                       settings.ACLsExternalLink,
		DevicesApprovalOn:                      settings.DevicesApprovalOn,
		DevicesAutoUpdatesOn:                   settings.DevicesAutoUpdatesOn,
		DevicesKeyDurationDays:                 settings.DevicesKeyDurationDays,
		UsersApprovalOn:                        settings.UsersApprovalOn,
		UsersRoleAllowedToJoinExternalTailnets: string(settings.UsersRoleAllowedToJoinExternalTailnets),
		NetworkFlowLoggingOn:                   settings.NetworkFlowLoggingOn,
		RegionalRoutingOn:                      settings.RegionalRoutingOn,
		PostureIdentityCollectionOn:            settings.PostureIdentityCollectionOn,
		HTTPSEnabled:                           settings.HTTPSEnabled,
	}
}

// timePtr implements the time ptr operation.
func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	value = value.UTC()
	return &value
}

// tailscaleTimePtr implements the tailscale time ptr operation.
func tailscaleTimePtr(value *tailscale.Time) *time.Time {
	if value == nil {
		return nil
	}
	return timePtr(value.Time)
}
