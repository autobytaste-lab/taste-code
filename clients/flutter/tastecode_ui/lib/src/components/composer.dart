// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../tastecode_ui.dart';

const _tcNeoLightShadow = Color(0xc8ffffff);
const _tcNeoDarkShadow = Color(0x1f8aa8c2);
const _tcLightComposerBackdrop = Color(0x00ffffff);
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
    this.onRemoveActiveSkill,
    required this.onDropActiveChanged,
    required this.onSelectPermissionMode,
    required this.onSelectTurnEconomyMode,
    required this.onSelectChatThinkingMode,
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
  final ValueChanged<ActiveSkillRef>? onRemoveActiveSkill;
  final ValueChanged<bool> onDropActiveChanged;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<String> onSelectTurnEconomyMode;
  final ValueChanged<ChatThinkingMode> onSelectChatThinkingMode;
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
    final composer = Container(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: palette.darkPanels
              ? [const Color(0x00000000), const Color(0xee000000)]
              : const [Color(0x00ffffff), _tcLightComposerBackdrop],
        ),
      ),
      padding: padding,
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 980),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (queuedInputs.isNotEmpty) ...[
                _QueuedInputPopup(
                  queuedInputs: queuedInputs,
                  onRemove: onRemoveQueuedInput,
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
                      color: (palette.darkPanels ? Colors.black : Colors.white)
                          .withValues(alpha: palette.darkPanels ? 0.82 : 0.94),
                      borderRadius: BorderRadius.circular(24),
                      border: Border.all(
                        color: dropActive
                            ? palette.selectedBorder
                            : palette.line.withValues(
                                alpha: palette.darkPanels ? 0.72 : 0.78,
                              ),
                        width: dropActive ? 1.5 : 1,
                      ),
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
              : const [Color(0x00ffffff), _tcLightComposerBackdrop],
        ),
      ),
      padding: padding,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (queuedInputs.isNotEmpty) ...[
            _QueuedInputPopup(
              queuedInputs: queuedInputs,
              onRemove: onRemoveQueuedInput,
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
                  border: Border.all(
                    color: dropActive
                        ? palette.selectedBorder
                        : palette.line.withValues(
                            alpha: palette.darkPanels ? 0.72 : 0.78,
                          ),
                    width: dropActive ? 1.5 : 1,
                  ),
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
                      Row(
                        mainAxisAlignment: MainAxisAlignment.start,
                        children: [
                          _WorkflowModeMenu(
                            value: uiMode,
                            onSelected: onSelectUIMode,
                            compact: true,
                          ),
                          const SizedBox(width: 6),
                          _PermissionModeMenu(
                            value: permissionMode,
                            onSelected: onSelectPermissionMode,
                            compact: true,
                          ),
                          const SizedBox(width: 6),
                          _TurnEconomyModeMenu(
                            value: turnEconomyMode,
                            onSelected: onSelectTurnEconomyMode,
                            compact: true,
                          ),
                          const SizedBox(width: 6),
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
                          ),
                          const SizedBox(width: 6),
                          _MobileComposerIconButton(
                            tooltip: voiceTranscribing
                                ? 'Processing voice audio'
                                : voiceRecording
                                    ? 'Stop recording and send to chat'
                                    : 'Record voice and send to chat',
                            icon: voiceTranscribing
                                ? Icons.graphic_eq
                                : voiceRecording
                                    ? Icons.stop_circle_outlined
                                    : Icons.mic_none_outlined,
                            selected: voiceRecording || voiceTranscribing,
                            selectedColor: palette.text,
                            selectedBackground: const Color(0xffe7ebf0),
                            onTap: voiceTranscribing ? null : onPickVoiceAudio,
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
    final palette = context.tcPalette;
    final background = palette.darkPanels
        ? Color.alphaBlend(
            palette.blue.withValues(alpha: 0.08),
            palette.surface.withValues(alpha: 0.92),
          )
        : Colors.white.withValues(alpha: 0.92);
    final fileLabel = changedFiles == 1 ? 'file changed' : 'files changed';
    return Align(
      alignment: Alignment.center,
      child: ConstrainedBox(
        constraints: BoxConstraints(maxWidth: compact ? 340 : 420),
        child: Padding(
          padding: EdgeInsets.only(bottom: compact ? 6 : 8),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(18),
            child: BackdropFilter(
              filter: ui.ImageFilter.blur(sigmaX: 8, sigmaY: 8),
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: background,
                  borderRadius: BorderRadius.circular(18),
                  border: Border.all(
                    color: palette.line.withValues(
                      alpha: palette.darkPanels ? 0.72 : 0.86,
                    ),
                  ),
                  boxShadow: [
                    BoxShadow(
                      color: palette.shadow.withValues(
                        alpha: palette.darkPanels ? 0.22 : 0.72,
                      ),
                      blurRadius: 18,
                      offset: const Offset(0, 8),
                    ),
                  ],
                ),
                child: Padding(
                  padding: EdgeInsets.symmetric(
                    horizontal: compact ? 10 : 12,
                    vertical: compact ? 8 : 9,
                  ),
                  child: compact
                      ? Wrap(
                          spacing: 8,
                          runSpacing: 6,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          alignment: WrapAlignment.center,
                          children: _compactStatusChildren(context, fileLabel),
                        )
                      : Row(
                          children: _expandedStatusChildren(context, fileLabel),
                        ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _expandedStatusChildren(BuildContext context, String fileLabel) {
    return [
      _changeIcon(context),
      const SizedBox(width: 9),
      _fileCountLabel(context, fileLabel),
      const Spacer(),
      _AnimatedLineTotal(
        value: math.max(0, added),
        prefix: '+',
        color: context.tcPalette.green,
        label: 'added',
      ),
      const SizedBox(width: 7),
      _AnimatedLineTotal(
        value: math.max(0, removed),
        prefix: '-',
        color: context.tcPalette.red,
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
        color: context.tcPalette.green,
        label: 'added',
      ),
      _AnimatedLineTotal(
        value: math.max(0, removed),
        prefix: '-',
        color: context.tcPalette.red,
        label: 'removed',
      ),
    ];
  }

  Widget _changeIcon(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      width: 28,
      height: 28,
      decoration: BoxDecoration(
        color: palette.blue.withValues(alpha: palette.darkPanels ? 0.15 : 0.1),
        shape: BoxShape.circle,
        border: Border.all(color: palette.blue.withValues(alpha: 0.24)),
      ),
      child: Icon(
        Icons.difference_outlined,
        color: palette.darkPanels ? palette.blue : palette.text,
        size: 16,
      ),
    );
  }

  Widget _fileCountLabel(BuildContext context, String fileLabel) {
    return Text(
      changedFiles > 0 ? '$changedFiles $fileLabel' : 'Current turn',
      style: TextStyle(
        color: context.tcPalette.text,
        fontSize: compact ? 12 : 13,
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
    final palette = context.tcPalette;
    return TweenAnimationBuilder<double>(
      tween: Tween<double>(begin: 0, end: value.toDouble()),
      duration: const Duration(milliseconds: 420),
      curve: Curves.easeOutCubic,
      builder: (context, animatedValue, _) {
        final displayed = animatedValue.round();
        return Container(
          height: 28,
          padding: const EdgeInsets.symmetric(horizontal: 9),
          decoration: BoxDecoration(
            color: color.withValues(alpha: palette.darkPanels ? 0.13 : 0.09),
            borderRadius: BorderRadius.circular(999),
            border: Border.all(color: color.withValues(alpha: 0.24)),
          ),
          child: Row(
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
              const SizedBox(width: 4),
              Text(
                label,
                style: TextStyle(
                  color: palette.muted,
                  fontSize: 11,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}
