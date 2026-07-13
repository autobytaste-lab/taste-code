// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

class _AnimatedDots extends StatefulWidget {
  const _AnimatedDots({required this.color});

  final Color color;

  @override
  State<_AnimatedDots> createState() => _AnimatedDotsState();
}

class _AnimatedDotsState extends State<_AnimatedDots>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 900),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (var index = 0; index < 3; index++)
              Opacity(
                opacity: _dotOpacity(index),
                child: Container(
                  width: 4,
                  height: 4,
                  margin: EdgeInsets.only(right: index == 2 ? 0 : 4),
                  decoration: BoxDecoration(
                    color: widget.color,
                    shape: BoxShape.circle,
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  double _dotOpacity(int index) {
    final shifted = (_controller.value + (index * 0.18)) % 1.0;
    if (shifted < 0.5) {
      return 0.3 + shifted * 1.4;
    }
    return 1.0 - ((shifted - 0.5) * 1.2).clamp(0.0, 0.7);
  }
}

class _WorkingPulse extends StatefulWidget {
  const _WorkingPulse({
    required this.size,
    required this.color,
  });

  final double size;
  final Color color;

  @override
  State<_WorkingPulse> createState() => _WorkingPulseState();
}

class _WorkingPulseState extends State<_WorkingPulse>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1050),
    )..repeat(reverse: true);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        final scale = 0.72 + (_controller.value * 0.28);
        final haloOpacity = 0.08 + (_controller.value * 0.22);
        return SizedBox(
          width: widget.size,
          height: widget.size,
          child: Stack(
            alignment: Alignment.center,
            children: [
              Transform.scale(
                scale: scale,
                child: Container(
                  width: widget.size,
                  height: widget.size,
                  decoration: BoxDecoration(
                    color: widget.color.withValues(alpha: haloOpacity),
                    shape: BoxShape.circle,
                  ),
                ),
              ),
              Container(
                width: widget.size * 0.48,
                height: widget.size * 0.48,
                decoration: BoxDecoration(
                  color: widget.color,
                  shape: BoxShape.circle,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}
