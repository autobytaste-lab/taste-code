// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"testing"
)

// TestMacOSToolsRegisteredWithExpectedPermissions verifies the behavior covered by mac os
// tools registered with expected permissions.
func TestMacOSToolsRegisteredWithExpectedPermissions(t *testing.T) {
	specs := mvpToolSpecsByName()
	for _, name := range []string{"macos_system_profiler", "macos_spotlight_search", "macos_app_list", "macos_open"} {
		if _, ok := specs[name]; !ok {
			t.Fatalf("missing macOS builtin tool %q", name)
		}
	}
	if specs["macos_system_profiler"].RequiredPermission != PermissionReadOnly {
		t.Fatalf("macos_system_profiler permission = %q, want read-only", specs["macos_system_profiler"].RequiredPermission)
	}
	if specs["macos_spotlight_search"].RequiredPermission != PermissionReadOnly {
		t.Fatalf("macos_spotlight_search permission = %q, want read-only", specs["macos_spotlight_search"].RequiredPermission)
	}
	if specs["macos_app_list"].RequiredPermission != PermissionReadOnly {
		t.Fatalf("macos_app_list permission = %q, want read-only", specs["macos_app_list"].RequiredPermission)
	}
	if specs["macos_open"].RequiredPermission != PermissionDangerFull {
		t.Fatalf("macos_open permission = %q, want danger-full-access", specs["macos_open"].RequiredPermission)
	}
}

// TestMacOSToolsHostCompatibility verifies the behavior covered by mac os tools host compatibility.
func TestMacOSToolsHostCompatibility(t *testing.T) {
	for _, name := range []string{"macos_system_profiler", "macos_spotlight_search", "macos_app_list", "macos_open"} {
		got := isHostCompatibleToolName(name)
		want := goruntime.GOOS == "darwin"
		if got != want {
			t.Fatalf("%s host compatibility = %v, want %v for GOOS=%s", name, got, want, goruntime.GOOS)
		}
	}
}

// TestMacOSToolAliasesNormalize verifies the behavior covered by mac os tool aliases normalize.
func TestMacOSToolAliasesNormalize(t *testing.T) {
	tests := map[string]string{
		"macOSOpen":            "macos_open",
		"macosAppList":         "macos_app_list",
		"macosSpotlightSearch": "macos_spotlight_search",
		"macosSystemProfiler":  "macos_system_profiler",
	}
	for input, want := range tests {
		if got := canonicalExecutorToolName(input); got != want {
			t.Fatalf("canonicalExecutorToolName(%q) = %q, want %q", input, got, want)
		}
	}
}

// TestMacOSPathResolution verifies the behavior covered by mac os path resolution.
func TestMacOSPathResolution(t *testing.T) {
	base := t.TempDir()
	got, err := resolveMacOSPath(base, "README.md")
	if err != nil {
		t.Fatalf("resolveMacOSPath: %v", err)
	}
	want := filepath.Join(base, "README.md")
	if got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
}

// TestMacOSSystemProfilerDataTypeValidation verifies the behavior covered by mac os system
// profiler data type validation.
func TestMacOSSystemProfilerDataTypeValidation(t *testing.T) {
	if !isSafeSystemProfilerDataType("SPHardwareDataType") {
		t.Fatal("expected SPHardwareDataType to be valid")
	}
	if isSafeSystemProfilerDataType("SPHardwareDataType;rm") {
		t.Fatal("expected punctuation in data type to be rejected")
	}
}

// TestMacOSScreenRecordRegistered verifies the behavior covered by mac os screen record registered.
func TestMacOSScreenRecordRegistered(t *testing.T) {
	specs := mvpToolSpecsByName()
	spec, ok := specs["macos_screen_record"]
	if !ok {
		t.Fatal("missing macos_screen_record builtin tool")
	}
	if spec.RequiredPermission != PermissionDangerFull {
		t.Fatalf("macos_screen_record permission = %q, want danger-full-access", spec.RequiredPermission)
	}
	if got := canonicalExecutorToolName("macosScreenRecord"); got != "macos_screen_record" {
		t.Fatalf("canonicalExecutorToolName(macosScreenRecord) = %q", got)
	}
	got := isHostCompatibleToolName("macos_screen_record")
	want := goruntime.GOOS == "darwin"
	if got != want {
		t.Fatalf("macos_screen_record host compatibility = %v, want %v", got, want)
	}
}

// TestMacOSScreenRecordHelpers verifies the behavior covered by mac os screen record helpers.
func TestMacOSScreenRecordHelpers(t *testing.T) {
	base := t.TempDir()
	got, err := resolveMacOSRecordingOutputPath(base, "captures/demo")
	if err != nil {
		t.Fatalf("resolveMacOSRecordingOutputPath: %v", err)
	}
	want := filepath.Join(base, "captures", "demo.mov")
	if got != want {
		t.Fatalf("recording path = %q, want %q", got, want)
	}
	if !isSafeScreenCaptureRegion("1,2,300,400") {
		t.Fatal("expected valid screencapture region")
	}
	if isSafeScreenCaptureRegion("1,2,300;rm,400") {
		t.Fatal("expected invalid screencapture region to be rejected")
	}
}

// TestMacOSVMServiceScreenshotRegistered verifies the behavior covered by mac osvm service
// screenshot registered.
func TestMacOSVMServiceScreenshotRegistered(t *testing.T) {
	specs := mvpToolSpecsByName()
	spec, ok := specs["macos_vm_service_screenshot"]
	if !ok {
		t.Fatal("missing macos_vm_service_screenshot builtin tool")
	}
	if spec.RequiredPermission != PermissionDangerFull {
		t.Fatalf("macos_vm_service_screenshot permission = %q, want danger-full-access", spec.RequiredPermission)
	}
	if got := canonicalExecutorToolName("macosVMServiceScreenshot"); got != "macos_vm_service_screenshot" {
		t.Fatalf("canonicalExecutorToolName(macosVMServiceScreenshot) = %q", got)
	}
	got := isHostCompatibleToolName("macos_vm_service_screenshot")
	want := goruntime.GOOS == "darwin"
	if got != want {
		t.Fatalf("macos_vm_service_screenshot host compatibility = %v, want %v", got, want)
	}
}

// TestMacOSVMServiceScreenshotHelpers verifies the behavior covered by mac osvm service
// screenshot helpers.
func TestMacOSVMServiceScreenshotHelpers(t *testing.T) {
	base := t.TempDir()
	got, err := resolveMacOSVMScreenshotOutputPath(base, "captures/app")
	if err != nil {
		t.Fatalf("resolveMacOSVMScreenshotOutputPath: %v", err)
	}
	want := filepath.Join(base, "captures", "app.png")
	if got != want {
		t.Fatalf("screenshot path = %q, want %q", got, want)
	}
	got, err = resolveMacOSVMScreenshotOutputPath(base, "captures/app.png")
	if err != nil {
		t.Fatalf("resolveMacOSVMScreenshotOutputPath with png: %v", err)
	}
	if got != want {
		t.Fatalf("screenshot png path = %q, want %q", got, want)
	}
	got, err = resolveMacOSVMScreenshotOutputPath(base, "")
	if err != nil {
		t.Fatalf("resolveMacOSVMScreenshotOutputPath default: %v", err)
	}
	wantDefaultDir, err := filepath.Abs(filepath.Join(base, ".tastecode", "screenshots"))
	if err != nil {
		t.Fatalf("filepath.Abs default dir: %v", err)
	}
	if filepath.Dir(got) != wantDefaultDir {
		t.Fatalf("default screenshot dir = %q, want %q", filepath.Dir(got), wantDefaultDir)
	}
	if filepath.Ext(got) != ".png" {
		t.Fatalf("default screenshot ext = %q, want .png", filepath.Ext(got))
	}
	if _, err := resolveMacOSVMScreenshotOutputPath(base, "captures/app.jpg"); err == nil {
		t.Fatal("expected non-png screenshot output path to be rejected")
	}
}

// TestNormalizeVMServiceWebSocketURI verifies the behavior covered by normalize vm service web
// socket uri.
func TestNormalizeVMServiceWebSocketURI(t *testing.T) {
	tests := map[string]string{
		"http://127.0.0.1:12345/abc=/":   "ws://127.0.0.1:12345/abc=/ws",
		"http://localhost:12345/abc=/ws": "ws://localhost:12345/abc=/ws",
		"ws://127.0.0.1:12345/abc=/":     "ws://127.0.0.1:12345/abc=/ws",
		"ws://127.0.0.1:12345/abc=/ws":   "ws://127.0.0.1:12345/abc=/ws",
	}
	for input, want := range tests {
		got, err := normalizeVMServiceWebSocketURI(input)
		if err != nil {
			t.Fatalf("normalizeVMServiceWebSocketURI(%q): %v", input, err)
		}
		if got != want {
			t.Fatalf("normalizeVMServiceWebSocketURI(%q) = %q, want %q", input, got, want)
		}
	}
	for _, input := range []string{"ftp://127.0.0.1:12345/", "http://example.com:12345/", "not a url"} {
		if got, err := normalizeVMServiceWebSocketURI(input); err == nil {
			t.Fatalf("normalizeVMServiceWebSocketURI(%q) = %q, want error", input, got)
		}
	}
}

// TestExtractVMServiceScreenshotBase64 verifies the behavior covered by extract vm service
// screenshot base 64.
func TestExtractVMServiceScreenshotBase64(t *testing.T) {
	for _, result := range []map[string]interface{}{
		{"screenshot": "abc"},
		{"data": "abc"},
		{"image": "abc"},
		{"result": map[string]interface{}{"screenshot": "abc"}},
		{"screenshot": "data:image/png;base64,abc"},
	} {
		got, err := extractVMServiceScreenshotBase64(result)
		if err != nil {
			t.Fatalf("extractVMServiceScreenshotBase64: %v", err)
		}
		if got == "" {
			t.Fatal("expected screenshot data")
		}
	}
	if _, err := extractVMServiceScreenshotBase64(map[string]interface{}{"ok": true}); err == nil {
		t.Fatal("expected missing screenshot data to return error")
	}
}

// TestMacOSVMServiceScreenshotImagePaths verifies the behavior covered by mac osvm service
// screenshot image paths.
func TestMacOSVMServiceScreenshotImagePaths(t *testing.T) {
	base := t.TempDir()
	shot := filepath.Join(base, "shot.png")
	if err := os.WriteFile(shot, []byte("png"), 0o644); err != nil {
		t.Fatalf("write screenshot: %v", err)
	}
	output := `{"success":true,"output_path":` + strconv.Quote(shot) + `}`
	got := ImagePathsForToolResult("macos_vm_service_screenshot", output)
	if len(got) != 1 || got[0] != shot {
		t.Fatalf("ImagePathsForToolResult = %#v, want [%q]", got, shot)
	}
	if got := ImagePathsForToolResult("macos_vm_service_screenshot", `{"success":false,"output_path":`+strconv.Quote(shot)+`}`); len(got) != 0 {
		t.Fatalf("failed screenshot image paths = %#v, want empty", got)
	}
	browserShot := filepath.Join(base, "browser-shot.png")
	if err := os.WriteFile(browserShot, []byte("png"), 0o644); err != nil {
		t.Fatalf("write browser screenshot: %v", err)
	}
	browserOutput := `{"status":"ok","screenshot_path":` + strconv.Quote(browserShot) + `}`
	got = ImagePathsForToolResult("browser_screenshot", browserOutput)
	if len(got) != 1 || got[0] != browserShot {
		t.Fatalf("browser screenshot ImagePathsForToolResult = %#v, want [%q]", got, browserShot)
	}
	if got := ImagePathsForToolResult("browser_screenshot", `{"status":"ok","screenshot_path":"/tmp/missing.png"}`); len(got) != 0 {
		t.Fatalf("missing browser screenshot image paths = %#v, want empty", got)
	}
	if got := ImagePathsForToolResult("bash", output); len(got) != 0 {
		t.Fatalf("non-screenshot tool image paths = %#v, want empty", got)
	}
}
