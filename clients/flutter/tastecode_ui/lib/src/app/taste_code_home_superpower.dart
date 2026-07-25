// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeAutoByTaste on _TasteCodeHomeState {
  String _selectedGatewayProjectID() {
    final workspace = _workspacePath;
    return normalizeWorkspacePath(workspace).hashCode.toString();
  }

  Future<void> _loadProjectAutoByTaste() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    try {
      final state = await _api.fetchProjectAutoByTaste(projectID);
      if (!mounted) {
        return;
      }
      _setHomeState(() => _applyProjectAutoByTasteState(state));
      _subscribeProjectAutoByTaste(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _autoByTasteConnected = false;
        _projectAutoByTaste = preserveAutoByTasteStateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_refresh_failed',
          message: 'AutoByTaste refresh failed',
        );
      });
    }
  }

  void _subscribeProjectAutoByTaste(String projectID) {
    unawaited(_autoByTasteSubscription?.cancel());
    _autoByTasteSubscription =
        _api.streamProjectAutoByTasteEvents(projectID).listen(
      (event) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          if (shouldMarkAutoByTasteStreamConnected(event)) {
            _autoByTasteConnected = true;
          }
          final state = event.state;
          if (state != null) {
            _applyProjectAutoByTasteState(state);
          }
        });
      },
      onError: (_) {
        if (!mounted) {
          return;
        }
        _setHomeState(() => _autoByTasteConnected = false);
      },
      onDone: () {
        if (!mounted) {
          return;
        }
        _setHomeState(() => _autoByTasteConnected = false);
      },
    );
  }

  Future<void> _startProjectAutoByTaste(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty) {
      return;
    }
    _setHomeState(() => _autoByTasteBusy = true);
    try {
      final state = await _api.startProjectAutoByTaste(
        projectID,
        args: trimmedRequirement,
      );
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _rightPanelVisible = true;
        _autoByTasteTabOpen = true;
        _reviewMode = ReviewPanelMode.AutoByTaste;
        _applyProjectAutoByTasteState(state);
      });
      _subscribeProjectAutoByTaste(projectID);
      unawaited(_submitPrompt(
        trimmedRequirement.isEmpty
            ? AutoByTasteWorkflowPrompt('brainstorm')
            : AutoByTasteRunPrompt('brainstorming', trimmedRequirement),
        displayText: trimmedRequirement.isEmpty
            ? 'Start brainstorming'
            : 'Start brainstorming: $trimmedRequirement',
      ));
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectAutoByTaste = preserveAutoByTasteStateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_start_failed',
          message: 'AutoByTaste start failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _autoByTasteBusy = false);
      }
    }
  }

  Future<void> _startProjectTransformerAutoByTaste(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty || trimmedRequirement.isEmpty) {
      return;
    }
    _setHomeState(() => _autoByTasteBusy = true);
    try {
      final state = await _api.startProjectAutoByTaste(
        projectID,
        skill: 'brainstorming',
        args: trimmedRequirement,
        mode: 'transformer',
      );
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _rightPanelVisible = true;
        _autoByTasteTabOpen = true;
        _reviewMode = ReviewPanelMode.AutoByTaste;
        _applyProjectAutoByTasteState(state);
      });
      _subscribeProjectAutoByTaste(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectAutoByTaste = preserveAutoByTasteStateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_transformer_start_failed',
          message: 'Transformer mode start failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _autoByTasteBusy = false);
      }
    }
  }

  Future<void> _requestProjectAutoByTasteMilestone(String milestone) async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    _setHomeState(() => _autoByTasteBusy = true);
    try {
      final state =
          await _api.requestProjectAutoByTasteMilestone(projectID, milestone);
      if (!mounted) {
        return;
      }
      _setHomeState(() => _applyProjectAutoByTasteState(state));
      _subscribeProjectAutoByTaste(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectAutoByTaste = preserveAutoByTasteStateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_milestone_failed',
          message: 'AutoByTaste milestone update failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _autoByTasteBusy = false);
      }
    }
  }

  Future<void> _approveProjectAutoByTaste() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    _setHomeState(() => _autoByTasteBusy = true);
    try {
      final state = await _api.approveProjectAutoByTaste(projectID);
      if (!mounted) {
        return;
      }
      _setHomeState(() => _applyProjectAutoByTasteState(state));
      _subscribeProjectAutoByTaste(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectAutoByTaste = preserveAutoByTasteStateOnFailure(
          _projectAutoByTaste,
          code: 'AutoByTaste_approval_failed',
          message: 'AutoByTaste approval failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _autoByTasteBusy = false);
      }
    }
  }
}
