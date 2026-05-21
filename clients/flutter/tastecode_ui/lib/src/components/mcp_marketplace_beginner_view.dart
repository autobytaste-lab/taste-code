part of '../tastecode_ui.dart';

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
        _McpMarketplaceHero(
          compact: widget.compact,
          providerCount: widget.templates.length,
          connectedCount: connectedCount,
          loading: widget.loading,
          onLoadMarketplace: widget.loading ? null : widget.onLoadMarketplace,
          onAdvanced: widget.busyId == null ? widget.onAdvanced : null,
        ),
        SizedBox(height: widget.compact ? 10 : 12),
        _McpMarketplaceSearchBar(controller: _searchController),
        const SizedBox(height: 10),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            _McpMarketplaceMetricChip(
              icon: Icons.login,
              label: '$signInCount sign-in',
            ),
            _McpMarketplaceMetricChip(
              icon: Icons.key,
              label: '$keyCount API key',
            ),
            _McpMarketplaceMetricChip(
              icon: Icons.terminal,
              label: '$localCount local',
            ),
            if (connectedCount > 0)
              _McpMarketplaceMetricChip(
                icon: Icons.check_circle,
                label: '$connectedCount connected',
                color: tcGreen,
              ),
          ],
        ),
        if (widget.error.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: widget.error.trim()),
        ],
        const SizedBox(height: 16),
        if (widget.loading && widget.templates.isEmpty)
          const _McpMarketplaceLoadingState()
        else if (widget.templates.isEmpty)
          const _McpMarketplaceEmptyState(
            icon: Icons.hub_outlined,
            title: 'No marketplace providers found',
            message:
                'Refresh the marketplace or use Advanced to add a custom MCP provider.',
          )
        else if (filteredTemplates.isEmpty)
          _McpMarketplaceEmptyState(
            icon: Icons.search_off,
            title: 'No providers match “${_searchController.text.trim()}”',
            message:
                'Try GitHub, web, deploy, docs, data, sign in, API key, or local.',
          )
        else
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

class _McpMarketplaceMetricChip extends StatelessWidget {
  const _McpMarketplaceMetricChip({
    required this.icon,
    required this.label,
    this.color = tcMuted,
  });

  final IconData icon;
  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 28,
      padding: const EdgeInsets.symmetric(horizontal: 9),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.22)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: color, size: 14),
          const SizedBox(width: 5),
          Text(label, style: TextStyle(color: color, fontSize: 12)),
        ],
      ),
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
    final cards = [
      for (final template in section.templates)
        McpMarketplaceBeginnerCard(
          template: template,
          provider: beginnerMcpInstalledProviderFor(template, providers),
          busyId: busyId,
          onConnect: () => onConnect(template),
        ),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                section.label,
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 15,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
            ),
            _McpMarketplaceMetricChip(
              icon: Icons.extension_outlined,
              label: '${section.templates.length}',
            ),
          ],
        ),
        const SizedBox(height: 5),
        Text(
          section.description,
          style: TextStyle(
              color: context.tcPalette.muted, fontSize: 12, height: 1.3),
        ),
        const SizedBox(height: 10),
        if (compact)
          Column(
            children: [
              for (final card in cards) ...[card, const SizedBox(height: 10)],
            ],
          )
        else
          LayoutBuilder(
            builder: (context, constraints) {
              final availableWidth =
                  constraints.maxWidth.isFinite ? constraints.maxWidth : 640.0;
              final cardWidth = availableWidth >= 940
                  ? (availableWidth - 24) / 3
                  : availableWidth >= 620
                      ? (availableWidth - 12) / 2
                      : availableWidth;
              return Wrap(
                spacing: 12,
                runSpacing: 12,
                children: [
                  for (final card in cards)
                    SizedBox(width: cardWidth.clamp(260.0, 360.0), child: card),
                ],
              );
            },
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
            : tcMuted;
    final setupColor = _setupColor(setupType.kind);

    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: blocked ? null : onConnect,
        child: Ink(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: connected
                ? tcGreen.withValues(alpha: 0.06)
                : context.tcPalette.panelSoft,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(
              color: connected
                  ? tcGreen.withValues(alpha: 0.75)
                  : context.tcPalette.line,
            ),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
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
                      children: [
                        Text(
                          beginnerMcpTemplateDisplayName(template),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 14,
                            fontWeight: tcAppStrongFontWeight,
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          connected ? 'Ready' : status,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(color: statusColor, fontSize: 11),
                        ),
                      ],
                    ),
                  ),
                  if (connected)
                    const Icon(Icons.check_circle, color: tcGreen, size: 19)
                  else if (installed)
                    const Icon(Icons.info_outline, color: tcYellow, size: 18),
                ],
              ),
              const SizedBox(height: 10),
              Text(
                beginnerMcpTemplateDescription(template),
                maxLines: 3,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                    color: context.tcPalette.muted, fontSize: 12, height: 1.32),
              ),
              const SizedBox(height: 12),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  McpMarketplaceSetupBadge(setupType: setupType),
                  _McpMarketplaceMetricChip(
                    icon: _setupIcon(setupType.kind),
                    label: _setupHint(setupType.kind),
                    color: setupColor,
                  ),
                ],
              ),
              const SizedBox(height: 13),
              Row(
                children: [
                  Expanded(
                    child: Text(
                      connected
                          ? 'Ready for chat and agent tasks'
                          : installed
                              ? 'Finish setup or retry from Advanced'
                              : 'Takes about a minute',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                          color: Color(0xff6f7787), fontSize: 11),
                    ),
                  ),
                  const SizedBox(width: 10),
                  _PluginTopButton(
                    icon: connected ? Icons.check : Icons.add,
                    label: connected
                        ? 'Connected'
                        : busy
                            ? 'Connecting'
                            : installed
                                ? 'Review'
                                : 'Connect',
                    busy: busy,
                    onTap: blocked ? null : onConnect,
                  ),
                ],
              ),
            ],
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

  IconData _setupIcon(BeginnerMcpSetupKind kind) {
    switch (kind) {
      case BeginnerMcpSetupKind.signIn:
        return Icons.open_in_new;
      case BeginnerMcpSetupKind.pasteKey:
        return Icons.lock_outline;
      case BeginnerMcpSetupKind.runLocally:
        return Icons.computer;
    }
  }

  String _setupHint(BeginnerMcpSetupKind kind) {
    switch (kind) {
      case BeginnerMcpSetupKind.signIn:
        return 'browser sign-in';
      case BeginnerMcpSetupKind.pasteKey:
        return 'private key';
      case BeginnerMcpSetupKind.runLocally:
        return 'runs on Mac';
    }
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

class _McpMarketplaceLoadingState extends StatelessWidget {
  const _McpMarketplaceLoadingState();

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 30),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const SizedBox(
              width: 28,
              height: 28,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(height: 12),
            Text(
              'Loading marketplace providers…',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 13),
            ),
          ],
        ),
      ),
    );
  }
}

class _McpMarketplaceEmptyState extends StatelessWidget {
  const _McpMarketplaceEmptyState({
    required this.icon,
    required this.title,
    required this.message,
  });

  final IconData icon;
  final String title;
  final String message;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 24),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: context.tcPalette.muted, size: 28),
          const SizedBox(height: 10),
          Text(
            title,
            textAlign: TextAlign.center,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 14,
              fontWeight: tcAppStrongFontWeight,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            message,
            textAlign: TextAlign.center,
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.35),
          ),
        ],
      ),
    );
  }
}
