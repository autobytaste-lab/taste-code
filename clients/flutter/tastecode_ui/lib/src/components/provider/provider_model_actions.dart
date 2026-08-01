// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderModelActions on _ProviderSettingsPanelState {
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
      _selectedOpenAIAPI.trim(),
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
        _setProviderState(() {});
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
    _setProviderState(() {
      _fetchingModels = true;
      _localError = null;
      _lastAutoFetchKey = key;
    });
    try {
      final models = await fetch(RuntimeProviderModelFetchRequest(
        id: provider.id,
        type: _selectedType.trim(),
        baseUrl: baseUrl,
        openAIAPI: _selectedOpenAIAPI.trim(),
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
      _setProviderState(() {
        _localError = 'Fetch models failed: $error';
      });
    } finally {
      if (mounted) {
        _setProviderState(() => _fetchingModels = false);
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
      _setProviderState(() {
        _localError =
            auto ? null : 'No models returned from ${provider.label}.';
      });
      return;
    }
    var added = 0;
    _setProviderState(() {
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
    _setProviderState(() {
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
}
