// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _AttachmentStrip extends StatelessWidget {
  const _AttachmentStrip({
    required this.attachments,
    required this.onRemove,
  });

  final List<ChatAttachment> attachments;
  final ValueChanged<ChatAttachment> onRemove;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (final attachment in attachments)
              _AttachmentChip(
                attachment: attachment,
                onRemove: () => onRemove(attachment),
              ),
          ],
        ),
      ),
    );
  }
}

class _AttachmentChip extends StatelessWidget {
  const _AttachmentChip({
    required this.attachment,
    required this.onRemove,
  });

  final ChatAttachment attachment;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final color = context.tcPalette.text;
    final isImage = attachment.isImage &&
        attachment.previewPath.isNotEmpty &&
        !attachment.isPlugin;

    if (isImage) {
      return RepaintBoundary(
        child: _ImageAttachmentChip(
          attachment: attachment,
          onRemove: onRemove,
        ),
      );
    }

    return Container(
      width: 154,
      margin: const EdgeInsets.only(right: 5),
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
      decoration: BoxDecoration(
        color: context.tcPalette.selectedFill,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.selectedBorder),
      ),
      child: Row(
        children: [
          _AttachmentIcon(attachment: attachment),
          const SizedBox(width: 6),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  attachment.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: color,
                    fontSize: 11,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                Text(
                  attachment.kind,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: context.tcPalette.muted, fontSize: 9),
                ),
              ],
            ),
          ),
          SizedBox(
            width: 22,
            height: 22,
            child: IconButton(
              padding: EdgeInsets.zero,
              constraints: const BoxConstraints(),
              visualDensity: VisualDensity.compact,
              tooltip: 'Remove attachment',
              onPressed: onRemove,
              icon: Icon(Icons.close, color: context.tcPalette.muted, size: 14),
            ),
          ),
        ],
      ),
    );
  }
}

class _ImageAttachmentChip extends StatelessWidget {
  const _ImageAttachmentChip({
    required this.attachment,
    required this.onRemove,
  });

  final ChatAttachment attachment;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      width: 112,
      margin: const EdgeInsets.only(right: 5),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: palette.selectedBorder),
        boxShadow: [
          BoxShadow(
            color: Colors.black
                .withValues(alpha: palette.darkPanels ? 0.16 : 0.06),
            blurRadius: 5,
            offset: const Offset(0, 1),
          ),
        ],
      ),
      child: Stack(
        children: [
          ClipRRect(
            borderRadius: BorderRadius.circular(8),
            child: Container(
              height: 58,
              width: 112,
              color: palette.darkPanels
                  ? const Color(0xff11151f)
                  : const Color(0xffe7ebf0),
              child: Image.file(
                io.File(attachment.previewPath),
                width: 112,
                height: 58,
                fit: BoxFit.cover,
                cacheWidth: 224,
                cacheHeight: 116,
                filterQuality: FilterQuality.low,
                errorBuilder: (context, error, stack) {
                  return Icon(Icons.broken_image,
                      color: palette.muted.withValues(alpha: 0.5), size: 32);
                },
              ),
            ),
          ),
          // Gradient overlay at bottom for text readability
          Positioned(
            bottom: 0,
            left: 0,
            right: 0,
            child: Container(
              height: 26,
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [
                    Colors.transparent,
                    palette.darkPanels
                        ? const Color(0x000000b3)
                        : const Color(0x80000000),
                  ],
                ),
              ),
            ),
          ),
          // File name overlay
          Positioned(
            bottom: 4,
            left: 6,
            right: 24,
            child: Text(
              attachment.name,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: Colors.white,
                fontSize: 9.5,
                fontWeight: tcAppFontWeight,
                shadows: [
                  Shadow(
                    color: Colors.black.withValues(alpha: 0.5),
                    blurRadius: 4,
                  ),
                ],
              ),
            ),
          ),
          // Remove button
          Positioned(
            top: 3,
            right: 3,
            child: Material(
              color: Colors.transparent,
              child: InkWell(
                borderRadius: BorderRadius.circular(999),
                onTap: onRemove,
                child: Container(
                  padding: const EdgeInsets.all(1.5),
                  decoration: BoxDecoration(
                    color: Colors.black.withValues(alpha: 0.5),
                    shape: BoxShape.circle,
                  ),
                  child: const Icon(
                    Icons.close,
                    color: Colors.white,
                    size: 12,
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _AttachmentIcon extends StatelessWidget {
  const _AttachmentIcon({required this.attachment});

  final ChatAttachment attachment;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    if (attachment.isPlugin) {
      return Icon(Icons.extension_outlined, color: palette.muted, size: 16);
    }
    if (attachment.isImage && attachment.previewPath.isNotEmpty) {
      return ClipRRect(
        borderRadius: BorderRadius.circular(4),
        child: Image.file(
          io.File(attachment.previewPath),
          width: 20,
          height: 20,
          fit: BoxFit.cover,
          cacheWidth: 40,
          cacheHeight: 40,
          filterQuality: FilterQuality.low,
          errorBuilder: (context, error, stack) {
            return Icon(Icons.image_outlined, color: palette.muted, size: 16);
          },
        ),
      );
    }
    if (attachment.isImage) {
      return Icon(Icons.image_outlined, color: palette.muted, size: 16);
    }
    final fileIcon = getFileIcon(attachment.name);
    return fileIcon.toIcon(size: 16);
  }
}

class _DropHint extends StatelessWidget {
  const _DropHint();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: context.tcPalette.selectedFill,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: context.tcPalette.selectedBorder),
      ),
      child: Row(
        children: [
          Icon(Icons.upload_file, color: context.tcPalette.text, size: 17),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              'Drop images or files here',
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _QueuedInputPopup extends StatelessWidget {
  const _QueuedInputPopup({
    required this.queuedInputs,
    required this.onRemove,
    required this.onSendAsSteer,
  });

  final List<QueuedChatInput> queuedInputs;
  final ValueChanged<QueuedChatInput> onRemove;
  final ValueChanged<QueuedChatInput> onSendAsSteer;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final visible = queuedInputs.take(5).toList();
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 210),
      child: DecoratedBox(
        decoration: _composerPopupPanelDecoration(palette),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(Icons.playlist_add, size: 16, color: palette.muted),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'Queued messages',
                      style: TextStyle(
                        color: palette.text,
                        fontWeight: tcAppFontWeight,
                        fontSize: 12,
                      ),
                    ),
                  ),
                  Text(
                    '${queuedInputs.length}',
                    style: TextStyle(color: palette.muted, fontSize: 11),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Flexible(
                child: ListView.builder(
                  shrinkWrap: true,
                  itemCount: visible.length,
                  itemBuilder: (context, index) {
                    final item = visible[index];
                    return Padding(
                      padding: const EdgeInsets.only(bottom: 6),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          SizedBox(
                            width: 19,
                            height: 19,
                            child: Center(
                              child: Text(
                                '${index + 1}',
                                style: TextStyle(
                                  color: palette.muted,
                                  fontSize: 10,
                                  fontWeight: tcAppFontWeight,
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              item.preview,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: palette.text,
                                fontSize: 12,
                                height: 1.25,
                                fontWeight: tcAppFontWeight,
                              ),
                            ),
                          ),
                          const SizedBox(width: 8),
                          if (item.attachments.isNotEmpty)
                            Padding(
                              padding: const EdgeInsets.only(top: 2, right: 4),
                              child: Text(
                                '${item.attachments.length} files',
                                style: TextStyle(
                                  color: palette.muted,
                                  fontSize: 10,
                                  fontWeight: tcAppFontWeight,
                                ),
                              ),
                            ),
                          Tooltip(
                            message: 'Send now as steer message',
                            waitDuration: const Duration(milliseconds: 450),
                            child: InkWell(
                              borderRadius: BorderRadius.circular(999),
                              onTap: () => onSendAsSteer(item),
                              child: Padding(
                                padding: const EdgeInsets.all(3),
                                child: Icon(
                                  Icons.assistant_direction,
                                  color: palette.blue,
                                  size: 15,
                                ),
                              ),
                            ),
                          ),
                          const SizedBox(width: 2),
                          InkWell(
                            borderRadius: BorderRadius.circular(999),
                            onTap: () => onRemove(item),
                            child: Padding(
                              padding: const EdgeInsets.all(3),
                              child: Icon(Icons.close,
                                  color: palette.muted, size: 15),
                            ),
                          ),
                        ],
                      ),
                    );
                  },
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _TodoPopup extends StatefulWidget {
  const _TodoPopup({required this.todos});

  final List<TodoListItem> todos;

  @override
  State<_TodoPopup> createState() => _TodoPopupState();
}

class _TodoPopupState extends State<_TodoPopup> {
  late final ScrollController _scrollController;

  @override
  void initState() {
    super.initState();
    _scrollController = ScrollController();
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final progress = buildTodoProgress(widget.todos);
    final percent = (progress.percent * 100).round();
    final progressColor =
        progress.completed >= progress.total ? tcGreen : tcYellow;
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 220),
      child: DecoratedBox(
        decoration: _composerPopupPanelDecoration(palette),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Icon(Icons.task_alt,
                      size: 16, color: context.tcPalette.muted),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'Todos',
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontWeight: tcAppFontWeight,
                        fontSize: 12,
                      ),
                    ),
                  ),
                  Text(
                    '${progress.completed}/${progress.total} $percent%',
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: SizedBox(
                  width: 128,
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(999),
                    child: LinearProgressIndicator(
                      minHeight: 5,
                      value: progress.percent,
                      backgroundColor: const Color(0x303b4352),
                      valueColor: AlwaysStoppedAnimation(progressColor),
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 8),
              Flexible(
                child: Scrollbar(
                  controller: _scrollController,
                  thumbVisibility: widget.todos.length > 6,
                  child: ListView.builder(
                    controller: _scrollController,
                    primary: false,
                    shrinkWrap: true,
                    itemCount: widget.todos.length,
                    itemBuilder: (context, index) {
                      final todo = widget.todos[index];
                      final done = todo.status == TodoStatus.completed;
                      final active = todo.status == TodoStatus.inProgress;
                      final color = done
                          ? context.tcPalette.green
                          : active
                              ? context.tcPalette.yellow
                              : context.tcPalette.muted;
                      final textColor = done
                          ? context.tcPalette.muted
                          : context.tcPalette.text;
                      return Padding(
                        padding: const EdgeInsets.only(bottom: 6),
                        child: Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Icon(
                              done
                                  ? Icons.check_circle
                                  : active
                                      ? Icons.radio_button_checked
                                      : Icons.radio_button_unchecked,
                              size: 15,
                              color: color,
                            ),
                            const SizedBox(width: 8),
                            Expanded(
                              child: Text(
                                todo.content,
                                maxLines: 2,
                                overflow: TextOverflow.ellipsis,
                                style: TextStyle(
                                  color: textColor,
                                  fontSize: 12,
                                  fontWeight: active
                                      ? tcAppFontWeight
                                      : tcAppFontWeight,
                                  decoration: done
                                      ? TextDecoration.lineThrough
                                      : TextDecoration.none,
                                ),
                              ),
                            ),
                          ],
                        ),
                      );
                    },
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

BoxDecoration _composerPopupPanelDecoration(TasteCodePalette palette) {
  return BoxDecoration(
    color: palette.darkPanels ? Colors.transparent : palette.sidebarBackground,
    borderRadius: BorderRadius.circular(16),
    border: palette.darkPanels
        ? null
        : Border.all(color: palette.line.withValues(alpha: 0.72)),
    boxShadow: palette.darkPanels
        ? null
        : _tcRaisedSoftShadows(blur: 16, offset: const Offset(5, 6)),
  );
}
