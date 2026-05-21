// Extracted from sidebar_plugins.dart to keep plugin marketplace UI maintainable.
part of '../../main.dart';

class _PluginSectionHeader extends StatelessWidget {
  const _PluginSectionHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          label,
          style: const TextStyle(
            color: _text,
            fontSize: 14,
            fontWeight: _appFontWeight,
          ),
        ),
        const SizedBox(height: 9),
        const Divider(color: Color(0xff272727), height: 1),
      ],
    );
  }
}

class _PluginFeaturedGrid extends StatelessWidget {
  const _PluginFeaturedGrid({
    required this.plugins,
    required this.busyId,
    required this.compact,
    required this.onOpen,
    required this.onToggle,
  });

  final List<PluginSummaryItem> plugins;
  final String? busyId;
  final bool compact;
  final ValueChanged<PluginSummaryItem> onOpen;
  final ValueChanged<PluginSummaryItem> onToggle;

  @override
  Widget build(BuildContext context) {
    if (compact) {
      return Column(
        children: [
          for (final plugin in plugins)
            _PluginFeaturedRow(
              plugin: plugin,
              busy: busyId == plugin.id,
              onOpen: () => onOpen(plugin),
              onToggle: () => onToggle(plugin),
            ),
        ],
      );
    }
    final left = <PluginSummaryItem>[];
    final right = <PluginSummaryItem>[];
    for (var i = 0; i < plugins.length; i += 1) {
      (i.isEven ? left : right).add(plugins[i]);
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: Column(
            children: [
              for (final plugin in left)
                _PluginFeaturedRow(
                  plugin: plugin,
                  busy: busyId == plugin.id,
                  onOpen: () => onOpen(plugin),
                  onToggle: () => onToggle(plugin),
                ),
            ],
          ),
        ),
        const SizedBox(width: 24),
        Expanded(
          child: Column(
            children: [
              for (final plugin in right)
                _PluginFeaturedRow(
                  plugin: plugin,
                  busy: busyId == plugin.id,
                  onOpen: () => onOpen(plugin),
                  onToggle: () => onToggle(plugin),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _PluginFeaturedRow extends StatelessWidget {
  const _PluginFeaturedRow({
    required this.plugin,
    required this.busy,
    required this.onOpen,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final VoidCallback onOpen;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final subtitle = plugin.lastError.trim().isNotEmpty
        ? plugin.lastError.trim()
        : _pluginSubtitle(plugin);
    final subtitleColor =
        plugin.lastError.trim().isNotEmpty ? _red : const Color(0xffababab);
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 60),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
            child: Row(
              children: [
                _PluginLogoMark(plugin: plugin, size: 38),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        plugin.name,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: _text,
                          fontSize: 13,
                          fontWeight: _appFontWeight,
                          height: 1.1,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: subtitleColor,
                          fontSize: 12,
                          fontWeight: _appFontWeight,
                          height: 1.16,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                _PluginInstallControl(
                  enabled: plugin.enabled,
                  busy: busy,
                  onTap: onToggle,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PluginInstallControl extends StatelessWidget {
  const _PluginInstallControl({
    required this.enabled,
    required this.busy,
    required this.onTap,
  });

  final bool enabled;
  final bool busy;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    if (busy) {
      return const SizedBox(
        width: 32,
        height: 32,
        child: Center(
          child: SizedBox(
            width: 16,
            height: 16,
            child: CircularProgressIndicator(strokeWidth: 2),
          ),
        ),
      );
    }
    if (enabled) {
      return Tooltip(
        message: 'Disable plugin',
        child: InkResponse(
          radius: 22,
          onTap: onTap,
          child: const SizedBox(
            width: 32,
            height: 32,
            child: Icon(Icons.check, color: Color(0xff777777), size: 18),
          ),
        ),
      );
    }
    return Tooltip(
      message: 'Enable plugin',
      child: InkResponse(
        radius: 22,
        onTap: onTap,
        child: Container(
          width: 32,
          height: 32,
          decoration: const BoxDecoration(
            color: Color(0xff242424),
            shape: BoxShape.circle,
          ),
          child: const Icon(Icons.add, color: _text, size: 20),
        ),
      ),
    );
  }
}

class _PluginLogoMark extends StatelessWidget {
  const _PluginLogoMark({
    required this.plugin,
    required this.size,
    this.compact = false,
  });

  final PluginSummaryItem? plugin;
  final double size;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final style = _pluginLogoStyle(plugin);
    final radius = compact ? 5.0 : 9.0;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: style.background,
        borderRadius: BorderRadius.circular(radius),
        border: Border.all(color: style.border),
      ),
      child: Center(
        child: Icon(style.icon, color: style.foreground, size: size * 0.56),
      ),
    );
  }
}

class _PluginErrorBanner extends StatelessWidget {
  const _PluginErrorBanner({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0x22ff6b8a),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x55ff6b8a)),
      ),
      child: Text(
        message,
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: _red, fontSize: 12),
      ),
    );
  }
}

class _PluginEmptyState extends StatelessWidget {
  const _PluginEmptyState({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 30),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Icon(Icons.extension_outlined, color: Color(0xff777777)),
            const SizedBox(height: 10),
            Text(
              label,
              style: const TextStyle(
                color: Color(0xff9a9a9a),
                fontSize: 13,
                fontWeight: _appFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PluginAbstractBannerPainter extends CustomPainter {
  const _PluginAbstractBannerPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final rect = Offset.zero & size;
    final base = Paint()
      ..shader = ui.Gradient.linear(
        rect.topLeft,
        rect.bottomRight,
        const [
          Color(0xff11306d),
          Color(0xff22218c),
          Color(0xff72507e),
        ],
        const [0, 0.56, 1],
      );
    canvas.drawRect(rect, base);

    final leftBand = Path()
      ..moveTo(-size.width * 0.12, size.height * 0.08)
      ..cubicTo(
        size.width * 0.22,
        size.height * 0.12,
        size.width * 0.28,
        size.height * 0.7,
        size.width * 0.57,
        size.height * 0.84,
      )
      ..lineTo(size.width * 0.38, size.height * 1.15)
      ..cubicTo(
        size.width * 0.06,
        size.height * 0.88,
        -size.width * 0.08,
        size.height * 0.58,
        -size.width * 0.12,
        size.height * 0.08,
      )
      ..close();
    canvas.drawPath(
      leftBand,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(0, size.height * 0.1),
          Offset(size.width * 0.55, size.height),
          const [
            Color(0x8cd5dfd4),
            Color(0x2d89a8ff),
            Color(0x00000000),
          ],
          const [0, 0.56, 1],
        ),
    );

    final topRibbon = Path()
      ..moveTo(size.width * 0.35, -size.height * 0.08)
      ..cubicTo(
        size.width * 0.55,
        size.height * 0.22,
        size.width * 0.72,
        size.height * 0.3,
        size.width * 1.08,
        size.height * 0.12,
      )
      ..lineTo(size.width * 1.08, size.height * 0.52)
      ..cubicTo(
        size.width * 0.75,
        size.height * 0.64,
        size.width * 0.6,
        size.height * 0.42,
        size.width * 0.44,
        size.height * 0.22,
      )
      ..close();
    canvas.drawPath(
      topRibbon,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(size.width * 0.38, 0),
          Offset(size.width, size.height * 0.46),
          const [
            Color(0x666668b8),
            Color(0x4a4a2c84),
            Color(0x00000000),
          ],
          const [0, 0.62, 1],
        ),
    );

    final rightVeil = Path()
      ..moveTo(size.width * 0.82, -size.height * 0.1)
      ..cubicTo(
        size.width * 0.78,
        size.height * 0.28,
        size.width * 0.86,
        size.height * 0.66,
        size.width * 0.96,
        size.height * 1.1,
      )
      ..lineTo(size.width * 1.12, size.height * 1.1)
      ..lineTo(size.width * 1.12, -size.height * 0.1)
      ..close();
    canvas.drawPath(
      rightVeil,
      Paint()
        ..shader = ui.Gradient.linear(
          Offset(size.width * 0.78, 0),
          Offset(size.width, size.height),
          const [
            Color(0x3ffff1df),
            Color(0x23d3c6ff),
            Color(0x00000000),
          ],
          const [0, 0.5, 1],
        ),
    );

    canvas.drawRect(rect, Paint()..color = const Color(0x20020b20));
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

class _PluginLogoStyle {
  const _PluginLogoStyle({
    required this.icon,
    required this.background,
    required this.foreground,
    required this.border,
  });

  final IconData icon;
  final Color background;
  final Color foreground;
  final Color border;
}

class _PluginDetailItem {
  const _PluginDetailItem({required this.title, required this.body});

  final String title;
  final String body;
}
