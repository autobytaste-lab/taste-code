// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

const _settingsDialogPalette = TasteCodePalette(
  brightness: Brightness.light,
  blue: Color(0xff2563eb),
  appBackground: Color(0xfff7f7f4),
  surface: Color(0xffffffff),
  elevatedSurface: Color(0xfffcfcfa),
  inputBackground: Color(0xffeff0f4),
  lineSubtle: Color(0xffe0e0dc),
  conversationBackground: Color(0xfffcfcfa),
  sidebarBackground: Color(0xfff3f3f0),
  userPromptBackground: Color(0xffececea),
  line: Color(0xffdeded9),
  text: Color(0xff0d0d0d),
  conversationText: Color(0xff0d0d0d),
  muted: Color(0xff5f6368),
  toolRunningText: Color(0xff8a8f98),
  toolDoneText: Color(0xff8a8f98),
  softGrey: Color(0xfff1f1ee),
  softBlue: Color(0xffeef4ff),
  green: Color(0xff10a37f),
  red: Color(0xffd93025),
  yellow: Color(0xffb7791f),
  fontFamily: '.SF Pro Text',
  strongFontWeight: FontWeight.w500,
);

class _SettingsDialogStyle extends StatelessWidget {
  const _SettingsDialogStyle({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return TasteCodePaletteScope(
      palette: _settingsDialogPalette,
      child: Theme(
        data: tasteCodeTheme(_settingsDialogPalette),
        child: child,
      ),
    );
  }
}

class _SettingsModalScaffold extends StatelessWidget {
  const _SettingsModalScaffold({
    required this.title,
    required this.actions,
    required this.child,
    this.subtitle,
    this.icon = Icons.settings_outlined,
  });

  final String title;
  final String? subtitle;
  final IconData icon;
  final List<Widget> actions;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final subtitleText = subtitle?.trim() ?? '';
    return Dialog(
      elevation: 0,
      backgroundColor: Colors.transparent,
      insetPadding: const EdgeInsets.symmetric(horizontal: 28, vertical: 28),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 460),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(10),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: palette.surface,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: palette.line),
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.16),
                  blurRadius: 34,
                  offset: const Offset(0, 18),
                ),
              ],
            ),
            child: Material(
              color: Colors.transparent,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(18, 16, 12, 12),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Container(
                          width: 30,
                          height: 30,
                          decoration: BoxDecoration(
                            color: palette.softBlue,
                            borderRadius: BorderRadius.circular(8),
                            border: Border.all(
                              color: palette.blue.withValues(alpha: 0.12),
                            ),
                          ),
                          child: Icon(icon, color: palette.blue, size: 16),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                title,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  color: palette.text,
                                  fontSize: 15,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              if (subtitleText.isNotEmpty) ...[
                                const SizedBox(height: 3),
                                Text(
                                  subtitleText,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(
                                    color: palette.muted,
                                    fontSize: 11.5,
                                    height: 1.25,
                                  ),
                                ),
                              ],
                            ],
                          ),
                        ),
                        const SizedBox(width: 8),
                        tcMiniCloseButton(context),
                      ],
                    ),
                  ),
                  Divider(height: 1, color: palette.line),
                  Flexible(
                    child: SingleChildScrollView(
                      padding: const EdgeInsets.fromLTRB(18, 16, 18, 14),
                      child: child,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.fromLTRB(18, 10, 18, 14),
                    decoration: BoxDecoration(
                      color: palette.appBackground,
                      border: Border(top: BorderSide(color: palette.line)),
                    ),
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.end,
                      children: [
                        for (var index = 0; index < actions.length; index++)
                          Padding(
                            padding: EdgeInsets.only(
                              left: index == 0 ? 0 : 8,
                            ),
                            child: actions[index],
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
