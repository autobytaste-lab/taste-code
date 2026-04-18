//! Named color theme system (Phase 5).
//!
//! Replaces the hardcoded `ColorTheme` default with a registry of named presets
//! loaded from config key `"theme"`.
//!
//! Themes: dark (default), light, solarized, catppuccin-mocha, nord, dracula,
//! monokai, deuteranopia (color-blind friendly).

/// Named theme presets shipped with the CLI.
pub const BUILT_IN_THEMES: &[&str] = &[
    "dark",
    "light",
    "solarized",
    "catppuccin-mocha",
    "nord",
    "dracula",
    "monokai",
    "deuteranopia",
];

/// Default theme name when config has no `theme` key.
pub const DEFAULT_THEME: &str = "dark";

/// ANSI color pair for foreground rendering.
#[derive(Debug, Clone, Copy)]
pub struct RgbColor(pub u8, pub u8, pub u8);

/// Full color palette used by the terminal renderer.
#[derive(Debug, Clone)]
pub struct ColorTheme {
    pub heading: RgbColor,
    pub emphasis: RgbColor,
    pub strong: RgbColor,
    pub inline_code: RgbColor,
    pub link: RgbColor,
    pub quote: RgbColor,
    pub table_border: RgbColor,
    pub code_block_border: RgbColor,
    pub spinner_active: RgbColor,
    pub spinner_done: RgbColor,
    pub spinner_failed: RgbColor,
    /// Semantic: error messages
    pub error: RgbColor,
    /// Semantic: success indicators
    pub success: RgbColor,
    /// Semantic: warning/caution
    pub warning: RgbColor,
    /// Semantic: info messages
    pub info: RgbColor,
    /// Primary text on dark bg
    pub text_primary: RgbColor,
    /// Dimmed/secondary text
    pub text_secondary: RgbColor,
    /// Border lines
    pub border: RgbColor,
}

impl Default for ColorTheme {
    fn default() -> Self {
        Self::for_theme(DEFAULT_THEME)
    }
}

impl ColorTheme {
    /// Look up a theme by name. Unknown names fall back to dark.
    #[must_use]
    pub fn for_theme(name: &str) -> Self {
        match name {
            "light" => Self::light(),
            "solarized" => Self::solarized(),
            "catppuccin-mocha" => Self::catppuccin_mocha(),
            "nord" => Self::nord(),
            "dracula" => Self::dracula(),
            "monokai" => Self::monokai(),
            "deuteranopia" => Self::deuteranopia(),
            _ => Self::dark(),
        }
    }

    /// Return the theme name if this theme matches a built-in.
    #[must_use]
    pub fn name(&self) -> &'static str {
        // Check each built-in; return first match
        for &name in BUILT_IN_THEMES {
            if *self == Self::for_theme(name) {
                return name;
            }
        }
        "custom"
    }

    // ── Theme definitions ──────────────────────────────────────────────

    fn dark() -> Self {
        Self {
            heading: RgbColor(100, 181, 246),
            emphasis: RgbColor(206, 147, 216),
            strong: RgbColor(255, 213, 79),
            inline_code: RgbColor(129, 199, 132),
            link: RgbColor(100, 181, 246),
            quote: RgbColor(97, 97, 97),
            table_border: RgbColor(0, 131, 143),
            code_block_border: RgbColor(66, 66, 66),
            spinner_active: RgbColor(100, 181, 246),
            spinner_done: RgbColor(129, 199, 132),
            spinner_failed: RgbColor(239, 83, 80),
            error: RgbColor(239, 83, 80),
            success: RgbColor(129, 199, 132),
            warning: RgbColor(255, 171, 64),
            info: RgbColor(100, 181, 246),
            text_primary: RgbColor(229, 229, 229),
            text_secondary: RgbColor(158, 158, 158),
            border: RgbColor(66, 66, 66),
        }
    }

    fn light() -> Self {
        Self {
            heading: RgbColor(13, 71, 161),
            emphasis: RgbColor(123, 31, 162),
            strong: RgbColor(245, 124, 0),
            inline_code: RgbColor(27, 94, 32),
            link: RgbColor(13, 71, 161),
            quote: RgbColor(158, 158, 158),
            table_border: RgbColor(0, 105, 92),
            code_block_border: RgbColor(189, 189, 189),
            spinner_active: RgbColor(13, 71, 161),
            spinner_done: RgbColor(27, 94, 32),
            spinner_failed: RgbColor(211, 47, 47),
            error: RgbColor(211, 47, 47),
            success: RgbColor(27, 94, 32),
            warning: RgbColor(230, 124, 13),
            info: RgbColor(13, 71, 161),
            text_primary: RgbColor(33, 33, 33),
            text_secondary: RgbColor(97, 97, 97),
            border: RgbColor(189, 189, 189),
        }
    }

    fn solarized() -> Self {
        Self {
            heading: RgbColor(38, 139, 210),    // blue
            emphasis: RgbColor(108, 113, 196),  // violet
            strong: RgbColor(181, 137, 0),      // yellow
            inline_code: RgbColor(133, 153, 0), // green
            link: RgbColor(38, 139, 210),
            quote: RgbColor(88, 110, 117),     // base01
            table_border: RgbColor(7, 54, 66), // base02
            code_block_border: RgbColor(7, 54, 66),
            spinner_active: RgbColor(38, 139, 210),
            spinner_done: RgbColor(133, 153, 0),
            spinner_failed: RgbColor(220, 50, 47),
            error: RgbColor(220, 50, 47),           // red
            success: RgbColor(133, 153, 0),         // green
            warning: RgbColor(181, 137, 0),         // yellow
            info: RgbColor(38, 139, 210),           // blue
            text_primary: RgbColor(131, 148, 150),  // base0
            text_secondary: RgbColor(88, 110, 117), // base01
            border: RgbColor(7, 54, 66),            // base02
        }
    }

    fn catppuccin_mocha() -> Self {
        Self {
            heading: RgbColor(137, 180, 250),     // blue
            emphasis: RgbColor(203, 166, 247),    // mauve
            strong: RgbColor(249, 226, 175),      // yellow
            inline_code: RgbColor(166, 227, 161), // green
            link: RgbColor(137, 180, 250),
            quote: RgbColor(88, 91, 112),       // surface0
            table_border: RgbColor(69, 71, 90), // mantle
            code_block_border: RgbColor(69, 71, 90),
            spinner_active: RgbColor(137, 180, 250),
            spinner_done: RgbColor(166, 227, 161),
            spinner_failed: RgbColor(243, 139, 168), // red
            error: RgbColor(243, 139, 168),
            success: RgbColor(166, 227, 161),
            warning: RgbColor(249, 226, 175),
            info: RgbColor(137, 180, 250),
            text_primary: RgbColor(205, 214, 244),   // text
            text_secondary: RgbColor(147, 153, 178), // subtext0
            border: RgbColor(69, 71, 90),
        }
    }

    fn nord() -> Self {
        Self {
            heading: RgbColor(136, 192, 208),     // frost blue
            emphasis: RgbColor(180, 142, 173),    // aurora purple
            strong: RgbColor(235, 203, 139),      // aurora yellow
            inline_code: RgbColor(163, 190, 140), // aurora green
            link: RgbColor(136, 192, 208),
            quote: RgbColor(76, 86, 106), // polar darker
            table_border: RgbColor(67, 76, 94),
            code_block_border: RgbColor(67, 76, 94),
            spinner_active: RgbColor(136, 192, 208),
            spinner_done: RgbColor(163, 190, 140),
            spinner_failed: RgbColor(191, 97, 106),
            error: RgbColor(191, 97, 106),
            success: RgbColor(163, 190, 140),
            warning: RgbColor(235, 203, 139),
            info: RgbColor(136, 192, 208),
            text_primary: RgbColor(236, 239, 244),
            text_secondary: RgbColor(76, 86, 106),
            border: RgbColor(67, 76, 94),
        }
    }

    fn dracula() -> Self {
        Self {
            heading: RgbColor(139, 233, 253),    // cyan
            emphasis: RgbColor(189, 147, 249),   // purple
            strong: RgbColor(241, 250, 140),     // yellow
            inline_code: RgbColor(80, 250, 123), // green
            link: RgbColor(139, 233, 253),
            quote: RgbColor(98, 114, 164), // comment
            table_border: RgbColor(68, 71, 90),
            code_block_border: RgbColor(68, 71, 90),
            spinner_active: RgbColor(139, 233, 253),
            spinner_done: RgbColor(80, 250, 123),
            spinner_failed: RgbColor(255, 85, 85),
            error: RgbColor(255, 85, 85),
            success: RgbColor(80, 250, 123),
            warning: RgbColor(241, 250, 140),
            info: RgbColor(139, 233, 253),
            text_primary: RgbColor(248, 248, 242),
            text_secondary: RgbColor(98, 114, 164),
            border: RgbColor(68, 71, 90),
        }
    }

    fn monokai() -> Self {
        Self {
            heading: RgbColor(102, 217, 239),    // cyan
            emphasis: RgbColor(249, 38, 114),    // magenta
            strong: RgbColor(253, 151, 31),      // orange
            inline_code: RgbColor(166, 226, 46), // green
            link: RgbColor(102, 217, 239),
            quote: RgbColor(117, 113, 94),
            table_border: RgbColor(75, 75, 75),
            code_block_border: RgbColor(75, 75, 75),
            spinner_active: RgbColor(102, 217, 239),
            spinner_done: RgbColor(166, 226, 46),
            spinner_failed: RgbColor(249, 38, 114),
            error: RgbColor(249, 38, 114),
            success: RgbColor(166, 226, 46),
            warning: RgbColor(253, 151, 31),
            info: RgbColor(102, 217, 239),
            text_primary: RgbColor(248, 248, 242),
            text_secondary: RgbColor(117, 113, 94),
            border: RgbColor(75, 75, 75),
        }
    }

    fn deuteranopia() -> Self {
        Self {
            heading: RgbColor(0, 150, 200),     // blue
            emphasis: RgbColor(180, 140, 255),  // purple
            strong: RgbColor(255, 180, 0),      // gold
            inline_code: RgbColor(0, 150, 200), // blue (not green)
            link: RgbColor(0, 150, 200),
            quote: RgbColor(120, 120, 120),
            table_border: RgbColor(100, 100, 100),
            code_block_border: RgbColor(100, 100, 100),
            spinner_active: RgbColor(0, 150, 200),
            spinner_done: RgbColor(0, 150, 200), // blue (not green)
            spinner_failed: RgbColor(255, 140, 0), // orange (not red)
            error: RgbColor(255, 140, 0),        // orange (not red)
            success: RgbColor(0, 150, 200),      // blue (not green)
            warning: RgbColor(255, 180, 0),      // gold
            info: RgbColor(0, 200, 255),
            text_primary: RgbColor(220, 220, 220),
            text_secondary: RgbColor(120, 120, 120),
            border: RgbColor(100, 100, 100),
        }
    }
}

impl PartialEq for ColorTheme {
    fn eq(&self, other: &Self) -> bool {
        self.heading == other.heading
            && self.emphasis == other.emphasis
            && self.strong == other.strong
            && self.inline_code == other.inline_code
            && self.error == other.error
            && self.success == other.success
    }
}
impl Eq for ColorTheme {}

impl PartialEq for RgbColor {
    fn eq(&self, other: &Self) -> bool {
        self.0 == other.0 && self.1 == other.1 && self.2 == other.2
    }
}
impl Eq for RgbColor {}

/// Registry for theme lookup and listing.
pub struct ThemeRegistry;

impl ThemeRegistry {
    /// Get the color theme for the given name.
    #[must_use]
    pub fn get(name: &str) -> ColorTheme {
        ColorTheme::for_theme(name)
    }

    /// List all built-in theme names.
    #[must_use]
    pub fn theme_names() -> &'static [&'static str] {
        BUILT_IN_THEMES
    }

    /// Check if a theme name is a built-in.
    #[must_use]
    pub fn is_builtin(name: &str) -> bool {
        BUILT_IN_THEMES.contains(&name)
    }

    /// Render a theme preview showing color swatches for the given theme.
    #[must_use]
    pub fn preview(name: &str) -> String {
        let theme = Self::get(name);
        let swatch =
            |c: RgbColor| -> String { format!("\x1b[38;2;{};{};{}m██\x1b[0m", c.0, c.1, c.2) };
        format!(
            "Theme: {name}\n\
             Heading  {}  Emphasis {}  Strong {}\n\
             Code     {}  Link     {}  Quote  {}\n\
             Error    {}  Success  {}  Warning {}\n\
             Info     {}  Border   {}  Text    {}",
            swatch(theme.heading),
            swatch(theme.emphasis),
            swatch(theme.strong),
            swatch(theme.inline_code),
            swatch(theme.link),
            swatch(theme.quote),
            swatch(theme.error),
            swatch(theme.success),
            swatch(theme.warning),
            swatch(theme.info),
            swatch(theme.border),
            swatch(theme.text_primary),
        )
    }
}

/// Convert [`RgbColor`] to an ANSI true-color escape sequence for foreground.
#[must_use]
pub fn fg(c: RgbColor) -> String {
    format!("\x1b[38;2;{};{};{}m", c.0, c.1, c.2)
}

/// Reset ANSI color.
pub const RESET: &str = "\x1b[0m";

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn all_builtins_load() {
        for &name in BUILT_IN_THEMES {
            let theme = ColorTheme::for_theme(name);
            assert_eq!(theme.name(), name, "theme {name} should self-identify");
        }
    }

    #[test]
    fn unknown_falls_back_to_dark() {
        let theme = ColorTheme::for_theme("nonexistent");
        assert_eq!(theme.name(), "dark");
    }

    #[test]
    fn default_is_dark() {
        assert_eq!(DEFAULT_THEME, "dark");
        let default = ColorTheme::default();
        let dark = ColorTheme::for_theme("dark");
        assert_eq!(default, dark);
    }

    #[test]
    fn registry_lists_all_themes() {
        let names = ThemeRegistry::theme_names();
        assert!(names.contains(&"dark"));
        assert!(names.contains(&"light"));
        assert!(names.contains(&"solarized"));
        assert!(names.contains(&"catppuccin-mocha"));
        assert!(names.contains(&"deuteranopia"));
    }

    #[test]
    fn registry_is_builtin() {
        assert!(ThemeRegistry::is_builtin("dark"));
        assert!(!ThemeRegistry::is_builtin("custom_theme"));
    }

    #[test]
    fn preview_contains_theme_name() {
        let p = ThemeRegistry::preview("dracula");
        assert!(p.contains("dracula"));
    }

    #[test]
    fn fg_produces_ansi_escape() {
        let s = fg(RgbColor(255, 0, 0));
        assert!(s.starts_with("\x1b[38;2;"));
        assert!(s.contains("255"));
    }

    #[test]
    fn deuteranopia_uses_no_green() {
        let theme = ColorTheme::for_theme("deuteranopia");
        // Success should be blue (0,150,200), not green
        assert_eq!(theme.success, RgbColor(0, 150, 200));
        // Error should be orange (255,140,0), not red
        assert_eq!(theme.error, RgbColor(255, 140, 0));
    }

    #[test]
    fn solarized_uses_solarized_palette() {
        let theme = ColorTheme::for_theme("solarized");
        // Solarized blue: #268ed2 = (38, 139, 210)
        assert_eq!(theme.heading, RgbColor(38, 139, 210));
    }

    #[test]
    fn catppuccin_mocha_uses_correct_palette() {
        let theme = ColorTheme::for_theme("catppuccin-mocha");
        // Catppuccin Mocha blue: #89b4fa = (137, 180, 250)
        assert_eq!(theme.heading, RgbColor(137, 180, 250));
    }
}
