// Extracted from composer.dart to keep composer UI maintainable.
part of '../../main.dart';

class _ComposerTextInput extends StatelessWidget {
  const _ComposerTextInput({
    required this.controller,
    required this.focusNode,
    required this.mobileLayout,
    required this.uiMode,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool mobileLayout;
  final TasteCodeUIMode uiMode;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final AutoByTasteMode = uiMode == TasteCodeUIMode.AutoByTaste;
    final inputStyle = DefaultTextStyle.of(context).style.copyWith(
          color: _text,
          fontSize: mobileLayout ? 15 : null,
          fontWeight: _appFontWeight,
        );
    return Shortcuts(
      shortcuts: const <ShortcutActivator, Intent>{
        SingleActivator(LogicalKeyboardKey.enter, meta: true): ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, control: true):
            ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, shift: true):
            ActivateIntent(),
      },
      child: Actions(
        actions: <Type, Action<Intent>>{
          ActivateIntent: CallbackAction<Intent>(
            onInvoke: (_) {
              onSubmit();
              return null;
            },
          ),
        },
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (AutoByTasteMode) ...[
              Padding(
                padding: EdgeInsets.only(top: mobileLayout ? 9 : 0),
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 3,
                  ),
                  decoration: BoxDecoration(
                    color: const Color(0x22f0d35a),
                    borderRadius: BorderRadius.circular(999),
                    border: Border.all(
                      color: _yellow.withValues(alpha: 0.45),
                    ),
                  ),
                  child: const Text(
                    'AutoByTaste:',
                    style: TextStyle(
                      color: _yellow,
                      fontSize: 12,
                      fontWeight: _appStrongFontWeight,
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 8),
            ],
            Expanded(
              child: TextField(
                controller: controller,
                focusNode: focusNode,
                minLines: mobileLayout ? 1 : 2,
                maxLines: mobileLayout ? 5 : 8,
                keyboardType: TextInputType.multiline,
                textInputAction: mobileLayout
                    ? TextInputAction.send
                    : TextInputAction.newline,
                style: inputStyle,
                decoration: InputDecoration(
                  hintText: AutoByTasteMode
                      ? 'Describe what AutoByTaste should help with'
                      : mobileLayout
                          ? 'Ask TasteCode'
                          : 'Ask for follow-up changes or drop files',
                  hintStyle: const TextStyle(color: _muted),
                  border: InputBorder.none,
                  isDense: true,
                  contentPadding: EdgeInsets.symmetric(
                    vertical: mobileLayout ? 10 : 2,
                  ),
                ),
                onSubmitted: (_) => onSubmit(),
                onChanged: (value) {
                  if (!mobileLayout || !value.endsWith('\n')) {
                    return;
                  }
                  final next = value.replaceFirst(RegExp(r'\n+$'), '');
                  controller.value = TextEditingValue(
                    text: next,
                    selection: TextSelection.collapsed(offset: next.length),
                  );
                  onSubmit();
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MobileQuickActionScroller extends StatelessWidget {
  const _MobileQuickActionScroller({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = [
      ('Plan', 'Make a short implementation plan for the current task.'),
      ('Review', 'Review current changes and list risks before commit.'),
      ('Test', 'Run the most relevant tests for the current change.'),
    ];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final action in actions) ...[
            InkWell(
              borderRadius: BorderRadius.circular(999),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
                decoration: BoxDecoration(
                  color: const Color(0x14000000),
                  borderRadius: BorderRadius.circular(999),
                  border: Border.all(color: const Color(0x223b4352)),
                ),
                child: Text(
                  action.$1,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 11,
                    fontWeight: _appFontWeight,
                  ),
                ),
              ),
            ),
            const SizedBox(width: 6),
          ],
        ],
      ),
    );
  }
}

class _MobileComposerIconButton extends StatelessWidget {
  const _MobileComposerIconButton({
    required this.tooltip,
    required this.icon,
    required this.onTap,
    this.selected = false,
    this.selectedColor = _yellow,
    this.selectedBackground = const Color(0x22f0d35a),
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onTap;
  final bool selected;
  final Color selectedColor;
  final Color selectedBackground;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onTap,
        child: Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: selected ? selectedBackground : const Color(0x10ffffff),
            shape: BoxShape.circle,
            border: Border.all(
              color: selected ? selectedColor.withValues(alpha: 0.45) : _line,
            ),
          ),
          child: Icon(
            icon,
            color: selected ? selectedColor : _muted,
            size: 20,
          ),
        ),
      ),
    );
  }
}

class _MobileComposerSendButton extends StatelessWidget {
  const _MobileComposerSendButton({
    required this.busy,
    required this.onSubmit,
  });

  final bool busy;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: onSubmit,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 44,
          height: 44,
          decoration: BoxDecoration(
            color: busy ? _blue : _yellow,
            shape: BoxShape.circle,
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 21,
            color: const Color(0xff171c28),
          ),
        ),
      ),
    );
  }
}
