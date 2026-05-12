// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeSuperpower on _TasteCodeHomeState {
  String _selectedGatewayProjectID() {
    final workspace = _workspacePath;
    return normalizeWorkspacePath(workspace).hashCode.toString();
  }

  Future<void> _loadProjectSuperpower() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    try {
      final state = await _api.fetchProjectSuperpower(projectID);
      if (!mounted) {
        return;
      }
      _setHomeState(() => _applyProjectSuperpowerState(state));
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _superpowerConnected = false;
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_refresh_failed',
          message: 'Superpower refresh failed',
        );
      });
    }
  }

  void _subscribeProjectSuperpower(String projectID) {
    unawaited(_superpowerSubscription?.cancel());
    _superpowerSubscription =
        _api.streamProjectSuperpowerEvents(projectID).listen(
      (event) {
        if (!mounted) {
          return;
        }
        _setHomeState(() {
          if (shouldMarkSuperpowerStreamConnected(event)) {
            _superpowerConnected = true;
          }
          final state = event.state;
          if (state != null) {
            _applyProjectSuperpowerState(state);
          }
        });
      },
      onError: (_) {
        if (!mounted) {
          return;
        }
        _setHomeState(() => _superpowerConnected = false);
      },
      onDone: () {
        if (!mounted) {
          return;
        }
        _setHomeState(() => _superpowerConnected = false);
      },
    );
  }

  Future<void> _startProjectSuperpower(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty) {
      return;
    }
    _setHomeState(() => _superpowerBusy = true);
    try {
      final state = await _api.startProjectSuperpower(
        projectID,
        args: trimmedRequirement,
      );
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _rightPanelVisible = true;
        _superpowerTabOpen = true;
        _reviewMode = ReviewPanelMode.superpower;
        _applyProjectSuperpowerState(state);
      });
      _subscribeProjectSuperpower(projectID);
      unawaited(_submitPrompt(
        trimmedRequirement.isEmpty
            ? superpowerWorkflowPrompt('brainstorm')
            : superpowerRunPrompt('brainstorming', trimmedRequirement),
        displayText: trimmedRequirement.isEmpty
            ? 'Start brainstorming'
            : 'Start brainstorming: $trimmedRequirement',
      ));
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_start_failed',
          message: 'Superpower start failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _startProjectTransformerSuperpower(String requirement) async {
    final projectID = _selectedGatewayProjectID();
    final trimmedRequirement = requirement.trim();
    if (projectID.isEmpty || trimmedRequirement.isEmpty) {
      return;
    }
    _setHomeState(() => _superpowerBusy = true);
    try {
      final state = await _api.startProjectSuperpower(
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
        _superpowerTabOpen = true;
        _reviewMode = ReviewPanelMode.superpower;
        _applyProjectSuperpowerState(state);
      });
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_transformer_start_failed',
          message: 'Transformer mode start failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _requestProjectSuperpowerMilestone(String milestone) async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    _setHomeState(() => _superpowerBusy = true);
    try {
      final state =
          await _api.requestProjectSuperpowerMilestone(projectID, milestone);
      if (!mounted) {
        return;
      }
      _setHomeState(() => _applyProjectSuperpowerState(state));
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_milestone_failed',
          message: 'Superpower milestone update failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _superpowerBusy = false);
      }
    }
  }

  Future<void> _approveProjectSuperpower() async {
    final projectID = _selectedGatewayProjectID();
    if (projectID.isEmpty) {
      return;
    }
    _setHomeState(() => _superpowerBusy = true);
    try {
      final state = await _api.approveProjectSuperpower(projectID);
      if (!mounted) {
        return;
      }
      _setHomeState(() => _applyProjectSuperpowerState(state));
      _subscribeProjectSuperpower(projectID);
    } catch (_) {
      if (!mounted) {
        return;
      }
      _setHomeState(() {
        _projectSuperpower = preserveSuperpowerStateOnFailure(
          _projectSuperpower,
          code: 'superpower_approval_failed',
          message: 'Superpower approval failed',
        );
      });
    } finally {
      if (mounted) {
        _setHomeState(() => _superpowerBusy = false);
      }
    }
  }
}
