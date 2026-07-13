// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Theme / ThemeVariant: color palette definitions (dark/light/auto) for Lip Gloss styling including primary/accent/success/warning/error colors and dimmed text variants.
package tui

import "fmt"

// ── Theme system (port of theme.rs) ───────────────────────────────────────────

// BuiltInThemes lists all built-in theme presets shipped with the CLI.
var BuiltInThemes = []string{
	"dark",
	"light",
	"solarized",
	"catppuccin-mocha",
	"nord",
	"dracula",
	"monokai",
	"deuteranopia",
}

// DefaultThemeName is the default theme when config has no "theme" key.
const DefaultThemeName = "dark"

// RgbColor is an ANSI RGB color triple.
type RgbColor struct {
	R, G, B uint8
}

// ColorTheme is the full color palette used by the terminal renderer.
type ColorTheme struct {
	Heading         RgbColor
	Emphasis        RgbColor
	Strong          RgbColor
	InlineCode      RgbColor
	Link            RgbColor
	Quote           RgbColor
	TableBorder     RgbColor
	CodeBlockBorder RgbColor
	SpinnerActive   RgbColor
	SpinnerDone     RgbColor
	SpinnerFailed   RgbColor
	Error           RgbColor
	Success         RgbColor
	Warning         RgbColor
	Info            RgbColor
	TextPrimary     RgbColor
	TextSecondary   RgbColor
	Border          RgbColor
}

// Default returns the default color theme (dark).
func (ColorTheme) Default() ColorTheme {
	return ForTheme(DefaultThemeName)
}

// ForTheme looks up a theme by name. Unknown names fall back to dark.
func ForTheme(name string) ColorTheme {
	switch name {
	case "light":
		return themeLight()
	case "solarized":
		return themeSolarized()
	case "catppuccin-mocha":
		return themeCatppuccinMocha()
	case "nord":
		return themeNord()
	case "dracula":
		return themeDracula()
	case "monokai":
		return themeMonokai()
	case "deuteranopia":
		return themeDeuteranopia()
	default:
		return themeDark()
	}
}

// Name returns the theme name if this theme matches a built-in.
func (t ColorTheme) Name() string {
	for _, name := range BuiltInThemes {
		if t == ForTheme(name) {
			return name
		}
	}
	return "custom"
}

// ── Theme definitions ────────────────────────────────────────────────────────

func themeDark() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{100, 181, 246},
		Emphasis:        RgbColor{206, 147, 216},
		Strong:          RgbColor{255, 213, 79},
		InlineCode:      RgbColor{129, 199, 132},
		Link:            RgbColor{100, 181, 246},
		Quote:           RgbColor{97, 97, 97},
		TableBorder:     RgbColor{0, 131, 143},
		CodeBlockBorder: RgbColor{66, 66, 66},
		SpinnerActive:   RgbColor{100, 181, 246},
		SpinnerDone:     RgbColor{129, 199, 132},
		SpinnerFailed:   RgbColor{239, 83, 80},
		Error:           RgbColor{239, 83, 80},
		Success:         RgbColor{129, 199, 132},
		Warning:         RgbColor{255, 171, 64},
		Info:            RgbColor{100, 181, 246},
		TextPrimary:     RgbColor{229, 229, 229},
		TextSecondary:   RgbColor{158, 158, 158},
		Border:          RgbColor{66, 66, 66},
	}
}

// themeLight implements the theme light operation.
func themeLight() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{13, 71, 161},
		Emphasis:        RgbColor{123, 31, 162},
		Strong:          RgbColor{245, 124, 0},
		InlineCode:      RgbColor{27, 94, 32},
		Link:            RgbColor{13, 71, 161},
		Quote:           RgbColor{82, 82, 82},
		TableBorder:     RgbColor{0, 105, 92},
		CodeBlockBorder: RgbColor{189, 189, 189},
		SpinnerActive:   RgbColor{13, 71, 161},
		SpinnerDone:     RgbColor{27, 94, 32},
		SpinnerFailed:   RgbColor{211, 47, 47},
		Error:           RgbColor{211, 47, 47},
		Success:         RgbColor{27, 94, 32},
		Warning:         RgbColor{230, 124, 13},
		Info:            RgbColor{13, 71, 161},
		TextPrimary:     RgbColor{13, 13, 13},
		TextSecondary:   RgbColor{55, 55, 55},
		Border:          RgbColor{189, 189, 189},
	}
}

// themeSolarized implements the theme solarized operation.
func themeSolarized() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{38, 139, 210},
		Emphasis:        RgbColor{108, 113, 196},
		Strong:          RgbColor{181, 137, 0},
		InlineCode:      RgbColor{133, 153, 0},
		Link:            RgbColor{38, 139, 210},
		Quote:           RgbColor{88, 110, 117},
		TableBorder:     RgbColor{7, 54, 66},
		CodeBlockBorder: RgbColor{7, 54, 66},
		SpinnerActive:   RgbColor{38, 139, 210},
		SpinnerDone:     RgbColor{133, 153, 0},
		SpinnerFailed:   RgbColor{220, 50, 47},
		Error:           RgbColor{220, 50, 47},
		Success:         RgbColor{133, 153, 0},
		Warning:         RgbColor{181, 137, 0},
		Info:            RgbColor{38, 139, 210},
		TextPrimary:     RgbColor{131, 148, 150},
		TextSecondary:   RgbColor{88, 110, 117},
		Border:          RgbColor{7, 54, 66},
	}
}

// themeCatppuccinMocha implements the theme catppuccin mocha operation.
func themeCatppuccinMocha() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{137, 180, 250},
		Emphasis:        RgbColor{203, 166, 247},
		Strong:          RgbColor{249, 226, 175},
		InlineCode:      RgbColor{166, 227, 161},
		Link:            RgbColor{137, 180, 250},
		Quote:           RgbColor{88, 91, 112},
		TableBorder:     RgbColor{69, 71, 90},
		CodeBlockBorder: RgbColor{69, 71, 90},
		SpinnerActive:   RgbColor{137, 180, 250},
		SpinnerDone:     RgbColor{166, 227, 161},
		SpinnerFailed:   RgbColor{243, 139, 168},
		Error:           RgbColor{243, 139, 168},
		Success:         RgbColor{166, 227, 161},
		Warning:         RgbColor{249, 226, 175},
		Info:            RgbColor{137, 180, 250},
		TextPrimary:     RgbColor{205, 214, 244},
		TextSecondary:   RgbColor{147, 153, 178},
		Border:          RgbColor{69, 71, 90},
	}
}

// themeNord implements the theme nord operation.
func themeNord() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{136, 192, 208},
		Emphasis:        RgbColor{180, 142, 173},
		Strong:          RgbColor{235, 203, 139},
		InlineCode:      RgbColor{163, 190, 140},
		Link:            RgbColor{136, 192, 208},
		Quote:           RgbColor{76, 86, 106},
		TableBorder:     RgbColor{67, 76, 94},
		CodeBlockBorder: RgbColor{67, 76, 94},
		SpinnerActive:   RgbColor{136, 192, 208},
		SpinnerDone:     RgbColor{163, 190, 140},
		SpinnerFailed:   RgbColor{191, 97, 106},
		Error:           RgbColor{191, 97, 106},
		Success:         RgbColor{163, 190, 140},
		Warning:         RgbColor{235, 203, 139},
		Info:            RgbColor{136, 192, 208},
		TextPrimary:     RgbColor{236, 239, 244},
		TextSecondary:   RgbColor{76, 86, 106},
		Border:          RgbColor{67, 76, 94},
	}
}

// themeDracula implements the theme dracula operation.
func themeDracula() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{139, 233, 253},
		Emphasis:        RgbColor{189, 147, 249},
		Strong:          RgbColor{241, 250, 140},
		InlineCode:      RgbColor{80, 250, 123},
		Link:            RgbColor{139, 233, 253},
		Quote:           RgbColor{98, 114, 164},
		TableBorder:     RgbColor{68, 71, 90},
		CodeBlockBorder: RgbColor{68, 71, 90},
		SpinnerActive:   RgbColor{139, 233, 253},
		SpinnerDone:     RgbColor{80, 250, 123},
		SpinnerFailed:   RgbColor{255, 85, 85},
		Error:           RgbColor{255, 85, 85},
		Success:         RgbColor{80, 250, 123},
		Warning:         RgbColor{241, 250, 140},
		Info:            RgbColor{139, 233, 253},
		TextPrimary:     RgbColor{248, 248, 242},
		TextSecondary:   RgbColor{98, 114, 164},
		Border:          RgbColor{68, 71, 90},
	}
}

// themeMonokai implements the theme monokai operation.
func themeMonokai() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{102, 217, 239},
		Emphasis:        RgbColor{249, 38, 114},
		Strong:          RgbColor{253, 151, 31},
		InlineCode:      RgbColor{166, 226, 46},
		Link:            RgbColor{102, 217, 239},
		Quote:           RgbColor{117, 113, 94},
		TableBorder:     RgbColor{75, 75, 75},
		CodeBlockBorder: RgbColor{75, 75, 75},
		SpinnerActive:   RgbColor{102, 217, 239},
		SpinnerDone:     RgbColor{166, 226, 46},
		SpinnerFailed:   RgbColor{249, 38, 114},
		Error:           RgbColor{249, 38, 114},
		Success:         RgbColor{166, 226, 46},
		Warning:         RgbColor{253, 151, 31},
		Info:            RgbColor{102, 217, 239},
		TextPrimary:     RgbColor{248, 248, 242},
		TextSecondary:   RgbColor{117, 113, 94},
		Border:          RgbColor{75, 75, 75},
	}
}

// themeDeuteranopia implements the theme deuteranopia operation.
func themeDeuteranopia() ColorTheme {
	return ColorTheme{
		Heading:         RgbColor{0, 150, 200},
		Emphasis:        RgbColor{180, 140, 255},
		Strong:          RgbColor{255, 180, 0},
		InlineCode:      RgbColor{0, 150, 200},
		Link:            RgbColor{0, 150, 200},
		Quote:           RgbColor{120, 120, 120},
		TableBorder:     RgbColor{100, 100, 100},
		CodeBlockBorder: RgbColor{100, 100, 100},
		SpinnerActive:   RgbColor{0, 150, 200},
		SpinnerDone:     RgbColor{0, 150, 200},
		SpinnerFailed:   RgbColor{255, 140, 0},
		Error:           RgbColor{255, 140, 0},
		Success:         RgbColor{0, 150, 200},
		Warning:         RgbColor{255, 180, 0},
		Info:            RgbColor{0, 200, 255},
		TextPrimary:     RgbColor{220, 220, 220},
		TextSecondary:   RgbColor{120, 120, 120},
		Border:          RgbColor{100, 100, 100},
	}
}

// ── ThemeRegistry ─────────────────────────────────────────────────────────────

// ThemeRegistry provides theme lookup and listing.
type ThemeRegistry struct{}

// Get returns the color theme for the given name.
func (ThemeRegistry) Get(name string) ColorTheme {
	return ForTheme(name)
}

// ThemeNames lists all built-in theme names.
func (ThemeRegistry) ThemeNames() []string {
	return BuiltInThemes
}

// IsBuiltin checks if a theme name is a built-in.
func (ThemeRegistry) IsBuiltin(name string) bool {
	for _, n := range BuiltInThemes {
		if n == name {
			return true
		}
	}
	return false
}

// Preview renders a theme preview showing color swatches.
func (ThemeRegistry) Preview(name string) string {
	theme := ForTheme(name)
	swatch := func(c RgbColor) string {
		return fmt.Sprintf("\x1b[38;2;%d;%d;%dm██\x1b[0m", c.R, c.G, c.B)
	}
	return fmt.Sprintf(
		"Theme: %s\n Heading  %s  Emphasis %s  Strong %s\n Code     %s  Link     %s  Quote  %s\n Error    %s  Success  %s  Warning %s\n Info     %s  Border   %s  Text    %s",
		name,
		swatch(theme.Heading),
		swatch(theme.Emphasis),
		swatch(theme.Strong),
		swatch(theme.InlineCode),
		swatch(theme.Link),
		swatch(theme.Quote),
		swatch(theme.Error),
		swatch(theme.Success),
		swatch(theme.Warning),
		swatch(theme.Info),
		swatch(theme.Border),
		swatch(theme.TextPrimary),
	)
}

// ── ANSI helpers ──────────────────────────────────────────────────────────────

// Fg converts an RgbColor to an ANSI true-color escape sequence for foreground.
func Fg(c RgbColor) string {
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B)
}

// Reset resets all ANSI color codes.
const Reset = "\x1b[0m"

// Color wraps text in the given ANSI color code.
func Color(text, color string) string {
	if color == "" || !supportsColor() {
		return text
	}
	return fmt.Sprintf("%s%s%s", color, text, Reset)
}

// supportsColor checks if the terminal supports ANSI colors.
func supportsColor() bool {
	return true
}
