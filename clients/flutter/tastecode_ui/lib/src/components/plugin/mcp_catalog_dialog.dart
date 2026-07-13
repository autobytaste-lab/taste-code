// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _McpMarketplaceCatalogDialog extends StatefulWidget {
  const _McpMarketplaceCatalogDialog({required this.templates});

  final List<McpMarketplaceTemplate> templates;

  @override
  State<_McpMarketplaceCatalogDialog> createState() =>
      _McpMarketplaceCatalogDialogState();
}

class _McpMarketplaceCatalogDialogState
    extends State<_McpMarketplaceCatalogDialog> {
  final _searchController = TextEditingController();

  @override
  void initState() {
    super.initState();
    _searchController.addListener(() => setState(() {}));
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  List<McpMarketplaceTemplate> _filteredTemplates() {
    final query = _searchController.text.trim().toLowerCase();
    final templates = widget.templates.where((template) {
      if (query.isEmpty) {
        return true;
      }
      final haystack = [
        template.key,
        template.name,
        template.description,
        template.command,
        template.url,
        template.homepage,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList();
    templates.sort((a, b) => _mcpTemplateDisplayName(a)
        .toLowerCase()
        .compareTo(_mcpTemplateDisplayName(b).toLowerCase()));
    return templates;
  }

  @override
  Widget build(BuildContext context) {
    final templates = _filteredTemplates();
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text('MCP Marketplace',
          style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 620,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _PluginGuideTextField(
              controller: _searchController,
              label: 'Search templates',
              hint: 'github, files, docs',
            ),
            const SizedBox(height: 12),
            ConstrainedBox(
              constraints: const BoxConstraints(maxHeight: 430),
              child: templates.isEmpty
                  ? Center(
                      child: Padding(
                        padding: const EdgeInsets.all(24),
                        child: Text(
                          'No marketplace templates found.',
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 13),
                        ),
                      ),
                    )
                  : ListView.separated(
                      shrinkWrap: true,
                      itemCount: templates.length,
                      separatorBuilder: (_, __) => const SizedBox(height: 8),
                      itemBuilder: (context, index) {
                        final template = templates[index];
                        return _McpMarketplaceTemplateTile(
                          template: template,
                          onInstall: () => Navigator.of(context).pop(template),
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(),
          child: const Text('Close'),
        ),
      ],
    );
  }
}

class _McpMarketplaceTemplateTile extends StatelessWidget {
  const _McpMarketplaceTemplateTile({
    required this.template,
    required this.onInstall,
  });

  final McpMarketplaceTemplate template;
  final VoidCallback onInstall;

  @override
  Widget build(BuildContext context) {
    final transport = template.command.trim().isNotEmpty
        ? 'stdio'
        : template.transport.trim().isNotEmpty
            ? template.transport.trim()
            : 'http';
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.sidebarBackground,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.extension_outlined,
              color: context.tcPalette.muted, size: 18),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  _mcpTemplateDisplayName(template),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (template.description.trim().isNotEmpty) ...[
                  const SizedBox(height: 4),
                  Text(
                    template.description.trim(),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.3,
                    ),
                  ),
                ],
                const SizedBox(height: 8),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    _McpProviderPill(label: transport),
                    if (template.key.trim().isNotEmpty)
                      _McpProviderPill(label: template.key.trim()),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          _McpProviderHeaderButton(
            icon: Icons.add,
            label: 'Install',
            onTap: onInstall,
          ),
        ],
      ),
    );
  }
}
