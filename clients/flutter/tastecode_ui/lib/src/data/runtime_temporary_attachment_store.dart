// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

Future<ChatAttachment> createTemporaryChatAttachmentFromXFile(
  XFile source, {
  required String uploadRoot,
}) async {
  final root = io.Directory(uploadRoot.trim());
  await root.create(recursive: true);
  final originalName = firstNonEmpty([
    source.name.trim(),
    _basename(source.path),
    'recording.webm',
  ]);
  final safeName = sanitizeUploadFileName(originalName);
  final uploadPath = await uniqueUploadFilePath(root.path, safeName);
  final copied = io.File(uploadPath);
  await copyXFileToFile(source, copied);
  return ChatAttachment(
    path: copied.path,
    name: originalName,
    isImage: isImageAttachmentPath(originalName) ||
        isImageAttachmentPath(source.path),
    temporary: true,
    previewPath: source.path,
  );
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
    temporary: true,
    previewPath: source.path,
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

Future<void> copyXFileToFile(XFile source, io.File destination) async {
  final sourcePath = source.path.trim();
  if (sourcePath.isNotEmpty) {
    try {
      final sourceFile = io.File(sourcePath);
      if (await sourceFile.exists()) {
        await sourceFile.copy(destination.path);
        return;
      }
    } catch (_) {
      // Fall back to stream copying below. Some XFile implementations expose
      // paths that cannot be read directly by dart:io.
    }
  }

  final sink = destination.openWrite();
  try {
    await for (final chunk in source.openRead()) {
      sink.add(chunk);
    }
    await sink.flush();
  } catch (_) {
    await sink.close();
    rethrow;
  }
  await sink.close();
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
