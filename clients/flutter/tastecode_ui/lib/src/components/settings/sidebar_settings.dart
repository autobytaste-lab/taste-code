// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _SettingsDialog extends StatefulWidget {
  const _SettingsDialog({
    required this.settings,
    required this.onboardingStatus,
    required this.onboardingLoading,
    required this.onboardingError,
    required this.permissionMode,
    required this.showProviderAndModel,
    required this.showThinkingBlocksInFullConversation,
    required this.onReload,
    required this.onRefreshOnboarding,
    required this.onOpenProviderSetup,
    required this.onFetchTailnetStatus,
    required this.onFetchTailnetDevices,
    required this.onFetchTailnetUsers,
    required this.onFetchTailnetPolicyPreview,
    required this.onFetchSessionPersistence,
    required this.onRunSessionPersistenceAction,
    required this.onValidateRawSettings,
    required this.onSaveRawSettings,
    required this.onSaveWorkspaceSettings,
    required this.onFetchProviderModelsForConfig,
    required this.onShowProviderAndModelChanged,
    required this.onShowThinkingBlocksInFullConversationChanged,
    this.embedded = false,
    this.initialSection = _SettingsDialogSection.all,
    this.showTechnicalSettings = false,
    this.onSignOut,
  });

  final RuntimeSettings? settings;
  final RuntimeOnboardingStatus? onboardingStatus;
  final bool onboardingLoading;
  final String onboardingError;
  final String permissionMode;
  final bool showProviderAndModel;
  final bool showThinkingBlocksInFullConversation;
  final Future<RuntimeSettings?> Function() onReload;
  final Future<void> Function() onRefreshOnboarding;
  final VoidCallback onOpenProviderSetup;
  final Future<TailnetRuntimeStatus> Function() onFetchTailnetStatus;
  final Future<List<TailnetDevice>> Function() onFetchTailnetDevices;
  final Future<List<TailnetUser>> Function() onFetchTailnetUsers;
  final Future<TailnetPolicyPreview> Function() onFetchTailnetPolicyPreview;
  final Future<SessionPersistenceStatus> Function() onFetchSessionPersistence;
  final Future<SessionPersistenceActionResult> Function(String)
      onRunSessionPersistenceAction;
  final Future<RuntimeSettingsValidationResult> Function(String, String)
      onValidateRawSettings;
  final Future<void> Function(String, String) onSaveRawSettings;
  final Future<void> Function(WorkspaceSettingsPatch) onSaveWorkspaceSettings;
  final Future<List<String>> Function(RuntimeProviderModelFetchRequest)
      onFetchProviderModelsForConfig;
  final ValueChanged<bool> onShowProviderAndModelChanged;
  final ValueChanged<bool> onShowThinkingBlocksInFullConversationChanged;
  final bool embedded;
  final _SettingsDialogSection initialSection;
  final bool showTechnicalSettings;
  final VoidCallback? onSignOut;

  @override
  State<_SettingsDialog> createState() => _SettingsDialogState();
}

class _SettingsDialogState extends State<_SettingsDialog> {
  final Map<String, TextEditingController> _fieldControllers = {};
  final _rawSettingsController = TextEditingController();
  final _settingsScrollController = ScrollController();
  final _teamLaneCountController = TextEditingController();
  final _teamTimeoutController = TextEditingController();
  final _teamProviderController = TextEditingController();
  final _teamModelController = TextEditingController();
  final _teamBaseUrlController = TextEditingController();
  final _teamResponsibilityController = TextEditingController();
  final _teamComplexityController = TextEditingController();
  final _monitorCoordinatorController = TextEditingController();
  final _monitorRuntimeIdController = TextEditingController();
  final _monitorNameController = TextEditingController();
  final _monitorSnapshotIntervalController = TextEditingController();
  final _monitorQueueSizeController = TextEditingController();
  final _tailscaleHostnameController = TextEditingController();
  final _tailscaleStateDirController = TextEditingController();
  final _tailscaleClientIdController = TextEditingController();
  final _tailscaleTagsController = TextEditingController();
  final _tailscaleListenPortController = TextEditingController();
  final _tailscaleAdminTailnetController = TextEditingController();
  final _tailscaleAdminOAuthClientIdController = TextEditingController();
  final _tailscaleAdminScopesController = TextEditingController();
  final Map<String, Map<String, dynamic>> _settingsForms = {};
  final Map<String, String> _settingsPaths = {};
  _SettingsCategory _selectedCategory = _SettingsCategory.profile;
  String _settingsScope = _settingsScopeUser;
  bool _saving = false;
  bool _teamIsolateWorkspace = true;
  String _teamPrivacy = 'allow_cloud';
  bool _monitorEnabled = false;
  bool _audioInferenceEnabled = true;
  bool _audioSpeakAloudTurnActivitySummary = false;
  double? _chatDefaultTemperature;
  bool _showProviderAndModel = true;
  bool _showThinkingBlocksInFullConversation = true;
  bool _tailscaleEnabled = false;
  bool _tailscaleEphemeral = true;
  bool _tailscaleServeRuntimeAPI = true;
  bool _tailscaleServeMonitor = false;
  bool _tailscaleAllowFunnel = false;
  bool _tailscaleAdminEnabled = false;
  TailnetRuntimeStatus? _tailnetStatus;
  List<TailnetDevice> _tailnetDevices = const [];
  List<TailnetUser> _tailnetUsers = const [];
  TailnetPolicyPreview? _tailnetPolicyPreview;
  SessionPersistenceStatus? _sessionPersistenceStatus;
  SessionPersistenceActionResult? _sessionPersistenceLastResult;
  bool _tailnetStatusLoading = false;
  bool _tailnetInventoryLoading = false;
  bool _tailnetPolicyLoading = false;
  bool _sessionPersistenceLoading = false;
  bool _sessionPersistenceRunning = false;
  String? _tailnetError;
  String? _sessionPersistenceError;
  String? _error;
  _SettingsInlineSaveState _inlineSaveState = _SettingsInlineSaveState.idle;
  String _inlineSaveLabel = 'Saved';

  Map<String, dynamic> get _settingsForm =>
      _settingsForms.putIfAbsent(_settingsScope, () => <String, dynamic>{});

  set _settingsForm(Map<String, dynamic> value) {
    _settingsForms[_settingsScope] = value;
  }

  String get _settingsPath => _settingsPaths[_settingsScope] ?? '';

  void _syncRawSettingsControllerFromForm() {
    final raw = const JsonEncoder.withIndent('  ').convert(_settingsForm);
    _rawSettingsController.text = '$raw\n';
  }

  void _setSettingsState(VoidCallback update) => setState(update);

  @override
  void initState() {
    super.initState();
    _replaceSettingsForm(widget.settings);
    if (widget.initialSection == _SettingsDialogSection.tailscale) {
      _selectedCategory = _SettingsCategory.remoteAccess;
    }
    if (widget.initialSection == _SettingsDialogSection.all) {
      unawaited(_refreshSessionPersistenceStatus());
    }
  }

  @override
  void didUpdateWidget(covariant _SettingsDialog oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.settings != widget.settings ||
        oldWidget.permissionMode != widget.permissionMode) {
      _replaceSettingsForm(widget.settings);
    }
    if (oldWidget.showProviderAndModel != widget.showProviderAndModel) {
      _showProviderAndModel = widget.showProviderAndModel;
    }
    if (oldWidget.showThinkingBlocksInFullConversation !=
        widget.showThinkingBlocksInFullConversation) {
      _showThinkingBlocksInFullConversation =
          widget.showThinkingBlocksInFullConversation;
    }
    if (oldWidget.initialSection != widget.initialSection) {
      _selectedCategory =
          widget.initialSection == _SettingsDialogSection.tailscale
              ? _SettingsCategory.remoteAccess
              : _SettingsCategory.profile;
    }
  }

  @override
  void dispose() {
    _settingsScrollController.dispose();
    _rawSettingsController.dispose();
    _teamLaneCountController.dispose();
    _teamTimeoutController.dispose();
    _teamProviderController.dispose();
    _teamModelController.dispose();
    _teamBaseUrlController.dispose();
    _teamResponsibilityController.dispose();
    _teamComplexityController.dispose();
    _monitorCoordinatorController.dispose();
    _monitorRuntimeIdController.dispose();
    _monitorNameController.dispose();
    _monitorSnapshotIntervalController.dispose();
    _monitorQueueSizeController.dispose();
    _tailscaleHostnameController.dispose();
    _tailscaleStateDirController.dispose();
    _tailscaleClientIdController.dispose();
    _tailscaleTagsController.dispose();
    _tailscaleListenPortController.dispose();
    _tailscaleAdminTailnetController.dispose();
    _tailscaleAdminOAuthClientIdController.dispose();
    _tailscaleAdminScopesController.dispose();
    _disposeFieldControllers();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    Widget buildStyledDialog(BuildContext context) {
      final palette = context.tcPalette;
      if (widget.embedded) {
        return DecoratedBox(
          decoration: BoxDecoration(color: palette.appBackground),
          child: _buildSettingsContent(),
        );
      }

      return Dialog(
        elevation: 0,
        backgroundColor: Colors.transparent,
        insetPadding: const EdgeInsets.symmetric(horizontal: 44, vertical: 30),
        child: ConstrainedBox(
          constraints: const BoxConstraints(
            maxWidth: 1180,
            maxHeight: 820,
            minWidth: 760,
            minHeight: 540,
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(12),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(
                  color: palette.lineSubtle,
                  width: 0.5,
                ),
                boxShadow: [
                  BoxShadow(
                    color: Colors.black.withValues(alpha: 0.25),
                    blurRadius: 40,
                    offset: const Offset(0, 20),
                    spreadRadius: -2,
                  ),
                ],
              ),
              child: Stack(
                children: [
                  Column(
                    children: [
                      Expanded(child: _buildSettingsContent()),
                      _buildSettingsFooter(standalone: true),
                    ],
                  ),
                  Positioned(
                    top: 12,
                    right: 12,
                    child: _SettingsMiniButton(
                      tooltip: 'Close settings',
                      icon: Icons.close,
                      onPressed:
                          _saving ? null : () => Navigator.of(context).pop(),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    }

    return TasteCodePaletteScope(
      palette: _settingsDialogPalette,
      child: Theme(
        data: tasteCodeTheme(_settingsDialogPalette),
        child: Builder(builder: buildStyledDialog),
      ),
    );
  }
}
