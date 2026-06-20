// Extracted from sidebar_plugins.dart to keep plugin marketplace UI maintainable.
part of '../../main.dart';

class _PluginDetailHeader extends StatelessWidget {
  const _PluginDetailHeader({
    required this.plugin,
    required this.busy,
    required this.onToggle,
  });

  final PluginSummaryItem plugin;
  final bool busy;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(4, 0, 4, 14),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0x403b4352))),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _PluginLogoMark(plugin: plugin, size: 46),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  plugin.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 16,
                    height: 1.15,
                    fontWeight: _appFontWeight,
                  ),
                ),
                const SizedBox(height: 5),
                Text(
                  _pluginSubtitle(plugin),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 12,
                    height: 1.3,
                    fontWeight: _appFontWeight,
                  ),
                ),
                const SizedBox(height: 9),
                Wrap(
                  spacing: 7,
                  runSpacing: 7,
                  children: [
                    _PluginDetailPill(
                      label: plugin.enabled ? 'Enabled' : 'Available',
                      color: plugin.enabled ? _green : _muted,
                    ),
                    if (plugin.kind.trim().isNotEmpty)
                      _PluginDetailPill(label: plugin.kind, color: _blue),
                    _PluginDetailPill(
                      label: '${plugin.toolCount} tools',
                      color: _muted,
                    ),
                    if (plugin.version.trim().isNotEmpty)
                      _PluginDetailPill(
                        label: 'v${plugin.version}',
                        color: _muted,
                      ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          _PluginInstallControl(
            enabled: plugin.enabled,
            busy: busy,
            onTap: onToggle,
          ),
        ],
      ),
    );
  }
}

class _PluginDetailMain extends StatelessWidget {
  const _PluginDetailMain({required this.plugin});

  final PluginSummaryItem plugin;

  @override
  Widget build(BuildContext context) {
    final features = _pluginFeatureItems(plugin);
    final guide = _pluginGuideItems(plugin);
    final useCases = _pluginUseCaseItems(plugin);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _PluginDetailSection(
          title: 'Features',
          children: [
            for (final item in features)
              _PluginDetailBullet(title: item.title, body: item.body),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'User Guide',
          children: [
            for (var i = 0; i < guide.length; i += 1)
              _PluginDetailStep(number: i + 1, text: guide[i]),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Use Cases',
          children: [
            for (final item in useCases)
              _PluginDetailBullet(title: item.title, body: item.body),
          ],
        ),
      ],
    );
  }
}

class _PluginDetailMeta extends StatelessWidget {
  const _PluginDetailMeta({required this.plugin});

  final PluginSummaryItem plugin;

  @override
  Widget build(BuildContext context) {
    final actions = _pluginActionItems(plugin);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _PluginDetailSection(
          title: 'Information',
          children: [
            _PluginInfoRow(label: 'Plugin ID', value: plugin.id),
            _PluginInfoRow(label: 'Author', value: _pluginAuthor(plugin)),
            _PluginInfoRow(label: 'Origin', value: _pluginOrigin(plugin)),
            _PluginInfoRow(label: 'Kind', value: _pluginKindLabel(plugin)),
            _PluginInfoRow(
              label: 'Right Panel',
              value: plugin.hasRightSidebarTabs ? 'Supported' : 'Not declared',
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Privacy',
          children: [
            Text(
              _pluginPrivacyText(plugin),
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                height: 1.35,
                fontWeight: _appFontWeight,
              ),
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Actions',
          children: actions.isEmpty
              ? const [
                  Text(
                    'No plugin actions are declared for this UI.',
                    style: TextStyle(
                      color: _muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ]
              : [
                  for (final item in actions)
                    _PluginDetailBullet(title: item.title, body: item.body),
                ],
        ),
      ],
    );
  }
}

class _PluginDetailSection extends StatelessWidget {
  const _PluginDetailSection({
    required this.title,
    required this.children,
  });

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x663b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: const TextStyle(
              color: _text,
              fontSize: 13,
              height: 1.2,
              fontWeight: _appFontWeight,
            ),
          ),
          const SizedBox(height: 10),
          ...children,
        ],
      ),
    );
  }
}

class _PluginDetailBullet extends StatelessWidget {
  const _PluginDetailBullet({
    required this.title,
    required this.body,
  });

  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.only(top: 5),
            child: Icon(Icons.circle, size: 5, color: _muted),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: _appFontWeight,
                  ),
                ),
                if (body.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    body,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginDetailStep extends StatelessWidget {
  const _PluginDetailStep({required this.number, required this.text});

  final int number;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 18,
            height: 18,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: const Color(0xff191d26),
              borderRadius: BorderRadius.circular(9),
              border: Border.all(color: const Color(0x663b4352)),
            ),
            child: Text(
              '$number',
              style: const TextStyle(
                color: _muted,
                fontSize: 10,
                height: 1,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                height: 1.35,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginInfoRow extends StatelessWidget {
  const _PluginInfoRow({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final displayValue = value.trim().isEmpty ? 'Unknown' : value.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 86,
            child: Text(
              label,
              style: const TextStyle(
                color: _muted,
                fontSize: 11,
                height: 1.25,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          Expanded(
            child: Text(
              displayValue,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: _text,
                fontSize: 12,
                height: 1.25,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginDetailPill extends StatelessWidget {
  const _PluginDetailPill({
    required this.label,
    required this.color,
  });

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.24)),
      ),
      child: Text(
        label,
        style: TextStyle(
          color: color,
          fontSize: 10,
          height: 1.1,
          fontWeight: _appFontWeight,
        ),
      ),
    );
  }
}

class _PluginHeroBanner extends StatelessWidget {
  const _PluginHeroBanner({
    required this.plugin,
    required this.compact,
    required this.onTryInChat,
  });

  final PluginSummaryItem? plugin;
  final bool compact;
  final VoidCallback onTryInChat;

  @override
  Widget build(BuildContext context) {
    final currentPlugin = plugin;
    return ClipRRect(
      borderRadius: BorderRadius.circular(20),
      child: SizedBox(
        height: compact ? 150 : 170,
        child: Stack(
          fit: StackFit.expand,
          children: [
            const CustomPaint(painter: _PluginAbstractBannerPainter()),
            Container(color: const Color(0x33101016)),
            Align(
              alignment: Alignment.center,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 24),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    _PluginHeroPrompt(plugin: currentPlugin),
                    const SizedBox(height: 24),
                    _PluginTryButton(onTap: onTryInChat),
                  ],
                ),
              ),
            ),
            Positioned(
              right: 24,
              top: 0,
              bottom: 0,
              child: Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: List.generate(5, (index) {
                    return Container(
                      width: 7,
                      height: 7,
                      margin: const EdgeInsets.symmetric(vertical: 4),
                      decoration: BoxDecoration(
                        color: index == 0
                            ? const Color(0xff050505)
                            : const Color(0x55111118),
                        shape: BoxShape.circle,
                      ),
                    );
                  }),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PluginHeroPrompt extends StatelessWidget {
  const _PluginHeroPrompt({required this.plugin});

  final PluginSummaryItem? plugin;

  @override
  Widget build(BuildContext context) {
    final currentPlugin = plugin;
    final title = currentPlugin?.name.trim().isNotEmpty == true
        ? currentPlugin!.name.trim()
        : 'Plugins';
    final action = _pluginHeroAction(currentPlugin);
    return Container(
      constraints: const BoxConstraints(maxWidth: 540),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0xee17171d),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0x555c5c68)),
        boxShadow: const [
          BoxShadow(
            color: Color(0x66000000),
            blurRadius: 18,
            offset: Offset(0, 10),
          ),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _PluginLogoMark(plugin: currentPlugin, size: 20, compact: true),
          const SizedBox(width: 7),
          Flexible(
            child: Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: '$title ',
                    style: const TextStyle(
                      color: Color(0xffffa9a1),
                      fontWeight: _appStrongFontWeight,
                    ),
                  ),
                  TextSpan(text: action),
                ],
              ),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: _text,
                fontSize: 13,
                height: 1.1,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginTryButton extends StatelessWidget {
  const _PluginTryButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.white,
      borderRadius: BorderRadius.circular(9),
      child: InkWell(
        borderRadius: BorderRadius.circular(9),
        onTap: onTap,
        child: const SizedBox(
          height: 34,
          child: Padding(
            padding: EdgeInsets.symmetric(horizontal: 14),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.forum_outlined, color: Color(0xff242424), size: 16),
                SizedBox(width: 6),
                Text(
                  'Try in chat',
                  style: TextStyle(
                    color: Color(0xff242424),
                    fontSize: 12,
                    fontWeight: _appFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
