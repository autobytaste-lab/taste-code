// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../tastecode_ui.dart';

class _RunToolShellDetail extends StatelessWidget {
  const _RunToolShellDetail({required this.tool});

  final RuntimeTool tool;

  @override
  Widget build(BuildContext context) {
    final command = toolCommand(tool.input).trim();
    final output = terminalToolDisplayOutput(tool).trimRight();
    final exitText = toolLineStatusText(tool);
    final failed = toolLineFailed(tool);
    final title = command.isNotEmpty ? command : toolTitle(tool);
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(10),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: double.infinity,
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
            color: Colors.transparent,
            child: Row(
              children: [
                const _ShellWindowDot(color: Color(0xffff6b8a)),
                const SizedBox(width: 5),
                const _ShellWindowDot(color: Color(0xfff0d35a)),
                const SizedBox(width: 5),
                const _ShellWindowDot(color: Color(0xff83d982)),
                const SizedBox(width: 9),
                Expanded(
                  child: Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: tcTerminalText.withValues(alpha: 0.82),
                      fontSize: responsiveToolCallFontSize(context),
                      fontFamily: 'monospace',
                    ),
                  ),
                ),
                if (exitText.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Text(
                    exitText,
                    style: TextStyle(
                      color: failed ? tcMuted : tcGreen,
                      fontSize: responsiveToolCallFontSize(context) - 1,
                      fontFamily: 'monospace',
                    ),
                  ),
                ],
              ],
            ),
          ),
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 280),
            child: SingleChildScrollView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: _RunToolShellTranscript(
                  command: command,
                  output: output,
                  running: tool.running,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

Widget _buildFileLink({
  required String filePath,
  required List<ReviewDiffFile> diffFiles,
  required String workspacePath,
  required double fontSize,
  required ValueChanged<String> onShowArtifactInReview,
  required ValueChanged<String> onOpenBrowserTarget,
  required Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact,
}) {
  final linkedFile = diffFiles.firstWhere(
    (f) => f.path == filePath,
    orElse: () => ReviewDiffFile(
      path: filePath,
      added: 0,
      removed: 0,
      lines: const [],
    ),
  );
  final isEdited = linkedFile.added > 0 && linkedFile.removed > 0;
  final linkColor = isEdited ? tcYellow : tcChatAccentBlue;
  return _InlineArtifactFileLink(
    link: ArtifactFileLink.fromPath(filePath, workspacePath),
    onShowArtifactInReview: onShowArtifactInReview,
    onOpenBrowserTarget: onOpenBrowserTarget,
    onOpenArtifact: onOpenArtifact,
    color: linkColor,
    fontSize: fontSize,
  );
}

class _ShellWindowDot extends StatelessWidget {
  const _ShellWindowDot({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 8,
      height: 8,
      decoration: BoxDecoration(color: color, shape: BoxShape.circle),
    );
  }
}

class _RunToolShellTranscript extends StatelessWidget {
  const _RunToolShellTranscript({
    required this.command,
    required this.output,
    required this.running,
  });

  final String command;
  final String output;
  final bool running;

  @override
  Widget build(BuildContext context) {
    final text = _runToolShellText(
      command: command,
      output: output,
      running: running,
    );
    final baseStyle = TextStyle(
      color: tcTerminalText,
      fontSize: responsiveToolCallDetailFontSize(context),
      height: 1.32,
      fontFamily: 'monospace',
      fontWeight: tcAppFontWeight,
    );
    return SelectableText.rich(
      TextSpan(
        style: baseStyle,
        children: _shellTranscriptSpans(text),
      ),
    );
  }
}

List<TextSpan> _shellTranscriptSpans(String text) {
  final spans = <TextSpan>[];
  final normalized = text.replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  final lines = normalized.split('\n');
  for (var index = 0; index < lines.length; index += 1) {
    final line = lines[index];
    final cleanLine = stripAnsiCodes(line);
    if (cleanLine.startsWith(r'$ ')) {
      spans.add(const TextSpan(
        text: r'$ ',
        style: TextStyle(color: tcTerminalAccent),
      ));
      spans.addAll(ansiTextSpans(
        line.substring(math.min(2, line.length)),
        fallbackColor: tcTerminalText,
      ));
    } else if (cleanLine == 'No output yet…' || cleanLine == 'No output') {
      spans.add(TextSpan(
        text: cleanLine,
        style: TextStyle(color: tcTerminalText.withValues(alpha: 0.62)),
      ));
    } else {
      spans.addAll(ansiTextSpans(line, fallbackColor: tcTerminalText));
    }
    if (index != lines.length - 1) {
      spans.add(const TextSpan(text: '\n'));
    }
  }
  return spans;
}

String _runToolShellText({
  required String command,
  required String output,
  bool running = false,
}) {
  final buffer = StringBuffer();
  if (command.trim().isNotEmpty) {
    buffer.writeln('\$ ${command.trim()}');
  }
  if (output.trim().isNotEmpty) {
    if (buffer.isNotEmpty) {
      buffer.writeln();
    }
    buffer.write(output.trimRight());
  }
  if (buffer.isEmpty) {
    return running ? 'No output yet…' : 'No output';
  }
  return buffer.toString();
}

class _CompactToolDetail extends StatelessWidget {
  const _CompactToolDetail({
    required this.tool,
    required this.summary,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final RuntimeTool tool;
  final ToolLineSummary summary;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    final rawDiff = extractToolRawDiff(tool, workspacePath: workspacePath);
    final diffFiles = parseReviewDiffFiles(rawDiff).take(3).toList();
    final hasDiffPreview = diffFiles.isNotEmpty;
    final details = humanReadableToolDetails(tool)
        .where((detail) =>
            !hasDiffPreview ||
            !const {'content', 'old string', 'new string', 'patch'}
                .contains(detail.label.trim().toLowerCase()))
        .map((detail) => ToolFriendlyDetail(
              label: detail.label,
              value: previewText(detail.value, max: 260),
              isError: detail.isError,
            ))
        .where((detail) => detail.value.trim().isNotEmpty)
        .take(6)
        .toList();
    final patchLines = extractToolPatchPreviewLines(tool).take(8).toList();
    final showArtifactLink = summary.filePath.isNotEmpty;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(8, 6, 8, 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (hasDiffPreview) ...[
            _ToolCodeChangesPreview(diffFiles: diffFiles),
            const SizedBox(height: 8),
          ],
          if (!hasDiffPreview && patchLines.isNotEmpty) ...[
            for (final line in patchLines) _PatchPreviewLine(line: line),
            const SizedBox(height: 8),
          ],
          for (final detail in details)
            _ShortDetailLine(
              label: detail.label,
              value: detail.value,
              color: tcMuted,
            ),
          if (showArtifactLink)
            Align(
              alignment: Alignment.centerRight,
              child: _buildFileLink(
                filePath: summary.filePath,
                diffFiles: diffFiles,
                workspacePath: workspacePath,
                fontSize: responsiveToolCallFontSize(context),
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenBrowserTarget: onOpenBrowserTarget,
                onOpenArtifact: onOpenArtifact,
              ),
            ),
        ],
      ),
    );
  }
}

class _ToolCodeChangesPreview extends StatelessWidget {
  const _ToolCodeChangesPreview({required this.diffFiles});

  final List<ReviewDiffFile> diffFiles;

  @override
  Widget build(BuildContext context) {
    final displayedFiles = diffFiles.take(3).toList();
    final totalAdded = diffFiles.fold<int>(0, (sum, file) => sum + file.added);
    final totalRemoved =
        diffFiles.fold<int>(0, (sum, file) => sum + file.removed);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(8),
      decoration: BoxDecoration(
        color: Colors.transparent,
        borderRadius: BorderRadius.circular(9),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.72)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.difference_outlined,
                  size: 14, color: context.tcPalette.text),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  'Code changes',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: tcAppStrongFontWeight,
                  ),
                ),
              ),
              Text(
                '${diffFiles.length} ${diffFiles.length == 1 ? 'file' : 'files'}',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
              const SizedBox(width: 8),
              Text(
                '+$totalAdded',
                style: const TextStyle(
                  color: tcGreen,
                  fontSize: 11,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
              const SizedBox(width: 4),
              Text(
                '-$totalRemoved',
                style: const TextStyle(
                  color: tcRed,
                  fontSize: 11,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          for (var index = 0; index < displayedFiles.length; index++) ...[
            _ToolDiffFilePreview(file: displayedFiles[index]),
            if (index != displayedFiles.length - 1) const SizedBox(height: 8),
          ],
          if (diffFiles.length > displayedFiles.length) ...[
            const SizedBox(height: 7),
            Text(
              '+${diffFiles.length - displayedFiles.length} more changed ${diffFiles.length - displayedFiles.length == 1 ? 'file' : 'files'}',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
            ),
          ],
        ],
      ),
    );
  }
}

class _ToolDiffFilePreview extends StatelessWidget {
  const _ToolDiffFilePreview({required this.file});

  final ReviewDiffFile file;

  @override
  Widget build(BuildContext context) {
    final lines = file.lines.take(18).toList();
    final isEdited = file.added > 0 && file.removed > 0;
    final fileNameColor = isEdited ? tcYellow : tcChatAccentBlue;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                file.path,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: fileNameColor,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            const SizedBox(width: 8),
            Text(
              '+${file.added}',
              style: const TextStyle(
                color: tcGreen,
                fontSize: 11,
                fontWeight: tcAppStrongFontWeight,
              ),
            ),
            const SizedBox(width: 4),
            Text(
              '-${file.removed}',
              style: const TextStyle(
                color: tcRed,
                fontSize: 11,
                fontWeight: tcAppStrongFontWeight,
              ),
            ),
          ],
        ),
        const SizedBox(height: 6),
        _DiffCodeBlock(lines: lines, transparentBackground: true),
        if (file.lines.length > lines.length) ...[
          const SizedBox(height: 5),
          Text(
            '${file.lines.length - lines.length} more diff ${file.lines.length - lines.length == 1 ? 'line' : 'lines'}',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
          ),
        ],
      ],
    );
  }
}
