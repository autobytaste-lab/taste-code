// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../tastecode_ui.dart';

class _ConversationEntrance extends StatefulWidget {
  const _ConversationEntrance({
    super.key,
    required this.child,
    this.animate = true,
    this.animateSize = false,
  });

  final Widget child;
  final bool animate;
  final bool animateSize;

  @override
  State<_ConversationEntrance> createState() => _ConversationEntranceState();
}

class _ConversationEntranceState extends State<_ConversationEntrance>
    with SingleTickerProviderStateMixin {
  AnimationController? _controller;
  Animation<double>? _opacity;
  Animation<Offset>? _offset;
  bool _initialized = false;

  void _ensureInitialized() {
    if (_initialized) return;
    _initialized = true;
    if (widget.animate) {
      _controller = AnimationController(
        vsync: this,
        duration: const Duration(milliseconds: 260),
      );
      final curve = CurvedAnimation(
        parent: _controller!,
        curve: Curves.easeOutCubic,
      );
      _opacity = Tween<double>(begin: 0, end: 1).animate(curve);
      _offset = Tween<Offset>(
        begin: const Offset(0, 0.025),
        end: Offset.zero,
      ).animate(curve);
      _controller!.forward();
    } else {
      // When not animating, skip controller creation entirely for resource savings.
      _opacity = const AlwaysStoppedAnimation(1.0);
      _offset = const AlwaysStoppedAnimation(Offset.zero);
    }
  }

  @override
  void didUpdateWidget(_ConversationEntrance oldWidget) {
    super.didUpdateWidget(oldWidget);
    // If animation state changed, dispose old controller and recreate if needed.
    if (oldWidget.animate != widget.animate) {
      _controller?.dispose();
      _initialized = false;
      _ensureInitialized();
    }
  }

  @override
  void dispose() {
    _controller?.dispose();
    super.dispose();
  }

  @override
  void initState() {
    super.initState();
    _ensureInitialized();
  }

  @override
  Widget build(BuildContext context) {
    final content = widget.animateSize
        ? AnimatedSize(
            duration: const Duration(milliseconds: 190),
            reverseDuration: const Duration(milliseconds: 140),
            curve: Curves.easeOutCubic,
            alignment: Alignment.topCenter,
            clipBehavior: Clip.hardEdge,
            child: widget.child,
          )
        : widget.child;
    if (!widget.animate) {
      return content;
    }
    // _ensureInitialized guarantees these are non-null when animate is true.
    return FadeTransition(
      opacity: _opacity!,
      child: SlideTransition(
        position: _offset!,
        child: content,
      ),
    );
  }
}

double _sidebarMaxWidth(double viewportWidth, {required bool showRight}) {
  final reservedForMain = showRight ? 860.0 : 360.0;
  final available = viewportWidth - reservedForMain;
  if (available < tcMinLeftSidebarWidth) {
    return tcMinLeftSidebarWidth;
  }
  return available
      .clamp(tcMinLeftSidebarWidth, tcMaxLeftSidebarWidth)
      .toDouble();
}

double _rightPanelMaxWidth(
  double viewportWidth, {
  required bool showLeft,
  required double leftSidebarWidth,
}) {
  final leftFootprint = showLeft ? leftSidebarWidth + 8.0 : 0.0;
  final available = viewportWidth - leftFootprint - 8.0 - 320.0;
  if (available < tcMinRightPanelWidth) {
    return tcMinRightPanelWidth;
  }
  return available.clamp(tcMinRightPanelWidth, tcMaxRightPanelWidth).toDouble();
}
