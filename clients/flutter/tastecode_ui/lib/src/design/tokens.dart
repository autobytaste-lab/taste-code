part of '../../main.dart';

const _blue = Color(0xff7dd3fc);
const _appBackground = Color(0xff080a0f);
const _surface = Color(0xff090b10);
const _conversationBackground = Color(0xff000000);
const _sidebarBackground = Color(0xff05070b);
const _line = Color(0xff3b4352);
const _text = Color(0xfff2f4f8);
const _conversationText = Color(0xffd6dce7);
const _appFontWeight = FontWeight.w300;
const _appStrongFontWeight = FontWeight.w400;
const _conversationFontWeight = _appFontWeight;
const _muted = Color(0xffa8b0c0);
const _toolRunningText = Color(0xff6f7787);
const _toolDoneText = Color(0xff6f7787);
const _softGrey = Color(0xff242b3a);
const _softBlue = Color(0x187dd3fc);
const _green = Color(0xff83d982);
const _red = Color(0xffff6b8a);
const _yellow = Color(0xfff0d35a);
const _terminalBackground = Color(0xff0b0e14);
const _terminalText = Color(0xffd9e2f2);
const _terminalPaneBackground = Color(0xf2080b10);
const _terminalAccent = Color(0xff78e4c4);
const _assistantBodyFontSize = 14.0;
const _toolCallFontSize = _assistantBodyFontSize;
const _mobileToolCallFontSize = _assistantBodyFontSize;
const _mobileToolCallDetailFontSize = _assistantBodyFontSize;
const _minLeftSidebarWidth = 220.0;
const _defaultLeftSidebarWidth = 292.0;
const _maxLeftSidebarWidth = 520.0;
const _minRightPanelWidth = 360.0;
const _defaultRightPanelWidth = 560.0;
const _maxRightPanelWidth = 820.0;
const _minTerminalPanelHeight = 240.0;
const _defaultTerminalPanelHeight = 360.0;
const _minTerminalPanelWidth = 420.0;
const _defaultTerminalPanelWidth = double.infinity;
const _reviewDiffFontSize = 12.0;
const _reviewDiffLineHeight = 1.32;
const _permissionModeReadOnly = 'read-only';
const _permissionModeWorkspaceWrite = 'workspace-write';
const _permissionModeDangerFullAccess = 'danger-full-access';
const _mobileBreakpoint = 700.0;
const _tabletBreakpoint = 900.0;
const _desktopReviewBreakpoint = 1180.0;

const _tasteCodeTerminalTheme = TerminalTheme(
  cursor: _terminalAccent,
  selection: Color(0x6678e4c4),
  foreground: _terminalText,
  background: _terminalPaneBackground,
  black: Color(0xff000000),
  red: Color(0xffff6b8a),
  green: _terminalAccent,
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
