// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class WorkforceLedgerPruneRequest {
  const WorkforceLedgerPruneRequest({
    required this.workspaceRoot,
    this.teamId,
    this.agentId,
    this.type,
    this.before,
    this.keepLast,
    this.dryRun = true,
  });

  final String workspaceRoot;
  final String? teamId;
  final String? agentId;
  final String? type;
  final DateTime? before;
  final int? keepLast;
  final bool dryRun;

  Map<String, dynamic> toJson() {
    final trimmedWorkspace = workspaceRoot.trim();
    final trimmedTeamId = teamId?.trim() ?? '';
    final trimmedAgentId = agentId?.trim() ?? '';
    final trimmedType = type?.trim() ?? '';
    return <String, dynamic>{
      if (trimmedWorkspace.isNotEmpty) 'workspace_root': trimmedWorkspace,
      if (trimmedTeamId.isNotEmpty) 'team_id': trimmedTeamId,
      if (trimmedAgentId.isNotEmpty) 'agent_id': trimmedAgentId,
      if (trimmedType.isNotEmpty) 'type': trimmedType,
      if (before != null) 'before': before!.toUtc().toIso8601String(),
      if ((keepLast ?? 0) > 0) 'keep_last': keepLast,
      'dry_run': dryRun,
    };
  }
}

class WorkforceLedgerPruneResult {
  WorkforceLedgerPruneResult({
    required this.path,
    required this.totalEvents,
    required this.prunedEvents,
    required this.keptEvents,
    required this.dryRun,
  });

  factory WorkforceLedgerPruneResult.fromJson(Map<String, dynamic> json) {
    return WorkforceLedgerPruneResult(
      path: _string(json['path']),
      totalEvents: _int(json['total_events'] ?? json['totalEvents']),
      prunedEvents: _int(json['pruned_events'] ?? json['prunedEvents']),
      keptEvents: _int(json['kept_events'] ?? json['keptEvents']),
      dryRun: _bool(json['dry_run'] ?? json['dryRun']),
    );
  }

  final String path;
  final int totalEvents;
  final int prunedEvents;
  final int keptEvents;
  final bool dryRun;
}

class WorkforceLedgerPruneResponse {
  WorkforceLedgerPruneResponse({
    required this.source,
    required this.workspaceRoot,
    required this.path,
    required this.result,
    required this.workforce,
    required this.count,
  });

  factory WorkforceLedgerPruneResponse.fromJson(Map<String, dynamic> json) {
    final snapshot = _jsonMap(json['snapshot']);
    return WorkforceLedgerPruneResponse(
      source: _string(json['source']),
      workspaceRoot: _string(json['workspace_root'] ?? json['workspaceRoot']),
      path: _string(json['path']),
      result: WorkforceLedgerPruneResult.fromJson(_jsonMap(json['result'])),
      workforce: RuntimeWorkforce.fromJson({
        ...snapshot,
        if (_string(json['source']).trim().isNotEmpty)
          'source': _string(json['source']),
      }),
      count: _int(json['count']),
    );
  }

  final String source;
  final String workspaceRoot;
  final String path;
  final WorkforceLedgerPruneResult result;
  final RuntimeWorkforce workforce;
  final int count;
}

class RuntimeWorkforce {
  RuntimeWorkforce({
    required this.source,
    required this.teams,
    required this.agents,
  });

  factory RuntimeWorkforce.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforce(
      source: _string(json['source']),
      teams: _list(json['teams'])
          .map((item) => RuntimeWorkforceTeam.fromJson(_jsonMap(item)))
          .where(
              (team) => team.teamId.trim().isNotEmpty || team.agents.isNotEmpty)
          .toList(),
      agents: _list(json['agents'])
          .map((item) => RuntimeWorkforceAgent.fromJson(_jsonMap(item)))
          .where((agent) => agent.agentId.trim().isNotEmpty)
          .toList(),
    );
  }

  final String source;
  final List<RuntimeWorkforceTeam> teams;
  final List<RuntimeWorkforceAgent> agents;

  List<String> get teamIds => teams
      .map((team) => team.teamId.trim())
      .where((teamId) => teamId.isNotEmpty)
      .toList(growable: false);

  int get totalAgents {
    final nested = teams.fold<int>(0, (total, team) => total + team.agentCount);
    return nested + agents.length;
  }

  int get activeAgentCount {
    var total = 0;
    for (final team in teams) {
      final activeAgentLines =
          team.agents.where((agent) => !agent.isTerminal).length;
      if (activeAgentLines > 0) {
        total += activeAgentLines;
        continue;
      }
      if (!team.isTerminal) {
        total += math.max(1, team.summary.running);
      }
    }
    total += agents.where((agent) => !agent.isTerminal).length;
    return total;
  }

  int get failedAgents {
    final nested = teams.fold<int>(0, (total, team) {
      final failedLines = team.agents
          .where((agent) => isFailedWorkforceStatus(agent.status))
          .length;
      return total + math.max(team.summary.failed, failedLines);
    });
    final standalone =
        agents.where((agent) => isFailedWorkforceStatus(agent.status)).length;
    return nested + standalone;
  }

  bool get isEmpty => teams.isEmpty && agents.isEmpty;

  bool get hasActiveAgents {
    for (final team in teams) {
      if (!team.isTerminal) {
        return true;
      }
    }
    for (final agent in agents) {
      if (!agent.isTerminal) {
        return true;
      }
    }
    return false;
  }

  List<RuntimeWorkforceAgent> get activeAgents {
    final all = <RuntimeWorkforceAgent>[
      for (final team in teams) ...team.agents,
      ...agents,
    ];
    int rank(RuntimeWorkforceAgent agent) {
      if (isActiveWorkforceStatus(agent.status)) {
        return 0;
      }
      if (agent.error.trim().isNotEmpty ||
          agent.blocker.trim().isNotEmpty ||
          isFailedWorkforceStatus(agent.status)) {
        return 1;
      }
      if (agent.isTerminal) {
        return 3;
      }
      return 2;
    }

    return all.toList(growable: false)
      ..sort((a, b) {
        final byRank = rank(a).compareTo(rank(b));
        if (byRank != 0) {
          return byRank;
        }
        final aActivity = a.displayActivity.trim().isNotEmpty ? 0 : 1;
        final bActivity = b.displayActivity.trim().isNotEmpty ? 0 : 1;
        final byActivity = aActivity.compareTo(bActivity);
        if (byActivity != 0) {
          return byActivity;
        }
        return a.displayName.compareTo(b.displayName);
      });
  }

  RuntimeWorkforce filterToTracked(RuntimeWorkforce tracked) {
    final trackedTeamIds = <String>{};
    final trackedAgentIds = <String>{};
    for (final team in tracked.teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty) {
        trackedTeamIds.add(teamId);
      }
      for (final agent in team.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          trackedAgentIds.add(agentId);
        }
      }
    }
    for (final agent in tracked.agents) {
      final agentId = agent.agentId.trim();
      if (agentId.isNotEmpty) {
        trackedAgentIds.add(agentId);
      }
    }
    if (trackedTeamIds.isEmpty && trackedAgentIds.isEmpty) {
      return RuntimeWorkforce(
          source: source, teams: const [], agents: const []);
    }

    final includedAgentIds = <String>{};
    final filteredTeams = <RuntimeWorkforceTeam>[];
    for (final team in teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty && trackedTeamIds.contains(teamId)) {
        filteredTeams.add(team);
        for (final agent in team.agents) {
          final agentId = agent.agentId.trim();
          if (agentId.isNotEmpty) {
            includedAgentIds.add(agentId);
          }
        }
        continue;
      }
      final teamAgents = team.agents.where((agent) {
        final agentId = agent.agentId.trim();
        return agentId.isNotEmpty && trackedAgentIds.contains(agentId);
      }).toList(growable: false);
      if (teamAgents.isEmpty) {
        if (teamId.isNotEmpty && trackedTeamIds.contains(teamId)) {
          filteredTeams.add(team);
          for (final agent in team.agents) {
            final agentId = agent.agentId.trim();
            if (agentId.isNotEmpty) {
              includedAgentIds.add(agentId);
            }
          }
        }
        continue;
      }
      filteredTeams.add(team.copyWith(
        agentCount: teamAgents.length,
        summary: RuntimeWorkforceSummary.fromAgents(teamAgents),
        agents: teamAgents,
      ));
      for (final agent in teamAgents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          includedAgentIds.add(agentId);
        }
      }
    }

    final filteredAgents = agents.where((agent) {
      final agentId = agent.agentId.trim();
      final teamId = agent.teamId.trim();
      return agentId.isNotEmpty &&
          !includedAgentIds.contains(agentId) &&
          (trackedAgentIds.contains(agentId) ||
              (teamId.isNotEmpty && trackedTeamIds.contains(teamId)));
    }).toList(growable: false);

    return RuntimeWorkforce(
      source: source,
      teams: filteredTeams,
      agents: filteredAgents,
    );
  }

  RuntimeWorkforce mergeMissingTrackedAgents(RuntimeWorkforce tracked) {
    if (tracked.isEmpty || isEmpty) {
      return this;
    }

    final trackedTeamsById = <String, RuntimeWorkforceTeam>{};
    for (final team in tracked.teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty) {
        trackedTeamsById[teamId] = team;
      }
    }

    final mergedTeams = <RuntimeWorkforceTeam>[];
    final mergedTeamIds = <String>{};
    final includedAgentIds = <String>{};

    RuntimeWorkforceTeam mergeTrackedAgentsIntoTeam(
      RuntimeWorkforceTeam team,
      RuntimeWorkforceTeam? trackedTeam,
    ) {
      final agentsById = <String, RuntimeWorkforceAgent>{};
      for (final agent in team.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          agentsById[agentId] = agent;
          includedAgentIds.add(agentId);
        }
      }
      if (trackedTeam != null) {
        for (final agent in trackedTeam.agents) {
          final agentId = agent.agentId.trim();
          if (agentId.isNotEmpty && !agentsById.containsKey(agentId)) {
            agentsById[agentId] = agent;
            includedAgentIds.add(agentId);
          }
        }
      }
      final mergedAgents = agentsById.values.toList(growable: false);
      return team.copyWith(
        agentCount: math.max(team.agentCount, mergedAgents.length),
        summary: RuntimeWorkforceSummary.fromAgents(mergedAgents),
        agents: mergedAgents,
      );
    }

    for (final team in teams) {
      final teamId = team.teamId.trim();
      final trackedTeam = teamId.isEmpty ? null : trackedTeamsById[teamId];
      if (teamId.isNotEmpty) {
        mergedTeamIds.add(teamId);
      }
      mergedTeams.add(mergeTrackedAgentsIntoTeam(team, trackedTeam));
    }

    final standaloneById = <String, RuntimeWorkforceAgent>{};
    for (final agent in agents) {
      final agentId = agent.agentId.trim();
      if (agentId.isNotEmpty && !includedAgentIds.contains(agentId)) {
        standaloneById[agentId] = agent;
      }
    }

    // Team monitor child-agent deltas often arrive as a standalone agent with
    // only teamId + agentId. Keep the parent team card and all previously
    // tracked child cards visible by folding those deltas back into the
    // tracked team instead of replacing the team with a single standalone row.
    for (final trackedTeam in trackedTeamsById.values) {
      final teamId = trackedTeam.teamId.trim();
      if (teamId.isEmpty || mergedTeamIds.contains(teamId)) {
        continue;
      }
      final agentsById = <String, RuntimeWorkforceAgent>{};
      for (final agent in trackedTeam.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          agentsById[agentId] = agent;
        }
      }
      for (final entry in standaloneById.entries.toList()) {
        final agent = entry.value;
        if (agent.teamId.trim() == teamId) {
          agentsById[entry.key] = agent;
          standaloneById.remove(entry.key);
        }
      }
      final mergedAgents = agentsById.values.toList(growable: false);
      for (final agent in mergedAgents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          includedAgentIds.add(agentId);
        }
      }
      mergedTeams.add(trackedTeam.copyWith(
        agentCount: math.max(trackedTeam.agentCount, mergedAgents.length),
        summary: RuntimeWorkforceSummary.fromAgents(mergedAgents),
        agents: mergedAgents,
      ));
    }

    for (final agent in tracked.agents) {
      final agentId = agent.agentId.trim();
      if (agentId.isNotEmpty &&
          !includedAgentIds.contains(agentId) &&
          !standaloneById.containsKey(agentId)) {
        standaloneById[agentId] = agent;
      }
    }

    return RuntimeWorkforce(
      source: source,
      teams: mergedTeams,
      agents: standaloneById.values.toList(growable: false),
    );
  }

  RuntimeWorkforce activeReplacementForFailedTracked(RuntimeWorkforce tracked) {
    if (!tracked.hasFailedState ||
        tracked.hasActiveAgents ||
        !hasActiveAgents) {
      return RuntimeWorkforce(
          source: source, teams: const [], agents: const []);
    }

    final trackedTeamIds = <String>{};
    final trackedTeamNames = <String>{};
    final trackedAgentIds = <String>{};
    for (final team in tracked.teams) {
      final teamId = team.teamId.trim();
      if (teamId.isNotEmpty) {
        trackedTeamIds.add(teamId);
      }
      final teamName = team.name.trim().toLowerCase();
      if (teamName.isNotEmpty) {
        trackedTeamNames.add(teamName);
      }
      for (final agent in team.agents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          trackedAgentIds.add(agentId);
        }
      }
    }
    for (final agent in tracked.agents) {
      final agentId = agent.agentId.trim();
      if (agentId.isNotEmpty) {
        trackedAgentIds.add(agentId);
      }
    }

    final includedAgentIds = <String>{};
    final replacementTeams = <RuntimeWorkforceTeam>[];
    for (final team in teams) {
      final teamId = team.teamId.trim();
      if ((teamId.isNotEmpty && trackedTeamIds.contains(teamId)) ||
          team.isTerminal) {
        continue;
      }
      final teamName = team.name.trim().toLowerCase();
      if (trackedTeamNames.isNotEmpty && !trackedTeamNames.contains(teamName)) {
        continue;
      }
      final activeAgents = team.agents
          .where((agent) =>
              !agent.isTerminal &&
              !trackedAgentIds.contains(agent.agentId.trim()))
          .toList(growable: false);
      if (!isActiveWorkforceStatus(team.status) && activeAgents.isEmpty) {
        continue;
      }
      replacementTeams.add(team.copyWith(
        agentCount:
            activeAgents.isEmpty ? team.agentCount : activeAgents.length,
        summary: activeAgents.isEmpty
            ? team.summary
            : RuntimeWorkforceSummary.fromAgents(activeAgents),
        agents: activeAgents.isEmpty ? team.agents : activeAgents,
      ));
      for (final agent in activeAgents) {
        final agentId = agent.agentId.trim();
        if (agentId.isNotEmpty) {
          includedAgentIds.add(agentId);
        }
      }
    }

    final replacementAgents = agents.where((agent) {
      final agentId = agent.agentId.trim();
      final teamId = agent.teamId.trim();
      return agentId.isNotEmpty &&
          trackedTeamNames.isEmpty &&
          !agent.isTerminal &&
          !trackedAgentIds.contains(agentId) &&
          !includedAgentIds.contains(agentId) &&
          (teamId.isEmpty || !trackedTeamIds.contains(teamId));
    }).toList(growable: false);

    return RuntimeWorkforce(
      source: source,
      teams: replacementTeams,
      agents: replacementAgents,
    );
  }

  bool get hasFailedState {
    if (failedAgents > 0) {
      return true;
    }
    for (final team in teams) {
      if (isFailedWorkforceStatus(team.status) || team.orchestration.isFailed) {
        return true;
      }
    }
    for (final agent in agents) {
      if (isFailedWorkforceStatus(agent.status) ||
          agent.error.trim().isNotEmpty ||
          agent.blocker.trim().isNotEmpty) {
        return true;
      }
    }
    return false;
  }
}

class RuntimeWorkforceTeam {
  RuntimeWorkforceTeam({
    required this.teamId,
    required this.name,
    required this.status,
    required this.taskCount,
    required this.agentCount,
    required this.summary,
    required this.orchestration,
    required this.agents,
  });

  factory RuntimeWorkforceTeam.fromJson(Map<String, dynamic> json) {
    final agentItems = <Object?>[
      ..._list(json['Agents']),
      ..._list(json['agents']),
    ];
    final agents = agentItems
        .map((item) => RuntimeWorkforceAgent.fromJson(_jsonMap(item)))
        .where((agent) => agent.agentId.trim().isNotEmpty)
        .toList();
    final agentCount = _int(
      json['AgentCount'] ?? json['agentCount'] ?? json['agent_count'],
      fallback: agents.length,
    );
    final summary = RuntimeWorkforceSummary.fromJson(
        _jsonMap(json['Summary'] ?? json['summary']));
    final orchestration = RuntimeWorkforceOrchestration.fromJson(
        _jsonMap(json['Orchestration'] ?? json['orchestration']));
    final childAgentsAreTerminal =
        agents.isNotEmpty && agents.every((agent) => agent.isTerminal);
    var status =
        normalizeWorkforceStatus(_string(json['Status'] ?? json['status']));
    if (orchestration.isActive &&
        !(childAgentsAreTerminal && summary.running <= 0)) {
      status = 'running';
    } else if (orchestration.isFailed && status != 'completed') {
      status = 'failed';
    }
    return RuntimeWorkforceTeam(
      teamId: _string(
          json['TeamID'] ?? json['teamId'] ?? json['team_id'] ?? json['id']),
      name: _string(json['Name'] ?? json['name']),
      status: status,
      taskCount:
          _int(json['TaskCount'] ?? json['taskCount'] ?? json['task_count']),
      agentCount: agentCount <= 0 ? agents.length : agentCount,
      summary: summary,
      orchestration: orchestration,
      agents: agents,
    );
  }

  final String teamId;
  final String name;
  final String status;
  final int taskCount;
  final int agentCount;
  final RuntimeWorkforceSummary summary;
  final RuntimeWorkforceOrchestration orchestration;
  final List<RuntimeWorkforceAgent> agents;

  RuntimeWorkforceTeam copyWith({
    String? teamId,
    String? name,
    String? status,
    int? taskCount,
    int? agentCount,
    RuntimeWorkforceSummary? summary,
    RuntimeWorkforceOrchestration? orchestration,
    List<RuntimeWorkforceAgent>? agents,
  }) {
    return RuntimeWorkforceTeam(
      teamId: teamId ?? this.teamId,
      name: name ?? this.name,
      status: status ?? this.status,
      taskCount: taskCount ?? this.taskCount,
      agentCount: agentCount ?? this.agentCount,
      summary: summary ?? this.summary,
      orchestration: orchestration ?? this.orchestration,
      agents: agents ?? this.agents,
    );
  }

  String get displayName {
    if (name.trim().isNotEmpty) {
      return name.trim();
    }
    if (teamId.trim().isNotEmpty) {
      return 'Team ${previewText(teamId.trim(), max: 12)}';
    }
    return 'team';
  }

  int get totalAgents => agentCount <= 0 ? agents.length : agentCount;

  bool get isTerminal {
    final normalized = normalizeWorkforceStatus(status);
    if (normalized == 'completed' ||
        normalized == 'complete' ||
        normalized == 'done' ||
        normalized == 'success' ||
        normalized == 'failed' ||
        normalized == 'deleted' ||
        normalized == 'cancelled' ||
        normalized == 'canceled') {
      return (!orchestration.isActive || summary.running <= 0) &&
          agents.every((agent) => agent.isTerminal);
    }
    return false;
  }
}

class RuntimeWorkforceOrchestration {
  RuntimeWorkforceOrchestration({
    required this.status,
    required this.activity,
    required this.resultSummary,
    required this.resultFile,
    required this.error,
    required this.verificationStatus,
    required this.mergedCount,
    required this.skippedCount,
  });

  factory RuntimeWorkforceOrchestration.fromJson(Map<String, dynamic> json) {
    final verification = _jsonMap(json['Verification'] ?? json['verification']);
    return RuntimeWorkforceOrchestration(
      status:
          normalizeWorkforceStatus(_string(json['Status'] ?? json['status'])),
      activity: _string(json['CurrentActivity'] ??
          json['currentActivity'] ??
          json['current_activity'] ??
          json['activity']),
      resultSummary: _string(json['ResultSummary'] ??
          json['resultSummary'] ??
          json['result_summary'] ??
          json['summary']),
      resultFile: _string(
          json['ResultFile'] ?? json['resultFile'] ?? json['result_file']),
      error: _string(json['Error'] ?? json['error']),
      verificationStatus: normalizeWorkforceStatus(
          _string(verification['Status'] ?? verification['status'])),
      mergedCount: _list(json['MergedBranches'] ??
              json['mergedBranches'] ??
              json['merged_branches'])
          .length,
      skippedCount: _list(json['SkippedBranches'] ??
              json['skippedBranches'] ??
              json['skipped_branches'])
          .length,
    );
  }

  final String status;
  final String activity;
  final String resultSummary;
  final String resultFile;
  final String error;
  final String verificationStatus;
  final int mergedCount;
  final int skippedCount;

  bool get isActive {
    return status == 'waiting' ||
        status == 'recovering' ||
        status == 'merging' ||
        status == 'verifying' ||
        status == 'synthesizing';
  }

  bool get isTerminalSuccess {
    return isCompletedWorkforceStatus(status);
  }

  bool get isFailed =>
      isFailedWorkforceStatus(status) ||
      (!isTerminalSuccess && error.trim().isNotEmpty);

  bool get isEmpty {
    return status.trim().isEmpty &&
        activity.trim().isEmpty &&
        resultSummary.trim().isEmpty &&
        resultFile.trim().isEmpty &&
        error.trim().isEmpty &&
        verificationStatus.trim().isEmpty &&
        mergedCount == 0 &&
        skippedCount == 0;
  }

  String get displayText {
    if (activity.trim().isNotEmpty) {
      return activity.trim();
    }
    if (isFailed) {
      return error.trim().isNotEmpty ? error.trim() : 'coordination failed';
    }
    if (resultSummary.trim().isNotEmpty) {
      return resultSummary.trim();
    }
    if (status.trim().isNotEmpty) {
      return status.trim();
    }
    return '';
  }
}

class RuntimeWorkforceSummary {
  RuntimeWorkforceSummary({
    required this.running,
    required this.completed,
    required this.failed,
    required this.unknown,
  });

  factory RuntimeWorkforceSummary.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceSummary(
      running: _int(json['Running'] ?? json['running']),
      completed: _int(json['Completed'] ?? json['completed']),
      failed: _int(json['Failed'] ?? json['failed']),
      unknown: _int(json['Unknown'] ?? json['unknown']),
    );
  }

  factory RuntimeWorkforceSummary.fromAgents(
      List<RuntimeWorkforceAgent> agents) {
    var running = 0;
    var completed = 0;
    var failed = 0;
    var unknown = 0;
    for (final agent in agents) {
      final status = normalizeWorkforceStatus(agent.status);
      if (agent.error.trim().isNotEmpty ||
          agent.blocker.trim().isNotEmpty ||
          isFailedWorkforceStatus(status)) {
        failed++;
      } else if (isActiveWorkforceStatus(status)) {
        running++;
      } else if (isCompletedWorkforceStatus(status)) {
        completed++;
      } else {
        unknown++;
      }
    }
    return RuntimeWorkforceSummary(
      running: running,
      completed: completed,
      failed: failed,
      unknown: unknown,
    );
  }

  final int running;
  final int completed;
  final int failed;
  final int unknown;
}

class RuntimeWorkforceAgent {
  RuntimeWorkforceAgent({
    required this.agentId,
    required this.teamId,
    required this.name,
    required this.status,
    required this.activity,
    required this.responsibility,
    required this.model,
    required this.provider,
    required this.workspaceMode,
    required this.error,
    required this.blocker,
    required this.derivedState,
    required this.resultSummary,
    required this.resultDetail,
    required this.conversation,
    required this.fullConversation,
    required this.laneEvents,
    this.usage = RuntimeWorkforceTokenUsage.empty,
    this.outputFile = '',
    this.manifestFile = '',
  });

  factory RuntimeWorkforceAgent.fromJson(Map<String, dynamic> json) {
    final error = _string(json['Error'] ?? json['error']);
    final blocker = _workforceBlockerText(json['Blocker'] ??
        json['blocker'] ??
        json['CurrentBlocker'] ??
        json['currentBlocker'] ??
        json['current_blocker']);
    final rawStatus =
        normalizeWorkforceStatus(_string(json['Status'] ?? json['status']));
    return RuntimeWorkforceAgent(
      agentId: _string(
          json['AgentID'] ?? json['agentId'] ?? json['agent_id'] ?? json['id']),
      teamId: _string(json['TeamID'] ?? json['teamId'] ?? json['team_id']),
      name: _string(json['Name'] ?? json['name']),
      status: error.trim().isNotEmpty || blocker.trim().isNotEmpty
          ? 'failed'
          : rawStatus,
      activity: _string(json['Activity'] ??
          json['activity'] ??
          json['currentActivity'] ??
          json['current_activity']),
      responsibility: _string(json['Responsibility'] ?? json['responsibility']),
      model: _string(json['Model'] ?? json['model']),
      provider: _string(json['Provider'] ?? json['provider']),
      workspaceMode: _string(json['WorkspaceMode'] ??
          json['workspaceMode'] ??
          json['workspace_mode']),
      outputFile: _string(
          json['OutputFile'] ?? json['outputFile'] ?? json['output_file']),
      manifestFile: _string(json['ManifestFile'] ??
          json['manifestFile'] ??
          json['manifest_file']),
      error: error,
      blocker: blocker,
      derivedState: _string(json['DerivedState'] ??
          json['derivedState'] ??
          json['derived_state']),
      resultSummary: _string(json['ResultSummary'] ??
          json['resultSummary'] ??
          json['result_summary'] ??
          json['result']),
      resultDetail: _string(json['ResultDetail'] ??
          json['resultDetail'] ??
          json['result_detail'] ??
          json['fullResult'] ??
          json['full_result']),
      conversation: _parseWorkforceConversationLines(
              json['Conversation'] ?? json['conversation'])
          .where((line) => line.text.trim().isNotEmpty)
          .toList(),
      fullConversation: _parseWorkforceConversationLines(
              json['FullConversation'] ??
                  json['fullConversation'] ??
                  json['full_conversation'])
          .where((line) => line.text.trim().isNotEmpty)
          .toList(),
      laneEvents: _list(
              json['LaneEvents'] ?? json['laneEvents'] ?? json['lane_events'])
          .map((item) => RuntimeWorkforceLaneEvent.fromJson(_jsonMap(item)))
          .where((event) =>
              event.name.trim().isNotEmpty || event.detail.trim().isNotEmpty)
          .toList(),
      usage: RuntimeWorkforceTokenUsage.fromJson(json),
    );
  }

  final String agentId;
  final String teamId;
  final String name;
  final String status;
  final String activity;
  final String responsibility;
  final String model;
  final String provider;
  final String workspaceMode;
  final String outputFile;
  final String manifestFile;
  final String error;
  final String blocker;
  final String derivedState;
  final String resultSummary;
  final String resultDetail;
  final List<RuntimeWorkforceConversationLine> conversation;
  final List<RuntimeWorkforceConversationLine> fullConversation;
  final List<RuntimeWorkforceLaneEvent> laneEvents;
  final RuntimeWorkforceTokenUsage usage;

  List<RuntimeWorkforceConversationLine> get detailConversation {
    return fullConversation.isNotEmpty ? fullConversation : conversation;
  }

  String get detailResult {
    return resultDetail.trim().isNotEmpty ? resultDetail : resultSummary;
  }

  bool get isTerminal {
    final normalizedStatus = normalizeWorkforceStatus(status);
    return isCompletedWorkforceStatus(normalizedStatus) ||
        isFailedWorkforceStatus(normalizedStatus) ||
        normalizedStatus == 'canceled' ||
        normalizedStatus == 'deleted';
  }

  String get displayActivity {
    final direct = activity.trim();
    if (direct.isNotEmpty) {
      return direct;
    }
    for (final event in laneEvents.reversed) {
      final detail = event.displayDetail.trim();
      if (detail.isNotEmpty) {
        return detail;
      }
      final title = event.displayTitle.trim();
      if (title.isNotEmpty && title != 'event') {
        return title;
      }
    }
    if (derivedState.trim().isNotEmpty) {
      return derivedState.trim();
    }
    if (resultSummary.trim().isNotEmpty) {
      return resultSummary.trim();
    }
    return '';
  }

  bool get hasDetailActivity {
    return detailConversation.isNotEmpty ||
        laneEvents.isNotEmpty ||
        detailResult.trim().isNotEmpty ||
        activity.trim().isNotEmpty ||
        error.trim().isNotEmpty ||
        blocker.trim().isNotEmpty;
  }

  String get displayName {
    for (final value in [name, responsibility, agentId]) {
      final trimmed = value.trim();
      if (trimmed.isNotEmpty) {
        return trimmed;
      }
    }
    return 'agent';
  }
}

class RuntimeWorkforceTokenUsage {
  const RuntimeWorkforceTokenUsage({
    required this.inputTokens,
    required this.outputTokens,
  });

  factory RuntimeWorkforceTokenUsage.fromJson(Map<String, dynamic> json) {
    final usage = _jsonMap(json['Usage'] ?? json['usage']);
    return RuntimeWorkforceTokenUsage(
      inputTokens: _firstPositiveInt([
        json['InputTokens'],
        json['inputTokens'],
        json['input_tokens'],
        json['promptTokens'],
        json['prompt_tokens'],
        usage['InputTokens'],
        usage['inputTokens'],
        usage['input_tokens'],
        usage['promptTokens'],
        usage['prompt_tokens'],
      ]),
      outputTokens: _firstPositiveInt([
        json['OutputTokens'],
        json['outputTokens'],
        json['output_tokens'],
        json['completionTokens'],
        json['completion_tokens'],
        usage['OutputTokens'],
        usage['outputTokens'],
        usage['output_tokens'],
        usage['completionTokens'],
        usage['completion_tokens'],
      ]),
    );
  }

  static const empty = RuntimeWorkforceTokenUsage(
    inputTokens: 0,
    outputTokens: 0,
  );

  final int inputTokens;
  final int outputTokens;

  bool get isEmpty => inputTokens <= 0 && outputTokens <= 0;
}

class RuntimeWorkforceLaneEvent {
  RuntimeWorkforceLaneEvent({
    required this.name,
    required this.at,
    required this.detail,
    required this.data,
  });

  factory RuntimeWorkforceLaneEvent.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceLaneEvent(
      name: _string(json['Name'] ?? json['name']),
      at: _string(json['At'] ?? json['at']),
      detail: _string(json['Detail'] ?? json['detail']),
      data: _jsonMap(json['Data'] ?? json['data']),
    );
  }

  final String name;
  final String at;
  final String detail;
  final Map<String, dynamic> data;

  bool get isToolCall {
    final normalized = name.trim().toLowerCase().replaceAll('-', '_');
    if (normalized.contains('tool')) {
      return true;
    }
    return toolName.trim().isNotEmpty;
  }

  String get toolName => firstNonEmpty([
        _string(data['tool']),
        _string(data['tool_name']),
        _string(data['toolName']),
        _string(data['name']),
      ]).trim();

  String get displayTitle {
    final tool = toolName;
    if (tool.isNotEmpty) {
      return 'tool: $tool';
    }
    final trimmed = name.trim();
    return trimmed.isEmpty ? 'event' : trimmed;
  }

  String get displayDetail {
    final values = <String>[
      detail,
      _string(data['summary']),
      _string(data['input_summary']),
      _string(data['inputSummary']),
      _string(data['output_summary']),
      _string(data['outputSummary']),
      _string(data['output']),
      _string(data['args']),
      _string(data['arguments']),
      _string(data['path']),
      _string(data['command']),
      _string(data['error']),
    ];
    final text = firstNonEmpty(values).trim();
    if (text.isNotEmpty) {
      return text;
    }
    if (data.isEmpty) {
      return '';
    }
    return data.entries
        .take(4)
        .map((entry) => '${entry.key}: ${_string(entry.value)}')
        .where((value) => value.trim().isNotEmpty)
        .join(' · ');
  }
}

String _workforceBlockerText(Object? value) {
  final map = _jsonMap(value);
  if (map.isNotEmpty) {
    final kind = _string(map['class'] ?? map['type'] ?? map['kind']);
    final message = _string(map['message'] ?? map['detail'] ?? map['reason']);
    if (kind.isNotEmpty && message.isNotEmpty) {
      return '$kind: $message';
    }
    if (message.isNotEmpty) {
      return message;
    }
    if (kind.isNotEmpty) {
      return kind;
    }
  }
  return _string(value);
}

class RuntimeWorkforceConversationLine {
  RuntimeWorkforceConversationLine({required this.role, required this.text});

  factory RuntimeWorkforceConversationLine.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforceConversationLine(
      role: _string(json['Role'] ?? json['role'], fallback: 'message'),
      text: _string(json['Text'] ?? json['text']),
    );
  }

  final String role;
  final String text;
}

List<RuntimeWorkforceConversationLine> _parseWorkforceConversationLines(
    Object? value) {
  final raw = value is List ? value : _list(value);
  return raw
      .map(_parseWorkforceConversationLine)
      .where((line) => line.text.trim().isNotEmpty)
      .toList(growable: false);
}

RuntimeWorkforceConversationLine _parseWorkforceConversationLine(
    Object? value) {
  final directMap = _jsonMap(value);
  if (directMap.isNotEmpty) {
    return RuntimeWorkforceConversationLine.fromJson(directMap);
  }
  final raw = _string(value).trim();
  if (raw.isEmpty) {
    return RuntimeWorkforceConversationLine(role: 'message', text: '');
  }
  if ((raw.startsWith('{') && raw.endsWith('}')) ||
      (raw.startsWith('[') && raw.endsWith(']'))) {
    try {
      final decoded = jsonDecode(raw);
      final decodedMap = _jsonMap(decoded);
      if (decodedMap.isNotEmpty) {
        final line = RuntimeWorkforceConversationLine.fromJson(decodedMap);
        if (line.text.trim().isNotEmpty) {
          return line;
        }
      }
    } catch (_) {
      // Fall back to rendering the original text below.
    }
  }
  return RuntimeWorkforceConversationLine(role: 'message', text: raw);
}

String normalizeWorkforceStatus(String status) {
  final normalized = status.trim().toLowerCase().replaceAll('-', '_');
  switch (normalized) {
    case 'succeeded':
    case 'successful':
      return 'success';
    case 'cancelled':
      return 'canceled';
    default:
      return normalized;
  }
}

bool isCompletedWorkforceStatus(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'completed':
    case 'complete':
    case 'done':
    case 'success':
      return true;
    default:
      return false;
  }
}

bool isFailedWorkforceStatus(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'failed':
    case 'error':
      return true;
    default:
      return false;
  }
}

bool isActiveWorkforceStatus(String status) {
  switch (normalizeWorkforceStatus(status)) {
    case 'created':
    case 'running':
    case 'working':
    case 'in_progress':
    case 'active':
    case 'queued':
    case 'pending':
    case 'waiting':
      return true;
    default:
      return false;
  }
}

String workforceBehaviorSnapshot(RuntimeWorkforce workforce) {
  for (final team in workforce.teams) {
    final orchestration = team.orchestration;
    if (orchestration.isActive || orchestration.isFailed) {
      final detail = orchestration.displayText;
      if (detail.trim().isEmpty) {
        continue;
      }
      final name = team.displayName.trim();
      if (name.isEmpty) {
        return previewText(detail, max: 96);
      }
      return '${previewText(name, max: 28)}: ${previewText(detail, max: 96)}';
    }
  }
  final agents = <RuntimeWorkforceAgent>[
    for (final team in workforce.teams) ...team.agents,
    ...workforce.agents,
  ];
  if (agents.isEmpty) {
    return '';
  }
  final agent = agents.firstWhere(
    (agent) =>
        isActiveWorkforceStatus(agent.status) ||
        isFailedWorkforceStatus(agent.status),
    orElse: () => agents.first,
  );
  final detail = [
    agent.activity,
    agent.resultSummary,
    if (agent.conversation.isNotEmpty) agent.conversation.last.text,
    agent.error,
    agent.blocker,
  ]
      .map((value) => value.trim().replaceAll(RegExp(r'\s+'), ' '))
      .where((value) => value.isNotEmpty)
      .firstOrNull;
  if (detail == null || detail.isEmpty) {
    return '';
  }
  final name = agent.displayName.trim();
  if (name.isEmpty) {
    return previewText(detail, max: 96);
  }
  return '${previewText(name, max: 28)}: ${previewText(detail, max: 96)}';
}

String workforceCompletionReport(RuntimeWorkforce workforce) {
  final agents = <RuntimeWorkforceAgent>[
    for (final team in workforce.teams) ...team.agents,
    ...workforce.agents,
  ];
  final teamsWithReportableOutcome = workforce.teams.where((team) {
    final status = normalizeWorkforceStatus(team.status);
    final orchestration = team.orchestration;
    return isCompletedWorkforceStatus(status) ||
        isFailedWorkforceStatus(status) ||
        orchestration.resultSummary.trim().isNotEmpty ||
        orchestration.error.trim().isNotEmpty ||
        orchestration.verificationStatus.trim().isNotEmpty;
  }).toList(growable: false);
  if (workforce.hasActiveAgents && teamsWithReportableOutcome.isEmpty) {
    return '';
  }
  if (agents.isEmpty && teamsWithReportableOutcome.isEmpty) {
    return '';
  }
  final hasCoordinationSummary = workforce.teams
      .any((team) => team.orchestration.resultSummary.trim().isNotEmpty);
  final useAgentOutcome = agents.isNotEmpty && !hasCoordinationSummary;
  final failed = agents
      .where((agent) => isFailedWorkforceStatus(agent.status))
      .toList(growable: false);
  final completed = agents
      .where((agent) => !isFailedWorkforceStatus(agent.status))
      .toList(growable: false);
  final reportCount =
      useAgentOutcome ? agents.length : teamsWithReportableOutcome.length;
  final failedTeams = teamsWithReportableOutcome
      .where((team) =>
          isFailedWorkforceStatus(team.status) || team.orchestration.isFailed)
      .toList(growable: false);
  final completedCount = useAgentOutcome
      ? completed.length
      : math.max(0, teamsWithReportableOutcome.length - failedTeams.length);
  final buffer = StringBuffer()
    ..writeln()
    ..writeln('## Team agent report')
    ..writeln()
    ..writeln(
      useAgentOutcome
          ? (failed.isEmpty
              ? 'All ${agents.length} team agent${agents.length == 1 ? '' : 's'} completed.'
              : '${completed.length}/${agents.length} team agents completed; ${failed.length} failed.')
          : (failedTeams.isEmpty
              ? 'All $reportCount team${reportCount == 1 ? '' : 's'} completed.'
              : '$completedCount/$reportCount teams completed; ${failedTeams.length} failed.'),
    );
  for (final team in workforce.teams) {
    final name = team.displayName.trim();
    final status = team.status.trim();
    if (name.isNotEmpty) {
      buffer.writeln('- Team: $name${status.isEmpty ? '' : ' ($status)'}');
    }
    final orchestration = team.orchestration;
    if (!orchestration.isEmpty) {
      buffer.write(
          '- Coordination: ${orchestration.status.isEmpty ? 'unknown' : orchestration.status}');
      final summary = orchestration.resultSummary.trim();
      final fallbackDetail = firstNonEmpty([
        orchestration.error,
        orchestration.activity,
        orchestration.verificationStatus,
      ]).replaceAll(RegExp(r'\s+'), ' ').trim();
      if (summary.isEmpty && fallbackDetail.isNotEmpty) {
        buffer.write(' — $fallbackDetail');
      }
      buffer.writeln();
      if (summary.isNotEmpty) {
        buffer.writeln();
        buffer.writeln(summary);
        buffer.writeln();
      }
    }
  }
  if (!hasCoordinationSummary) {
    for (final agent in agents) {
      final label =
          agent.displayName.trim().isEmpty ? 'agent' : agent.displayName.trim();
      final status =
          agent.status.trim().isEmpty ? 'unknown' : agent.status.trim();
      final detail = firstNonEmpty([
        agent.resultSummary,
        agent.error,
        agent.blocker,
        if (agent.conversation.isNotEmpty) agent.conversation.last.text,
        agent.activity,
      ]).replaceAll(RegExp(r'\s+'), ' ').trim();
      buffer.write('- $label: $status');
      if (detail.isNotEmpty) {
        buffer.write(' — $detail');
      }
      buffer.writeln();
    }
  }
  return buffer.toString().trimRight();
}

String summarizeToolInput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    if (decoded is Map) {
      for (final key in [
        'filePath',
        'file_path',
        'path',
        'absolute_path',
        'targetPath',
        'target_path',
        'file',
        'cmd',
        'command',
        'query',
        'url',
        'pattern'
      ]) {
        final value = decoded[key];
        if (value != null && value.toString().trim().isNotEmpty) {
          return value.toString();
        }
      }
    }
  } catch (_) {}
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  return compact.length > 96 ? '${compact.substring(0, 96)}...' : compact;
}

String projectNameFromPath(String path, {String fallback = 'Project'}) {
  final parts = path.trim().split(RegExp(r'[/\\]+')).where((p) => p.isNotEmpty);
  return parts.isEmpty ? fallback : parts.last;
}

String normalizeWorkspacePath(String path) {
  final trimmed = path.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  final normalized = trimmed.replaceAll(RegExp(r'[/\\]+$'), '');
  if (normalized.isEmpty && trimmed.startsWith('/')) {
    return '/';
  }
  if (RegExp(r'^[A-Za-z]:$').hasMatch(normalized) &&
      RegExp(r'^[A-Za-z]:[/\\]+$').hasMatch(trimmed)) {
    return '$normalized${trimmed.contains('\\') ? r'\' : '/'}';
  }
  return normalized;
}

Future<int> archiveLocalProjectChatHistoryFiles({
  required String workspacePath,
  String? chatId,
}) async {
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return 0;
  }
  final root = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'sessions'],
  ));
  if (!await root.exists()) {
    return 0;
  }
  final archiveRoot = io.Directory(joinWorkspacePath(
    workspace,
    const ['.tastecode', 'archive', 'sessions'],
  ));
  final targetID = chatId?.trim() ?? '';
  var archived = 0;
  try {
    await for (final entity in root.list(recursive: true, followLinks: false)) {
      if (entity is! io.File || !entity.path.endsWith('.jsonl')) {
        continue;
      }
      final sessionID = chatSessionIDFromPath(entity.path);
      if (targetID.isNotEmpty && sessionID != targetID) {
        continue;
      }
      try {
        final target = await localArchiveTargetFile(
          source: entity,
          sessionsRoot: root,
          archiveRoot: archiveRoot,
        );
        await target.parent.create(recursive: true);
        await moveLocalFile(entity, target);
        archived++;
      } catch (_) {
        // Keep archiving other history files even if one entry cannot be moved.
      }
    }
  } on io.FileSystemException {
    // The desktop app may not have OS permission to enumerate a workspace-local
    // .tastecode/sessions directory (for example macOS sandbox/privacy denial).
    // Local archiving is only a compatibility fallback for older runtimes, so do
    // not surface PathAccessException to the chat UI.
    return archived;
  }
  return archived;
}

Future<io.File> localArchiveTargetFile({
  required io.File source,
  required io.Directory sessionsRoot,
  required io.Directory archiveRoot,
}) async {
  final root = normalizeWorkspacePath(sessionsRoot.path);
  final sourcePath = normalizeWorkspacePath(source.path);
  var relative = '${chatSessionIDFromPath(source.path)}.jsonl';
  final prefix = root.endsWith('/') ? root : '$root/';
  if (sourcePath.startsWith(prefix)) {
    relative = sourcePath.substring(prefix.length);
  }
  final segments = relative.split(RegExp(r'[/\\]+')).where((part) {
    return part.trim().isNotEmpty && part != '.' && part != '..';
  }).toList();
  var target = io.File(joinWorkspacePath(archiveRoot.path, segments));
  if (!await target.exists()) {
    return target;
  }
  final ext = RegExp(r'\.[^.]*$').firstMatch(target.path)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? target.path
      : target.path.substring(0, target.path.length - ext.length);
  final stamp = DateTime.now().microsecondsSinceEpoch;
  var index = 0;
  while (true) {
    final suffix = index == 0 ? '$stamp' : '$stamp-$index';
    target = io.File('$stem-$suffix$ext');
    if (!await target.exists()) {
      return target;
    }
    index++;
  }
}

Future<void> moveLocalFile(io.File source, io.File target) async {
  try {
    await source.rename(target.path);
    return;
  } on io.FileSystemException {
    await source.copy(target.path);
    await source.delete();
  }
}

bool isArchiveFallbackError(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 400 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 400') ||
      text.contains('http 405') ||
      text.contains('method not allowed') ||
      text.contains('action must be');
}

bool isWorkspaceRegistryUnavailable(Object error) {
  if (error is TasteCodeApiException) {
    return error.statusCode == 404 || error.statusCode == 405;
  }
  final text = error.toString().toLowerCase();
  return text.contains('http 404') ||
      text.contains('http 405') ||
      text.contains('404 page not found') ||
      text.contains('method not allowed');
}

String chatSessionIDFromPath(String path) {
  final base = path.trim().split(RegExp(r'[/\\]+')).last;
  final ext = RegExp(r'\.[^.]*$').firstMatch(base)?.group(0) ?? '';
  return ext.isEmpty
      ? base.trim()
      : base.substring(0, base.length - ext.length);
}

String sanitizeTodoStoreSessionID(String sessionID) {
  final safe = sessionID.trim().replaceAll(RegExp(r'[^A-Za-z0-9_.-]'), '_');
  if (safe.isEmpty || safe == '.' || safe == '..') {
    return 'session';
  }
  return safe;
}

String joinWorkspacePath(String base, Iterable<String> parts) {
  var current = normalizeWorkspacePath(base);
  for (final raw in parts) {
    final part = raw.trim();
    if (part.isEmpty) {
      continue;
    }
    if (current.endsWith('/') || current.endsWith('\\')) {
      current = '$current$part';
    } else {
      current = '$current/$part';
    }
  }
  return current;
}

bool sameWorkspacePath(String left, String right) {
  final normalizedLeft = normalizeWorkspacePath(left);
  final normalizedRight = normalizeWorkspacePath(right);
  if (normalizedLeft.isEmpty || normalizedRight.isEmpty) {
    return false;
  }
  if (!kIsWeb && io.Platform.isWindows) {
    return normalizedLeft.toLowerCase() == normalizedRight.toLowerCase();
  }
  return normalizedLeft == normalizedRight;
}

const permissionModeOptions = <String>[
  tcPermissionModeReadOnly,
  tcPermissionModeWorkspaceWrite,
  tcPermissionModeDangerFullAccess,
];

String normalizePermissionMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case 'readonly':
    case 'read-only':
    case 'read':
    case 'plan':
      return tcPermissionModeReadOnly;
    case 'workspace-write':
    case 'workspace':
    case 'acceptedits':
    case 'auto':
      return tcPermissionModeWorkspaceWrite;
    case 'danger-full-access':
    case 'full-access':
    case 'full':
    case 'dontask':
      return tcPermissionModeDangerFullAccess;
    default:
      return tcPermissionModeDangerFullAccess;
  }
}

String permissionModeLabel(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return 'Read only';
    case tcPermissionModeWorkspaceWrite:
      return 'Workspace write';
    case tcPermissionModeDangerFullAccess:
      return 'Full access';
    default:
      return 'Full access';
  }
}

String permissionModeDescription(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return 'Inspect files and ask before making changes.';
    case tcPermissionModeWorkspaceWrite:
      return 'Edit files inside the active workspace.';
    case tcPermissionModeDangerFullAccess:
      return 'Run unrestricted tools after macOS allows disk access.';
    default:
      return 'Run unrestricted tools after macOS allows disk access.';
  }
}

IconData permissionModeIcon(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return Icons.visibility_outlined;
    case tcPermissionModeWorkspaceWrite:
      return Icons.edit_note_outlined;
    case tcPermissionModeDangerFullAccess:
      return Icons.security;
    default:
      return Icons.security;
  }
}

Color permissionModeColor(String mode) {
  switch (normalizePermissionMode(mode)) {
    case tcPermissionModeReadOnly:
      return tcBlue;
    case tcPermissionModeWorkspaceWrite:
      return tcGreen;
    case tcPermissionModeDangerFullAccess:
      return tcYellow;
    default:
      return tcYellow;
  }
}

const turnEconomyModeOptions = <String>[
  tcTurnEconomyModeOff,
  tcTurnEconomyModeConservative,
  tcTurnEconomyModeBalanced,
  tcTurnEconomyModeAggressive,
];

String normalizeTurnEconomyMode(String value) {
  final normalized = value.trim().toLowerCase().replaceAll('_', '-');
  switch (normalized) {
    case tcTurnEconomyModeOff:
      return tcTurnEconomyModeOff;
    case tcTurnEconomyModeConservative:
      return tcTurnEconomyModeConservative;
    case tcTurnEconomyModeAggressive:
      return tcTurnEconomyModeAggressive;
    case '':
      return tcTurnEconomyModeOff;
    case tcTurnEconomyModeBalanced:
      return tcTurnEconomyModeBalanced;
    default:
      return tcTurnEconomyModeBalanced;
  }
}

String turnEconomyModeLabel(String mode) {
  switch (normalizeTurnEconomyMode(mode)) {
    case tcTurnEconomyModeOff:
      return 'Economy off';
    case tcTurnEconomyModeConservative:
      return 'Conservative';
    case tcTurnEconomyModeAggressive:
      return 'Aggressive';
    default:
      return 'Balanced';
  }
}

String turnEconomyModeShortLabel(String mode) {
  switch (normalizeTurnEconomyMode(mode)) {
    case tcTurnEconomyModeOff:
      return 'Off';
    case tcTurnEconomyModeConservative:
      return 'Eco safe';
    case tcTurnEconomyModeAggressive:
      return 'Eco fast';
    default:
      return 'Eco';
  }
}

String turnEconomyModeDescription(String mode) {
  switch (normalizeTurnEconomyMode(mode)) {
    case tcTurnEconomyModeOff:
      return 'Disable turn economy prompt guidance.';
    case tcTurnEconomyModeConservative:
      return 'Prefer quality; only shorten turns when evidence is clear.';
    case tcTurnEconomyModeAggressive:
      return 'Push for fewer tool rounds and faster turn closure.';
    default:
      return 'Reduce extra tool rounds without changing the requested task.';
  }
}

IconData turnEconomyModeIcon(String mode) {
  switch (normalizeTurnEconomyMode(mode)) {
    case tcTurnEconomyModeOff:
      return Icons.pause_circle_outline;
    case tcTurnEconomyModeConservative:
      return Icons.shield_outlined;
    case tcTurnEconomyModeAggressive:
      return Icons.speed_outlined;
    default:
      return Icons.bolt_outlined;
  }
}

Color turnEconomyModeColor(String mode) {
  switch (normalizeTurnEconomyMode(mode)) {
    case tcTurnEconomyModeOff:
      return tcMuted;
    case tcTurnEconomyModeConservative:
      return tcGreen;
    case tcTurnEconomyModeAggressive:
      return tcYellow;
    default:
      return tcBlue;
  }
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

Map<String, String> _stringMap(Object? value) {
  final map = _jsonMap(value);
  return {
    for (final entry in map.entries)
      if (entry.value != null && entry.value.toString().trim().isNotEmpty)
        entry.key: entry.value.toString(),
  };
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

Iterable<String> _providerModelStringsFromJson(Object? value) sync* {
  for (final item in _list(value)) {
    if (item is Map) {
      final map = _jsonMap(item);
      final id = _string(map['id'] ?? map['name'] ?? map['model']).trim();
      if (id.isNotEmpty) {
        yield id;
      }
      continue;
    }
    final model = _string(item).trim();
    if (model.isNotEmpty) {
      yield model;
    }
  }
}

List<String> _askOptionList(Map<String, dynamic> json) {
  final raw = _list(json['options']).isNotEmpty
      ? _list(json['options'])
      : _list(json['choices']);
  final options = <String>[];
  final seen = <String>{};
  for (final item in raw) {
    final option = _askOptionText(item);
    if (option.isEmpty || seen.contains(option)) {
      continue;
    }
    seen.add(option);
    options.add(option);
  }
  return options;
}

String _askOptionText(Object? value) {
  if (value is Map) {
    final map = _jsonMap(value);
    final label = _string(
      map['label'] ??
          map['title'] ??
          map['text'] ??
          map['value'] ??
          map['name'] ??
          map['id'],
    ).trim();
    final description = _string(
      map['description'] ?? map['summary'] ?? map['subtitle'],
    ).trim();
    if (label.isEmpty) {
      return description;
    }
    if (description.isEmpty || description == label) {
      return label;
    }
    return '$label - $description';
  }
  return _string(value).trim();
}

Color logLevelColor(String level) {
  final normalized = level.trim().toLowerCase();
  if (normalized.contains('error') || normalized == 'err') {
    return tcRed;
  }
  if (normalized.contains('warn')) {
    return tcYellow;
  }
  if (normalized.contains('debug') || normalized.contains('trace')) {
    return tcBlue;
  }
  return tcGreen;
}

bool isDeveloperLogsEndpointUnavailable(String error) {
  final normalized = error.toLowerCase();
  return normalized.contains('developer log endpoint') ||
      normalized.contains('http 404') ||
      normalized.contains('404 page not found');
}

String compactLogTimestamp(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null) {
    return value;
  }
  final local = parsed.toLocal();
  return '${local.hour.toString().padLeft(2, '0')}:'
      '${local.minute.toString().padLeft(2, '0')}:'
      '${local.second.toString().padLeft(2, '0')}';
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

int _int(Object? value, {int fallback = 0}) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? fallback;
}

int _firstPositiveInt(List<Object?> values) {
  for (final value in values) {
    final parsed = _int(value);
    if (parsed > 0) {
      return parsed;
    }
  }
  return 0;
}

DateTime _dateTime(Object? value, {DateTime? fallback}) {
  return _nullableDateTime(value) ??
      fallback ??
      DateTime.fromMillisecondsSinceEpoch(0);
}

DateTime? _nullableDateTime(Object? value) {
  if (value is DateTime) {
    return value;
  }
  if (value is int) {
    return DateTime.fromMillisecondsSinceEpoch(value, isUtc: true);
  }
  if (value is num) {
    return DateTime.fromMillisecondsSinceEpoch(value.toInt());
  }
  final text = value?.toString().trim() ?? '';
  if (text.isEmpty) {
    return null;
  }
  final parsed = DateTime.tryParse(text);
  if (parsed != null) {
    return parsed;
  }
  final millis = int.tryParse(text);
  if (millis != null) {
    return DateTime.fromMillisecondsSinceEpoch(millis, isUtc: true);
  }
  return null;
}

Object? _firstJsonValue(Map<String, dynamic> json, Iterable<String> keys) {
  for (final key in keys) {
    if (json.containsKey(key) && json[key] != null) {
      return json[key];
    }
  }
  return null;
}

DateTime? _jsonCreatedAt(Map<String, dynamic> json) {
  return _nullableDateTime(_firstJsonValue(json, const [
    'createdAt',
    'created_at',
    'createdAtMs',
    'created_at_ms',
    'timestamp',
    'timestampMs',
    'timestamp_ms',
    'time',
    'timeMs',
    'time_ms',
    'at',
    'startedAt',
    'started_at',
    'startedAtMs',
    'started_at_ms',
    'receivedAt',
    'received_at',
    'receivedAtMs',
    'received_at_ms',
  ]));
}

DateTime? _jsonCompletedAt(Map<String, dynamic> json) {
  return _nullableDateTime(_firstJsonValue(json, const [
    'completedAt',
    'completed_at',
    'completedAtMs',
    'completed_at_ms',
    'finishedAt',
    'finished_at',
    'finishedAtMs',
    'finished_at_ms',
    'endedAt',
    'ended_at',
    'endedAtMs',
    'ended_at_ms',
  ]));
}

double _double(Object? value) {
  if (value is double) {
    return value;
  }
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? 0;
}

bool _bool(Object? value, {bool fallback = false}) {
  if (value is bool) {
    return value;
  }
  if (value == null) {
    return fallback;
  }
  final text = value.toString().toLowerCase();
  if (text.isEmpty) {
    return fallback;
  }
  return text == 'true' || text == '1' || text == 'yes';
}

String _basename(String path) {
  final parts = path.split(RegExp(r'[/\\]+'));
  return parts.isEmpty ? path : parts.last;
}

String _countLabel(int count, String singular, String plural) {
  return count == 1 ? '1 $singular' : '$count $plural';
}

Map<String, dynamic> _decodeToolMap(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return <String, dynamic>{};
  }
  try {
    return _jsonMap(jsonDecode(trimmed));
  } catch (_) {
    return <String, dynamic>{};
  }
}

bool _bashOutputLooksFailedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  return _toolFailureEvidenceTextLooksLikeFailure(
    _toolFailureEvidenceText(outputMap),
  );
}

bool _isLegacyTimeoutReason(String reason) {
  return reason == 'timeout' ||
      reason == 'idle_timeout' ||
      reason == 'idle timeout';
}

String _toolFailureEvidenceText(Map<String, dynamic> outputMap) {
  return [
    _string(outputMap['stdout']),
    _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).join('\n'),
    _string(outputMap['error']),
    _string(outputMap['message']),
    _string(outputMap['detail']),
  ].where((item) => item.trim().isNotEmpty).join('\n');
}

List<String> _nonLegacyTimeoutStderrLines(String stderr) {
  final lines = stderr
      .split('\n')
      .map((line) => line.trimRight())
      .where((line) => line.trim().isNotEmpty)
      .toList();
  return [
    for (final line in lines)
      if (!_isLegacyTimeoutMarker(line)) line,
  ];
}

bool _isLegacyTimeoutMarker(String text) {
  final lower = text.trim().toLowerCase();
  return lower == 'command interrupted: timeout' ||
      lower == 'command interrupted: idle_timeout' ||
      lower == 'command interrupted: idle timeout' ||
      lower == 'command exceeded timeout' ||
      lower.startsWith('command exceeded timeout of ');
}

bool _toolFailureEvidenceTextLooksLikeFailure(String text) {
  final lower = text.toLowerCase();
  if (lower.trim().isEmpty) {
    return false;
  }
  return lower.contains('traceback (most recent call last)') ||
      lower.contains('filenotfounderror') ||
      lower.contains('modulenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('systemexit') ||
      lower.contains('target block not found') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
}
