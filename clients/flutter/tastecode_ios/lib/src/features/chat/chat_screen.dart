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
    final workspaceName = _activeWorkspace?.name.trim() ?? '';
    final avatarLabel = workspaceName.isEmpty
        ? 'T'
        : workspaceName.characters.first.toUpperCase();
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 10, 16, 16),
      child: SizedBox(
        height: 48,
        child: Row(
          children: [
            IconButton(
              key: const ValueKey('ios-menu-button'),
              tooltip: 'Open projects',
              onPressed: () => _openMobileLeftSidebar(),
              icon: const Icon(
                Icons.menu_rounded,
                color: _text,
                size: _iosNavIconSize,
              ),
            ),
            const Expanded(
              child: Center(
                child: Text(
                  'TasteCode',
                  style: TextStyle(
                    color: _text,
                    fontSize: 20,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ),
            IconButton(
              key: const ValueKey('ios-right-panel-button'),
              tooltip: 'Right panel',
              onPressed: () =>
                  _openMobileRightPanel(mode: _IosMobileRightPanelMode.review),
              icon: const Icon(
                Icons.crop_free_rounded,
                color: _text,
                size: _iosNavIconSize,
              ),
            ),
            const SizedBox(width: 8),
            GestureDetector(
              onTap: () =>
                  _openMobileRightPanel(mode: _IosMobileRightPanelMode.runtime),
              child: Container(
                width: 34,
                height: 34,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  color: const Color(0xff151820),
                  border: Border.all(
                    color: _paired ? _yellow : const Color(0xff4b5563),
                    width: 1.5,
                  ),
                ),
                child: Text(
                  avatarLabel,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 14,
                    fontWeight: FontWeight.w700,
                  ),
                ),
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
      padding: const EdgeInsets.fromLTRB(14, 14, 14, 12),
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
      child: Container(
        margin: const EdgeInsets.fromLTRB(0, 8, 0, 0),
        padding: const EdgeInsets.fromLTRB(20, 16, 20, 12),
        color: _conversationBackground,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              key: const ValueKey('ios-chat-composer'),
              controller: _composerController,
              minLines: 1,
              maxLines: 5,
              textInputAction: TextInputAction.newline,
              style: const TextStyle(
                color: _text,
                fontSize: 18,
                height: 1.25,
              ),
              decoration: InputDecoration(
                hintText: _activeWorkspace == null
                    ? 'Ask TasteCode'
                    : 'Ask about ${_activeWorkspace!.name}',
                hintStyle: const TextStyle(color: Color(0xffa7acb5)),
                filled: false,
                border: InputBorder.none,
                enabledBorder: InputBorder.none,
                focusedBorder: InputBorder.none,
                isDense: true,
                contentPadding: EdgeInsets.zero,
              ),
            ),
            const SizedBox(height: 14),
            Row(
              children: [
                _ComposerIconButton(
                  tooltip: 'Add',
                  icon: Icons.add_rounded,
                  onPressed: () =>
                      _setComposerPrompt('${_composerController.text} '),
                ),
                const SizedBox(width: 10),
                _ComposerIconButton(
                  tooltip: 'Panel',
                  icon: Icons.tune_rounded,
                  onPressed: () => _openMobileRightPanel(),
                ),
                const Spacer(),
                _ModePill(
                  label: _sending ? 'Busy' : 'Fast',
                  icon: _sending ? Icons.hourglass_top : Icons.bolt_outlined,
                ),
                const SizedBox(width: 8),
                _ComposerIconButton(
                  tooltip: 'Runtime',
                  icon: Icons.keyboard_voice_outlined,
                  onPressed: () => _openMobileRightPanel(
                    mode: _IosMobileRightPanelMode.runtime,
                  ),
                ),
                const SizedBox(width: 8),
                IconButton(
                  key: const ValueKey('ios-send-button'),
                  tooltip: 'Send',
                  style: IconButton.styleFrom(
                    foregroundColor: _yellow,
                    fixedSize: const Size(48, 48),
                  ),
                  onPressed: _sending ? null : _sendPrompt,
                  icon: _sending
                      ? const SizedBox(
                          width: _iosSmallIconSize,
                          height: _iosSmallIconSize,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(
                          Icons.arrow_upward_rounded,
                          size: _iosNavIconSize,
                        ),
                ),
              ],
            ),
          ],
        ),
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

class _ModePill extends StatelessWidget {
  const _ModePill({required this.label, required this.icon});

  final String label;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 38,
      padding: const EdgeInsets.symmetric(horizontal: 12),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(24),
        border: Border.all(color: const Color(0xff3a3b40)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: _text, size: _iosSmallIconSize),
          const SizedBox(width: 6),
          Text(
            label,
            style: const TextStyle(
              color: _text,
              fontSize: 14,
              fontWeight: FontWeight.w500,
            ),
          ),
        ],
      ),
    );
  }
}
