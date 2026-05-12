part of '../tastecode_ui.dart';

class _ProviderSettingsPanel extends StatefulWidget {
  const _ProviderSettingsPanel({
    required this.settings,
    required this.secrets,
    required this.saving,
    required this.disabled,
    required this.onSave,
  });

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final bool saving;
  final bool disabled;
  final Future<void> Function(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
  ) onSave;

  @override
  State<_ProviderSettingsPanel> createState() => _ProviderSettingsPanelState();
}

class _ProviderSettingsPanelState extends State<_ProviderSettingsPanel> {
  final _providerSearchController = TextEditingController();
  final _modelSearchController = TextEditingController();
  final _labelController = TextEditingController();
  final _baseUrlController = TextEditingController();
  final _apiKeyEnvController = TextEditingController();
  final _apiKeyController = TextEditingController();
  final _priorityController = TextEditingController();

  late List<_ProviderDraft> _providers;
  late List<_ProviderModelDraft> _models;
  String _selectedProviderId = '';
  String _selectedType = 'openai-compatible';
  String _selectedAuth = 'api_key';
  bool _selectedEnabled = false;
  bool _selectedLocal = false;
  bool _dirty = false;
  final String _modelFilter = 'all';
  String? _localError;

  @override
  void initState() {
    super.initState();
    _reloadDrafts(selectPreferred: true);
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
    _providerSearchController.dispose();
    _modelSearchController.dispose();
    _labelController.dispose();
    _baseUrlController.dispose();
    _apiKeyEnvController.dispose();
    _apiKeyController.dispose();
    _priorityController.dispose();
    super.dispose();
  }

  void _reloadDrafts({required bool selectPreferred}) {
    final parsed = _providerDraftsFromSettings(widget.settings, widget.secrets);
    _providers = parsed.providers;
    _models = parsed.models;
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
    _labelController.text = provider.label;
    _baseUrlController.text = provider.baseUrl;
    _apiKeyEnvController.text = provider.apiKeyEnv;
    _apiKeyController.clear();
    _priorityController.text =
        provider.priority == 0 ? '' : provider.priority.toString();
    _selectedType = provider.type.isEmpty ? 'openai-compatible' : provider.type;
    _selectedAuth = provider.auth.isEmpty ? 'api_key' : provider.auth;
    _selectedEnabled = provider.enabled;
    _selectedLocal = provider.local;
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
    provider
      ..label = _labelController.text.trim().isEmpty
          ? provider.id
          : _labelController.text.trim()
      ..type = _selectedType.trim()
      ..baseUrl = _baseUrlController.text.trim()
      ..apiKeyEnv = _apiKeyEnvController.text.trim()
      ..auth = _selectedAuth.trim()
      ..enabled = _selectedEnabled
      ..local = _selectedLocal
      ..priority = parsedPriority;
    _localError = null;
  }

  Future<void> _save() async {
    _applySelectedFieldChanges();
    if (_localError != null) {
      setState(() {});
      return;
    }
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
    await widget.onSave(providers, models);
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

  void _toggleProviderEnabled(bool value) {
    setState(() {
      _selectedEnabled = value;
      final provider = _selectedProvider;
      if (provider != null) {
        provider.enabled = value;
        provider.configured = true;
      }
      _dirty = true;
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
      builder: (context) => StatefulBuilder(
        builder: (context, setLocalState) {
          return AlertDialog(
            backgroundColor: tcSurface,
            title: const Text('Add provider', style: TextStyle(color: tcText)),
            content: SizedBox(
              width: 420,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  _providerDialogField('Provider ID', idController),
                  _providerDialogField('Display name', labelController),
                  DropdownButtonFormField<String>(
                    dropdownColor: tcSurface,
                    isExpanded: true,
                    initialValue: type,
                    decoration: const InputDecoration(
                      labelText: 'Type',
                      labelStyle: TextStyle(color: tcMuted),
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
                  const SizedBox(height: 10),
                  _providerDialogField('Base URL', baseUrlController),
                  DropdownButtonFormField<String>(
                    dropdownColor: tcSurface,
                    isExpanded: true,
                    initialValue: auth,
                    decoration: const InputDecoration(
                      labelText: 'Auth',
                      labelStyle: TextStyle(color: tcMuted),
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
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: const Text('Cancel'),
              ),
              FilledButton(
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
                    auth: auth,
                    apiKeyEnv: '',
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
          );
        },
      ),
    ).whenComplete(() {
      idController.dispose();
      labelController.dispose();
      baseUrlController.dispose();
    });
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
    final result = await showDialog<_ProviderModelDraft>(
      context: context,
      builder: (context) => AlertDialog(
        backgroundColor: tcSurface,
        title: const Text('Add model', style: TextStyle(color: tcText)),
        content: SizedBox(
          width: 420,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              _providerDialogField('Model ID', modelController),
              _providerDialogField(
                'Context window',
                contextController,
                keyboardType: TextInputType.number,
              ),
            ],
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () {
              final model = modelController.text.trim();
              if (model.isEmpty) {
                return;
              }
              Navigator.of(context).pop(_ProviderModelDraft(
                id: _stableModelEntryId(provider.id, model),
                providerId: provider.id,
                model: model,
                enabled: true,
                capabilities: const ['tool_call'],
                responsibilities: const [],
                contextWindow: int.tryParse(contextController.text.trim()) ?? 0,
              ));
            },
            child: const Text('Add'),
          ),
        ],
      ),
    ).whenComplete(() {
      modelController.dispose();
      contextController.dispose();
    });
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
    return SizedBox(
      height: 520,
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 680;
          if (compact) {
            return Column(
              children: [
                _buildProviderToolbar(),
                const SizedBox(height: 10),
                SizedBox(
                  height: 168,
                  child: _buildProviderList(enabled, disabled),
                ),
                const SizedBox(height: 12),
                Expanded(child: _buildProviderDetail(provider)),
              ],
            );
          }
          return Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(
                width: 238,
                child: Column(
                  children: [
                    _buildProviderToolbar(),
                    const SizedBox(height: 10),
                    Expanded(child: _buildProviderList(enabled, disabled)),
                  ],
                ),
              ),
              const VerticalDivider(width: 18, color: tcLine),
              Expanded(child: _buildProviderDetail(provider)),
            ],
          );
        },
      ),
    );
  }

  Widget _buildProviderToolbar() {
    return Row(
      children: [
        Expanded(
          child: TextField(
            controller: _providerSearchController,
            style: const TextStyle(color: tcText, fontSize: 12),
            decoration: const InputDecoration(
              isDense: true,
              prefixIcon: Icon(Icons.search, size: 16, color: tcMuted),
              hintText: 'Search providers',
              hintStyle: TextStyle(color: tcMuted),
              enabledBorder: OutlineInputBorder(
                borderSide: BorderSide(color: tcLine),
              ),
              focusedBorder: OutlineInputBorder(
                borderSide: BorderSide(color: tcBlue),
              ),
            ),
            onChanged: (_) => setState(() {}),
          ),
        ),
        const SizedBox(width: 8),
        _ProviderIconButton(
          tooltip: 'Add provider',
          icon: Icons.add,
          onPressed:
              widget.disabled || widget.saving ? null : _showAddProviderDialog,
        ),
      ],
    );
  }

  Widget _buildProviderList(
    List<_ProviderDraft> enabled,
    List<_ProviderDraft> disabled,
  ) {
    return Container(
      decoration: BoxDecoration(
        border: Border.all(color: tcLine.withValues(alpha: 0.65)),
        borderRadius: BorderRadius.circular(10),
      ),
      child: ListView(
        padding: const EdgeInsets.symmetric(vertical: 8),
        children: [
          if (enabled.isNotEmpty) ...[
            const _ProviderGroupHeader(label: 'Enabled'),
            for (final provider in enabled) _providerListTile(provider),
          ],
          if (disabled.isNotEmpty) ...[
            const _ProviderGroupHeader(label: 'Disabled'),
            for (final provider in disabled) _providerListTile(provider),
          ],
          if (enabled.isEmpty && disabled.isEmpty)
            const Padding(
              padding: EdgeInsets.all(12),
              child: Text(
                'No providers match the search.',
                style: TextStyle(color: tcMuted, fontSize: 12),
              ),
            ),
        ],
      ),
    );
  }

  Widget _providerListTile(_ProviderDraft provider) {
    final selected = provider.id == _selectedProviderId;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 2),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: () => _selectProvider(provider.id),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 140),
          padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 8),
          decoration: BoxDecoration(
            color:
                selected ? tcBlue.withValues(alpha: 0.12) : Colors.transparent,
            borderRadius: BorderRadius.circular(8),
            border: Border.all(
              color: selected
                  ? tcBlue.withValues(alpha: 0.38)
                  : Colors.transparent,
            ),
          ),
          child: Row(
            children: [
              _ProviderAvatar(provider: provider),
              const SizedBox(width: 9),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      provider.label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: tcText,
                        fontSize: 12,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      provider.type,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: tcMuted, fontSize: 10),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 6),
              Container(
                width: 7,
                height: 7,
                decoration: BoxDecoration(
                  color: provider.statusColor,
                  shape: BoxShape.circle,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildProviderDetail(_ProviderDraft? provider) {
    if (provider == null) {
      return const Center(
        child: Text(
          'Select a provider',
          style: TextStyle(color: tcMuted, fontSize: 13),
        ),
      );
    }
    final models = _filteredModels(provider.id);
    final providerSecret = _providerSecretLabel(provider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            _ProviderAvatar(provider: provider, large: true),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  TextField(
                    controller: _labelController,
                    enabled: !widget.disabled && !widget.saving,
                    style: const TextStyle(
                      color: tcText,
                      fontSize: 16,
                      fontWeight: tcAppFontWeight,
                    ),
                    decoration: const InputDecoration(
                      isDense: true,
                      border: InputBorder.none,
                      hintText: 'Provider name',
                      hintStyle: TextStyle(color: tcMuted),
                    ),
                    onChanged: (_) {
                      provider.configured = true;
                      _applySelectedFieldChanges();
                      _markDirty();
                    },
                  ),
                  Text(
                    '${provider.id} · ${provider.type}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: tcMuted, fontSize: 11),
                  ),
                ],
              ),
            ),
            Switch(
              value: _selectedEnabled,
              activeThumbColor: tcYellow,
              onChanged: widget.disabled || widget.saving
                  ? null
                  : _toggleProviderEnabled,
            ),
          ],
        ),
        const Divider(height: 24, color: tcLine),
        Expanded(
          child: ListView(
            children: [
              _buildProviderForm(providerSecret),
              const SizedBox(height: 16),
              _buildModelHeader(models.length),
              const SizedBox(height: 8),
              if (models.isEmpty)
                const Padding(
                  padding: EdgeInsets.symmetric(vertical: 18),
                  child: Center(
                    child: Text(
                      'No models configured for this provider.',
                      style: TextStyle(color: tcMuted, fontSize: 12),
                    ),
                  ),
                )
              else
                for (final model in models) _buildModelRow(model),
            ],
          ),
        ),
        const SizedBox(height: 10),
        if (_localError != null) ...[
          _SettingsInlineMessage(
            icon: Icons.error_outline,
            text: _localError!,
            color: tcRed,
          ),
          const SizedBox(height: 8),
        ],
        Row(
          children: [
            Expanded(
              child: Text(
                _dirty
                    ? 'Unsaved provider changes'
                    : 'Provider settings are in sync with this page.',
                style: TextStyle(
                  color: _dirty ? tcYellow : tcMuted,
                  fontSize: 12,
                ),
              ),
            ),
            OutlinedButton.icon(
              onPressed: widget.disabled || widget.saving || !_dirty
                  ? null
                  : () {
                      setState(() => _reloadDrafts(selectPreferred: false));
                    },
              icon: const Icon(Icons.restore, size: 15),
              label: const Text('Revert'),
            ),
            const SizedBox(width: 8),
            FilledButton.icon(
              onPressed:
                  widget.disabled || widget.saving || !_dirty ? null : _save,
              icon: Icon(
                  widget.saving ? Icons.hourglass_empty : Icons.save_outlined,
                  size: 15),
              label: Text(widget.saving ? 'Saving...' : 'Save providers'),
            ),
          ],
        ),
      ],
    );
  }

  Widget _buildProviderForm(String providerSecret) {
    return Column(
      children: [
        Row(
          children: [
            Expanded(
              child: DropdownButtonFormField<String>(
                dropdownColor: tcSurface,
                isExpanded: true,
                initialValue: _providerTypeOptions.contains(_selectedType)
                    ? _selectedType
                    : 'openai-compatible',
                decoration: const InputDecoration(
                  labelText: 'Provider type',
                  labelStyle: TextStyle(color: tcMuted),
                  isDense: true,
                  enabledBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: tcLine),
                  ),
                  focusedBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: tcBlue),
                  ),
                ),
                items: _providerTypeOptions
                    .map((value) => DropdownMenuItem(
                          value: value,
                          child: Text(value, overflow: TextOverflow.ellipsis),
                        ))
                    .toList(),
                onChanged: widget.disabled || widget.saving
                    ? null
                    : (value) {
                        if (value == null) return;
                        setState(() {
                          _selectedType = value;
                          _selectedLocal = value == 'openai-compatible';
                          _applySelectedFieldChanges();
                          _dirty = true;
                        });
                      },
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: DropdownButtonFormField<String>(
                dropdownColor: tcSurface,
                isExpanded: true,
                initialValue: _providerAuthOptions.contains(_selectedAuth)
                    ? _selectedAuth
                    : 'api_key',
                decoration: const InputDecoration(
                  labelText: 'Auth',
                  labelStyle: TextStyle(color: tcMuted),
                  isDense: true,
                  enabledBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: tcLine),
                  ),
                  focusedBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: tcBlue),
                  ),
                ),
                items: _providerAuthOptions
                    .map((value) => DropdownMenuItem(
                          value: value,
                          child: Text(value, overflow: TextOverflow.ellipsis),
                        ))
                    .toList(),
                onChanged: widget.disabled || widget.saving
                    ? null
                    : (value) {
                        if (value == null) return;
                        setState(() {
                          _selectedAuth = value;
                          _applySelectedFieldChanges();
                          _dirty = true;
                        });
                      },
              ),
            ),
          ],
        ),
        const SizedBox(height: 10),
        _providerTextField('API key', _apiKeyController,
            enabled: false,
            obscureText: true,
            helper:
                'Direct key storage is not enabled in this first pass. Use API key env below. $providerSecret'),
        _providerTextField(
          'API key env',
          _apiKeyEnvController,
          helper: 'Example: ANTHROPIC_API_KEY, OPENAI_API_KEY, XAI_API_KEY',
        ),
        _providerTextField(
          'API proxy / base URL',
          _baseUrlController,
          helper: 'Must include http:// or https:// for remote providers.',
        ),
        Row(
          children: [
            Expanded(
              child: _providerTextField(
                'Priority',
                _priorityController,
                keyboardType: TextInputType.number,
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: SwitchListTile(
                dense: true,
                contentPadding: EdgeInsets.zero,
                title: const Text('Local provider',
                    style: TextStyle(color: tcText)),
                subtitle: const Text(
                  'Prefer local routes',
                  style: TextStyle(color: tcMuted, fontSize: 11),
                ),
                value: _selectedLocal,
                activeThumbColor: tcYellow,
                onChanged: widget.disabled || widget.saving
                    ? null
                    : (value) => setState(() {
                          _selectedLocal = value;
                          _applySelectedFieldChanges();
                          _dirty = true;
                        }),
              ),
            ),
          ],
        ),
        Align(
          alignment: Alignment.centerLeft,
          child: OutlinedButton.icon(
            onPressed: null,
            icon: const Icon(Icons.network_check_outlined, size: 15),
            label: const Text('Connectivity check pending backend'),
          ),
        ),
      ],
    );
  }

  Widget _providerTextField(
    String label,
    TextEditingController controller, {
    bool enabled = true,
    bool obscureText = false,
    String helper = '',
    TextInputType? keyboardType,
  }) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: TextField(
        controller: controller,
        enabled: enabled && !widget.disabled && !widget.saving,
        obscureText: obscureText,
        keyboardType: keyboardType,
        style: const TextStyle(color: tcText, fontSize: 13),
        decoration: InputDecoration(
          labelText: label,
          helperText: helper.isEmpty ? null : helper,
          helperStyle: const TextStyle(color: tcMuted, fontSize: 10),
          labelStyle: const TextStyle(color: tcMuted),
          isDense: true,
          enabledBorder: const OutlineInputBorder(
            borderSide: BorderSide(color: tcLine),
          ),
          disabledBorder: OutlineInputBorder(
            borderSide: BorderSide(color: tcLine.withValues(alpha: 0.35)),
          ),
          focusedBorder: const OutlineInputBorder(
            borderSide: BorderSide(color: tcBlue),
          ),
        ),
        onChanged: (_) {
          _applySelectedFieldChanges();
          _markDirty();
        },
      ),
    );
  }

  Widget _buildModelHeader(int count) {
    return Row(
      children: [
        const Text(
          'Model List',
          style: TextStyle(
            color: tcText,
            fontSize: 14,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(width: 8),
        _SettingsMetaPill(label: '$count shown'),
        const Spacer(),
        SizedBox(
          width: 170,
          child: TextField(
            controller: _modelSearchController,
            style: const TextStyle(color: tcText, fontSize: 12),
            decoration: const InputDecoration(
              isDense: true,
              prefixIcon: Icon(Icons.search, size: 15, color: tcMuted),
              hintText: 'Search models',
              hintStyle: TextStyle(color: tcMuted),
              enabledBorder: OutlineInputBorder(
                borderSide: BorderSide(color: tcLine),
              ),
              focusedBorder: OutlineInputBorder(
                borderSide: BorderSide(color: tcBlue),
              ),
            ),
            onChanged: (_) => setState(() {}),
          ),
        ),
        const SizedBox(width: 8),
        _ProviderIconButton(
          tooltip: 'Add default models',
          icon: Icons.sync,
          onPressed:
              widget.disabled || widget.saving ? null : _addDefaultModels,
        ),
        _ProviderIconButton(
          tooltip: 'Add model',
          icon: Icons.add,
          onPressed:
              widget.disabled || widget.saving ? null : _showAddModelDialog,
        ),
      ],
    );
  }

  List<_ProviderModelDraft> _filteredModels(String providerId) {
    final query = _modelSearchController.text.trim().toLowerCase();
    return _models.where((model) {
      if (model.providerId != providerId) {
        return false;
      }
      if (_modelFilter == 'enabled' && !model.enabled) {
        return false;
      }
      if (_modelFilter == 'disabled' && model.enabled) {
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

  Widget _buildModelRow(_ProviderModelDraft model) {
    return Container(
      margin: const EdgeInsets.only(bottom: 7),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
      decoration: BoxDecoration(
        color: tcSoftGrey.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: tcLine.withValues(alpha: 0.35)),
      ),
      child: Row(
        children: [
          Icon(
            model.enabled
                ? Icons.check_circle_outline
                : Icons.radio_button_unchecked,
            color: model.enabled ? tcGreen : tcMuted,
            size: 16,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Flexible(
                      child: Text(
                        model.model,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          color: tcText,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ),
                    const SizedBox(width: 7),
                    _SettingsMetaPill(label: model.id),
                  ],
                ),
                const SizedBox(height: 4),
                Wrap(
                  spacing: 5,
                  runSpacing: 4,
                  children: [
                    if (model.contextWindow > 0)
                      _SettingsMetaPill(
                          label: '${model.contextWindow ~/ 1000}K'),
                    for (final capability in model.capabilities.take(3))
                      _SettingsMetaPill(label: capability),
                    for (final responsibility in model.responsibilities.take(2))
                      _SettingsMetaPill(label: responsibility),
                  ],
                ),
              ],
            ),
          ),
          Switch(
            value: model.enabled,
            activeThumbColor: tcYellow,
            onChanged: widget.disabled || widget.saving
                ? null
                : (value) => setState(() {
                      model.enabled = value;
                      _dirty = true;
                    }),
          ),
          IconButton(
            tooltip: 'Remove model',
            onPressed: widget.disabled || widget.saving
                ? null
                : () => setState(() {
                      _models
                          .removeWhere((candidate) => candidate.id == model.id);
                      _dirty = true;
                    }),
            icon: const Icon(Icons.delete_outline, size: 17, color: tcMuted),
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
    if (provider.apiKeyEnv.trim().isNotEmpty) {
      return 'Uses ${provider.apiKeyEnv.trim()} when set in the runtime environment.';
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
        style: const TextStyle(color: tcText),
        decoration: InputDecoration(
          labelText: label,
          labelStyle: const TextStyle(color: tcMuted),
          enabledBorder: const OutlineInputBorder(
            borderSide: BorderSide(color: tcLine),
          ),
          focusedBorder: const OutlineInputBorder(
            borderSide: BorderSide(color: tcBlue),
          ),
        ),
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
      padding: const EdgeInsets.fromLTRB(12, 7, 12, 5),
      child: Text(
        label,
        style: const TextStyle(
          color: tcMuted,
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
        icon: Icon(icon, size: 17),
        color: tcMuted,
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
    final size = large ? 34.0 : 24.0;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: provider.statusColor.withValues(alpha: 0.16),
        borderRadius: BorderRadius.circular(large ? 10 : 7),
        border: Border.all(color: provider.statusColor.withValues(alpha: 0.25)),
      ),
      child: Center(
        child: Text(
          _firstProviderLetter(provider.label),
          style: TextStyle(
            color: provider.statusColor,
            fontSize: large ? 15 : 11,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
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
    required this.auth,
    required this.apiKeyEnv,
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
  String auth;
  String apiKeyEnv;
  bool enabled;
  bool configured;
  bool local;
  int priority;
  bool secretConfigured;
  String secretSource;

  bool get shouldPersist => configured || enabled;

  Color get statusColor {
    if (!enabled) {
      return tcMuted;
    }
    if (auth == 'none' ||
        auth == 'oauth' ||
        apiKeyEnv.isNotEmpty ||
        secretConfigured) {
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
    if (auth.trim().isNotEmpty) {
      out['auth'] = auth.trim();
    }
    if (apiKeyEnv.trim().isNotEmpty) {
      out['apiKeyEnv'] = apiKeyEnv.trim();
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
  });

  final String id;
  final String providerId;
  final String model;
  bool enabled;
  final List<String> capabilities;
  final List<String> responsibilities;
  final int contextWindow;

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
    return out;
  }
}

const _providerTypeOptions = [
  'anthropic',
  'openai',
  'openai-compatible',
  'codex',
  'xai',
  'dashscope',
];

const _providerAuthOptions = [
  'api_key',
  'none',
  'oauth',
  'default',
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
    auth: 'api_key',
    apiKeyEnv: 'ANTHROPIC_API_KEY',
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
    auth: 'api_key',
    apiKeyEnv: 'OPENAI_API_KEY',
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
    auth: 'oauth',
    apiKeyEnv: '',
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
    auth: 'none',
    apiKeyEnv: '',
    enabled: false,
    configured: false,
    local: true,
    priority: 70,
    secretConfigured: false,
    secretSource: '',
  ));
  addTemplate(_ProviderDraft(
    id: 'xai',
    label: 'xAI',
    type: 'xai',
    baseUrl: 'https://api.x.ai/v1',
    auth: 'api_key',
    apiKeyEnv: 'XAI_API_KEY',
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
    auth: 'api_key',
    apiKeyEnv: 'DASHSCOPE_API_KEY',
    enabled: false,
    configured: false,
    local: false,
    priority: 55,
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
      auth: _providerString(raw['auth'], fallback: existing?.auth ?? 'api_key'),
      apiKeyEnv: _providerString(
        raw['apiKeyEnv'] ?? raw['api_key_env'],
        fallback: existing?.apiKeyEnv ?? '',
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
      contextWindow:
          _providerInt(raw['contextWindow'] ?? raw['context_window']),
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

List<String> _defaultModelTemplates(String providerId) {
  switch (providerId) {
    case 'anthropic':
      return const ['claude-sonnet-4', 'claude-opus-4', 'claude-haiku-4'];
    case 'openai':
      return const ['gpt-5.5', 'gpt-5.4', 'gpt-5.4-mini'];
    case 'codex':
      return const ['gpt-5.5', 'gpt-5.4'];
    case 'local':
      return const ['qwopus3.6-27b-v1-preview', 'llama-local'];
    case 'xai':
      return const ['grok-4', 'grok-code'];
    case 'dashscope':
      return const ['qwen-plus', 'qwen-coder-plus'];
    default:
      return const ['model-name'];
  }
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
