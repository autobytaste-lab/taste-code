// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	tailscale "tailscale.com/client/tailscale/v2"
)

type AdminConfig struct {
	Enabled           bool
	Tailnet           string
	OAuthClientID     string
	OAuthClientSecret string
	APIKey            string
	Scopes            []string
	BaseURL           string
	HTTPClient        *http.Client
	AuditSink         AdminAuditSink
}

type AdminClient struct {
	client    *tailscale.Client
	auditSink AdminAuditSink
}

type AdminAuditSink func(context.Context, AdminAuditEvent)

type AdminAuditEvent struct {
	Time     time.Time         `json:"time"`
	Action   string            `json:"action"`
	TargetID string            `json:"targetId,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

type AuthKeyCreateRequest struct {
	Description   string
	ExpirySeconds int64
	Reusable      bool
	Ephemeral     bool
	Preauthorized bool
	Tags          []string
}

type DeviceListOptions struct {
	Filters map[string][]string
}

type UserListOptions struct {
	Type string
	Role string
}

type AdminReader interface {
	ListDeviceViews(context.Context) ([]DeviceView, error)
	GetDeviceView(context.Context, string) (*DeviceView, error)
	ListUserViews(context.Context) ([]UserView, error)
	GetUserView(context.Context, string) (*UserView, error)
	ListKeyViews(context.Context, bool) ([]KeyView, error)
	GetRawPolicy(context.Context) (*RawPolicyView, error)
	GetTailnetSettings(context.Context) (*TailnetSettingsView, error)
}

type AdminWriter interface {
	SetDeviceAuthorized(context.Context, string, bool) error
	DeleteDevice(context.Context, string) error
	RenameDevice(context.Context, string, string) error
	SetDeviceTags(context.Context, string, []string) error
	SetDeviceKeyExpiryDisabled(context.Context, string, bool) error
	SetDeviceSubnetRoutes(context.Context, string, []string) error
	CreateAuthKeyView(context.Context, AuthKeyCreateRequest) (*KeyView, error)
	DeleteKey(context.Context, string) error
	SetRawPolicy(context.Context, string, string) error
}

type AdminReadWriter interface {
	AdminReader
	AdminWriter
}

// NewAdminClient constructs and returns admin client.
func NewAdminClient(cfg AdminConfig) (*AdminClient, error) {
	if !cfg.Enabled {
		return nil, adminUnavailableError("tailscale admin API is disabled")
	}
	client := &tailscale.Client{
		Tailnet:   strings.TrimSpace(cfg.Tailnet),
		UserAgent: "tastecode-go",
		HTTP:      cfg.HTTPClient,
	}
	if client.HTTP == nil {
		client.HTTP = &http.Client{Timeout: time.Minute}
	}
	if baseURL := strings.TrimSpace(cfg.BaseURL); baseURL != "" {
		parsed, err := url.Parse(baseURL)
		if err != nil {
			return nil, fmt.Errorf("parse tailscale API base URL: %w", err)
		}
		client.BaseURL = parsed
	}
	if strings.TrimSpace(cfg.OAuthClientID) != "" || strings.TrimSpace(cfg.OAuthClientSecret) != "" {
		if strings.TrimSpace(cfg.OAuthClientID) == "" || strings.TrimSpace(cfg.OAuthClientSecret) == "" {
			return nil, adminValidationError("tailscale OAuth client ID and secret are both required")
		}
		client.Auth = &tailscale.OAuth{
			ClientID:     strings.TrimSpace(cfg.OAuthClientID),
			ClientSecret: cfg.OAuthClientSecret,
			Scopes:       cleanScopes(cfg.Scopes),
		}
	} else if strings.TrimSpace(cfg.APIKey) != "" {
		client.APIKey = cfg.APIKey
	} else {
		return nil, adminValidationError("tailscale admin API requires OAuth credentials or API key")
	}
	return &AdminClient{client: client, auditSink: cfg.AuditSink}, nil
}

// AdminClient.ListDevices lists devices for the AdminClient receiver.
func (c *AdminClient) ListDevices(ctx context.Context) ([]tailscale.Device, error) {
	return c.ListDevicesWithOptions(ctx, DeviceListOptions{})
}

// AdminClient.ListDevicesWithOptions lists devices with options for the AdminClient receiver.
func (c *AdminClient) ListDevicesWithOptions(ctx context.Context, options DeviceListOptions) ([]tailscale.Device, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	listOptions := []tailscale.ListDevicesOptions{tailscale.WithFields(tailscale.IncludeFieldsAll)}
	filters := cleanDeviceFilters(options.Filters)
	filterKeys := make([]string, 0, len(filters))
	for key := range filters {
		filterKeys = append(filterKeys, key)
	}
	sort.Strings(filterKeys)
	for _, key := range filterKeys {
		values := filters[key]
		listOptions = append(listOptions, tailscale.WithFilter(key, values))
	}
	devices, err := c.client.Devices().List(ctx, listOptions...)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	return devices, nil
}

// AdminClient.ListDeviceViews lists device views for the AdminClient receiver.
func (c *AdminClient) ListDeviceViews(ctx context.Context) ([]DeviceView, error) {
	devices, err := c.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]DeviceView, 0, len(devices))
	for _, device := range devices {
		out = append(out, deviceView(device))
	}
	return out, nil
}

// AdminClient.GetDevice returns device for the AdminClient receiver.
func (c *AdminClient) GetDevice(ctx context.Context, deviceID string) (*tailscale.Device, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return nil, err
	}
	device, err := c.client.Devices().GetWithAllFields(ctx, deviceID)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	return device, nil
}

// AdminClient.GetDeviceView returns device view for the AdminClient receiver.
func (c *AdminClient) GetDeviceView(ctx context.Context, deviceID string) (*DeviceView, error) {
	device, err := c.GetDevice(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	view := deviceView(*device)
	return &view, nil
}

// AdminClient.ListUsers lists users for the AdminClient receiver.
func (c *AdminClient) ListUsers(ctx context.Context) ([]tailscale.User, error) {
	return c.ListUsersWithOptions(ctx, UserListOptions{})
}

// AdminClient.ListUsersWithOptions lists users with options for the AdminClient receiver.
func (c *AdminClient) ListUsersWithOptions(ctx context.Context, options UserListOptions) ([]tailscale.User, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	var userType *tailscale.UserType
	if value := strings.TrimSpace(options.Type); value != "" {
		typed := tailscale.UserType(value)
		userType = &typed
	}
	var role *tailscale.UserRole
	if value := strings.TrimSpace(options.Role); value != "" {
		typed := tailscale.UserRole(value)
		role = &typed
	}
	users, err := c.client.Users().List(ctx, userType, role)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	return users, nil
}

// AdminClient.ListUserViews lists user views for the AdminClient receiver.
func (c *AdminClient) ListUserViews(ctx context.Context) ([]UserView, error) {
	users, err := c.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]UserView, 0, len(users))
	for _, user := range users {
		out = append(out, userView(user))
	}
	return out, nil
}

// AdminClient.GetUser returns user for the AdminClient receiver.
func (c *AdminClient) GetUser(ctx context.Context, userID string) (*tailscale.User, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	userID, err := cleanRequiredTailnetValue(userID, "user ID")
	if err != nil {
		return nil, err
	}
	user, err := c.client.Users().Get(ctx, userID)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	return user, nil
}

// AdminClient.GetUserView returns user view for the AdminClient receiver.
func (c *AdminClient) GetUserView(ctx context.Context, userID string) (*UserView, error) {
	user, err := c.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	view := userView(*user)
	return &view, nil
}

// AdminClient.ListKeys lists keys for the AdminClient receiver.
func (c *AdminClient) ListKeys(ctx context.Context, all bool) ([]tailscale.Key, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	keys, err := c.client.Keys().List(ctx, all)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	return keys, nil
}

// AdminClient.ListKeyViews lists key views for the AdminClient receiver.
func (c *AdminClient) ListKeyViews(ctx context.Context, all bool) ([]KeyView, error) {
	keys, err := c.ListKeys(ctx, all)
	if err != nil {
		return nil, err
	}
	out := make([]KeyView, 0, len(keys))
	for _, key := range keys {
		out = append(out, keyView(key))
	}
	return out, nil
}

// AdminClient.GetRawPolicy returns raw policy for the AdminClient receiver.
func (c *AdminClient) GetRawPolicy(ctx context.Context) (*RawPolicyView, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	raw, err := c.client.PolicyFile().Raw(ctx)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	return &RawPolicyView{HuJSON: raw.HuJSON, ETag: raw.ETag}, nil
}

// AdminClient.GetTailnetSettings returns tailnet settings for the AdminClient receiver.
func (c *AdminClient) GetTailnetSettings(ctx context.Context) (*TailnetSettingsView, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	settings, err := c.client.TailnetSettings().Get(ctx)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	view := tailnetSettingsView(*settings)
	return &view, nil
}

// AdminClient.SetDeviceAuthorized sets device authorized for the AdminClient receiver.
func (c *AdminClient) SetDeviceAuthorized(ctx context.Context, deviceID string, authorized bool) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return err
	}
	if err := c.client.Devices().SetAuthorized(ctx, deviceID, authorized); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "device.set_authorized", deviceID, map[string]string{"authorized": fmt.Sprint(authorized)})
	return nil
}

// AdminClient.DeleteDevice deletes device for the AdminClient receiver.
func (c *AdminClient) DeleteDevice(ctx context.Context, deviceID string) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return err
	}
	if err := c.client.Devices().Delete(ctx, deviceID); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "device.delete", deviceID, nil)
	return nil
}

// AdminClient.RenameDevice implements the rename device operation for the AdminClient receiver.
func (c *AdminClient) RenameDevice(ctx context.Context, deviceID string, name string) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return err
	}
	name, err = cleanRequiredTailnetValue(name, "device name")
	if err != nil {
		return err
	}
	if err := c.client.Devices().SetName(ctx, deviceID, name); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "device.rename", deviceID, map[string]string{"name": name})
	return nil
}

// AdminClient.SetDeviceTags sets device tags for the AdminClient receiver.
func (c *AdminClient) SetDeviceTags(ctx context.Context, deviceID string, tags []string) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return err
	}
	tags = cleanUniqueTags(tags)
	for _, tag := range tags {
		if !strings.HasPrefix(tag, "tag:") {
			return adminValidationError("device tags must use the tag: prefix")
		}
	}
	if err := c.client.Devices().SetTags(ctx, deviceID, tags); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "device.set_tags", deviceID, map[string]string{"tagCount": fmt.Sprint(len(tags))})
	return nil
}

// AdminClient.SetDeviceKeyExpiryDisabled sets device key expiry disabled for the AdminClient receiver.
func (c *AdminClient) SetDeviceKeyExpiryDisabled(ctx context.Context, deviceID string, disabled bool) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return err
	}
	if err := c.client.Devices().SetKey(ctx, deviceID, tailscale.DeviceKey{KeyExpiryDisabled: disabled}); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "device.set_key_expiry", deviceID, map[string]string{"keyExpiryDisabled": fmt.Sprint(disabled)})
	return nil
}

// AdminClient.SetDeviceSubnetRoutes sets device subnet routes for the AdminClient receiver.
func (c *AdminClient) SetDeviceSubnetRoutes(ctx context.Context, deviceID string, routes []string) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	deviceID, err := cleanRequiredTailnetValue(deviceID, "device ID")
	if err != nil {
		return err
	}
	routes = cleanUniqueTailnetValues(routes)
	for _, route := range routes {
		if _, _, err := net.ParseCIDR(route); err != nil {
			return adminValidationError("subnet routes must be valid CIDR ranges")
		}
	}
	if err := c.client.Devices().SetSubnetRoutes(ctx, deviceID, routes); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "device.set_subnet_routes", deviceID, map[string]string{"routeCount": fmt.Sprint(len(routes))})
	return nil
}

// AdminClient.CreateAuthKeyView creates auth key view for the AdminClient receiver.
func (c *AdminClient) CreateAuthKeyView(ctx context.Context, request AuthKeyCreateRequest) (*KeyView, error) {
	if err := c.requireClient(); err != nil {
		return nil, err
	}
	if request.ExpirySeconds < 0 {
		return nil, adminValidationError("auth key expiry must be zero or greater")
	}
	create := tailscale.CreateKeyRequest{
		Description:   strings.TrimSpace(request.Description),
		ExpirySeconds: request.ExpirySeconds,
	}
	create.Capabilities.Devices.Create.Reusable = request.Reusable
	create.Capabilities.Devices.Create.Ephemeral = request.Ephemeral
	create.Capabilities.Devices.Create.Preauthorized = request.Preauthorized
	create.Capabilities.Devices.Create.Tags = cleanUniqueTags(request.Tags)
	key, err := c.client.Keys().CreateAuthKey(ctx, create)
	if err != nil {
		return nil, normalizeAdminError(err)
	}
	view := keyView(*key)
	c.emitAudit(ctx, "auth_key.create", view.ID, map[string]string{
		"tagCount":       fmt.Sprint(len(view.Tags)),
		"expirySeconds":  fmt.Sprint(request.ExpirySeconds),
		"preauthorized":  fmt.Sprint(request.Preauthorized),
		"reusable":       fmt.Sprint(request.Reusable),
		"ephemeral":      fmt.Sprint(request.Ephemeral),
		"descriptionSet": fmt.Sprint(strings.TrimSpace(request.Description) != ""),
	})
	return &view, nil
}

// AdminClient.DeleteKey deletes key for the AdminClient receiver.
func (c *AdminClient) DeleteKey(ctx context.Context, keyID string) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	keyID, err := cleanRequiredTailnetValue(keyID, "key ID")
	if err != nil {
		return err
	}
	if err := c.client.Keys().Delete(ctx, keyID); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "auth_key.delete", keyID, nil)
	return nil
}

// AdminClient.SetRawPolicy sets raw policy for the AdminClient receiver.
func (c *AdminClient) SetRawPolicy(ctx context.Context, huJSON string, expectedETag string) error {
	if err := c.requireClient(); err != nil {
		return err
	}
	if strings.TrimSpace(huJSON) == "" {
		return adminValidationError("policy HuJSON is required")
	}
	expectedETag = strings.TrimSpace(expectedETag)
	if expectedETag == "" {
		return adminPreconditionError("missing_policy_etag", "current policy ETag is required for policy writes")
	}
	if err := c.client.PolicyFile().Set(ctx, huJSON, expectedETag); err != nil {
		return normalizeAdminError(err)
	}
	c.emitAudit(ctx, "policy.set", "", map[string]string{"etag": expectedETag, "byteLength": fmt.Sprint(len(huJSON))})
	return nil
}

// AdminClient.requireClient implements the require client operation for the AdminClient receiver.
func (c *AdminClient) requireClient() error {
	if c == nil || c.client == nil {
		return adminUnavailableError("tailscale admin client is nil")
	}
	return nil
}

// AdminClient.emitAudit implements the emit audit operation for the AdminClient receiver.
func (c *AdminClient) emitAudit(ctx context.Context, action string, targetID string, metadata map[string]string) {
	if c == nil || c.auditSink == nil {
		return
	}
	event := AdminAuditEvent{
		Time:     time.Now().UTC(),
		Action:   action,
		TargetID: strings.TrimSpace(targetID),
		Metadata: metadata,
	}
	c.auditSink(ctx, event)
}

// cleanRequiredTailnetValue implements the clean required tailnet value operation.
func cleanRequiredTailnetValue(value string, name string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", adminValidationError(name + " is required")
	}
	if strings.ContainsAny(value, "\x00\r\n") {
		return "", adminValidationError(name + " contains invalid characters")
	}
	return value, nil
}

// cleanUniqueTailnetValues implements the clean unique tailnet values operation.
func cleanUniqueTailnetValues(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// cleanDeviceFilters implements the clean device filters operation.
func cleanDeviceFilters(filters map[string][]string) map[string][]string {
	out := map[string][]string{}
	for key, values := range filters {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		values = cleanUniqueTailnetValues(values)
		if len(values) == 0 {
			continue
		}
		out[key] = values
	}
	return out
}

// cleanScopes implements the clean scopes operation.
func cleanScopes(scopes []string) []string {
	out := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if scope != "" {
			out = append(out, scope)
		}
	}
	return out
}
