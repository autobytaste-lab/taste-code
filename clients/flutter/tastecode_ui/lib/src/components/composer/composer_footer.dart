// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _ComposerFooter extends StatelessWidget {
  const _ComposerFooter({
    required this.busy,
    required this.attachments,
    required this.permissionMode,
    required this.turnEconomyMode,
    required this.chatThinkingMode,
    required this.vllmTemperature,
    required this.showVllmTemperature,
    required this.showChatThinkingMode,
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
    required this.onSelectPermissionMode,
    required this.onSelectTurnEconomyMode,
    required this.onSelectChatThinkingMode,
    required this.onSelectVllmTemperature,
    required this.onSelectUIMode,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final String permissionMode;
  final String turnEconomyMode;
  final ChatThinkingMode chatThinkingMode;
  final double vllmTemperature;
  final bool showVllmTemperature;
  final bool showChatThinkingMode;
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
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<String> onSelectTurnEconomyMode;
  final ValueChanged<ChatThinkingMode> onSelectChatThinkingMode;
  final ValueChanged<double> onSelectVllmTemperature;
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
        if (showChatThinkingMode)
          _ChatThinkingModeMenu(
            value: chatThinkingMode,
            onSelected: onSelectChatThinkingMode,
          ),
        if (showVllmTemperature)
          _VllmTemperatureMenu(
            value: vllmTemperature,
            onSelected: onSelectVllmTemperature,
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
    final isRecordingOrTranscribing = voiceRecording || voiceTranscribing;
    return Tooltip(
      message: voiceTranscribing
          ? 'Processing voice audio'
          : voiceRecording
              ? 'Stop recording and send to chat'
              : 'Record voice and send to chat',
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: voiceTranscribing ? null : onPickVoiceAudio,
        child: Container(
          width: 30,
          height: 30,
          decoration: BoxDecoration(
            color: isRecordingOrTranscribing
                ? context.tcPalette.selectedFill
                : (context.tcPalette.darkPanels
                    ? Colors.white.withValues(alpha: 0.06)
                    : Colors.black.withValues(alpha: 0.045)),
            shape: BoxShape.circle,
            border: Border.all(
              color: isRecordingOrTranscribing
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
            color: isRecordingOrTranscribing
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
    required this.isNewChat,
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
  final bool isNewChat;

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
              if (showProviderAndModel && !isNewChat) ...[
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
