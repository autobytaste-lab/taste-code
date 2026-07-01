part of '../tastecode_ui.dart';

class _ProviderManagerPage extends StatelessWidget {
  const _ProviderManagerPage({
    required this.settings,
    required this.secrets,
    required this.parseError,
    required this.saving,
    required this.onSave,
    required this.onFetchModels,
  });

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final String parseError;
  final bool saving;
  final Future<void> Function(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
    ActiveRuntimeSettings activeRuntime,
  ) onSave;
  final Future<List<String>> Function(RuntimeProviderModelFetchRequest request)
      onFetchModels;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final pageBackground = palette.darkPanels
        ? palette.conversationBackground
        : palette.subtleFill;
    return Material(
      color: pageBackground,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (parseError.trim().isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 12, 14, 0),
              child: _SettingsInlineMessage(
                icon: Icons.error_outline,
                text: 'Settings JSON parse error: $parseError',
                color: tcRed,
                copyable: true,
              ),
            ),
          Expanded(
            child: _ProviderSettingsPanel(
              settings: settings,
              secrets: secrets,
              saving: saving,
              disabled: parseError.trim().isNotEmpty,
              expand: true,
              providerListWidth: 320,
              onSave: onSave,
              onFetchModels: onFetchModels,
            ),
          ),
        ],
      ),
    );
  }
}

class _ProviderSettingsPanel extends StatefulWidget {
  const _ProviderSettingsPanel({
    required this.settings,
    required this.secrets,
    required this.saving,
    required this.disabled,
    required this.onSave,
    this.expand = false,
    this.providerListWidth = 238,
    this.onFetchModels,
  });

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final bool saving;
  final bool disabled;
  final bool expand;
  final double providerListWidth;
  final Future<void> Function(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
    ActiveRuntimeSettings activeRuntime,
  ) onSave;
  final Future<List<String>> Function(RuntimeProviderModelFetchRequest request)?
      onFetchModels;

  @override
  State<_ProviderSettingsPanel> createState() => _ProviderSettingsPanelState();
}

class _ProviderSettingsPanelState extends State<_ProviderSettingsPanel> {
  final _providerSearchController = TextEditingController();
  final _modelSearchController = TextEditingController();
  final _labelController = TextEditingController();
  final _baseUrlController = TextEditingController();
  final _apiKeyController = TextEditingController();
  final _priorityController = TextEditingController();

  late List<_ProviderDraft> _providers;
  late List<_ProviderModelDraft> _models;
  late List<_AgentRoleDraft> _roleDrafts;
  String _selectedProviderId = '';
  String _selectedType = 'openai-compatible';
  String _selectedAuth = 'api_key';
  String _selectedConversationDisplay = 'auto';
  bool _selectedEnabled = false;
  bool _selectedLocal = false;
  bool _dirty = false;
  bool _fetchingModels = false;
  bool _loadingSelectedProviderFields = false;
  String _selectedBrainTab = 'provider';
  String _modelFilter = 'all';
  String _lastAutoFetchKey = '';
  String? _localError;
  Timer? _modelFetchDebounce;

  @override
  void initState() {
    super.initState();
    _reloadDrafts(selectPreferred: true);
    _baseUrlController.addListener(_scheduleAutoFetchModels);
    _apiKeyController.addListener(_scheduleAutoFetchModels);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        _scheduleAutoFetchModels();
      }
    });
  }

  @override
  void didUpdateWidget(covariant _ProviderSettingsPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (!identical(oldWidget.settings, widget.settings) && !_dirty) {
      _reloadDrafts(selectPreferred: true);
    }
  }

  @override
  void dispose() {
    _modelFetchDebounce?.cancel();
    _baseUrlController.removeListener(_scheduleAutoFetchModels);
    _apiKeyController.removeListener(_scheduleAutoFetchModels);
    _providerSearchController.dispose();
    _modelSearchController.dispose();
    _labelController.dispose();
    _baseUrlController.dispose();
    _apiKeyController.dispose();
    _priorityController.dispose();
    super.dispose();
  }

  void _reloadDrafts({required bool selectPreferred}) {
    final parsed = _providerDraftsFromSettings(widget.settings, widget.secrets);
    _providers = parsed.providers;
    _models = parsed.models;
    _roleDrafts = _agentRoleDraftsFromRouting(
      widget.settings.agentModelRouting,
      models: _models,
    );
    if (selectPreferred || _selectedProviderId.isEmpty) {
      _selectedProviderId = _providers
          .firstWhere(
            (provider) => provider.enabled,
            orElse: () => _providers.first,
          )
          .id;
    } else if (!_providers
        .any((provider) => provider.id == _selectedProviderId)) {
      _selectedProviderId = _providers.first.id;
    }
    _loadSelectedProviderIntoFields();
    _dirty = false;
    _localError = null;
  }

  _ProviderDraft? get _selectedProvider {
    for (final provider in _providers) {
      if (provider.id == _selectedProviderId) {
        return provider;
      }
    }
    return _providers.isEmpty ? null : _providers.first;
  }

  void _loadSelectedProviderIntoFields() {
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    _loadingSelectedProviderFields = true;
    try {
      _labelController.text = provider.label;
      _baseUrlController.text = provider.baseUrl;
      _apiKeyController.clear();
      _priorityController.text =
          provider.priority == 0 ? '' : provider.priority.toString();
      _selectedType =
          provider.type.isEmpty ? 'openai-compatible' : provider.type;
      _selectedAuth = provider.auth.isEmpty ? 'api_key' : provider.auth;
      _selectedConversationDisplay =
          _normalizeProviderConversationDisplay(provider.conversationDisplay);
      _selectedEnabled = provider.enabled;
      _selectedLocal = provider.local;
    } finally {
      _loadingSelectedProviderFields = false;
    }
  }

  void _selectProvider(String providerId) {
    if (providerId == _selectedProviderId) {
      return;
    }
    setState(() {
      _selectedProviderId = providerId;
      _loadSelectedProviderIntoFields();
      _localError = null;
    });
    _scheduleAutoFetchModels();
  }

  void _applySelectedFieldChanges() {
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    final priorityText = _priorityController.text.trim();
    final parsedPriority =
        priorityText.isEmpty ? 0 : int.tryParse(priorityText);
    if (parsedPriority == null) {
      _localError = 'Provider priority must be an integer.';
      return;
    }
    final nextAPIKey = _apiKeyController.text.trim();
    provider
      ..label = _labelController.text.trim().isEmpty
          ? provider.id
          : _labelController.text.trim()
      ..type = _selectedType.trim()
      ..baseUrl = _baseUrlController.text.trim()
      ..apiKey = nextAPIKey
      ..auth = _selectedAuth.trim()
      ..conversationDisplay =
          _normalizeProviderConversationDisplay(_selectedConversationDisplay)
      ..enabled = _selectedEnabled
      ..local = _selectedLocal
      ..priority = parsedPriority;
    if (nextAPIKey.isNotEmpty) {
      provider.configured = true;
      provider.secretConfigured = true;
    }
    _localError = null;
  }

  Future<void> _save() async {
    _applySelectedFieldChanges();
    if (_localError != null) {
      setState(() {});
      return;
    }
    final activeRuntime = widget.settings.activeRuntime;
    final providers = <String, dynamic>{};
    for (final provider in _providers) {
      if (!provider.shouldPersist) {
        continue;
      }
      providers[provider.id] = provider.toJson();
    }
    final models = <String, dynamic>{};
    for (final model in _models) {
      if (model.model.trim().isEmpty || model.providerId.trim().isEmpty) {
        continue;
      }
      models[model.id] = model.toJson();
    }
    await widget.onSave(
      providers,
      models,
      _mergeAgentModelRouting(
        existing: widget.settings.agentModelRouting,
        drafts: _roleDrafts,
      ),
      activeRuntime,
    );
    if (!mounted) {
      return;
    }
    setState(() {
      _dirty = false;
      _apiKeyController.clear();
    });
  }

  void _markDirty() {
    if (!_dirty) {
      setState(() => _dirty = true);
    }
  }

  void _setRoleModelSelected(String role, String modelId, bool selected) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      if (selected) {
        if (!draft.modelEntryIds.contains(modelId)) {
          draft.modelEntryIds.add(modelId);
        }
      } else {
        draft.modelEntryIds.remove(modelId);
      }
      _dirty = true;
    });
  }

  void _setRolePrimaryModel(String role, String modelId) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      draft.modelEntryIds.remove(modelId);
      draft.modelEntryIds.insert(0, modelId);
      _dirty = true;
    });
  }

  void _addRoleFallbackModel(String role, String modelId) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      if (!draft.modelEntryIds.contains(modelId)) {
        draft.modelEntryIds.add(modelId);
        _dirty = true;
      }
    });
  }

  void _removeModelFromRole(String role, String modelId) {
    _setRoleModelSelected(role, modelId, false);
  }

  void _moveRoleModel(String role, int fromIndex, int toIndex) {
    setState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      if (fromIndex < 0 ||
          fromIndex >= draft.modelEntryIds.length ||
          toIndex < 0 ||
          toIndex >= draft.modelEntryIds.length ||
          fromIndex == toIndex) {
        return;
      }
      final modelId = draft.modelEntryIds.removeAt(fromIndex);
      draft.modelEntryIds.insert(toIndex, modelId);
      _dirty = true;
    });
  }

  String _roleHint(_AgentRoleDraft draft) {
    switch (draft.role) {
      case 'summary':
        return 'quick recaps';
      case 'research':
        return 'finding context';
      case 'plan':
        return 'steps and choices';
      case 'architecture':
        return 'system shape';
      case 'implement':
        return 'code changes';
      case 'qa':
        return 'tests and checks';
      case 'review':
        return 'careful review';
      case 'debug':
        return 'bug hunting';
      case 'docs':
        return 'writing help';
      case 'multimodal':
        return 'image work';
    }
    return 'agent work';
  }

  IconData _roleIcon(_AgentRoleDraft draft) {
    switch (draft.role) {
      case 'summary':
        return Icons.notes_rounded;
      case 'research':
        return Icons.travel_explore_rounded;
      case 'plan':
        return Icons.route_rounded;
      case 'architecture':
        return Icons.account_tree_rounded;
      case 'implement':
        return Icons.code_rounded;
      case 'qa':
        return Icons.fact_check_rounded;
      case 'review':
        return Icons.rate_review_rounded;
      case 'debug':
        return Icons.bug_report_rounded;
      case 'docs':
        return Icons.article_rounded;
      case 'multimodal':
        return Icons.image_search_rounded;
    }
    return Icons.psychology_alt_rounded;
  }

  List<_AgentRoleModelOption> _agentRoleOptionsFor(_AgentRoleDraft role) {
    return _agentRoleModelOptions(_providers, _models, role.modelEntryIds);
  }

  bool get _hasAssignableAgentBrainModel {
    for (final role in _roleDrafts) {
      if (_recommendedAgentBrainOption(role) != null) {
        return true;
      }
    }
    return false;
  }

  void _autoFillAgentBrains() {
    setState(() {
      var changed = false;
      for (final draft in _roleDrafts) {
        if (draft.modelEntryIds.isNotEmpty) {
          continue;
        }
        final recommended = _recommendedAgentBrainOption(draft);
        if (recommended == null) {
          continue;
        }
        draft.modelEntryIds.add(recommended.id);
        changed = true;
      }
      if (changed) {
        _dirty = true;
      }
    });
  }

  void _clearAgentBrains() {
    setState(() {
      var changed = false;
      for (final draft in _roleDrafts) {
        if (draft.modelEntryIds.isNotEmpty) {
          draft.modelEntryIds.clear();
          changed = true;
        }
      }
      if (changed) {
        _dirty = true;
      }
    });
  }

  _AgentRoleModelOption? _recommendedAgentBrainOption(_AgentRoleDraft draft) {
    final options = _agentRoleOptionsFor(draft);
    final exact = options.where(
      (option) =>
          option.enabled &&
          !option.missing &&
          _modelSupportsRole(option.id, draft.role),
    );
    if (exact.isNotEmpty) {
      return exact.first;
    }
    final enabled =
        options.where((option) => option.enabled && !option.missing);
    if (enabled.isNotEmpty) {
      return enabled.first;
    }
    return null;
  }

  bool _modelSupportsRole(String modelId, String role) {
    for (final model in _models) {
      if (model.id == modelId) {
        return model.responsibilities.contains(role) ||
            model.capabilities.contains(role);
      }
    }
    return false;
  }

  void _scheduleAutoFetchModels() {
    if (_loadingSelectedProviderFields || widget.onFetchModels == null) {
      return;
    }
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    final baseUrl = _baseUrlController.text.trim();
    if (!_providerBaseUrlCanFetch(baseUrl)) {
      return;
    }
    final key = _modelFetchKey(provider);
    if (key == _lastAutoFetchKey) {
      return;
    }
    _modelFetchDebounce?.cancel();
    _modelFetchDebounce = Timer(const Duration(milliseconds: 700), () {
      if (!mounted || key == _lastAutoFetchKey) {
        return;
      }
      unawaited(_fetchProviderModels(auto: true));
    });
  }

  String _modelFetchKey(_ProviderDraft provider) {
    return [
      provider.id,
      _selectedType.trim(),
      provider.openAIAPI,
      _selectedAuth.trim(),
      _apiKeyController.text.trim(),
      provider.oauthProvider,
      provider.oauthTokenEnv,
      provider.oauthTokenPath,
      _baseUrlController.text.trim(),
    ].join('\u0000');
  }

  Future<void> _fetchProviderModels({bool auto = false}) async {
    final provider = _selectedProvider;
    if (provider == null || _fetchingModels) {
      return;
    }
    _applySelectedFieldChanges();
    if (_localError != null) {
      if (!auto) {
        setState(() {});
      }
      return;
    }
    final baseUrl = _baseUrlController.text.trim();
    if (!_providerBaseUrlCanFetch(baseUrl)) {
      if (!auto) {
        _addDefaultModels();
      }
      return;
    }
    final fetch = widget.onFetchModels;
    if (fetch == null) {
      if (!auto) {
        _addDefaultModels();
      }
      return;
    }
    final key = _modelFetchKey(provider);
    setState(() {
      _fetchingModels = true;
      _localError = null;
      _lastAutoFetchKey = key;
    });
    try {
      final models = await fetch(RuntimeProviderModelFetchRequest(
        id: provider.id,
        type: _selectedType.trim(),
        baseUrl: baseUrl,
        openAIAPI: provider.openAIAPI,
        auth: _selectedAuth.trim(),
        apiKey: _apiKeyController.text.trim(),
        oauthProvider: provider.oauthProvider,
        oauthTokenEnv: provider.oauthTokenEnv,
        oauthTokenPath: provider.oauthTokenPath,
        model: _firstModelForProvider(provider.id),
      ));
      if (!mounted) {
        return;
      }
      _mergeFetchedModels(provider, models, auto: auto);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _localError = 'Fetch models failed: $error';
      });
    } finally {
      if (mounted) {
        setState(() => _fetchingModels = false);
      }
    }
  }

  String _firstModelForProvider(String providerId) {
    for (final model in _models) {
      if (model.providerId == providerId && model.model.trim().isNotEmpty) {
        return model.model.trim();
      }
    }
    final templates = _defaultModelTemplates(providerId);
    return templates.isEmpty ? '' : templates.first;
  }

  void _mergeFetchedModels(
    _ProviderDraft provider,
    List<String> fetchedModels, {
    required bool auto,
  }) {
    final normalized = fetchedModels
        .map((model) => model.trim())
        .where((model) => model.isNotEmpty)
        .toSet()
        .toList()
      ..sort();
    if (normalized.isEmpty) {
      setState(() {
        _localError =
            auto ? null : 'No models returned from ${provider.label}.';
      });
      return;
    }
    var added = 0;
    setState(() {
      for (final model in normalized) {
        final id = _stableModelEntryId(provider.id, model);
        if (_models.any((entry) => entry.id == id)) {
          continue;
        }
        _models.add(_ProviderModelDraft(
          id: id,
          providerId: provider.id,
          model: model,
          enabled: true,
          capabilities: const ['tool_call'],
          responsibilities: const [],
          contextWindow: 0,
          compactContextWindow: 0,
        ));
        added++;
      }
      _dirty = _dirty || added > 0;
      _localError =
          added == 0 && !auto ? 'Fetched models are already present.' : null;
    });
  }

  void _addDefaultModels() {
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    final templates = _defaultModelTemplates(provider.id);
    var added = 0;
    setState(() {
      for (final template in templates) {
        final id = _stableModelEntryId(provider.id, template);
        if (_models.any((model) => model.id == id)) {
          continue;
        }
        _models.add(_ProviderModelDraft(
          id: id,
          providerId: provider.id,
          model: template,
          enabled: false,
          capabilities: const ['tool_call'],
          responsibilities: const [],
          contextWindow: 0,
          compactContextWindow: 0,
        ));
        added++;
      }
      _dirty = _dirty || added > 0;
      _localError = added == 0 ? 'Default models are already present.' : null;
    });
  }

  Future<void> _showAddProviderDialog() async {
    final idController = TextEditingController();
    final labelController = TextEditingController();
    final baseUrlController =
        TextEditingController(text: 'http://localhost:1234/v1');
    var type = 'openai-compatible';
    var auth = 'none';
    final result = await showDialog<_ProviderDraft>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: StatefulBuilder(
          builder: (context, setLocalState) {
            return _SettingsModalScaffold(
              title: 'Add provider',
              subtitle: 'Register a local or compatible model provider.',
              icon: Icons.hub_outlined,
              actions: [
                TextButton(
                  onPressed: () => Navigator.of(context).pop(),
                  style: tcMiniTextButtonStyle(context),
                  child: const Text('Cancel'),
                ),
                FilledButton(
                  style: tcMiniFilledButtonStyle(context),
                  onPressed: () {
                    final id = _cleanProviderId(idController.text);
                    if (id.isEmpty) {
                      return;
                    }
                    Navigator.of(context).pop(_ProviderDraft(
                      id: id,
                      label: labelController.text.trim().isEmpty
                          ? id
                          : labelController.text.trim(),
                      type: type,
                      baseUrl: baseUrlController.text.trim(),
                      openAIAPI: type == 'openai-compatible' ? 'responses' : '',
                      conversationDisplay:
                          type == 'openai-compatible' ? 'lmstudio' : 'auto',
                      auth: auth,
                      apiKey: '',
                      oauthProvider: '',
                      oauthTokenEnv: '',
                      oauthTokenPath: '',
                      enabled: true,
                      configured: true,
                      local: type == 'openai-compatible',
                      priority: 0,
                      secretConfigured: false,
                      secretSource: '',
                    ));
                  },
                  child: const Text('Add'),
                ),
              ],
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  _providerDialogField('Provider ID', idController),
                  _providerDialogField('Display name', labelController),
                  DropdownButtonFormField<String>(
                    dropdownColor: context.tcPalette.surface,
                    isExpanded: true,
                    initialValue: type,
                    decoration: InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                    items: _providerTypeOptions
                        .map((value) => DropdownMenuItem(
                              value: value,
                              child:
                                  Text(value, overflow: TextOverflow.ellipsis),
                            ))
                        .toList(),
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() => type = value);
                    },
                  ),
                  const SizedBox(height: 7),
                  _providerDialogField('Base URL', baseUrlController),
                  DropdownButtonFormField<String>(
                    dropdownColor: context.tcPalette.surface,
                    isExpanded: true,
                    initialValue: auth,
                    decoration: InputDecoration(
                      labelText: 'Auth',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                    items: _providerAuthOptions
                        .map((value) => DropdownMenuItem(
                              value: value,
                              child:
                                  Text(value, overflow: TextOverflow.ellipsis),
                            ))
                        .toList(),
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() => auth = value);
                    },
                  ),
                ],
              ),
            );
          },
        ),
      ),
    );
    if (result == null || !mounted) {
      return;
    }
    if (_providers.any((provider) => provider.id == result.id)) {
      setState(() => _localError = '${result.id} already exists.');
      return;
    }
    setState(() {
      _providers.add(result);
      _selectedProviderId = result.id;
      _loadSelectedProviderIntoFields();
      _dirty = true;
      _localError = null;
    });
  }

  Future<void> _showAddModelDialog() async {
    final provider = _selectedProvider;
    if (provider == null) {
      return;
    }
    final modelController = TextEditingController();
    final contextController = TextEditingController();
    final compactContextController = TextEditingController();
    final result = await showDialog<_ProviderModelDraft>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: _SettingsModalScaffold(
          title: 'Add model',
          subtitle: 'Add a model ID for ${provider.label}.',
          icon: Icons.memory_outlined,
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              style: tcMiniTextButtonStyle(context),
              child: const Text('Cancel'),
            ),
            FilledButton(
              style: tcMiniFilledButtonStyle(context),
              onPressed: () {
                final model = modelController.text.trim();
                if (model.isEmpty) {
                  return;
                }
                final contextWindow =
                    int.tryParse(contextController.text.trim()) ?? 0;
                final compactContextWindow =
                    int.tryParse(compactContextController.text.trim()) ?? 0;
                if (contextWindow > 0 &&
                    compactContextWindow > 0 &&
                    compactContextWindow > contextWindow) {
                  setState(() {
                    _localError =
                        'Compact context window must be less than or equal to context window.';
                  });
                  return;
                }
                Navigator.of(context).pop(_ProviderModelDraft(
                  id: _stableModelEntryId(provider.id, model),
                  providerId: provider.id,
                  model: model,
                  enabled: true,
                  capabilities: const ['tool_call'],
                  responsibilities: const [],
                  contextWindow: contextWindow,
                  compactContextWindow: compactContextWindow,
                ));
              },
              child: const Text('Add'),
            ),
          ],
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              _providerDialogField('Model ID', modelController),
              _providerDialogField(
                'Context window',
                contextController,
                keyboardType: TextInputType.number,
              ),
              _providerDialogField(
                'Compact context window',
                compactContextController,
                keyboardType: TextInputType.number,
              ),
            ],
          ),
        ),
      ),
    );
    if (result == null || !mounted) {
      return;
    }
    if (_models.any((model) => model.id == result.id)) {
      setState(() => _localError = '${result.model} already exists.');
      return;
    }
    setState(() {
      _models.add(result);
      _dirty = true;
      _localError = null;
    });
  }

  Future<void> _showEditModelDialog(_ProviderModelDraft model) async {
    final contextController = TextEditingController(
      text: model.contextWindow > 0 ? model.contextWindow.toString() : '',
    );
    final compactContextController = TextEditingController(
      text: model.compactContextWindow > 0
          ? model.compactContextWindow.toString()
          : '',
    );
    final result = await showDialog<_ProviderModelDraft>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: _SettingsModalScaffold(
          title: 'Model config',
          subtitle: 'Tune the context budgets for this model.',
          icon: Icons.tune_outlined,
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              style: tcMiniTextButtonStyle(context),
              child: const Text('Cancel'),
            ),
            FilledButton(
              style: tcMiniFilledButtonStyle(context),
              onPressed: () {
                final contextWindow =
                    int.tryParse(contextController.text.trim()) ?? 0;
                final compactContextWindow =
                    int.tryParse(compactContextController.text.trim()) ?? 0;
                if (contextWindow > 0 &&
                    compactContextWindow > 0 &&
                    compactContextWindow > contextWindow) {
                  setState(() {
                    _localError =
                        'Compact context window must be less than or equal to context window.';
                  });
                  return;
                }
                Navigator.of(context).pop(_ProviderModelDraft(
                  id: model.id,
                  providerId: model.providerId,
                  model: model.model,
                  enabled: model.enabled,
                  capabilities: model.capabilities,
                  responsibilities: model.responsibilities,
                  contextWindow: contextWindow,
                  compactContextWindow: compactContextWindow,
                  supportedInferenceParameters:
                      model.supportedInferenceParameters,
                ));
              },
              child: const Text('Apply'),
            ),
          ],
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                model.model,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(height: 12),
              _providerDialogField(
                'Context window',
                contextController,
                keyboardType: TextInputType.number,
              ),
              _providerDialogField(
                'Compact context window',
                compactContextController,
                keyboardType: TextInputType.number,
              ),
              Text(
                'Compact context window is the effective budget used before compaction. Leave blank to use the full context window.',
                style: TextStyle(
                    color: context.tcPalette.muted, fontSize: 11, height: 1.25),
              ),
            ],
          ),
        ),
      ),
    );
    if (result == null || !mounted) {
      return;
    }
    final index = _models.indexWhere((entry) => entry.id == model.id);
    if (index < 0) {
      return;
    }
    setState(() {
      _models[index] = result;
      _dirty = true;
      _localError = null;
    });
  }

  @override
  Widget build(BuildContext context) {
    final query = _providerSearchController.text.trim().toLowerCase();
    final filtered = _providers
        .where((provider) =>
            query.isEmpty ||
            provider.label.toLowerCase().contains(query) ||
            provider.id.toLowerCase().contains(query) ||
            provider.type.toLowerCase().contains(query))
        .toList();
    final enabled = filtered.where((provider) => provider.enabled).toList();
    final disabled = filtered.where((provider) => !provider.enabled).toList();
    final provider = _selectedProvider;
    final body = LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 760;
        final providerWorkspace = LayoutBuilder(
          builder: (context, workspaceConstraints) {
            final narrow = workspaceConstraints.maxWidth < 680;
            if (narrow) {
              return Column(
                children: [
                  _buildProviderToolbar(),
                  SizedBox(
                    height: widget.expand ? 220 : 168,
                    child: _buildProviderList(enabled, disabled),
                  ),
                  Expanded(child: _buildProviderDetail(provider)),
                ],
              );
            }
            return Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Container(
                  width: widget.providerListWidth,
                  decoration: BoxDecoration(
                    color: context.tcPalette.sidebarBackground,
                    border: Border(
                      right: BorderSide(color: context.tcPalette.line),
                    ),
                  ),
                  child: Column(
                    children: [
                      _buildProviderToolbar(),
                      Expanded(child: _buildProviderList(enabled, disabled)),
                    ],
                  ),
                ),
                Expanded(child: _buildProviderDetail(provider)),
              ],
            );
          },
        );
        if (!widget.expand) {
          return SizedBox(height: 520, child: providerWorkspace);
        }
        final showingAgentBrains = _selectedBrainTab == 'agent_brains';
        final selectedWorkspace = showingAgentBrains
            ? _buildAgentBrainsWorkspace(compact: compact)
            : providerWorkspace;
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _buildBrainTopBar(),
            Expanded(
              child: Padding(
                padding: EdgeInsets.fromLTRB(
                  compact ? 8 : 16,
                  compact ? 8 : 12,
                  compact ? 8 : 16,
                  compact ? 10 : 14,
                ),
                child: Align(
                  alignment: Alignment.topCenter,
                  child: ConstrainedBox(
                    constraints: BoxConstraints(
                      maxWidth: showingAgentBrains ? 1180 : 1040,
                    ),
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(14),
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          color: showingAgentBrains
                              ? context.tcPalette.subtleFill
                              : context.tcPalette.surface
                                  .withValues(alpha: 0.58),
                          borderRadius: BorderRadius.circular(14),
                          border: showingAgentBrains
                              ? null
                              : Border.all(
                                  color: context.tcPalette.line
                                      .withValues(alpha: 0.46),
                                ),
                        ),
                        child: selectedWorkspace,
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ],
        );
      },
    );
    return body;
  }

  Widget _buildBrainTopBar() {
    return Container(
      height: 36,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.conversationBackground.withValues(alpha: 0.72),
        border: Border(
          bottom: BorderSide(
            color: context.tcPalette.line.withValues(alpha: 0.5),
          ),
        ),
      ),
      child: Row(
        children: [
          _BrainTabButton(
            key: const ValueKey('brain-tab-provider'),
            label: 'Providers',
            selected: _selectedBrainTab == 'provider',
            onTap: () {
              setState(() {
                _selectedBrainTab = 'provider';
              });
            },
          ),
          const SizedBox(width: 4),
          _BrainTabButton(
            key: const ValueKey('brain-tab-agent-brains'),
            label: 'Agent Brains',
            selected: _selectedBrainTab == 'agent_brains',
            onTap: () {
              setState(() {
                _selectedBrainTab = 'agent_brains';
              });
            },
          ),
        ],
      ),
    );
  }

  Widget _buildProviderToolbar() {
    return Container(
      height: 52,
      padding: const EdgeInsets.symmetric(horizontal: 14),
      decoration: BoxDecoration(
        border: Border(
          bottom: BorderSide(color: context.tcPalette.line),
        ),
      ),
      child: Row(
        children: [
          Expanded(
            child: TextField(
              controller: _providerSearchController,
              style: TextStyle(color: context.tcPalette.text, fontSize: 13),
              cursorColor: context.tcPalette.text,
              decoration: InputDecoration(
                isDense: true,
                border: InputBorder.none,
                prefixIcon: Icon(Icons.search,
                    size: 17, color: context.tcPalette.muted),
                prefixIconConstraints: const BoxConstraints(
                  minWidth: 30,
                  minHeight: 30,
                ),
                hintText: 'Search Providers...',
                hintStyle:
                    TextStyle(color: context.tcPalette.muted, fontSize: 13),
              ),
              onChanged: (_) => setState(() {}),
            ),
          ),
          _ProviderIconButton(
            tooltip: 'Add provider',
            icon: Icons.add,
            onPressed: widget.disabled || widget.saving
                ? null
                : _showAddProviderDialog,
          ),
        ],
      ),
    );
  }

  Widget _buildProviderList(
    List<_ProviderDraft> enabled,
    List<_ProviderDraft> disabled,
  ) {
    return ListView(
      padding: const EdgeInsets.fromLTRB(10, 12, 10, 14),
      children: [
        const _ProviderAllRow(),
        const SizedBox(height: 12),
        if (enabled.isNotEmpty) ...[
          const _ProviderGroupHeader(label: 'Enabled'),
          for (final provider in enabled) _providerListTile(provider),
        ],
        if (disabled.isNotEmpty) ...[
          const _ProviderGroupHeader(label: 'Disabled'),
          for (final provider in disabled) _providerListTile(provider),
        ],
        if (enabled.isEmpty && disabled.isEmpty)
          Padding(
            padding: const EdgeInsets.all(12),
            child: Text(
              'No providers match the search.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ),
      ],
    );
  }

  Widget _providerListTile(_ProviderDraft provider) {
    final selected = provider.id == _selectedProviderId;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: InkWell(
        key: ValueKey('provider-manager-provider-${provider.id}'),
        borderRadius: BorderRadius.circular(8),
        onTap: () => _selectProvider(provider.id),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 140),
          constraints: const BoxConstraints(minHeight: 40),
          padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
          decoration: BoxDecoration(
            color:
                selected ? context.tcPalette.selectedFill : Colors.transparent,
            borderRadius: BorderRadius.circular(8),
          ),
          child: Row(
            children: [
              _ProviderAvatar(provider: provider),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      provider.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: selected
                            ? context.tcPalette.text
                            : context.tcPalette.muted,
                        fontSize: 13,
                        fontWeight:
                            selected ? tcAppFontWeight : FontWeight.w400,
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 6),
              _ProviderCompactSwitch(
                value: provider.enabled,
                onChanged: widget.disabled || widget.saving
                    ? null
                    : (value) {
                        setState(() {
                          provider.enabled = value;
                          if (provider.id == _selectedProviderId) {
                            _selectedEnabled = value;
                          }
                          provider.configured = true;
                          _dirty = true;
                        });
                      },
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildAgentBrainsWorkspace({required bool compact}) {
    return Container(
      color: Colors.transparent,
      child: Column(
        children: [
          Expanded(
            child: ListView(
              key: const ValueKey('agent-brains-config-scroll'),
              padding: EdgeInsets.fromLTRB(
                compact ? 4 : 8,
                compact ? 4 : 8,
                compact ? 4 : 8,
                compact ? 8 : 10,
              ),
              children: [
                _buildAgentBrainsSection(),
              ],
            ),
          ),
          _buildSaveFooter(statusText: 'Unsaved brain changes'),
        ],
      ),
    );
  }

  Widget _buildProviderDetail(_ProviderDraft? provider) {
    if (provider == null) {
      return Center(
        child: Text(
          'Select a provider',
          style: TextStyle(color: context.tcPalette.muted, fontSize: 13),
        ),
      );
    }
    final models = _filteredModels(provider.id);
    final providerSecret = _providerSecretLabel(provider);
    return Container(
      color: context.tcPalette.appBackground,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(22, 16, 10, 13),
            child: Row(
              children: [
                Text(
                  provider.label.toUpperCase(),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 14,
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                ),
                const SizedBox(width: 12),
                _ProviderAvatar(provider: provider, large: true),
                const SizedBox(width: 6),
                Flexible(
                  child: Text(
                    _providerDisplayFamily(provider),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 14,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                const _ProviderHelpDot(),
              ],
            ),
          ),
          Divider(height: 1, color: context.tcPalette.line),
          Expanded(
            child: ListView(
              key: const ValueKey('provider-manager-model-list-scroll'),
              padding: const EdgeInsets.fromLTRB(22, 20, 22, 22),
              children: [
                _buildProviderForm(provider, providerSecret, models),
                const SizedBox(height: 26),
                _buildModelHeader(models.length),
                const SizedBox(height: 10),
                _buildModelTabs(models.length),
                const SizedBox(height: 10),
                if (models.isEmpty)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 12),
                    child: Center(
                      child: Text(
                        'No models configured for this provider.',
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 12),
                      ),
                    ),
                  )
                else
                  ..._buildModelGroups(models),
              ],
            ),
          ),
          _buildSaveFooter(),
        ],
      ),
    );
  }

  Widget _buildProviderForm(
    _ProviderDraft provider,
    String providerSecret,
    List<_ProviderModelDraft> models,
  ) {
    final connectivityModels = models.isEmpty
        ? _defaultModelTemplates(provider.id)
        : models.map((model) => model.model).toList();
    final selectedConnectivityModel = connectivityModels.isEmpty
        ? ''
        : connectivityModels.contains(_modelSearchController.text.trim())
            ? _modelSearchController.text.trim()
            : connectivityModels.first;
    return Column(
      children: [
        _providerConfigRow(
          title: 'API Key',
          subtitle:
              'Paste a provider key to use for model fetch and save it as the provider secret',
          control: _providerDarkTextField(
            _apiKeyController,
            hintText: provider.secretConfigured
                ? 'Saved secret configured — paste to replace'
                : 'sk-…',
            helper: providerSecret,
            obscureText: true,
            showVisibilityIcon: true,
          ),
        ),
        const SizedBox(height: 16),
        _providerConfigRow(
          title: 'API Proxy URL',
          subtitle: 'Must include http(s)://',
          control: _providerDarkTextField(
            _baseUrlController,
            hintText: provider.baseUrl.isEmpty
                ? 'https://api.${provider.id}.com'
                : provider.baseUrl,
          ),
        ),
        const SizedBox(height: 16),
        _providerConfigRow(
          title: 'Conversation Display',
          subtitle: 'Choose how streamed Responses events are grouped',
          control: _ProviderSegmentedControl(
            values: _providerConversationDisplayOptions,
            selected: _selectedConversationDisplay,
            labelFor: _providerConversationDisplayLabel,
            onSelected: widget.disabled || widget.saving
                ? null
                : (value) {
                    setState(() {
                      _selectedConversationDisplay =
                          _normalizeProviderConversationDisplay(value);
                      _applySelectedFieldChanges();
                      _dirty = true;
                    });
                  },
          ),
        ),
        const SizedBox(height: 16),
        _providerConfigRow(
          title: 'Connectivity Check',
          subtitle: 'Test if the API Key and proxy URL are correctly filled',
          control: Row(
            children: [
              Expanded(
                child: Container(
                  height: 28,
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  decoration: BoxDecoration(
                    color: context.tcPalette.softGrey,
                    borderRadius: BorderRadius.circular(7),
                  ),
                  child: DropdownButtonHideUnderline(
                    child: DropdownButton<String>(
                      dropdownColor: context.tcPalette.surface,
                      isExpanded: true,
                      value: selectedConnectivityModel.isEmpty
                          ? null
                          : selectedConnectivityModel,
                      hint: Text(
                        'Select model',
                        style: TextStyle(color: context.tcPalette.muted),
                      ),
                      icon: Icon(Icons.expand_more,
                          color: context.tcPalette.muted, size: 14),
                      style: TextStyle(
                          color: context.tcPalette.text, fontSize: 12),
                      items: connectivityModels
                          .map((model) => DropdownMenuItem(
                                value: model,
                                child: Text(
                                  model,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ))
                          .toList(),
                      onChanged: null,
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 8),
              SizedBox(
                height: 28,
                child: FilledButton(
                  onPressed: null,
                  style: FilledButton.styleFrom(
                    disabledBackgroundColor: context.tcPalette.softGrey,
                    disabledForegroundColor:
                        context.tcPalette.text.withValues(alpha: 0.85),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(7),
                    ),
                    padding: const EdgeInsets.symmetric(horizontal: 14),
                    minimumSize: Size.zero,
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    visualDensity: VisualDensity.compact,
                    textStyle: const TextStyle(
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  child: const Text('Check'),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 18),
        Center(
          child: Wrap(
            spacing: 6,
            alignment: WrapAlignment.center,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Icon(Icons.lock_outline,
                  size: 13, color: context.tcPalette.muted),
              Text(
                'Your key and proxy URL will be encrypted using',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
              const Text(
                'AES-GCM',
                style: TextStyle(color: Color(0xff58b7d9), fontSize: 11),
              ),
              Text(
                'encryption algorithm',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _providerConfigRow({
    required String title,
    required String subtitle,
    required Widget control,
  }) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 720;
        final label = Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              title,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(height: 3),
            Text(
              subtitle,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.2,
              ),
            ),
          ],
        );
        if (compact) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              label,
              const SizedBox(height: 8),
              control,
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            SizedBox(width: 280, child: label),
            Expanded(
              child: Align(
                alignment: Alignment.centerRight,
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 390),
                  child: control,
                ),
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _providerDarkTextField(
    TextEditingController controller, {
    required String hintText,
    String helper = '',
    bool obscureText = false,
    bool showVisibilityIcon = false,
  }) {
    return TextField(
      controller: controller,
      enabled: !widget.disabled && !widget.saving,
      obscureText: obscureText,
      enableSuggestions: !obscureText,
      autocorrect: !obscureText,
      style: TextStyle(color: context.tcPalette.text, fontSize: 13),
      cursorColor: context.tcPalette.text,
      decoration: InputDecoration(
        isDense: true,
        filled: true,
        fillColor: context.tcPalette.softGrey,
        hintText: hintText,
        hintStyle: TextStyle(color: context.tcPalette.muted),
        helperText: helper.trim().isEmpty ? null : helper,
        helperMaxLines: 2,
        helperStyle: TextStyle(color: context.tcPalette.muted, fontSize: 10),
        suffixIcon: showVisibilityIcon
            ? Icon(Icons.visibility_off_outlined,
                size: 14, color: context.tcPalette.muted)
            : null,
        suffixIconConstraints: showVisibilityIcon
            ? const BoxConstraints(minWidth: 32, minHeight: 32)
            : null,
        contentPadding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide.none,
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide.none,
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.selectedBorder),
        ),
      ),
      onChanged: (_) {
        _applySelectedFieldChanges();
        _markDirty();
      },
    );
  }

  Widget _buildAgentBrainsSection() {
    final disabled = widget.disabled || widget.saving;
    final configured =
        _roleDrafts.where((draft) => draft.modelEntryIds.isNotEmpty).length;
    final totalFallbacks = _roleDrafts.fold<int>(
      0,
      (count, draft) => count + draft.modelEntryIds.length,
    );
    final hasModels = _models.isNotEmpty;
    final canAutoFill = !disabled &&
        hasModels &&
        configured < _roleDrafts.length &&
        _hasAssignableAgentBrainModel;
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 760;
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Container(
              padding: EdgeInsets.fromLTRB(
                compact ? 12 : 16,
                12,
                compact ? 12 : 16,
                12,
              ),
              decoration: BoxDecoration(
                color: context.tcPalette.surface,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: context.tcPalette.line.withValues(alpha: 0.58),
                ),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          'Agent Brains',
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 14,
                            fontWeight: context.tcPalette.strongFontWeight,
                          ),
                        ),
                        const SizedBox(height: 3),
                        Text(
                          'Route each kind of work to a primary model and ordered fallbacks.',
                          maxLines: compact ? 2 : 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.muted,
                            fontSize: 11.5,
                            height: 1.25,
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 12),
                  if (!compact) ...[
                    _AgentBrainSummaryPill(
                      label: '$configured/${_roleDrafts.length} ready',
                      icon: Icons.task_alt_rounded,
                    ),
                    const SizedBox(width: 6),
                    _AgentBrainSummaryPill(
                      label: '$totalFallbacks assigned',
                      icon: Icons.layers_rounded,
                    ),
                    const SizedBox(width: 8),
                  ],
                  _ProviderActionButton(
                    tooltip: 'Choose recommended models for empty agents',
                    icon: Icons.auto_fix_high_rounded,
                    label: compact ? '' : 'Auto fill',
                    onPressed: canAutoFill ? _autoFillAgentBrains : null,
                  ),
                  const SizedBox(width: 6),
                  _ProviderActionButton(
                    tooltip: 'Clear all agent brain assignments',
                    icon: Icons.cleaning_services_rounded,
                    label: compact ? '' : 'Clear',
                    onPressed: !disabled && totalFallbacks > 0
                        ? _clearAgentBrains
                        : null,
                  ),
                ],
              ),
            ),
            if (compact) ...[
              const SizedBox(height: 8),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  _AgentBrainSummaryPill(
                    label: '$configured/${_roleDrafts.length} ready',
                    icon: Icons.task_alt_rounded,
                  ),
                  _AgentBrainSummaryPill(
                    label: '$totalFallbacks assigned',
                    icon: Icons.layers_rounded,
                  ),
                ],
              ),
            ],
            if (!hasModels) ...[
              const SizedBox(height: 10),
              _AgentBrainEmptyState(
                onProvidersTap: () =>
                    setState(() => _selectedBrainTab = 'provider'),
              ),
            ] else ...[
              const SizedBox(height: 10),
              Container(
                decoration: BoxDecoration(
                  color: context.tcPalette.surface,
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(
                    color: context.tcPalette.line.withValues(alpha: 0.58),
                  ),
                ),
                child: Column(
                  children: [
                    for (var index = 0; index < _roleDrafts.length; index++)
                      _buildAgentRoleRow(
                        _roleDrafts[index],
                        disabled: disabled,
                        showDivider: index != _roleDrafts.length - 1,
                      ),
                  ],
                ),
              ),
            ],
          ],
        );
      },
    );
  }

  Widget _buildAgentRoleRow(
    _AgentRoleDraft draft, {
    required bool disabled,
    required bool showDivider,
  }) {
    final options = _agentRoleOptionsFor(draft);
    final byId = {for (final option in options) option.id: option};
    final configured = draft.modelEntryIds.isNotEmpty;
    final primary = configured ? byId[draft.modelEntryIds.first] : null;
    final recommended = configured ? null : _recommendedAgentBrainOption(draft);
    return DecoratedBox(
      decoration: BoxDecoration(
        border: showDivider
            ? Border(
                bottom: BorderSide(
                  color: context.tcPalette.line.withValues(alpha: 0.46),
                ),
              )
            : null,
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 760;
          final content = compact
              ? Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _buildAgentRoleHeader(draft, configured: configured),
                    const SizedBox(height: 10),
                    _buildAgentPrimarySelector(
                      draft,
                      options: options,
                      primary: primary,
                      disabled: disabled,
                    ),
                    if (recommended != null) ...[
                      const SizedBox(height: 7),
                      _AgentBrainSuggestion(
                        label: recommended.label,
                        onTap: disabled
                            ? null
                            : () => _setRolePrimaryModel(
                                  draft.role,
                                  recommended.id,
                                ),
                      ),
                    ],
                    const SizedBox(height: 10),
                    _buildAgentFallbackPriorityList(
                      draft,
                      byId,
                      options: options,
                      disabled: disabled,
                    ),
                  ],
                )
              : Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(
                      width: 220,
                      child:
                          _buildAgentRoleHeader(draft, configured: configured),
                    ),
                    const SizedBox(width: 18),
                    Expanded(
                      flex: 5,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          _buildAgentPrimarySelector(
                            draft,
                            options: options,
                            primary: primary,
                            disabled: disabled,
                          ),
                          if (recommended != null) ...[
                            const SizedBox(height: 7),
                            _AgentBrainSuggestion(
                              label: recommended.label,
                              onTap: disabled
                                  ? null
                                  : () => _setRolePrimaryModel(
                                        draft.role,
                                        recommended.id,
                                      ),
                            ),
                          ],
                        ],
                      ),
                    ),
                    const SizedBox(width: 18),
                    Expanded(
                      flex: 6,
                      child: _buildAgentFallbackPriorityList(
                        draft,
                        byId,
                        options: options,
                        disabled: disabled,
                      ),
                    ),
                  ],
                );
          return AnimatedContainer(
            duration: const Duration(milliseconds: 140),
            padding: EdgeInsets.fromLTRB(
              compact ? 12 : 16,
              compact ? 12 : 14,
              compact ? 12 : 16,
              compact ? 12 : 14,
            ),
            color: configured
                ? context.tcPalette.selectedFill.withValues(alpha: 0.18)
                : Colors.transparent,
            child: content,
          );
        },
      ),
    );
  }

  Widget _buildAgentRoleHeader(
    _AgentRoleDraft draft, {
    required bool configured,
  }) {
    return Row(
      children: [
        Container(
          width: 28,
          height: 28,
          decoration: BoxDecoration(
            color: configured
                ? context.tcPalette.selectedFill.withValues(alpha: 0.82)
                : context.tcPalette.softGrey.withValues(alpha: 0.48),
            borderRadius: BorderRadius.circular(7),
          ),
          child: Icon(
            _roleIcon(draft),
            size: 15,
            color: configured
                ? context.tcPalette.rightPanelTabSelectedForeground
                : context.tcPalette.muted,
          ),
        ),
        const SizedBox(width: 9),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Flexible(
                    child: Text(
                      draft.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: context.tcPalette.strongFontWeight,
                      ),
                    ),
                  ),
                  const SizedBox(width: 7),
                  _AgentBrainCountBadge(count: draft.modelEntryIds.length),
                ],
              ),
              const SizedBox(height: 2),
              Text(
                _roleHint(draft),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: configured
                      ? context.tcPalette.text
                      : context.tcPalette.muted,
                  fontSize: 10.5,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  Widget _buildAgentPrimarySelector(
    _AgentRoleDraft draft, {
    required List<_AgentRoleModelOption> options,
    required _AgentRoleModelOption? primary,
    required bool disabled,
  }) {
    final enabled = !disabled && options.any((option) => !option.missing);
    return PopupMenuButton<String>(
      enabled: enabled,
      tooltip: enabled ? 'Choose primary model' : 'No model available',
      color: context.tcPalette.surface,
      position: PopupMenuPosition.under,
      onSelected: (modelId) => _setRolePrimaryModel(draft.role, modelId),
      itemBuilder: (context) => [
        for (final option in options)
          PopupMenuItem<String>(
            value: option.id,
            enabled: !disabled && !option.missing,
            child: _AgentBrainModelMenuItem(
              option: option,
              selected: primary?.id == option.id,
              badge: _modelSupportsRole(option.id, draft.role)
                  ? 'fit'
                  : option.enabled
                      ? ''
                      : option.disabledReason,
            ),
          ),
      ],
      child: Container(
        constraints: const BoxConstraints(minHeight: 44),
        padding: const EdgeInsets.fromLTRB(10, 7, 8, 7),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.42),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: primary == null
                ? context.tcPalette.line.withValues(alpha: 0.44)
                : context.tcPalette.selectedBorder.withValues(alpha: 0.34),
          ),
        ),
        child: Row(
          children: [
            Icon(
              primary == null
                  ? Icons.add_circle_outline_rounded
                  : Icons.smart_toy_rounded,
              size: 17,
              color: primary == null
                  ? context.tcPalette.muted
                  : context.tcPalette.rightPanelTabSelectedForeground,
            ),
            const SizedBox(width: 9),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Text(
                    primary?.label ?? 'Choose primary model',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: primary == null
                          ? context.tcPalette.muted
                          : context.tcPalette.text,
                      fontSize: 12,
                      fontWeight: context.tcPalette.strongFontWeight,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    primary == null
                        ? 'Starts here when this agent is selected.'
                        : 'Primary model for this agent.',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 10.5,
                    ),
                  ),
                ],
              ),
            ),
            Icon(
              Icons.expand_more_rounded,
              color: context.tcPalette.muted,
              size: 16,
            ),
            if (primary != null) ...[
              if (!primary.enabled || primary.missing) ...[
                const SizedBox(width: 6),
                Text(
                  primary.missing
                      ? 'missing'
                      : primary.disabledReason.isEmpty
                          ? 'off'
                          : primary.disabledReason,
                  style: TextStyle(
                    color: primary.missing ? tcRed : context.tcPalette.muted,
                    fontSize: 9,
                  ),
                ),
              ],
              const SizedBox(width: 2),
              _AgentBrainMiniIconButton(
                key: ValueKey(
                  'agent-role-remove-${draft.role}-${primary.id}',
                ),
                tooltip: 'Clear ${primary.label}',
                icon: Icons.close_rounded,
                onPressed: disabled
                    ? null
                    : () => _removeModelFromRole(draft.role, primary.id),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _buildAgentFallbackPriorityList(
    _AgentRoleDraft draft,
    Map<String, _AgentRoleModelOption> byId, {
    required List<_AgentRoleModelOption> options,
    required bool disabled,
  }) {
    final fallbackIds = draft.modelEntryIds.skip(1).toList();
    final availableFallbacks = options
        .where(
          (option) =>
              !option.missing && !draft.modelEntryIds.contains(option.id),
        )
        .toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Icon(Icons.low_priority_rounded,
                size: 13, color: context.tcPalette.muted),
            const SizedBox(width: 5),
            Text(
              'Fallbacks',
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 10.5,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                fallbackIds.isEmpty
                    ? 'optional backup models'
                    : 'used in order if needed',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
              ),
            ),
            _AgentBrainAddFallbackButton(
              key: ValueKey('agent-role-add-${draft.role}'),
              options: availableFallbacks,
              disabled: disabled || availableFallbacks.isEmpty,
              onSelected: (modelId) =>
                  _addRoleFallbackModel(draft.role, modelId),
            ),
          ],
        ),
        const SizedBox(height: 6),
        if (fallbackIds.isEmpty)
          const _AgentBrainPlaceholder()
        else
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              for (var index = 1; index < draft.modelEntryIds.length; index++)
                _buildAgentRoleModelChip(
                  draft,
                  index,
                  byId[draft.modelEntryIds[index]] ??
                      _AgentRoleModelOption(
                        id: draft.modelEntryIds[index],
                        label: 'Missing model: ${draft.modelEntryIds[index]}',
                        enabled: false,
                        missing: true,
                      ),
                  disabled: disabled,
                  canMoveUp: index > 0,
                  canMoveDown: index < draft.modelEntryIds.length - 1,
                ),
            ],
          ),
      ],
    );
  }

  Widget _buildAgentRoleModelChip(
    _AgentRoleDraft draft,
    int index,
    _AgentRoleModelOption option, {
    required bool disabled,
    required bool canMoveUp,
    required bool canMoveDown,
  }) {
    final textColor = option.missing
        ? tcRed
        : option.enabled
            ? context.tcPalette.text
            : context.tcPalette.muted;
    return Container(
      constraints: const BoxConstraints(maxWidth: 220),
      padding: const EdgeInsets.fromLTRB(6, 2, 1, 2),
      decoration: BoxDecoration(
        color: option.missing
            ? tcRed.withValues(alpha: 0.10)
            : context.tcPalette.softGrey.withValues(alpha: 0.42),
        borderRadius: BorderRadius.circular(7),
        border: Border.all(
          color: context.tcPalette.line.withValues(alpha: 0.24),
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 14,
            height: 14,
            decoration: BoxDecoration(
              color: context.tcPalette.elevatedPanel,
              shape: BoxShape.circle,
            ),
            child: Center(
              child: Text(
                '${index + 1}',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 9),
              ),
            ),
          ),
          const SizedBox(width: 4),
          Flexible(
            child: Text(
              option.label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: textColor, fontSize: 10),
            ),
          ),
          if (!option.enabled && !option.missing) ...[
            const SizedBox(width: 4),
            Text(
              option.disabledReason.isEmpty ? 'off' : option.disabledReason,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 9),
            ),
          ],
          _AgentBrainMiniIconButton(
            key: ValueKey('agent-role-move-up-${draft.role}-${option.id}'),
            tooltip: 'Move ${option.label} up',
            icon: Icons.keyboard_arrow_up_rounded,
            onPressed: disabled || !canMoveUp
                ? null
                : () => _moveRoleModel(draft.role, index, index - 1),
          ),
          _AgentBrainMiniIconButton(
            key: ValueKey('agent-role-move-down-${draft.role}-${option.id}'),
            tooltip: 'Move ${option.label} down',
            icon: Icons.keyboard_arrow_down_rounded,
            onPressed: disabled || !canMoveDown
                ? null
                : () => _moveRoleModel(draft.role, index, index + 1),
          ),
          _AgentBrainMiniIconButton(
            key: ValueKey('agent-role-remove-${draft.role}-${option.id}'),
            tooltip: 'Remove ${option.label}',
            icon: Icons.close_rounded,
            onPressed: disabled
                ? null
                : () => _removeModelFromRole(draft.role, option.id),
          ),
        ],
      ),
    );
  }

  Widget _buildModelHeader(int count) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 980;
        final title = Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              'Model List',
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 14,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(width: 8),
            Text(
              '$count models available',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ],
        );
        final actions = Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            SizedBox(
              width: compact ? 170 : 220,
              height: 28,
              child: TextField(
                controller: _modelSearchController,
                style: TextStyle(color: context.tcPalette.text, fontSize: 11),
                cursorColor: context.tcPalette.text,
                decoration: InputDecoration(
                  isDense: true,
                  filled: true,
                  fillColor: context.tcPalette.softGrey,
                  prefixIcon: Icon(Icons.search,
                      size: 14, color: context.tcPalette.muted),
                  prefixIconConstraints:
                      const BoxConstraints(minWidth: 30, minHeight: 28),
                  hintText: 'Search Models...',
                  hintStyle:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  contentPadding: const EdgeInsets.symmetric(vertical: 0),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(7),
                    borderSide: BorderSide.none,
                  ),
                ),
                onChanged: (_) => setState(() {}),
              ),
            ),
            const SizedBox(width: 8),
            _ProviderActionButton(
              tooltip: _fetchingModels ? 'Fetching models' : 'Fetch models',
              icon: _fetchingModels ? Icons.hourglass_empty : Icons.sync,
              label: compact ? '' : 'Fetch models',
              onPressed: widget.disabled || widget.saving || _fetchingModels
                  ? null
                  : () => unawaited(_fetchProviderModels()),
            ),
            _ProviderActionButton(
              tooltip: 'Add model',
              icon: Icons.add,
              onPressed:
                  widget.disabled || widget.saving ? null : _showAddModelDialog,
            ),
            const _ProviderActionButton(
              tooltip: 'More model actions',
              icon: Icons.more_vert,
              onPressed: null,
            ),
          ],
        );
        if (compact) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              title,
              const SizedBox(height: 8),
              actions,
            ],
          );
        }
        return Row(
          children: [
            title,
            const Spacer(),
            actions,
          ],
        );
      },
    );
  }

  Widget _buildModelTabs(int count) {
    return Row(
      children: [
        _ProviderModelTab(
          icon: Icons.grid_view_rounded,
          label: 'All ($count)',
          selected: _modelFilter == 'all',
          onTap: () => setState(() => _modelFilter = 'all'),
        ),
        const SizedBox(width: 18),
        _ProviderModelTab(
          icon: Icons.chat_bubble_outline,
          label: 'Chat ($count)',
          selected: _modelFilter == 'chat',
          onTap: () => setState(() => _modelFilter = 'chat'),
        ),
        const Spacer(),
        Icon(Icons.visibility_outlined,
            size: 15, color: context.tcPalette.muted),
        const SizedBox(width: 14),
        Icon(Icons.swap_vert, size: 16, color: context.tcPalette.muted),
      ],
    );
  }

  List<Widget> _buildModelGroups(List<_ProviderModelDraft> models) {
    final enabled = models.where((model) => model.enabled).toList();
    final disabled = models.where((model) => !model.enabled).toList();
    return [
      if (enabled.isNotEmpty) ...[
        const _ProviderGroupHeader(label: 'Enabled'),
        const SizedBox(height: 4),
        for (final model in enabled) _buildModelRow(model),
      ],
      if (disabled.isNotEmpty) ...[
        const SizedBox(height: 8),
        const _ProviderGroupHeader(label: 'Disabled'),
        const SizedBox(height: 4),
        for (final model in disabled) _buildModelRow(model),
      ],
    ];
  }

  Widget _buildModelRow(_ProviderModelDraft model) {
    final canEdit = !widget.disabled && !widget.saving;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Tooltip(
        message: canEdit
            ? 'Open model config'
            : 'Model config unavailable while settings are disabled',
        child: InkWell(
          key: ValueKey('provider-model-row-${model.id}'),
          borderRadius: BorderRadius.circular(10),
          onTap: canEdit ? () => unawaited(_showEditModelDialog(model)) : null,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
            child: Row(
              children: [
                const _ProviderModelAvatar(),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              _modelDisplayName(model.model),
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: context.tcPalette.text,
                                fontSize: 13,
                                fontWeight: tcAppFontWeight,
                              ),
                            ),
                          ),
                          const SizedBox(width: 7),
                          _ProviderModelIdChip(label: model.model),
                        ],
                      ),
                      const SizedBox(height: 4),
                      Text(
                        _modelMetaText(model),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: Color(0xffa0a0a4),
                          fontSize: 11,
                        ),
                      ),
                    ],
                  ),
                ),
                const SizedBox(width: 10),
                const _ProviderFeatureChip(icon: Icons.visibility_outlined),
                const SizedBox(width: 4),
                const _ProviderFeatureChip(
                  icon: Icons.build_outlined,
                  color: Color(0xff144d58),
                  iconColor: Color(0xff7ce8ff),
                ),
                const SizedBox(width: 4),
                _ProviderTextBadge(label: _modelContextLabel(model)),
                const SizedBox(width: 6),
                Icon(Icons.tune, size: 15, color: context.tcPalette.muted),
                const SizedBox(width: 8),
                GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: () {},
                  child: _ProviderCompactSwitch(
                    value: model.enabled,
                    onChanged: widget.disabled || widget.saving
                        ? null
                        : (value) => setState(() {
                              model.enabled = value;
                              _dirty = true;
                            }),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  List<_ProviderModelDraft> _filteredModels(String providerId) {
    final query = _modelSearchController.text.trim().toLowerCase();
    return _models.where((model) {
      if (model.providerId != providerId) {
        return false;
      }
      if (_modelFilter == 'chat' &&
          model.capabilities.isNotEmpty &&
          !model.capabilities.any((capability) =>
              capability.toLowerCase().contains('chat') ||
              capability.toLowerCase().contains('tool'))) {
        return false;
      }
      if (query.isNotEmpty &&
          !model.model.toLowerCase().contains(query) &&
          !model.id.toLowerCase().contains(query)) {
        return false;
      }
      return true;
    }).toList()
      ..sort((a, b) {
        if (a.enabled != b.enabled) {
          return a.enabled ? -1 : 1;
        }
        return a.model.compareTo(b.model);
      });
  }

  Widget _buildSaveFooter({String statusText = 'Unsaved provider changes'}) {
    return Container(
      padding: const EdgeInsets.fromLTRB(26, 10, 26, 12),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        border: Border(top: BorderSide(color: context.tcPalette.line)),
      ),
      child: Row(
        children: [
          if (_localError != null)
            Expanded(
              child: _SettingsInlineMessage(
                icon: Icons.error_outline,
                text: _localError!,
                color: tcRed,
                copyable: true,
              ),
            )
          else
            Expanded(
              child: Text(
                _dirty ? statusText : 'No unsaved changes',
                style: TextStyle(color: context.tcPalette.yellow, fontSize: 11),
              ),
            ),
          OutlinedButton.icon(
            onPressed: widget.disabled || widget.saving || !_dirty
                ? null
                : () {
                    setState(() => _reloadDrafts(selectPreferred: false));
                  },
            style: OutlinedButton.styleFrom(
              minimumSize: const Size(0, 30),
              padding: const EdgeInsets.symmetric(horizontal: 14),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              visualDensity: VisualDensity.compact,
              textStyle: const TextStyle(
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
            icon: const Icon(Icons.restore, size: 13),
            label: const Text('Revert'),
          ),
          const SizedBox(width: 8),
          FilledButton.icon(
            onPressed:
                widget.disabled || widget.saving || !_dirty ? null : _save,
            style: FilledButton.styleFrom(
              minimumSize: const Size(0, 30),
              padding: const EdgeInsets.symmetric(horizontal: 16),
              tapTargetSize: MaterialTapTargetSize.shrinkWrap,
              visualDensity: VisualDensity.compact,
              textStyle: const TextStyle(
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
            icon: Icon(
              widget.saving ? Icons.hourglass_empty : Icons.save_outlined,
              size: 13,
            ),
            label: Text(widget.saving ? 'Saving...' : 'Save providers'),
          ),
        ],
      ),
    );
  }

  String _providerSecretLabel(_ProviderDraft provider) {
    if (provider.secretConfigured) {
      final source = provider.secretSource.trim();
      return source.isEmpty
          ? 'Saved key configured.'
          : 'Saved key via $source.';
    }
    if (provider.auth == 'none' || provider.auth == 'oauth') {
      return 'No API key required for this auth mode.';
    }
    return 'No key configured yet.';
  }

  Widget _providerDialogField(
    String label,
    TextEditingController controller, {
    TextInputType? keyboardType,
  }) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: TextField(
        controller: controller,
        keyboardType: keyboardType,
        style: TextStyle(color: context.tcPalette.text),
        decoration: InputDecoration(
          labelText: label,
          labelStyle: TextStyle(color: context.tcPalette.muted),
          enabledBorder: OutlineInputBorder(
            borderSide: BorderSide(color: context.tcPalette.line),
          ),
          focusedBorder: OutlineInputBorder(
            borderSide: BorderSide(color: context.tcPalette.text),
          ),
        ),
      ),
    );
  }
}

class _BrainTabButton extends StatelessWidget {
  const _BrainTabButton({
    super.key,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: selected ? context.tcPalette.selectedFill : Colors.transparent,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 32,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10),
            child: Center(
              child: Text(
                label,
                style: TextStyle(
                  color: selected
                      ? context.tcPalette.text
                      : context.tcPalette.muted,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _AgentBrainSummaryPill extends StatelessWidget {
  const _AgentBrainSummaryPill({required this.label, required this.icon});

  final String label;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 22,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.62),
        borderRadius: BorderRadius.circular(6),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.42)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 12, color: context.tcPalette.muted),
          const SizedBox(width: 4),
          Text(
            label,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
          ),
        ],
      ),
    );
  }
}

class _AgentBrainCountBadge extends StatelessWidget {
  const _AgentBrainCountBadge({required this.count});

  final int count;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: count == 0
            ? context.tcPalette.softGrey.withValues(alpha: 0.58)
            : context.tcPalette.selectedFill,
        borderRadius: BorderRadius.circular(6),
        border: Border.all(
          color: count == 0
              ? context.tcPalette.line.withValues(alpha: 0.38)
              : context.tcPalette.selectedBorder,
        ),
      ),
      child: Center(
        child: Text(
          '$count',
          style: TextStyle(
            color:
                count == 0 ? context.tcPalette.muted : context.tcPalette.text,
            fontSize: 10,
            fontWeight: context.tcPalette.strongFontWeight,
          ),
        ),
      ),
    );
  }
}

class _AgentBrainSuggestion extends StatelessWidget {
  const _AgentBrainSuggestion({required this.label, required this.onTap});

  final String label;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.42),
          borderRadius: BorderRadius.circular(7),
          border: Border.all(
            color: context.tcPalette.line.withValues(alpha: 0.24),
          ),
        ),
        child: Row(
          children: [
            Icon(Icons.auto_awesome_rounded,
                size: 13, color: context.tcPalette.muted),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                'Suggested: $label',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 10.5,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AgentBrainModelMenuItem extends StatelessWidget {
  const _AgentBrainModelMenuItem({
    required this.option,
    required this.selected,
    required this.badge,
  });

  final _AgentRoleModelOption option;
  final bool selected;
  final String badge;

  @override
  Widget build(BuildContext context) {
    final color = option.missing
        ? tcRed
        : option.enabled
            ? context.tcPalette.text
            : context.tcPalette.muted;
    return Row(
      children: [
        Icon(
          selected ? Icons.radio_button_checked : Icons.radio_button_off,
          size: 16,
          color: selected
              ? context.tcPalette.rightPanelTabSelectedForeground
              : context.tcPalette.muted,
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            option.label,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: color, fontSize: 11),
          ),
        ),
        if (badge.isNotEmpty) ...[
          const SizedBox(width: 6),
          Text(
            badge,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 9),
          ),
        ],
      ],
    );
  }
}

class _AgentBrainAddFallbackButton extends StatelessWidget {
  const _AgentBrainAddFallbackButton({
    super.key,
    required this.options,
    required this.disabled,
    required this.onSelected,
  });

  final List<_AgentRoleModelOption> options;
  final bool disabled;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<String>(
      enabled: !disabled,
      tooltip: disabled ? 'No fallback models available' : 'Add fallback model',
      color: context.tcPalette.surface,
      position: PopupMenuPosition.under,
      onSelected: onSelected,
      itemBuilder: (context) => [
        for (final option in options)
          PopupMenuItem<String>(
            value: option.id,
            enabled: option.enabled,
            child: _AgentBrainModelMenuItem(
              option: option,
              selected: false,
              badge: option.enabled ? '' : option.disabledReason,
            ),
          ),
      ],
      child: Container(
        height: 23,
        padding: const EdgeInsets.symmetric(horizontal: 7),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey.withValues(alpha: 0.50),
          borderRadius: BorderRadius.circular(6),
          border: Border.all(
            color: context.tcPalette.line.withValues(alpha: 0.30),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.add_rounded,
              size: 13,
              color: disabled
                  ? context.tcPalette.muted.withValues(alpha: 0.40)
                  : context.tcPalette.muted,
            ),
            const SizedBox(width: 3),
            Text(
              'Add',
              style: TextStyle(
                color: disabled
                    ? context.tcPalette.muted.withValues(alpha: 0.40)
                    : context.tcPalette.muted,
                fontSize: 10,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _AgentBrainMiniIconButton extends StatelessWidget {
  const _AgentBrainMiniIconButton({
    super.key,
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onPressed,
        child: SizedBox(
          width: 18,
          height: 18,
          child: Icon(
            icon,
            size: 13,
            color: enabled
                ? context.tcPalette.muted
                : context.tcPalette.muted.withValues(alpha: 0.36),
          ),
        ),
      ),
    );
  }
}

class _AgentBrainPlaceholder extends StatelessWidget {
  const _AgentBrainPlaceholder();

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 23,
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey.withValues(alpha: 0.30),
        borderRadius: BorderRadius.circular(6),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.26)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.add_circle_outline_rounded,
              size: 13, color: context.tcPalette.muted),
          const SizedBox(width: 5),
          Text(
            'No fallback set',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
          ),
        ],
      ),
    );
  }
}

class _AgentBrainEmptyState extends StatelessWidget {
  const _AgentBrainEmptyState({required this.onProvidersTap});

  final VoidCallback onProvidersTap;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(12, 14, 12, 14),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(8),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.58)),
      ),
      child: Row(
        children: [
          Icon(Icons.inventory_2_outlined,
              size: 18, color: context.tcPalette.muted),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              'Fetch or add provider models before assigning agent brains.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ),
          _ProviderActionButton(
            tooltip: 'Open Providers',
            icon: Icons.arrow_back_rounded,
            label: 'Providers',
            onPressed: onProvidersTap,
          ),
        ],
      ),
    );
  }
}

class _ProviderGroupHeader extends StatelessWidget {
  const _ProviderGroupHeader({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 5, 12, 3),
      child: Text(
        label,
        style: TextStyle(
          color: context.tcPalette.muted,
          fontSize: 11,
          fontWeight: tcAppFontWeight,
        ),
      ),
    );
  }
}

class _ProviderIconButton extends StatelessWidget {
  const _ProviderIconButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: IconButton(
        onPressed: onPressed,
        visualDensity: VisualDensity.compact,
        icon: Icon(icon, size: 15),
        color: context.tcPalette.muted,
      ),
    );
  }
}

class _ProviderAllRow extends StatelessWidget {
  const _ProviderAllRow();

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        children: [
          Icon(Icons.inventory_2_outlined,
              size: 16, color: context.tcPalette.muted),
          const SizedBox(width: 10),
          Text(
            'All',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 13),
          ),
        ],
      ),
    );
  }
}

class _ProviderHelpDot extends StatelessWidget {
  const _ProviderHelpDot();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 18,
      height: 18,
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey,
        shape: BoxShape.circle,
      ),
      child: Center(
        child: Text(
          '?',
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 10,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _ProviderActionButton extends StatelessWidget {
  const _ProviderActionButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
    this.label = '',
  });

  final String tooltip;
  final IconData icon;
  final String label;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final disabled = onPressed == null;
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(6),
        onTap: onPressed,
        child: Container(
          height: 26,
          padding: EdgeInsets.symmetric(horizontal: label.isEmpty ? 7 : 8),
          decoration: BoxDecoration(
            color: context.tcPalette.softGrey,
            borderRadius: BorderRadius.circular(6),
            border: Border.all(color: context.tcPalette.line),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(icon,
                  size: 13,
                  color: disabled
                      ? context.tcPalette.muted.withValues(alpha: 0.55)
                      : context.tcPalette.text),
              if (label.isNotEmpty) ...[
                const SizedBox(width: 6),
                Text(
                  label,
                  style: TextStyle(
                    color: disabled
                        ? context.tcPalette.muted.withValues(alpha: 0.55)
                        : context.tcPalette.text,
                    fontSize: 11,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _ProviderModelTab extends StatelessWidget {
  const _ProviderModelTab({
    required this.icon,
    required this.label,
    required this.selected,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.only(bottom: 7),
        child: DecoratedBox(
          decoration: BoxDecoration(
            border: Border(
              bottom: BorderSide(
                color: selected ? context.tcPalette.text : Colors.transparent,
                width: 2,
              ),
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 7),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon,
                    size: 15,
                    color: selected
                        ? context.tcPalette.text
                        : context.tcPalette.muted),
                const SizedBox(width: 8),
                Text(
                  label,
                  style: TextStyle(
                    color: selected
                        ? context.tcPalette.text
                        : context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: selected ? tcAppFontWeight : FontWeight.w400,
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

class _ProviderModelAvatar extends StatelessWidget {
  const _ProviderModelAvatar();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 28,
      height: 28,
      decoration: const BoxDecoration(
        color: Color(0xffd57952),
        shape: BoxShape.circle,
      ),
      child: const Center(
        child: Icon(Icons.auto_awesome, size: 15, color: Colors.white),
      ),
    );
  }
}

class _ProviderCompactSwitch extends StatelessWidget {
  const _ProviderCompactSwitch({
    required this.value,
    required this.onChanged,
  });

  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final disabled = onChanged == null;
    final trackColor =
        value ? context.tcPalette.text : context.tcPalette.softGrey;
    final thumbColor = value
        ? context.tcPalette.appBackground
        : context.tcPalette.muted.withValues(alpha: 0.72);
    return Semantics(
      toggled: value,
      enabled: !disabled,
      button: true,
      child: Tooltip(
        message: value ? 'Enabled' : 'Disabled',
        child: InkWell(
          borderRadius: BorderRadius.circular(999),
          onTap: disabled ? null : () => onChanged!(!value),
          child: Opacity(
            opacity: disabled ? 0.55 : 1,
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 140),
              curve: Curves.easeOut,
              width: 26,
              height: 14,
              padding: const EdgeInsets.all(2),
              decoration: BoxDecoration(
                color: trackColor,
                borderRadius: BorderRadius.circular(999),
              ),
              child: AnimatedAlign(
                duration: const Duration(milliseconds: 140),
                curve: Curves.easeOut,
                alignment: value ? Alignment.centerRight : Alignment.centerLeft,
                child: Container(
                  width: 10,
                  height: 10,
                  decoration: BoxDecoration(
                    color: thumbColor,
                    shape: BoxShape.circle,
                    border: Border.all(
                      color:
                          value ? Colors.transparent : context.tcPalette.line,
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _ProviderSegmentedControl extends StatelessWidget {
  const _ProviderSegmentedControl({
    required this.values,
    required this.selected,
    required this.labelFor,
    required this.onSelected,
  });

  final List<String> values;
  final String selected;
  final String Function(String value) labelFor;
  final ValueChanged<String>? onSelected;

  @override
  Widget build(BuildContext context) {
    final disabled = onSelected == null;
    return Container(
      height: 32,
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        children: [
          for (final value in values) ...[
            Expanded(
              child: InkWell(
                borderRadius: BorderRadius.circular(6),
                onTap: disabled ? null : () => onSelected!(value),
                child: AnimatedContainer(
                  duration: const Duration(milliseconds: 130),
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: value == selected
                        ? context.tcPalette.selectedFill
                        : Colors.transparent,
                    borderRadius: BorderRadius.circular(6),
                  ),
                  child: Text(
                    labelFor(value),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: disabled
                          ? context.tcPalette.muted.withValues(alpha: 0.55)
                          : value == selected
                              ? context.tcPalette.text
                              : context.tcPalette.muted,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
              ),
            ),
            if (value != values.last) const SizedBox(width: 3),
          ],
        ],
      ),
    );
  }
}

class _ProviderModelIdChip extends StatelessWidget {
  const _ProviderModelIdChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: 190),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
        decoration: BoxDecoration(
          color: context.tcPalette.softGrey,
          borderRadius: BorderRadius.circular(5),
        ),
        child: Text(
          label,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
        ),
      ),
    );
  }
}

class _ProviderFeatureChip extends StatelessWidget {
  const _ProviderFeatureChip({
    required this.icon,
    this.color = const Color(0xff314d08),
    this.iconColor = const Color(0xffb8ff3f),
  });

  final IconData icon;
  final Color color;
  final Color iconColor;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 21,
      height: 19,
      decoration: BoxDecoration(
        color: color,
        borderRadius: BorderRadius.circular(5),
      ),
      child: Icon(icon, size: 12, color: iconColor),
    );
  }
}

class _ProviderTextBadge extends StatelessWidget {
  const _ProviderTextBadge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 19,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: context.tcPalette.softGrey,
        borderRadius: BorderRadius.circular(5),
      ),
      alignment: Alignment.center,
      child: Text(
        label,
        style: TextStyle(color: context.tcPalette.muted, fontSize: 10),
      ),
    );
  }
}

class _ProviderAvatar extends StatelessWidget {
  const _ProviderAvatar({required this.provider, this.large = false});

  final _ProviderDraft provider;
  final bool large;

  @override
  Widget build(BuildContext context) {
    final size = large ? 28.0 : 22.0;
    final color = _providerBrandColor(provider.id);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: large ? color : color.withValues(alpha: 0.92),
        borderRadius: BorderRadius.circular(large ? 999 : 6),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Center(
        child: provider.id == 'anthropic' || large
            ? Icon(Icons.auto_awesome,
                size: large ? 15 : 13, color: Colors.white)
            : Text(
                _firstProviderLetter(provider.label),
                style: TextStyle(
                  color: Colors.white,
                  fontSize: large ? 12 : 10,
                  fontWeight: tcAppFontWeight,
                ),
              ),
      ),
    );
  }
}

const _curatedAgentRoles = <String>[
  'research',
  'plan',
  'architecture',
  'implement',
  'qa',
  'review',
  'debug',
  'summary',
  'docs',
  'multimodal',
];

const _curatedAgentRoleLabels = <String, String>{
  'research': 'Research',
  'plan': 'Plan',
  'architecture': 'Architecture',
  'implement': 'Implement',
  'qa': 'QA',
  'review': 'Review',
  'debug': 'Debug',
  'summary': 'Summary',
  'docs': 'Docs',
  'multimodal': 'Multimodal',
};

class _AgentRoleDraft {
  _AgentRoleDraft({required this.role, required List<String> modelEntryIds})
      : modelEntryIds = List<String>.from(modelEntryIds);

  final String role;
  final List<String> modelEntryIds;

  String get label =>
      _curatedAgentRoleLabels[role] ?? _titleFromProviderId(role);
}

class _AgentRoleModelOption {
  const _AgentRoleModelOption({
    required this.id,
    required this.label,
    required this.enabled,
    required this.missing,
    this.disabledReason = '',
  });

  final String id;
  final String label;
  final bool enabled;
  final bool missing;
  final String disabledReason;
}

class _ProviderSettingsDrafts {
  _ProviderSettingsDrafts({required this.providers, required this.models});

  final List<_ProviderDraft> providers;
  final List<_ProviderModelDraft> models;
}

class _ProviderDraft {
  _ProviderDraft({
    required this.id,
    required this.label,
    required this.type,
    required this.baseUrl,
    required this.openAIAPI,
    required this.conversationDisplay,
    required this.auth,
    required this.apiKey,
    required this.oauthProvider,
    required this.oauthTokenEnv,
    required this.oauthTokenPath,
    required this.enabled,
    required this.configured,
    required this.local,
    required this.priority,
    required this.secretConfigured,
    required this.secretSource,
  });

  final String id;
  String label;
  String type;
  String baseUrl;
  String openAIAPI;
  String conversationDisplay;
  String auth;
  String apiKey;
  String oauthProvider;
  String oauthTokenEnv;
  String oauthTokenPath;
  bool enabled;
  bool configured;
  bool local;
  int priority;
  bool secretConfigured;
  String secretSource;

  bool get shouldPersist =>
      configured || enabled || _defaultProviderTemplateIds.contains(id);

  Color get statusColor {
    if (!enabled) {
      return tcMuted;
    }
    if (auth == 'none' || auth == 'oauth' || secretConfigured) {
      return tcGreen;
    }
    return tcYellow;
  }

  Map<String, dynamic> toJson() {
    final out = <String, dynamic>{
      'type': type,
      'enabled': enabled,
    };
    if (baseUrl.trim().isNotEmpty) {
      out['baseURL'] = baseUrl.trim();
    }
    if (openAIAPI.trim().isNotEmpty) {
      out['openAIAPI'] = openAIAPI.trim();
    }
    final display = _normalizeProviderConversationDisplay(conversationDisplay);
    if (display.isNotEmpty) {
      out['conversationDisplay'] = display;
    }
    if (auth.trim().isNotEmpty) {
      out['auth'] = auth.trim();
    }
    if (apiKey.trim().isNotEmpty) {
      out['apiKey'] = apiKey.trim();
    }
    if (oauthProvider.trim().isNotEmpty) {
      out['oauthProvider'] = oauthProvider.trim();
    }
    if (oauthTokenEnv.trim().isNotEmpty) {
      out['oauthTokenEnv'] = oauthTokenEnv.trim();
    }
    if (oauthTokenPath.trim().isNotEmpty) {
      out['oauthTokenPath'] = oauthTokenPath.trim();
    }
    if (local) {
      out['local'] = true;
    }
    if (priority != 0) {
      out['priority'] = priority;
    }
    return out;
  }
}

class _ProviderModelDraft {
  _ProviderModelDraft({
    required this.id,
    required this.providerId,
    required this.model,
    required this.enabled,
    required this.capabilities,
    required this.responsibilities,
    required this.contextWindow,
    required this.compactContextWindow,
    this.supportedInferenceParameters = const <String>[],
  });

  final String id;
  final String providerId;
  final String model;
  bool enabled;
  final List<String> capabilities;
  final List<String> responsibilities;
  final int contextWindow;
  final int compactContextWindow;
  final List<String> supportedInferenceParameters;

  Map<String, dynamic> toJson() {
    final out = <String, dynamic>{
      'provider': providerId,
      'model': model,
      'enabled': enabled,
    };
    if (capabilities.isNotEmpty) {
      out['capabilities'] = capabilities;
    }
    if (responsibilities.isNotEmpty) {
      out['responsibilities'] = responsibilities;
    }
    if (contextWindow > 0) {
      out['contextWindow'] = contextWindow;
    }
    if (compactContextWindow > 0) {
      out['compactContextWindow'] = compactContextWindow;
    }
    if (supportedInferenceParameters.isNotEmpty) {
      out['supportedInferenceParameters'] = supportedInferenceParameters;
    }
    return out;
  }
}

const _providerTypeOptions = [
  'anthropic',
  'openai',
  'openai-compatible',
  'vllm',
  'vmlx',
  'codex',
  'xai',
  'dashscope',
  'deepseek',
  'zai',
];

const _defaultProviderTemplateIds = {
  'anthropic',
  'openai',
  'codex',
  'local',
  'vllm',
  'vmlx',
  'xai',
  'dashscope',
  'deepseek',
  'zai',
};

const _providerAuthOptions = [
  'api_key',
  'none',
  'oauth',
  'default',
];

const _providerConversationDisplayOptions = [
  'auto',
  'codex',
  'lmstudio',
  'vllm',
];

_ProviderSettingsDrafts _providerDraftsFromSettings(
  WorkspaceSettingsBody settings,
  Map<String, SettingsSecretState> secrets,
) {
  final providerMap = settings.providers;
  final providers = <String, _ProviderDraft>{};
  void addTemplate(_ProviderDraft draft) {
    providers[draft.id] = draft;
  }

  addTemplate(_ProviderDraft(
    id: 'anthropic',
    label: 'Anthropic',
    type: 'anthropic',
    baseUrl: 'https://api.anthropic.com',
    openAIAPI: '',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 90,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'openai',
    label: 'OpenAI',
    type: 'openai',
    baseUrl: 'https://api.openai.com/v1',
    openAIAPI: 'responses',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 80,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'codex',
    label: 'Codex OAuth',
    type: 'openai',
    baseUrl: 'https://chatgpt.com/backend-api/codex',
    openAIAPI: 'responses',
    conversationDisplay: 'codex',
    auth: 'oauth',
    apiKey: '',
    oauthProvider: 'codex',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 75,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'local',
    label: 'Local OpenAI',
    type: 'openai-compatible',
    baseUrl: 'http://localhost:1234/v1',
    openAIAPI: 'responses',
    conversationDisplay: 'lmstudio',
    auth: 'none',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 70,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'vllm',
    label: 'vLLM',
    type: 'vllm',
    baseUrl: 'http://localhost:8000/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'vllm',
    auth: 'none',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 68,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'vmlx',
    label: 'vMLX',
    type: 'vmlx',
    baseUrl: 'http://localhost:8000/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'lmstudio',
    auth: 'none',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 65,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'xai',
    label: 'xAI',
    type: 'xai',
    baseUrl: 'https://api.x.ai/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 60,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'dashscope',
    label: 'DashScope',
    type: 'dashscope',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 55,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'deepseek',
    label: 'DeepSeek',
    type: 'deepseek',
    baseUrl: 'https://api.deepseek.com/v1',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 50,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'zai',
    label: 'Z.ai',
    type: 'zai',
    baseUrl: 'https://api.z.ai/api/paas/v4',
    openAIAPI: 'chat_completions',
    conversationDisplay: 'codex',
    auth: 'api_key',
    apiKey: '',
    oauthProvider: '',
    oauthTokenEnv: '',
    oauthTokenPath: '',
    enabled: false,
    configured: false,
    local: false,
    priority: 45,
    secretConfigured: false,
    secretSource: '',
  ));

  for (final entry in providerMap.entries) {
    final id = entry.key.trim();
    if (id.isEmpty) {
      continue;
    }
    final raw = _providerJsonMap(entry.value);
    final existing = providers[id];
    final secret = secrets['providers.$id.apiKey'];
    providers[id] = _ProviderDraft(
      id: id,
      label: existing?.label ?? _titleFromProviderId(id),
      type: _providerString(
        raw['type'],
        fallback: existing?.type ?? 'openai-compatible',
      ),
      baseUrl: _providerString(
        raw['baseURL'] ?? raw['baseUrl'] ?? raw['base_url'],
        fallback: existing?.baseUrl ?? '',
      ),
      openAIAPI: _providerString(
        raw['openAIAPI'] ?? raw['openaiAPI'] ?? raw['openai_api'] ?? raw['api'],
        fallback: existing?.openAIAPI ?? '',
      ),
      conversationDisplay: _normalizeProviderConversationDisplay(
        _providerString(
          raw['conversationDisplay'] ??
              raw['conversation_display'] ??
              raw['chatDisplay'] ??
              raw['chat_display'],
          fallback: existing?.conversationDisplay ?? 'auto',
        ),
      ),
      auth: _providerString(raw['auth'], fallback: existing?.auth ?? 'api_key'),
      apiKey: '',
      oauthProvider: _providerString(
        raw['oauthProvider'] ?? raw['oauth_provider'],
        fallback: existing?.oauthProvider ?? '',
      ),
      oauthTokenEnv: _providerString(
        raw['oauthTokenEnv'] ?? raw['oauth_token_env'],
        fallback: existing?.oauthTokenEnv ?? '',
      ),
      oauthTokenPath: _providerString(
        raw['oauthTokenPath'] ?? raw['oauth_token_path'],
        fallback: existing?.oauthTokenPath ?? '',
      ),
      enabled:
          raw.containsKey('enabled') ? _providerBool(raw['enabled']) : true,
      configured: true,
      local: raw.containsKey('local')
          ? _providerBool(raw['local'])
          : (existing?.local ?? false),
      priority:
          _providerInt(raw['priority'], fallback: existing?.priority ?? 0),
      secretConfigured: secret?.configured ?? false,
      secretSource: secret?.source ?? '',
    );
  }

  final models = <_ProviderModelDraft>[];
  for (final entry in settings.models.entries) {
    final id = entry.key.trim();
    final raw = _providerJsonMap(entry.value);
    final model = _providerString(raw['model']);
    final provider = _providerString(raw['provider']);
    if (id.isEmpty || model.isEmpty || provider.isEmpty) {
      continue;
    }
    models.add(_ProviderModelDraft(
      id: id,
      providerId: provider,
      model: model,
      enabled:
          raw.containsKey('enabled') ? _providerBool(raw['enabled']) : true,
      capabilities: _providerStringList(raw['capabilities']),
      responsibilities: _providerStringList(raw['responsibilities']),
      contextWindow: _providerFirstInt(raw, const [
        'contextWindow',
        'context_window',
        'maxContextWindow',
        'max_context_window',
        'maximumContextWindow',
        'maximum_context_window',
        'maximumContextSize',
        'maximum_context_size',
      ]),
      compactContextWindow: _providerFirstInt(raw, const [
        'compactContextWindow',
        'compact_context_window',
        'effectiveContextWindow',
        'effective_context_window',
      ]),
      supportedInferenceParameters: supportedInferenceParametersFromJsonValue(
        raw['supportedInferenceParameters'] ??
            raw['supported_inference_parameters'] ??
            raw['inferenceParameters'] ??
            raw['inference_parameters'],
      ),
    ));
  }

  final providerList = providers.values.toList()
    ..sort((a, b) {
      if (a.enabled != b.enabled) {
        return a.enabled ? -1 : 1;
      }
      final priority = b.priority.compareTo(a.priority);
      if (priority != 0) {
        return priority;
      }
      return a.label.compareTo(b.label);
    });
  models.sort((a, b) => a.model.compareTo(b.model));
  return _ProviderSettingsDrafts(providers: providerList, models: models);
}

List<_AgentRoleDraft> _agentRoleDraftsFromRouting(
  Map<String, dynamic> routing, {
  List<_ProviderModelDraft> models = const [],
}) {
  final responsibilities = _providerJsonMap(routing['responsibilities']);
  final legacyRoles = _providerJsonMap(routing['roles']);
  return _curatedAgentRoles
      .map(
        (role) => _AgentRoleDraft(
          role: role,
          modelEntryIds: _agentRoleModelEntryIdsForRoutingRole(
            role: role,
            responsibilities: responsibilities,
            legacyRoles: legacyRoles,
            models: models,
          ),
        ),
      )
      .toList();
}

List<String> _agentRoleModelEntryIdsForRoutingRole({
  required String role,
  required Map<String, dynamic> responsibilities,
  required Map<String, dynamic> legacyRoles,
  required List<_ProviderModelDraft> models,
}) {
  final values = _providerStringList(responsibilities[role]);
  if (values.isNotEmpty) {
    return values;
  }
  final legacy = _providerJsonMap(legacyRoles[role]);
  if (legacy.isEmpty) {
    return const [];
  }
  final providerId = _providerString(legacy['provider']);
  final modelName = _providerString(legacy['model']);
  if (providerId.isEmpty || modelName.isEmpty) {
    return const [];
  }
  final model = _modelEntryForProviderModel(models, providerId, modelName);
  return [model?.id ?? _stableModelEntryId(providerId, modelName)];
}

_ProviderModelDraft? _modelEntryForProviderModel(
  List<_ProviderModelDraft> models,
  String providerId,
  String modelName,
) {
  final provider = providerId.trim();
  final model = modelName.trim();
  for (final entry in models) {
    if (entry.providerId == provider && entry.model == model) {
      return entry;
    }
  }
  return null;
}

Map<String, dynamic> _mergeAgentModelRouting({
  required Map<String, dynamic> existing,
  required List<_AgentRoleDraft> drafts,
}) {
  final merged = Map<String, dynamic>.from(existing);
  final existingResponsibilities =
      _providerJsonMap(existing['responsibilities']);
  final responsibilities = <String, dynamic>{};

  for (final entry in existingResponsibilities.entries) {
    if (!_curatedAgentRoles.contains(entry.key)) {
      final values = _providerStringList(entry.value);
      if (values.isNotEmpty) {
        responsibilities[entry.key] = values;
      }
    }
  }

  var hasManaged = false;
  for (final draft in drafts) {
    final seen = <String>{};
    final values = <String>[];
    for (final id in draft.modelEntryIds) {
      final trimmed = id.trim();
      if (trimmed.isEmpty || !seen.add(trimmed)) {
        continue;
      }
      values.add(trimmed);
    }
    if (values.isNotEmpty) {
      hasManaged = true;
      responsibilities[draft.role] = values;
    }
  }

  if (responsibilities.isEmpty) {
    merged.remove('responsibilities');
  } else {
    merged['responsibilities'] = responsibilities;
  }

  if (hasManaged) {
    merged['enabled'] = true;
  } else if (responsibilities.isEmpty) {
    merged['enabled'] = false;
  }
  return merged;
}

String _agentRoleProviderLabel(String providerId, String? configuredLabel) {
  switch (providerId) {
    case 'local':
      return 'Local';
    default:
      final label = configuredLabel?.trim() ?? '';
      return label.isEmpty ? _titleFromProviderId(providerId) : label;
  }
}

List<_AgentRoleModelOption> _agentRoleModelOptions(
  List<_ProviderDraft> providers,
  List<_ProviderModelDraft> models,
  List<String> selectedIds,
) {
  final providerLabels = {
    for (final provider in providers) provider.id: provider.label,
  };
  final providerEnabled = {
    for (final provider in providers) provider.id: provider.enabled,
  };
  final options = <_AgentRoleModelOption>[
    for (final model in models)
      _AgentRoleModelOption(
        id: model.id,
        label:
            '${_agentRoleProviderLabel(model.providerId, providerLabels[model.providerId])} · ${model.model}',
        enabled: model.enabled && (providerEnabled[model.providerId] ?? true),
        missing: false,
        disabledReason: !(providerEnabled[model.providerId] ?? true)
            ? 'provider off'
            : model.enabled
                ? ''
                : 'off',
      ),
  ];
  final known = options.map((option) => option.id).toSet();
  for (final id in selectedIds) {
    if (!known.contains(id)) {
      options.add(_AgentRoleModelOption(
        id: id,
        label: 'Missing model: $id',
        enabled: false,
        missing: true,
      ));
    }
  }
  options.sort((a, b) {
    if (a.missing != b.missing) {
      return a.missing ? -1 : 1;
    }
    if (a.enabled != b.enabled) {
      return a.enabled ? -1 : 1;
    }
    return a.label.compareTo(b.label);
  });
  return options;
}

List<String> _defaultModelTemplates(String providerId) {
  switch (providerId) {
    case 'anthropic':
      return const ['claude-sonnet-4', 'claude-opus-4', 'claude-haiku-4'];
    case 'openai':
      return const ['gpt-5.4', 'gpt-5.4-mini'];
    case 'codex':
      return const ['gpt-5.4', 'gpt-5.4-mini'];
    case 'local':
      return const ['qwopus3.6-27b-v1-preview', 'llama-local'];
    case 'vmlx':
      return const ['local', 'mlx-community/Qwen3-8B-4bit'];
    case 'xai':
      return const ['grok-4', 'grok-code'];
    case 'dashscope':
      return const ['qwen-plus', 'qwen-coder-plus'];
    case 'deepseek':
      return const ['deepseek-chat', 'deepseek-reasoner'];
    case 'zai':
      return const ['glm-4.5', 'glm-4.5-air'];
    default:
      return const ['model-name'];
  }
}

String _providerDisplayFamily(_ProviderDraft provider) {
  switch (provider.id) {
    case 'anthropic':
      return 'Claude';
    case 'openai':
      return 'ChatGPT';
    case 'codex':
      return 'Codex';
    case 'xai':
      return 'Grok';
    case 'dashscope':
      return 'Qwen';
    case 'deepseek':
      return 'DeepSeek';
    case 'zai':
      return 'GLM';
    case 'vmlx':
      return 'MLX';
    default:
      return _titleFromProviderId(provider.type);
  }
}

Color _providerBrandColor(String providerId) {
  switch (providerId) {
    case 'anthropic':
      return const Color(0xffd57952);
    case 'openai':
      return const Color(0xff111111);
    case 'google':
      return const Color(0xff4285f4);
    case 'local':
      return const Color(0xff4f78ff);
    case 'vmlx':
      return const Color(0xff24a37a);
    case 'xai':
      return const Color(0xff1f1f1f);
    case 'dashscope':
      return const Color(0xff5b6cff);
    case 'deepseek':
      return const Color(0xff2563eb);
    case 'zai':
      return const Color(0xff7c3aed);
    case 'codex':
      return const Color(0xff10a37f);
    default:
      return const Color(0xff5267f5);
  }
}

String _modelDisplayName(String model) {
  final lower = model.toLowerCase();
  if (lower.contains('claude-opus')) {
    return 'Claude Opus ${_modelVersionSuffix(model)}';
  }
  if (lower.contains('claude-sonnet')) {
    return 'Claude Sonnet ${_modelVersionSuffix(model)}';
  }
  if (lower.contains('claude-haiku')) {
    return 'Claude Haiku ${_modelVersionSuffix(model)}';
  }
  if (lower.startsWith('gpt-')) {
    return model.toUpperCase();
  }
  return _titleFromProviderId(model);
}

String _modelVersionSuffix(String model) {
  final match = RegExp(r'(\d+(?:[-.]\d+)*)').firstMatch(model);
  if (match == null) {
    return '';
  }
  return match.group(1)!.replaceAll('-', '.');
}

String _modelMetaText(_ProviderModelDraft model) {
  final windows = <String>[];
  if (model.contextWindow > 0) {
    windows.add('Context ${model.contextWindow}');
  }
  if (model.compactContextWindow > 0) {
    windows.add('Compact ${model.compactContextWindow}');
  }
  final released = windows.isEmpty ? 'Configured model' : windows.join(' · ');
  final capability = model.capabilities.isEmpty
      ? 'Chat'
      : model.capabilities.take(2).join(' · ');
  return '$released · $capability';
}

String _modelContextLabel(_ProviderModelDraft model) {
  final effective = model.compactContextWindow > 0
      ? model.compactContextWindow
      : model.contextWindow;
  if (effective >= 1000000) {
    return '${effective ~/ 1000000}M';
  }
  if (effective >= 1000) {
    return '${effective ~/ 1000}K';
  }
  return effective > 0 ? effective.toString() : '1M';
}

String _stableModelEntryId(String providerId, String model) {
  final raw = '${providerId.trim()}-${model.trim()}'.toLowerCase();
  final cleaned = raw
      .replaceAll(RegExp(r'[^a-z0-9]+'), '-')
      .replaceAll(RegExp(r'-+'), '-')
      .replaceAll(RegExp(r'^-|-$'), '');
  return cleaned.isEmpty ? 'model' : cleaned;
}

String _cleanProviderId(String value) {
  return value
      .trim()
      .toLowerCase()
      .replaceAll(RegExp(r'[^a-z0-9_-]+'), '-')
      .replaceAll(RegExp(r'-+'), '-')
      .replaceAll(RegExp(r'^-|-$'), '');
}

String _titleFromProviderId(String value) {
  final words = value
      .trim()
      .split(RegExp(r'[-_\s]+'))
      .where((word) => word.isNotEmpty)
      .map(_capitalizeProviderWord)
      .toList();
  return words.isEmpty ? value : words.join(' ');
}

String _firstProviderLetter(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return '?';
  }
  return trimmed.substring(0, 1).toUpperCase();
}

String _capitalizeProviderWord(String value) {
  if (value.isEmpty) {
    return value;
  }
  return value.substring(0, 1).toUpperCase() + value.substring(1);
}

bool _providerBaseUrlCanFetch(String value) {
  final uri = Uri.tryParse(value.trim());
  return uri != null &&
      (uri.scheme == 'http' || uri.scheme == 'https') &&
      uri.host.trim().isNotEmpty;
}

Map<String, dynamic> _providerJsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return {
      for (final entry in value.entries) entry.key.toString(): entry.value,
    };
  }
  return const {};
}

String _providerString(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  if (value is String) {
    return value;
  }
  return value.toString();
}

String _normalizeProviderConversationDisplay(String value) {
  switch (
      conversationDisplayModeValue(normalizeConversationDisplayMode(value))) {
    case 'codex':
      return 'codex';
    case 'lmstudio':
      return 'lmstudio';
    case 'vllm':
      return 'vllm';
    default:
      return 'auto';
  }
}

String _providerConversationDisplayLabel(String value) {
  switch (_normalizeProviderConversationDisplay(value)) {
    case 'codex':
      return 'Codex';
    case 'lmstudio':
      return 'LM Studio';
    case 'vllm':
      return 'vLLM';
    default:
      return 'Auto';
  }
}

bool _providerBool(Object? value, {bool fallback = false}) {
  if (value is bool) {
    return value;
  }
  if (value is String) {
    final lower = value.trim().toLowerCase();
    if (lower == 'true') {
      return true;
    }
    if (lower == 'false') {
      return false;
    }
  }
  return fallback;
}

int _providerInt(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.round();
  }
  if (value is String) {
    return int.tryParse(value.trim()) ?? fallback;
  }
  return fallback;
}

int _providerFirstInt(
  Map<String, dynamic> raw,
  List<String> keys, {
  int fallback = 0,
}) {
  for (final key in keys) {
    if (raw.containsKey(key)) {
      return _providerInt(raw[key], fallback: fallback);
    }
  }
  return fallback;
}

List<String> _providerStringList(Object? value) {
  if (value is List) {
    return value
        .map((item) => item.toString().trim())
        .where((item) => item.isNotEmpty)
        .toList();
  }
  if (value is String && value.trim().isNotEmpty) {
    return [value.trim()];
  }
  return const [];
}
