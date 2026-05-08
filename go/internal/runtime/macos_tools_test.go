package runtime

import (
	"path/filepath"
	goruntime "runtime"
	"testing"
)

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

func TestMacOSToolsHostCompatibility(t *testing.T) {
	for _, name := range []string{"macos_system_profiler", "macos_spotlight_search", "macos_app_list", "macos_open"} {
		got := isHostCompatibleToolName(name)
		want := goruntime.GOOS == "darwin"
		if got != want {
			t.Fatalf("%s host compatibility = %v, want %v for GOOS=%s", name, got, want, goruntime.GOOS)
		}
	}
}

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

func TestMacOSSystemProfilerDataTypeValidation(t *testing.T) {
	if !isSafeSystemProfilerDataType("SPHardwareDataType") {
		t.Fatal("expected SPHardwareDataType to be valid")
	}
	if isSafeSystemProfilerDataType("SPHardwareDataType;rm") {
		t.Fatal("expected punctuation in data type to be rejected")
	}
}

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
