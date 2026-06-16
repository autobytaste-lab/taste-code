part of '../tastecode_ui.dart';

enum _PluginMarketplaceTab {
  plugins,
  mcpProviders,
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
    required this.skills,
    required this.selectedSkill,
    required this.skillsLoading,
    required this.skillsSaving,
    required this.skillsError,
    required this.runtimeBaseUrl,
    required this.onRefresh,
    required this.onSetEnabled,
    required this.onCreateMcpGuide,
    required this.onSetPluginMcpValue,
    required this.onCallPluginMcpTool,
    required this.onBeginMcpOAuth,
    required this.onFetchTikTokMcpOAuthCallback,
    required this.onFetchMcpProviders,
    required this.onFetchMcpDoctor,
    required this.onFetchMcpProviderCatalog,
    required this.onPreviewMcpProviderDeepLink,
    required this.onInstallMcpProviderTemplate,
    required this.onInstallMcpProviderCustom,
    required this.onSetMcpProviderEnabled,
    required this.onSetMcpProviderApprovalPolicy,
    required this.onSetMcpProviderSecret,
    required this.onRetryMcpProvider,
    required this.onBeginMcpProviderOAuth,
    required this.mcpInstallDeepLink,
    required this.onConsumeMcpInstallDeepLink,
    required this.onReturnToChat,
    required this.onRefreshSkills,
    required this.onFetchSkillMarketplaceCatalog,
    required this.onInstallSkillMarketplaceSkills,
    required this.onSelectSkill,
    required this.onCreateSkill,
    required this.onSaveSkill,
    required this.onDeleteSkill,
    required this.onCopySkill,
    required this.onRunSkill,
    required this.onAddSkillToChat,
  });

  final List<PluginSummaryItem> plugins;
  final List<SkillCatalogEntry> skills;
  final SkillDetail? selectedSkill;
  final bool skillsLoading;
  final bool skillsSaving;
  final String skillsError;
  final String runtimeBaseUrl;
  final Future<List<PluginSummaryItem>> Function() onRefresh;
  final Future<List<PluginSummaryItem>> Function(String id, bool enabled)
      onSetEnabled;
  final Future<PluginMcpGuideResult> Function(PluginMcpGuideRequest request)
      onCreateMcpGuide;
  final Future<PluginMcpStatus> Function({
    required String pluginId,
    required String serverName,
    required String key,
    required String value,
  }) onSetPluginMcpValue;
  final Future<PluginMcpToolCallResponse> Function({
    required String pluginId,
    required String serverName,
    required String toolName,
    Map<String, Object?>? arguments,
  }) onCallPluginMcpTool;
  final Future<PluginMcpOAuthBeginResult> Function({
    required String pluginId,
    required String serverName,
  }) onBeginMcpOAuth;
  final Future<TikTokMcpOAuthCallbackResult> Function({
    required String state,
    bool consume,
  }) onFetchTikTokMcpOAuthCallback;
  final Future<McpProvidersResponse> Function() onFetchMcpProviders;
  final Future<McpDoctorResponse> Function() onFetchMcpDoctor;
  final Future<McpMarketplaceCatalog> Function() onFetchMcpProviderCatalog;
  final Future<McpProviderInstallDeepLinkResponse> Function(String link)
      onPreviewMcpProviderDeepLink;
  final Future<McpProviderInstallTemplateResponse> Function(
    McpProviderInstallTemplateRequest request,
  ) onInstallMcpProviderTemplate;
  final Future<McpProviderInstallCustomResponse> Function(
    McpProviderInstallCustomRequest request,
  ) onInstallMcpProviderCustom;
  final Future<McpProvidersResponse> Function(String id, bool enabled)
      onSetMcpProviderEnabled;
  final Future<McpProvidersResponse> Function(String id, String approvalPolicy)
      onSetMcpProviderApprovalPolicy;
  final Future<McpProvidersResponse> Function({
    required String id,
    required String key,
    required String value,
  }) onSetMcpProviderSecret;
  final Future<McpProvidersResponse> Function(String id) onRetryMcpProvider;
  final Future<PluginMcpOAuthBeginResult> Function(String id)
      onBeginMcpProviderOAuth;
  final String mcpInstallDeepLink;
  final VoidCallback onConsumeMcpInstallDeepLink;
  final VoidCallback onReturnToChat;
  final Future<void> Function() onRefreshSkills;
  final Future<SkillMarketplaceCatalog> Function({
    required String repository,
    String ref,
  }) onFetchSkillMarketplaceCatalog;
  final Future<SkillMarketplaceInstallResult> Function({
    required String repository,
    required List<String> skills,
    String ref,
    bool force,
  }) onInstallSkillMarketplaceSkills;
  final Future<void> Function(SkillCatalogEntry skill) onSelectSkill;
  final Future<void> Function(String name, String markdown) onCreateSkill;
  final Future<void> Function(String id, String markdown) onSaveSkill;
  final Future<void> Function(String id) onDeleteSkill;
  final Future<void> Function(String id, String name) onCopySkill;
  final Future<void> Function(SkillCatalogEntry skill) onRunSkill;
  final Future<void> Function(SkillCatalogEntry skill) onAddSkillToChat;

  @override
  State<_PluginMarketplacePage> createState() => _PluginMarketplacePageState();
}

class _PluginMarketplacePageState extends State<_PluginMarketplacePage> {
  final _searchController = TextEditingController();
  final _skillMarketplaceRepositoryController = TextEditingController(
    text: 'tastecode/skills',
  );
  final _skillMarketplaceRefController = TextEditingController();
  late List<PluginSummaryItem> _plugins;
  List<McpProviderItem> _mcpProviders = const [];
  McpDoctorResponse? _mcpDoctor;
  List<McpMarketplaceTemplate> _mcpCatalogTemplates = const [];
  bool _mcpProvidersLoaded = false;
  bool _mcpCatalogLoaded = false;
  _PluginMarketplaceTab _tab = _PluginMarketplaceTab.plugins;
  _PluginAvailabilityFilter _availability = _PluginAvailabilityFilter.all;
  _PluginBuilderFilter _builder = _PluginBuilderFilter.tasteCode;
  String _selectedPluginId = '';
  String _selectedMcpProviderId = '';
  String? _busyId;
  String? _error;
  Timer? _mcpOAuthPollTimer;
  Timer? _mcpProviderStatusTimer;
  String _queuedMcpInstallDeepLink = '';
  String _activeMcpInstallDeepLink = '';
  SkillMarketplaceCatalog? _skillMarketplaceCatalog;
  final Set<String> _selectedMarketplaceSkillPaths = <String>{};
  bool _skillMarketplaceBusy = false;
  String _skillMarketplaceError = '';

  @override
  void initState() {
    super.initState();
    _plugins = widget.plugins;
    _searchController.addListener(_handleSearchChanged);
    _startMcpProviderStatusPolling();
    if (_plugins.isEmpty) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) {
          unawaited(_refresh());
        }
      });
    }
    _scheduleMcpInstallDeepLink(widget.mcpInstallDeepLink);
  }

  @override
  void didUpdateWidget(covariant _PluginMarketplacePage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_pluginListsDiffer(widget.plugins, _plugins)) {
      _plugins = widget.plugins;
      _clearMissingSelectedPlugin();
    }
    if (widget.mcpInstallDeepLink != oldWidget.mcpInstallDeepLink) {
      _scheduleMcpInstallDeepLink(widget.mcpInstallDeepLink);
    }
  }

  @override
  void dispose() {
    _mcpOAuthPollTimer?.cancel();
    _mcpProviderStatusTimer?.cancel();
    _searchController
      ..removeListener(_handleSearchChanged)
      ..dispose();
    _skillMarketplaceRepositoryController.dispose();
    _skillMarketplaceRefController.dispose();
    super.dispose();
  }

  void _handleSearchChanged() {
    setState(() {});
  }

  void _selectTab(_PluginMarketplaceTab tab) {
    if (_tab == tab) {
      return;
    }
    setState(() {
      _tab = tab;
      _selectedPluginId = '';
      _selectedMcpProviderId = '';
    });
    if (tab == _PluginMarketplaceTab.mcpProviders) {
      if (!_mcpProvidersLoaded) {
        unawaited(_refreshMcpProviders());
      }
      if (!_mcpCatalogLoaded) {
        unawaited(_loadMcpMarketplaceCatalogForView());
      }
    } else if (tab == _PluginMarketplaceTab.skills) {
      if (!widget.skillsLoading && widget.skills.isEmpty) {
        unawaited(widget.onRefreshSkills());
      }
    }
  }

  Future<void> _loadMcpMarketplaceCatalogForView() async {
    try {
      await _loadMcpMarketplaceCatalog();
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() => _error = error.toString());
    }
  }

  void _startMcpProviderStatusPolling() {
    _mcpProviderStatusTimer?.cancel();
    _mcpProviderStatusTimer = Timer.periodic(const Duration(seconds: 3), (_) {
      if (!mounted ||
          _tab != _PluginMarketplaceTab.mcpProviders ||
          !_mcpProvidersLoaded ||
          _busyId != null) {
        return;
      }
      unawaited(_refreshMcpProvidersQuietly());
    });
  }

  Future<McpDoctorResponse?> _fetchMcpDoctorBestEffort() async {
    try {
      return await widget.onFetchMcpDoctor();
    } catch (_) {
      return _mcpDoctor;
    }
  }

  Future<void> _refreshMcpProvidersQuietly() async {
    try {
      final response = await widget.onFetchMcpProviders();
      final doctor = await _fetchMcpDoctorBestEffort();
      if (!mounted ||
          _tab != _PluginMarketplaceTab.mcpProviders ||
          _busyId != null) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        _mcpDoctor = doctor;
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
      });
    } catch (_) {
      // Explicit refresh and actions surface errors; live polling stays quiet.
    }
  }

  void _scheduleMcpInstallDeepLink(String link) {
    final normalized = link.trim();
    if (normalized.isEmpty ||
        normalized == _queuedMcpInstallDeepLink ||
        normalized == _activeMcpInstallDeepLink) {
      return;
    }
    _queuedMcpInstallDeepLink = normalized;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        unawaited(_processQueuedMcpInstallDeepLink());
      }
    });
  }

  Future<void> _processQueuedMcpInstallDeepLink() async {
    final link = _queuedMcpInstallDeepLink.trim();
    if (link.isEmpty) {
      return;
    }
    if (_busyId != null) {
      Timer(const Duration(milliseconds: 180), () {
        if (mounted) {
          unawaited(_processQueuedMcpInstallDeepLink());
        }
      });
      return;
    }
    _queuedMcpInstallDeepLink = '';
    _activeMcpInstallDeepLink = link;
    widget.onConsumeMcpInstallDeepLink();
    setState(() {
      _busyId = '__mcp_deeplink__';
      _error = null;
      _tab = _PluginMarketplaceTab.mcpProviders;
      _selectedPluginId = '';
      _selectedMcpProviderId = '';
    });
    McpMarketplaceTemplate template;
    try {
      final preview = await widget.onPreviewMcpProviderDeepLink(link);
      template = preview.template;
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _busyId = null;
        _error = error.toString();
      });
      return;
    } finally {
      _activeMcpInstallDeepLink = '';
    }
    if (!mounted) {
      return;
    }
    setState(() {
      _busyId = null;
    });
    await _openMcpMarketplaceInstallDialog(template);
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

  Future<void> _refreshMcpProviders() async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = '__mcp_providers__';
      _error = null;
    });
    try {
      final response = await widget.onFetchMcpProviders();
      final doctor = await _fetchMcpDoctorBestEffort();
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        _mcpDoctor = doctor;
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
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

  Future<List<McpMarketplaceTemplate>> _loadMcpMarketplaceCatalog() async {
    if (_mcpCatalogLoaded) {
      return _mcpCatalogTemplates;
    }
    setState(() {
      _busyId = '__mcp_catalog__';
      _error = null;
    });
    try {
      final catalog = await widget.onFetchMcpProviderCatalog();
      if (!mounted) {
        return const [];
      }
      setState(() {
        _mcpCatalogTemplates = catalog.templates;
        _mcpCatalogLoaded = true;
      });
      return catalog.templates;
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _openMcpRawMarketplaceDialog() async {
    await _openMcpMarketplaceCatalogDialog(beginnerConnect: false);
  }

  Future<void> _openMcpMarketplaceCatalogDialog({
    required bool beginnerConnect,
  }) async {
    if (_busyId != null) {
      return;
    }
    List<McpMarketplaceTemplate> templates;
    try {
      templates = await _loadMcpMarketplaceCatalog();
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() => _error = error.toString());
      return;
    }
    if (!mounted) {
      return;
    }
    final template = await showDialog<McpMarketplaceTemplate>(
      context: context,
      builder: (context) => _McpMarketplaceCatalogDialog(
        templates: templates,
      ),
    );
    if (template == null || !mounted) {
      return;
    }
    if (beginnerConnect) {
      await _openBeginnerMcpConnectDialog(template);
    } else {
      await _openMcpMarketplaceInstallDialog(template);
    }
  }

  Future<void> _openMcpMarketplaceInstallDialog(
    McpMarketplaceTemplate template,
  ) async {
    final request = await showDialog<McpProviderInstallTemplateRequest>(
      context: context,
      builder: (context) => _McpMarketplaceInstallDialog(template: template),
    );
    if (request == null || !mounted || _busyId != null) {
      return;
    }
    setState(() {
      _busyId = '__mcp_install__';
      _error = null;
    });
    try {
      final result = await widget.onInstallMcpProviderTemplate(request);
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = result.providers.providers;
        _mcpProvidersLoaded = true;
        _selectedMcpProviderId = result.providerId;
        _tab = _PluginMarketplaceTab.mcpProviders;
        _clearMissingSelectedMcpProvider();
      });
      showTasteCodeToast(
        context,
        result.displayName.trim().isEmpty
            ? 'Installed MCP provider'
            : 'Installed ${result.displayName}',
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() => _error = error.toString());
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Future<void> _openBeginnerMcpConnectDialog(
    McpMarketplaceTemplate template,
  ) async {
    if (_busyId != null) {
      return;
    }
    await showDialog<void>(
      context: context,
      builder: (context) => McpMarketplaceConnectDialog(
        template: template,
        onConnect: _connectBeginnerMcpProvider,
      ),
    );
  }

  Future<String?> _connectBeginnerMcpProvider(
    BeginnerMcpConnectInput input,
  ) async {
    if (_busyId != null) {
      return 'TasteCode is already connecting another provider. Please try again.';
    }
    final template = input.template;
    setState(() {
      _busyId = 'mcp-marketplace-connect:${template.key}';
      _error = null;
    });
    try {
      final request = McpProviderInstallTemplateRequest(
        template: template,
        secretEnv: _secretEnvForBeginnerConnect(input),
        enabled: true,
      );
      final result = await widget.onInstallMcpProviderTemplate(request);
      final doctor = await _loadMcpDoctorQuietly();
      if (!mounted) {
        return null;
      }
      setState(() {
        _mcpProviders = result.providers.providers;
        if (doctor != null) {
          _mcpDoctor = doctor;
        }
        _mcpProvidersLoaded = true;
        _selectedMcpProviderId = '';
        _tab = _PluginMarketplaceTab.mcpProviders;
        _clearMissingSelectedMcpProvider();
      });
      return null;
    } catch (error) {
      return beginnerMcpPlainError(error);
    } finally {
      if (mounted) {
        setState(() {
          _busyId = null;
        });
      }
    }
  }

  Map<String, String> _secretEnvForBeginnerConnect(
    BeginnerMcpConnectInput input,
  ) {
    final secret = input.secretValue.trim();
    if (secret.isEmpty) {
      return const {};
    }
    final secretKey = input.template.env.keys.firstWhere(
      beginnerMcpLooksLikeSecretKey,
      orElse: () => '',
    );
    if (secretKey.trim().isEmpty) {
      return const {};
    }
    return {secretKey: secret};
  }

  void _openMcpAdvancedMenu() {
    showModalBottomSheet<void>(
      context: context,
      backgroundColor: context.tcPalette.surface,
      builder: (context) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              leading: Icon(Icons.storefront_outlined,
                  color: context.tcPalette.text),
              title: Text(
                'Browse raw marketplace',
                style: TextStyle(color: context.tcPalette.text),
              ),
              subtitle: Text(
                'Open the existing template installer.',
                style: TextStyle(color: context.tcPalette.muted),
              ),
              onTap: () {
                Navigator.of(context).pop();
                unawaited(_openMcpRawMarketplaceDialog());
              },
            ),
            ListTile(
              leading: Icon(Icons.link, color: context.tcPalette.text),
              title: Text(
                'Add custom MCP provider',
                style: TextStyle(color: context.tcPalette.text),
              ),
              subtitle: Text(
                'Use a URL, server key, headers, or advanced settings.',
                style: TextStyle(color: context.tcPalette.muted),
              ),
              onTap: () {
                Navigator.of(context).pop();
                unawaited(_openMcpCustomRemoteDialog());
              },
            ),
          ],
        ),
      ),
    );
  }

  Future<void> _openMcpCustomRemoteDialog() async {
    if (_busyId != null) {
      return;
    }
    final request = await showDialog<McpProviderInstallCustomRequest>(
      context: context,
      builder: (context) => const _McpCustomRemoteDialog(),
    );
    if (request == null || !mounted || _busyId != null) {
      return;
    }
    setState(() {
      _busyId = '__mcp_custom_install__';
      _error = null;
    });
    try {
      final result = await widget.onInstallMcpProviderCustom(request);
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = result.providers.providers;
        _mcpProvidersLoaded = true;
        _selectedMcpProviderId = result.providerId;
        _tab = _PluginMarketplaceTab.mcpProviders;
        _clearMissingSelectedMcpProvider();
      });
      showTasteCodeToast(
        context,
        result.displayName.trim().isEmpty
            ? 'Added custom MCP provider'
            : 'Added ${result.displayName}',
      );
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() => _error = error.toString());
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
    if (!plugin.enabled && _isTikTokMcpPlugin(plugin)) {
      await _enableTikTokMcp(plugin);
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

  Future<void> _enableTikTokMcp(PluginSummaryItem plugin) async {
    final server = _tiktokMcpServer(plugin);
    if (server == null) {
      await _toggleGenericPlugin(plugin);
      return;
    }
    final shouldContinue = await showDialog<bool>(
      context: context,
      builder: (context) => const _TikTokMcpSetupDialog(),
    );
    if (shouldContinue != true || !mounted || _busyId != null) {
      return;
    }
    setState(() {
      _busyId = plugin.id;
      _error = null;
    });
    try {
      final plugins = await widget.onSetEnabled(plugin.id, true);
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
      final enabledPlugin = _pluginById(plugins, plugin.id) ?? plugin;
      final enabledServer = _tiktokMcpServer(enabledPlugin) ?? server;
      final authenticated = await _tiktokMcpAuthenticated(
        pluginId: plugin.id,
        serverName: enabledServer.declaredName,
      );
      if (!mounted) {
        return;
      }
      if (authenticated) {
        showTasteCodeToast(context, 'TikTok MCP enabled');
      } else {
        await _beginTikTokMcpLogin(enabledPlugin, enabledServer);
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() => _error = error.toString());
    } finally {
      if (mounted) {
        setState(() => _busyId = null);
      }
    }
  }

  Future<void> _toggleGenericPlugin(PluginSummaryItem plugin) async {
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

  Future<bool> _tiktokMcpAuthenticated({
    required String pluginId,
    required String serverName,
  }) async {
    final status = await widget.onCallPluginMcpTool(
      pluginId: pluginId,
      serverName: serverName,
      toolName: 'tiktok_token_status',
    );
    final payload = status.result.jsonText;
    final data = _mapValue(payload['data']);
    return data['authenticated'] == true;
  }

  Future<void> _beginTikTokMcpLogin(
    PluginSummaryItem plugin,
    PluginMcpServerStatus server,
  ) async {
    final init = await widget.onCallPluginMcpTool(
      pluginId: plugin.id,
      serverName: server.declaredName,
      toolName: 'tiktok_oauth_init',
      arguments: const {
        'scopes': _tiktokMcpDefaultScopes,
      },
    );
    final payload = init.result.jsonText;
    if (payload['success'] != true) {
      throw StateError(_tiktokMcpErrorMessage(payload, init.result.text));
    }
    final data = _mapValue(payload['data']);
    final authorizationUrl = (data['authorization_url'] ?? '').toString();
    final state = (data['state'] ?? '').toString();
    final opened = await _openExternalOAuthUrl(authorizationUrl);
    if (!mounted) {
      return;
    }
    final callback = await showDialog<_TikTokMcpCallbackInput>(
      context: context,
      barrierDismissible: false,
      builder: (context) => _TikTokMcpCallbackDialog(
        opened: opened,
        authorizationUrl: authorizationUrl,
        state: state,
        pollCallback: () => widget.onFetchTikTokMcpOAuthCallback(
          state: state,
          consume: true,
        ),
      ),
    );
    if (callback == null || !mounted) {
      return;
    }
    final exchange = await widget.onCallPluginMcpTool(
      pluginId: plugin.id,
      serverName: server.declaredName,
      toolName: 'tiktok_exchange_code',
      arguments: {
        'code': callback.code,
        'state': callback.state.trim().isEmpty ? state : callback.state,
      },
    );
    final exchangePayload = exchange.result.jsonText;
    if (exchangePayload['success'] != true) {
      throw StateError(
        _tiktokMcpErrorMessage(exchangePayload, exchange.result.text),
      );
    }
    final plugins = await widget.onRefresh();
    if (!mounted) {
      return;
    }
    setState(() {
      _plugins = plugins;
      _clearMissingSelectedPlugin();
    });
    showTasteCodeToast(context, 'TikTok login complete');
  }

  Future<void> _toggleMcpProvider(McpProviderItem provider) async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = 'mcp-provider:${provider.id}';
      _error = null;
    });
    try {
      final response = await widget.onSetMcpProviderEnabled(
        provider.id,
        !provider.active,
      );
      final doctor = await _loadMcpDoctorQuietly();
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        if (doctor != null) {
          _mcpDoctor = doctor;
        }
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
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

  Future<void> _retryMcpProvider(McpProviderItem provider) async {
    if (_busyId != null) {
      return;
    }
    setState(() {
      _busyId = 'mcp-provider-retry:${provider.id}';
      _error = null;
    });
    try {
      final response = await widget.onRetryMcpProvider(provider.id);
      final doctor = await _loadMcpDoctorQuietly();
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        if (doctor != null) {
          _mcpDoctor = doctor;
        }
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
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

  Future<void> _setMcpProviderApprovalPolicy(
    McpProviderItem provider,
    String approvalPolicy,
  ) async {
    if (_busyId != null ||
        provider.approvalPolicy.trim().toLowerCase() ==
            approvalPolicy.trim().toLowerCase()) {
      return;
    }
    setState(() {
      _busyId = 'mcp-provider-approval:${provider.id}';
      _error = null;
    });
    try {
      final response = await widget.onSetMcpProviderApprovalPolicy(
        provider.id,
        approvalPolicy,
      );
      final doctor = await _loadMcpDoctorQuietly();
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        if (doctor != null) {
          _mcpDoctor = doctor;
        }
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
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

  Future<void> _setMcpProviderSecret(
    McpProviderItem provider,
    McpProviderMissingSecret secret,
  ) async {
    if (_busyId != null) {
      return;
    }
    final value = await _showMcpProviderSecretDialog(provider, secret);
    if (value == null || value.trim().isEmpty || !mounted) {
      return;
    }
    setState(() {
      _busyId = 'mcp-provider-secret:${provider.id}:${secret.key}';
      _error = null;
    });
    try {
      final response = await widget.onSetMcpProviderSecret(
        id: provider.id,
        key: secret.key,
        value: value.trim(),
      );
      final doctor = await _loadMcpDoctorQuietly();
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        if (doctor != null) {
          _mcpDoctor = doctor;
        }
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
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

  Future<String?> _showMcpProviderSecretDialog(
    McpProviderItem provider,
    McpProviderMissingSecret secret,
  ) {
    final controller = TextEditingController();
    return showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: context.tcPalette.surface,
        title: Text(
          secret.prompt.trim().isNotEmpty ? secret.prompt.trim() : secret.key,
          style: TextStyle(color: context.tcPalette.text),
        ),
        content: TextField(
          controller: controller,
          autofocus: true,
          obscureText: true,
          style: TextStyle(color: context.tcPalette.text),
          decoration: InputDecoration(
            labelText: secret.key,
            labelStyle: TextStyle(color: context.tcPalette.muted),
            enabledBorder: OutlineInputBorder(
              borderSide: BorderSide(color: context.tcPalette.line),
            ),
            focusedBorder: OutlineInputBorder(
              borderSide: BorderSide(color: context.tcPalette.text),
            ),
          ),
          onSubmitted: (value) => Navigator.of(context).pop(value),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('Cancel'),
          ),
          TextButton(
            onPressed: () => Navigator.of(context).pop(controller.text),
            child: Text('Set ${provider.displayName}'),
          ),
        ],
      ),
    ).whenComplete(controller.dispose);
  }

  Future<void> _beginMcpProviderOAuth(McpProviderItem provider) async {
    if (_busyId != null) {
      return;
    }
    final busyKey = 'mcp-provider-oauth:${provider.id}';
    setState(() {
      _busyId = busyKey;
      _error = null;
    });
    try {
      final result = await widget.onBeginMcpProviderOAuth(provider.id);
      if (!mounted) {
        return;
      }
      var opened = result.opened;
      if (!opened && result.authorizationUrl.trim().isNotEmpty) {
        opened = await _openExternalOAuthUrl(result.authorizationUrl);
        if (!mounted) {
          return;
        }
      }
      await _refreshMcpProvidersAfterAction();
      if (!mounted) {
        return;
      }
      showTasteCodeToast(
        context,
        opened ? 'Opened OAuth authorization in your browser' : 'OAuth ready',
      );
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

  Future<McpDoctorResponse?> _loadMcpDoctorQuietly() async {
    try {
      return await widget.onFetchMcpDoctor();
    } catch (_) {
      return null;
    }
  }

  Future<void> _refreshMcpProvidersAfterAction() async {
    try {
      final response = await widget.onFetchMcpProviders();
      final doctor = await _loadMcpDoctorQuietly();
      if (!mounted) {
        return;
      }
      setState(() {
        _mcpProviders = response.providers;
        if (doctor != null) {
          _mcpDoctor = doctor;
        }
        _mcpProvidersLoaded = true;
        _clearMissingSelectedMcpProvider();
      });
    } catch (_) {
      // Preserve the action result; explicit refresh can surface follow-up errors.
    }
  }

  Future<void> _openMcpGuideDialog() async {
    if (_busyId != null) {
      return;
    }
    final request = await showDialog<PluginMcpGuideRequest>(
      context: context,
      builder: (context) => const _PluginMcpGuideDialog(),
    );
    if (request == null || !mounted) {
      return;
    }
    setState(() {
      _busyId = '__mcp_guide__';
      _error = null;
    });
    try {
      final result = await widget.onCreateMcpGuide(request);
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = result.plugins;
        _selectedPluginId = result.pluginId;
        _tab = _PluginMarketplaceTab.plugins;
        _clearMissingSelectedPlugin();
      });
      showTasteCodeToast(
        context,
        'Created ${result.serverName} MCP plugin bundle',
      );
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

  Future<void> _beginMcpOAuth(
    PluginSummaryItem plugin,
    PluginMcpServerStatus server,
  ) async {
    if (_busyId != null) {
      return;
    }
    final busyKey = 'mcp-oauth:${plugin.id}:${server.declaredName}';
    setState(() {
      _busyId = busyKey;
      _error = null;
    });
    try {
      final result = await widget.onBeginMcpOAuth(
        pluginId: plugin.id,
        serverName: server.declaredName,
      );
      if (!mounted) {
        return;
      }
      var opened = result.opened;
      if (!opened && result.authorizationUrl.trim().isNotEmpty) {
        opened = await _openExternalOAuthUrl(result.authorizationUrl);
        if (!mounted) {
          return;
        }
      }
      final plugins = await widget.onRefresh();
      if (!mounted) {
        return;
      }
      setState(() {
        _plugins = plugins;
        _clearMissingSelectedPlugin();
      });
      final message = opened
          ? 'Opened OAuth authorization in your browser'
          : 'OAuth authorization URL is ready';
      showTasteCodeToast(context, message);
      if (opened) {
        unawaited(
          _pollMcpOAuthCompletion(
            pluginId: plugin.id,
            serverName: server.declaredName,
          ),
        );
      }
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

  void _openMcpProviderForPluginServer(
    PluginSummaryItem plugin,
    PluginMcpServerStatus server,
  ) {
    final declaredName = server.declaredName.trim();
    if (declaredName.isEmpty) {
      return;
    }
    setState(() {
      _tab = _PluginMarketplaceTab.mcpProviders;
      _selectedPluginId = '';
      _selectedMcpProviderId = '${plugin.id}:$declaredName';
    });
    if (!_mcpProvidersLoaded ||
        !_mcpProviders
            .any((provider) => provider.id == _selectedMcpProviderId)) {
      unawaited(_refreshMcpProviders());
    }
  }

  Future<bool> _openExternalOAuthUrl(String url) async {
    final target = url.trim();
    if (target.isEmpty) {
      return false;
    }
    try {
      final io.ProcessResult result;
      if (io.Platform.isMacOS) {
        result = await io.Process.run('/usr/bin/open', [target]);
      } else if (io.Platform.isWindows) {
        result = await io.Process.run(
          'rundll32',
          ['url.dll,FileProtocolHandler', target],
        );
      } else {
        result = await io.Process.run('xdg-open', [target]);
      }
      return result.exitCode == 0;
    } catch (_) {
      return false;
    }
  }

  Future<void> _pollMcpOAuthCompletion({
    required String pluginId,
    required String serverName,
  }) async {
    _mcpOAuthPollTimer?.cancel();
    for (var attempt = 0; attempt < 30; attempt += 1) {
      final completer = Completer<void>();
      _mcpOAuthPollTimer = Timer(const Duration(seconds: 2), () {
        if (!completer.isCompleted) {
          completer.complete();
        }
      });
      await completer.future;
      if (!mounted) {
        return;
      }
      try {
        final plugins = await widget.onRefresh();
        if (!mounted) {
          return;
        }
        setState(() {
          _plugins = plugins;
          _clearMissingSelectedPlugin();
        });
        if (_pluginOAuthStatus(plugins, pluginId, serverName) ==
            'authenticated') {
          _mcpOAuthPollTimer?.cancel();
          _mcpOAuthPollTimer = null;
          showTasteCodeToast(context, 'OAuth complete');
          return;
        }
      } catch (_) {
        // Keep polling briefly; the user may still be completing browser auth.
      }
    }
    _mcpOAuthPollTimer?.cancel();
    _mcpOAuthPollTimer = null;
  }

  String _pluginOAuthStatus(
    List<PluginSummaryItem> plugins,
    String pluginId,
    String serverName,
  ) {
    for (final plugin in plugins) {
      if (plugin.id != pluginId) {
        continue;
      }
      for (final server in plugin.mcp.servers) {
        if (server.declaredName == serverName ||
            server.runtimeName == serverName ||
            server.connectServer == serverName) {
          return server.oauthStatus.trim().toLowerCase();
        }
      }
    }
    return '';
  }

  McpProviderItem? _selectedMcpProvider() {
    final id = _selectedMcpProviderId.trim();
    if (id.isEmpty) {
      return null;
    }
    for (final provider in _mcpProviders) {
      if (provider.id == id) {
        return provider;
      }
    }
    return null;
  }

  void _clearMissingSelectedMcpProvider() {
    if (_selectedMcpProviderId.trim().isEmpty) {
      return;
    }
    if (_mcpProviders
        .any((provider) => provider.id == _selectedMcpProviderId)) {
      return;
    }
    _selectedMcpProviderId = '';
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
    final palette = context.tcPalette;
    final pageBackground = palette.darkPanels
        ? palette.conversationBackground
        : palette.subtleFill;
    return Material(
      color: pageBackground,
      child: Column(
        children: [
          _buildTopBar(context),
          Expanded(
            child: LayoutBuilder(
              builder: (context, constraints) {
                final compact = constraints.maxWidth < 760;
                final horizontalPadding = compact ? 14.0 : 28.0;
                if (_tab == _PluginMarketplaceTab.skills) {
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
                        child: _buildSkillsContent(compact: compact),
                      ),
                    ),
                  );
                }
                if (_tab == _PluginMarketplaceTab.mcpProviders) {
                  final selectedProvider = _selectedMcpProvider();
                  final content = selectedProvider == null
                      ? _buildMcpProvidersContent(
                          compact: compact,
                        )
                      : _buildMcpProviderDetailContent(
                          compact: compact,
                          provider: selectedProvider,
                        );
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
                }
                final content = selectedPlugin != null
                    ? _buildPluginDetailContent(
                        plugin: selectedPlugin,
                        compact: compact,
                      )
                    : _buildPluginsContent(
                        context: context,
                        compact: compact,
                        visiblePlugins: visiblePlugins,
                        loading: loading,
                      );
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
    final refreshing = _busyId == '__refresh__' ||
        _busyId == '__mcp_providers__' ||
        (_tab == _PluginMarketplaceTab.skills && widget.skillsLoading);
    return Container(
      height: 44,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: context.tcPalette.conversationBackground,
        border: Border(bottom: BorderSide(color: context.tcPalette.line)),
      ),
      child: Row(
        children: [
          _PluginTabButton(
            label: 'Plugins',
            selected: _tab == _PluginMarketplaceTab.plugins,
            onTap: () => _selectTab(_PluginMarketplaceTab.plugins),
          ),
          const SizedBox(width: 4),
          _PluginTabButton(
            label: 'MCP Providers',
            selected: _tab == _PluginMarketplaceTab.mcpProviders,
            onTap: () => _selectTab(_PluginMarketplaceTab.mcpProviders),
          ),
          const SizedBox(width: 4),
          _PluginTabButton(
            label: 'Skills',
            selected: _tab == _PluginMarketplaceTab.skills,
            onTap: () => _selectTab(_PluginMarketplaceTab.skills),
          ),
          const Spacer(),
          _PluginTopButton(
            icon: refreshing ? null : Icons.refresh,
            label: 'Manage',
            busy: refreshing,
            onTap: refreshing
                ? null
                : () => unawaited(
                      _tab == _PluginMarketplaceTab.skills
                          ? widget.onRefreshSkills()
                          : _tab == _PluginMarketplaceTab.mcpProviders
                              ? _refreshMcpProviders()
                              : _refresh(),
                    ),
          ),
          const SizedBox(width: 8),
          if (_tab == _PluginMarketplaceTab.skills)
            _PluginTopButton(
              icon: Icons.add,
              label: 'New Skill',
              onTap: widget.skillsSaving
                  ? null
                  : () => unawaited(_openNewSkillDialog()),
            )
          else
            PopupMenuButton<String>(
              tooltip: 'Create plugin',
              color: context.tcPalette.softGrey,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(10),
                side: BorderSide(color: context.tcPalette.line),
              ),
              onSelected: (value) {
                if (value == 'mcp') {
                  unawaited(_openMcpGuideDialog());
                } else {
                  showTasteCodeToast(context, 'Create plugin is not wired yet');
                }
              },
              itemBuilder: (context) => const [
                PopupMenuItem(
                  value: 'mcp',
                  child: Text('MCP server'),
                ),
                PopupMenuItem(
                  value: 'local',
                  child: Text('Local plugin'),
                ),
                PopupMenuItem(
                  value: 'import',
                  child: Text('Import folder'),
                ),
              ],
              child: _PluginTopButton(
                icon: Icons.expand_more,
                label: _busyId == '__mcp_guide__' ? 'Creating' : 'Create',
                busy: _busyId == '__mcp_guide__',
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
              color: context.tcPalette.text,
              fontSize: compact ? 16 : 18,
              fontWeight: tcAppFontWeight,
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

  Future<void> _openNewSkillDialog() async {
    final nameController = TextEditingController();
    final markdownController = TextEditingController(
      text: '# New Skill\n\nDescribe when and how to use this skill.',
    );
    final result = await showDialog<({String name, String markdown})>(
      context: context,
      builder: (context) {
        return AlertDialog(
          backgroundColor: context.tcPalette.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(10),
            side: BorderSide(color: context.tcPalette.line),
          ),
          title: Text(
            'Create Project Skill',
            style: TextStyle(color: context.tcPalette.text),
          ),
          content: SizedBox(
            width: 520,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                _SkillDialogTextField(
                  controller: nameController,
                  label: 'Skill name',
                ),
                const SizedBox(height: 12),
                _SkillDialogTextField(
                  controller: markdownController,
                  label: 'SKILL.md markdown',
                  maxLines: 8,
                ),
              ],
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: const Text('Cancel'),
            ),
            FilledButton.icon(
              onPressed: () => Navigator.pop(
                context,
                (name: nameController.text, markdown: markdownController.text),
              ),
              icon: const Icon(Icons.add, size: 16),
              label: const Text('Create skill'),
            ),
          ],
        );
      },
    );
    nameController.dispose();
    markdownController.dispose();
    if (result == null || result.name.trim().isEmpty) {
      return;
    }
    await widget.onCreateSkill(result.name, result.markdown);
  }

  Widget _buildSkillsContent({required bool compact}) {
    return SkillsManagerPage(
      skills: List.unmodifiable(widget.skills),
      selectedSkill: widget.selectedSkill,
      loading: widget.skillsLoading,
      saving: widget.skillsSaving,
      error: widget.skillsError,
      marketplaceMode: true,
      compact: compact,
      marketplaceImporter: _buildSkillMarketplaceImporter(compact: compact),
      onRefresh: widget.onRefreshSkills,
      onSelectSkill: widget.onSelectSkill,
      onCreateSkill: widget.onCreateSkill,
      onSaveSkill: widget.onSaveSkill,
      onDeleteSkill: widget.onDeleteSkill,
      onCopySkill: widget.onCopySkill,
      onRunSkill: widget.onRunSkill,
      onAddSkillToChat: widget.onAddSkillToChat,
    );
  }

  Widget _buildSkillMarketplaceImporter({required bool compact}) {
    final catalog = _skillMarketplaceCatalog;
    final selectedCount = _selectedMarketplaceSkillPaths.length;
    final canInstall =
        catalog != null && selectedCount > 0 && !_skillMarketplaceBusy;
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.download_for_offline_outlined,
                  color: context.tcPalette.muted, size: 18),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  'TasteCode Skills Collection',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: compact ? 13 : 14,
                  ),
                ),
              ),
              if (_skillMarketplaceBusy)
                const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
            ],
          ),
          const SizedBox(height: 10),
          Text(
            'Browse TasteCode-curated skills or scan any GitHub/local repository with SKILL.md folders, then copy selected skills into this project.',
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.35),
          ),
          const SizedBox(height: 12),
          if (compact)
            Column(
              children: [
                _skillMarketplaceTextField(
                  controller: _skillMarketplaceRepositoryController,
                  hint: 'tastecode/skills, owner/repo, or local path',
                ),
                const SizedBox(height: 8),
                _skillMarketplaceTextField(
                  controller: _skillMarketplaceRefController,
                  hint: 'branch/ref (optional)',
                ),
              ],
            )
          else
            Row(
              children: [
                Expanded(
                  flex: 3,
                  child: _skillMarketplaceTextField(
                    controller: _skillMarketplaceRepositoryController,
                    hint: 'tastecode/skills, owner/repo, or local path',
                  ),
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: _skillMarketplaceTextField(
                    controller: _skillMarketplaceRefController,
                    hint: 'ref',
                  ),
                ),
              ],
            ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              FilledButton.icon(
                onPressed: _skillMarketplaceBusy
                    ? null
                    : () => unawaited(_scanTasteCodeSkillCollection()),
                icon: const Icon(Icons.auto_awesome_outlined, size: 16),
                label: const Text('Browse TasteCode'),
              ),
              OutlinedButton.icon(
                onPressed: _skillMarketplaceBusy
                    ? null
                    : () => unawaited(_scanSkillMarketplace()),
                icon: const Icon(Icons.search, size: 16),
                label: const Text('Scan repository'),
              ),
              OutlinedButton.icon(
                onPressed: canInstall
                    ? () => unawaited(_installSelectedMarketplaceSkills())
                    : null,
                icon: const Icon(Icons.add, size: 16),
                label: Text(selectedCount == 0
                    ? 'Install selected'
                    : 'Install $selectedCount selected'),
              ),
            ],
          ),
          if (_skillMarketplaceError.trim().isNotEmpty) ...[
            const SizedBox(height: 10),
            _PluginErrorBanner(message: _skillMarketplaceError),
          ],
          if (catalog != null) ...[
            const SizedBox(height: 12),
            Text(
              '${catalog.skills.length} skill${catalog.skills.length == 1 ? '' : 's'} found from ${catalog.repository}@${catalog.ref}',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
            if (catalog.warnings.isNotEmpty) ...[
              const SizedBox(height: 6),
              Text(
                catalog.warnings.join('\n'),
                style: TextStyle(color: context.tcPalette.text, fontSize: 12),
              ),
            ],
            const SizedBox(height: 8),
            ...catalog.skills.take(8).map(_buildMarketplaceSkillTile),
            if (catalog.skills.length > 8)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  'Showing the first 8. Use backend catalog API for full list until pagination lands.',
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ),
          ],
        ],
      ),
    );
  }

  Widget _skillMarketplaceTextField({
    required TextEditingController controller,
    required String hint,
  }) {
    return SizedBox(
      height: 36,
      child: TextField(
        controller: controller,
        style: TextStyle(color: context.tcPalette.text, fontSize: 13),
        decoration: InputDecoration(
          hintText: hint,
          hintStyle: TextStyle(color: context.tcPalette.muted),
          filled: true,
          fillColor: context.tcPalette.conversationBackground,
          contentPadding: const EdgeInsets.symmetric(horizontal: 10),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.muted),
          ),
        ),
      ),
    );
  }

  Widget _buildMarketplaceSkillTile(SkillMarketplaceEntry skill) {
    final selected = _selectedMarketplaceSkillPaths.contains(skill.path);
    final subtitle = [
      if (skill.bundle.trim().isNotEmpty) skill.bundle,
      skill.path,
      if (skill.hasScripts) 'contains scripts',
    ].join(' • ');
    return CheckboxListTile(
      value: selected,
      onChanged: _skillMarketplaceBusy
          ? null
          : (value) {
              setState(() {
                if (value == true) {
                  _selectedMarketplaceSkillPaths.add(skill.path);
                } else {
                  _selectedMarketplaceSkillPaths.remove(skill.path);
                }
              });
            },
      dense: true,
      contentPadding: EdgeInsets.zero,
      activeColor: context.tcPalette.text,
      checkColor: context.tcPalette.text,
      title: Text(
        skill.displayName,
        style: TextStyle(color: context.tcPalette.text, fontSize: 13),
      ),
      subtitle: Text(
        subtitle,
        style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
      ),
      controlAffinity: ListTileControlAffinity.leading,
    );
  }

  Future<void> _scanTasteCodeSkillCollection() async {
    _skillMarketplaceRepositoryController.text = 'tastecode/skills';
    _skillMarketplaceRefController.clear();
    await _scanSkillMarketplace();
  }

  Future<void> _scanSkillMarketplace() async {
    final repository = _skillMarketplaceRepositoryController.text.trim();
    if (repository.isEmpty) {
      setState(() =>
          _skillMarketplaceError = 'Enter a GitHub repository or local path.');
      return;
    }
    setState(() {
      _skillMarketplaceBusy = true;
      _skillMarketplaceError = '';
      _selectedMarketplaceSkillPaths.clear();
    });
    try {
      final catalog = await widget.onFetchSkillMarketplaceCatalog(
        repository: repository,
        ref: _skillMarketplaceRefController.text.trim(),
      );
      if (!mounted) {
        return;
      }
      setState(() => _skillMarketplaceCatalog = catalog);
    } catch (error) {
      if (mounted) {
        setState(() => _skillMarketplaceError = error.toString());
      }
    } finally {
      if (mounted) {
        setState(() => _skillMarketplaceBusy = false);
      }
    }
  }

  Future<void> _installSelectedMarketplaceSkills() async {
    final catalog = _skillMarketplaceCatalog;
    if (catalog == null || _selectedMarketplaceSkillPaths.isEmpty) {
      return;
    }
    setState(() {
      _skillMarketplaceBusy = true;
      _skillMarketplaceError = '';
    });
    try {
      final result = await widget.onInstallSkillMarketplaceSkills(
        repository: _skillMarketplaceRepositoryController.text.trim(),
        ref: _skillMarketplaceRefController.text.trim(),
        skills: _selectedMarketplaceSkillPaths.toList(),
      );
      await widget.onRefreshSkills();
      if (!mounted) {
        return;
      }
      setState(() => _selectedMarketplaceSkillPaths.clear());
      showTasteCodeToast(
        context,
        'Installed ${result.installed.length} skill${result.installed.length == 1 ? '' : 's'}',
      );
    } catch (error) {
      if (mounted) {
        setState(() => _skillMarketplaceError = error.toString());
      }
    } finally {
      if (mounted) {
        setState(() => _skillMarketplaceBusy = false);
      }
    }
  }

  Widget _buildMcpProvidersContent({required bool compact}) {
    final catalogLoading = _busyId == '__mcp_catalog__';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (_mcpDoctor != null) ...[
          _McpProviderReadinessBanner(doctor: _mcpDoctor!),
          SizedBox(height: compact ? 12 : 16),
        ],
        McpMarketplaceBeginnerView(
          compact: compact,
          templates: _mcpCatalogTemplates,
          providers: _mcpProviders,
          busyId: _busyId,
          loading: catalogLoading,
          error: _error ?? '',
          onConnect: (template) => unawaited(
            _openBeginnerMcpConnectDialog(template),
          ),
          onAdvanced: _openMcpAdvancedMenu,
          onLoadMarketplace: () =>
              unawaited(_loadMcpMarketplaceCatalogForView()),
        ),
        SizedBox(height: compact ? 18 : 24),
        _buildAdvancedMcpProviderList(compact: compact),
      ],
    );
  }

  Widget _buildAdvancedMcpProviderList({required bool compact}) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            const Expanded(
                child: _PluginSectionHeader(label: 'MCP Marketplace')),
            TextButton.icon(
              onPressed: _busyId == null
                  ? () => unawaited(_openMcpRawMarketplaceDialog())
                  : null,
              icon: const Icon(Icons.storefront_outlined, size: 16),
              label: const Text('Marketplace'),
            ),
          ],
        ),
        const SizedBox(height: 8),
        if (_busyId == '__mcp_providers__' && _mcpProviders.isEmpty)
          const Center(
            child: SizedBox(
              width: 26,
              height: 26,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          )
        else if (_mcpProviders.isEmpty)
          const _PluginEmptyState(label: 'No MCP providers configured.')
        else
          for (final provider in _mcpProviders) ...[
            _buildAdvancedMcpProviderCard(provider),
            SizedBox(height: compact ? 10 : 12),
          ],
      ],
    );
  }

  Widget _buildAdvancedMcpProviderCard(McpProviderItem provider) {
    final busy = _busyId == 'mcp-provider:${provider.id}' ||
        _busyId == 'mcp-provider-retry:${provider.id}' ||
        _busyId == 'mcp-provider-oauth:${provider.id}';
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: () => setState(() => _selectedMcpProviderId = provider.id),
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: context.tcPalette.panelSoft,
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: context.tcPalette.line),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _McpProviderStatusIcon(provider: provider, size: 28),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    provider.displayName,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    provider.runtimeName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      _McpProviderPill(
                        label: provider.active && provider.isReady
                            ? 'Ready'
                            : provider.isDisabled
                                ? 'Off'
                                : provider.isBlocked
                                    ? 'Blocked'
                                    : provider.status.trim().isEmpty
                                        ? 'Needs attention'
                                        : provider.status,
                        color: provider.isReady ? tcGreen : tcYellow,
                      ),
                      if (provider.needsSecrets)
                        const _McpProviderPill(
                          label: 'Needs secret',
                          color: tcYellow,
                        ),
                      _McpProviderPill(
                        label: _mcpProviderOriginLabel(provider.origin),
                        color: context.tcPalette.softGrey,
                      ),
                    ],
                  ),
                ],
              ),
            ),
            const SizedBox(width: 10),
            if (busy)
              const SizedBox(
                width: 22,
                height: 22,
                child: CircularProgressIndicator(strokeWidth: 2),
              )
            else
              Switch(
                value: provider.active,
                onChanged: _busyId == null
                    ? (_) => unawaited(_toggleMcpProvider(provider))
                    : null,
              ),
          ],
        ),
      ),
    );
  }

  Widget _buildMcpProviderDetailContent({
    required bool compact,
    required McpProviderItem provider,
  }) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Align(
          alignment: Alignment.centerLeft,
          child: _McpProviderBackButton(
            onTap: () => setState(() => _selectedMcpProviderId = ''),
          ),
        ),
        const SizedBox(height: 14),
        _McpProviderDetailHeader(
          provider: provider,
          diagnostic: _mcpDoctor?.diagnosticFor(provider),
          busyId: _busyId,
          onToggle: () => unawaited(_toggleMcpProvider(provider)),
          onRetry: () => unawaited(_retryMcpProvider(provider)),
          onOAuth: provider.usesOAuth
              ? () => unawaited(_beginMcpProviderOAuth(provider))
              : null,
        ),
        if (_error != null) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: _error!),
        ],
        const SizedBox(height: 16),
        _McpProviderDetailBody(
          provider: provider,
          diagnostic: _mcpDoctor?.diagnosticFor(provider),
          compact: compact,
          busyId: _busyId,
          onSetSecret: (secret) =>
              unawaited(_setMcpProviderSecret(provider, secret)),
          onSetApprovalPolicy: (policy) =>
              unawaited(_setMcpProviderApprovalPolicy(provider, policy)),
        ),
      ],
    );
  }

  Widget _buildSearchAndFilters({required bool compact}) {
    final searchField = SizedBox(
      height: 34,
      child: TextField(
        controller: _searchController,
        style: TextStyle(color: context.tcPalette.text, fontSize: 13),
        cursorColor: context.tcPalette.text,
        decoration: InputDecoration(
          hintText: 'Search plugins',
          hintStyle: const TextStyle(color: Color(0xff8f8f8f)),
          prefixIcon: const Icon(
            Icons.search,
            color: Color(0xff9a9a9a),
            size: 17,
          ),
          filled: true,
          fillColor: context.tcPalette.surface,
          contentPadding: const EdgeInsets.symmetric(vertical: 0),
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          enabledBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          focusedBorder: OutlineInputBorder(
            borderRadius: BorderRadius.circular(8),
            borderSide: BorderSide(color: context.tcPalette.muted),
          ),
        ),
      ),
    );
    final filters = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        PopupMenuButton<_PluginBuilderFilter>(
          tooltip: 'Filter builders',
          color: context.tcPalette.softGrey,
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
          color: context.tcPalette.softGrey,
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
              _PluginDetailMain(
                plugin: plugin,
                busyId: _busyId,
                onConnectOAuth: (server) =>
                    unawaited(_beginMcpOAuth(plugin, server)),
                onOpenMcpProvider: (server) =>
                    _openMcpProviderForPluginServer(plugin, server),
              ),
              const SizedBox(height: 14),
              _PluginDetailMeta(plugin: plugin),
            ],
          )
        else
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                flex: 3,
                child: _PluginDetailMain(
                  plugin: plugin,
                  busyId: _busyId,
                  onConnectOAuth: (server) =>
                      unawaited(_beginMcpOAuth(plugin, server)),
                  onOpenMcpProvider: (server) =>
                      _openMcpProviderForPluginServer(plugin, server),
                ),
              ),
              const SizedBox(width: 18),
              Expanded(flex: 2, child: _PluginDetailMeta(plugin: plugin)),
            ],
          ),
      ],
    );
  }
}
