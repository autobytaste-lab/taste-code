// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';

import 'package:flutter/material.dart';

import '../design/tokens.dart';

OverlayEntry? _activeToastEntry;
Timer? _activeToastTimer;

void showTasteCodeToast(
  BuildContext context,
  String message, {
  bool error = false,
}) {
  final text = message.trim();
  if (text.isEmpty || !context.mounted) {
    return;
  }
  final overlay = Overlay.maybeOf(context, rootOverlay: true);
  if (overlay == null) {
    return;
  }
  final isDark = context.tcPalette.brightness == Brightness.dark;

  _activeToastTimer?.cancel();
  _activeToastEntry?.remove();
  _activeToastEntry = OverlayEntry(
    builder: (context) {
      final media = MediaQuery.of(context);
      final compact = media.size.width < tcMobileBreakpoint;
      final horizontal = compact ? 14.0 : 18.0;
      return Positioned(
        top: media.padding.top + (compact ? 12 : 14),
        right: horizontal,
        left: compact ? horizontal : null,
        child: IgnorePointer(
          child: TweenAnimationBuilder<double>(
            tween: Tween(begin: 0, end: 1),
            duration: const Duration(milliseconds: 180),
            curve: Curves.easeOutCubic,
            builder: (context, value, child) {
              return Opacity(
                opacity: value,
                child: Transform.translate(
                  offset: Offset(0, (1 - value) * -8),
                  child: child,
                ),
              );
            },
            child: Material(
              color: Colors.transparent,
              child: Container(
                constraints: BoxConstraints(
                  maxWidth: compact ? double.infinity : 420,
                ),
                padding:
                    const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
                decoration: BoxDecoration(
                  color: isDark
                      ? const Color(0xf20b0d12)
                      : const Color(0xfff1f1ee),
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(
                    color: error
                        ? isDark
                            ? const Color(0x88ff6b8a)
                            : const Color(0x88d93025)
                        : isDark
                            ? const Color(0x443b4352)
                            : const Color(0x445f6368),
                  ),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x66000000),
                      blurRadius: 22,
                      offset: Offset(0, 10),
                    ),
                  ],
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      error
                          ? Icons.error_outline_rounded
                          : Icons.check_circle_outline_rounded,
                      size: 16,
                      color: error
                          ? (isDark ? tcRed : tcLightRed)
                          : (isDark ? tcGreen : tcLightGreen),
                    ),
                    const SizedBox(width: 9),
                    Flexible(
                      child: Text(
                        text,
                        maxLines: 3,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 12,
                          height: 1.3,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      );
    },
  );
  overlay.insert(_activeToastEntry!);
  _activeToastTimer = Timer(const Duration(milliseconds: 2600), () {
    _activeToastEntry?.remove();
    _activeToastEntry = null;
    _activeToastTimer = null;
  });
}
