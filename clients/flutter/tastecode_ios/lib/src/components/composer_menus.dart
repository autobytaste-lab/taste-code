// Extracted from composer.dart to keep composer UI maintainable.
part of '../../main.dart';

class _ComposerFooterGroup extends StatelessWidget {
  const _ComposerFooterGroup({
    required this.children,
    required this.alignment,
  });

  final List<Widget> children;
  final WrapAlignment alignment;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      alignment: alignment,
      crossAxisAlignment: WrapCrossAlignment.center,
      spacing: 12,
      runSpacing: 8,
      children: children,
    );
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
    return PopupMenuButton<String>(
      tooltip: 'Permission mode',
      color: _surface,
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
                      style: const TextStyle(
                        color: _text,
                        fontSize: 12.5,
                        fontWeight: _appFontWeight,
                      ),
                    ),
                    Text(
                      permissionModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11),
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
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color:
                    Color.alphaBlend(color.withValues(alpha: 0.10), _surface),
                shape: BoxShape.circle,
                border: Border.all(color: color.withValues(alpha: 0.35)),
              ),
              child:
                  Icon(permissionModeIcon(normalized), color: color, size: 17),
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(permissionModeIcon(normalized), color: color, size: 16),
                const SizedBox(width: 5),
                Text(
                  permissionModeLabel(normalized),
                  style: TextStyle(
                    color: color,
                    fontWeight: _appFontWeight,
                    fontSize: 12,
                  ),
                ),
                Icon(Icons.expand_more, color: color, size: 16),
              ],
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
      color: available ? _yellow : _toolRunningText,
      valueColor: available ? _text : _toolRunningText,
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
        color: _surface,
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
                        ? _yellow
                        : (branch.remote ? _muted : _text),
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
                                ? _yellow
                                : (branch.remote ? _muted : _text),
                            fontSize: 13,
                            fontWeight: _appFontWeight,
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
                            style: const TextStyle(
                              color: _muted,
                              fontSize: 10.5,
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
    this.valueColor = _text,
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
    final borderColor = error
        ? const Color(0x44ff6b8a)
        : color == _toolRunningText
            ? const Color(0x183b4352)
            : color.withValues(alpha: 0.18);
    final backgroundColor = error
        ? const Color(0x0cff6b8a)
        : color == _toolRunningText
            ? Colors.transparent
            : color.withValues(alpha: 0.035);
    return Container(
      height: 22,
      constraints: const BoxConstraints(maxWidth: 168),
      padding: const EdgeInsets.symmetric(horizontal: 6),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: borderColor),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            loading ? Icons.sync : icon,
            size: 12,
            color: error
                ? _red
                : loading
                    ? _yellow
                    : color,
          ),
          const SizedBox(width: 4),
          Text(
            label,
            style: const TextStyle(
              color: _muted,
              fontSize: 8.5,
              fontWeight: _appFontWeight,
              letterSpacing: 0.1,
            ),
          ),
          const SizedBox(width: 4),
          Flexible(
            child: Text(
              value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: error ? _red : valueColor,
                fontSize: 11,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          if (chevron) ...[
            const SizedBox(width: 2),
            Icon(
              Icons.expand_more,
              color: error ? _red : _muted,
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
    required this.choices,
    required this.loading,
    required this.error,
    required this.fallback,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final List<RuntimeProviderChoice> choices;
  final bool loading;
  final String error;
  final String fallback;
  final ValueChanged<RuntimeProviderChoice> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerProviderLabel(session, fallback);
    final menuChoices = choices
        .where((choice) => choice.id.trim().isNotEmpty)
        .toList(growable: false);
    final tooltip = error.trim().isEmpty
        ? 'Switch LLM provider'
        : 'Provider list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Provider',
      value: label,
      icon: Icons.hub_outlined,
      color: _blue,
      valueColor: _text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: menuChoices.isNotEmpty,
    );
    if (menuChoices.isEmpty) {
      return Tooltip(message: tooltip, child: child);
    }
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _surface,
      elevation: 10,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      constraints: const BoxConstraints(
        minWidth: 260,
        maxWidth: 330,
        maxHeight: 360,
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
          PopupMenuItem<String>(
            value: choice.id,
            enabled: choice.available || choice.canReauthorizeOAuth,
            height: 46,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 3),
            child: Row(
              children: [
                Container(
                  width: 24,
                  height: 24,
                  decoration: BoxDecoration(
                    color: choice.active
                        ? const Color(0x22f0d35a)
                        : const Color(0x0fffffff),
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: choice.active
                          ? const Color(0x66f0d35a)
                          : const Color(0x183b4352),
                    ),
                  ),
                  child: Icon(
                    choice.active
                        ? Icons.check_rounded
                        : choice.canReauthorizeOAuth
                            ? Icons.key_rounded
                            : Icons.hub_outlined,
                    size: 14,
                    color: choice.active
                        ? _yellow
                        : (choice.available || choice.canReauthorizeOAuth
                            ? _muted
                            : _toolRunningText),
                  ),
                ),
                const SizedBox(width: 9),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Row(
                        children: [
                          Expanded(
                            child: Text(
                              choice.displayName,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: choice.available ||
                                        choice.canReauthorizeOAuth
                                    ? _text
                                    : _toolRunningText,
                                fontSize: 12.5,
                                fontWeight: _appFontWeight,
                              ),
                            ),
                          ),
                          if (choice.active)
                            const Text(
                              'Active',
                              style: TextStyle(
                                color: _yellow,
                                fontSize: 10,
                                fontWeight: _appFontWeight,
                              ),
                            ),
                        ],
                      ),
                      const SizedBox(height: 1),
                      Text(
                        choice.canReauthorizeOAuth
                            ? 'Reconnect ChatGPT OAuth'
                            : choice.summary,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available || choice.canReauthorizeOAuth
                              ? _muted
                              : _toolRunningText,
                          fontSize: 10.5,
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

class _ComposerModelMenu extends StatelessWidget {
  const _ComposerModelMenu({
    required this.session,
    required this.choices,
    required this.modelChoices,
    required this.loading,
    required this.error,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final List<RuntimeProviderChoice> choices;
  final List<String> modelChoices;
  final bool loading;
  final String error;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerModelLabel(session);
    final models = composerModelChoices(session, choices, modelChoices);
    final tooltip =
        error.trim().isEmpty ? 'Switch model' : 'Model list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Model',
      value: label,
      icon: Icons.memory_outlined,
      color: _green,
      valueColor: _text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: true,
    );
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _surface,
      elevation: 10,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      constraints: const BoxConstraints(
        minWidth: 260,
        maxWidth: 340,
        maxHeight: 380,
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
          PopupMenuItem<String>(
            value: model,
            height: 42,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 2),
            child: Row(
              children: [
                Icon(
                  model.trim() == (session?.model.trim() ?? '')
                      ? Icons.radio_button_checked
                      : Icons.circle,
                  size: model.trim() == (session?.model.trim() ?? '') ? 17 : 8,
                  color: model.trim() == (session?.model.trim() ?? '')
                      ? _yellow
                      : _muted,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    model,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 12.5,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (models.isNotEmpty) const PopupMenuDivider(),
        const PopupMenuItem<String>(
          value: '__custom_model__',
          height: 42,
          padding: EdgeInsets.symmetric(horizontal: 12, vertical: 2),
          child: Row(
            children: [
              Icon(Icons.edit_outlined, color: _muted, size: 17),
              SizedBox(width: 10),
              Text(
                'Custom model...',
                style: TextStyle(
                  color: _text,
                  fontSize: 13,
                  fontWeight: _appFontWeight,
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
            backgroundColor: _surface,
            title: const Text(
              'Model',
              style: TextStyle(color: _text),
            ),
            content: TextField(
              controller: controller,
              autofocus: true,
              decoration: const InputDecoration(
                hintText: 'model name',
                hintStyle: TextStyle(color: _muted),
              ),
              style: const TextStyle(color: _text),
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
