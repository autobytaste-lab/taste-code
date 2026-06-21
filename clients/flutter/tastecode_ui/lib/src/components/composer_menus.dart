part of '../tastecode_ui.dart';

class _ComposerAttachSkillMenu extends StatelessWidget {
  const _ComposerAttachSkillMenu({
    required this.busy,
    required this.attachments,
    required this.skills,
    required this.activeSkills,
    required this.loading,
    required this.onPickAttachments,
    required this.onOpenPlugins,
    required this.onRefreshSkills,
    required this.onAddSkill,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final List<SkillCatalogEntry> skills;
  final List<ActiveSkillRef> activeSkills;
  final bool loading;
  final VoidCallback onPickAttachments;
  final VoidCallback onOpenPlugins;
  final Future<void> Function() onRefreshSkills;
  final ValueChanged<SkillCatalogEntry> onAddSkill;

  @override
  Widget build(BuildContext context) {
    final activeIds = activeSkills.map((skill) => skill.id).toSet();
    final availableSkills = skills
        .where((skill) =>
            skill.id.trim().isNotEmpty && !activeIds.contains(skill.id))
        .toList()
      ..sort((a, b) => a.name.toLowerCase().compareTo(b.name.toLowerCase()));
    final selected = attachments.isNotEmpty || activeSkills.isNotEmpty;
    final color = selected ? context.tcPalette.text : context.tcPalette.muted;
    final totalSelected = attachments.length + activeSkills.length;
    return PopupMenuButton<_SkillPickerAction>(
      tooltip: busy
          ? 'Attach file, image, plugin, or skill to the next queued message'
          : 'Attach file, image, plugin, or skill',
      color: context.tcPalette.surface,
      onOpened: () {
        if (!loading && skills.isEmpty) {
          unawaited(onRefreshSkills());
        }
      },
      onSelected: (action) {
        switch (action.kind) {
          case _SkillPickerActionKind.attachFile:
            onPickAttachments();
          case _SkillPickerActionKind.openMarketplace:
            onOpenPlugins();
          case _SkillPickerActionKind.refreshSkills:
            unawaited(onRefreshSkills());
          case _SkillPickerActionKind.addSkill:
            final skill = action.skill;
            if (skill != null) {
              onAddSkill(skill);
            }
        }
      },
      itemBuilder: (context) => [
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.attachFile(),
          child: Row(
            children: [
              Icon(Icons.attach_file, color: context.tcPalette.text, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  busy
                      ? 'Attach image or file to queued message'
                      : 'Attach image or file',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ],
          ),
        ),
        const PopupMenuDivider(),
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.openMarketplace(),
          child: Row(
            children: [
              Icon(Icons.extension_outlined,
                  color: context.tcPalette.text, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  'Browse plugins & skills',
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
            ],
          ),
        ),
        PopupMenuItem<_SkillPickerAction>(
          value: const _SkillPickerAction.refreshSkills(),
          child: Row(
            children: [
              Icon(
                loading ? Icons.sync : Icons.refresh,
                color: context.tcPalette.muted,
                size: 18,
              ),
              const SizedBox(width: 10),
              Text(
                loading ? 'Loading skills…' : 'Refresh skill list',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
        ),
        const PopupMenuDivider(),
        if (availableSkills.isEmpty)
          PopupMenuItem<_SkillPickerAction>(
            enabled: false,
            child: Text(
              loading
                  ? 'Loading available skills…'
                  : activeSkills.isEmpty
                      ? 'No skills found yet'
                      : 'All loaded skills are already active',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          )
        else
          for (final skill in availableSkills.take(12))
            PopupMenuItem<_SkillPickerAction>(
              value: _SkillPickerAction.addSkill(skill),
              child: Row(
                children: [
                  Icon(Icons.school_outlined,
                      color: context.tcPalette.text, size: 18),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          skill.name.trim().isEmpty ? skill.slug : skill.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: context.tcPalette.text,
                            fontSize: 13,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                        Text(
                          skill.sourceLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                              color: context.tcPalette.muted, fontSize: 11),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
      ],
      child: Container(
        constraints: const BoxConstraints(minWidth: 26, minHeight: 26),
        padding: EdgeInsets.symmetric(
          horizontal: totalSelected > 0 ? 7 : 0,
          vertical: 0,
        ),
        height: 26,
        decoration: BoxDecoration(
          color: selected
              ? Color.alphaBlend(color.withValues(alpha: 0.12), tcSurface)
              : const Color(0x10ffffff),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected
                ? color.withValues(alpha: 0.45)
                : const Color(0x223b4352),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(Icons.add, color: color, size: 14),
            if (totalSelected > 0) ...[
              const SizedBox(width: 5),
              Text(
                '$totalSelected',
                style: TextStyle(
                  color: color,
                  fontWeight: tcAppStrongFontWeight,
                  fontSize: 11,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

enum _SkillPickerActionKind {
  attachFile,
  openMarketplace,
  refreshSkills,
  addSkill
}

class _SkillPickerAction {
  const _SkillPickerAction.attachFile()
      : kind = _SkillPickerActionKind.attachFile,
        skill = null;

  const _SkillPickerAction.openMarketplace()
      : kind = _SkillPickerActionKind.openMarketplace,
        skill = null;

  const _SkillPickerAction.refreshSkills()
      : kind = _SkillPickerActionKind.refreshSkills,
        skill = null;

  const _SkillPickerAction.addSkill(this.skill)
      : kind = _SkillPickerActionKind.addSkill;

  final _SkillPickerActionKind kind;
  final SkillCatalogEntry? skill;
}

class _WorkflowModeMenu extends StatelessWidget {
  const _WorkflowModeMenu({
    required this.value,
    required this.onSelected,
    this.compact = false,
  });

  final TasteCodeUIMode value;
  final ValueChanged<TasteCodeUIMode> onSelected;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final color = _workflowModeColor(value);
    final controlColor =
        context.tcPalette.darkPanels ? color : context.tcPalette.text;
    return PopupMenuButton<TasteCodeUIMode>(
      tooltip: 'Workflow mode',
      color: context.tcPalette.surface,
      onSelected: onSelected,
      itemBuilder: (context) => TasteCodeUIMode.values.map((mode) {
        final selected = value == mode;
        final optionColor = _workflowModeColor(mode);
        return PopupMenuItem<TasteCodeUIMode>(
          value: mode,
          child: Row(
            children: [
              Icon(tasteCodeUIModeIcon(mode), color: optionColor, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      tasteCodeUIModeLabel(mode),
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    Text(
                      _workflowModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 11),
                    ),
                  ],
                ),
              ),
              if (selected) Icon(Icons.check, color: optionColor, size: 16),
            ],
          ),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.darkPanels
                    ? Color.alphaBlend(color.withValues(alpha: 0.10), tcSurface)
                    : Colors.transparent,
                shape: BoxShape.circle,
                border: Border.all(color: context.tcPalette.line),
              ),
              child: Icon(tasteCodeUIModeIcon(value),
                  color: controlColor, size: 13),
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(tasteCodeUIModeIcon(value), color: controlColor, size: 14),
                const SizedBox(width: 3),
                Text(
                  tasteCodeUIModeLabel(value),
                  style: TextStyle(
                    color: controlColor,
                    fontWeight: tcAppFontWeight,
                    fontSize: 11,
                  ),
                ),
                Icon(Icons.expand_more, color: controlColor, size: 13),
              ],
            ),
    );
  }
}

Color _workflowModeColor(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.plan:
      return const Color(0xff60a5fa);
    case TasteCodeUIMode.design:
      return const Color(0xff8fd3ff);
    case TasteCodeUIMode.AutoByTaste:
      return const Color(0xfff0d35a);
    case TasteCodeUIMode.featureManager:
      return const Color(0xffc084fc);
    case TasteCodeUIMode.pluginMcp:
      return const Color(0xff7dd3fc);
    case TasteCodeUIMode.mcpConnect:
      return const Color(0xff34d399);
    case TasteCodeUIMode.gsd:
      return const Color(0xff83d982);
    case TasteCodeUIMode.defaultMode:
      return tcMuted;
  }
}

String _workflowModeDescription(TasteCodeUIMode mode) {
  switch (mode) {
    case TasteCodeUIMode.plan:
      return 'Research with search tools, inspect context, and return an implementation plan without edits.';
    case TasteCodeUIMode.design:
      return 'Design-first workspace and visual planning.';
    case TasteCodeUIMode.AutoByTaste:
      return 'Guided AutoByTaste workflow with milestones.';
    case TasteCodeUIMode.featureManager:
      return 'Feature manager skill for specs, acceptance criteria, tests, and rollout notes.';
    case TasteCodeUIMode.pluginMcp:
      return 'Load the Plugin MCP Builder skill.';
    case TasteCodeUIMode.mcpConnect:
      return 'Creates a confirmed MCP client proposal. Nothing is written until you confirm.';
    case TasteCodeUIMode.gsd:
      return 'Product builder workflow for shipping outcomes.';
    case TasteCodeUIMode.defaultMode:
      return 'Plain chat composer mode.';
  }
}

class _PermissionModeMenu extends StatelessWidget {
  const _PermissionModeMenu({
    required this.value,
    required this.onSelected,
    this.compact = false,
  });

  final String value;
  final ValueChanged<String> onSelected;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizePermissionMode(value);
    final color = permissionModeColor(normalized);
    final controlColor =
        context.tcPalette.darkPanels ? color : context.tcPalette.text;
    return PopupMenuButton<String>(
      tooltip: 'Permission mode',
      color: context.tcPalette.surface,
      onSelected: onSelected,
      itemBuilder: (context) => permissionModeOptions.map((mode) {
        final selected = normalized == mode;
        final optionColor = permissionModeColor(mode);
        return PopupMenuItem<String>(
          value: mode,
          child: Row(
            children: [
              Icon(permissionModeIcon(mode), color: optionColor, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      permissionModeLabel(mode),
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    Text(
                      permissionModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 11),
                    ),
                  ],
                ),
              ),
              if (selected) Icon(Icons.check, color: optionColor, size: 16),
            ],
          ),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.darkPanels
                    ? Color.alphaBlend(color.withValues(alpha: 0.10), tcSurface)
                    : Colors.transparent,
                shape: BoxShape.circle,
                border: Border.all(color: context.tcPalette.line),
              ),
              child: Icon(permissionModeIcon(normalized),
                  color: controlColor, size: 13),
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(permissionModeIcon(normalized),
                    color: controlColor, size: 14),
                const SizedBox(width: 3),
                Text(
                  permissionModeLabel(normalized),
                  style: TextStyle(
                    color: controlColor,
                    fontWeight: tcAppFontWeight,
                    fontSize: 11,
                  ),
                ),
                Icon(Icons.expand_more, color: controlColor, size: 13),
              ],
            ),
    );
  }
}

class _TurnEconomyModeMenu extends StatelessWidget {
  const _TurnEconomyModeMenu({
    required this.value,
    required this.onSelected,
    this.compact = false,
  });

  final String value;
  final ValueChanged<String> onSelected;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizeTurnEconomyMode(value);
    final color = turnEconomyModeColor(normalized);
    final controlColor =
        context.tcPalette.darkPanels ? color : context.tcPalette.text;
    return PopupMenuButton<String>(
      tooltip: 'Turn economy mode',
      color: context.tcPalette.surface,
      onSelected: onSelected,
      itemBuilder: (context) => turnEconomyModeOptions.map((mode) {
        final selected = normalized == mode;
        final optionColor = turnEconomyModeColor(mode);
        return PopupMenuItem<String>(
          value: mode,
          child: Row(
            children: [
              Icon(turnEconomyModeIcon(mode), color: optionColor, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      turnEconomyModeLabel(mode),
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    Text(
                      turnEconomyModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: 11,
                      ),
                    ),
                  ],
                ),
              ),
              if (selected) Icon(Icons.check, color: optionColor, size: 16),
            ],
          ),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.darkPanels
                    ? Color.alphaBlend(color.withValues(alpha: 0.10), tcSurface)
                    : Colors.transparent,
                shape: BoxShape.circle,
                border: Border.all(color: context.tcPalette.line),
              ),
              child: Icon(
                turnEconomyModeIcon(normalized),
                color: controlColor,
                size: 13,
              ),
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  turnEconomyModeIcon(normalized),
                  color: controlColor,
                  size: 14,
                ),
                const SizedBox(width: 3),
                Text(
                  turnEconomyModeShortLabel(normalized),
                  style: TextStyle(
                    color: controlColor,
                    fontWeight: tcAppFontWeight,
                    fontSize: 11,
                  ),
                ),
                Icon(Icons.expand_more, color: controlColor, size: 13),
              ],
            ),
    );
  }
}


class _ChatThinkingModeMenu extends StatelessWidget {
  const _ChatThinkingModeMenu({
    required this.value,
    required this.onSelected,
  });

  final ChatThinkingMode value;
  final ValueChanged<ChatThinkingMode> onSelected;

  @override
  Widget build(BuildContext context) {
    final controlColor = context.tcPalette.text;
    return PopupMenuButton<ChatThinkingMode>(
      tooltip: 'Chat thinking mode',
      color: context.tcPalette.surface,
      onSelected: onSelected,
      itemBuilder: (context) => ChatThinkingMode.values.map((mode) {
        final selected = mode == value;
        return PopupMenuItem<ChatThinkingMode>(
          value: mode,
          child: Row(
            children: [
              Icon(_chatThinkingModeIcon(mode),
                  color: context.tcPalette.text, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      mode.label,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    Text(
                      _chatThinkingModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: 11,
                      ),
                    ),
                  ],
                ),
              ),
              if (selected) Icon(Icons.check, color: context.tcPalette.text, size: 16),
            ],
          ),
        );
      }).toList(),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(_chatThinkingModeIcon(value), color: controlColor, size: 14),
          const SizedBox(width: 3),
          Text(
            value.label,
            style: TextStyle(
              color: controlColor,
              fontWeight: tcAppFontWeight,
              fontSize: 11,
            ),
          ),
          Icon(Icons.expand_more, color: controlColor, size: 13),
        ],
      ),
    );
  }
}

IconData _chatThinkingModeIcon(ChatThinkingMode mode) {
  switch (mode) {
    case ChatThinkingMode.general:
      return Icons.tune;
    case ChatThinkingMode.coding:
      return Icons.code;
    case ChatThinkingMode.precise:
      return Icons.center_focus_strong;
  }
}

String _chatThinkingModeDescription(ChatThinkingMode mode) {
  switch (mode) {
    case ChatThinkingMode.general:
      return 'Balanced local chat sampling';
    case ChatThinkingMode.coding:
      return 'Lower temperature for code and edits';
    case ChatThinkingMode.precise:
      return 'Deterministic, focused responses';
  }
}

class _ComposerGitBranch extends StatelessWidget {
  const _ComposerGitBranch({
    required this.status,
    required this.onSelected,
  });

  final RuntimeGitStatus? status;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerGitBranchLabel(status);
    final available = label != 'no git';
    final branches = composerBranchChoices(status);
    final child = _ComposerMetaPill(
      label: 'Branch',
      value: label,
      icon: Icons.call_split,
      color: available ? context.tcPalette.text : tcToolRunningText,
      valueColor: available ? context.tcPalette.text : tcToolRunningText,
      chevron: branches.isNotEmpty,
    );
    if (branches.isEmpty) {
      return Tooltip(
        message: available ? 'GitHub branch' : 'Git workspace unavailable',
        child: child,
      );
    }
    return Tooltip(
      message: 'Switch Git branch',
      child: PopupMenuButton<String>(
        tooltip: 'Switch Git branch',
        color: context.tcPalette.surface,
        constraints: const BoxConstraints(
          maxHeight: 280,
          minWidth: 260,
          maxWidth: 360,
        ),
        onSelected: onSelected,
        itemBuilder: (context) => [
          for (final branch in branches)
            PopupMenuItem<String>(
              value: branch.name,
              enabled: !branch.current,
              child: Row(
                children: [
                  Icon(
                    branch.current ? Icons.radio_button_checked : Icons.circle,
                    size: branch.current ? 17 : 8,
                    color: branch.current
                        ? context.tcPalette.text
                        : (branch.remote
                            ? context.tcPalette.muted
                            : context.tcPalette.text),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          branch.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: branch.current
                                ? context.tcPalette.text
                                : (branch.remote
                                    ? context.tcPalette.muted
                                    : context.tcPalette.text),
                            fontSize: 13,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                        if (branch.subject.trim().isNotEmpty ||
                            branch.upstream.trim().isNotEmpty)
                          Text(
                            [
                              if (branch.remote) 'remote',
                              if (branch.upstream.trim().isNotEmpty)
                                branch.upstream.trim(),
                              if (branch.subject.trim().isNotEmpty)
                                branch.subject.trim(),
                            ].join(' · '),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              color: context.tcPalette.muted,
                              fontSize: 11,
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
        ],
        child: child,
      ),
    );
  }
}

class _ComposerMetaPill extends StatelessWidget {
  const _ComposerMetaPill({
    required this.label,
    required this.value,
    required this.icon,
    required this.color,
    this.valueColor = tcText,
    this.loading = false,
    this.error = false,
    this.chevron = false,
  });

  final String label;
  final String value;
  final IconData icon;
  final Color color;
  final Color valueColor;
  final bool loading;
  final bool error;
  final bool chevron;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final lightMode = !palette.darkPanels;
    final plainColor = lightMode ? palette.neutralActive : valueColor;
    final mutedColor = lightMode ? palette.neutralSecondary : palette.muted;
    final iconColor = error
        ? tcRed
        : loading
            ? palette.neutralTertiary
            : lightMode
                ? palette.neutralActive
                : color;
    const borderColor = Colors.transparent;
    const backgroundColor = Colors.transparent;
    return Container(
      height: 24,
      constraints: const BoxConstraints(maxWidth: 210),
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(7),
        border: lightMode ? null : Border.all(color: borderColor),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            loading ? Icons.sync : icon,
            size: 12,
            color: iconColor,
          ),
          const SizedBox(width: 5),
          Text(
            label,
            style: TextStyle(
              color: mutedColor,
              fontSize: 9,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(width: 5),
          Flexible(
            child: Text(
              value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: error ? tcRed : plainColor,
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          if (chevron) ...[
            const SizedBox(width: 2),
            Icon(
              Icons.expand_more,
              color: error ? tcRed : mutedColor,
              size: 13,
            ),
          ],
        ],
      ),
    );
  }
}

class _ComposerProviderMenu extends StatelessWidget {
  const _ComposerProviderMenu({
    required this.session,
    required this.activeModelRoute,
    required this.choices,
    required this.loading,
    required this.error,
    required this.fallback,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final ChatModelRoute activeModelRoute;
  final List<RuntimeProviderChoice> choices;
  final bool loading;
  final String error;
  final String fallback;
  final ValueChanged<RuntimeProviderChoice> onSelected;

  @override
  Widget build(BuildContext context) {
    final menuChoices = enabledProviderChoices(choices);
    final activeChoice = activeProviderChoice(menuChoices, session);
    final activeProviderKey = firstNonEmpty([
      activeModelRoute.providerId,
      activeModelRoute.providerLabel,
      activeChoice?.id ?? '',
    ]).trim().toLowerCase();
    final label = menuChoices.isEmpty
        ? 'No enabled LLM providers'
        : composerProviderLabel(
            session,
            activeChoice?.displayName ?? fallback,
            activeRoute: activeModelRoute,
          );
    final tooltip = error.trim().isEmpty
        ? (menuChoices.isEmpty
            ? 'No enabled LLM providers. Enable a provider in Settings.'
            : 'Switch LLM provider')
        : 'Provider list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Provider',
      value: label,
      icon: Icons.hub_outlined,
      color: context.tcPalette.text,
      valueColor: context.tcPalette.text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: menuChoices.isNotEmpty,
    );
    if (menuChoices.isEmpty) {
      return Tooltip(message: tooltip, child: child);
    }
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: context.tcPalette.surface,
      enabled: !loading,
      onSelected: (id) {
        final choice = menuChoices.firstWhere(
          (choice) => choice.id == id,
          orElse: () => menuChoices.first,
        );
        onSelected(choice);
      },
      itemBuilder: (context) => [
        for (final choice in menuChoices)
          PopupMenuItem<String>(
            value: choice.id,
            enabled: choice.available || choice.canReauthorizeOAuth,
            child: Row(
              children: [
                Icon(
                  _providerChoiceMatchesKey(choice, activeProviderKey)
                      ? Icons.radio_button_checked
                      : Icons.circle,
                  size: _providerChoiceMatchesKey(choice, activeProviderKey)
                      ? 17
                      : 8,
                  color: _providerChoiceMatchesKey(choice, activeProviderKey)
                      ? context.tcPalette.text
                      : (choice.available || choice.canReauthorizeOAuth
                          ? context.tcPalette.muted
                          : tcToolRunningText),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        choice.displayName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available || choice.canReauthorizeOAuth
                              ? tcText
                              : tcToolRunningText,
                          fontSize: 13,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                      Text(
                        choice.canReauthorizeOAuth
                            ? 'reauthorize ChatGPT OAuth'
                            : choice.summary,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available || choice.canReauthorizeOAuth
                              ? tcMuted
                              : tcToolRunningText,
                          fontSize: 11,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
      child: child,
    );
  }
}

bool _providerChoiceMatchesKey(RuntimeProviderChoice choice, String key) {
  if (key.trim().isEmpty) {
    return choice.active;
  }
  return [
    choice.id,
    choice.label,
    choice.provider,
  ]
      .map((value) => value.trim().toLowerCase())
      .contains(key.trim().toLowerCase());
}

class _ComposerModelMenu extends StatelessWidget {
  const _ComposerModelMenu({
    required this.session,
    required this.activeModelRoute,
    required this.choices,
    required this.modelChoices,
    required this.loading,
    required this.error,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final ChatModelRoute activeModelRoute;
  final List<RuntimeProviderChoice> choices;
  final List<String> modelChoices;
  final bool loading;
  final String error;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerModelLabel(session, activeRoute: activeModelRoute);
    final models = composerModelChoices(
      session,
      choices,
      modelChoices,
      activeRoute: activeModelRoute,
    );
    final selectedModel = firstNonEmpty([
      activeModelRoute.model,
      session?.model ?? '',
    ]);
    final tooltip =
        error.trim().isEmpty ? 'Switch model' : 'Model list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Model',
      value: label,
      icon: Icons.memory_outlined,
      color: tcGreen,
      valueColor: tcText,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: true,
    );
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: context.tcPalette.surface,
      enabled: !loading,
      onSelected: (value) async {
        if (value == '__custom_model__') {
          final custom = await _askForModel(context, label);
          if (custom == null || custom.trim().isEmpty) {
            return;
          }
          onSelected(custom.trim());
          return;
        }
        onSelected(value);
      },
      itemBuilder: (context) => [
        for (final model in models)
          PopupMenuItem<String>(
            value: model,
            child: Row(
              children: [
                Icon(
                  model.trim() == selectedModel
                      ? Icons.radio_button_checked
                      : Icons.circle,
                  size: model.trim() == selectedModel ? 17 : 8,
                  color: model.trim() == selectedModel
                      ? context.tcPalette.text
                      : context.tcPalette.muted,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    model,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (models.isNotEmpty) const PopupMenuDivider(),
        PopupMenuItem<String>(
          value: '__custom_model__',
          child: Row(
            children: [
              Icon(Icons.edit_outlined,
                  color: context.tcPalette.muted, size: 17),
              const SizedBox(width: 10),
              Text(
                'Custom model...',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
        ),
      ],
      child: child,
    );
  }

  Future<String?> _askForModel(BuildContext context, String current) async {
    final controller = TextEditingController(
      text: current == 'model' ? '' : current,
    );
    try {
      return await showDialog<String>(
        context: context,
        builder: (context) {
          return AlertDialog(
            backgroundColor: context.tcPalette.surface,
            title: Text(
              'Model',
              style: TextStyle(color: context.tcPalette.text),
            ),
            content: TextField(
              controller: controller,
              autofocus: true,
              decoration: InputDecoration(
                hintText: 'model name',
                hintStyle: TextStyle(color: context.tcPalette.muted),
              ),
              style: TextStyle(color: context.tcPalette.text),
              onSubmitted: (value) => Navigator.of(context).pop(value),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: const Text('Cancel'),
              ),
              FilledButton(
                onPressed: () =>
                    Navigator.of(context).pop(controller.text.trim()),
                child: const Text('Use'),
              ),
            ],
          );
        },
      );
    } finally {
      controller.dispose();
    }
  }
}
