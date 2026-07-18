// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/material.dart';
import 'package:xterm/xterm.dart';

// ──────────────────────────────────────────────────────────────────────────────
// Mac Artisan Palette — macOS Dark Aesthetic
// • Deep, immersive backgrounds (no pure black)
// • Subtle blue/gray undertones adapted from system colors
// • Vibrant, accessible accent colors
// • SF Pro typography with refined weights
// ──────────────────────────────────────────────────────────────────────────────

// Primary accent — vibrant blue that echoes macOS UI blue
const tcChatAccentBlue = Color(0xff10a7fb);
const tcChatAccentBlueDark = Color(0xff0070b8);
const tcBlue = Color(0xff7dd3fc);

// macOS-inspired dark backgrounds — deep charcoal with blue undertones, never #000000
const tcMacDarkBase = Color(0xff1c1e26);        // macOS "underPageBackgroundColor" equivalent
const tcMacDarkSurface = Color(0xff22242c);      // elevated surface
const tcMacDarkElevated = Color(0xff2a2d36);     // popover/dialog surface
const tcMacDarkSidebar = Color(0xff1a1c23);      // sidebar/nav background
const tcMacDarkConversation = Color(0xff000000); // chat area base

// Legacy app colors (kept for compatibility, but now non-black)
const tcAppBackground = Color(0xff1c1e26);
const tcSurface = Color(0xff22242c);
const tcConversationBackground = Color(0xff000000);
const tcSidebarBackground = Color(0xff1a1c23);

// Input & form backgrounds
const tcUserPromptBackground = Color(0xff2a2d36);
const tcMacDarkInputBackground = Color(0xff252830);

// Lines, borders, dividers — subtle and refined
const tcLine = Color(0xff383c48);
const tcLineSubtle = Color(0xff2e323e);

// Typography colors — crisp, legible against dark
const tcText = Color(0xffe8eaf0);
const tcConversationText = Color(0xffd6dce7);
const tcAppFontWeight = FontWeight.w300;
const tcAppStrongFontWeight = FontWeight.w400;
const tcConversationFontWeight = tcAppFontWeight;
const tcMuted = Color(0xff9ba1b0);
const tcToolRunningText = Color(0xff6f7787);
const tcToolDoneText = Color(0xff6f7787);

// Semantic cards & soft backgrounds
const tcSoftGrey = Color(0xff2a2d36);
const tcSoftBlue = Color(0x187dd3fc);

// Semantic status colors — vibrant but accessible
const tcGreen = Color(0xff83d982);
const tcRed = Color(0xffff6b8a);
const tcYellow = Color(0xfff0d35a);

// Codex-inspired light theme: quiet off-white chrome, white work surfaces,
// crisp near-black text, and restrained semantic accents.
const tcLightBlue = Color(0xff2563eb);
const tcLightAppBackground = Color(0xfff7f7f4);
const tcLightSurface = Color(0xffffffff);
const tcLightConversationBackground = Color(0xfffcfcfa);
const tcLightSidebarBackground = Color(0xfff3f3f0);
const tcLightUserPromptBackground = Color(0xffececea);
const tcLightLine = Color(0xffdeded9);
const tcLightText = Color(0xff0d0d0d);
const tcLightConversationText = Color(0xff0d0d0d);
const tcLightMuted = Color(0xff5f6368);
const tcLightToolText = Color(0xff8a8f98);
const tcLightSoftGrey = Color(0xfff1f1ee);
const tcLightSoftBlue = Color(0xffeef4ff);
const tcLightGreen = Color(0xff10a37f);
const tcLightRed = Color(0xffd93025);
const tcLightYellow = Color(0xffb7791f);

@immutable
class TasteCodePalette {
  const TasteCodePalette({
    required this.brightness,
    required this.blue,
    required this.appBackground,
    required this.surface,
    required this.conversationBackground,
    required this.sidebarBackground,
    required this.userPromptBackground,
    required this.line,
    required this.text,
    required this.conversationText,
    required this.muted,
    required this.toolRunningText,
    required this.toolDoneText,
    required this.softGrey,
    required this.softBlue,
    required this.green,
    required this.red,
    required this.yellow,
    required this.fontFamily,
    required this.strongFontWeight,
    required this.elevatedSurface,
    required this.inputBackground,
    required this.lineSubtle,
  });

  final Brightness brightness;
  final Color blue;
  final Color appBackground;
  final Color surface;
  final Color conversationBackground;
  final Color sidebarBackground;
  final Color userPromptBackground;
  final Color line;
  final Color text;
  final Color conversationText;
  final Color muted;
  final Color toolRunningText;
  final Color toolDoneText;
  final Color softGrey;
  final Color softBlue;
  final Color green;
  final Color red;
  final Color yellow;
  final String fontFamily;
  final FontWeight strongFontWeight;
  final Color elevatedSurface;
  final Color inputBackground;
  final Color lineSubtle;

  bool get darkPanels => brightness == Brightness.dark;
}

const tasteCodeLightPalette = TasteCodePalette(
  brightness: Brightness.light,
  blue: tcLightBlue,
  appBackground: tcLightAppBackground,
  surface: tcLightSurface,
  conversationBackground: tcLightConversationBackground,
  sidebarBackground: tcLightSidebarBackground,
  userPromptBackground: tcLightUserPromptBackground,
  line: tcLightLine,
  text: tcLightText,
  conversationText: tcLightConversationText,
  muted: tcLightMuted,
  toolRunningText: tcLightToolText,
  toolDoneText: tcLightToolText,
  softGrey: tcLightSoftGrey,
  softBlue: tcLightSoftBlue,
  green: tcLightGreen,
  red: tcLightRed,
  yellow: tcLightYellow,
  fontFamily: '.SF Pro Text',
  strongFontWeight: FontWeight.w500,
  elevatedSurface: Color(0xffffffff),
  inputBackground: Color(0xffececea),
  lineSubtle: Color(0xffdeded9),
);

/// Mac Artisan dark palette — macOS HIG compliant dark mode.
const tasteCodeDarkPanelsPalette = TasteCodePalette(
  brightness: Brightness.dark,
  blue: Color(0xff7dd3fc),
  appBackground: tcMacDarkBase,
  surface: tcMacDarkSurface,
  conversationBackground: tcMacDarkConversation,
  sidebarBackground: tcMacDarkSidebar,
  userPromptBackground: tcUserPromptBackground,
  line: tcLine,
  text: tcText,
  conversationText: tcConversationText,
  muted: tcMuted,
  toolRunningText: tcToolRunningText,
  toolDoneText: tcToolDoneText,
  softGrey: tcSoftGrey,
  softBlue: tcSoftBlue,
  green: tcGreen,
  red: tcRed,
  yellow: tcYellow,
  fontFamily: '.SF Pro Text',
  strongFontWeight: FontWeight.w400,
  elevatedSurface: tcMacDarkElevated,
  inputBackground: tcMacDarkInputBackground,
  lineSubtle: tcLineSubtle,
);

class TasteCodeLegacyTokenTheme
    extends ThemeExtension<TasteCodeLegacyTokenTheme> {
  const TasteCodeLegacyTokenTheme({required this.palette});

  final TasteCodePalette palette;

  @override
  TasteCodeLegacyTokenTheme copyWith({TasteCodePalette? palette}) =>
      TasteCodeLegacyTokenTheme(palette: palette ?? this.palette);

  @override
  TasteCodeLegacyTokenTheme lerp(
    covariant TasteCodeLegacyTokenTheme? other,
    double t,
  ) {
    if (other == null) {
      return this;
    }
    return t < 0.5 ? this : other;
  }
}

class TasteCodePaletteScope extends InheritedWidget {
  const TasteCodePaletteScope({
    super.key,
    required this.palette,
    required super.child,
  });

  final TasteCodePalette palette;

  static TasteCodePalette? maybeOf(BuildContext context) {
    final scope =
        context.dependOnInheritedWidgetOfExactType<TasteCodePaletteScope>();
    return scope?.palette;
  }

  static TasteCodePalette of(BuildContext context) {
    return maybeOf(context) ?? tasteCodeLightPalette;
  }

  @override
  bool updateShouldNotify(TasteCodePaletteScope oldWidget) =>
      palette != oldWidget.palette;
}

extension TasteCodePaletteContext on BuildContext {
  TasteCodePalette get tcPalette => TasteCodePaletteScope.of(this);
}

extension TasteCodeAdaptiveColors on TasteCodePalette {
  Color get panel => surface;
  Color get panelSoft => softGrey;
  Color get subtleFill =>
      darkPanels ? const Color(0x0f0b0e14) : const Color(0xfff7f7f4);
  Color get elevatedPanel => darkPanels ? tcMacDarkElevated : const Color(0xffffffff);
  Color get selectedFill => darkPanels
      ? Color.alphaBlend(yellow.withValues(alpha: 0.12), softGrey)
      : const Color(0xffececea);
  Color get selectedBorder =>
      darkPanels ? yellow.withValues(alpha: 0.34) : const Color(0xffd7d7d2);
  Color get shadow => darkPanels
      ? Colors.black.withValues(alpha: 0.40)
      : Colors.black.withValues(alpha: 0.10);
  Color get inverseText => darkPanels ? tcMacDarkBase : Colors.white;
  Color get headerBrandBackground => darkPanels ? yellow : softGrey;

  Color get neutralActive => darkPanels ? text : const Color(0xff0d0d0d);
  Color get neutralSecondary => darkPanels ? muted : const Color(0xff5f6368);
  Color get neutralTertiary =>
      darkPanels ? toolDoneText : const Color(0xff8a8f98);
  Color get neutralSelectedFill => selectedFill;
  Color get neutralSelectedBorder => selectedBorder;

  Color get rightPanelTabForeground =>
      darkPanels ? muted : const Color(0xff5f6368);
  Color get rightPanelTabSelectedForeground =>
      darkPanels ? text : const Color(0xff0d0d0d);
  Color get rightPanelTabSelectedFill =>
      darkPanels ? const Color(0xff242426) : const Color(0xffececea);
}

const tcTerminalBackground = Color(0xff0b0e14);
const tcTerminalText = Color(0xffd9e2f2);
const tcTerminalPaneBackground = Color(0xf2080b10);
const tcTerminalAccent = Color(0xff78e4c4);
const tcAssistantBodyFontSize = 14.0;
const tcToolCallFontSize = tcAssistantBodyFontSize;
const tcMobileToolCallFontSize = tcAssistantBodyFontSize;
const tcMobileToolCallDetailFontSize = tcAssistantBodyFontSize;
const tcMinLeftSidebarWidth = 220.0;
const tcDefaultLeftSidebarWidth = 292.0;
const tcMaxLeftSidebarWidth = 520.0;
const tcMinRightPanelWidth = 360.0;
const tcDefaultRightPanelWidth = 560.0;
const tcMaxRightPanelWidth = 820.0;
const tcMinTerminalPanelHeight = 240.0;
const tcDefaultTerminalPanelHeight = 360.0;
const tcMinTerminalPanelWidth = 420.0;
const tcDefaultTerminalPanelWidth = double.infinity;
const tcRightPanelBaseFontSize = 12.0;
const tcRightPanelSmallFontSize = 11.0;
const tcRightPanelTinyFontSize = 10.0;
const tcRightPanelIconSize = 14.0;
const tcRightPanelControlSize = 26.0;
const tcReviewDiffFontSize = 11.0;
const tcReviewDiffLineHeight = 1.25;
const tcPermissionModeReadOnly = 'read-only';
const tcPermissionModeWorkspaceWrite = 'workspace-write';
const tcPermissionModeDangerFullAccess = 'danger-full-access';
const tcTurnEconomyModeOff = 'off';
const tcTurnEconomyModeConservative = 'conservative';
const tcTurnEconomyModeBalanced = 'balanced';
const tcTurnEconomyModeAggressive = 'aggressive';
const tcMobileBreakpoint = 700.0;
const tcTabletBreakpoint = 900.0;
const tcDesktopReviewBreakpoint = 1180.0;

const tasteCodeTerminalTheme = TerminalTheme(
  cursor: tcTerminalAccent,
  selection: Color(0x6678e4c4),
  foreground: tcTerminalText,
  background: tcTerminalPaneBackground,
  black: Color(0xff000000),
  red: Color(0xffff6b8a),
  green: tcTerminalAccent,
  yellow: Color(0xfff0d35a),
  blue: Color(0xff7dd3fc),
  magenta: Color(0xffc084fc),
  cyan: Color(0xff67e8f9),
  white: Color(0xfff2f4f8),
  brightBlack: Color(0xff6f7787),
  brightRed: Color(0xffff8fa3),
  brightGreen: Color(0xffa7f3a5),
  brightYellow: Color(0xffffe68a),
  brightBlue: Color(0xffbae6fd),
  brightMagenta: Color(0xffd8b4fe),
  brightCyan: Color(0xffa5f3fc),
  brightWhite: Color(0xffffffff),
  searchHitBackground: Color(0x99f0d35a),
  searchHitBackgroundCurrent: Color(0xcc83d982),
  searchHitForeground: Color(0xff0b0e14),
);