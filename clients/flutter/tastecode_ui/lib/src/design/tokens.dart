import 'package:flutter/material.dart';
import 'package:xterm/xterm.dart';

const tcBlue = Color(0xff7dd3fc);
const tcAppBackground = Color(0xff080a0f);
const tcSurface = Color(0xff090b10);
const tcConversationBackground = Color(0xff000000);
const tcSidebarBackground = Color(0xff05070b);
const tcLine = Color(0xff3b4352);
const tcText = Color(0xfff2f4f8);
const tcConversationText = Color(0xffd6dce7);
const tcAppFontWeight = FontWeight.w300;
const tcAppStrongFontWeight = FontWeight.w400;
const tcConversationFontWeight = tcAppFontWeight;
const tcMuted = Color(0xffa8b0c0);
const tcToolRunningText = Color(0xff6f7787);
const tcToolDoneText = Color(0xff6f7787);
const tcSoftGrey = Color(0xff242b3a);
const tcSoftBlue = Color(0x187dd3fc);
const tcGreen = Color(0xff83d982);
const tcRed = Color(0xffff6b8a);
const tcYellow = Color(0xfff0d35a);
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
