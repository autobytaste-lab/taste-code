// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class ProjectAutoByTasteState {
  const ProjectAutoByTasteState({
    required this.projectId,
    required this.active,
    required this.skill,
    this.mode = '',
    this.requirement = '',
    this.autoClearSpecGate = false,
    this.workflowStage = '',
    this.selectedSkills = const [],
    required this.status,
    required this.blocked,
    required this.nextRequired,
    required this.milestones,
    required this.availableActions,
    this.specPath = '',
    this.specCommit = '',
    this.message = '',
    this.lastError,
  });

  const ProjectAutoByTasteState.inactive()
      : projectId = '',
        active = false,
        skill = '',
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        selectedSkills = const [],
        status = 'inactive',
        blocked = false,
        nextRequired = '',
        milestones = const {},
        availableActions = const [],
        specPath = '',
        specCommit = '',
        message = '',
        lastError = null;

  factory ProjectAutoByTasteState.fromJson(Object? json) {
    final data = _jsonMap(json);
    final status = _string(data['status']);
    return ProjectAutoByTasteState(
      projectId: _string(data['project_id']),
      active: data['active'] == true,
      skill: _string(data['skill']),
      mode: _string(data['mode']),
      requirement: _string(data['requirement']),
      autoClearSpecGate: data['auto_clear_spec_gate'] == true,
      workflowStage: _string(data['workflow_stage']),
      selectedSkills: _list(data['selected_skills']).map(_string).toList(),
      status: status.isEmpty ? 'inactive' : status,
      blocked: data['blocked'] == true,
      nextRequired: _string(data['next_required']),
      milestones: {
        for (final entry in _jsonMap(data['milestones']).entries)
          entry.key: entry.value == true,
      },
      availableActions: _list(data['available_actions'])
          .map((item) => AutoByTasteActionItem.fromJson(item))
          .toList(),
      specPath: _string(data['spec_path']),
      specCommit: _string(data['spec_commit']),
      message: _string(data['message']),
      lastError: data['last_error'] == null
          ? null
          : AutoByTasteValidationError.fromJson(data['last_error']),
    );
  }

  final String projectId;
  final bool active;
  final String skill;
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final List<String> selectedSkills;
  final String status;
  final bool blocked;
  final String nextRequired;
  final Map<String, bool> milestones;
  final List<AutoByTasteActionItem> availableActions;
  final String specPath;
  final String specCommit;
  final String message;
  final AutoByTasteValidationError? lastError;

  ProjectAutoByTasteState copyWith({
    String? projectId,
    bool? active,
    String? skill,
    String? mode,
    String? requirement,
    bool? autoClearSpecGate,
    String? workflowStage,
    List<String>? selectedSkills,
    String? status,
    bool? blocked,
    String? nextRequired,
    Map<String, bool>? milestones,
    List<AutoByTasteActionItem>? availableActions,
    String? specPath,
    String? specCommit,
    String? message,
    AutoByTasteValidationError? lastError,
    bool clearLastError = false,
  }) {
    return ProjectAutoByTasteState(
      projectId: projectId ?? this.projectId,
      active: active ?? this.active,
      skill: skill ?? this.skill,
      mode: mode ?? this.mode,
      requirement: requirement ?? this.requirement,
      autoClearSpecGate: autoClearSpecGate ?? this.autoClearSpecGate,
      workflowStage: workflowStage ?? this.workflowStage,
      selectedSkills: selectedSkills ?? this.selectedSkills,
      status: status ?? this.status,
      blocked: blocked ?? this.blocked,
      nextRequired: nextRequired ?? this.nextRequired,
      milestones: milestones ?? this.milestones,
      availableActions: availableActions ?? this.availableActions,
      specPath: specPath ?? this.specPath,
      specCommit: specCommit ?? this.specCommit,
      message: message ?? this.message,
      lastError: clearLastError ? null : lastError ?? this.lastError,
    );
  }

  bool get isTransformer => mode == 'transformer';

  ProjectAutoByTasteState withError(AutoByTasteValidationError error) {
    return copyWith(lastError: error);
  }

  ProjectAutoByTasteState withoutError() {
    return copyWith(clearLastError: true);
  }
}

class AutoByTasteActionItem {
  const AutoByTasteActionItem({
    required this.id,
    required this.label,
    this.skill = '',
    this.description = '',
  });

  factory AutoByTasteActionItem.fromJson(Object? json) {
    final data = _jsonMap(json);
    return AutoByTasteActionItem(
      id: _string(data['id']),
      label: _string(data['label']),
      skill: _string(data['skill']),
      description: _string(data['description']),
    );
  }

  final String id;
  final String label;
  final String skill;
  final String description;
}

class AutoByTasteValidationError {
  const AutoByTasteValidationError({
    required this.code,
    required this.message,
    this.milestone = '',
    this.nextRequired = '',
    this.missingPrerequisites = const [],
  });

  factory AutoByTasteValidationError.fromJson(Object? json) {
    final data = _jsonMap(json);
    return AutoByTasteValidationError(
      code: _string(data['code']),
      message: _string(data['message']),
      milestone: _string(data['milestone']),
      nextRequired: _string(data['next_required']),
      missingPrerequisites: _list(data['missing_prerequisites'])
          .map(_string)
          .where((value) => value.isNotEmpty)
          .toList(),
    );
  }

  final String code;
  final String message;
  final String milestone;
  final String nextRequired;
  final List<String> missingPrerequisites;
}

class ProjectAutoByTasteStreamEvent {
  const ProjectAutoByTasteStreamEvent({
    required this.type,
    required this.projectId,
    required this.connected,
    this.state,
  });

  factory ProjectAutoByTasteStreamEvent.fromSseFrame(String frame) {
    final eventLine = frame
        .split('\n')
        .firstWhere((line) => line.startsWith('event:'), orElse: () => '');
    final eventType =
        eventLine.startsWith('event:') ? eventLine.substring(6).trim() : '';
    final dataLines = frame
        .split('\n')
        .where((line) => line.startsWith('data:'))
        .map((line) => line.substring(5).trim())
        .join('\n');
    if (dataLines.isEmpty) {
      return ProjectAutoByTasteStreamEvent(
        type: eventType,
        projectId: '',
        connected: eventType == 'ready',
      );
    }
    final decoded = _jsonMap(jsonDecode(dataLines));
    final stateJson = decoded['state'];
    return ProjectAutoByTasteStreamEvent(
      type: _string(decoded['type']).isEmpty
          ? eventType
          : _string(decoded['type']),
      projectId: _string(decoded['project_id']),
      connected: true,
      state:
          stateJson == null ? null : ProjectAutoByTasteState.fromJson(stateJson),
    );
  }

  final String type;
  final String projectId;
  final bool connected;
  final ProjectAutoByTasteState? state;
}

ProjectAutoByTasteState applyAutoByTasteRestState(
  ProjectAutoByTasteState previous,
  ProjectAutoByTasteState next,
) {
  return next.withoutError();
}

ProjectAutoByTasteState preserveAutoByTasteStateOnFailure(
  ProjectAutoByTasteState previous, {
  required String code,
  required String message,
}) {
  return previous.withError(AutoByTasteValidationError(
    code: code,
    message: message,
  ));
}

bool shouldMarkAutoByTasteStreamConnected(ProjectAutoByTasteStreamEvent event) {
  return event.connected || event.state != null || event.type.trim().isNotEmpty;
}

bool shouldOpenAutoByTasteTabForState(ProjectAutoByTasteState state) {
  return state.active;
}

String autoByTasteStatusLabel(String status) {
  switch (status) {
    case 'active':
      return 'Active';
    case 'awaiting_user_review':
      return 'Awaiting review';
    case 'cleared':
      return 'Cleared';
    default:
      return 'Inactive';
  }
}

bool canRequestAutoByTasteMilestone(
  ProjectAutoByTasteState state,
  String milestone,
) {
  return state.nextRequired == milestone &&
      (!state.milestones.containsKey(milestone) ||
          state.milestones[milestone] == false);
}

ProjectAutoByTasteState projectAutoByTasteStateFromRuntimeStatus(
  RuntimeAutoByTasteStatus status, {
  required String projectId,
}) {
  if (!status.active) {
    return const ProjectAutoByTasteState.inactive();
  }
  return ProjectAutoByTasteState(
    projectId: projectId.trim(),
    active: status.active,
    skill: status.skill,
    mode: status.mode,
    requirement: status.requirement,
    autoClearSpecGate: status.autoClearSpecGate,
    workflowStage: status.workflowStage,
    selectedSkills: status.selectedSkills,
    status: status.status.trim().isEmpty ? 'active' : status.status,
    blocked: status.blocked,
    nextRequired: status.nextRequired,
    milestones: status.milestones,
    availableActions: const [],
    specPath: status.specPath,
    specCommit: status.specCommit,
    message: status.message,
  );
}

class RuntimeAutoByTasteStatus {
  const RuntimeAutoByTasteStatus({
    required this.active,
    required this.skill,
    required this.mode,
    required this.requirement,
    required this.autoClearSpecGate,
    required this.workflowStage,
    required this.gate,
    required this.status,
    required this.nextRequired,
    required this.blocked,
    required this.specPath,
    required this.specCommit,
    required this.message,
    this.milestones = const {},
    this.selectedSkills = const [],
  });

  const RuntimeAutoByTasteStatus.inactive()
      : active = false,
        skill = '',
        mode = '',
        requirement = '',
        autoClearSpecGate = false,
        workflowStage = '',
        gate = '',
        status = 'inactive',
        nextRequired = '',
        blocked = false,
        specPath = '',
        specCommit = '',
        message = '',
        milestones = const {},
        selectedSkills = const [];

  factory RuntimeAutoByTasteStatus.fromJson(Object? json) {
    if (json is! Map) {
      return const RuntimeAutoByTasteStatus.inactive();
    }
    return RuntimeAutoByTasteStatus(
      active: json['active'] == true,
      skill: _string(json['skill']),
      mode: _string(json['mode']),
      requirement: _string(json['requirement']),
      autoClearSpecGate: json['auto_clear_spec_gate'] == true,
      workflowStage: _string(json['workflow_stage']),
      gate: _string(json['gate']),
      status: _string(json['status'], fallback: 'inactive'),
      nextRequired: _string(json['next_required']),
      blocked: json['blocked'] == true,
      specPath: _string(json['spec_path']),
      specCommit: _string(json['spec_commit']),
      message: _string(json['message']),
      milestones: {
        for (final entry in _jsonMap(json['milestones']).entries)
          entry.key: entry.value == true,
      },
      selectedSkills: _list(json['selected_skills']).map(_string).toList(),
    );
  }

  final bool active;
  final String skill;
  final String mode;
  final String requirement;
  final bool autoClearSpecGate;
  final String workflowStage;
  final String gate;
  final String status;
  final String nextRequired;
  final bool blocked;
  final String specPath;
  final String specCommit;
  final String message;
  final Map<String, bool> milestones;
  final List<String> selectedSkills;

  String get label {
    if (!active) {
      return 'AutoByTaste inactive';
    }
    final stateLabel = switch (status) {
      'awaiting_user_review' => 'awaiting user review',
      'cleared' => 'cleared',
      _ => 'gate active',
    };
    final name = skill.trim().isEmpty ? 'AutoByTaste' : skill.trim();
    if (mode == 'transformer') {
      return '$name · transformer · $stateLabel';
    }
    return '$name · $stateLabel';
  }
}
