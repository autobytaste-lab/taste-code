// Extracted from composer.dart to keep composer UI maintainable.
part of '../../main.dart';

class _ComposerFooter extends StatelessWidget {
  const _ComposerFooter({
    required this.busy,
    required this.attachments,
    required this.permissionMode,
    required this.uiMode,
    required this.contextWindow,
    required this.onPickAttachments,
    required this.onSelectPermissionMode,
    required this.onSelectUIMode,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final String permissionMode;
  final TasteCodeUIMode uiMode;
  final RuntimeContext? contextWindow;
  final VoidCallback onPickAttachments;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<TasteCodeUIMode> onSelectUIMode;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final leftGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.start,
      children: [
        _attachButton(),
        _WorkflowModeMenu(
          value: uiMode,
          onSelected: onSelectUIMode,
        ),
        _PermissionModeMenu(
          value: permissionMode,
          onSelected: onSelectPermissionMode,
        ),
      ],
    );
    final rightGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.end,
      children: [
        if (attachments.isNotEmpty) _attachmentCount(),
        if ((contextWindow?.max ?? 0) > 0)
          _ComposerContextProgress(contextWindow: contextWindow),
        if (busy) _stopButton(),
        _sendButton(),
      ],
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth < 620) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Align(alignment: Alignment.centerLeft, child: leftGroup),
              const SizedBox(height: 8),
              Align(alignment: Alignment.centerRight, child: rightGroup),
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: leftGroup,
              ),
            ),
            const SizedBox(width: 24),
            Flexible(
              fit: FlexFit.loose,
              child: Align(
                alignment: Alignment.centerRight,
                child: rightGroup,
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _attachButton() {
    return Tooltip(
      message: busy
          ? 'Attach image or file to the next queued message'
          : 'Attach image or file',
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onPickAttachments,
        child: Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: attachments.isNotEmpty
                ? const Color(0x22f0d35a)
                : const Color(0x10ffffff),
            shape: BoxShape.circle,
            border: Border.all(
              color: attachments.isNotEmpty
                  ? const Color(0x77f0d35a)
                  : const Color(0x223b4352),
            ),
          ),
          child: const Icon(
            Icons.add,
            color: _muted,
            size: 18,
          ),
        ),
      ),
    );
  }

  Widget _attachmentCount() {
    return Text(
      '${attachments.length} files',
      style: const TextStyle(
        color: _muted,
        fontSize: 12,
        fontWeight: _appFontWeight,
      ),
    );
  }

  Widget _stopButton() {
    return Tooltip(
      message: 'Stop current turn',
      child: InkWell(
        onTap: onStopTurn,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            color: const Color(0x22ff6b8a),
            shape: BoxShape.circle,
            border: Border.all(
              color: const Color(0x66ff6b8a),
            ),
          ),
          child: const Icon(
            Icons.stop_rounded,
            size: 18,
            color: _red,
          ),
        ),
      ),
    );
  }

  Widget _sendButton() {
    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: onSubmit,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            color: busy ? const Color(0xff7dd3fc) : _yellow,
            shape: BoxShape.circle,
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 18,
            color: const Color(0xff171c28),
          ),
        ),
      ),
    );
  }
}

class _ComposerMetaLine extends StatelessWidget {
  const _ComposerMetaLine({
    required this.session,
    required this.gitStatus,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.status,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
  });

  final RuntimeSession? session;
  final RuntimeGitStatus? gitStatus;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final String status;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Padding(
        padding: const EdgeInsets.only(left: 2),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            children: [
              _ComposerGitBranch(
                status: gitStatus,
                onSelected: onCheckoutBranch,
              ),
              const SizedBox(width: 6),
              _ComposerProviderMenu(
                session: session,
                choices: providerChoices,
                loading: providerLoading,
                error: providerError,
                fallback: status,
                onSelected: onSelectProvider,
              ),
              const SizedBox(width: 6),
              _ComposerModelMenu(
                session: session,
                choices: providerChoices,
                modelChoices: modelChoices,
                loading: providerLoading || modelLoading,
                error: modelError,
                onSelected: onSelectModel,
              ),
            ],
          ),
        ),
      ),
    );
  }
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
    final selected = value != TasteCodeUIMode.defaultMode;
    final label = tasteCodeUIModeLabel(value);
    final tooltip = tasteCodeUIModeTooltip(value);
    return Tooltip(
      message: tooltip,
      child: PopupMenuButton<TasteCodeUIMode>(
        tooltip: tooltip,
        color: _surface,
        elevation: 10,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
        onSelected: onSelected,
        itemBuilder: (context) => [
          for (final mode in TasteCodeUIMode.values)
            PopupMenuItem<TasteCodeUIMode>(
              value: mode,
              child: Row(
                children: [
                  Icon(
                    tasteCodeUIModeIcon(mode),
                    size: 16,
                    color: mode == value ? _yellow : _muted,
                  ),
                  const SizedBox(width: 10),
                  Text(
                    tasteCodeUIModeLabel(mode),
                    style: TextStyle(
                      color: mode == value ? _yellow : _text,
                      fontSize: 13,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ],
              ),
            ),
        ],
        child: Container(
          height: compact ? 30 : 32,
          padding: EdgeInsets.symmetric(horizontal: compact ? 10 : 12),
          decoration: BoxDecoration(
            color: selected ? const Color(0x22f0d35a) : const Color(0x10ffffff),
            borderRadius: BorderRadius.circular(999),
            border: Border.all(
              color:
                  selected ? const Color(0x77f0d35a) : const Color(0x223b4352),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                tasteCodeUIModeIcon(value),
                size: compact ? 14 : 15,
                color: selected ? _yellow : _muted,
              ),
              const SizedBox(width: 7),
              Text(
                label,
                style: TextStyle(
                  color: selected ? _yellow : _muted,
                  fontSize: compact ? 12 : 13,
                  fontWeight: _appFontWeight,
                ),
              ),
              const SizedBox(width: 4),
              Icon(Icons.expand_more, size: compact ? 14 : 15, color: _muted),
            ],
          ),
        ),
      ),
    );
  }
}
