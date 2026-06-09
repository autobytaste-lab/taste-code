// Extracted from taste_code_home.dart to keep home state focused on state flow.
part of '../tastecode_ui.dart';

class _TasteCodeNewChatLanding extends StatelessWidget {
  const _TasteCodeNewChatLanding({
    required this.projectName,
    required this.composer,
    required this.onInsertPrompt,
  });

  final String projectName;
  final Widget composer;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: palette.darkPanels
              ? [palette.appBackground, palette.conversationBackground]
              : const [Color(0xffffffff), Color(0xffffffff)],
        ),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final mobileLayout = isMobileLayout(context);
          final minHeight =
              constraints.maxHeight > 56 ? constraints.maxHeight - 56 : 0.0;
          return SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(
              mobileLayout ? 14 : 24,
              mobileLayout ? 18 : 28,
              mobileLayout ? 14 : 24,
              math.max(MediaQuery.paddingOf(context).bottom,
                      mobileLayout ? 14 : 28) +
                  8,
            ),
            child: ConstrainedBox(
              constraints: BoxConstraints(minHeight: minHeight),
              child: Center(
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 850),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      _NewChatWelcomeBanner(projectName: projectName),
                      const SizedBox(height: 24),
                      composer,
                      const SizedBox(height: 18),
                      _NewChatGuide(onInsertPrompt: onInsertPrompt),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

@visibleForTesting
class ActiveTurnRevisionBuilder extends StatelessWidget {
  const ActiveTurnRevisionBuilder({
    super.key,
    required this.revision,
    required this.childBuilder,
  });

  final ValueListenable<int> revision;
  final WidgetBuilder childBuilder;

  @override
  Widget build(BuildContext context) {
    return ValueListenableBuilder<int>(
      valueListenable: revision,
      builder: (context, _, __) => childBuilder(context),
    );
  }
}

class _TasteCodeConversationSurface extends StatelessWidget {
  const _TasteCodeConversationSurface({
    required this.hydrationError,
    required this.hydrating,
    required this.messages,
    required this.revision,
    required this.activeTurnRevision,
    required this.scrollController,
    required this.showScrollToBottomButton,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onAnswerAsk,
    required this.onStopTurn,
    required this.onScrollToBottom,
    required this.onRightPanelCommand,
    required this.onOpenArtifact,
    required this.turnChangeControlsForMessage,
    this.performanceProbe,
    this.deferLatestAssistantRichContent = false,
  });

  final String? hydrationError;
  final bool hydrating;
  final List<ChatMessage> messages;
  final ValueListenable<int> revision;
  final ValueListenable<int> activeTurnRevision;
  final ScrollController scrollController;
  final bool showScrollToBottomButton;
  final String workspacePath;
  final String runtimeBaseUrl;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;
  final VoidCallback onStopTurn;
  final VoidCallback onScrollToBottom;
  final ValueChanged<RightPanelCommand> onRightPanelCommand;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final TurnChangeSummaryControls? Function(ChatMessage message)
      turnChangeControlsForMessage;
  final ChatPerformanceProbe? performanceProbe;
  final bool deferLatestAssistantRichContent;

  @override
  Widget build(BuildContext context) {
    performanceProbe?.recordConversationSurfaceBuild(
      messageCount: messages.length,
    );
    final error = hydrationError;
    if (error != null) {
      return _TasteCodeConversationStatus(
        title: 'Couldn’t load conversation details.',
        detail: error,
      );
    }
    if (hydrating && messages.isEmpty) {
      return const _TasteCodeConversationStatus(
        title: 'Loading conversation details…',
      );
    }
    if (messages.isEmpty) {
      return const _TasteCodeConversationStatus(
        title: 'Start a TasteCode turn or run a slash command.',
      );
    }
    final palette = context.tcPalette;
    return Container(
      color: palette.conversationBackground,
      child: Stack(
        children: [
          ValueListenableBuilder<int>(
            valueListenable: revision,
            builder: (context, _, __) {
              return Column(
                children: [
                  Expanded(
                    child: ListView.builder(
                      controller: scrollController,
                      padding: EdgeInsets.fromLTRB(
                        isMobileLayout(context) ? 14 : 24,
                        isMobileLayout(context) ? 16 : 26,
                        isMobileLayout(context) ? 14 : 24,
                        isMobileLayout(context) ? 76 : 88,
                      ),
                      itemCount: messages.length,
                      itemBuilder: (context, index) {
                        final message = messages[index];
                        final isLatestAssistant =
                            message.role == MessageRole.assistant &&
                                index == messages.length - 1;
                        Widget buildRow() {
                          return _ConversationEntrance(
                            key: ValueKey(
                              '${message.role.name}-${message.startedAt.microsecondsSinceEpoch}-$index',
                            ),
                            child: Center(
                              child: ConstrainedBox(
                                constraints:
                                    const BoxConstraints(maxWidth: 850),
                                child: Column(
                                  crossAxisAlignment: CrossAxisAlignment.start,
                                  children: [
                                    _MessageView(
                                      message: message,
                                      messageIndex: index,
                                      performanceProbe: performanceProbe,
                                      onAnswerAsk: onAnswerAsk,
                                      onStopTurn: onStopTurn,
                                      workspacePath: workspacePath,
                                      runtimeBaseUrl: runtimeBaseUrl,
                                      onShowArtifactInReview: (path) =>
                                          onRightPanelCommand(
                                        RightPanelCommand.openArtifact(
                                            path: path),
                                      ),
                                      onOpenBrowserTarget: (target) =>
                                          onRightPanelCommand(
                                        isHttpUrl(target)
                                            ? RightPanelCommand.openUrl(
                                                url: target)
                                            : RightPanelCommand.openArtifact(
                                                path: target,
                                                preferredSurface: 'browser',
                                              ),
                                      ),
                                      onOpenArtifact: onOpenArtifact,
                                      turnChangeControls:
                                          turnChangeControlsForMessage(message),
                                      isLatestAssistant: isLatestAssistant,
                                      deferLatestAssistantRichContent:
                                          deferLatestAssistantRichContent &&
                                              isLatestAssistant &&
                                              !message.turnDone,
                                    ),
                                  ],
                                ),
                              ),
                            ),
                          );
                        }

                        if (isLatestAssistant && !message.turnDone) {
                          return ActiveTurnRevisionBuilder(
                            revision: activeTurnRevision,
                            childBuilder: (_) => buildRow(),
                          );
                        }
                        return RepaintBoundary(child: buildRow());
                      },
                    ),
                  ),
                ],
              );
            },
          ),
          Positioned(
            left: 0,
            right: 0,
            bottom: isMobileLayout(context) ? 14 : 18,
            child: IgnorePointer(
              ignoring: !showScrollToBottomButton,
              child: AnimatedOpacity(
                opacity: showScrollToBottomButton ? 1 : 0,
                duration: const Duration(milliseconds: 140),
                curve: Curves.easeOutCubic,
                child: Center(
                  child: _ScrollToBottomButton(onPressed: onScrollToBottom),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ScrollToBottomButton extends StatelessWidget {
  const _ScrollToBottomButton({required this.onPressed});

  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Tooltip(
      message: 'Jump to latest message',
      child: Material(
        color: palette.elevatedPanel,
        elevation: palette.darkPanels ? 0 : 8,
        shadowColor: palette.shadow,
        borderRadius: BorderRadius.circular(999),
        child: InkWell(
          borderRadius: BorderRadius.circular(999),
          onTap: onPressed,
          child: Container(
            height: 34,
            padding: const EdgeInsets.symmetric(horizontal: 12),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(999),
              border: Border.all(color: palette.line),
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.keyboard_arrow_down,
                    size: 18, color: palette.neutralActive),
                const SizedBox(width: 4),
                Text(
                  'Latest',
                  style: TextStyle(
                    color: palette.neutralActive,
                    fontSize: 12,
                    fontWeight: tcAppStrongFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _TasteCodeConversationStatus extends StatelessWidget {
  const _TasteCodeConversationStatus({
    required this.title,
    this.detail = '',
  });

  final String title;
  final String detail;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      color: palette.conversationBackground,
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                title,
                style: TextStyle(
                  color: detail.trim().isEmpty ? palette.muted : palette.text,
                ),
                textAlign: TextAlign.center,
              ),
              if (detail.trim().isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(
                  detail,
                  style: TextStyle(color: palette.muted, fontSize: 12),
                  textAlign: TextAlign.center,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
