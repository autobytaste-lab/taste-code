// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _SettingsDialogFormState on _SettingsDialogState {
  void _replaceSettingsForm(RuntimeSettings? settings) {
    _disposeFieldControllers();
    _settingsPaths
      ..clear()
      ..[_settingsScopeUser] = settings?.userSettingsPath.trim() ?? ''
      ..[_settingsScopeProject] = settings?.projectSettingsPath.trim() ??
          settings?.settingsPath.trim() ??
          '';
    _settingsForms
      ..clear()
      ..[_settingsScopeUser] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeUser,
      )
      ..[_settingsScopeProject] = _settingsMapFromSettings(
        settings,
        widget.permissionMode,
        scope: _settingsScopeProject,
      );
    if (_settingsScope != _settingsScopeUser &&
        _settingsScope != _settingsScopeProject) {
      _settingsScope = _settingsScopeUser;
    }
    _syncRawSettingsControllerFromForm();
    _rawValidationMessage = null;
    _rawValidationOK = false;
    final workspace =
        settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final team = workspace.teamAgent;
    _teamLaneCountController.text = '${team.laneCount}';
    _teamTimeoutController.text = '${team.timeoutSeconds}';
    _teamProviderController.text = team.defaultProvider;
    _teamModelController.text = team.defaultModel;
    _teamBaseUrlController.text = team.defaultBaseURL;
    _teamResponsibilityController.text = team.defaultResponsibility;
    _teamComplexityController.text = team.defaultComplexity;
    _teamIsolateWorkspace = team.isolateWorkspace;
    _teamPrivacy = const {'local_only', 'allow_cloud', 'cloud_preferred'}
            .contains(team.privacy)
        ? team.privacy
        : 'allow_cloud';
    final monitor = workspace.monitor;
    _monitorEnabled = monitor.enabled;
    final audioInference = workspace.audioInference;
    _audioInferenceEnabled = audioInference.enabled;
    _audioSpeakAloudTurnActivitySummary =
        audioInference.speakAloudTurnActivitySummary;
    _chatDefaultTemperature = workspace.chatDisplay.defaultTemperature;
    _showProviderAndModel = widget.showProviderAndModel;
    _monitorCoordinatorController.text = monitor.coordinatorURL;
    _monitorRuntimeIdController.text = monitor.runtimeID;
    _monitorNameController.text = monitor.name;
    _monitorSnapshotIntervalController.text = '${monitor.snapshotIntervalMs}';
    _monitorQueueSizeController.text = '${monitor.queueSize}';
    final tailscale = workspace.tailscale;
    _tailscaleEnabled = tailscale.enabled;
    _tailscaleHostnameController.text = tailscale.hostname;
    _tailscaleStateDirController.text = tailscale.stateDir;
    _tailscaleClientIdController.text = tailscale.clientID;
    _tailscaleEphemeral = tailscale.ephemeral;
    _tailscaleTagsController.text = tailscale.tags.join(', ');
    _tailscaleServeRuntimeAPI = tailscale.serveRuntimeAPI;
    _tailscaleServeMonitor = tailscale.serveMonitor;
    _tailscaleAllowFunnel = tailscale.allowFunnel;
    _tailscaleListenPortController.text = '${tailscale.listenPort}';
    _tailscaleAdminEnabled = tailscale.adminAPI.enabled;
    _tailscaleAdminTailnetController.text = tailscale.adminAPI.tailnet;
    _tailscaleAdminOAuthClientIdController.text =
        tailscale.adminAPI.oauthClientID;
    _tailscaleAdminScopesController.text = tailscale.adminAPI.scopes.join(', ');
  }

  void _disposeFieldControllers() {
    for (final controller in _fieldControllers.values) {
      controller.dispose();
    }
    _fieldControllers.clear();
  }

  TextEditingController _controllerFor(List<Object> path, Object? value) {
    final key = _settingsControllerKey(path);
    return _fieldControllers.putIfAbsent(
      key,
      () => TextEditingController(text: value?.toString() ?? ''),
    );
  }

  dynamic _valueAtPath(List<Object> path) {
    dynamic current = _settingsForm;
    for (final segment in path) {
      if (segment is String && current is Map<String, dynamic>) {
        current = current[segment];
      } else if (segment is int &&
          current is List &&
          segment < current.length) {
        current = current[segment];
      } else {
        return null;
      }
    }
    return current;
  }

  void _setValueAtPath(List<Object> path, dynamic value) {
    final parent = _valueAtPath(path.sublist(0, path.length - 1));
    final last = path.last;
    if (last is String && parent is Map<String, dynamic>) {
      parent[last] = value;
    } else if (last is int && parent is List && last < parent.length) {
      parent[last] = value;
    }
  }

  Map<String, dynamic>? _collectSettingsForm() {
    try {
      final collected = _collectSettingsValue(_settingsForm, const []);
      if (collected is! Map<String, dynamic>) {
        throw const FormatException('settings must be a JSON object');
      }
      _setSettingsState(() {
        _settingsForm = collected;
        _error = null;
      });
      return collected;
    } catch (error) {
      _setSettingsState(() {
        _error = error.toString();
      });
      return null;
    }
  }

  dynamic _collectSettingsValue(dynamic value, List<Object> path) {
    if (value is Map<String, dynamic>) {
      return <String, dynamic>{
        for (final entry in value.entries)
          entry.key: _collectSettingsValue(entry.value, [...path, entry.key]),
      };
    }
    if (value is List) {
      return [
        for (var index = 0; index < value.length; index++)
          _collectSettingsValue(value[index], [...path, index]),
      ];
    }
    if (value is bool) return value;
    final controller = _fieldControllers[_settingsControllerKey(path)];
    if (value is num) {
      final raw = controller?.text.trim() ?? '$value';
      if (raw.isEmpty) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      if (value is int) {
        final parsed = int.tryParse(raw);
        if (parsed == null) {
          throw FormatException(
              '${_settingsPathLabel(path)} must be an integer');
        }
        return parsed;
      }
      final parsed = double.tryParse(raw);
      if (parsed == null) {
        throw FormatException('${_settingsPathLabel(path)} must be a number');
      }
      return parsed;
    }
    return controller?.text ?? (value?.toString() ?? '');
  }

  bool _materializeForStructureEdit() {
    final collected = _collectSettingsForm();
    if (collected == null) return false;
    _disposeFieldControllers();
    _settingsForm = collected;
    return true;
  }

  Future<bool> _saveStructuredSettings() async {
    final laneCount = int.tryParse(_teamLaneCountController.text.trim());
    final timeout = int.tryParse(_teamTimeoutController.text.trim());
    final snapshot =
        int.tryParse(_monitorSnapshotIntervalController.text.trim());
    final queue = int.tryParse(_monitorQueueSizeController.text.trim());
    final tailnetPort =
        int.tryParse(_tailscaleListenPortController.text.trim());
    if (laneCount == null || laneCount <= 0) {
      _setSettingsState(
          () => _error = 'Team agent lane count must be a positive integer.');
      return false;
    }
    if (timeout == null || timeout <= 0) {
      _setSettingsState(
          () => _error = 'Team agent timeout must be a positive integer.');
      return false;
    }
    if (snapshot == null || snapshot < 0) {
      _setSettingsState(() => _error =
          'Monitor snapshot interval must be zero or a positive integer.');
      return false;
    }
    if (queue == null || queue < 0) {
      _setSettingsState(() =>
          _error = 'Monitor queue size must be zero or a positive integer.');
      return false;
    }
    if (tailnetPort == null || tailnetPort <= 0 || tailnetPort > 65535) {
      _setSettingsState(() =>
          _error = 'Tailscale listen port must be an integer from 1 to 65535.');
      return false;
    }
    final current =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: TeamAgentSettings(
        laneCount: laneCount,
        isolateWorkspace: _teamIsolateWorkspace,
        privacy: _teamPrivacy,
        timeoutSeconds: timeout,
        defaultProvider: _teamProviderController.text.trim(),
        defaultModel: _teamModelController.text.trim(),
        defaultBaseURL: _teamBaseUrlController.text.trim(),
        defaultResponsibility: _teamResponsibilityController.text.trim(),
        defaultComplexity: _teamComplexityController.text.trim(),
      ),
      monitor: MonitorSettingsView(
        enabled: _monitorEnabled,
        coordinatorURL: _monitorCoordinatorController.text.trim(),
        runtimeID: _monitorRuntimeIdController.text.trim(),
        name: _monitorNameController.text.trim(),
        labels: current.monitor.labels,
        snapshotIntervalMs: snapshot,
        queueSize: queue,
      ),
      tailscale: TailscaleSettingsView(
        enabled: _tailscaleEnabled,
        hostname: _tailscaleHostnameController.text.trim(),
        stateDir: _tailscaleStateDirController.text.trim(),
        clientID: _tailscaleClientIdController.text.trim(),
        ephemeral: _tailscaleEphemeral,
        tags: _splitSettingsList(_tailscaleTagsController.text),
        serveRuntimeAPI: _tailscaleServeRuntimeAPI,
        serveMonitor: _tailscaleServeMonitor,
        listenPort: tailnetPort,
        allowFunnel: _tailscaleAllowFunnel,
        adminAPI: TailscaleAdminSettingsView(
          enabled: _tailscaleAdminEnabled,
          tailnet: _tailscaleAdminTailnetController.text.trim(),
          oauthClientID: _tailscaleAdminOAuthClientIdController.text.trim(),
          scopes: _splitSettingsList(_tailscaleAdminScopesController.text),
        ),
      ),
      audioInference: current.audioInference.copyWith(
        enabled: _audioInferenceEnabled,
        speakAloudTurnActivitySummary: _audioSpeakAloudTurnActivitySummary,
      ),
      chatDisplay: current.chatDisplay.copyWith(
        showPerformanceMetrics: current.chatDisplay.showPerformanceMetrics,
        defaultTemperature: _chatDefaultTemperature,
      ),
      activeRuntime: current.activeRuntime,
      agentModelRouting: current.agentModelRouting,
      providers: current.providers,
      models: current.models,
      performance: current.performance,
    );
    _setSettingsState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget
          .onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
      return true;
    } catch (error) {
      if (mounted) {
        _setSettingsState(() => _error = error.toString());
      }
      return false;
    } finally {
      if (mounted) {
        _setSettingsState(() => _saving = false);
      }
    }
  }

  Future<void> _saveInlineStructuredSetting(
    VoidCallback apply, {
    VoidCallback? revert,
  }) async {
    if (_saving || _structuredSettingsDisabled) {
      return;
    }
    _setSettingsState(() {
      apply();
      _inlineSaveState = _SettingsInlineSaveState.saving;
      _inlineSaveLabel = 'Saving…';
      _error = null;
    });
    final saved = await _saveStructuredSettings();
    if (!mounted) return;
    _setSettingsState(() {
      if (saved) {
        _inlineSaveState = _SettingsInlineSaveState.saved;
        _inlineSaveLabel = 'Saved';
      } else {
        revert?.call();
        _inlineSaveState = _SettingsInlineSaveState.error;
        _inlineSaveLabel = 'Save failed';
      }
    });
  }

  Future<void> _saveProviderSettings(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
    ActiveRuntimeSettings activeRuntime,
  ) async {
    final current =
        widget.settings?.workspace.settings ?? WorkspaceSettingsBody.defaults();
    final body = WorkspaceSettingsBody(
      teamAgent: current.teamAgent,
      monitor: current.monitor,
      tailscale: current.tailscale,
      audioInference: current.audioInference,
      activeRuntime: activeRuntime,
      agentModelRouting: agentModelRouting,
      providers: providers,
      models: models,
      performance: current.performance,
    );
    _setSettingsState(() {
      _saving = true;
      _error = null;
    });
    try {
      await widget
          .onSaveWorkspaceSettings(WorkspaceSettingsPatch(settings: body));
    } catch (error) {
      if (mounted) {
        _setSettingsState(() => _error = error.toString());
      }
      rethrow;
    } finally {
      if (mounted) {
        _setSettingsState(() => _saving = false);
      }
    }
  }

  String? _rawSettingsValidationError(String rawJson) {
    dynamic decoded;
    try {
      decoded = jsonDecode(rawJson);
    } catch (error) {
      return 'Settings JSON parse error: $error';
    }
    if (decoded is! Map) {
      return 'Settings JSON must be a JSON object.';
    }
    return null;
  }

  Future<RuntimeSettingsValidationResult?> _validateRawSettingsJSON({
    required bool showSuccess,
  }) async {
    final rawJson = _rawSettingsController.text;
    final localError = _rawSettingsValidationError(rawJson);
    if (localError != null) {
      _setSettingsState(() {
        _rawValidationOK = false;
        _rawValidationMessage = localError;
        _error = localError;
      });
      return null;
    }
    _setSettingsState(() {
      _saving = true;
      _error = null;
      _rawValidationMessage = 'Validating settings JSON…';
      _rawValidationOK = false;
    });
    try {
      final result = await widget.onValidateRawSettings(
        _settingsScope,
        rawJson,
      );
      if (!mounted) return result;
      _setSettingsState(() {
        _rawValidationOK = result.ok;
        _rawValidationMessage = result.ok
            ? (showSuccess ? 'Settings JSON is valid.' : null)
            : result.summary;
        _error = result.ok ? null : result.summary;
      });
      return result;
    } catch (error) {
      if (mounted) {
        _setSettingsState(() {
          _rawValidationOK = false;
          _rawValidationMessage = error.toString();
          _error = error.toString();
        });
      }
      return null;
    } finally {
      if (mounted) {
        _setSettingsState(() {
          _saving = false;
        });
      }
    }
  }

  Future<void> _saveSettingsForm() async {
    final rawJson = _rawSettingsController.text;
    final validation = await _validateRawSettingsJSON(showSuccess: false);
    if (!mounted || validation == null || !validation.ok) {
      return;
    }
    dynamic decoded;
    try {
      decoded = jsonDecode(rawJson);
      if (decoded is! Map) {
        throw const FormatException('settings must be a JSON object');
      }
    } catch (error) {
      if (mounted) {
        _setSettingsState(() {
          _error = error.toString();
          _rawValidationOK = false;
          _rawValidationMessage = error.toString();
        });
      }
      return;
    }
    _setSettingsState(() {
      _saving = true;
      _error = null;
      _inlineSaveState = _SettingsInlineSaveState.saving;
      _inlineSaveLabel = 'Saving…';
    });
    try {
      final formatted = const JsonEncoder.withIndent('  ').convert(decoded);
      await widget.onSaveRawSettings(_settingsScope, '$formatted\n');
      if (mounted) {
        _disposeFieldControllers();
        _setSettingsState(() {
          _settingsForm =
              _normalizeSettingsValue(decoded) as Map<String, dynamic>;
          _rawSettingsController.text = '$formatted\n';
          _rawValidationOK = true;
          _rawValidationMessage = 'Settings JSON is valid.';
          _inlineSaveState = _SettingsInlineSaveState.saved;
          _inlineSaveLabel = 'Saved';
        });
      }
      if (mounted && !widget.embedded) Navigator.of(context).pop();
    } catch (error) {
      if (mounted) {
        _setSettingsState(() {
          _error = error.toString();
          _inlineSaveState = _SettingsInlineSaveState.error;
          _inlineSaveLabel = 'Save failed';
        });
      }
    } finally {
      if (mounted) {
        _setSettingsState(() {
          _saving = false;
        });
      }
    }
  }
}
