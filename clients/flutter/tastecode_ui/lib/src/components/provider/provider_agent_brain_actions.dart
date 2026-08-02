// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

extension _ProviderAgentBrainActions on _ProviderSettingsPanelState {
  bool _isCustomAgentRole(_AgentRoleDraft draft) =>
      draft.custom && !_curatedAgentRoles.contains(draft.role);

  Future<void> _addCustomAgentBrainRole() async {
    final controller = TextEditingController();
    final role = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Add custom Agent Brain'),
        content: TextField(
          controller: controller,
          autofocus: true,
          textInputAction: TextInputAction.done,
          decoration: const InputDecoration(
            labelText: 'Brain name',
            hintText: 'e.g. SEO, Security, Database, Growth',
          ),
          onSubmitted: (_) => Navigator.of(context).pop(controller.text.trim()),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(controller.text.trim()),
            child: const Text('Add brain'),
          ),
        ],
      ),
    );
    controller.dispose();
    if (role == null) {
      return;
    }
    final cleaned = _cleanProviderId(role);
    if (cleaned.isEmpty) {
      return;
    }
    _setProviderState(() {
      if (_roleDrafts.any((draft) => draft.role == cleaned)) {
        _localError =
            'Agent Brain "${_titleFromProviderId(cleaned)}" already exists.';
        return;
      }
      _roleDrafts.add(_AgentRoleDraft(
        role: cleaned,
        modelEntryIds: const [],
        custom: true,
      ));
      _localError = null;
      _dirty = true;
    });
  }

  void _removeCustomAgentBrainRole(_AgentRoleDraft draft) {
    if (!_isCustomAgentRole(draft)) {
      return;
    }
    _setProviderState(() {
      _roleDrafts.removeWhere((candidate) => candidate.role == draft.role);
      _dirty = true;
    });
  }

  void _setRoleModelSelected(String role, String modelId, bool selected) {
    _setProviderState(() {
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
    _setProviderState(() {
      final draft = _roleDrafts.firstWhere((draft) => draft.role == role);
      draft.modelEntryIds.remove(modelId);
      draft.modelEntryIds.insert(0, modelId);
      _dirty = true;
    });
  }

  void _addRoleFallbackModel(String role, String modelId) {
    _setProviderState(() {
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
    _setProviderState(() {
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
    _setProviderState(() {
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
    _setProviderState(() {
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
}
