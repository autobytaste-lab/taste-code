// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tui

import (
	"strings"
	"testing"
)

// ── All builtins load ────────────────────────────────────────────────────────

func TestAllBuiltinsLoad(t *testing.T) {
	for _, name := range BuiltInThemes {
		theme := ForTheme(name)
		if theme.Name() != name {
			t.Errorf("theme %q should self-identify, got %q", name, theme.Name())
		}
	}
}

// ── Unknown falls back to dark ───────────────────────────────────────────────

func TestUnknownFallsBackToDark(t *testing.T) {
	theme := ForTheme("nonexistent")
	if theme.Name() != "dark" {
		t.Errorf("unknown theme should fall back to dark, got %q", theme.Name())
	}
}

// ── Default is dark ──────────────────────────────────────────────────────────

func TestDefaultIsDark(t *testing.T) {
	if DefaultThemeName != "dark" {
		t.Errorf("default theme should be dark, got %q", DefaultThemeName)
	}

	defaultTheme := ColorTheme{}.Default()
	dark := ForTheme("dark")
	if defaultTheme != dark {
		t.Error("default theme should equal dark theme")
	}
}

// ── Registry lists all themes ────────────────────────────────────────────────

func TestRegistryListsAllThemes(t *testing.T) {
	registry := ThemeRegistry{}
	names := registry.ThemeNames()

	expected := []string{"dark", "light", "solarized", "catppuccin-mocha", "deuteranopia"}
	for _, want := range expected {
		found := false
		for _, got := range names {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("theme names should contain %q", want)
		}
	}
}

func TestLightThemeUsesDarkReadableText(t *testing.T) {
	theme := ForTheme("light")
	if theme.TextPrimary != (RgbColor{R: 13, G: 13, B: 13}) {
		t.Errorf("light theme primary text should use Codex text color (13,13,13), got (%d,%d,%d)", theme.TextPrimary.R, theme.TextPrimary.G, theme.TextPrimary.B)
	}
	checks := map[string]RgbColor{
		"primary text":   theme.TextPrimary,
		"secondary text": theme.TextSecondary,
		"quote text":     theme.Quote,
	}
	for label, color := range checks {
		if color.R > 90 || color.G > 90 || color.B > 90 {
			t.Errorf("light theme %s should be dark for clear text display, got (%d,%d,%d)", label, color.R, color.G, color.B)
		}
	}
}

// ── Registry is_builtin ──────────────────────────────────────────────────────

func TestRegistryIsBuiltin(t *testing.T) {
	registry := ThemeRegistry{}

	if !registry.IsBuiltin("dark") {
		t.Error("dark should be a built-in theme")
	}
	if registry.IsBuiltin("custom_theme") {
		t.Error("custom_theme should not be a built-in theme")
	}
}

// ── Preview contains theme name ──────────────────────────────────────────────

func TestPreviewContainsThemeName(t *testing.T) {
	registry := ThemeRegistry{}
	p := registry.Preview("dracula")

	if !strings.Contains(p, "dracula") {
		t.Error("preview should contain theme name")
	}
}

// ── Fg produces ANSI escape ──────────────────────────────────────────────────

func TestFgProducesAnsiEscape(t *testing.T) {
	c := RgbColor{R: 255, G: 0, B: 0}
	s := Fg(c)

	if !strings.HasPrefix(s, "\x1b[38;2;") {
		t.Errorf("fg should start with ANSI true-color prefix, got %q", s)
	}
	if !strings.Contains(s, "255") {
		t.Errorf("fg should contain color value, got %q", s)
	}
}

// ── Deuteranopia uses no green ───────────────────────────────────────────────

func TestDeuteranopiaUsesNoGreen(t *testing.T) {
	theme := ForTheme("deuteranopia")

	// Success should be blue (0,150,200), not green
	expectedSuccess := RgbColor{R: 0, G: 150, B: 200}
	if theme.Success.R != expectedSuccess.R || theme.Success.G != expectedSuccess.G || theme.Success.B != expectedSuccess.B {
		t.Errorf("deuteranopia success should be (0,150,200), got (%d,%d,%d)", theme.Success.R, theme.Success.G, theme.Success.B)
	}

	// Error should be orange (255,140,0), not red
	expectedError := RgbColor{R: 255, G: 140, B: 0}
	if theme.Error.R != expectedError.R || theme.Error.G != expectedError.G || theme.Error.B != expectedError.B {
		t.Errorf("deuteranopia error should be (255,140,0), got (%d,%d,%d)", theme.Error.R, theme.Error.G, theme.Error.B)
	}
}

// ── Solarized uses solarized palette ─────────────────────────────────────────

func TestSolarizedUsesSolarizedPalette(t *testing.T) {
	theme := ForTheme("solarized")

	// Solarized blue: #268ed2 = (38, 139, 210)
	if theme.Heading.R != 38 || theme.Heading.G != 139 || theme.Heading.B != 210 {
		t.Errorf("solarized heading should be (38,139,210), got (%d,%d,%d)", theme.Heading.R, theme.Heading.G, theme.Heading.B)
	}
}

// ── Catppuccin Mocha uses correct palette ────────────────────────────────────

func TestCatppuccinMochaUsesCorrectPalette(t *testing.T) {
	theme := ForTheme("catppuccin-mocha")

	// Catppuccin Mocha blue: #89b4fa = (137, 180, 250)
	if theme.Heading.R != 137 || theme.Heading.G != 180 || theme.Heading.B != 250 {
		t.Errorf("catppuccin-mocha heading should be (137,180,250), got (%d,%d,%d)", theme.Heading.R, theme.Heading.G, theme.Heading.B)
	}
}
