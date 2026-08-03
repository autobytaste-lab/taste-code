// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeRightPanel on _TasteCodeHomeState {
  void _resetRightPanelTabsForWorkspace() {
    _selectedArtifactPath = '';
    _selectedMarkdownArtifactPath = '';
    _selectedXlsxArtifactPath = '';
    _selectedFileViewerArtifactPath = '';
    _selectedBrowserTabId = '';
    _selectedPluginTabId = '';
    _markdownArtifactTabs.clear();
    _xlsxArtifactTabs.clear();
    _fileViewerArtifactTabs.clear();
    _browserTabs.clear();
    _openPluginTabIds.clear();
    _knownPluginTabIds.clear();
    _plugins = const [];
    _todosTabOpen = tasteCodeRightPanelTabReleased('todos');
    _reviewTabOpen = tasteCodeRightPanelTabReleased('review');
    _filesTabOpen = tasteCodeRightPanelTabReleased('files');
    _workforceTabOpen = tasteCodeRightPanelTabReleased('workforce');
    _rightPanelExpanded = false;
    _settingsTabOpen = false;
    _tailscaleTabOpen = false;
    _monitorTabOpen = tasteCodeRightPanelTabReleased('monitor');
    _diagnosticsTabOpen = false;
    _providerUsageTabOpen = tasteCodeRightPanelTabReleased('provider-usage');
    _googleWorkspaceTabOpen =
        tasteCodeRightPanelTabReleased('google-workspace');
    _trellisTabOpen = tasteCodeRightPanelTabReleased('trellis');
    _transcriberTabOpen = tasteCodeRightPanelTabReleased('transcriber');
    _gsdTabOpen = false;
    _sessionsTabOpen = false;
    _autoByTasteTabOpen = false;
    _reviewMode = ReviewPanelMode.todos;
  }

  bool get _gsdTabAvailable => _uiMode == TasteCodeUIMode.gsd;

  bool get _autoByTasteTabAvailable =>
      tasteCodePluginRightPanelEnabled &&
      tasteCodeRightPanelTabReleased('AutoByTaste') &&
      (_uiMode == TasteCodeUIMode.AutoByTaste ||
          _uiMode == TasteCodeUIMode.featureManager ||
          _uiMode == TasteCodeUIMode.pluginMcp ||
          _projectAutoByTaste.active);

  bool _rightPanelCapabilityReleased(String capabilityId) {
    final id = capabilityId.trim();
    final releaseId = switch (id) {
      'gws' || 'gmail' || 'sheets' || 'docs' => 'google-workspace',
      'AutoByTaste' => 'AutoByTaste',
      _ => id,
    };
    return tasteCodeRightPanelTabReleased(releaseId);
  }

  void _setUIMode(TasteCodeUIMode mode) {
    _setHomeState(() {
      _uiMode = mode;
      _status = switch (mode) {
        TasteCodeUIMode.plan => 'plan mode',
        TasteCodeUIMode.design => 'design mode',
        TasteCodeUIMode.gsd => 'gsd mode',
        TasteCodeUIMode.AutoByTaste => 'AutoByTaste mode',
        TasteCodeUIMode.featureManager => 'feature manager skill mode',
        TasteCodeUIMode.pluginMcp => 'plugin mcp skill mode',
        TasteCodeUIMode.mcpConnect => 'mcp connect mode',
        TasteCodeUIMode.defaultMode => 'default mode',
      };
      if (mode == TasteCodeUIMode.gsd) {
        _rightPanelVisible = true;
        _gsdTabOpen = tasteCodeRightPanelTabReleased('gsd');
        if (_gsdTabOpen) {
          _reviewMode = ReviewPanelMode.gsd;
        }
      } else if (mode == TasteCodeUIMode.AutoByTaste ||
          mode == TasteCodeUIMode.featureManager ||
          mode == TasteCodeUIMode.pluginMcp) {
        _rightPanelVisible = true;
        _autoByTasteTabOpen = _autoByTasteTabAvailable;
        if (_autoByTasteTabOpen) {
          _reviewMode = ReviewPanelMode.AutoByTaste;
        }
      }
    });
    if (mode == TasteCodeUIMode.AutoByTaste ||
        mode == TasteCodeUIMode.featureManager ||
        mode == TasteCodeUIMode.pluginMcp) {
      unawaited(_loadProjectAutoByTaste());
    }
  }

  void _applyProjectAutoByTasteState(ProjectAutoByTasteState state) {
    _projectAutoByTaste = applyAutoByTasteRestState(_projectAutoByTaste, state);
    if (shouldOpenAutoByTasteTabForState(state)) {
      // Keep the AutoByTaste tab available/open while a workflow is active, but
      // do not force it to become the selected tab on every status refresh.
      // Explicit AutoByTaste starts still select the tab at the call site.
      _autoByTasteTabOpen = _autoByTasteTabAvailable;
    }
  }

  void _applyRuntimeAutoByTasteStatus(RuntimeAutoByTasteStatus status) {
    if (!status.active) {
      return;
    }
    _applyProjectAutoByTasteState(
      projectAutoByTasteStateFromRuntimeStatus(
        status,
        projectId: _selectedGatewayProjectID(),
      ),
    );
  }

  void _selectFirstOpenRightPanelTab() {
    _reviewMode = effectiveReviewPanelMode(
      mode: _reviewMode,
      todosTabOpen: _todosTabOpen,
      reviewTabOpen: _reviewTabOpen,
      filesTabOpen: _filesTabOpen,
      workforceTabOpen: _workforceTabOpen,
      settingsTabOpen: _settingsTabOpen,
      tailscaleTabOpen: _tailscaleTabOpen,
      monitorTabOpen: _monitorTabOpen,
      diagnosticsTabOpen: _diagnosticsTabOpen,
      providerUsageTabOpen: _providerUsageTabOpen,
      googleWorkspaceTabOpen: _googleWorkspaceTabOpen,
      trellisTabOpen: _trellisTabOpen,
      transcriberTabOpen: _transcriberTabOpen,
      sessionsTabOpen: _sessionsTabOpen,
      gsdTabAvailable: _gsdTabAvailable,
      gsdTabOpen: _gsdTabOpen,
      hasPluginTabs: tasteCodePluginsEnabled &&
          tasteCodePluginRightPanelEnabled &&
          _openPluginTabIds.isNotEmpty,
      hasMarkdownTabs: _markdownArtifactTabs.isNotEmpty,
      hasXlsxTabs: _xlsxArtifactTabs.isNotEmpty,
      hasFileViewerTabs: _fileViewerArtifactTabs.isNotEmpty,
      hasBrowserTabs: _browserTabs.isNotEmpty,
      autoByTasteTabAvailable: _autoByTasteTabAvailable,
      autoByTasteTabOpen: _autoByTasteTabOpen,
    );
    if (_reviewMode == ReviewPanelMode.markdown &&
        _markdownArtifactTabs.isNotEmpty &&
        _selectedMarkdownArtifactPath.isEmpty) {
      _selectedMarkdownArtifactPath = _markdownArtifactTabs.last.reviewPath;
    }
    if (_reviewMode == ReviewPanelMode.xlsx &&
        _xlsxArtifactTabs.isNotEmpty &&
        _selectedXlsxArtifactPath.isEmpty) {
      _selectedXlsxArtifactPath = _xlsxArtifactTabs.last.reviewPath;
    }
    if (_reviewMode == ReviewPanelMode.fileViewer &&
        _fileViewerArtifactTabs.isNotEmpty &&
        _selectedFileViewerArtifactPath.isEmpty) {
      _selectedFileViewerArtifactPath = _fileViewerArtifactTabs.last.reviewPath;
    }
    if (_reviewMode == ReviewPanelMode.browser &&
        _browserTabs.isNotEmpty &&
        _selectedBrowserTabId.isEmpty) {
      _selectedBrowserTabId = _browserTabs.last.id;
    }
    if (tasteCodePluginsEnabled &&
        tasteCodePluginRightPanelEnabled &&
        _reviewMode == ReviewPanelMode.plugin &&
        _openPluginTabIds.isNotEmpty &&
        !_openPluginTabIds.contains(_selectedPluginTabId)) {
      _selectedPluginTabId = _openPluginTabIds.first;
    }
  }

  void _showWorkforceInRightPanel() {
    _rightPanelVisible = true;
    _workforceTabOpen = true;
    _reviewMode = ReviewPanelMode.workforce;
  }

  void _openSettingsTab() {
    _openSettingsPage();
  }

  void _openMobileRightPanelIfNeeded() {
    if (isMobileLayout(context)) {
      _scaffoldKey.currentState?.openEndDrawer();
    }
  }

  void _handleRightPanelCommand(RightPanelCommand command) {
    unawaited(_executeRightPanelCommand(command));
  }

  Future<RightPanelCommandResult> _executeRightPanelCommand(
    RightPanelCommand command,
  ) async {
    final commandId = command.commandId;
    final validationError = validateRightPanelCommand(command);
    if (validationError.isNotEmpty) {
      return RightPanelCommandResult.failed(
        commandId: commandId,
        message: validationError,
      );
    }
    switch (command.type) {
      case RightPanelCommandType.openUrl:
        final url = command.payloadString('url');
        final tab = _showBrowserInRightPanel(url);
        if (tab == null) {
          return RightPanelCommandResult.failed(
            commandId: commandId,
            message: 'URL cannot be opened in the right panel',
          );
        }
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened browser tab: ${tab.title}',
          selectedCapabilityId: 'browser',
          openedTabId: tab.id,
        );
      case RightPanelCommandType.openArtifact:
        final path = command.payloadString('path');
        final preferredSurface = command.payloadString('preferredSurface');
        if (preferredSurface == 'browser' || isBrowserPreviewableTarget(path)) {
          final tab = _showBrowserInRightPanel(path);
          if (tab != null) {
            return RightPanelCommandResult.ok(
              commandId: commandId,
              message: 'Opened browser tab: ${tab.title}',
              selectedCapabilityId: 'browser',
              openedTabId: tab.id,
            );
          }
        }
        final capabilityId = _showArtifactInReview(path);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened artifact: $path',
          selectedCapabilityId: capabilityId,
        );
      case RightPanelCommandType.openMarkdown:
        final path = command.payloadString('path');
        final capabilityId = _showArtifactInReview(path);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened markdown artifact: $path',
          selectedCapabilityId: capabilityId,
        );
      case RightPanelCommandType.showReviewFile:
        final path = command.payloadString('path');
        final capabilityId = _showFileInReviewDiff(path);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened review file: $path',
          selectedCapabilityId: capabilityId,
        );
      case RightPanelCommandType.openTab:
      case RightPanelCommandType.focusTab:
        final capabilityId = command.payloadString('capabilityId');
        final tabId = command.payloadString('tabId');
        final opened = _openRightPanelCapability(capabilityId, tabId: tabId);
        if (!opened) {
          return RightPanelCommandResult.failed(
            commandId: commandId,
            message: 'Unknown right-panel capability: $capabilityId',
          );
        }
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened right-panel tab: $capabilityId',
          selectedCapabilityId: capabilityId,
          openedTabId: tabId,
        );
      case RightPanelCommandType.showSettingsSection:
        _openSettingsPage();
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Opened settings page',
          selectedCapabilityId: 'settings',
        );
      case RightPanelCommandType.refreshPanel:
        await _refreshDiff();
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Right panel refreshed',
          selectedCapabilityId: _rightPanelCapabilityIdForMode(_reviewMode),
        );
      case RightPanelCommandType.startAutoByTaste:
        final requirement = command.payloadString('requirement');
        await _startProjectAutoByTaste(requirement);
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Started AutoByTaste workflow',
          selectedCapabilityId: 'AutoByTaste',
        );
      case RightPanelCommandType.runPluginAction:
        final result =
            await _executePluginRightPanelCommand(commandId, command);
        return result;
      case RightPanelCommandType.closeTab:
        final capabilityId = command.payloadString('capabilityId');
        final tabId = command.payloadString('tabId');
        final closed = _closeRightPanelCapability(capabilityId, tabId: tabId);
        if (!closed) {
          return RightPanelCommandResult.failed(
            commandId: commandId,
            message: 'Right-panel tab is not open: $capabilityId',
            selectedCapabilityId: _rightPanelCapabilityIdForMode(_reviewMode),
          );
        }
        return RightPanelCommandResult.ok(
          commandId: commandId,
          message: 'Closed right-panel tab: $capabilityId',
          selectedCapabilityId: _rightPanelCapabilityIdForMode(_reviewMode),
        );
      case RightPanelCommandType.unknown:
        return RightPanelCommandResult.failed(
          commandId: commandId,
          message:
              validationError.isEmpty ? 'unsupported command' : validationError,
        );
    }
  }

  bool _closeRightPanelCapability(String capabilityId, {String tabId = ''}) {
    final id = capabilityId.trim();
    if (id.isEmpty) {
      return false;
    }
    var closed = false;
    _setHomeState(() {
      switch (id) {
        case 'todos':
          closed = _todosTabOpen;
          _todosTabOpen = false;
          break;
        case 'review':
          closed = _reviewTabOpen;
          _reviewTabOpen = false;
          break;
        case 'files':
          closed = _filesTabOpen;
          _filesTabOpen = false;
          break;
        case 'workforce':
          closed = _workforceTabOpen;
          _workforceTabOpen = false;
          break;
        case 'settings':
          closed = _settingsTabOpen;
          _settingsTabOpen = false;
          break;
        case 'tailscale':
          closed = _tailscaleTabOpen;
          _tailscaleTabOpen = false;
          break;
        case 'gsd':
          closed = _gsdTabOpen;
          _gsdTabOpen = false;
          break;
        case 'AutoByTaste':
          closed = _autoByTasteTabOpen;
          _autoByTasteTabOpen = false;
          break;
        case 'sessions':
          closed = _sessionsTabOpen;
          _sessionsTabOpen = false;
          break;
        case 'diagnostics':
          closed = _diagnosticsTabOpen;
          _diagnosticsTabOpen = false;
          break;
        case 'provider-usage':
          closed = _providerUsageTabOpen;
          _providerUsageTabOpen = false;
          break;
        case 'google-workspace':
          closed = _googleWorkspaceTabOpen;
          _googleWorkspaceTabOpen = false;
          break;
        case 'trellis':
          closed = _trellisTabOpen;
          _trellisTabOpen = false;
          break;
        case 'transcriber':
          closed = _transcriberTabOpen;
          _transcriberTabOpen = false;
          break;
        case 'browser':
          final target =
              tabId.trim().isEmpty ? _selectedBrowserTabId : tabId.trim();
          if (target.isEmpty) {
            return;
          }
          final before = _browserTabs.length;
          _browserTabs.removeWhere((tab) => tab.id == target);
          closed = _browserTabs.length != before;
          if (_selectedBrowserTabId == target) {
            _selectedBrowserTabId =
                _browserTabs.isEmpty ? '' : _browserTabs.last.id;
          }
          break;
        case 'markdown':
          final target = tabId.trim().isEmpty
              ? _selectedMarkdownArtifactPath
              : tabId.trim();
          if (target.isEmpty) {
            return;
          }
          final before = _markdownArtifactTabs.length;
          _markdownArtifactTabs.removeWhere((tab) => tab.reviewPath == target);
          closed = _markdownArtifactTabs.length != before;
          if (_selectedMarkdownArtifactPath == target) {
            _selectedMarkdownArtifactPath = _markdownArtifactTabs.isEmpty
                ? ''
                : _markdownArtifactTabs.last.reviewPath;
          }
          break;
        case 'xlsx':
          final target =
              tabId.trim().isEmpty ? _selectedXlsxArtifactPath : tabId.trim();
          if (target.isEmpty) {
            return;
          }
          final before = _xlsxArtifactTabs.length;
          _xlsxArtifactTabs.removeWhere((tab) => tab.reviewPath == target);
          closed = _xlsxArtifactTabs.length != before;
          if (_selectedXlsxArtifactPath == target) {
            _selectedXlsxArtifactPath = _xlsxArtifactTabs.isEmpty
                ? ''
                : _xlsxArtifactTabs.last.reviewPath;
          }
          break;
        case 'file-viewer':
          final target = tabId.trim().isEmpty
              ? _selectedFileViewerArtifactPath
              : tabId.trim();
          if (target.isEmpty) {
            return;
          }
          final before = _fileViewerArtifactTabs.length;
          _fileViewerArtifactTabs
              .removeWhere((tab) => tab.reviewPath == target);
          closed = _fileViewerArtifactTabs.length != before;
          if (_selectedFileViewerArtifactPath == target) {
            _selectedFileViewerArtifactPath = _fileViewerArtifactTabs.isEmpty
                ? ''
                : _fileViewerArtifactTabs.last.reviewPath;
          }
          break;
        case 'plugin':
          final target =
              tabId.trim().isEmpty ? _selectedPluginTabId : tabId.trim();
          if (target.isEmpty) {
            return;
          }
          closed = _openPluginTabIds.remove(target);
          if (_selectedPluginTabId == target) {
            _selectedPluginTabId =
                _openPluginTabIds.isEmpty ? '' : _openPluginTabIds.first;
          }
          break;
        default:
          return;
      }
      _selectFirstOpenRightPanelTab();
    });
    return closed;
  }

  void _closeRightPanelMode(ReviewPanelMode mode) {
    _closeRightPanelCapability(_rightPanelCapabilityIdForMode(mode));
  }

  void _restoreRightPanelMode(ReviewPanelMode mode) {
    if (!_rightPanelCapabilityReleased(_rightPanelCapabilityIdForMode(mode))) {
      return;
    }
    if (mode == ReviewPanelMode.settings) {
      _openSettingsTab();
      return;
    }
    _setHomeState(() {
      switch (mode) {
        case ReviewPanelMode.todos:
          _todosTabOpen = true;
          break;
        case ReviewPanelMode.review:
          _reviewTabOpen = true;
          break;
        case ReviewPanelMode.files:
          _filesTabOpen = true;
          break;
        case ReviewPanelMode.workforce:
          _workforceTabOpen = true;
          break;
        case ReviewPanelMode.settings:
          _settingsTabOpen = true;
          break;
        case ReviewPanelMode.tailscale:
          _tailscaleTabOpen = true;
          break;
        case ReviewPanelMode.monitor:
          _monitorTabOpen = true;
          break;
        case ReviewPanelMode.diagnostics:
          _diagnosticsTabOpen = true;
          break;
        case ReviewPanelMode.providerUsage:
          _providerUsageTabOpen = true;
          break;
        case ReviewPanelMode.googleWorkspace:
          _googleWorkspaceTabOpen = true;
          break;
        case ReviewPanelMode.trellis:
          _trellisTabOpen = true;
          break;
        case ReviewPanelMode.transcriber:
          _transcriberTabOpen = true;
          break;
        case ReviewPanelMode.gsd:
          _gsdTabOpen = true;
          break;
        case ReviewPanelMode.AutoByTaste:
          _autoByTasteTabOpen = true;
          break;
        case ReviewPanelMode.plugin:
          if (_selectedPluginTabId.isNotEmpty) {
            _openPluginTabIds.add(_selectedPluginTabId);
          }
          break;
        case ReviewPanelMode.sessions:
          break;
        case ReviewPanelMode.markdown:
        case ReviewPanelMode.xlsx:
        case ReviewPanelMode.fileViewer:
        case ReviewPanelMode.browser:
          break;
      }
      _reviewMode = effectiveReviewPanelMode(
        mode: mode,
        todosTabOpen: _todosTabOpen,
        reviewTabOpen: _reviewTabOpen,
        filesTabOpen: _filesTabOpen,
        workforceTabOpen: _workforceTabOpen,
        settingsTabOpen: _settingsTabOpen,
        tailscaleTabOpen: _tailscaleTabOpen,
        monitorTabOpen: _monitorTabOpen,
        diagnosticsTabOpen: _diagnosticsTabOpen,
        providerUsageTabOpen: _providerUsageTabOpen,
        googleWorkspaceTabOpen: _googleWorkspaceTabOpen,
        trellisTabOpen: _trellisTabOpen,
        transcriberTabOpen: _transcriberTabOpen,
        sessionsTabOpen: _sessionsTabOpen,
        gsdTabAvailable: _gsdTabAvailable,
        gsdTabOpen: _gsdTabOpen,
        hasPluginTabs: tasteCodePluginsEnabled &&
            tasteCodePluginRightPanelEnabled &&
            _openPluginTabIds.isNotEmpty,
        hasMarkdownTabs: _markdownArtifactTabs.isNotEmpty,
        hasXlsxTabs: _xlsxArtifactTabs.isNotEmpty,
        hasFileViewerTabs: _fileViewerArtifactTabs.isNotEmpty,
        hasBrowserTabs: _browserTabs.isNotEmpty,
        autoByTasteTabAvailable: _autoByTasteTabAvailable,
        autoByTasteTabOpen: _autoByTasteTabOpen,
      );
      _rightPanelVisible = true;
    });
  }

  bool _openRightPanelCapability(String capabilityId, {String tabId = ''}) {
    final id = capabilityId.trim();
    if (id.isEmpty || !_rightPanelCapabilityReleased(id)) {
      return false;
    }
    if ((id == 'plugin' &&
            (!tasteCodePluginsEnabled || !tasteCodePluginRightPanelEnabled)) ||
        (id == 'AutoByTaste' && !tasteCodePluginRightPanelEnabled)) {
      return false;
    }
    if (id.isEmpty) {
      return false;
    }
    if (id == 'settings') {
      _openSettingsPage();
      return true;
    }
    _setHomeState(() {
      switch (id) {
        case 'todos':
          _todosTabOpen = true;
          _reviewMode = ReviewPanelMode.todos;
          break;
        case 'review':
          _reviewTabOpen = true;
          _reviewMode = ReviewPanelMode.review;
          break;
        case 'files':
          _filesTabOpen = true;
          _reviewMode = ReviewPanelMode.files;
          break;
        case 'workforce':
          _workforceTabOpen = true;
          _reviewMode = ReviewPanelMode.workforce;
          break;
        case 'tailscale':
          _tailscaleTabOpen = true;
          _reviewMode = ReviewPanelMode.tailscale;
          break;
        case 'monitor':
          _monitorTabOpen = true;
          _reviewMode = ReviewPanelMode.monitor;
          break;
        case 'diagnostics':
          _diagnosticsTabOpen = true;
          _reviewMode = ReviewPanelMode.diagnostics;
          break;
        case 'provider-usage':
          _providerUsageTabOpen = true;
          _reviewMode = ReviewPanelMode.providerUsage;
          break;
        case 'google-workspace':
        case 'gws':
        case 'gmail':
        case 'sheets':
        case 'docs':
          _googleWorkspaceTabOpen = true;
          _reviewMode = ReviewPanelMode.googleWorkspace;
          break;
        case 'trellis':
          _trellisTabOpen = true;
          _reviewMode = ReviewPanelMode.trellis;
          break;
        case 'transcriber':
          _transcriberTabOpen = true;
          _reviewMode = ReviewPanelMode.transcriber;
          break;
        case 'gsd':
          _gsdTabOpen = true;
          _reviewMode = ReviewPanelMode.gsd;
          break;
        case 'AutoByTaste':
          _autoByTasteTabOpen = true;
          _reviewMode = ReviewPanelMode.AutoByTaste;
          break;
        case 'browser':
          if (tabId.trim().isNotEmpty) {
            _selectedBrowserTabId = tabId.trim();
          } else if (_browserTabs.isNotEmpty) {
            _selectedBrowserTabId = _browserTabs.last.id;
          } else {
            _selectedBrowserTabId = '';
          }
          _reviewMode = ReviewPanelMode.browser;
          break;
        case 'markdown':
          if (tabId.trim().isNotEmpty) {
            _selectedMarkdownArtifactPath = tabId.trim();
          } else if (_markdownArtifactTabs.isNotEmpty) {
            _selectedMarkdownArtifactPath =
                _markdownArtifactTabs.last.reviewPath;
          }
          _reviewMode = ReviewPanelMode.markdown;
          break;
        case 'xlsx':
          if (tabId.trim().isNotEmpty) {
            _selectedXlsxArtifactPath = tabId.trim();
          } else if (_xlsxArtifactTabs.isNotEmpty) {
            _selectedXlsxArtifactPath = _xlsxArtifactTabs.last.reviewPath;
          }
          _reviewMode = ReviewPanelMode.xlsx;
          break;
        case 'file-viewer':
          if (tabId.trim().isNotEmpty) {
            _selectedFileViewerArtifactPath = tabId.trim();
          } else if (_fileViewerArtifactTabs.isNotEmpty) {
            _selectedFileViewerArtifactPath =
                _fileViewerArtifactTabs.last.reviewPath;
          }
          _reviewMode = ReviewPanelMode.fileViewer;
          break;
        case 'plugin':
          if (tabId.trim().isNotEmpty) {
            _openPluginTabIds.add(tabId.trim());
            _selectedPluginTabId = tabId.trim();
          } else if (_openPluginTabIds.isNotEmpty) {
            _selectedPluginTabId = _openPluginTabIds.first;
          }
          _reviewMode = ReviewPanelMode.plugin;
          break;
        default:
          return;
      }
      _rightPanelVisible = true;
    });
    final opened = id == 'todos' ||
        id == 'review' ||
        id == 'files' ||
        id == 'workforce' ||
        id == 'tailscale' ||
        id == 'monitor' ||
        id == 'diagnostics' ||
        id == 'provider-usage' ||
        id == 'google-workspace' ||
        id == 'gws' ||
        id == 'gmail' ||
        id == 'sheets' ||
        id == 'docs' ||
        id == 'trellis' ||
        id == 'transcriber' ||
        id == 'gsd' ||
        id == 'AutoByTaste' ||
        id == 'browser' ||
        (id == 'markdown' && _markdownArtifactTabs.isNotEmpty) ||
        (id == 'xlsx' && _xlsxArtifactTabs.isNotEmpty) ||
        (id == 'file-viewer' && _fileViewerArtifactTabs.isNotEmpty) ||
        (id == 'plugin' && _selectedPluginTabId.isNotEmpty);
    if (opened) {
      _openMobileRightPanelIfNeeded();
    }
    return opened;
  }

  String _rightPanelCapabilityIdForMode(ReviewPanelMode mode) {
    switch (mode) {
      case ReviewPanelMode.todos:
        return 'todos';
      case ReviewPanelMode.review:
        return 'review';
      case ReviewPanelMode.files:
        return 'files';
      case ReviewPanelMode.workforce:
        return 'workforce';
      case ReviewPanelMode.settings:
        return 'settings';
      case ReviewPanelMode.tailscale:
        return 'tailscale';
      case ReviewPanelMode.monitor:
        return 'monitor';
      case ReviewPanelMode.diagnostics:
        return 'diagnostics';
      case ReviewPanelMode.providerUsage:
        return 'provider-usage';
      case ReviewPanelMode.googleWorkspace:
        return 'google-workspace';
      case ReviewPanelMode.trellis:
        return 'trellis';
      case ReviewPanelMode.transcriber:
        return 'transcriber';
      case ReviewPanelMode.gsd:
        return 'gsd';
      case ReviewPanelMode.markdown:
        return 'markdown';
      case ReviewPanelMode.xlsx:
        return 'xlsx';
      case ReviewPanelMode.fileViewer:
        return 'file-viewer';
      case ReviewPanelMode.browser:
        return 'browser';
      case ReviewPanelMode.AutoByTaste:
        return 'AutoByTaste';
      case ReviewPanelMode.plugin:
        return 'plugin';
      case ReviewPanelMode.sessions:
        return 'sessions';
    }
  }

  Future<RightPanelCommandResult> _executePluginRightPanelCommand(
    String commandId,
    RightPanelCommand command,
  ) async {
    if (!tasteCodePluginsEnabled || !tasteCodePluginRightPanelEnabled) {
      return RightPanelCommandResult.failed(
        commandId: commandId,
        message: 'Plugin right-panel actions are disabled for this build',
      );
    }
    final pluginId = command.payloadString('pluginId');
    final tabId = command.payloadString('tabId');
    final actionId = command.payloadString('actionId');
    final input = command.payloadString('input');
    for (final plugin in _plugins) {
      if (!plugin.enabled || plugin.id != pluginId) {
        continue;
      }
      for (final tab in plugin.ui.rightSidebarTabs) {
        if (tab.id != tabId) {
          continue;
        }
        for (final action in tab.actions) {
          if (action.id != actionId) {
            continue;
          }
          final key = pluginRightSidebarTabKey(plugin, tab);
          _selectPluginSidebarTab(key);
          await _runPluginSidebarAction(plugin, tab, action, input);
          return RightPanelCommandResult.ok(
            commandId: commandId,
            message: 'Ran plugin action: ${action.label}',
            selectedCapabilityId: 'plugin',
            openedTabId: key,
          );
        }
      }
    }
    return RightPanelCommandResult.failed(
      commandId: commandId,
      message: 'Unknown plugin right-panel action',
    );
  }

  void _selectPluginSidebarTab(String key) {
    if (!tasteCodePluginsEnabled || !tasteCodePluginRightPanelEnabled) {
      return;
    }
    if (key.trim().isEmpty) {
      return;
    }
    _setHomeState(() {
      _openPluginTabIds.add(key);
      _selectedPluginTabId = key;
      _reviewMode = ReviewPanelMode.plugin;
      _rightPanelVisible = true;
    });
  }

  void _closePluginSidebarTab(String key) {
    _setHomeState(() {
      _openPluginTabIds.remove(key);
      if (_selectedPluginTabId == key) {
        _selectedPluginTabId =
            _openPluginTabIds.isEmpty ? '' : _openPluginTabIds.first;
      }
      if (_reviewMode == ReviewPanelMode.plugin &&
          !_openPluginTabIds.contains(_selectedPluginTabId)) {
        _selectFirstOpenRightPanelTab();
      }
    });
  }

  void _restorePluginSidebarTab(String key) {
    if (!tasteCodePluginsEnabled || !tasteCodePluginRightPanelEnabled) {
      return;
    }
    if (key.trim().isEmpty) {
      return;
    }
    _setHomeState(() {
      _openPluginTabIds.add(key);
      _selectedPluginTabId = key;
      _reviewMode = ReviewPanelMode.plugin;
      _rightPanelVisible = true;
    });
  }

  Future<void> _runPluginSidebarAction(
    PluginSummaryItem plugin,
    PluginRightSidebarTabItem tab,
    PluginRightSidebarActionItem action,
    String input,
  ) {
    final execution = pluginRightSidebarActionExecution(tab, action);
    final display = pluginSidebarActionDisplayText(
      plugin: plugin,
      action: action,
    );
    final prompt = execution == pluginActionExecutionDirect
        ? pluginSidebarDirectActionPrompt(
            plugin: plugin,
            tab: tab,
            action: action,
            input: input,
          )
        : pluginSidebarAssistantWorkflowPrompt(
            plugin: plugin,
            tab: tab,
            action: action,
            input: input,
          );
    return _submitPrompt(prompt, displayText: display);
  }
}
