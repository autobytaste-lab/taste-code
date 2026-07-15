// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

class _ToolRow extends StatefulWidget {
  const _ToolRow({
    required this.tool,
    this.onStopRunningTool,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final VoidCallback? onStopRunningTool;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_ToolRow> createState() => _ToolRowState();
}

class _ToolRowState extends State<_ToolRow> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final tool = widget.tool;
    final summary = buildToolLineSummary(tool);
    final statusText = toolLineStatusText(tool);
    final compactStatusText = _compactToolStatusText(statusText);
    final secondaryMeta = toolLineSecondaryMeta(tool, summary);
    final changeFilePath = summary.filePath.trim();
    final showFileOperationTitle =
        changeFilePath.isNotEmpty && isFileOperationTool(tool);
    final changeArtifactLink = showFileOperationTitle && !tool.running
        ? ArtifactFileLink.fromPath(changeFilePath, widget.workspacePath)
        : null;
    final palette = context.tcPalette;
    final neutralToolDisplay = palette.brightness == Brightness.light;
    final statusColor = neutralToolDisplay
        ? palette.toolDoneText
        : tool.running
            ? tcToolRunningText
            : tcGreen;
    final changeTitleColor =
        summary.color == tcMuted ? tcToolDoneText : summary.color;
    final titleColor = neutralToolDisplay
        ? (tool.running
            ? palette.toolRunningText
            : isFileChangeTool(tool)
                ? changeTitleColor
                : palette.toolDoneText)
        : tool.running
            ? tcToolRunningText
            : isFileChangeTool(tool)
                ? changeTitleColor
                : tcToolDoneText;
    final success = toolLineSucceeded(tool);
    final hasDetails =
        tool.input.trim().isNotEmpty || tool.output.trim().isNotEmpty;
    return InkWell(
      onTap: !hasDetails
          ? null
          : () {
              setState(() {
                _expanded = !_expanded;
              });
            },
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOutCubic,
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
        decoration: BoxDecoration(
          color: Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                _ToolIcon(
                  tool: tool,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: showFileOperationTitle
                      ? _ToolChangeTitle(
                          title: summary.title,
                          link: changeArtifactLink,
                          filePath: changeFilePath,
                          titleColor: titleColor,
                          fileColor: changeTitleColor,
                          fontSize: responsiveToolCallFontSize(context),
                          onShowArtifactInReview: widget.onShowArtifactInReview,
                          onOpenBrowserTarget: widget.onOpenBrowserTarget,
                          onOpenArtifact: widget.onOpenArtifact,
                        )
                      : tool.running
                          ? _RunningToolRevealText(
                              summary.title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: responsiveToolCallFontSize(context),
                                fontWeight: tcAppFontWeight,
                                letterSpacing: 0,
                              ),
                            )
                          : Text(
                              summary.title,
                              maxLines: 1,
                              softWrap: false,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: titleColor,
                                fontSize: responsiveToolCallFontSize(context),
                                fontWeight: tcAppFontWeight,
                                letterSpacing: 0,
                              ),
                            ),
                ),
                if (secondaryMeta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      secondaryMeta,
                      maxLines: 1,
                      softWrap: false,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (summary.added > 0) ...[
                  const SizedBox(width: 6),
                  _ToolDeltaChip(
                    value: '+${summary.added}',
                    color: tcGreen,
                  ),
                ],
                if (summary.removed > 0) ...[
                  const SizedBox(width: 4),
                  _ToolDeltaChip(
                    value: '-${summary.removed}',
                    color: tcRed,
                  ),
                ],
                if (hasDetails) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 12,
                    color: context.tcPalette.muted,
                  ),
                ],
                if ((compactStatusText.isNotEmpty || success) &&
                    !neutralToolDisplay) ...[
                  const SizedBox(width: 8),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 160),
                    child: _ToolStatusIndicator(
                      key: ValueKey('$success:$compactStatusText'),
                      text: compactStatusText,
                      success: success,
                      color: statusColor,
                    ),
                  ),
                ],
                if (tool.running && widget.onStopRunningTool != null) ...[
                  const SizedBox(width: 6),
                  _ToolStopButton(onStop: widget.onStopRunningTool!),
                ],
              ],
            ),
            if (_expanded) ...[
              const SizedBox(height: 8),
              if (isBashToolCall(tool))
                _RunToolShellDetail(tool: tool)
              else
                _CompactToolDetail(
                  tool: tool,
                  summary: summary,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: widget.onShowArtifactInReview,
                  onOpenBrowserTarget: widget.onOpenBrowserTarget,
                  onOpenArtifact: widget.onOpenArtifact,
                ),
            ],
          ],
        ),
      ),
    );
  }
}

class _ToolChangeTitle extends StatelessWidget {
  const _ToolChangeTitle({
    required this.title,
    required this.link,
    required this.filePath,
    required this.titleColor,
    required this.fileColor,
    required this.fontSize,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final String title;
  final ArtifactFileLink? link;
  final String filePath;
  final Color titleColor;
  final Color fileColor;
  final double fontSize;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final displayName = (link?.displayPath ?? filePath).trim();
    final displayBasename = basenamePath(displayName);
    final trimmedTitle = title.trim();
    final splitIndex = displayName.isNotEmpty &&
            trimmedTitle.endsWith(displayName)
        ? trimmedTitle.length - displayName.length
        : displayBasename.isNotEmpty && trimmedTitle.endsWith(displayBasename)
            ? trimmedTitle.length - displayBasename.length
            : -1;
    final prefix = splitIndex <= 0 ? '' : trimmedTitle.substring(0, splitIndex);
    final fileTitle = _stripFileLanguagePrefix(
      displayName.isEmpty ? trimmedTitle : displayName,
    );
    final fileLink = link;
    final fileIcon = getFileIcon(fileTitle);
    final iconWidget = fileIcon.toIcon(size: fontSize);
    final fileWidget = fileLink == null
        ? Text(
            fileTitle,
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: fileColor,
              fontSize: fontSize,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
            ),
          )
        : _ToolChangeFileLinkText(
            link: fileLink,
            displayText: fileTitle,
            color: fileColor,
            fontSize: fontSize,
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenArtifact: onOpenArtifact,
          );

    final iconAndFile = Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        iconWidget,
        const SizedBox(width: 4),
        Flexible(child: fileWidget),
      ],
    );

    if (prefix.isEmpty) {
      return iconAndFile;
    }

    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Flexible(
          flex: 0,
          child: Text(
            prefix,
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: titleColor,
              fontSize: fontSize,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
            ),
          ),
        ),
        Flexible(
          child: iconAndFile,
        ),
      ],
    );
  }
}

class _ToolChangeFileLinkText extends StatelessWidget {
  const _ToolChangeFileLinkText({
    required this.link,
    required this.displayText,
    required this.color,
    required this.fontSize,
    required this.onShowArtifactInReview,
    required this.onOpenArtifact,
  });

  final ArtifactFileLink link;
  final String displayText;
  final Color color;
  final double fontSize;
  final ValueChanged<String> onShowArtifactInReview;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: () => onShowArtifactInReview(link.reviewPath),
      onSecondaryTapDown: (details) => showArtifactLinkMenu(
        context,
        details.globalPosition,
        link,
        onOpenArtifact,
      ),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: Tooltip(
          message: link.reviewPath,
          child: Text(
            displayText,
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: color,
              fontSize: fontSize,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
              decoration: TextDecoration.underline,
              decorationColor: color,
            ),
          ),
        ),
      ),
    );
  }
}

String _stripFileLanguagePrefix(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return trimmed;
  }
  return trimmed.replaceFirst(
    RegExp(r'^[A-Za-z][A-Za-z0-9+#.+-]*:\s+(?=\S)'),
    '',
  );
}

class _ToolIcon extends StatelessWidget {
  const _ToolIcon({
    required this.tool,
    required this.color,
  });

  final RuntimeTool tool;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final label = simplifyToolName(tool.name);
    return Tooltip(
      message: label,
      child: Icon(
        toolIcon(tool.name, tool.input),
        size: 12,
        color: color,
      ),
    );
  }
}

class _ToolStopButton extends StatelessWidget {
  const _ToolStopButton({required this.onStop});

  final VoidCallback onStop;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: 'Stop current turn',
      child: InkResponse(
        onTap: onStop,
        radius: 10,
        borderRadius: BorderRadius.circular(999),
        child: const SizedBox(
          width: 18,
          height: 18,
          child: Icon(
            Icons.stop_rounded,
            size: 11,
            color: tcRed,
          ),
        ),
      ),
    );
  }
}

String _compactToolStatusText(String statusText) {
  final trimmed = statusText.trim();
  final normalized = trimmed.toLowerCase();
  if (normalized == 'success' ||
      normalized == 'succeeded' ||
      normalized == 'successful' ||
      normalized == 'fail' ||
      normalized == 'failed' ||
      normalized == 'failure') {
    return '';
  }
  return trimmed;
}

class _ToolStatusIndicator extends StatelessWidget {
  const _ToolStatusIndicator({
    super.key,
    required this.text,
    required this.success,
    required this.color,
  });

  final String text;
  final bool success;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final label = success ? successStatusMeta(text) : text;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (success)
          const Icon(
            Icons.check_rounded,
            size: 11,
            color: tcGreen,
          ),
        if (label.isNotEmpty) ...[
          if (success) const SizedBox(width: 4),
          !success && label == 'running'
              ? _RunningToolRevealText(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: responsiveToolCallFontSize(context),
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                )
              : Text(
                  label,
                  maxLines: 1,
                  softWrap: false,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: success ? tcMuted : color,
                    fontSize: responsiveToolCallFontSize(context),
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                ),
        ],
      ],
    );
  }
}

class _ToolDeltaChip extends StatelessWidget {
  const _ToolDeltaChip({required this.value, required this.color});

  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      value,
      style: TextStyle(
        color: color,
        fontSize: responsiveToolCallFontSize(context),
        fontWeight: tcAppFontWeight,
      ),
    );
  }
}

/// Compact inline pill that summarises a single tool call. Several of these
/// are laid out side-by-side inside a [Wrap] by [_TurnActivityChips] so that a
/// run of tool calls reads as one grouped line instead of stacked rows.
class _ToolChip extends StatelessWidget {
  const _ToolChip({
    required this.tool,
    required this.titleColor,
    this.maxWidth,
  });

  final RuntimeTool tool;
  final Color titleColor;
  final double? maxWidth;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final summary = buildToolLineSummary(tool);
    final fontSize = responsiveToolCallFontSize(context);
    final label = _toolChipLabel(summary);
    // File-targeted tools (read/write/edit/create/update/search) prefix the
    // filename with a per-extension file icon so a glance identifies the file
    // type (e.g. the Dart leaf for foo.dart, the Markdown leaf for README.md).
    final fileIconPrefix = _ToolFileIconPrefix.from(tool: tool);
    // In compact mode, split the chip label into an action verb and a filename
    // so the file-type icon renders between them (e.g. "read [icon] file.dart").
    final labelParts = _splitChipLabel(label);
    final labelWidget = tool.running
        ? _RunningToolRevealText(
            label,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              fontSize: fontSize,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
            ),
          )
        : Text(
            label,
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: titleColor,
              fontSize: fontSize,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
            ),
          );

    final fileIconWidget = fileIconPrefix != null
        ? _FileIconInLabel(
            prefix: fileIconPrefix,
            actionPrefix: labelParts.actionPrefix,
            fileName: labelParts.fileName,
            style: TextStyle(
              color: titleColor,
              fontSize: fontSize,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
            ),
            running: tool.running,
          )
        : null;

    final core = Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: palette.muted.withValues(alpha: 0.10),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _ToolIcon(tool: tool, color: titleColor),
          const SizedBox(width: 5),
          if (fileIconWidget != null)
            fileIconWidget
          else ...[
            Flexible(
              child: labelWidget,
            ),
          ],
          if (summary.added > 0) ...[
            const SizedBox(width: 5),
            _ToolDeltaChip(value: '+${summary.added}', color: tcGreen),
          ],
          if (summary.removed > 0) ...[
            const SizedBox(width: 3),
            _ToolDeltaChip(value: '-${summary.removed}', color: tcRed),
          ],
        ],
      ),
    );
    final constrainedCore = maxWidth == null
        ? core
        : ConstrainedBox(
            constraints: BoxConstraints(maxWidth: maxWidth!),
            child: core,
          );
    return Tooltip(message: summary.title, child: constrainedCore);
  }
}

/// Holds the split parts of a compact chip label.
class _ChipLabelParts {
  const _ChipLabelParts({required this.actionPrefix, required this.fileName});
  final String actionPrefix;
  final String fileName;
}

/// Splits a chip label like "read file.dart" into its action verb prefix and
/// the filename component.
_ChipLabelParts _splitChipLabel(String label) {
  final trimmed = label.trim();
  if (trimmed.isEmpty) {
    return const _ChipLabelParts(actionPrefix: '', fileName: '');
  }

  // Extract the file basename if present (last path component after space or slash).
  String fileName = '';
  String actionPrefix = '';

  // Check if title has a slash-separated path component (e.g., "read src/file.dart").
  final lastSlash = trimmed.lastIndexOf('/');
  if (lastSlash >= 0 && lastSlash < trimmed.length - 1) {
    final afterSlash = trimmed.substring(lastSlash + 1);
    final spaceIndex = afterSlash.indexOf(' ');
    if (spaceIndex < 0) {
      // All text after slash is the filename.
      fileName = afterSlash;
      actionPrefix =
          lastSlash > 0 ? trimmed.substring(0, lastSlash).trimRight() : '';
    } else {
      fileName = afterSlash.substring(0, spaceIndex);
      actionPrefix =
          lastSlash > 0 ? trimmed.substring(0, lastSlash).trimRight() : '';
    }
  } else {
    // No slash — check for space-separated action + filename.
    final spaceIndex = trimmed.indexOf(' ');
    if (spaceIndex > 0) {
      final tail = trimmed.substring(spaceIndex + 1);
      // Check if tail looks like a filename (no spaces, or only one space-separated token).
      final secondSpace = tail.indexOf(' ');
      if (secondSpace < 0) {
        fileName = tail;
        actionPrefix = trimmed.substring(0, spaceIndex);
      }
    }
  }

  // If we couldn't extract a filename, treat the whole label as the action prefix.
  if (fileName.isEmpty) {
    fileName = '';
    actionPrefix = trimmed;
  }

  return _ChipLabelParts(actionPrefix: actionPrefix, fileName: fileName);
}

/// Renders the action verb, file icon, and filename as a single row so the
/// file icon appears between the verb and the filename (e.g. "read [icon] file.dart").
class _FileIconInLabel extends StatelessWidget {
  const _FileIconInLabel({
    required this.prefix,
    required this.actionPrefix,
    required this.fileName,
    required this.style,
    required this.running,
  });

  final _ToolFileIconPrefix prefix;
  final String actionPrefix;
  final String fileName;
  final TextStyle style;
  final bool running;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (actionPrefix.isNotEmpty) ...[
          Flexible(
            child: running
                ? _RunningToolRevealText(
                    actionPrefix,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: style,
                  )
                : Text(
                    actionPrefix,
                    maxLines: 1,
                    softWrap: false,
                    overflow: TextOverflow.ellipsis,
                    style: style,
                  ),
          ),
        ],
        if (actionPrefix.isNotEmpty) const SizedBox(width: 4),
        prefix,
        if (fileName.isNotEmpty) const SizedBox(width: 4),
        if (fileName.isNotEmpty)
          Flexible(
            child: running
                ? _RunningToolRevealText(
                    fileName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: style,
                  )
                : Text(
                    fileName,
                    maxLines: 1,
                    softWrap: false,
                    overflow: TextOverflow.ellipsis,
                    style: style,
                  ),
          ),
      ],
    );
  }
}

/// Renders the per-extension file icon (e.g. Dart, Markdown, TypeScript leaf)
/// that prefixes the filename inside a [_ToolChip] for file-targeted tools.
///
/// Returns null for tools that don't target a specific file (e.g. terminal
/// runs, MCP tools without a path), so the chip omits the prefix entirely.
class _ToolFileIconPrefix extends StatelessWidget {
  const _ToolFileIconPrefix({required this.fileName});

  final String fileName;

  /// Resolves the prefix for a tool, or null when the tool isn't a
  /// file-targeted operation or has no extractable filename.
  static _ToolFileIconPrefix? from({required RuntimeTool tool}) {
    final simple = simplifyToolName(tool.name);
    final isFileTargeted = simple == 'read' ||
        simple == 'edit' ||
        simple == 'write' ||
        simple == 'create' ||
        simple == 'update' ||
        simple == 'search';
    if (!isFileTargeted) {
      return null;
    }
    final summary = buildToolLineSummary(tool);
    final path = summary.filePath.trim();
    if (path.isEmpty) {
      return null;
    }
    final name = basenamePath(path);
    if (name.isEmpty) {
      return null;
    }
    return _ToolFileIconPrefix(fileName: name);
  }

  @override
  Widget build(BuildContext context) {
    final icon = getFileIcon(fileName);
    return icon.toIcon(size: 12);
  }
}

/// Shortens a [ToolLineSummary] title to a chip-friendly label.
///
/// File-change titles like "Editing src/foo/bar.dart" collapse to their
/// basename ("edit bar.dart"); other verbs are trimmed to their first couple of
/// words so the chip stays narrow inside the grouped [Wrap].
String _toolChipLabel(ToolLineSummary summary) {
  var title = summary.title.trim();
  if (title.isEmpty) {
    return summary.filePath.trim().isEmpty
        ? 'tool'
        : basenamePath(summary.filePath);
  }
  // Replace a leading verbose verb (e.g. "Editing", "reading") with a compact
  // imperative form so all chips read consistently.
  final lower = title.toLowerCase();
  final verbReplacements = <String, String>{
    'editing': 'edit',
    'edited': 'edit',
    'reading': 'read',
    'read ': 'read ',
    'writing': 'write',
    'wrote': 'write',
    'creating': 'create',
    'created': 'create',
    'updating': 'update',
    'updated': 'update',
    'running': 'run',
    'searching': 'search',
  };
  for (final entry in verbReplacements.entries) {
    if (lower.startsWith(entry.key)) {
      title = '${entry.value}${title.substring(entry.key.length)}';
      break;
    }
  }
  // If the title still carries a path, prefer the basename for chip width.
  final slashIndex = title.lastIndexOf('/');
  if (slashIndex >= 0 && slashIndex < title.length - 1) {
    final tail = title.substring(slashIndex + 1);
    // Preserve any verb prefix preceding the path (e.g. "edit foo.dart").
    final spaceIndex = title.indexOf(' ');
    final prefix = spaceIndex >= 0 && spaceIndex < slashIndex
        ? title.substring(0, spaceIndex + 1)
        : '';
    title = '$prefix$tail';
  }
  // Clamp to a reasonable chip width: at most three whitespace-separated tokens.
  final tokens =
      title.split(RegExp(r'\s+')).where((token) => token.isNotEmpty).toList();
  if (tokens.length > 3) {
    title = '${tokens.take(3).join(' ')}…';
  }
  return title.trim().isEmpty ? 'tool' : title.trim();
}
