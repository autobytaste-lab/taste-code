// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"context"
	"fmt"
	"sync"
	"time"
)

const DefaultAdminCacheTTL = 5 * time.Second

type adminCacheClock func() time.Time

type cachedAdminReader struct {
	reader AdminReader
	ttl    time.Duration
	now    adminCacheClock

	mu       sync.Mutex
	entries  map[string]adminCacheEntry
	inflight map[string]*adminCacheCall
}

type cachedAdminReadWriter struct {
	*cachedAdminReader
	writer AdminWriter
}

type adminCacheEntry struct {
	expires time.Time
	value   any
}

type adminCacheCall struct {
	done  chan struct{}
	value any
	err   error
}

// NewCachingAdminReader wraps a Tailscale admin reader with a short-lived
// in-memory cache. If the wrapped reader is also a writer, successful writes are
// forwarded and invalidate cached reads.
func NewCachingAdminReader(reader AdminReader, ttl time.Duration) AdminReader {
	if reader == nil {
		return nil
	}
	cached := newCachedAdminReader(reader, ttl, time.Now)
	if writer, ok := reader.(AdminWriter); ok {
		return &cachedAdminReadWriter{cachedAdminReader: cached, writer: writer}
	}
	return cached
}

// newCachedAdminReader implements the new cached admin reader operation.
func newCachedAdminReader(reader AdminReader, ttl time.Duration, now adminCacheClock) *cachedAdminReader {
	if ttl <= 0 {
		ttl = DefaultAdminCacheTTL
	}
	if now == nil {
		now = time.Now
	}
	return &cachedAdminReader{
		reader:   reader,
		ttl:      ttl,
		now:      now,
		entries:  map[string]adminCacheEntry{},
		inflight: map[string]*adminCacheCall{},
	}
}

// cachedAdminReader.ListDeviceViews lists device views for the cachedAdminReader receiver.
func (c *cachedAdminReader) ListDeviceViews(ctx context.Context) ([]DeviceView, error) {
	value, err := c.cached(ctx, "devices", func(context.Context) (any, error) {
		return c.reader.ListDeviceViews(ctx)
	})
	if err != nil {
		return nil, err
	}
	return cloneDeviceViews(value.([]DeviceView)), nil
}

// cachedAdminReader.GetDeviceView returns device view for the cachedAdminReader receiver.
func (c *cachedAdminReader) GetDeviceView(ctx context.Context, id string) (*DeviceView, error) {
	key := "device:" + id
	value, err := c.cached(ctx, key, func(context.Context) (any, error) {
		return c.reader.GetDeviceView(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return cloneDeviceViewPtr(value.(*DeviceView)), nil
}

// cachedAdminReader.ListUserViews lists user views for the cachedAdminReader receiver.
func (c *cachedAdminReader) ListUserViews(ctx context.Context) ([]UserView, error) {
	value, err := c.cached(ctx, "users", func(context.Context) (any, error) {
		return c.reader.ListUserViews(ctx)
	})
	if err != nil {
		return nil, err
	}
	return cloneUserViews(value.([]UserView)), nil
}

// cachedAdminReader.GetUserView returns user view for the cachedAdminReader receiver.
func (c *cachedAdminReader) GetUserView(ctx context.Context, id string) (*UserView, error) {
	key := "user:" + id
	value, err := c.cached(ctx, key, func(context.Context) (any, error) {
		return c.reader.GetUserView(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	return cloneUserViewPtr(value.(*UserView)), nil
}

// cachedAdminReader.ListKeyViews lists key views for the cachedAdminReader receiver.
func (c *cachedAdminReader) ListKeyViews(ctx context.Context, all bool) ([]KeyView, error) {
	key := fmt.Sprintf("keys:%t", all)
	value, err := c.cached(ctx, key, func(context.Context) (any, error) {
		return c.reader.ListKeyViews(ctx, all)
	})
	if err != nil {
		return nil, err
	}
	return cloneKeyViews(value.([]KeyView)), nil
}

// cachedAdminReader.GetRawPolicy returns raw policy for the cachedAdminReader receiver.
func (c *cachedAdminReader) GetRawPolicy(ctx context.Context) (*RawPolicyView, error) {
	value, err := c.cached(ctx, "policy", func(context.Context) (any, error) {
		return c.reader.GetRawPolicy(ctx)
	})
	if err != nil {
		return nil, err
	}
	return cloneRawPolicyViewPtr(value.(*RawPolicyView)), nil
}

// cachedAdminReader.GetTailnetSettings returns tailnet settings for the cachedAdminReader receiver.
func (c *cachedAdminReader) GetTailnetSettings(ctx context.Context) (*TailnetSettingsView, error) {
	value, err := c.cached(ctx, "settings", func(context.Context) (any, error) {
		return c.reader.GetTailnetSettings(ctx)
	})
	if err != nil {
		return nil, err
	}
	return cloneTailnetSettingsViewPtr(value.(*TailnetSettingsView)), nil
}

// cachedAdminReader.cached implements the cached operation for the cachedAdminReader receiver.
func (c *cachedAdminReader) cached(ctx context.Context, key string, load func(context.Context) (any, error)) (any, error) {
	now := c.now()
	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && now.Before(entry.expires) {
		value := entry.value
		c.mu.Unlock()
		return value, nil
	}
	if call := c.inflight[key]; call != nil {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-call.done:
			return call.value, call.err
		}
	}
	call := &adminCacheCall{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	call.value, call.err = load(ctx)

	c.mu.Lock()
	if call.err == nil {
		c.entries[key] = adminCacheEntry{expires: c.now().Add(c.ttl), value: call.value}
	}
	delete(c.inflight, key)
	close(call.done)
	c.mu.Unlock()
	return call.value, call.err
}

// cachedAdminReader.invalidate implements the invalidate operation for the cachedAdminReader receiver.
func (c *cachedAdminReader) invalidate() {
	c.mu.Lock()
	c.entries = map[string]adminCacheEntry{}
	c.mu.Unlock()
}

// cachedAdminReadWriter.SetDeviceAuthorized sets device authorized for the
// cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) SetDeviceAuthorized(ctx context.Context, id string, authorized bool) error {
	if err := c.writer.SetDeviceAuthorized(ctx, id, authorized); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.DeleteDevice deletes device for the cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) DeleteDevice(ctx context.Context, id string) error {
	if err := c.writer.DeleteDevice(ctx, id); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.RenameDevice implements the rename device operation for the
// cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) RenameDevice(ctx context.Context, id string, name string) error {
	if err := c.writer.RenameDevice(ctx, id, name); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.SetDeviceTags sets device tags for the cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) SetDeviceTags(ctx context.Context, id string, tags []string) error {
	if err := c.writer.SetDeviceTags(ctx, id, tags); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.SetDeviceKeyExpiryDisabled sets device key expiry disabled for the
// cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) SetDeviceKeyExpiryDisabled(ctx context.Context, id string, disabled bool) error {
	if err := c.writer.SetDeviceKeyExpiryDisabled(ctx, id, disabled); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.SetDeviceSubnetRoutes sets device subnet routes for the
// cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) SetDeviceSubnetRoutes(ctx context.Context, id string, routes []string) error {
	if err := c.writer.SetDeviceSubnetRoutes(ctx, id, routes); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.CreateAuthKeyView creates auth key view for the cachedAdminReadWriter
// receiver.
func (c *cachedAdminReadWriter) CreateAuthKeyView(ctx context.Context, req AuthKeyCreateRequest) (*KeyView, error) {
	key, err := c.writer.CreateAuthKeyView(ctx, req)
	if err != nil {
		return nil, err
	}
	c.invalidate()
	return key, nil
}

// cachedAdminReadWriter.DeleteKey deletes key for the cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) DeleteKey(ctx context.Context, id string) error {
	if err := c.writer.DeleteKey(ctx, id); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cachedAdminReadWriter.SetRawPolicy sets raw policy for the cachedAdminReadWriter receiver.
func (c *cachedAdminReadWriter) SetRawPolicy(ctx context.Context, huJSON string, etag string) error {
	if err := c.writer.SetRawPolicy(ctx, huJSON, etag); err != nil {
		return err
	}
	c.invalidate()
	return nil
}

// cloneDeviceViews implements the clone device views operation.
func cloneDeviceViews(values []DeviceView) []DeviceView {
	out := append([]DeviceView(nil), values...)
	for i := range out {
		out[i].Addresses = append([]string(nil), out[i].Addresses...)
		out[i].Tags = append([]string(nil), out[i].Tags...)
		out[i].AdvertisedRoutes = append([]string(nil), out[i].AdvertisedRoutes...)
		out[i].EnabledRoutes = append([]string(nil), out[i].EnabledRoutes...)
	}
	return out
}

// cloneDeviceViewPtr implements the clone device view ptr operation.
func cloneDeviceViewPtr(value *DeviceView) *DeviceView {
	if value == nil {
		return nil
	}
	cloned := cloneDeviceViews([]DeviceView{*value})
	return &cloned[0]
}

// cloneUserViews implements the clone user views operation.
func cloneUserViews(values []UserView) []UserView {
	return append([]UserView(nil), values...)
}

// cloneUserViewPtr implements the clone user view ptr operation.
func cloneUserViewPtr(value *UserView) *UserView {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

// cloneKeyViews implements the clone key views operation.
func cloneKeyViews(values []KeyView) []KeyView {
	out := append([]KeyView(nil), values...)
	for i := range out {
		out[i].Scopes = append([]string(nil), out[i].Scopes...)
		out[i].Tags = append([]string(nil), out[i].Tags...)
	}
	return out
}

// cloneRawPolicyViewPtr implements the clone raw policy view ptr operation.
func cloneRawPolicyViewPtr(value *RawPolicyView) *RawPolicyView {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

// cloneTailnetSettingsViewPtr implements the clone tailnet settings view ptr operation.
func cloneTailnetSettingsViewPtr(value *TailnetSettingsView) *TailnetSettingsView {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
