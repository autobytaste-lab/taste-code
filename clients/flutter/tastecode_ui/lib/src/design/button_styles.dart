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
