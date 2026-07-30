// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _ProviderManagerPage extends StatelessWidget {
  const _ProviderManagerPage({
    required this.settings,
    required this.secrets,
    required this.parseError,
    required this.saving,
    required this.onSave,
    required this.onFetchModels,
    this.probe,
    this.api,
    this.canEditProviders = true,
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
  final ProviderUsageProbe? probe;
  final RuntimeApiClient? api;
  final bool canEditProviders;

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
              showAgentBrainSettings: true,
              onSave: onSave,
              onFetchModels: onFetchModels,
              probe: probe,
              api: api,
              canEditProviders: canEditProviders,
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
    this.showAgentBrainSettings = false,
    this.onFetchModels,
    this.probe,
    this.api,
    this.canEditProviders = true,
  });

  final WorkspaceSettingsBody settings;
  final Map<String, SettingsSecretState> secrets;
  final bool saving;
  final bool disabled;
  final bool expand;
  final double providerListWidth;
  final bool showAgentBrainSettings;
  final Future<void> Function(
    Map<String, dynamic> providers,
    Map<String, dynamic> models,
    Map<String, dynamic> agentModelRouting,
    ActiveRuntimeSettings activeRuntime,
  ) onSave;
  final Future<List<String>> Function(RuntimeProviderModelFetchRequest request)?
      onFetchModels;
  final ProviderUsageProbe? probe;
  final RuntimeApiClient? api;
  final bool canEditProviders;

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
    widget.probe?.addListener(_handleProviderUsageChanged);
    // The panel's lifecycle mirrors the page's visibility: when the page is
    // hidden the panel is disposed, so starting polling here and stopping in
    // dispose keeps requests scoped to "panel open" without instrumenting
    // every navigation action.
    final api = widget.api;
    if (widget.probe != null && api != null) {
      widget.probe!.startPolling(api);
    }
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
    if (!identical(oldWidget.probe, widget.probe)) {
      oldWidget.probe?.removeListener(_handleProviderUsageChanged);
      widget.probe?.addListener(_handleProviderUsageChanged);
      _overlayProviderUsage();
    }
    if (oldWidget.showAgentBrainSettings != widget.showAgentBrainSettings &&
        !widget.showAgentBrainSettings &&
        _selectedBrainTab == 'agent_brains') {
      _selectedBrainTab = 'provider';
    }
  }

  @override
  void dispose() {
    widget.probe?.removeListener(_handleProviderUsageChanged);
    widget.probe?.stopPolling();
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

  void _setProviderState(VoidCallback update) => setState(update);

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
        final phone = constraints.maxWidth < 560;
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
        final showingAgentBrains = widget.showAgentBrainSettings &&
            _selectedBrainTab == 'agent_brains';
        final selectedWorkspace = showingAgentBrains
            ? _buildAgentBrainsWorkspace(compact: compact)
            : providerWorkspace;
        if (showingAgentBrains) {
          final horizontalPadding = compact ? 14.0 : 28.0;
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              _buildBrainTopBar(),
              Expanded(
                child: SingleChildScrollView(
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
                      child: selectedWorkspace,
                    ),
                  ),
                ),
              ),
            ],
          );
        }
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _buildBrainTopBar(),
            Expanded(
              child: Padding(
                padding: EdgeInsets.fromLTRB(
                  phone ? 0 : (compact ? 8 : 16),
                  phone ? 0 : (compact ? 8 : 12),
                  phone ? 0 : (compact ? 8 : 16),
                  phone ? 0 : (compact ? 10 : 14),
                ),
                child: Align(
                  alignment: Alignment.topCenter,
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 1040),
                    child: ClipRRect(
                      borderRadius: BorderRadius.circular(phone ? 0 : 14),
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          color:
                              context.tcPalette.surface.withValues(alpha: 0.58),
                          borderRadius: BorderRadius.circular(phone ? 0 : 14),
                          border: Border.all(
                            color:
                                context.tcPalette.line.withValues(alpha: 0.46),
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
      return const ['gpt-5.5', 'gpt-5.5-mini'];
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
    case 'openai-gpt':
      return 'OpenAI';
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
    case 'openai-gpt':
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
  switch (conversationDisplayModeValue(autoFixConversationDisplayMode(value))) {
    case 'codex':
      return 'codex';
    case 'lmstudio':
      return 'lmstudio';
    default:
      return 'auto';
  }
}

String _providerConversationDisplayLabel(String value) {
  switch (_normalizeProviderConversationDisplay(value)) {
    case 'codex':
      return 'Default';
    case 'lmstudio':
      return 'Full';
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

String _providerFirstString(
  Map<String, dynamic> raw,
  List<String> keys, {
  String fallback = '',
}) {
  for (final key in keys) {
    if (raw.containsKey(key)) {
      final value = _providerString(raw[key], fallback: fallback).trim();
      if (value.isNotEmpty) {
        return value;
      }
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
