part of '../../main.dart';

enum MessageRole { user, assistant }

enum ConversationElementKind { text, tool, ask }

class ChatConversation {
  ChatConversation({
    required this.id,
    required this.title,
    this.workspacePath = '',
    this.context,
    this.status = 'ready',
  });

  final String id;
  final String title;
  final String workspacePath;
  final messages = <ChatMessage>[];
  final toolFeed = <RuntimeTool>[];
  List<QueuedChatInput> queuedInputs = const [];
  StreamSubscription<RuntimeEvent>? activeTurnSubscription;
  Completer<void>? activeTurnDone;
  ChatMessage? activeAssistant;
  RuntimeContext? context;
  bool busy = false;
  bool stopRequested = false;
  bool AutoByTasteBootstrapped = false;
  String activeInput = '';
  String status;

  int get userCount =>
      messages.where((message) => message.role == MessageRole.user).length;

  int get assistantCount =>
      messages.where((message) => message.role == MessageRole.assistant).length;

  int get messageCount => userCount + assistantCount;

  String get resolvedTitle {
    for (final message in messages) {
      if (message.role == MessageRole.user && message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 72);
      }
    }
    return title;
  }

  String get preview {
    for (final message in messages.reversed) {
      if (message.text.trim().isNotEmpty) {
        return previewText(message.text, max: 140);
      }
    }
    if (busy) {
      return status;
    }
    return 'No messages yet';
  }

  bool get hasLiveWork => busy || queuedInputs.isNotEmpty;

  bool get canStop => busy && activeTurnSubscription != null;

  bool get isReusableEmptyChat {
    return messages.isEmpty &&
        toolFeed.isEmpty &&
        queuedInputs.isEmpty &&
        activeAssistant == null &&
        !AutoByTasteBootstrapped &&
        !busy;
  }
}

ChatConversation? findReusableEmptyChat(Iterable<ChatConversation> chats) {
  for (final chat in chats) {
    if (chat.isReusableEmptyChat) {
      return chat;
    }
  }
  return null;
}

ChatConversation? findReusableEmptyChatForWorkspace(
  Iterable<ChatConversation> chats,
  String workspacePath,
) {
  for (final chat in chats) {
    if (chat.isReusableEmptyChat &&
        sameWorkspacePath(chat.workspacePath, workspacePath)) {
      return chat;
    }
  }
  return null;
}

bool chatVisibleInProjectHistory(ChatConversation chat) {
  return !chat.isReusableEmptyChat;
}

String normalizeChatHistoryId(String value) => value.trim();

List<ProjectChatHistoryItem> filterArchivedChatHistory(
  Iterable<ProjectChatHistoryItem> history,
  Set<String> archivedIds,
) {
  final normalizedArchivedIds = archivedIds.map(normalizeChatHistoryId).toSet();
  return dedupeProjectChatHistory([
    for (final item in history)
      if (!normalizedArchivedIds.contains(normalizeChatHistoryId(item.chatId)))
        item,
  ]);
}

List<ProjectChatHistoryItem> dedupeProjectChatHistory(
  Iterable<ProjectChatHistoryItem> history,
) {
  final seen = <String>{};
  final deduped = <ProjectChatHistoryItem>[];
  for (final item in history) {
    final id = normalizeChatHistoryId(item.chatId);
    if (id.isEmpty || !seen.add(id)) {
      continue;
    }
    deduped.add(item);
  }
  return deduped;
}

class ConversationElement {
  ConversationElement.text(String text)
      : kind = ConversationElementKind.text,
        toolKey = '',
        _textBuffer = StringBuffer(text),
        _textCache = text,
        tool = null,
        ask = null;

  ConversationElement.tool(RuntimeTool value)
      : kind = ConversationElementKind.tool,
        toolKey = value.key,
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = value,
        ask = null;

  ConversationElement.ask(RuntimeAsk value)
      : kind = ConversationElementKind.ask,
        toolKey = '',
        _textBuffer = StringBuffer(),
        _textCache = '',
        tool = null,
        ask = value;

  final ConversationElementKind kind;
  final String toolKey;
  StringBuffer _textBuffer;
  String? _textCache;
  RuntimeTool? tool;
  RuntimeAsk? ask;

  String get text => _textCache ??= _textBuffer.toString();

  set text(String value) {
    _textBuffer = StringBuffer(value);
    _textCache = value;
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    _textBuffer.write(value);
    _textCache = null;
  }
}

class ChatMessage {
  ChatMessage.user(
    String text, {
    DateTime? startedAt,
    List<ChatAttachment> attachments = const [],
  })  : role = MessageRole.user,
        attachments = List<ChatAttachment>.unmodifiable(attachments),
        _textBuffer = StringBuffer(text),
        _textCache = text,
        turnDone = true,
        startedAt = startedAt ?? DateTime.now() {
    completedAt = this.startedAt;
  }

  ChatMessage.assistant(
    String text, {
    this.turnDone = true,
    DateTime? startedAt,
  })  : role = MessageRole.assistant,
        attachments = const [],
        _textBuffer = StringBuffer(text),
        _textCache = text,
        startedAt = startedAt ?? DateTime.now() {
    if (turnDone) {
      completedAt = this.startedAt;
    }
  }

  final MessageRole role;
  final DateTime startedAt;
  final List<ChatAttachment> attachments;
  StringBuffer _textBuffer;
  String? _textCache;
  bool turnDone;
  DateTime? completedAt;
  final tools = <String, RuntimeTool>{};
  final asks = <RuntimeAsk>[];
  final elements = <ConversationElement>[];
  RuntimeWorkforce? workforce;
  TurnToolSummary? turnSummary;
  bool turnChangesReverted = false;
  bool turnChangeActionRunning = false;
  String turnChangeActionError = '';

  String get text => _textCache ??= _textBuffer.toString();

  set text(String value) {
    _textBuffer = StringBuffer(value);
    _textCache = value;
  }

  Duration elapsed([DateTime? now]) {
    final end = completedAt ?? now ?? DateTime.now();
    final duration = end.difference(startedAt);
    return duration.isNegative ? Duration.zero : duration;
  }

  void markTurnDone([DateTime? at]) {
    turnDone = true;
    completedAt ??= at ?? DateTime.now();
  }

  List<ConversationElement> get displayElements {
    if (elements.isNotEmpty) {
      return List<ConversationElement>.unmodifiable(elements);
    }
    return [
      if (text.trim().isNotEmpty) ConversationElement.text(text),
      for (final tool in tools.values) ConversationElement.tool(tool),
      for (final ask in asks) ConversationElement.ask(ask),
    ];
  }

  void appendText(String value) {
    if (value.isEmpty) {
      return;
    }
    _textBuffer.write(value);
    _textCache = null;
    final last = elements.isEmpty ? null : elements.last;
    if (last != null && last.kind == ConversationElementKind.text) {
      last.appendText(value);
      return;
    }
    elements.add(ConversationElement.text(value));
  }

  void setText(String value) {
    text = value;
    if (value.trim().isEmpty) {
      return;
    }
    elements.add(ConversationElement.text(value));
  }

  void insertTextBeforeToolsWhenEmpty(String value) {
    if (value.trim().isEmpty) {
      return;
    }
    if (text.trim().isNotEmpty) {
      appendText(value);
      return;
    }
    text = value;
    if (elements.isNotEmpty &&
        elements.first.kind == ConversationElementKind.text) {
      elements.first.text = value + elements.first.text;
      return;
    }
    elements.insert(0, ConversationElement.text(value));
  }

  void upsertTool(RuntimeTool tool) {
    final merged = mergeRuntimeTool(tools[tool.key], tool);
    tools[merged.key] = merged;
    for (final element in elements) {
      if (element.kind == ConversationElementKind.tool &&
          element.toolKey == merged.key) {
        element.tool = merged;
        return;
      }
    }
    elements.add(ConversationElement.tool(merged));
  }

  void appendAsk(RuntimeAsk ask) {
    asks.add(ask);
    elements.add(ConversationElement.ask(ask));
  }
}

class ChatAttachment {
  ChatAttachment({
    required this.path,
    required this.name,
    required this.isImage,
    this.isVideo = false,
    this.temporary = false,
  });

  factory ChatAttachment.fromPath(String path) {
    final cleanPath = path.trim();
    final image = isImageAttachmentPath(cleanPath);
    return ChatAttachment(
      path: cleanPath,
      name: _basename(cleanPath),
      isImage: image,
      isVideo: !image && isVideoAttachmentPath(cleanPath),
    );
  }

  final String path;
  final String name;
  final bool isImage;
  final bool isVideo;
  final bool temporary;

  String get kind => isVideo ? 'video' : (isImage ? 'image' : 'file');
}

class QueuedChatInput {
  QueuedChatInput({
    required this.id,
    required this.input,
    required this.displayText,
    required this.attachments,
  });

  final int id;
  final String input;
  final String displayText;
  final List<ChatAttachment> attachments;

  String get preview {
    if (displayText.trim().isNotEmpty) {
      return previewText(displayText, max: 140);
    }
    if (attachments.isNotEmpty) {
      final imageCount = attachments.where((item) => item.isImage).length;
      final videoCount = attachments.where((item) => item.isVideo).length;
      final fileCount = attachments.length - imageCount - videoCount;
      final parts = <String>[
        if (imageCount > 0) _countLabel(imageCount, 'image', 'images'),
        if (videoCount > 0) _countLabel(videoCount, 'video', 'videos'),
        if (fileCount > 0) _countLabel(fileCount, 'file', 'files'),
      ];
      return parts.isEmpty ? 'Attachments' : parts.join(', ');
    }
    final text = input;
    return previewText(text, max: 140);
  }
}

String visibleQueuedInputText(QueuedChatInput queued) {
  final displayText = queued.displayText.trim();
  if (displayText.isNotEmpty) {
    return displayText;
  }
  return queued.attachments.isEmpty ? queued.input : '';
}

bool chatHasWorkforceTracking(ChatConversation chat) {
  final workforce = chat.activeAssistant?.workforce;
  return workforce != null && !workforce.isEmpty;
}

bool shouldApplyWorkforceUpdateToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  return chatHasWorkforceTracking(chat) && !workforce.isEmpty;
}

RuntimeWorkforce scopedWorkforceForChatUpdate({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  final tracked = chat.activeAssistant?.workforce;
  if (tracked == null ||
      tracked.isEmpty ||
      workforce.isEmpty ||
      isDirectWorkforceEvent(workforce)) {
    return workforce;
  }
  return workforce.filterToTracked(tracked);
}

bool isDirectWorkforceEvent(RuntimeWorkforce workforce) {
  switch (workforce.source.trim().toLowerCase()) {
    case 'team_create':
    case 'team_get':
    case 'autonomous':
    case 'automation':
    case 'agent':
      return !workforce.isEmpty;
    default:
      return false;
  }
}

bool shouldApplyStreamedWorkforceToChat({
  required ChatConversation chat,
  required RuntimeWorkforce workforce,
}) {
  if (workforce.isEmpty) {
    return false;
  }
  return chatHasWorkforceTracking(chat) || isDirectWorkforceEvent(workforce);
}

bool isUnknownAutoByTasteCommandOutput({
  required String activeInput,
  required String output,
}) {
  if (!isAutoByTastelashPrompt(activeInput)) {
    return false;
  }
  final normalized = output.trim().toLowerCase();
  return normalized == 'unknown command: /AutoByTaste' ||
      normalized == 'unknown command: /AutoByTaste' ||
      normalized.contains('unknown command /AutoByTaste') ||
      normalized.contains('unknown command /AutoByTaste');
}

String AutoByTasteBackendCompatibilityMessage() {
  return 'AutoByTaste mode needs a newer TasteCode runtime with the bundled '
      'AutoByTaste plugin enabled. Restart the TasteCode runtime from this '
      'workspace, then try AutoByTaste mode again.';
}

String composePromptWithAttachments(
  String text,
  List<ChatAttachment> attachments,
) {
  final buffer = StringBuffer();
  final trimmed = text.trim();
  if (trimmed.isNotEmpty) {
    buffer.writeln(trimmed);
  }
  if (attachments.isNotEmpty) {
    if (buffer.isNotEmpty) {
      buffer.writeln();
    }
    buffer.writeln('Attached files:');
    for (final attachment in attachments) {
      buffer.writeln(
        '- uploaded ${attachment.kind} "${attachment.name}": ${attachment.path}',
      );
    }
    buffer.writeln();
    buffer.write(
      'Use only these temporary uploaded file paths for this request. '
      'Do not access or infer the original source file paths. '
      'Inspect uploaded image paths when visual context is needed.',
    );
  }
  return buffer.toString().trimRight();
}

Future<ChatAttachment> createTemporaryChatAttachmentFromPath(
  String sourcePath, {
  required String uploadRoot,
}) async {
  final source = io.File(sourcePath.trim());
  if (!await source.exists()) {
    throw io.FileSystemException('file does not exist', source.path);
  }
  final root = io.Directory(uploadRoot.trim());
  await root.create(recursive: true);
  final originalName = _basename(source.path);
  final safeName = sanitizeUploadFileName(originalName);
  final uploadPath = await uniqueUploadFilePath(root.path, safeName);
  final copied = await source.copy(uploadPath);
  return ChatAttachment(
    path: copied.path,
    name: originalName.trim().isEmpty ? safeName : originalName,
    isImage: isImageAttachmentPath(originalName),
    isVideo: isVideoAttachmentPath(originalName),
    temporary: true,
  );
}

Future<String> uniqueUploadFilePath(String uploadRoot, String fileName) async {
  final safeName = sanitizeUploadFileName(fileName);
  final ext = RegExp(r'\.[^.]*$').firstMatch(safeName)?.group(0) ?? '';
  final stem = ext.isEmpty
      ? safeName
      : safeName.substring(0, safeName.length - ext.length);
  var index = 0;
  while (true) {
    final name = index == 0 ? safeName : '$stem-$index$ext';
    final path = joinWorkspacePath(uploadRoot, [name]);
    if (!await io.File(path).exists()) {
      return path;
    }
    index++;
  }
}

String sanitizeUploadFileName(String name) {
  final base = _basename(name.trim())
      .replaceAll(RegExp(r'[\x00-\x1f\x7f/\\:*?"<>|]+'), '_')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
  if (base.isEmpty || base == '.' || base == '..') {
    return 'upload';
  }
  return base.length > 120 ? base.substring(base.length - 120) : base;
}

Future<void> deleteTemporaryChatAttachments(
  Iterable<ChatAttachment> attachments,
) async {
  for (final attachment in attachments) {
    if (!attachment.temporary) {
      continue;
    }
    try {
      final file = io.File(attachment.path);
      if (await file.exists()) {
        await file.delete();
      }
    } catch (_) {
      // Temporary upload cleanup should never disrupt chat state.
    }
  }
}

List<ChatAttachment> chatTemporaryAttachments(ChatConversation chat) {
  return [
    for (final message in chat.messages) ...message.attachments,
    for (final queued in chat.queuedInputs) ...queued.attachments,
  ].where((attachment) => attachment.temporary).toList(growable: false);
}

Future<void> deleteTemporaryChatAttachmentsForChat(ChatConversation chat) {
  return deleteTemporaryChatAttachments(chatTemporaryAttachments(chat));
}

bool isImageAttachmentPath(String path) {
  final lower = path.toLowerCase();
  return lower.endsWith('.png') ||
      lower.endsWith('.jpg') ||
      lower.endsWith('.jpeg') ||
      lower.endsWith('.gif') ||
      lower.endsWith('.webp') ||
      lower.endsWith('.bmp') ||
      lower.endsWith('.heic') ||
      lower.endsWith('.heif') ||
      lower.endsWith('.tif') ||
      lower.endsWith('.tiff');
}

bool isVideoAttachmentPath(String path) {
  final lower = path.toLowerCase();
  return lower.endsWith('.mp4') ||
      lower.endsWith('.mov') ||
      lower.endsWith('.m4v') ||
      lower.endsWith('.webm') ||
      lower.endsWith('.avi') ||
      lower.endsWith('.mkv') ||
      lower.endsWith('.ogv') ||
      lower.endsWith('.3gp') ||
      lower.endsWith('.3g2');
}

String _firstNonEmpty(Iterable<String> values) {
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String composerGitBranchLabel(RuntimeGitStatus? status) {
  if (status == null) {
    return 'no git';
  }
  final branch = status.currentBranch.trim();
  final head = status.head.trim();
  final dirty = status.dirty ? '*' : '';
  if (branch.isNotEmpty) {
    return '$branch$dirty';
  }
  if (head.isNotEmpty) {
    return '$head$dirty';
  }
  return 'no git';
}

List<RuntimeGitBranch> composerBranchChoices(RuntimeGitStatus? status) {
  if (status == null || status.error.trim().isNotEmpty) {
    return const [];
  }
  final seen = <String>{};
  final branches = <RuntimeGitBranch>[];
  for (final branch in status.branches) {
    final name = branch.name.trim();
    if (name.isEmpty || !seen.add(name)) {
      continue;
    }
    branches.add(branch);
  }
  return branches;
}

String composerProviderLabel(RuntimeSession? session, String fallback) {
  final provider = session?.provider.trim() ?? '';
  return _firstNonEmpty([provider, fallback, 'provider']);
}

String composerModelLabel(RuntimeSession? session) {
  return _firstNonEmpty([session?.model ?? '', 'model']);
}

RuntimeProviderChoice? activeProviderChoice(
  List<RuntimeProviderChoice> choices,
  RuntimeSession? session,
) {
  for (final choice in choices) {
    if (choice.active) {
      return choice;
    }
  }
  final provider = session?.provider.trim().toLowerCase() ?? '';
  if (provider.isEmpty) {
    return null;
  }
  for (final choice in choices) {
    final keys = [
      choice.id,
      choice.label,
      choice.provider,
    ].map((value) => value.trim().toLowerCase());
    if (keys.contains(provider)) {
      return choice;
    }
  }
  return null;
}

List<String> composerModelChoices(
  RuntimeSession? session,
  List<RuntimeProviderChoice> choices,
  List<String> providerModels,
) {
  final active = activeProviderChoice(choices, session);
  final values = <String>[
    session?.model ?? '',
    ...providerModels,
    active?.model ?? '',
    for (final choice in choices)
      if (choice.active) choice.model,
  ];
  final seen = <String>{};
  final models = <String>[];
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      continue;
    }
    final key = trimmed.toLowerCase();
    if (seen.add(key)) {
      models.add(trimmed);
    }
  }
  return models;
}

List<RuntimeProviderChoice> markActiveProviderChoice(
  List<RuntimeProviderChoice> choices,
  String activeId,
) {
  final normalized = activeId.trim().toLowerCase();
  return [
    for (final choice in choices)
      choice.copyWith(
        active: [
          choice.id,
          choice.label,
          choice.provider,
        ].map((value) => value.trim().toLowerCase()).contains(normalized),
      ),
  ];
}
