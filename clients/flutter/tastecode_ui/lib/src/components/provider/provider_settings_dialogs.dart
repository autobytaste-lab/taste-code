// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderSettingsDialogs on _ProviderSettingsPanelState {
  Future<void> _showAddProviderDialog() async {
    final idController = TextEditingController();
    final labelController = TextEditingController();
    final baseUrlController =
        TextEditingController(text: 'http://localhost:1234/v1');
    var type = 'openai-compatible';
    var auth = 'none';
    var openAIAPI = 'responses';
    var toolCallParser = '';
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
                      openAIAPI: openAIAPI,
                      conversationDisplay: 'codex',
                      toolCallParser: toolCallParser,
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
                    initialValue: openAIAPI,
                    decoration: InputDecoration(
                      labelText: 'OpenAI API',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                    items: _providerOpenAIAPIOptions
                        .map((value) => DropdownMenuItem(
                              value: value,
                              child: Text(
                                _providerOpenAIAPILabel(value),
                                overflow: TextOverflow.ellipsis,
                              ),
                            ))
                        .toList(),
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() => openAIAPI = value);
                    },
                  ),
                  const SizedBox(height: 7),
                  DropdownButtonFormField<String>(
                    dropdownColor: context.tcPalette.surface,
                    isExpanded: true,
                    initialValue: toolCallParser,
                    decoration: InputDecoration(
                      labelText: 'Tool Call Parser',
                      labelStyle: TextStyle(color: context.tcPalette.muted),
                    ),
                    items: _providerToolCallParserOptions
                        .map((value) => DropdownMenuItem(
                              value: value,
                              child: Text(
                                _providerToolCallParserLabel(value),
                                overflow: TextOverflow.ellipsis,
                              ),
                            ))
                        .toList(),
                    onChanged: (value) {
                      if (value == null) return;
                      setLocalState(() => toolCallParser = value);
                    },
                  ),
                  const SizedBox(height: 7),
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
      _setProviderState(() => _localError = '${result.id} already exists.');
      return;
    }
    _setProviderState(() {
      _providers.add(result);
      _selectedProviderId = result.id;
      _loadSelectedProviderIntoFields();
      _dirty = true;
      _localError = null;
    });
  }

  Future<void> _showRemoveProviderDialog(_ProviderDraft provider) async {
    final modelCount =
        _models.where((model) => model.providerId == provider.id).length;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => _SettingsDialogStyle(
        child: _SettingsModalScaffold(
          title: 'Remove provider',
          subtitle: 'Remove ${provider.label} from this workspace.',
          icon: Icons.delete_outline_rounded,
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(false),
              style: tcMiniTextButtonStyle(context),
              child: const Text('Cancel'),
            ),
            FilledButton(
              style: tcMiniFilledButtonStyle(context),
              onPressed: () => Navigator.of(context).pop(true),
              child: const Text('Remove'),
            ),
          ],
          child: Text(
            modelCount == 0
                ? 'This provider will be removed from the provider list after you save changes.'
                : 'This will also remove $modelCount configured model${modelCount == 1 ? '' : 's'} and clear matching Agent Brain assignments. Save changes to persist the removal.',
            style: TextStyle(color: context.tcPalette.muted, height: 1.35),
          ),
        ),
      ),
    );
    if (confirmed != true || !mounted) {
      return;
    }
    _removeProvider(provider);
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
                  _setProviderState(() {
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
      _setProviderState(() => _localError = '${result.model} already exists.');
      return;
    }
    _setProviderState(() {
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
                  _setProviderState(() {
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
    _setProviderState(() {
      _models[index] = result;
      _dirty = true;
      _localError = null;
    });
  }
}
