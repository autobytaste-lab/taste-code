// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

const Color _tcPremiumMenuSurfaceTop = Color(0xff18191b);
const Color _tcPremiumMenuSurfaceBottom = Color(0xff1c1d20);
const Color _tcPremiumMenuIconTile = Color(0xff2a2b2f);
const Color _tcPremiumMenuPrimaryText = Color(0xffffffff);
const Color _tcPremiumMenuSecondaryText = Color(0xff9ca3af);
const Color _tcPremiumMenuDivider = Color(0x0fffffff);
const Color _tcPremiumMenuHover = Color(0x0dffffff);
const Color _tcPremiumMenuSelected = Color(0x14ffffff);

Color get _tcPremiumPopupColor => Color.alphaBlend(
      _tcPremiumMenuSurfaceBottom.withValues(alpha: 0.28),
      _tcPremiumMenuSurfaceTop,
    );

ShapeBorder get _tcPremiumPopupShape => RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(16),
      side: const BorderSide(color: _tcPremiumMenuDivider),
    );

class _PremiumComposerMenuOption extends StatefulWidget {
  const _PremiumComposerMenuOption({
    required this.icon,
    required this.title,
    this.subtitle,
    this.selected = false,
    this.enabled = true,
    this.accent,
    this.trailing,
    this.titleMaxLines = 1,
    this.subtitleMaxLines = 2,
  });

  final IconData icon;
  final String title;
  final String? subtitle;
  final bool selected;
  final bool enabled;
  final Color? accent;
  final Widget? trailing;
  final int titleMaxLines;
  final int subtitleMaxLines;

  @override
  State<_PremiumComposerMenuOption> createState() =>
      _PremiumComposerMenuOptionState();
}

class _PremiumComposerMenuOptionState
    extends State<_PremiumComposerMenuOption> {
  bool _hovered = false;

  @override
  Widget build(BuildContext context) {
    final accent = widget.selected
        ? _tcPremiumMenuPrimaryText
        : (widget.accent ?? _tcPremiumMenuSecondaryText);
    final selected = widget.selected;
    final content = AnimatedContainer(
      duration: const Duration(milliseconds: 180),
      curve: Curves.easeOutCubic,
      padding: EdgeInsets.symmetric(
        horizontal: selected ? 8 : 9,
        vertical: selected ? 5 : 6,
      ),
      decoration: BoxDecoration(
        color: widget.selected
            ? _tcPremiumMenuSelected
            : (_hovered ? _tcPremiumMenuHover : Colors.transparent),
        borderRadius: BorderRadius.circular(selected ? 10 : 11),
      ),
      child: Row(
        children: [
          Container(
            width: selected ? 22 : 24,
            height: selected ? 22 : 24,
            decoration: BoxDecoration(
              color: _tcPremiumMenuIconTile,
              borderRadius: BorderRadius.circular(selected ? 7 : 8),
              border: Border.all(color: Colors.white.withValues(alpha: 0.07)),
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withValues(alpha: 0.14),
                  blurRadius: selected ? 6 : 8,
                  offset: Offset(0, selected ? 3 : 4),
                ),
              ],
            ),
            child: Icon(widget.icon, color: accent, size: selected ? 12 : 13),
          ),
          SizedBox(width: selected ? 8 : 9),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  widget.title,
                  maxLines: widget.titleMaxLines,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: _tcPremiumMenuPrimaryText,
                    fontSize: selected ? 12 : 13,
                    height: 1.12,
                    fontWeight: tcAppStrongFontWeight,
                    letterSpacing: -0.08,
                  ),
                ),
                if (widget.subtitle != null &&
                    widget.subtitle!.trim().isNotEmpty) ...[
                  const SizedBox(height: 2),
                  Text(
                    widget.subtitle!,
                    maxLines: selected ? 1 : widget.subtitleMaxLines,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _tcPremiumMenuSecondaryText,
                      fontSize: 10.5,
                      height: 1.18,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ],
              ],
            ),
          ),
          if (widget.trailing != null) ...[
            SizedBox(width: selected ? 6 : 8),
            widget.trailing!,
          ] else if (widget.selected) ...[
            const SizedBox(width: 6),
            const Icon(Icons.check, color: _tcPremiumMenuPrimaryText, size: 12),
          ],
        ],
      ),
    );

    return Opacity(
      opacity: widget.enabled ? 1 : 0.45,
      child: MouseRegion(
        onEnter: (_) => setState(() => _hovered = true),
        onExit: (_) => setState(() => _hovered = false),
        child: content,
      ),
    );
  }
}

PopupMenuItem<T> _premiumPopupItem<T>({
  required T value,
  required IconData icon,
  required String title,
  String? subtitle,
  bool selected = false,
  bool enabled = true,
  Color? accent,
  Widget? trailing,
  int titleMaxLines = 1,
  int subtitleMaxLines = 2,
}) {
  return PopupMenuItem<T>(
    value: value,
    enabled: enabled,
    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
    height: 0,
    child: _PremiumComposerMenuOption(
      icon: icon,
      title: title,
      subtitle: subtitle,
      selected: selected,
      enabled: enabled,
      accent: accent,
      trailing: trailing,
      titleMaxLines: titleMaxLines,
      subtitleMaxLines: subtitleMaxLines,
    ),
  );
}

PopupMenuDivider _premiumPopupDivider() => const PopupMenuDivider(
      height: 12,
    );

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
    final palette = context.tcPalette;
    final color = selected ? palette.text : palette.muted;
    final totalSelected = attachments.length + activeSkills.length;
    return PopupMenuButton<_SkillPickerAction>(
      tooltip: busy
          ? 'Attach file, image, plugin, or skill to the next queued message'
          : 'Attach file, image, plugin, or skill',
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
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
          case _SkillPickerActionKind.pickVoice:
          // Voice recording not available on desktop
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
              ? Color.alphaBlend(color.withValues(alpha: 0.12), palette.surface)
              : palette.subtleFill,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected
                ? color.withValues(alpha: 0.45)
                : palette.line.withValues(alpha: 0.55),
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
  pickVoice,
  openMarketplace,
  refreshSkills,
  addSkill
}

class _SkillPickerAction {
  const _SkillPickerAction.attachFile()
      : kind = _SkillPickerActionKind.attachFile,
        skill = null;

  const _SkillPickerAction.pickVoice()
      : kind = _SkillPickerActionKind.pickVoice,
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
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
      onSelected: onSelected,
      itemBuilder: (context) => TasteCodeUIMode.values.map((mode) {
        final selected = value == mode;
        return _premiumPopupItem<TasteCodeUIMode>(
          value: mode,
          icon: tasteCodeUIModeIcon(mode),
          title: tasteCodeUIModeLabel(mode),
          subtitle: _workflowModeDescription(mode),
          selected: selected,
          accent: _workflowModeColor(mode),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.darkPanels
                    ? Color.alphaBlend(color.withValues(alpha: 0.10),
                        context.tcPalette.surface)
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
      return tasteCodeLightPalette.muted;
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
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
      onSelected: onSelected,
      itemBuilder: (context) => permissionModeOptions.map((mode) {
        final selected = normalized == mode;
        return _premiumPopupItem<String>(
          value: mode,
          icon: permissionModeIcon(mode),
          title: permissionModeLabel(mode),
          subtitle: permissionModeDescription(mode),
          selected: selected,
          accent: permissionModeColor(mode),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.darkPanels
                    ? Color.alphaBlend(color.withValues(alpha: 0.10),
                        context.tcPalette.surface)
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
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
      onSelected: onSelected,
      itemBuilder: (context) => turnEconomyModeOptions.map((mode) {
        final selected = normalized == mode;
        return _premiumPopupItem<String>(
          value: mode,
          icon: turnEconomyModeIcon(mode),
          title: turnEconomyModeLabel(mode),
          subtitle: turnEconomyModeDescription(mode),
          selected: selected,
          accent: turnEconomyModeColor(mode),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: context.tcPalette.darkPanels
                    ? Color.alphaBlend(color.withValues(alpha: 0.10),
                        context.tcPalette.surface)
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
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
      onSelected: onSelected,
      itemBuilder: (context) => ChatThinkingMode.values.map((mode) {
        final selected = mode == value;
        return _premiumPopupItem<ChatThinkingMode>(
          value: mode,
          icon: _chatThinkingModeIcon(mode),
          title: mode.label,
          subtitle: _chatThinkingModeDescription(mode),
          selected: selected,
          accent: _tcPremiumMenuPrimaryText,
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
    case ChatThinkingMode.noThinking:
      return Icons.psychology_alt_outlined;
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
    case ChatThinkingMode.noThinking:
      return 'Disable template thinking for tool-focused turns';
    case ChatThinkingMode.general:
      return 'Balanced local chat sampling';
    case ChatThinkingMode.coding:
      return 'Lower temperature for code and edits';
    case ChatThinkingMode.precise:
      return 'Deterministic, focused responses';
  }
}

class _VllmTemperatureMenu extends StatelessWidget {
  const _VllmTemperatureMenu({
    required this.value,
    required this.onSelected,
    this.compact = false,
  });

  final double value;
  final ValueChanged<double> onSelected;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final controlColor = context.tcPalette.darkPanels
        ? _tcPremiumMenuPrimaryText
        : context.tcPalette.text;
    final normalized = value.clamp(0.0, 2.0).toDouble();
    final label = normalized.toStringAsFixed(2);
    return Tooltip(
      message: 'vLLM temperature sent as inferenceParameters.temperature',
      child: PopupMenuButton<double>(
        tooltip: 'Set vLLM temperature',
        color: _tcPremiumPopupColor,
        surfaceTintColor: Colors.transparent,
        elevation: 24,
        shadowColor: Colors.black.withValues(alpha: 0.55),
        shape: _tcPremiumPopupShape,
        constraints: const BoxConstraints(minWidth: 220, maxWidth: 260),
        onSelected: onSelected,
        itemBuilder: (context) => [
          for (final option in const <double>[
            0.0,
            0.2,
            0.4,
            0.7,
            1.0,
            1.3,
            1.6,
            2.0
          ])
            _premiumPopupItem<double>(
              value: option,
              icon: Icons.thermostat_outlined,
              title: option.toStringAsFixed(2),
              subtitle: option == 0.0
                  ? 'Deterministic'
                  : option == 0.7
                      ? 'Default balanced'
                      : option >= 1.3
                          ? 'More creative'
                          : 'Lower randomness',
              selected: (option - normalized).abs() < 0.001,
              accent: _tcPremiumMenuPrimaryText,
            ),
        ],
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.thermostat_outlined, color: controlColor, size: 14),
            const SizedBox(width: 3),
            Text(
              compact ? label : 'Temp $label',
              style: TextStyle(
                color: controlColor,
                fontWeight: tcAppFontWeight,
                fontSize: 11,
              ),
            ),
            Icon(Icons.expand_more, color: controlColor, size: 13),
          ],
        ),
      ),
    );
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
      color: available
          ? context.tcPalette.text
          : context.tcPalette.toolRunningText,
      valueColor: available
          ? context.tcPalette.text
          : context.tcPalette.toolRunningText,
      chevron: branches.isNotEmpty,
      boldValueText: 'AutoByTaste',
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
        color: _tcPremiumPopupColor,
        surfaceTintColor: Colors.transparent,
        elevation: 24,
        shadowColor: Colors.black.withValues(alpha: 0.55),
        shape: _tcPremiumPopupShape,
        constraints: const BoxConstraints(
          maxHeight: 260,
          minWidth: 220,
          maxWidth: 320,
        ),
        onSelected: onSelected,
        itemBuilder: (context) => [
          for (final branch in branches)
            _premiumPopupItem<String>(
              value: branch.name,
              icon:
                  branch.remote ? Icons.cloud_queue_outlined : Icons.call_split,
              title: branch.name,
              subtitle: [
                if (branch.remote) 'remote',
                if (branch.upstream.trim().isNotEmpty) branch.upstream.trim(),
                if (branch.subject.trim().isNotEmpty) branch.subject.trim(),
              ].join(' · '),
              selected: branch.current,
              enabled: !branch.current,
              accent: branch.remote
                  ? _tcPremiumMenuSecondaryText
                  : _tcPremiumMenuPrimaryText,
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
    this.valueColor,
    this.loading = false,
    this.error = false,
    this.chevron = false,
    this.boldValueText,
  });

  final String label;
  final String value;
  final IconData icon;
  final Color color;
  final Color? valueColor;
  final bool loading;
  final bool error;
  final bool chevron;
  final String? boldValueText;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final controlColor = error
        ? tcRed
        : loading
            ? palette.neutralTertiary
            : palette.darkPanels
                ? color
                : palette.text;
    final textColor = error ? tcRed : (valueColor ?? controlColor);
    final chevronColor = error
        ? tcRed
        : palette.darkPanels
            ? controlColor
            : palette.neutralSecondary;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          loading ? Icons.sync : icon,
          color: controlColor,
          size: 14,
        ),
        const SizedBox(width: 3),
        ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 174),
          child: _ComposerMetaValueText(
            value: value,
            color: textColor,
            boldText: boldValueText,
          ),
        ),
        if (chevron) Icon(Icons.expand_more, color: chevronColor, size: 13),
      ],
    );
  }
}

class _ComposerMetaValueText extends StatelessWidget {
  const _ComposerMetaValueText({
    required this.value,
    required this.color,
    this.boldText,
  });

  final String value;
  final Color color;
  final String? boldText;

  @override
  Widget build(BuildContext context) {
    final baseStyle = TextStyle(
      color: color,
      fontWeight: tcAppFontWeight,
      fontSize: 11,
    );
    final target = boldText;
    if (target == null || target.isEmpty) {
      return Text(
        value,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: baseStyle,
      );
    }

    final matchStart = value.indexOf(target);
    if (matchStart < 0) {
      return Text(
        value,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: baseStyle,
      );
    }

    final matchEnd = matchStart + target.length;
    return Text.rich(
      TextSpan(
        style: baseStyle,
        children: [
          if (matchStart > 0) TextSpan(text: value.substring(0, matchStart)),
          TextSpan(
            text: value.substring(matchStart, matchEnd),
            style: const TextStyle(fontWeight: FontWeight.w800),
          ),
          if (matchEnd < value.length)
            TextSpan(text: value.substring(matchEnd)),
        ],
      ),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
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
    final activeChoice = activeProviderChoiceForRoute(
      menuChoices,
      session,
      activeModelRoute,
    );
    final activeRouteMatchesChoice = activeChoice != null &&
        _providerChoiceMatchesRoute(activeChoice, activeModelRoute);
    final activeProviderKey = firstNonEmpty([
      activeRouteMatchesChoice ? activeModelRoute.providerId : '',
      activeRouteMatchesChoice ? activeModelRoute.providerLabel : '',
      activeChoice?.id ?? '',
    ]).trim().toLowerCase();
    final label = menuChoices.isEmpty
        ? 'No enabled LLM providers'
        : composerProviderLabel(
            session,
            activeChoice?.displayName ?? fallback,
            activeRoute: activeRouteMatchesChoice ? activeModelRoute : null,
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
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
      constraints: const BoxConstraints(
        maxHeight: 260,
        minWidth: 220,
        maxWidth: 320,
      ),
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
          _premiumPopupItem<String>(
            value: choice.id,
            icon: choice.canReauthorizeOAuth
                ? Icons.lock_open_outlined
                : Icons.hub_outlined,
            title: choice.displayName,
            subtitle: choice.canReauthorizeOAuth
                ? 'reauthorize ChatGPT OAuth'
                : choice.summary,
            selected: _providerChoiceMatchesKey(choice, activeProviderKey),
            enabled: choice.available || choice.canReauthorizeOAuth,
            accent: _tcPremiumMenuPrimaryText,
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

bool _providerChoiceMatchesRoute(
  RuntimeProviderChoice choice,
  ChatModelRoute route,
) {
  final routeKeys = [
    route.providerId,
    route.providerLabel,
    route.baseUrl,
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty)
      .toSet();
  if (routeKeys.isEmpty) {
    return false;
  }
  return [
    choice.id,
    choice.label,
    choice.provider,
    choice.displayName,
    choice.baseUrl,
  ]
      .map((value) => value.trim().toLowerCase())
      .where((value) => value.isNotEmpty)
      .any(routeKeys.contains);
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
      color: context.tcPalette.green,
      valueColor: context.tcPalette.text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: true,
    );
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _tcPremiumPopupColor,
      surfaceTintColor: Colors.transparent,
      elevation: 24,
      shadowColor: Colors.black.withValues(alpha: 0.55),
      shape: _tcPremiumPopupShape,
      constraints: const BoxConstraints(
        maxHeight: 260,
        minWidth: 220,
        maxWidth: 320,
      ),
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
          _premiumPopupItem<String>(
            value: model,
            icon: Icons.memory_outlined,
            title: model,
            selected: model.trim() == selectedModel,
            accent: context.tcPalette.green,
          ),
        if (models.isNotEmpty) _premiumPopupDivider(),
        _premiumPopupItem<String>(
          value: '__custom_model__',
          icon: Icons.edit_outlined,
          title: 'Custom model...',
          subtitle: 'Enter a provider-specific model name',
          accent: _tcPremiumMenuSecondaryText,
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
