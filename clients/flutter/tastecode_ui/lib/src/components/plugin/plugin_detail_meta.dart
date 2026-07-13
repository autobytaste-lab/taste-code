// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                height: 1.35,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
        const SizedBox(height: 14),
        _PluginDetailSection(
          title: 'Actions',
          children: actions.isEmpty
              ? [
                  Text(
                    'No plugin actions are declared for this UI.',
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              height: 1.2,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(height: 10),
          ...children,
        ],
      ),
    );
  }
}

class _PluginIncludeRow extends StatelessWidget {
  const _PluginIncludeRow({required this.item});

  final _PluginIncludeItem item;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 34,
            height: 34,
            decoration: BoxDecoration(
              color: context.tcPalette.panelSoft,
              shape: BoxShape.circle,
              border: Border.all(color: context.tcPalette.line),
            ),
            child: Icon(item.icon, color: context.tcPalette.muted, size: 17),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text.rich(
                  TextSpan(
                    children: [
                      TextSpan(text: item.title),
                      TextSpan(
                        text: '  ${item.kind}',
                        style: TextStyle(color: context.tcPalette.muted),
                      ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (item.body.trim().isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    item.body,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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
          Padding(
            padding: const EdgeInsets.only(top: 5),
            child: Icon(Icons.circle, size: 5, color: context.tcPalette.muted),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    height: 1.25,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (body.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    body,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                      fontWeight: tcAppFontWeight,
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
              color: context.tcPalette.panelSoft,
              borderRadius: BorderRadius.circular(9),
              border: Border.all(color: context.tcPalette.line),
            ),
            child: Text(
              '$number',
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 10,
                height: 1,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 12,
                height: 1.35,
                fontWeight: tcAppFontWeight,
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
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          Expanded(
            child: Text(
              displayValue,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 12,
                height: 1.25,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
