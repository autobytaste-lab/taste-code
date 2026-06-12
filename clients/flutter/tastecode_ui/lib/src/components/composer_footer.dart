part of '../tastecode_ui.dart';

enum VoiceInputMode { voice, record }

class _ComposerFooter extends StatelessWidget {
  const _ComposerFooter({
    required this.busy,
    required this.attachments,
    required this.permissionMode,
    required this.turnEconomyMode,
    required this.uiMode,
    required this.contextWindow,
    required this.skills,
    required this.activeSkills,
    required this.skillsLoading,
    required this.onPickAttachments,
    required this.onPickVoiceAudio,
    required this.onOpenPlugins,
    required this.onRefreshSkills,
    required this.onAddSkillToChat,
    required this.voiceRecording,
    required this.voiceTranscribing,
    required this.voiceInputMode,
    required this.onSelectVoiceInputMode,
    required this.onSelectPermissionMode,
    required this.onSelectTurnEconomyMode,
    required this.onSelectUIMode,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final String permissionMode;
  final String turnEconomyMode;
  final TasteCodeUIMode uiMode;
  final RuntimeContext? contextWindow;
  final List<SkillCatalogEntry> skills;
  final List<ActiveSkillRef> activeSkills;
  final bool skillsLoading;
  final VoidCallback onPickAttachments;
  final VoidCallback onPickVoiceAudio;
  final VoidCallback onOpenPlugins;
  final Future<void> Function() onRefreshSkills;
  final ValueChanged<SkillCatalogEntry> onAddSkillToChat;
  final bool voiceRecording;
  final bool voiceTranscribing;
  final VoiceInputMode voiceInputMode;
  final ValueChanged<VoiceInputMode> onSelectVoiceInputMode;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<String> onSelectTurnEconomyMode;
  final ValueChanged<TasteCodeUIMode> onSelectUIMode;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final leftGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.start,
      children: [
        _ComposerAttachSkillMenu(
          busy: busy,
          attachments: attachments,
          skills: skills,
          activeSkills: activeSkills,
          loading: skillsLoading,
          onPickAttachments: onPickAttachments,
          onOpenPlugins: onOpenPlugins,
          onRefreshSkills: onRefreshSkills,
          onAddSkill: onAddSkillToChat,
        ),
        _voiceButton(context),
        _VoiceInputModeMenu(
          value: voiceInputMode,
          enabled: !voiceRecording && !voiceTranscribing,
          onSelected: onSelectVoiceInputMode,
        ),
        _WorkflowModeMenu(
          value: uiMode,
          onSelected: onSelectUIMode,
        ),
        _PermissionModeMenu(
          value: permissionMode,
          onSelected: onSelectPermissionMode,
        ),
        _TurnEconomyModeMenu(
          value: turnEconomyMode,
          onSelected: onSelectTurnEconomyMode,
        ),
      ],
    );
    final rightGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.end,
      children: [
        if (attachments.isNotEmpty) _attachmentCount(context),
        if ((contextWindow?.max ?? 0) > 0)
          _ComposerContextProgress(contextWindow: contextWindow),
        if (busy) _stopButton(),
        _sendButton(context),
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

  Widget _voiceButton(BuildContext context) {
    return Tooltip(
      message: voiceTranscribing
          ? (voiceInputMode == VoiceInputMode.record
              ? 'Sending voice audio'
              : 'Transcribing voice audio')
          : voiceRecording
              ? (voiceInputMode == VoiceInputMode.record
                  ? 'Stop and send voice audio to chat'
                  : 'Stop and transcribe voice into composer')
              : (voiceInputMode == VoiceInputMode.record
                  ? 'Record audio and send it to chat'
                  : 'Record voice and transcribe it into the composer'),
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: voiceTranscribing ? null : onPickVoiceAudio,
        child: Container(
          width: 30,
          height: 30,
          decoration: BoxDecoration(
            color: voiceRecording || voiceTranscribing
                ? context.tcPalette.selectedFill
                : (context.tcPalette.darkPanels
                    ? Colors.white.withValues(alpha: 0.06)
                    : Colors.black.withValues(alpha: 0.045)),
            shape: BoxShape.circle,
            border: Border.all(
              color: voiceRecording || voiceTranscribing
                  ? context.tcPalette.selectedBorder
                  : context.tcPalette.line.withValues(alpha: 0.46),
            ),
          ),
          child: Icon(
            voiceTranscribing
                ? Icons.graphic_eq
                : voiceRecording
                    ? Icons.stop_circle_outlined
                    : Icons.mic_none_outlined,
            color: voiceRecording || voiceTranscribing
                ? context.tcPalette.text
                : context.tcPalette.muted,
            size: 16,
          ),
        ),
      ),
    );
  }

  Widget _attachmentCount(BuildContext context) {
    return Text(
      '${attachments.length} files',
      style: TextStyle(
        color: context.tcPalette.neutralTertiary,
        fontSize: 12,
        fontWeight: tcAppFontWeight,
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
          width: 32,
          height: 32,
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
            color: tcRed,
          ),
        ),
      ),
    );
  }

  Widget _sendButton(BuildContext context) {
    final palette = context.tcPalette;
    final background = palette.darkPanels ? Colors.white : Colors.black;
    final foreground = palette.darkPanels ? Colors.black : Colors.white;
    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: onSubmit,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            color: background,
            shape: BoxShape.circle,
            boxShadow: [
              BoxShadow(
                color: background.withValues(
                    alpha: palette.darkPanels ? 0.14 : 0.20),
                blurRadius: 12,
                offset: const Offset(0, 4),
              ),
            ],
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 18,
            color: foreground,
          ),
        ),
      ),
    );
  }
}

class _VoiceInputModeMenu extends StatelessWidget {
  const _VoiceInputModeMenu({
    required this.value,
    required this.onSelected,
    this.enabled = true,
    this.compact = false,
  });

  final VoiceInputMode value;
  final ValueChanged<VoiceInputMode> onSelected;
  final bool enabled;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final selected = value == VoiceInputMode.record;
    final accent = selected ? palette.yellow : palette.blue;
    final label = value == VoiceInputMode.record ? 'record' : 'voice';
    final icon = value == VoiceInputMode.record
        ? Icons.attach_file_outlined
        : Icons.record_voice_over_outlined;
    final child = Container(
      padding: EdgeInsets.symmetric(
        horizontal: compact ? 8 : 9,
        vertical: compact ? 5 : 6,
      ),
      decoration: BoxDecoration(
        color: enabled
            ? accent.withValues(alpha: palette.darkPanels ? 0.13 : 0.10)
            : palette.line.withValues(alpha: 0.14),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(
          color: enabled
              ? accent.withValues(alpha: 0.34)
              : palette.line.withValues(alpha: 0.28),
        ),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            icon,
            size: compact ? 13 : 14,
            color: enabled ? accent : palette.muted,
          ),
          if (!compact) ...[
            const SizedBox(width: 5),
            Text(
              label,
              style: TextStyle(
                color: enabled ? accent : palette.muted,
                fontSize: 11,
                fontWeight: tcAppStrongFontWeight,
              ),
            ),
          ],
          const SizedBox(width: 3),
          Icon(
            Icons.expand_more,
            size: compact ? 12 : 13,
            color: enabled ? accent : palette.muted,
          ),
        ],
      ),
    );
    return Tooltip(
      message: value == VoiceInputMode.record
          ? 'Record mode: send captured audio to the chat conversation'
          : 'Voice mode: transcribe speech to text in the composer',
      child: PopupMenuButton<VoiceInputMode>(
        enabled: enabled,
        tooltip: '',
        onSelected: onSelected,
        itemBuilder: (context) => const [
          PopupMenuItem(
            value: VoiceInputMode.voice,
            child: ListTile(
              dense: true,
              leading: Icon(Icons.record_voice_over_outlined),
              title: Text('Voice mode'),
              subtitle: Text('Transcribe speech into the composer'),
            ),
          ),
          PopupMenuItem(
            value: VoiceInputMode.record,
            child: ListTile(
              dense: true,
              leading: Icon(Icons.attach_file_outlined),
              title: Text('Record mode'),
              subtitle: Text('Send captured audio to the chat'),
            ),
          ),
        ],
        child: child,
      ),
    );
  }
}

class _ComposerMetaLine extends StatelessWidget {
  const _ComposerMetaLine({
    required this.session,
    required this.activeModelRoute,
    required this.gitStatus,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.showProviderAndModel,
    required this.status,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
  });

  final RuntimeSession? session;
  final ChatModelRoute activeModelRoute;
  final RuntimeGitStatus? gitStatus;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final bool showProviderAndModel;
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
              if (showProviderAndModel) ...[
                const SizedBox(width: 6),
                _ComposerProviderMenu(
                  session: session,
                  activeModelRoute: activeModelRoute,
                  choices: providerChoices,
                  loading: providerLoading,
                  error: providerError,
                  fallback: status,
                  onSelected: onSelectProvider,
                ),
                const SizedBox(width: 6),
                _ComposerModelMenu(
                  session: session,
                  activeModelRoute: activeModelRoute,
                  choices: providerChoices,
                  modelChoices: modelChoices,
                  loading: providerLoading || modelLoading,
                  error: modelError,
                  onSelected: onSelectModel,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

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
      spacing: 7,
      runSpacing: 6,
      children: children,
    );
  }
}
