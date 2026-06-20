// Extracted from composer.dart to keep composer UI maintainable.
part of '../../main.dart';

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.busy,
    required this.session,
    required this.gitStatus,
    required this.permissionMode,
    required this.contextWindow,
    required this.status,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.todos,
    required this.attachments,
    required this.queuedInputs,
    required this.dropActive,
    required this.mobileLayout,
    required this.uiMode,
    this.padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
    required this.onSelectUIMode,
    required this.onInsertQuickPrompt,
    required this.onPickAttachments,
    required this.onFilesDropped,
    required this.onRemoveAttachment,
    required this.onRemoveQueuedInput,
    required this.onDropActiveChanged,
    required this.onSelectPermissionMode,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool busy;
  final RuntimeSession? session;
  final RuntimeGitStatus? gitStatus;
  final String permissionMode;
  final RuntimeContext? contextWindow;
  final String status;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final List<TodoListItem> todos;
  final List<ChatAttachment> attachments;
  final List<QueuedChatInput> queuedInputs;
  final bool dropActive;
  final bool mobileLayout;
  final TasteCodeUIMode uiMode;
  final EdgeInsetsGeometry padding;
  final ValueChanged<TasteCodeUIMode> onSelectUIMode;
  final ValueChanged<String> onInsertQuickPrompt;
  final VoidCallback onPickAttachments;
  final ValueChanged<List<XFile>> onFilesDropped;
  final ValueChanged<ChatAttachment> onRemoveAttachment;
  final ValueChanged<QueuedChatInput> onRemoveQueuedInput;
  final ValueChanged<bool> onDropActiveChanged;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final composerBorder = dropActive ? _yellow : _line;
    if (mobileLayout) {
      return _buildMobileComposer(context, composerBorder);
    }
    final composer = Container(
      color: _conversationBackground,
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
              DecoratedBox(
                decoration: BoxDecoration(
                  color: _surface,
                  borderRadius: BorderRadius.circular(18),
                  border: Border.all(
                    color: composerBorder,
                    width: dropActive ? 1.6 : 1,
                  ),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x66000000),
                      blurRadius: 22,
                      offset: Offset(0, 10),
                    ),
                  ],
                ),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(18, 14, 16, 12),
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
                        onSubmit: onSubmit,
                      ),
                      const SizedBox(height: 10),
                      _ComposerQuickActions(
                        onInsertQuickPrompt: onInsertQuickPrompt,
                      ),
                      const SizedBox(height: 8),
                      _ComposerFooter(
                        busy: busy,
                        attachments: attachments,
                        permissionMode: permissionMode,
                        uiMode: uiMode,
                        contextWindow: contextWindow,
                        onPickAttachments: onPickAttachments,
                        onSelectPermissionMode: onSelectPermissionMode,
                        onSelectUIMode: onSelectUIMode,
                        onStopTurn: onStopTurn,
                        onSubmit: onSubmit,
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 5),
              _ComposerMetaLine(
                session: session,
                gitStatus: gitStatus,
                providerChoices: providerChoices,
                modelChoices: modelChoices,
                providerLoading: providerLoading,
                modelLoading: modelLoading,
                providerError: providerError,
                modelError: modelError,
                status: status,
                onSelectProvider: onSelectProvider,
                onSelectModel: onSelectModel,
                onCheckoutBranch: onCheckoutBranch,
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

  Widget _buildMobileComposer(BuildContext context, Color composerBorder) {
    final bottomInset = MediaQuery.viewInsetsOf(context).bottom;
    final hasContextProgress = (contextWindow?.max ?? 0) > 0;
    return Container(
      color: _conversationBackground,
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
          if (todos.isNotEmpty && bottomInset == 0) ...[
            _TodoPopup(todos: todos),
            const SizedBox(height: 6),
          ],
          DecoratedBox(
            decoration: BoxDecoration(
              color: _surface,
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: composerBorder),
              boxShadow: const [
                BoxShadow(
                  color: Color(0x66000000),
                  blurRadius: 18,
                  offset: Offset(0, 8),
                ),
              ],
            ),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(10, 10, 10, 10),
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
                      _MobileComposerIconButton(
                        tooltip: busy
                            ? 'Attach to next queued message'
                            : 'Attach image or file',
                        icon: Icons.add,
                        selected: attachments.isNotEmpty,
                        onTap: onPickAttachments,
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: DecoratedBox(
                          decoration: BoxDecoration(
                            color: const Color(0x1a0b0e14),
                            borderRadius: BorderRadius.circular(16),
                            border: Border.all(color: const Color(0x223b4352)),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 12,
                              vertical: 2,
                            ),
                            child: _ComposerTextInput(
                              controller: controller,
                              focusNode: focusNode,
                              mobileLayout: true,
                              uiMode: uiMode,
                              onSubmit: onSubmit,
                            ),
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      if (busy)
                        _MobileComposerIconButton(
                          tooltip: 'Stop current turn',
                          icon: Icons.stop_rounded,
                          selected: true,
                          selectedColor: _red,
                          selectedBackground: const Color(0x22ff6b8a),
                          onTap: onStopTurn,
                        )
                      else if (hasContextProgress)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 6),
                          child: _ComposerContextProgress(
                            contextWindow: contextWindow,
                          ),
                        ),
                      const SizedBox(width: 6),
                      _MobileComposerSendButton(
                        busy: busy,
                        onSubmit: onSubmit,
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      Expanded(
                        child: _MobileQuickActionScroller(
                          onInsertQuickPrompt: onInsertQuickPrompt,
                        ),
                      ),
                      const SizedBox(width: 8),
                      _WorkflowModeMenu(
                        value: uiMode,
                        onSelected: onSelectUIMode,
                        compact: true,
                      ),
                      const SizedBox(width: 8),
                      _PermissionModeMenu(
                        value: permissionMode,
                        onSelected: onSelectPermissionMode,
                        compact: true,
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          if (bottomInset == 0) ...[
            const SizedBox(height: 4),
            _ComposerMetaLine(
              session: session,
              gitStatus: gitStatus,
              providerChoices: providerChoices,
              modelChoices: modelChoices,
              providerLoading: providerLoading,
              modelLoading: modelLoading,
              providerError: providerError,
              modelError: modelError,
              status: status,
              onSelectProvider: onSelectProvider,
              onSelectModel: onSelectModel,
              onCheckoutBranch: onCheckoutBranch,
            ),
          ],
        ],
      ),
    );
  }
}
