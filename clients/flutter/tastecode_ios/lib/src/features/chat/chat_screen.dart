part of '../../../main.dart';

extension _TasteCodeIosChatScreen on _TasteCodeIosHomeState {
  Widget _buildChatsPage() {
    return ColoredBox(
      color: _conversationBackground,
      child: Column(
        children: [
          _buildTopBar(),
          if (_errorText.trim().isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 4, 24, 10),
              child: _IosStatusBanner(
                text: _errorText,
                error: true,
                actionLabel: _refreshing ? 'Checking' : 'Reconnect',
                onAction: _refreshing ? null : _refreshRuntime,
              ),
            ),
          Expanded(child: _buildConversationArea()),
          _buildComposer(),
        ],
      ),
    );
  }

  Widget _buildTopBar() {
    return Padding(
      padding: const EdgeInsets.fromLTRB(18, 8, 18, 14),
      child: SizedBox(
        height: 48,
        child: Row(
          children: [
            _TopBarCircleButton(
              key: const ValueKey('ios-menu-button'),
              tooltip: 'Open projects',
              icon: Icons.menu_rounded,
              onPressed: () => _openMobileLeftSidebar(),
            ),
            const SizedBox(width: 12),
            InkWell(
              borderRadius: BorderRadius.circular(18),
              onTap: () => _openMobileRightPanel(
                mode: _IosMobileRightPanelMode.runtime,
              ),
              child: const Padding(
                padding: EdgeInsets.symmetric(horizontal: 2, vertical: 7),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      'Gemini Flash',
                      style: TextStyle(
                        color: _text,
                        fontSize: 18,
                        fontWeight: FontWeight.w500,
                        letterSpacing: -0.2,
                      ),
                    ),
                    SizedBox(width: 4),
                    Icon(
                      Icons.keyboard_arrow_down_rounded,
                      color: _muted,
                      size: 22,
                    ),
                  ],
                ),
              ),
            ),
            const Spacer(),
            Container(
              height: 40,
              padding: const EdgeInsets.symmetric(horizontal: 11),
              decoration: BoxDecoration(
                color: _surface,
                borderRadius: BorderRadius.circular(999),
                border: Border.all(color: _line),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  IconButton(
                    key: const ValueKey('ios-right-panel-button'),
                    tooltip: 'Compose',
                    onPressed: _startNewMobileChat,
                    visualDensity: VisualDensity.compact,
                    padding: EdgeInsets.zero,
                    constraints: const BoxConstraints.tightFor(
                      width: 30,
                      height: 36,
                    ),
                    icon: const Icon(
                      Icons.edit_square,
                      color: _muted,
                      size: 20,
                    ),
                  ),
                  IconButton(
                    tooltip: 'More',
                    onPressed: () => _openMobileRightPanel(
                      mode: _IosMobileRightPanelMode.review,
                    ),
                    visualDensity: VisualDensity.compact,
                    padding: EdgeInsets.zero,
                    constraints: const BoxConstraints.tightFor(
                      width: 30,
                      height: 36,
                    ),
                    icon: const Icon(
                      Icons.more_horiz_rounded,
                      color: _muted,
                      size: 22,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildConversationArea() {
    if (_messages.isEmpty) {
      return ListView(
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        padding: const EdgeInsets.fromLTRB(28, 70, 28, 24),
        children: [
          const Text(
            'Hi Cuong',
            style: TextStyle(
              color: _text,
              fontSize: 24,
              fontWeight: FontWeight.w500,
            ),
          ),
          const SizedBox(height: 8),
          const FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text(
              'Where should we start?',
              maxLines: 1,
              style: TextStyle(
                color: _text,
                fontSize: 34,
                height: 1.08,
                fontWeight: FontWeight.w500,
              ),
            ),
          ),
          const SizedBox(height: 32),
          _IosPromptChip(
            icon: Icons.rate_review_outlined,
            label: 'Review changes',
            onPressed: () {
              _setComposerPrompt('Review the latest project changes');
              _openMobileRightPanel(mode: _IosMobileRightPanelMode.review);
            },
          ),
          const SizedBox(height: 12),
          _IosPromptChip(
            icon: Icons.check_circle_outline,
            label: 'Run tests',
            onPressed: () => _setComposerPrompt('Run the relevant tests'),
          ),
          const SizedBox(height: 12),
          _IosPromptChip(
            icon: Icons.auto_awesome_outlined,
            label: 'Start coding',
            onPressed: () => _setComposerPrompt('Start implementing the task'),
          ),
          const SizedBox(height: 12),
          _IosPromptChip(
            icon: Icons.dashboard_customize_outlined,
            label: 'Open panel',
            onPressed: () => _openMobileRightPanel(),
          ),
        ],
      );
    }
    return ListView.builder(
      controller: _chatScrollController,
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.fromLTRB(20, 14, 20, 24),
      itemCount: _messages.length,
      itemBuilder: (context, index) {
        final message = _messages[index];
        return _ConversationEntrance(
          key: ValueKey(
            '${message.role.name}-${message.startedAt.microsecondsSinceEpoch}-$index',
          ),
          child: _MessageView(
            message: message,
            onAnswerAsk: _answerAsk,
            onStopTurn: _stopActiveTurn,
            workspacePath: _activeWorkspace?.path ?? _session?.cwd ?? '',
            runtimeBaseUrl: _api.baseUrl,
            onShowArtifactInReview: _copyChatTarget,
            onOpenBrowserTarget: _copyChatTarget,
            onOpenArtifact: _copyChatArtifactPath,
            isLatestAssistant: message.role == MessageRole.assistant &&
                index == _messages.length - 1,
          ),
        );
      },
    );
  }

  Widget _buildComposer() {
    return SafeArea(
      top: false,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 10, 16, 14),
        child: Container(
          constraints: const BoxConstraints(minHeight: 58),
          padding: const EdgeInsets.fromLTRB(8, 7, 8, 7),
          decoration: BoxDecoration(
            color: const Color(0xfffbfbfb),
            borderRadius: BorderRadius.circular(999),
            boxShadow: const [
              BoxShadow(
                color: Color(0x16000000),
                blurRadius: 22,
                offset: Offset(0, 8),
              ),
            ],
          ),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              _ComposerIconButton(
                tooltip: 'Add',
                icon: Icons.add_rounded,
                onPressed: () =>
                    _setComposerPrompt('${_composerController.text} '),
              ),
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.only(bottom: 10),
                  child: TextField(
                    key: const ValueKey('ios-chat-composer'),
                    controller: _composerController,
                    minLines: 1,
                    maxLines: 4,
                    textInputAction: TextInputAction.newline,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 16,
                      height: 1.25,
                      fontWeight: FontWeight.w400,
                    ),
                    decoration: const InputDecoration(
                      hintText: 'Ask Gemini',
                      hintStyle: TextStyle(
                        color: _muted,
                        fontSize: 16,
                        fontWeight: FontWeight.w400,
                      ),
                      filled: false,
                      border: InputBorder.none,
                      enabledBorder: InputBorder.none,
                      focusedBorder: InputBorder.none,
                      isDense: true,
                      contentPadding: EdgeInsets.zero,
                    ),
                  ),
                ),
              ),
              _ComposerIconButton(
                tooltip: 'Microphone',
                icon: Icons.mic_none_rounded,
                onPressed: () => _openMobileRightPanel(
                  mode: _IosMobileRightPanelMode.runtime,
                ),
              ),
              IconButton(
                key: const ValueKey('ios-send-button'),
                tooltip: _sending ? 'Sending' : 'Voice / send',
                style: IconButton.styleFrom(
                  backgroundColor: _softBlue,
                  foregroundColor: _text,
                  fixedSize: const Size(44, 44),
                  shape: const CircleBorder(),
                ),
                onPressed: _sending ? null : _sendPrompt,
                icon: _sending
                    ? const SizedBox(
                        width: _iosSmallIconSize,
                        height: _iosSmallIconSize,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(
                        Icons.graphic_eq_rounded,
                        size: 24,
                        color: _text,
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TopBarCircleButton extends StatelessWidget {
  const _TopBarCircleButton({
    super.key,
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: tooltip,
      onPressed: onPressed,
      icon: Icon(icon, color: _muted, size: _iosNavIconSize),
      style: IconButton.styleFrom(
        backgroundColor: _surface,
        foregroundColor: _muted,
        fixedSize: const Size(40, 40),
        shape: const CircleBorder(side: BorderSide(color: _line)),
        padding: EdgeInsets.zero,
      ),
    );
  }
}

class _IosPromptChip extends StatelessWidget {
  const _IosPromptChip({
    required this.icon,
    required this.label,
    required this.onPressed,
  });

  final IconData icon;
  final String label;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          borderRadius: BorderRadius.circular(12),
          onTap: onPressed,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 0, vertical: 10),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(icon, size: _iosActionIconSize, color: _yellow),
                const SizedBox(width: 10),
                Text(
                  label,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 15,
                    fontWeight: FontWeight.w500,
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

class _ComposerIconButton extends StatelessWidget {
  const _ComposerIconButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return IconButton(
      tooltip: tooltip,
      onPressed: onPressed,
      icon: Icon(icon, color: _text, size: _iosComposerIconSize),
      style: IconButton.styleFrom(
        fixedSize: const Size(38, 38),
        foregroundColor: _text,
      ),
    );
  }
}
