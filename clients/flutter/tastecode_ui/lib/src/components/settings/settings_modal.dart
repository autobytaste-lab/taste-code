// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

const _settingsDialogPalette = TasteCodePalette(
  brightness: Brightness.dark,
  blue: Color(0xff9aa0aa),
  appBackground: Color(0xff0f1013),
  surface: Color(0xff15161a),
  conversationBackground: Color(0xff101114),
  sidebarBackground: Color(0xff0d0e11),
  userPromptBackground: Color(0xff202226),
  line: Color(0xff32343a),
  text: Color(0xfff1f1f3),
  conversationText: Color(0xffe1e3e7),
  muted: Color(0xff8c8f96),
  toolRunningText: Color(0xff747780),
  toolDoneText: Color(0xff747780),
  softGrey: Color(0xff202226),
  softBlue: Color(0x1a9aa0aa),
  green: Color(0xff86d985),
  red: Color(0xffff6b8a),
  yellow: Color(0xffc8ff00),
  fontFamily: '.SF Pro Text',
  strongFontWeight: FontWeight.w500,
  elevatedSurface: Color(0xff1b1c20),
  inputBackground: Color(0xff202226),
  lineSubtle: Color(0xff292b31),
);

class _SettingsDialogStyle extends StatelessWidget {
  const _SettingsDialogStyle({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final inheritedPalette = TasteCodePaletteScope.maybeOf(context);
    final palette = inheritedPalette ?? _settingsDialogPalette;
    final themedChild = Theme(
      data: tasteCodeTheme(palette),
      child: child,
    );
    if (inheritedPalette != null) {
      return themedChild;
    }
    return TasteCodePaletteScope(
      palette: palette,
      child: themedChild,
    );
  }
}

@visibleForTesting
Widget settingsDialogStyleForTesting({required Widget child}) {
  return _SettingsDialogStyle(child: child);
}

@visibleForTesting
Widget settingsModalScaffoldForTesting({
  required String title,
  required List<Widget> actions,
  required Widget child,
  String? subtitle,
  IconData icon = Icons.settings_outlined,
}) {
  return _SettingsModalScaffold(
    title: title,
    subtitle: subtitle,
    icon: icon,
    actions: actions,
    child: child,
  );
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
          borderRadius: BorderRadius.circular(12),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: palette.appBackground,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(
                color: palette.lineSubtle.withValues(alpha: 0.82),
                width: 0.5,
              ),
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.58),
                  blurRadius: 42,
                  offset: const Offset(0, 24),
                ),
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.24),
                  blurRadius: 8,
                  offset: const Offset(0, 2),
                ),
              ],
            ),
            child: Material(
              color: Colors.transparent,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  DecoratedBox(
                    decoration: BoxDecoration(
                      color: palette.elevatedSurface,
                      border: Border(
                        bottom: BorderSide(
                          color: palette.lineSubtle.withValues(alpha: 0.75),
                          width: 0.5,
                        ),
                      ),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 13, 12, 12),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Container(
                            width: 30,
                            height: 30,
                            decoration: BoxDecoration(
                              color: palette.inputBackground,
                              borderRadius: BorderRadius.circular(7),
                              border: Border.all(
                                color:
                                    palette.lineSubtle.withValues(alpha: 0.9),
                                width: 0.5,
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
                  ),
                  Flexible(
                    child: SingleChildScrollView(
                      padding: const EdgeInsets.fromLTRB(18, 16, 18, 14),
                      child: child,
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.fromLTRB(18, 10, 18, 14),
                    decoration: BoxDecoration(
                      color: palette.elevatedSurface,
                      border: Border(
                        top: BorderSide(
                          color: palette.lineSubtle.withValues(alpha: 0.75),
                          width: 0.5,
                        ),
                      ),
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
