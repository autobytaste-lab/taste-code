// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../tastecode_ui.dart';

const _tcNeoLightShadow = Color(0xc8ffffff);
const _tcNeoDarkShadow = Color(0x1f8aa8c2);

const _tcInputBlackGray = Color(0xff0d0d0d);

Color _tcComposerPromptFillColor(TasteCodePalette palette) {
  return palette.darkPanels
      ? _tcInputBlackGray.withValues(alpha: 0.55)
      : tcLightSoftGrey;
}

List<BoxShadow> _tcRaisedSoftShadows(
    {double blur = 18, Offset offset = const Offset(7, 8)}) {
  return [
    BoxShadow(
      color: _tcNeoDarkShadow,
      blurRadius: blur,
      offset: offset,
    ),
    BoxShadow(
      color: _tcNeoLightShadow,
      blurRadius: blur,
      offset: -offset,
    ),
  ];
}

BoxDecoration _tcNeoKeyDecoration({
  required TasteCodePalette palette,
  bool selected = false,
  Color? selectedColor,
  Color? selectedBackground,
  BoxShape shape = BoxShape.circle,
  double radius = 999,
}) {
  if (palette.darkPanels) {
    final accent = selectedColor ?? palette.yellow;
    final fill = selected
        ? selectedBackground ??
            Color.alphaBlend(
              accent.withValues(alpha: 0.16),
              palette.softGrey,
            )
        : const Color(0xff11151f);
    return BoxDecoration(
      color: fill,
      shape: shape,
      borderRadius:
          shape == BoxShape.rectangle ? BorderRadius.circular(radius) : null,
      border: Border.all(
        color: selected
            ? accent.withValues(alpha: 0.34)
            : palette.line.withValues(alpha: 0.72),
      ),
      boxShadow: [
        BoxShadow(
          color: Colors.black.withValues(alpha: 0.38),
          blurRadius: 12,
          offset: const Offset(0, 5),
        ),
        BoxShadow(
          color: Colors.white.withValues(alpha: 0.04),
          blurRadius: 8,
          offset: const Offset(-2, -2),
        ),
      ],
    );
  }
  final borderColor =
      selected ? const Color(0xffc4cbd4) : const Color(0xd8ffffff);
  return BoxDecoration(
    color: selectedBackground ??
        (selected ? const Color(0xffe7ebf0) : tcLightSoftGrey),
    shape: shape,
    borderRadius:
        shape == BoxShape.rectangle ? BorderRadius.circular(radius) : null,
    border: Border.all(color: borderColor),
    boxShadow: _tcRaisedSoftShadows(blur: 12, offset: const Offset(4, 5)),
  );
}

class _PendingAskAnswerPopup extends StatefulWidget {
  const _PendingAskAnswerPopup({
    required this.ask,
    required this.assistantText,
    required this.compact,
    required this.onAnswer,
  });

  final RuntimeAsk ask;
  final String assistantText;
  final bool compact;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswer;

  @override
  State<_PendingAskAnswerPopup> createState() => _PendingAskAnswerPopupState();
}

class _PendingAskAnswerPopupState extends State<_PendingAskAnswerPopup> {
  final _selected = <String>{};
  bool _submitting = false;

  @override
  void didUpdateWidget(covariant _PendingAskAnswerPopup oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.ask.id != widget.ask.id ||
        oldWidget.ask.question != widget.ask.question) {
      _selected.clear();
      _submitting = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    final ask = widget.ask;
    final palette = context.tcPalette;
    final answers = _pendingAskAnswers(ask, widget.assistantText);
    if (ask.answered || answers.isEmpty) {
      return const SizedBox.shrink();
    }
    return Material(
      color: Colors.transparent,
      child: Container(
        width: double.infinity,
        padding: EdgeInsets.fromLTRB(
          widget.compact ? 10 : 14,
          widget.compact ? 9 : 11,
          widget.compact ? 10 : 14,
          widget.compact ? 9 : 11,
        ),
        decoration: BoxDecoration(
          color: palette.elevatedPanel
              .withValues(alpha: palette.darkPanels ? 0.94 : 0.98),
          borderRadius: BorderRadius.circular(widget.compact ? 16 : 18),
          border:
              Border.all(color: palette.selectedBorder.withValues(alpha: 0.55)),
          boxShadow: [
            BoxShadow(
              color: palette.shadow
                  .withValues(alpha: palette.darkPanels ? 0.22 : 0.65),
              blurRadius: widget.compact ? 14 : 18,
              offset: const Offset(0, 8),
            ),
          ],
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(Icons.quiz_outlined,
                    size: 17, color: palette.selectedBorder),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    ask.question.trim().isEmpty
                        ? 'Assistant is waiting for a quiz answer'
                        : ask.question.trim(),
                    maxLines: widget.compact ? 2 : 3,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: palette.text,
                      fontSize: widget.compact ? 12 : 13,
                      height: 1.25,
                      fontWeight: tcAppStrongFontWeight,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 9),
            Wrap(
              spacing: 7,
              runSpacing: 7,
              children: [
                for (final answer in answers)
                  _PendingAskAnswerChip(
                    label: answer,
                    selected: _selected.contains(answer),
                    disabled: _submitting,
                    onTap: () => _choose(answer),
                  ),
                if (ask.multiple && _selected.isNotEmpty)
                  OutlinedButton.icon(
                    onPressed: _submitting
                        ? null
                        : () => _submit(_selected.join(', ')),
                    icon: _submitting
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.check, size: 16),
                    label: const Text('Submit selected'),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  List<String> _pendingAskAnswers(RuntimeAsk ask, String assistantText) {
    final seen = <String>{};
    final answers = <String>[];
    void add(String value) {
      final trimmed = value.trim();
      if (trimmed.isEmpty) return;
      final key = trimmed.toLowerCase();
      if (seen.add(key)) answers.add(trimmed);
    }

    for (final option in ask.options) {
      add(option);
    }
    for (final suggestion in askQuickAnswerSuggestions(
      ask,
      assistantText: assistantText,
    )) {
      add(suggestion);
    }
    return answers;
  }

  void _choose(String answer) {
    if (_submitting || widget.ask.answered) {
      return;
    }
    if (widget.ask.multiple) {
      setState(() {
        if (_selected.contains(answer)) {
          _selected.remove(answer);
        } else {
          _selected.add(answer);
        }
      });
      return;
    }
    unawaited(_submit(answer));
  }

  Future<void> _submit(String answer) async {
    final trimmed = answer.trim();
    if (trimmed.isEmpty || _submitting || widget.ask.answered) {
      return;
    }
    setState(() {
      _submitting = true;
    });
    await widget.onAnswer(widget.ask, trimmed);
    if (!mounted) {
      return;
    }
    setState(() {
      _submitting = false;
    });
  }
}

class _PendingAskAnswerChip extends StatelessWidget {
  const _PendingAskAnswerChip({
    required this.label,
    required this.selected,
    required this.disabled,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final bool disabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return InkWell(
      borderRadius: BorderRadius.circular(999),
      onTap: disabled ? null : onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        constraints: const BoxConstraints(maxWidth: 420),
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
        decoration: BoxDecoration(
          color: selected
              ? palette.selectedBorder.withValues(alpha: 0.14)
              : Colors.transparent,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected
                ? palette.selectedBorder
                : palette.line.withValues(alpha: 0.78),
          ),
        ),
        child: Text(
          label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: disabled ? palette.muted : palette.text,
            fontSize: 12,
            height: 1.15,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.busy,
    required this.session,
    required this.activeModelRoute,
    required this.gitStatus,
    required this.turnChangeSummary,
    required this.permissionMode,
    required this.turnEconomyMode,
    required this.chatThinkingMode,
    required this.vllmTemperature,
    required this.contextWindow,
    required this.status,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.showProviderAndModel,
    required this.todos,
    this.pendingAsk,
    this.pendingAskAssistantText = '',
    required this.attachments,
    required this.queuedInputs,
    required this.skills,
    this.activeSkills = const [],
    required this.skillsLoading,
    required this.dropActive,
    required this.voiceRecording,
    required this.voiceTranscribing,
    required this.voiceComposerStatus,
    required this.mobileLayout,
    required this.uiMode,
    this.padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
    required this.onSelectUIMode,
    required this.onInsertQuickPrompt,
    required this.onPickAttachments,
    required this.onPickVoiceAudio,
    required this.onOpenPlugins,
    required this.onRefreshSkills,
    required this.onAddSkillToChat,
    required this.onFilesDropped,
    required this.onPasteImage,
    required this.onRemoveAttachment,
    required this.onRemoveQueuedInput,
    required this.onSendQueuedInputAsSteer,
    required this.onAnswerAsk,
    this.onRemoveActiveSkill,
    required this.onDropActiveChanged,
    required this.onSelectPermissionMode,
    required this.onSelectTurnEconomyMode,
    required this.onSelectChatThinkingMode,
    required this.onSelectVllmTemperature,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
    required this.onStopTurn,
    required this.onSubmit,
    required this.isNewChat,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool busy;
  final RuntimeSession? session;
  final ChatModelRoute activeModelRoute;
  final RuntimeGitStatus? gitStatus;
  final TurnToolSummary? turnChangeSummary;
  final String permissionMode;
  final String turnEconomyMode;
  final ChatThinkingMode chatThinkingMode;
  final double vllmTemperature;
  final RuntimeContext? contextWindow;
  final String status;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final bool showProviderAndModel;
  final bool isNewChat;
  final List<TodoListItem> todos;
  final RuntimeAsk? pendingAsk;
  final String pendingAskAssistantText;
  final List<ChatAttachment> attachments;
  final List<QueuedChatInput> queuedInputs;
  final List<SkillCatalogEntry> skills;
  final List<ActiveSkillRef> activeSkills;
  final bool skillsLoading;
  final bool dropActive;
  final bool voiceRecording;
  final bool voiceTranscribing;
  final String voiceComposerStatus;
  final bool mobileLayout;
  final TasteCodeUIMode uiMode;
  final EdgeInsetsGeometry padding;
  final ValueChanged<TasteCodeUIMode> onSelectUIMode;
  final ValueChanged<String> onInsertQuickPrompt;
  final VoidCallback onPickAttachments;
  final VoidCallback onPickVoiceAudio;
  final VoidCallback onOpenPlugins;
  final Future<void> Function() onRefreshSkills;
  final ValueChanged<SkillCatalogEntry> onAddSkillToChat;
  final ValueChanged<List<XFile>> onFilesDropped;
  final Future<void> Function() onPasteImage;
  final ValueChanged<ChatAttachment> onRemoveAttachment;
  final ValueChanged<QueuedChatInput> onRemoveQueuedInput;
  final ValueChanged<QueuedChatInput> onSendQueuedInputAsSteer;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final ValueChanged<ActiveSkillRef>? onRemoveActiveSkill;
  final ValueChanged<bool> onDropActiveChanged;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<String> onSelectTurnEconomyMode;
  final ValueChanged<ChatThinkingMode> onSelectChatThinkingMode;
  final ValueChanged<double> onSelectVllmTemperature;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final composerBorder = dropActive ? palette.selectedBorder : palette.line;
    if (mobileLayout) {
      return _buildMobileComposer(context, composerBorder);
    }
    final composer = Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 980),
        child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (queuedInputs.isNotEmpty) ...[
                _QueuedInputPopup(
                  queuedInputs: queuedInputs,
                  onRemove: onRemoveQueuedInput,
                  onSendAsSteer: onSendQueuedInputAsSteer,
                ),
                const SizedBox(height: 8),
              ],
              if (pendingAsk != null) ...[
                _PendingAskAnswerPopup(
                  ask: pendingAsk!,
                  assistantText: pendingAskAssistantText,
                  compact: false,
                  onAnswer: onAnswerAsk,
                ),
                const SizedBox(height: 8),
              ],
              if (todos.isNotEmpty) ...[
                _TodoPopup(todos: todos),
                const SizedBox(height: 8),
              ],
              if (activeSkills.isNotEmpty) ...[
                SkillStackBadges(
                  skills: activeSkills,
                  onRemove: onRemoveActiveSkill,
                ),
                const SizedBox(height: 8),
              ],
              _ComposerFileChangeStatusPopup(
                summary: turnChangeSummary,
                compact: false,
              ),
              ValueListenableBuilder<TextEditingValue>(
                valueListenable: controller,
                builder: (context, value, _) {
                  final mention = _skillMentionGuideQuery(value);
                  if (mention != null) {
                    return Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: _SkillMentionGuidePopup(
                        query: mention.query,
                        skills: skills,
                        activeSkills: activeSkills,
                        loading: skillsLoading,
                        mobileLayout: false,
                        onRefreshSkills: onRefreshSkills,
                        onSelectSkill: (skill) =>
                            _insertSkillMention(mention, skill),
                      ),
                    );
                  }
                  final query = _slashCommandGuideQuery(value);
                  if (query == null) {
                    return const SizedBox.shrink();
                  }
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: _SlashCommandGuidePopup(
                      query: query,
                      mobileLayout: false,
                      onSelectCommand: _insertSlashCommand,
                    ),
                  );
                },
              ),
              ClipRRect(
                borderRadius: BorderRadius.circular(24),
                child: BackdropFilter(
                  filter: ui.ImageFilter.blur(sigmaX: 4, sigmaY: 4),
                  child: DecoratedBox(
                    decoration: BoxDecoration(
                      color: _tcComposerPromptFillColor(palette),
                      borderRadius: BorderRadius.circular(24),
                      boxShadow: [
                        BoxShadow(
                          color: palette.shadow.withValues(
                            alpha: palette.darkPanels ? 0.34 : 1,
                          ),
                          blurRadius: palette.darkPanels ? 20 : 24,
                          offset: const Offset(0, 12),
                        ),
                      ],
                    ),
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(14, 11, 12, 10),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          if (attachments.isNotEmpty) ...[
                            _AttachmentStrip(
                              attachments: attachments,
                              onRemove: onRemoveAttachment,
                            ),
                            const SizedBox(height: 8),
                          ] else if (dropActive) ...[
                            const _DropHint(),
                            const SizedBox(height: 8),
                          ],
                          _ComposerTextInput(
                            controller: controller,
                            focusNode: focusNode,
                            mobileLayout: false,
                            uiMode: uiMode,
                            voiceComposerStatus: voiceComposerStatus,
                            voiceRecording: voiceRecording,
                            voiceTranscribing: voiceTranscribing,
                            onPasteImage: onPasteImage,
                            onSubmit: onSubmit,
                          ),
                          const SizedBox(height: 8),
                          _ComposerQuickActions(
                            onInsertQuickPrompt: onInsertQuickPrompt,
                          ),
                          const SizedBox(height: 6),
                          _ComposerFooter(
                            busy: busy,
                            attachments: attachments,
                            permissionMode: permissionMode,
                            turnEconomyMode: turnEconomyMode,
                            chatThinkingMode: chatThinkingMode,
                            vllmTemperature: vllmTemperature,
                            showVllmTemperature:
                                _composerRouteIsVllm(activeModelRoute),
                            showChatThinkingMode:
                                shouldShowChatThinkingModeMenu(
                                    activeModelRoute, uiMode),
                            uiMode: uiMode,
                            contextWindow: contextWindow,
                            skills: skills,
                            activeSkills: activeSkills,
                            skillsLoading: skillsLoading,
                            onPickAttachments: onPickAttachments,
                            onPickVoiceAudio: onPickVoiceAudio,
                            onOpenPlugins: onOpenPlugins,
                            onRefreshSkills: onRefreshSkills,
                            onAddSkillToChat: onAddSkillToChat,
                            voiceRecording: voiceRecording,
                            voiceTranscribing: voiceTranscribing,
                            onSelectPermissionMode: onSelectPermissionMode,
                            onSelectTurnEconomyMode: onSelectTurnEconomyMode,
                            onSelectChatThinkingMode: onSelectChatThinkingMode,
                            onSelectVllmTemperature: onSelectVllmTemperature,
                            onSelectUIMode: onSelectUIMode,
                            onStopTurn: onStopTurn,
                            onSubmit: onSubmit,
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 5),
              _ComposerMetaLine(
                session: session,
                activeModelRoute: activeModelRoute,
                gitStatus: gitStatus,
                providerChoices: providerChoices,
                modelChoices: modelChoices,
                providerLoading: providerLoading,
                modelLoading: modelLoading,
                providerError: providerError,
                modelError: modelError,
                showProviderAndModel: showProviderAndModel,
                status: status,
                onSelectProvider: onSelectProvider,
                onSelectModel: onSelectModel,
                onCheckoutBranch: onCheckoutBranch,
                isNewChat: isNewChat,
              ),
            ],
          ),
        ),
      );
    return DropTarget(
      onDragEntered: (_) => onDropActiveChanged(true),
      onDragExited: (_) => onDropActiveChanged(false),
      onDragDone: (details) {
        onDropActiveChanged(false);
        onFilesDropped(details.files);
      },
      child: composer,
    );
  }

  void _insertSlashCommand(String command) {
    final normalized = command.trimRight();
    controller.value = TextEditingValue(
      text: normalized,
      selection: TextSelection.collapsed(offset: normalized.length),
    );
    focusNode.requestFocus();
  }

  void _insertSkillMention(
      _SkillMentionGuideQuery mention, SkillCatalogEntry skill) {
    final value = controller.value;
    final text = value.text;
    final start = mention.start.clamp(0, text.length);
    final end = mention.end.clamp(start, text.length);
    final token = '@${skill.mentionName} ';
    final next = text.replaceRange(start, end, token);
    final cursor = start + token.length;
    controller.value = TextEditingValue(
      text: next,
      selection: TextSelection.collapsed(offset: cursor),
    );
    onAddSkillToChat(skill);
    focusNode.requestFocus();
  }

  Widget _buildMobileComposer(BuildContext context, Color composerBorder) {
    final palette = context.tcPalette;
    final bottomInset = MediaQuery.viewInsetsOf(context).bottom;
    final hasContextProgress = (contextWindow?.max ?? 0) > 0;
    return Container(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: palette.darkPanels
              ? [
                  palette.conversationBackground.withValues(alpha: 0),
                  palette.conversationBackground
                ]
              : const [Color(0xffe8e8e4), Color(0xfff7f7f4)],
        ),
        borderRadius: BorderRadius.circular(24),
      ),
      padding: padding,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (queuedInputs.isNotEmpty) ...[
            _QueuedInputPopup(
              queuedInputs: queuedInputs,
              onRemove: onRemoveQueuedInput,
              onSendAsSteer: onSendQueuedInputAsSteer,
            ),
            const SizedBox(height: 6),
          ],
          if (pendingAsk != null) ...[
            _PendingAskAnswerPopup(
              ask: pendingAsk!,
              assistantText: pendingAskAssistantText,
              compact: true,
              onAnswer: onAnswerAsk,
            ),
            const SizedBox(height: 6),
          ],
          if (activeSkills.isNotEmpty) ...[
            SkillStackBadges(
              skills: activeSkills,
              onRemove: onRemoveActiveSkill,
            ),
            const SizedBox(height: 6),
          ],
          if (todos.isNotEmpty && bottomInset == 0) ...[
            _TodoPopup(todos: todos),
            const SizedBox(height: 6),
          ],
          _ComposerFileChangeStatusPopup(
            summary: turnChangeSummary,
            compact: true,
          ),
          ValueListenableBuilder<TextEditingValue>(
            valueListenable: controller,
            builder: (context, value, _) {
              final mention = _skillMentionGuideQuery(value);
              if (mention != null) {
                return Padding(
                  padding: const EdgeInsets.only(bottom: 6),
                  child: _SkillMentionGuidePopup(
                    query: mention.query,
                    skills: skills,
                    activeSkills: activeSkills,
                    loading: skillsLoading,
                    mobileLayout: true,
                    onRefreshSkills: onRefreshSkills,
                    onSelectSkill: (skill) =>
                        _insertSkillMention(mention, skill),
                  ),
                );
              }
              final query = _slashCommandGuideQuery(value);
              if (query == null) {
                return const SizedBox.shrink();
              }
              return Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: _SlashCommandGuidePopup(
                  query: query,
                  mobileLayout: true,
                  onSelectCommand: _insertSlashCommand,
                ),
              );
            },
          ),
          ClipRRect(
            borderRadius: BorderRadius.circular(24),
            child: BackdropFilter(
              filter: ui.ImageFilter.blur(sigmaX: 4, sigmaY: 4),
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: (palette.darkPanels ? Colors.black : Colors.white)
                      .withValues(alpha: palette.darkPanels ? 0.82 : 0.94),
                  borderRadius: BorderRadius.circular(24),
                  boxShadow: [
                    BoxShadow(
                      color: palette.shadow.withValues(
                        alpha: palette.darkPanels ? 0.34 : 1,
                      ),
                      blurRadius: palette.darkPanels ? 18 : 22,
                      offset: const Offset(0, 10),
                    ),
                  ],
                ),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(6, 7, 6, 7),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (attachments.isNotEmpty) ...[
                        _AttachmentStrip(
                          attachments: attachments,
                          onRemove: onRemoveAttachment,
                        ),
                        const SizedBox(height: 6),
                      ],
                      Row(
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          Expanded(
                            child: _ComposerTextInput(
                              controller: controller,
                              focusNode: focusNode,
                              mobileLayout: true,
                              uiMode: uiMode,
                              voiceComposerStatus: voiceComposerStatus,
                              voiceRecording: voiceRecording,
                              voiceTranscribing: voiceTranscribing,
                              onPasteImage: onPasteImage,
                              onSubmit: onSubmit,
                            ),
                          ),
                          const SizedBox(width: 3),
                          if (busy)
                            _MobileComposerIconButton(
                              tooltip: 'Stop current turn',
                              icon: Icons.stop_rounded,
                              selected: true,
                              selectedColor: tcRed,
                              selectedBackground: const Color(0x22ff6b8a),
                              onTap: onStopTurn,
                            )
                          else if (hasContextProgress)
                            Padding(
                              padding: const EdgeInsets.only(bottom: 3),
                              child: _ComposerContextProgress(
                                contextWindow: contextWindow,
                              ),
                            ),
                          const SizedBox(width: 3),
                          _MobileComposerSendButton(
                            busy: busy,
                            hasText: controller.text.trim().isNotEmpty,
                            onSubmit: onSubmit,
                          ),
                        ],
                      ),
                      const SizedBox(height: 6),
                      Row(
                        children: [
                          Expanded(
                            child: _MobileQuickActionScroller(
                              onInsertQuickPrompt: onInsertQuickPrompt,
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 4),
                      Wrap(
                        spacing: 6,
                        runSpacing: 5,
                        children: [
                          _WorkflowModeMenu(
                            value: uiMode,
                            onSelected: onSelectUIMode,
                            compact: true,
                          ),
                          _PermissionModeMenu(
                            value: permissionMode,
                            onSelected: onSelectPermissionMode,
                            compact: true,
                          ),
                          _TurnEconomyModeMenu(
                            value: turnEconomyMode,
                            onSelected: onSelectTurnEconomyMode,
                            compact: true,
                          ),
                          if (_composerRouteIsVllm(activeModelRoute))
                            _VllmTemperatureMenu(
                              value: vllmTemperature,
                              onSelected: onSelectVllmTemperature,
                              compact: true,
                            ),
                          _MobileAttachSkillMenu(
                            busy: busy,
                            attachments: attachments,
                            skills: skills,
                            activeSkills: activeSkills,
                            loading: skillsLoading,
                            onPickAttachments: onPickAttachments,
                            onOpenPlugins: onOpenPlugins,
                            onRefreshSkills: onRefreshSkills,
                            onAddSkill: onAddSkillToChat,
                            onPickVoiceAudio: onPickVoiceAudio,
                            voiceRecording: voiceRecording,
                            voiceTranscribing: voiceTranscribing,
                          ),
                        ],
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
          if (bottomInset == 0) ...[
            const SizedBox(height: 4),
            _ComposerMetaLine(
              session: session,
              activeModelRoute: activeModelRoute,
              gitStatus: gitStatus,
              providerChoices: providerChoices,
              modelChoices: modelChoices,
              providerLoading: providerLoading,
              modelLoading: modelLoading,
              providerError: providerError,
              modelError: modelError,
              showProviderAndModel: showProviderAndModel,
              status: status,
              onSelectProvider: onSelectProvider,
              onSelectModel: onSelectModel,
              onCheckoutBranch: onCheckoutBranch,
              isNewChat: isNewChat,
            ),
          ],
        ],
      ),
    );
  }
}

bool _composerRouteIsVllm(ChatModelRoute route) {
  final provider = route.providerId.trim().toLowerCase();
  final label = route.providerLabel.trim().toLowerCase();
  return provider == 'vllm' || label == 'vllm' || label.contains('vllm');
}

class _ComposerFileChangeStatusPopup extends StatelessWidget {
  const _ComposerFileChangeStatusPopup({
    required this.summary,
    required this.compact,
  });

  final TurnToolSummary? summary;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final turnSummary = summary;
    final changedFiles = turnSummary?.changedFiles.length ?? 0;
    final added = turnSummary?.totalAdded ?? 0;
    final removed = turnSummary?.totalRemoved ?? 0;
    final hasChanges =
        turnSummary != null && (changedFiles > 0 || added > 0 || removed > 0);
    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 220),
      switchInCurve: Curves.easeOutCubic,
      switchOutCurve: Curves.easeInCubic,
      transitionBuilder: (child, animation) {
        final offset = Tween<Offset>(
          begin: const Offset(0, 0.14),
          end: Offset.zero,
        ).animate(animation);
        return FadeTransition(
          opacity: animation,
          child: SizeTransition(
            sizeFactor: animation,
            axisAlignment: -1,
            child: SlideTransition(position: offset, child: child),
          ),
        );
      },
      child: hasChanges
          ? _ComposerFileChangeStatusCard(
              key: const ValueKey('composer-file-change-status'),
              changedFiles: changedFiles,
              added: added,
              removed: removed,
              compact: compact,
            )
          : const SizedBox.shrink(
              key: ValueKey('composer-file-change-status-empty'),
            ),
    );
  }
}

class _ComposerFileChangeStatusCard extends StatelessWidget {
  const _ComposerFileChangeStatusCard({
    super.key,
    required this.changedFiles,
    required this.added,
    required this.removed,
    required this.compact,
  });

  final int changedFiles;
  final int added;
  final int removed;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final fileLabel = changedFiles == 1 ? 'file changed' : 'files changed';
    final content = compact
        ? Wrap(
            spacing: 8,
            runSpacing: 4,
            crossAxisAlignment: WrapCrossAlignment.center,
            alignment: WrapAlignment.center,
            children: _compactStatusChildren(context, fileLabel),
          )
        : Row(
            mainAxisAlignment: MainAxisAlignment.center,
            mainAxisSize: MainAxisSize.min,
            children: _expandedStatusChildren(context, fileLabel),
          );
    return Center(
      child: ConstrainedBox(
        constraints: BoxConstraints(maxWidth: compact ? 300 : 360),
        child: Padding(
          padding: EdgeInsets.only(bottom: compact ? 6 : 8),
          child: content,
        ),
      ),
    );
  }

  List<Widget> _expandedStatusChildren(BuildContext context, String fileLabel) {
    return [
      _changeIcon(context),
      const SizedBox(width: 6),
      _fileCountLabel(context, fileLabel),
      const SizedBox(width: 10),
      _AnimatedLineTotal(
        value: math.max(0, added),
        prefix: '+',
        color: _fileChangePopupForeground(context),
        label: 'added',
      ),
      const SizedBox(width: 8),
      _AnimatedLineTotal(
        value: math.max(0, removed),
        prefix: '-',
        color: _fileChangePopupForeground(context),
        label: 'removed',
      ),
    ];
  }

  List<Widget> _compactStatusChildren(BuildContext context, String fileLabel) {
    return [
      _changeIcon(context),
      _fileCountLabel(context, fileLabel),
      _AnimatedLineTotal(
        value: math.max(0, added),
        prefix: '+',
        color: _fileChangePopupForeground(context),
        label: 'added',
      ),
      _AnimatedLineTotal(
        value: math.max(0, removed),
        prefix: '-',
        color: _fileChangePopupForeground(context),
        label: 'removed',
      ),
    ];
  }

  Widget _changeIcon(BuildContext context) {
    return Icon(
      Icons.difference_outlined,
      color: _fileChangePopupForeground(context),
      size: 15,
    );
  }

  Widget _fileCountLabel(BuildContext context, String fileLabel) {
    return Text(
      changedFiles > 0 ? '$changedFiles $fileLabel' : 'Current turn',
      style: TextStyle(
        color: _fileChangePopupForeground(context),
        fontSize: compact ? 11 : 12,
        fontWeight: tcAppStrongFontWeight,
      ),
    );
  }
}

class _AnimatedLineTotal extends StatelessWidget {
  const _AnimatedLineTotal({
    required this.value,
    required this.prefix,
    required this.color,
    required this.label,
  });

  final int value;
  final String prefix;
  final Color color;
  final String label;

  @override
  Widget build(BuildContext context) {
    final labelColor = _fileChangePopupMuted(context);
    return TweenAnimationBuilder<double>(
      tween: Tween<double>(begin: 0, end: value.toDouble()),
      duration: const Duration(milliseconds: 420),
      curve: Curves.easeOutCubic,
      builder: (context, animatedValue, _) {
        final displayed = animatedValue.round();
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              '$prefix$displayed',
              style: TextStyle(
                color: color,
                fontSize: 12,
                fontWeight: tcAppStrongFontWeight,
                fontFeatures: const [ui.FontFeature.tabularFigures()],
              ),
            ),
            const SizedBox(width: 3),
            Text(
              label,
              style: TextStyle(
                color: labelColor,
                fontSize: 10,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        );
      },
    );
  }
}

Color _fileChangePopupForeground(BuildContext context) {
  return context.tcPalette.darkPanels ? Colors.white : Colors.black;
}

Color _fileChangePopupMuted(BuildContext context) {
  return _fileChangePopupForeground(context).withValues(alpha: 0.62);
}
