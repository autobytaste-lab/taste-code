// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

class _AskPromptView extends StatefulWidget {
  const _AskPromptView({
    required this.ask,
    required this.onAnswer,
    required this.showQuickAnswers,
    required this.assistantText,
  });

  final RuntimeAsk ask;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswer;
  final bool showQuickAnswers;
  final String assistantText;

  @override
  State<_AskPromptView> createState() => _AskPromptViewState();
}

class _AskPromptViewState extends State<_AskPromptView> {
  final _controller = TextEditingController();
  final _focusNode = FocusNode(debugLabel: 'ask prompt options');
  final _selected = <String>{};
  int _highlightedOption = 0;
  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    _focusNode.addListener(_handleFocusChange);
    _requestOptionFocus();
  }

  @override
  void didUpdateWidget(covariant _AskPromptView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.ask.id != widget.ask.id ||
        oldWidget.ask.question != widget.ask.question) {
      _selected.clear();
      _highlightedOption = 0;
    }
    if (_highlightedOption >= widget.ask.options.length) {
      _highlightedOption = math.max(0, widget.ask.options.length - 1);
    }
    _requestOptionFocus();
  }

  @override
  void dispose() {
    _focusNode.removeListener(_handleFocusChange);
    _focusNode.dispose();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ask = widget.ask;
    final answered = ask.answered;
    final quickAnswers = widget.showQuickAnswers
        ? askQuickAnswerSuggestions(ask, assistantText: widget.assistantText)
        : const <String>[];
    return KeyboardListener(
      focusNode: _focusNode,
      onKeyEvent: _handleKeyEvent,
      child: Container(
        margin: const EdgeInsets.only(bottom: 6),
        padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
        decoration: BoxDecoration(
          color: Colors.transparent,
          border: Border(
              left: BorderSide(
                  color: context.tcPalette.selectedBorder, width: 2)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  answered
                      ? Icons.check_circle_outline
                      : Icons.help_outline_rounded,
                  size: 17,
                  color: answered ? tcGreen : context.tcPalette.text,
                ),
                const SizedBox(width: 9),
                Expanded(
                  child: Text(
                    answered ? 'Answered: ${ask.answer}' : ask.question,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontWeight: tcAppFontWeight,
                      height: 1.35,
                    ),
                  ),
                ),
              ],
            ),
            if (ask.error != null) ...[
              const SizedBox(height: 6),
              Text(ask.error!, style: const TextStyle(color: tcRed)),
            ],
            if (!answered) ...[
              if (quickAnswers.isNotEmpty) ...[
                const SizedBox(height: 10),
                _QuickAskAnswerRow(
                  answers: quickAnswers,
                  disabled: _submitting,
                  onAnswer: _submit,
                ),
              ],
              if (ask.options.isNotEmpty) ...[
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    for (final option in ask.options)
                      _AskOptionButton(
                        label: option,
                        index: ask.options.indexOf(option) + 1,
                        selected: _selected.contains(option),
                        highlighted: _focusNode.hasFocus &&
                            _highlightedOption == ask.options.indexOf(option),
                        disabled: _submitting,
                        onTap: () {
                          _chooseOption(ask.options.indexOf(option));
                        },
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
                                child:
                                    CircularProgressIndicator(strokeWidth: 2),
                              )
                            : const Icon(Icons.check, size: 16),
                        label: const Text('Submit selected'),
                      ),
                  ],
                ),
              ],
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _controller,
                      minLines: 1,
                      maxLines: 3,
                      decoration: const InputDecoration(
                        hintText: 'Type an answer',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      enabled: !_submitting,
                      onSubmitted: _submit,
                    ),
                  ),
                  const SizedBox(width: 8),
                  IconButton(
                    tooltip: 'Submit answer',
                    iconSize: 16,
                    visualDensity: VisualDensity.compact,
                    padding: const EdgeInsets.all(4),
                    constraints: const BoxConstraints(
                      minWidth: 32,
                      minHeight: 32,
                    ),
                    onPressed:
                        _submitting ? null : () => _submit(_controller.text),
                    icon: _submitting
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }

  void _requestOptionFocus() {
    if (widget.ask.answered || widget.ask.options.isEmpty) {
      return;
    }
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || widget.ask.answered || widget.ask.options.isEmpty) {
        return;
      }
      if (!_focusNode.hasFocus) {
        _focusNode.requestFocus();
      }
    });
  }

  void _handleFocusChange() {
    if (mounted) {
      setState(() {});
    }
  }

  void _handleKeyEvent(KeyEvent event) {
    if (event is! KeyDownEvent ||
        widget.ask.answered ||
        _submitting ||
        widget.ask.options.isEmpty) {
      return;
    }
    final optionIndex = _optionIndexForKey(event.logicalKey);
    if (optionIndex != null) {
      _chooseOption(optionIndex);
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.arrowRight ||
        event.logicalKey == LogicalKeyboardKey.arrowDown) {
      setState(() {
        _highlightedOption =
            (_highlightedOption + 1) % widget.ask.options.length;
      });
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.arrowLeft ||
        event.logicalKey == LogicalKeyboardKey.arrowUp) {
      setState(() {
        _highlightedOption =
            (_highlightedOption - 1 + widget.ask.options.length) %
                widget.ask.options.length;
      });
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.enter ||
        event.logicalKey == LogicalKeyboardKey.numpadEnter) {
      if (widget.ask.multiple && _selected.isNotEmpty) {
        _submit(_selected.join(', '));
        return;
      }
      _chooseOption(_highlightedOption);
      return;
    }
    if (event.logicalKey == LogicalKeyboardKey.space) {
      _chooseOption(_highlightedOption);
    }
  }

  int? _optionIndexForKey(LogicalKeyboardKey key) {
    const digitKeys = [
      LogicalKeyboardKey.digit1,
      LogicalKeyboardKey.digit2,
      LogicalKeyboardKey.digit3,
      LogicalKeyboardKey.digit4,
      LogicalKeyboardKey.digit5,
      LogicalKeyboardKey.digit6,
      LogicalKeyboardKey.digit7,
      LogicalKeyboardKey.digit8,
      LogicalKeyboardKey.digit9,
    ];
    const numpadKeys = [
      LogicalKeyboardKey.numpad1,
      LogicalKeyboardKey.numpad2,
      LogicalKeyboardKey.numpad3,
      LogicalKeyboardKey.numpad4,
      LogicalKeyboardKey.numpad5,
      LogicalKeyboardKey.numpad6,
      LogicalKeyboardKey.numpad7,
      LogicalKeyboardKey.numpad8,
      LogicalKeyboardKey.numpad9,
    ];
    var index = digitKeys.indexOf(key);
    if (index < 0) {
      index = numpadKeys.indexOf(key);
    }
    if (index < 0 || index >= widget.ask.options.length) {
      return null;
    }
    return index;
  }

  void _chooseOption(int index) {
    if (index < 0 ||
        index >= widget.ask.options.length ||
        widget.ask.answered ||
        _submitting) {
      return;
    }
    final option = widget.ask.options[index];
    setState(() {
      _highlightedOption = index;
    });
    if (widget.ask.multiple) {
      setState(() {
        if (_selected.contains(option)) {
          _selected.remove(option);
        } else {
          _selected.add(option);
        }
      });
      return;
    }
    _submit(option);
  }

  Future<void> _submit(String answer) async {
    final trimmed = answer.trim();
    if (trimmed.isEmpty || widget.ask.answered || _submitting) {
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

class _QuickAskAnswerRow extends StatelessWidget {
  const _QuickAskAnswerRow({
    required this.answers,
    required this.disabled,
    required this.onAnswer,
  });

  final List<String> answers;
  final bool disabled;
  final ValueChanged<String> onAnswer;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        for (final answer in answers)
          InkWell(
            borderRadius: BorderRadius.circular(999),
            onTap: disabled ? null : () => onAnswer(answer),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 5),
              decoration: BoxDecoration(
                color: Colors.transparent,
                borderRadius: BorderRadius.circular(999),
                border: Border.all(
                    color: context.tcPalette.line.withValues(alpha: 0.72)),
              ),
              child: Text(
                answer,
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                  height: 1.1,
                ),
              ),
            ),
          ),
      ],
    );
  }
}

class _AskOptionButton extends StatelessWidget {
  const _AskOptionButton({
    required this.label,
    required this.index,
    required this.selected,
    required this.highlighted,
    required this.disabled,
    required this.onTap,
  });

  final String label;
  final int index;
  final bool selected;
  final bool highlighted;
  final bool disabled;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: disabled ? 'Submitting answer' : 'Answer with this option',
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: disabled ? null : onTap,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 160),
          constraints: const BoxConstraints(maxWidth: 360),
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
          decoration: BoxDecoration(
            color: Colors.transparent,
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
              color: selected
                  ? const Color(0x8827d17f)
                  : highlighted
                      ? const Color(0x887dd3fc)
                      : const Color(0x333b4352),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 20,
                height: 20,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  color: Colors.transparent,
                  borderRadius: BorderRadius.circular(999),
                ),
                child: Text(
                  '$index',
                  style: TextStyle(
                    color: selected
                        ? tcGreen
                        : highlighted
                            ? context.tcPalette.text
                            : tcMuted,
                    fontSize: 11,
                    fontWeight: tcAppStrongFontWeight,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Flexible(
                child: Text(
                  label,
                  maxLines: 3,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: disabled ? tcMuted : tcText,
                    fontSize: 12,
                    height: 1.25,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
