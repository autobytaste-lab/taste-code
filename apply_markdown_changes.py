import os

path = '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart'
with open(path, 'r') as f:
    content = f.read()

# Track if changes were made
changes_made = []

# 1. Add conversationDisplayMode to _buildConversationElementWidgets (already done, verify)
if 'ConversationDisplayMode conversationDisplayMode = ConversationDisplayMode.codex,' in content:
    changes_made.append("conversationDisplayMode param already added to _buildConversationElementWidgets")

# 2. Add conversationDisplayMode to _AssistantTextBlock constructor
old = """  const _AssistantTextBlock({
    required this.text,
    required this.duplicateSourceText,
    required this.revealKey,
    required this.selectable,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.deferRichContent = false,
    this.showIncompleteStreamingText = false,
    this.suppressedArtifactPathKeys = const <String>{},
  });"""

new = """  const _AssistantTextBlock({
    required this.text,
    required this.duplicateSourceText,
    required this.revealKey,
    required this.selectable,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.deferRichContent = false,
    this.showIncompleteStreamingText = false,
    this.suppressedArtifactPathKeys = const <String>{},
    this.conversationDisplayMode = ConversationDisplayMode.codex,
  });"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode to _AssistantTextBlock constructor")
else:
    changes_made.append("WARNING: Could not find _AssistantTextBlock constructor to update")

# 3. Add field declaration for conversationDisplayMode in _AssistantTextBlock
old = """  final Set<String> suppressedArtifactPathKeys;

  static const _baseStyle"""

new = """  final Set<String> suppressedArtifactPathKeys;
  final ConversationDisplayMode conversationDisplayMode;

  static const _baseStyle"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode field to _AssistantTextBlock")
else:
    changes_made.append("WARNING: Could not find _AssistantTextBlock field declaration")

# 4. Pass conversationDisplayMode from _buildConversationElementWidgets to _AssistantTextBlock
old = """        suppressedArtifactPathKeys: suppressedArtifactPathKeys,
      ),
      'text',
    );"""

new = """        suppressedArtifactPathKeys: suppressedArtifactPathKeys,
        conversationDisplayMode: conversationDisplayMode,
      ),
      'text',
    );"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Passed conversationDisplayMode to _AssistantTextBlock")
else:
    changes_made.append("WARNING: Could not find _AssistantTextBlock call site")

# 5. Add conversationDisplayMode to _AssistantMarkdownBlock
old = """  const _AssistantMarkdownBlock({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });"""

new = """  const _AssistantMarkdownBlock({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.conversationDisplayMode = ConversationDisplayMode.codex,
  });"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode to _AssistantMarkdownBlock constructor")
else:
    changes_made.append("WARNING: Could not find _AssistantMarkdownBlock constructor")

# 6. Add field to _AssistantMarkdownBlock
old = """  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {"""

new = """  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final ConversationDisplayMode conversationDisplayMode;

  @override
  Widget build(BuildContext context) {"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode field to _AssistantMarkdownBlock")
else:
    changes_made.append("WARNING: Could not find _AssistantMarkdownBlock field")

# 7. Pass conversationDisplayMode in _AssistantMarkdownBlock build
old = """    return _AssistantMarkdownContent(
      text: text,
      selectable: selectable,
      baseStyle: baseStyle,
      workspacePath: workspacePath,
      syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
      onShowArtifactInReview: onShowArtifactInReview,
      onOpenBrowserTarget: onOpenBrowserTarget,
      onOpenArtifact: onOpenArtifact,
    );"""

new = """    return _AssistantMarkdownContent(
      text: text,
      selectable: selectable,
      baseStyle: baseStyle,
      workspacePath: workspacePath,
      syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
      onShowArtifactInReview: onShowArtifactInReview,
      onOpenBrowserTarget: onOpenBrowserTarget,
      onOpenArtifact: onOpenArtifact,
      conversationDisplayMode: conversationDisplayMode,
    );"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Passed conversationDisplayMode in _AssistantMarkdownBlock")
else:
    changes_made.append("WARNING: Could not find _AssistantMarkdownBlock call site")

# 8. Add conversationDisplayMode to _StreamingAssistantMarkdownBlock
old = """  const _StreamingAssistantMarkdownBlock({
    required this.text,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });"""

new = """  const _StreamingAssistantMarkdownBlock({
    required this.text,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.conversationDisplayMode = ConversationDisplayMode.codex,
  });"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode to _StreamingAssistantMarkdownBlock constructor")
else:
    changes_made.append("WARNING: Could not find _StreamingAssistantMarkdownBlock constructor")

# 9. Add field to _StreamingAssistantMarkdownBlock
old = """  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_StreamingAssistantMarkdownBlock> createState() =>
      _StreamingAssistantMarkdownBlockState();
}"""

new = """  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final ConversationDisplayMode conversationDisplayMode;

  @override
  State<_StreamingAssistantMarkdownBlock> createState() =>
      _StreamingAssistantMarkdownBlockState();
}"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode field to _StreamingAssistantMarkdownBlock")
else:
    changes_made.append("WARNING: Could not find _StreamingAssistantMarkdownBlock field")

# 10. Add conversationDisplayMode to _AssistantMarkdownContent
old = """  const _AssistantMarkdownContent({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.syntaxHighlighter,
    this.styleSheet,
  });"""

new = """  const _AssistantMarkdownContent({
    required this.text,
    required this.selectable,
    required this.baseStyle,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.syntaxHighlighter,
    this.styleSheet,
    this.conversationDisplayMode = ConversationDisplayMode.codex,
  });"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode to _AssistantMarkdownContent constructor")
else:
    changes_made.append("WARNING: Could not find _AssistantMarkdownContent constructor")

# 11. Add field to _AssistantMarkdownContent
old = """  final MarkdownStyleSheet? styleSheet;
  final ValueChanged<String> onShowArtifactInReview;"""

new = """  final MarkdownStyleSheet? styleSheet;
  final ConversationDisplayMode conversationDisplayMode;
  final ValueChanged<String> onShowArtifactInReview;"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added conversationDisplayMode field to _AssistantMarkdownContent")
else:
    changes_made.append("WARNING: Could not find _AssistantMarkdownContent field")

# 12. Use conversationDisplayMode in _AssistantMarkdownContent build to select stylesheet
old = """  @override
  Widget build(BuildContext context) {
    final effectiveStyleSheet =
        styleSheet ?? _assistantMarkdownStyleSheet(context, baseStyle);"""

new = """  @override
  Widget build(BuildContext context) {
    final effectiveStyleSheet = styleSheet ??
        (conversationDisplayMode == ConversationDisplayMode.vllm
            ? _assistantMarkdownStyleSheetForVLLM(context, baseStyle)
            : _assistantMarkdownStyleSheet(context, baseStyle));"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Added vLLM stylesheet selection in _AssistantMarkdownContent")
else:
    changes_made.append("WARNING: Could not find _AssistantMarkdownContent build method")

# 13. Pass conversationDisplayMode in _AssistantTextBlock when creating _AssistantMarkdownBlock
old = """    } else if (selectable) {
      body = _AssistantMarkdownBlock(
        text: renderText,
        selectable: true,
        baseStyle: style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );
    } else {
      body = _StreamingAssistantMarkdownBlock(
        text: renderText,
        baseStyle: style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
      );"""

new = """    } else if (selectable) {
      body = _AssistantMarkdownBlock(
        text: renderText,
        selectable: true,
        baseStyle: style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
        conversationDisplayMode: conversationDisplayMode,
      );
    } else {
      body = _StreamingAssistantMarkdownBlock(
        text: renderText,
        baseStyle: style,
        workspacePath: workspacePath,
        onShowArtifactInReview: onShowArtifactInReview,
        onOpenBrowserTarget: onOpenBrowserTarget,
        onOpenArtifact: onOpenArtifact,
        conversationDisplayMode: conversationDisplayMode,
      );"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Passed conversationDisplayMode in _AssistantTextBlock")
else:
    changes_made.append("WARNING: Could not find _AssistantTextBlock markdown block creation")

# 14. Pass conversationDisplayMode in _StreamingAssistantMarkdownBlockState.build
old = """              childBuilder: (text) => _AssistantMarkdownContent(
              text: text,
              selectable: false,
              baseStyle: widget.baseStyle,
              workspacePath: widget.workspacePath,
              syntaxHighlighter: enableSyntaxHighlight
                  ? _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette)
                  : null,
              styleSheet: styleSheet,
              onShowArtifactInReview: widget.onShowArtifactInReview,
              onOpenBrowserTarget: widget.onOpenBrowserTarget,
              onOpenArtifact: widget.onOpenArtifact,
            ),"""

new = """              childBuilder: (text) => _AssistantMarkdownContent(
              text: text,
              selectable: false,
              baseStyle: widget.baseStyle,
              workspacePath: widget.workspacePath,
              syntaxHighlighter: enableSyntaxHighlight
                  ? _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette)
                  : null,
              styleSheet: styleSheet,
              onShowArtifactInReview: widget.onShowArtifactInReview,
              onOpenBrowserTarget: widget.onOpenBrowserTarget,
              onOpenArtifact: widget.onOpenArtifact,
              conversationDisplayMode: widget.conversationDisplayMode,
            ),"""

if old in content:
    content = content.replace(old, new, 1)
    changes_made.append("Passed conversationDisplayMode in streaming markdown block")
else:
    changes_made.append("WARNING: Could not find streaming markdown block call site")

# Write the file
with open(path, 'w') as f:
    f.write(content)

print("All changes written:")
for change in changes_made:
    print(f"  - {change}")