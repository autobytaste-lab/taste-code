// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"context"
	"testing"
	"time"
)

type fakeCachedAdmin struct {
	devicesCalls  int
	usersCalls    int
	keysCalls     int
	policyCalls   int
	settingsCalls int
	writeCalls    int
}

// fakeCachedAdmin.ListDeviceViews lists device views for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) ListDeviceViews(context.Context) ([]DeviceView, error) {
	f.devicesCalls++
	return []DeviceView{{ID: "device-1", Hostname: "tastecode-dev", Tags: []string{"tag:tastecode-runtime"}}}, nil
}

// fakeCachedAdmin.GetDeviceView returns device view for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) GetDeviceView(context.Context, string) (*DeviceView, error) {
	return &DeviceView{ID: "device-1"}, nil
}

// fakeCachedAdmin.ListUserViews lists user views for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) ListUserViews(context.Context) ([]UserView, error) {
	f.usersCalls++
	return []UserView{{ID: "user-1", LoginName: "dev@example.com"}}, nil
}

// fakeCachedAdmin.GetUserView returns user view for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) GetUserView(context.Context, string) (*UserView, error) {
	return &UserView{ID: "user-1"}, nil
}

// fakeCachedAdmin.ListKeyViews lists key views for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) ListKeyViews(context.Context, bool) ([]KeyView, error) {
	f.keysCalls++
	return []KeyView{{ID: "key-1", Tags: []string{"tag:tastecode-runtime"}}}, nil
}

// fakeCachedAdmin.GetRawPolicy returns raw policy for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) GetRawPolicy(context.Context) (*RawPolicyView, error) {
	f.policyCalls++
	return &RawPolicyView{HuJSON: `{"tagOwners":{}}`, ETag: "etag-1"}, nil
}

// fakeCachedAdmin.GetTailnetSettings returns tailnet settings for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) GetTailnetSettings(context.Context) (*TailnetSettingsView, error) {
	f.settingsCalls++
	return &TailnetSettingsView{DevicesApprovalOn: true}, nil
}

// fakeCachedAdmin.SetDeviceAuthorized sets device authorized for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) SetDeviceAuthorized(context.Context, string, bool) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.DeleteDevice deletes device for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) DeleteDevice(context.Context, string) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.RenameDevice implements the rename device operation for the fakeCachedAdmin
// receiver.
func (f *fakeCachedAdmin) RenameDevice(context.Context, string, string) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.SetDeviceTags sets device tags for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) SetDeviceTags(context.Context, string, []string) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.SetDeviceKeyExpiryDisabled sets device key expiry disabled for the
// fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) SetDeviceKeyExpiryDisabled(context.Context, string, bool) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.SetDeviceSubnetRoutes sets device subnet routes for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) SetDeviceSubnetRoutes(context.Context, string, []string) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.CreateAuthKeyView creates auth key view for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) CreateAuthKeyView(context.Context, AuthKeyCreateRequest) (*KeyView, error) {
	f.writeCalls++
	return &KeyView{ID: "key-created"}, nil
}

// fakeCachedAdmin.DeleteKey deletes key for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) DeleteKey(context.Context, string) error {
	f.writeCalls++
	return nil
}

// fakeCachedAdmin.SetRawPolicy sets raw policy for the fakeCachedAdmin receiver.
func (f *fakeCachedAdmin) SetRawPolicy(context.Context, string, string) error {
	f.writeCalls++
	return nil
}

// TestCachingAdminReaderCachesReadsAndClonesResults verifies the behavior covered by caching
// admin reader caches reads and clones results.
func TestCachingAdminReaderCachesReadsAndClonesResults(t *testing.T) {
	base := &fakeCachedAdmin{}
	now := time.Date(2026, 5, 11, 0, 0, 0, 0, time.UTC)
	cached := newCachedAdminReader(base, time.Second, func() time.Time { return now })

	devices, err := cached.ListDeviceViews(context.Background())
	if err != nil {
		t.Fatalf("ListDeviceViews: %v", err)
	}
	devices[0].Tags[0] = "tag:mutated"
	devices, err = cached.ListDeviceViews(context.Background())
	if err != nil {
		t.Fatalf("ListDeviceViews cached: %v", err)
	}
	if base.devicesCalls != 1 {
		t.Fatalf("devicesCalls = %d, want 1", base.devicesCalls)
	}
	if devices[0].Tags[0] != "tag:tastecode-runtime" {
		t.Fatalf("cached device was mutated through caller slice: %+v", devices[0])
	}

	_, _ = cached.ListUserViews(context.Background())
	_, _ = cached.ListUserViews(context.Background())
	_, _ = cached.ListKeyViews(context.Background(), true)
	_, _ = cached.ListKeyViews(context.Background(), true)
	_, _ = cached.GetRawPolicy(context.Background())
	_, _ = cached.GetRawPolicy(context.Background())
	_, _ = cached.GetTailnetSettings(context.Background())
	_, _ = cached.GetTailnetSettings(context.Background())
	if base.usersCalls != 1 || base.keysCalls != 1 || base.policyCalls != 1 || base.settingsCalls != 1 {
		t.Fatalf("unexpected cache call counts: %+v", base)
	}

	now = now.Add(2 * time.Second)
	_, _ = cached.ListDeviceViews(context.Background())
	if base.devicesCalls != 2 {
		t.Fatalf("devicesCalls after expiry = %d, want 2", base.devicesCalls)
	}
}

// TestCachingAdminReadWriterInvalidatesAfterWrite verifies the behavior covered by caching
// admin read writer invalidates after write.
func TestCachingAdminReadWriterInvalidatesAfterWrite(t *testing.T) {
	base := &fakeCachedAdmin{}
	wrapped := NewCachingAdminReader(base, time.Minute)
	writer, ok := wrapped.(AdminWriter)
	if !ok {
		t.Fatalf("cached admin did not preserve writer capability")
	}
	if _, err := wrapped.ListDeviceViews(context.Background()); err != nil {
		t.Fatalf("ListDeviceViews: %v", err)
	}
	if _, err := wrapped.ListDeviceViews(context.Background()); err != nil {
		t.Fatalf("ListDeviceViews cached: %v", err)
	}
	if err := writer.SetDeviceTags(context.Background(), "device-1", []string{"tag:tastecode-runtime"}); err != nil {
		t.Fatalf("SetDeviceTags: %v", err)
	}
	if _, err := wrapped.ListDeviceViews(context.Background()); err != nil {
		t.Fatalf("ListDeviceViews after write: %v", err)
	}
	if base.devicesCalls != 2 || base.writeCalls != 1 {
		t.Fatalf("counts after write = devices:%d writes:%d, want 2/1", base.devicesCalls, base.writeCalls)
	}
}
