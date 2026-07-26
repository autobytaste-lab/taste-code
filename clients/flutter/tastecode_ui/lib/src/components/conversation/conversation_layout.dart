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
  late final AnimationController _controller;
  late final Animation<double> _opacity;
  late final Animation<Offset> _offset;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 260),
    );
    final curve = CurvedAnimation(
      parent: _controller,
      curve: Curves.easeOutCubic,
    );
    _opacity = Tween<double>(begin: 0, end: 1).animate(curve);
    _offset = Tween<Offset>(
      begin: const Offset(0, 0.025),
      end: Offset.zero,
    ).animate(curve);
    if (widget.animate) {
      _controller.forward();
    } else {
      _controller.value = 1;
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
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
    return FadeTransition(
      opacity: _opacity,
      child: SlideTransition(
        position: _offset,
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
