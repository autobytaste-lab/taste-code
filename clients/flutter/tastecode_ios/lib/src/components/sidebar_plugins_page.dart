// Extracted from sidebar_plugins.dart to keep plugin marketplace UI maintainable.
part of '../../main.dart';

enum _PluginMarketplaceTab {
  plugins,
  skills,
}

enum _PluginAvailabilityFilter {
  all,
  enabled,
  available,
}

enum _PluginBuilderFilter {
  tasteCode,
  all,
}

class _PluginMarketplacePage extends StatefulWidget {
  const _PluginMarketplacePage({
    required this.plugins,
    required this.onRefresh,
    required this.onSetEnabled,
    required this.onReturnToChat,
  });

  final List<PluginSummaryItem> plugins;
  final Future<List<PluginSummaryItem>> Function() onRefresh;
  final Future<List<PluginSummaryItem>> Function(String id, bool enabled)
      onSetEnabled;
  final VoidCallback onReturnToChat;

  @override
  State<_PluginMarketplacePage> createState() => _PluginMarketplacePageState();
}

class _PluginMarketplacePageState extends State<_PluginMarketplacePage> {
  final _searchController = TextEditingController();
  late List<PluginSummaryItem> _plugins;
  _PluginMarketplaceTab _tab = _PluginMarketplaceTab.plugins;
  _PluginAvailabilityFilter _availability = _PluginAvailabilityFilter.all;
  _PluginBuilderFilter _builder = _PluginBuilderFilter.tasteCode;
  String _selectedPluginId = '';
  String? _busyId;
  String? _error;

  @override
  void initState() {
    super.initState();
    _plugins = widget.plugins;
    _searchController.addListener(_handleSearchChanged);
    if (_plugins.isEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) {
          unawaited(_refresh());
        }
      });
    }
  }

  @override
  void didUpdateWidget(covariant _PluginMarketplacePage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_pluginListsDiffer(widget.plugins, _plugins)) {
      _plugins = widget.plugins;
      _clearMissingSelectedPlugin();
    }
  }

  @override
  void dispose() {
    _searchController
      ..removeListener(_handleSearchChanged)
      ..dispose();
    super.dispose();
  }

  void _handleSearchChanged() {
    setState(() {});
  }

  Future<void> _refresh() async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = '__refresh__';
      _error = null;
    });
    try {
      final plugins = await widget.onRefresh();
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _toggle(PluginSummaryItem plugin) async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = plugin.id;
      _error = null;
    });
    try {
      final plugins = await widget.onSetEnabled(plugin.id, !plugin.enabled);
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  List<PluginSummaryItem> _filteredPlugins() {
    final query = _searchController.text.trim().toLowerCase();
    final items = _plugins.where((plugin) {
      final matchesAvailability = switch (_availability) {
        _PluginAvailabilityFilter.all => true,
        _PluginAvailabilityFilter.enabled => plugin.enabled,
        _PluginAvailabilityFilter.available => !plugin.enabled,
      };
      if (!matchesAvailability) {
        return false;
      }
      if (query.isEmpty) {
        return true;
      }
      final haystack = [
        plugin.id,
        plugin.name,
        plugin.description,
        plugin.kind,
        plugin.state,
      ].join(' ').toLowerCase();
      return haystack.contains(query);
    }).toList();
    items.sort((a, b) {
      if (a.enabled != b.enabled) {
        return a.enabled ? -1 : 1;
      }
      return a.name.toLowerCase().compareTo(b.name.toLowerCase());
    });
    return items;
  }

  PluginSummaryItem? _heroPlugin(List<PluginSummaryItem> visiblePlugins) {
    for (final plugin in visiblePlugins) {
      if (plugin.enabled) {
        return plugin;
      }
    }
    if (visiblePlugins.isNotEmpty) {
      return visiblePlugins.first;
    }
    if (_plugins.isNotEmpty) {
      return _plugins.first;
    }
    return null;
  }

  PluginSummaryItem? _selectedPlugin() {
    final id = _selectedPluginId.trim();
    if (id.isEmpty) {
      return null;
    }
    for (final plugin in _plugins) {
      if (plugin.id == id) {
        return plugin;
      }
    }
    return null;
  }

  void _clearMissingSelectedPlugin() {
    if (_selectedPluginId.trim().isEmpty) {
      return;
    }
    if (_plugins.any((plugin) => plugin.id == _selectedPluginId)) {
      return;
    }
    _selectedPluginId = '';
  }

  @override
  Widget build(BuildContext context) {
    final visiblePlugins = _filteredPlugins();
    final selectedPlugin = _selectedPlugin();
    final loading = _busyId == '__refresh__' && _plugins.isEmpty;
    return Material(
      color: _conversationBackground,
      child: Column(
        children: [
          _buildTopBar(context),
          Expanded(
            child: LayoutBuilder(
              builder: (context, constraints) {
                final compact = constraints.maxWidth < 760;
                final horizontalPadding = compact ? 14.0 : 28.0;
                final content = _tab == _PluginMarketplaceTab.plugins &&
                        selectedPlugin != null
                    ? _buildPluginDetailContent(
                        plugin: selectedPlugin,
                        compact: compact,
                      )
                    : _tab == _PluginMarketplaceTab.plugins
                        ? _buildPluginsContent(
                            context: context,
                            compact: compact,
                            visiblePlugins: visiblePlugins,
                            loading: loading,
                          )
                        : _buildSkillsContent(compact: compact);
                return SingleChildScrollView(
                  padding: EdgeInsets.fromLTRB(
                    horizontalPadding,
                    compact ? 14 : 8,
                    horizontalPadding,
                    24,
                  ),
                  child: Align(
                    alignment: Alignment.topCenter,
                    child: ConstrainedBox(
                      constraints: const BoxConstraints(maxWidth: 920),
                      child: content,
                    ),
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTopBar(BuildContext context) {
    final refreshing = _busyId == '__refresh__';
    return Container(
      height: 44,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: const BoxDecoration(
        color: _conversationBackground,
        border: Border(bottom: BorderSide(color: Color(0x403b4352))),
      ),
      child: Row(
        children: [
          _PluginTabButton(
            label: 'Plugins',
            selected: _tab == _PluginMarketplaceTab.plugins,
            onTap: () => setState(() => _tab = _PluginMarketplaceTab.plugins),
          ),
          const SizedBox(width: 4),
          _PluginTabButton(
            label: 'Skills',
            selected: _tab == _PluginMarketplaceTab.skills,
            onTap: () => setState(() {
              _tab = _PluginMarketplaceTab.skills;
              _selectedPluginId = '';
            }),
          ),
          const Spacer(),
          _PluginTopButton(
            icon: refreshing ? null : Icons.settings_outlined,
            label: 'Manage',
            busy: refreshing,
            onTap: refreshing ? null : () => unawaited(_refresh()),
          ),
          const SizedBox(width: 8),
          PopupMenuButton<String>(
            tooltip: 'Create plugin',
            color: const Color(0xff242424),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(10),
              side: const BorderSide(color: Color(0xff393939)),
            ),
            onSelected: (_) {
              showTasteCodeToast(context, 'Create plugin is not wired yet');
            },
            itemBuilder: (context) => const [
              PopupMenuItem(
                value: 'local',
                child: Text('Local plugin'),
              ),
              PopupMenuItem(
                value: 'import',
                child: Text('Import folder'),
              ),
            ],
            child: const _PluginTopButton(
              icon: Icons.expand_more,
              label: 'Create',
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildPluginsContent({
    required BuildContext context,
    required bool compact,
    required List<PluginSummaryItem> visiblePlugins,
    required bool loading,
  }) {
    final heroPlugin = _heroPlugin(visiblePlugins);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Text(
            'Make TasteCode work your way',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: _text,
              fontSize: compact ? 16 : 18,
              fontWeight: _appFontWeight,
              letterSpacing: 0,
              height: 1.08,
            ),
          ),
        ),
        SizedBox(height: compact ? 16 : 22),
        _buildSearchAndFilters(compact: compact),
        SizedBox(height: compact ? 16 : 22),
        _PluginHeroBanner(
          plugin: heroPlugin,
          compact: compact,
          onTryInChat: widget.onReturnToChat,
        ),
        SizedBox(height: compact ? 18 : 24),
        const _PluginSectionHeader(label: 'Featured'),
        if (_error != null) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: _error!),
        ],
        if (loading) ...[
          const SizedBox(height: 28),
          const Center(
            child: SizedBox(
              width: 26,
              height: 26,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          ),
        ] else if (visiblePlugins.isEmpty) ...[
          const SizedBox(height: 22),
          const _PluginEmptyState(label: 'No plugins found.'),
        ] else ...[
          const SizedBox(height: 10),
          _PluginFeaturedGrid(
            plugins: visiblePlugins,
            busyId: _busyId,
            compact: compact,
            onOpen: (plugin) => setState(() => _selectedPluginId = plugin.id),
            onToggle: (plugin) => unawaited(_toggle(plugin)),
          ),
        ],
      ],
    );
  }

  Widget _buildSkillsContent({required bool compact}) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Text(
            'Make TasteCode work your way',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: _text,
              fontSize: compact ? 16 : 18,
              fontWeight: _appFontWeight,
              letterSpacing: 0,
              height: 1.08,
            ),
          ),
        ),
        const SizedBox(height: 42),
        const _PluginEmptyState(label: 'No skills found.'),
      ],
    );
  }

  Widget _buildSearchAndFilters({required bool compact}) {
    final searchField = SizedBox(
      height: 34,
      child: TextField(
        controller: _searchController,
        style: const TextStyle(color: _text, fontSize: 13),
        cursorColor: _text,
        decoration: InputDecoration(
          hintText: 'Search plugins',
          hintStyle: const TextStyle(color: Color(0xff8f8f8f)),
          prefixIcon: const Icon(
            Icons.search,
            color: Color(0xff9a9a9a),
            size: 17,
          ),
          filled: true,
          fillColor: _surface,
          contentPadding: const EdgeInsets.symmetric(vertical: 0),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: _line),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: _line),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: const BorderSide(color: _muted),
          ),
        ),
      ),
    );
    final filters = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        PopupMenuButton<_PluginBuilderFilter>(
          tooltip: 'Filter builders',
          color: const Color(0xff242424),
          initialValue: _builder,
          onSelected: (value) => setState(() => _builder = value),
          itemBuilder: (context) => const [
            PopupMenuItem(
              value: _PluginBuilderFilter.tasteCode,
              child: Text('Built by TasteCode'),
            ),
            PopupMenuItem(
              value: _PluginBuilderFilter.all,
              child: Text('All builders'),
            ),
          ],
          child: _PluginFilterPill(label: _builderLabel(_builder)),
        ),
        const SizedBox(width: 8),
        PopupMenuButton<_PluginAvailabilityFilter>(
          tooltip: 'Filter plugins',
          color: const Color(0xff242424),
          initialValue: _availability,
          onSelected: (value) => setState(() => _availability = value),
          itemBuilder: (context) => const [
            PopupMenuItem(
              value: _PluginAvailabilityFilter.all,
              child: Text('All'),
            ),
            PopupMenuItem(
              value: _PluginAvailabilityFilter.enabled,
              child: Text('Enabled'),
            ),
            PopupMenuItem(
              value: _PluginAvailabilityFilter.available,
              child: Text('Available'),
            ),
          ],
          child: _PluginFilterPill(label: _availabilityLabel(_availability)),
        ),
      ],
    );
    if (compact) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          searchField,
          const SizedBox(height: 10),
          Align(alignment: Alignment.centerLeft, child: filters),
        ],
      );
    }
    return Row(
      children: [
        Expanded(child: searchField),
        const SizedBox(width: 12),
        filters,
      ],
    );
  }

  Widget _buildPluginDetailContent({
    required PluginSummaryItem plugin,
    required bool compact,
  }) {
    final busy = _busyId == plugin.id;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Align(
          alignment: Alignment.centerLeft,
          child: _PluginBackButton(
            onTap: () => setState(() => _selectedPluginId = ''),
          ),
        ),
        const SizedBox(height: 14),
        _PluginDetailHeader(
          plugin: plugin,
          busy: busy,
          onToggle: () => unawaited(_toggle(plugin)),
        ),
        const SizedBox(height: 18),
        if (plugin.lastError.trim().isNotEmpty) ...[
          _PluginErrorBanner(message: plugin.lastError.trim()),
          const SizedBox(height: 14),
        ],
        if (compact)
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _PluginDetailMain(plugin: plugin),
              const SizedBox(height: 14),
              _PluginDetailMeta(plugin: plugin),
            ],
          )
        else
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(flex: 3, child: _PluginDetailMain(plugin: plugin)),
              const SizedBox(width: 18),
              Expanded(flex: 2, child: _PluginDetailMeta(plugin: plugin)),
            ],
          ),
      ],
    );
  }
}
