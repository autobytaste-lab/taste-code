// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

// ─────────────────────────────────────────────────────────────
// Reusable compact button styles for TasteCode UI.
//
// These are designed for dialogs, settings panels, and inline
// controls where the default Material 3 button sizing (40px
// minimum height) feels oversized or wasteful of vertical space.
//
// Quick reference:
//   tcMiniFilledButtonStyle(context)  – Primary filled action
//   tcMiniTextButtonStyle(context)    – Muted text-only action
//   tcMiniOutlinedButtonStyle(context) – Outlined secondary action
//   tcMiniIconButtonStyle(context)    – Compact 28×28 icon button
//   tcMiniCloseButton(context, onTap) – Standalone "X" close button
// ─────────────────────────────────────────────────────────────

/// Base foundation for all compact button styles.
///
/// Override [padding], [minimumSize], or [textStyle] to create
/// slightly bigger or smaller variants without repeating the
/// structural properties (shrinkWrap tap target, pill shape, etc.).
ButtonStyle tcMiniButtonBaseStyle({
  EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 8),
  Size minimumSize = const Size(0, 24),
  TextStyle textStyle = const TextStyle(
    fontSize: 11,
    fontWeight: FontWeight.w600,
  ),
}) {
  return ButtonStyle(
    minimumSize: WidgetStatePropertyAll(minimumSize),
    padding: WidgetStatePropertyAll(padding),
    textStyle: WidgetStatePropertyAll(textStyle),
    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
    visualDensity: VisualDensity.compact,
    shape: WidgetStatePropertyAll(
      RoundedRectangleBorder(borderRadius: BorderRadius.circular(999)),
    ),
  );
}

/// Compact filled button with a primary background and white text.
///
/// Suitable for primary dialog actions such as "Save", "Add", "Confirm".
ButtonStyle tcMiniFilledButtonStyle(
  BuildContext context, {
  EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 8),
  Size minimumSize = const Size(0, 24),
  TextStyle textStyle = const TextStyle(
    fontSize: 11,
    fontWeight: FontWeight.w600,
  ),
  Color? backgroundColor,
  Color? foregroundColor,
}) {
  final palette = context.tcPalette;
  return tcMiniButtonBaseStyle(
    padding: padding,
    minimumSize: minimumSize,
    textStyle: textStyle,
  ).copyWith(
    backgroundColor: WidgetStatePropertyAll(
      backgroundColor ?? (palette.darkPanels ? palette.blue : palette.text),
    ),
    foregroundColor: WidgetStatePropertyAll(foregroundColor ?? Colors.white),
  );
}

/// Compact text-only button with muted foreground.
///
/// Suitable for non-primary actions such as "Cancel", "Close",
/// or "Skip". Use [tcMiniOutlinedButtonStyle] when a visible
/// border is needed to distinguish from surrounding text.
ButtonStyle tcMiniTextButtonStyle(
  BuildContext context, {
  EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 8),
  Size minimumSize = const Size(0, 24),
  TextStyle textStyle = const TextStyle(
    fontSize: 11,
    fontWeight: FontWeight.w600,
  ),
}) {
  return tcMiniButtonBaseStyle(
    padding: padding,
    minimumSize: minimumSize,
    textStyle: textStyle,
  ).copyWith(
    foregroundColor: WidgetStatePropertyAll(context.tcPalette.muted),
    overlayColor: WidgetStatePropertyAll(
      context.tcPalette.softGrey.withValues(alpha: 0.16),
    ),
  );
}

/// Compact outlined button with border and text-colored foreground.
///
/// Suitable for secondary or neutral actions such as "Validate",
/// "Refresh", or "Preview" where a visible boundary helps scannability.
ButtonStyle tcMiniOutlinedButtonStyle(
  BuildContext context, {
  EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 8),
  Size minimumSize = const Size(0, 24),
  TextStyle textStyle = const TextStyle(
    fontSize: 11,
    fontWeight: FontWeight.w600,
  ),
}) {
  final palette = context.tcPalette;
  return tcMiniButtonBaseStyle(
    padding: padding,
    minimumSize: minimumSize,
    textStyle: textStyle,
  ).copyWith(
    foregroundColor: WidgetStatePropertyAll(palette.text),
    side: WidgetStatePropertyAll(
      BorderSide(color: palette.line.withValues(alpha: 0.78)),
    ),
    overlayColor: WidgetStatePropertyAll(
      palette.softGrey.withValues(alpha: 0.16),
    ),
  );
}

/// Compact icon button (pill-shaped 28×28).
///
/// Best used in settings panels and dialog toolbars where every
/// pixel counts. Example: "X" close button, info tooltip icon.
ButtonStyle tcMiniIconButtonStyle(BuildContext context) {
  return IconButton.styleFrom(
    foregroundColor: context.tcPalette.muted,
    disabledForegroundColor: context.tcPalette.line,
    backgroundColor: Colors.transparent,
    hoverColor: context.tcPalette.softGrey.withValues(alpha: 0.16),
    minimumSize: const Size.square(28),
    fixedSize: const Size.square(28),
    padding: EdgeInsets.zero,
    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
    visualDensity: VisualDensity.compact,
  );
}

/// Higher filled variant: 30px height with extra horizontal padding.
///
/// A middle-ground between [tcMiniFilledButtonStyle] and a
/// default Material FilledButton. Good for section-level actions
/// that need a bit more presence than mini but still compact.
ButtonStyle tcCompactFilledButtonStyle(
  BuildContext context, {
  EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 10),
  Size minimumSize = const Size(0, 30),
  TextStyle textStyle = const TextStyle(
    fontSize: 12,
    fontWeight: FontWeight.w600,
  ),
}) {
  return tcMiniFilledButtonStyle(
    context,
    padding: padding,
    minimumSize: minimumSize,
    textStyle: textStyle,
  );
}

/// Higher outlined variant: 30px height with extra horizontal padding.
///
/// Pairs with [tcCompactFilledButtonStyle] as the secondary variant
/// in section-level action rows.
ButtonStyle tcCompactOutlinedButtonStyle(
  BuildContext context, {
  EdgeInsetsGeometry padding = const EdgeInsets.symmetric(horizontal: 10),
  Size minimumSize = const Size(0, 30),
  TextStyle textStyle = const TextStyle(
    fontSize: 12,
    fontWeight: FontWeight.w600,
  ),
}) {
  return tcMiniOutlinedButtonStyle(
    context,
    padding: padding,
    minimumSize: minimumSize,
    textStyle: textStyle,
  );
}

/// Compact "X" close button widget.
///
/// Wraps [tcMiniIconButtonStyle] with a Close icon and the
/// standard close action. Pass [onTap] to override the default
/// Navigator pop behavior.
Widget tcMiniCloseButton(
  BuildContext context, {
  VoidCallback? onTap,
  String tooltip = 'Close',
}) {
  return SizedBox(
    width: 28,
    height: 28,
    child: IconButton(
      icon: const Icon(Icons.close, size: 16),
      tooltip: tooltip,
      style: tcMiniIconButtonStyle(context),
      onPressed: onTap ?? () => Navigator.of(context).pop(),
    ),
  );
}

/// Standalone close button row positioned top-right.
///
/// Embeds [tcMiniCloseButton] inside a positioned Row so it can
/// be placed in dialog title rows or header areas without extra
/// layout boilerplate.
Widget tcMiniCloseButtonRow(
  BuildContext context, {
  VoidCallback? onTap,
}) {
  return Row(
    mainAxisAlignment: MainAxisAlignment.end,
    children: [
      tcMiniCloseButton(context, onTap: onTap),
    ],
  );
}

// ─────────────────────────────────────────────────────────────
// Common button styles shared across the app.
//
// These are the primary button primitives used by dialogs,
/// settings panels, and inline controls for consistent styling.
//
// Quick reference:
//   tcCommonButton(context, label)         – Filled primary button
//   tcCommonSecondaryButton(context, label) – Text button (secondary)
//   tcCommonOutlinedButton(context, label) – Outlined secondary button
//   tcCommonButtonRow(children)            – Horizontally arranged buttons
// ─────────────────────────────────────────────────────────────

/// Primary filled button with the app's default accent color.
///
/// Ideal for the main action in a dialog or section (e.g. "Save", "Confirm",
/// "Add"). Wraps [FilledButton] with [tcMiniFilledButtonStyle].
Widget tcCommonButton(
  BuildContext context, {
  required VoidCallback onPressed,
  required Widget child,
  Color? backgroundColor,
  Color? foregroundColor,
  bool loading = false,
  double? width,
}) {
  return SizedBox(
    width: width,
    child: FilledButton(
      onPressed: loading ? null : onPressed,
      style: tcMiniFilledButtonStyle(
        context,
        backgroundColor: backgroundColor,
        foregroundColor: foregroundColor,
      ),
      child: loading
          ? SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(
                strokeWidth: 1.5,
                color: foregroundColor ?? Colors.white,
              ),
            )
          : child,
    ),
  );
}

/// Secondary text button styled for non-primary actions.
///
/// Use for "Cancel", "Reset", or other destructive/neutral actions where a
/// visible border would feel too heavy. Wraps [TextButton] with
/// [tcMiniTextButtonStyle].
Widget tcCommonSecondaryButton(
  BuildContext context, {
  required VoidCallback onPressed,
  required Widget child,
  bool loading = false,
  double? width,
}) {
  return SizedBox(
    width: width,
    child: TextButton(
      onPressed: loading ? null : onPressed,
      style: tcMiniTextButtonStyle(context),
      child: loading
          ? SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(
                strokeWidth: 1.5,
                color: context.tcPalette.muted,
              ),
            )
          : child,
    ),
  );
}

/// Outlined secondary button with a subtle border.
///
/// Use when a visual boundary helps distinguish the button from
/// surrounding text (e.g. "Validate", "Refresh", "Preview").
/// Wraps [OutlinedButton] with [tcMiniOutlinedButtonStyle].
Widget tcCommonOutlinedButton(
  BuildContext context, {
  required VoidCallback onPressed,
  required Widget child,
  bool loading = false,
  double? width,
}) {
  return SizedBox(
    width: width,
    child: OutlinedButton(
      onPressed: loading ? null : onPressed,
      style: tcMiniOutlinedButtonStyle(context),
      child: loading
          ? SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(
                strokeWidth: 1.5,
                color: context.tcPalette.text,
              ),
            )
          : child,
    ),
  );
}

/// Convenience widget to lay out buttons horizontally in a row.
///
/// Automatically applies spacing between children and centers them.
/// Pass [mainAxisAlignment] to control alignment.
Widget tcCommonButtonRow({
  required List<Widget> children,
  MainAxisAlignment mainAxisAlignment = MainAxisAlignment.end,
  MainAxisSize mainAxisSize = MainAxisSize.min,
  double spacing = 8,
}) {
  return Row(
    mainAxisAlignment: mainAxisAlignment,
    mainAxisSize: mainAxisSize,
    children: [
      for (var i = 0; i < children.length; i++) ...[
        if (i > 0) const SizedBox(width: 8),
        children[i],
      ],
    ],
  );
}
