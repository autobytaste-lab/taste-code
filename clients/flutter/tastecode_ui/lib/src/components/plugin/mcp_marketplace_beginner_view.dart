// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class McpMarketplaceBeginnerView extends StatefulWidget {
  const McpMarketplaceBeginnerView({
    super.key,
    required this.compact,
    required this.templates,
    required this.providers,
    required this.busyId,
    required this.loading,
    required this.error,
    required this.onConnect,
    required this.onAdvanced,
    required this.onLoadMarketplace,
  });

  final bool compact;
  final List<McpMarketplaceTemplate> templates;
  final List<McpProviderItem> providers;
  final String? busyId;
  final bool loading;
  final String error;
  final ValueChanged<McpMarketplaceTemplate> onConnect;
  final VoidCallback onAdvanced;
  final VoidCallback onLoadMarketplace;

  @override
  State<McpMarketplaceBeginnerView> createState() =>
      _McpMarketplaceBeginnerViewState();
}

class _McpMarketplaceBeginnerViewState
    extends State<McpMarketplaceBeginnerView> {
  final _searchController = TextEditingController();
  String _query = '';

  @override
  void initState() {
    super.initState();
    _searchController.addListener(_handleSearchChanged);
  }

  @override
  void dispose() {
    _searchController
      ..removeListener(_handleSearchChanged)
      ..dispose();
    super.dispose();
  }

  void _handleSearchChanged() {
    setState(() => _query = _searchController.text.trim().toLowerCase());
  }

  @override
  Widget build(BuildContext context) {
    final filteredTemplates = _filteredTemplates(widget.templates, _query);
    final sections = beginnerMcpMarketplaceSections(filteredTemplates);
    final connectedCount = widget.providers.where((provider) {
      return provider.active && provider.isReady;
    }).length;
    final signInCount = widget.templates.where((template) {
      return beginnerMcpSetupTypeFor(template).kind ==
          BeginnerMcpSetupKind.signIn;
    }).length;
    final keyCount = widget.templates.where((template) {
      return beginnerMcpSetupTypeFor(template).kind ==
          BeginnerMcpSetupKind.pasteKey;
    }).length;
    final localCount = widget.templates.where((template) {
      return beginnerMcpSetupTypeFor(template).kind ==
          BeginnerMcpSetupKind.runLocally;
    }).length;

    final content = Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Center(
          child: Text(
            'Connect TasteCode to your tools',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: widget.compact ? 16 : 18,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
              height: 1.08,
            ),
          ),
        ),
        SizedBox(height: widget.compact ? 16 : 22),
        _McpMarketplaceSearchAndStats(
          controller: _searchController,
          compact: widget.compact,
          providerCount: widget.templates.length,
          signInCount: signInCount,
          keyCount: keyCount,
          localCount: localCount,
          connectedCount: connectedCount,
        ),
        SizedBox(height: widget.compact ? 16 : 22),
        _McpMarketplaceHero(
          compact: widget.compact,
          providerCount: widget.templates.length,
          connectedCount: connectedCount,
          loading: widget.loading,
          onLoadMarketplace: widget.loading ? null : widget.onLoadMarketplace,
          onAdvanced: widget.busyId == null ? widget.onAdvanced : null,
        ),
        SizedBox(height: widget.compact ? 18 : 24),
        const _PluginSectionHeader(label: 'Featured providers'),
        if (widget.error.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: widget.error.trim()),
        ],
        if (widget.loading && widget.templates.isEmpty) ...[
          const SizedBox(height: 28),
          const Center(
            child: SizedBox(
              width: 26,
              height: 26,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          ),
        ] else if (widget.templates.isEmpty) ...[
          const SizedBox(height: 22),
          const _PluginEmptyState(label: 'No marketplace providers found.'),
        ] else if (filteredTemplates.isEmpty) ...[
          const SizedBox(height: 22),
          _PluginEmptyState(
            label: 'No providers match “${_searchController.text.trim()}”.',
          ),
        ] else ...[
          const SizedBox(height: 10),
          for (final section in sections) ...[
            McpMarketplaceCategorySection(
              section: section,
              providers: widget.providers,
              busyId: widget.busyId,
              compact: widget.compact,
              onConnect: widget.onConnect,
            ),
            SizedBox(height: widget.compact ? 14 : 18),
          ],
        ],
      ],
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        if (!constraints.hasBoundedHeight) {
          return content;
        }
        return SingleChildScrollView(child: content);
      },
    );
  }

  List<McpMarketplaceTemplate> _filteredTemplates(
    List<McpMarketplaceTemplate> templates,
    String query,
  ) {
    if (query.isEmpty) {
      return templates;
    }
    return templates.where((template) {
      final setup = beginnerMcpSetupTypeFor(template);
      final haystack = [
        beginnerMcpTemplateHaystack(template),
        beginnerMcpCategoryFor(template),
        setup.label,
        setup.technicalLabel,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList(growable: false);
  }
}

class _McpMarketplaceHero extends StatelessWidget {
  const _McpMarketplaceHero({
    required this.compact,
    required this.providerCount,
    required this.connectedCount,
    required this.loading,
    required this.onLoadMarketplace,
    required this.onAdvanced,
  });

  final bool compact;
  final int providerCount;
  final int connectedCount;
  final bool loading;
  final VoidCallback? onLoadMarketplace;
  final VoidCallback? onAdvanced;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: EdgeInsets.all(compact ? 14 : 18),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: context.tcPalette.line),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: context.tcPalette.darkPanels
              ? const [
                  Color(0xff101a2d),
                  Color(0xff080b12),
                  Color(0xff111827),
                ]
              : [
                  context.tcPalette.panelSoft,
                  context.tcPalette.surface,
                  context.tcPalette.selectedFill,
                ],
        ),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(
              alpha: context.tcPalette.darkPanels ? 0.40 : 0.08,
            ),
            blurRadius: 18,
            offset: const Offset(0, 10),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: compact ? 38 : 44,
                height: compact ? 38 : 44,
                decoration: BoxDecoration(
                  color: context.tcPalette.selectedFill,
                  borderRadius: BorderRadius.circular(14),
                  border: Border.all(color: context.tcPalette.selectedBorder),
                ),
                child: Icon(Icons.hub_outlined,
                    color: context.tcPalette.text, size: 22),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Connect TasteCode to your tools',
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: compact ? 18 : 22,
                        fontWeight: tcAppStrongFontWeight,
                        letterSpacing: -0.25,
                        height: 1.05,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      'MCP Providers let TasteCode connect to apps and tools you already use: code hosting, web search, deployments, docs, databases, and local tools.',
                      style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 13,
                          height: 1.3),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 16),
          Wrap(
            spacing: 10,
            runSpacing: 10,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              _McpMarketplaceHeroStat(
                value: providerCount.toString(),
                label: 'providers',
              ),
              _McpMarketplaceHeroStat(
                value: connectedCount.toString(),
                label: 'connected',
                color: connectedCount > 0 ? tcGreen : tcMuted,
              ),
              _PluginTopButton(
                icon: Icons.refresh,
                label: loading ? 'Loading' : 'Refresh',
                busy: loading,
                onTap: onLoadMarketplace,
              ),
              _PluginTopButton(
                icon: Icons.tune,
                label: 'Advanced',
                onTap: onAdvanced,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _McpMarketplaceHeroStat extends StatelessWidget {
  const _McpMarketplaceHeroStat({
    required this.value,
    required this.label,
    this.color = tcText,
  });

  final String value;
  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 11),
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.76),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            value,
            style: TextStyle(
              color: color,
              fontSize: 13,
              fontWeight: tcAppStrongFontWeight,
            ),
          ),
          const SizedBox(width: 5),
          Text(label,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12)),
        ],
      ),
    );
  }
}

class _McpMarketplaceSearchBar extends StatelessWidget {
  const _McpMarketplaceSearchBar({required this.controller});

  final TextEditingController controller;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 42,
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: TextField(
        controller: controller,
        style: TextStyle(color: context.tcPalette.text, fontSize: 13),
        cursorColor: context.tcPalette.text,
        decoration: InputDecoration(
          border: InputBorder.none,
          isDense: true,
          prefixIcon:
              Icon(Icons.search, color: context.tcPalette.muted, size: 18),
          suffixIcon: ValueListenableBuilder<TextEditingValue>(
            valueListenable: controller,
            builder: (context, value, _) {
              if (value.text.isEmpty) {
                return const SizedBox.shrink();
              }
              return IconButton(
                tooltip: 'Clear search',
                icon:
                    Icon(Icons.close, color: context.tcPalette.muted, size: 17),
                onPressed: controller.clear,
              );
            },
          ),
          hintText: 'Search providers, categories, or setup method…',
          hintStyle: const TextStyle(color: Color(0xff6f7787), fontSize: 13),
          contentPadding: const EdgeInsets.symmetric(vertical: 12),
        ),
      ),
    );
  }
}

class _McpMarketplaceSearchAndStats extends StatelessWidget {
  const _McpMarketplaceSearchAndStats({
    required this.controller,
    required this.compact,
    required this.providerCount,
    required this.signInCount,
    required this.keyCount,
    required this.localCount,
    required this.connectedCount,
  });

  final TextEditingController controller;
  final bool compact;
  final int providerCount;
  final int signInCount;
  final int keyCount;
  final int localCount;
  final int connectedCount;

  @override
  Widget build(BuildContext context) {
    final searchField = _McpMarketplaceSearchBar(controller: controller);
    final stats = Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        _PluginFilterPill(label: '$providerCount providers'),
        _PluginFilterPill(label: '$signInCount sign-in'),
        _PluginFilterPill(label: '$keyCount API key'),
        _PluginFilterPill(label: '$localCount local'),
        if (connectedCount > 0)
          _PluginFilterPill(label: '$connectedCount connected'),
      ],
    );
    if (compact) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          searchField,
          const SizedBox(height: 10),
          Align(alignment: Alignment.centerLeft, child: stats),
        ],
      );
    }
    return Row(
      children: [
        Expanded(child: searchField),
        const SizedBox(width: 12),
        stats,
      ],
    );
  }
}

class McpMarketplaceCategorySection extends StatelessWidget {
  const McpMarketplaceCategorySection({
    super.key,
    required this.section,
    required this.providers,
    required this.busyId,
    required this.compact,
    required this.onConnect,
  });

  final BeginnerMcpMarketplaceSection section;
  final List<McpProviderItem> providers;
  final String? busyId;
  final bool compact;
  final ValueChanged<McpMarketplaceTemplate> onConnect;

  @override
  Widget build(BuildContext context) {
    Widget rowFor(McpMarketplaceTemplate template) {
      return McpMarketplaceBeginnerCard(
        template: template,
        provider: beginnerMcpInstalledProviderFor(template, providers),
        busyId: busyId,
        onConnect: () => onConnect(template),
      );
    }

    if (compact) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _McpMarketplaceCategoryHeader(section: section),
          const SizedBox(height: 6),
          for (final template in section.templates) rowFor(template),
        ],
      );
    }

    final left = <McpMarketplaceTemplate>[];
    final right = <McpMarketplaceTemplate>[];
    for (var i = 0; i < section.templates.length; i += 1) {
      (i.isEven ? left : right).add(section.templates[i]);
    }

    Widget columnFor(List<McpMarketplaceTemplate> templates) {
      return Column(
        children: [
          for (final template in templates) rowFor(template),
        ],
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _McpMarketplaceCategoryHeader(section: section),
        const SizedBox(height: 6),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(child: columnFor(left)),
            const SizedBox(width: 24),
            Expanded(child: columnFor(right)),
          ],
        ),
      ],
    );
  }
}

class _McpMarketplaceCategoryHeader extends StatelessWidget {
  const _McpMarketplaceCategoryHeader({required this.section});

  final BeginnerMcpMarketplaceSection section;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Expanded(
          child: Text(
            section.label,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 14,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ),
        Text(
          '${section.templates.length}',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 12,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ],
    );
  }
}

class McpMarketplaceBeginnerCard extends StatelessWidget {
  const McpMarketplaceBeginnerCard({
    super.key,
    required this.template,
    required this.provider,
    required this.busyId,
    required this.onConnect,
  });

  final McpMarketplaceTemplate template;
  final McpProviderItem? provider;
  final String? busyId;
  final VoidCallback onConnect;

  @override
  Widget build(BuildContext context) {
    final setupType = beginnerMcpSetupTypeFor(template);
    final iconAsset = beginnerMcpTemplateIconAsset(template);
    final connected = provider?.active == true && provider?.isReady == true;
    final installed = provider != null;
    final busy = busyId == 'mcp-marketplace-connect:${template.key}';
    final blocked = connected || busy || busyId != null;
    final status = _statusFor(provider);
    final statusColor = connected
        ? tcGreen
        : installed
            ? tcYellow
            : const Color(0xffababab);
    final setupColor = _setupColor(setupType.kind);
    final description = beginnerMcpTemplateDescription(template).trim();
    final subtitle = description.isEmpty ? setupType.label : description;

    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: blocked ? null : onConnect,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 60),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
            child: Row(
              children: [
                _McpMarketplaceProviderIcon(
                  label: beginnerMcpTemplateDisplayName(template),
                  color: setupColor,
                  assetPath: iconAsset,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        beginnerMcpTemplateDisplayName(template),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: context.tcPalette.text,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                          height: 1.1,
                          letterSpacing: 0,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text.rich(
                        TextSpan(
                          children: [
                            TextSpan(text: status),
                            TextSpan(
                              text: ' · ${setupType.label}',
                              style: const TextStyle(
                                color: Color(0xffababab),
                              ),
                            ),
                            if (subtitle.isNotEmpty)
                              TextSpan(
                                text: ' · $subtitle',
                                style: const TextStyle(
                                  color: Color(0xffababab),
                                ),
                              ),
                          ],
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: statusColor,
                          fontSize: 12,
                          fontWeight: tcAppFontWeight,
                          height: 1.16,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                _McpMarketplaceBeginnerAction(
                  connected: connected,
                  installed: installed,
                  busy: busy,
                  blocked: blocked,
                  onTap: onConnect,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  String _statusFor(McpProviderItem? provider) {
    if (provider == null) {
      return 'Not connected';
    }
    if (provider.active && provider.isReady) {
      return 'Ready';
    }
    if (!provider.active) {
      return 'Installed but off';
    }
    final status = provider.status.trim();
    return status.isEmpty ? 'Needs attention' : status;
  }

  Color _setupColor(BeginnerMcpSetupKind kind) {
    switch (kind) {
      case BeginnerMcpSetupKind.signIn:
        return tcText;
      case BeginnerMcpSetupKind.pasteKey:
        return tcMuted;
      case BeginnerMcpSetupKind.runLocally:
        return tcTerminalAccent;
    }
  }
}

class _McpMarketplaceBeginnerAction extends StatelessWidget {
  const _McpMarketplaceBeginnerAction({
    required this.connected,
    required this.installed,
    required this.busy,
    required this.blocked,
    required this.onTap,
  });

  final bool connected;
  final bool installed;
  final bool busy;
  final bool blocked;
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
    if (connected) {
      return const SizedBox(
        width: 32,
        height: 32,
        child: Icon(Icons.check, color: Color(0xff777777), size: 18),
      );
    }
    if (installed) {
      return Tooltip(
        message: 'Review provider',
        child: InkResponse(
          radius: 22,
          onTap: blocked ? null : onTap,
          child: const SizedBox(
            width: 32,
            height: 32,
            child: Icon(Icons.info_outline, color: tcYellow, size: 18),
          ),
        ),
      );
    }
    return Tooltip(
      message: 'Connect provider',
      child: InkResponse(
        radius: 22,
        onTap: blocked ? null : onTap,
        child: Container(
          width: 32,
          height: 32,
          decoration: const BoxDecoration(
            color: Color(0xff242424),
            shape: BoxShape.circle,
          ),
          child: Icon(Icons.add, color: context.tcPalette.text, size: 20),
        ),
      ),
    );
  }
}

class _McpMarketplaceProviderIcon extends StatelessWidget {
  const _McpMarketplaceProviderIcon({
    required this.label,
    required this.color,
    required this.assetPath,
  });

  final String label;
  final Color color;
  final String assetPath;

  @override
  Widget build(BuildContext context) {
    final initial = label.trim().isEmpty ? '?' : label.trim()[0].toUpperCase();
    final hasAsset = assetPath.trim().isNotEmpty;
    return Container(
      width: 38,
      height: 38,
      decoration: BoxDecoration(
        color: hasAsset
            ? context.tcPalette.surface
            : color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color:
              hasAsset ? context.tcPalette.line : color.withValues(alpha: 0.28),
        ),
      ),
      child: Center(
        child: hasAsset
            ? SvgPicture.asset(
                assetPath,
                width: 21,
                height: 21,
                placeholderBuilder: (_) => _McpMarketplaceIconInitial(
                  initial: initial,
                  color: color,
                ),
              )
            : _McpMarketplaceIconInitial(initial: initial, color: color),
      ),
    );
  }
}

class _McpMarketplaceIconInitial extends StatelessWidget {
  const _McpMarketplaceIconInitial(
      {required this.initial, required this.color});

  final String initial;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      initial,
      style: TextStyle(
        color: color,
        fontSize: 15,
        fontWeight: tcAppStrongFontWeight,
      ),
    );
  }
}
