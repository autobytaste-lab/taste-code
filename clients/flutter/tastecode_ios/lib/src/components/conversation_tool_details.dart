// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../main.dart';

class _RunToolShellDetail extends StatelessWidget {
  const _RunToolShellDetail({required this.tool});

  final RuntimeTool tool;

  @override
  Widget build(BuildContext context) {
    final command = _toolCommand(tool.input).trim();
    final output = terminalToolDisplayOutput(tool).trimRight();
    final exitText = toolLineStatusText(tool);
    final failed = toolLineFailed(tool);
    final title = command.isNotEmpty ? command : toolTitle(tool);
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: _terminalBackground,
        borderRadius: BorderRadius.circular(10),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: double.infinity,
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
            color: _terminalPaneBackground.withValues(alpha: 0.7),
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
                      color: _terminalText.withValues(alpha: 0.82),
                      fontSize: _responsiveToolCallFontSize(context),
                      fontFamily: 'monospace',
                    ),
                  ),
                ),
                if (exitText.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Text(
                    exitText,
                    style: TextStyle(
                      color: failed ? _red : _green,
                      fontSize: _responsiveToolCallFontSize(context) - 1,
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
      color: _terminalText,
      fontSize: _responsiveToolCallDetailFontSize(context),
      height: 1.32,
      fontFamily: 'monospace',
      fontWeight: _appFontWeight,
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
        style: TextStyle(color: _terminalAccent),
      ));
      spans.addAll(ansiTextSpans(
        line.substring(math.min(2, line.length)),
        fallbackColor: _terminalText,
      ));
    } else if (cleanLine == 'No output yet…' || cleanLine == 'No output') {
      spans.add(TextSpan(
        text: cleanLine,
        style: TextStyle(color: _muted.withValues(alpha: 0.78)),
      ));
    } else {
      spans.addAll(ansiTextSpans(line, fallbackColor: _terminalText));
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
    final imageRefs = _toolImageAssetRefs(
      [tool],
      workspacePath: workspacePath,
    );
    final details = buildToolFriendlyDetails(tool)
        .map((detail) => ToolFriendlyDetail(
              label: detail.label,
              value: previewText(detail.value, max: 260),
              isError: detail.isError,
            ))
        .where((detail) => detail.value.trim().isNotEmpty)
        .where((detail) =>
            imageRefs.isEmpty || detail.label.trim().toLowerCase() != 'result')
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
          if (imageRefs.isNotEmpty) ...[
            _ToolImageAssetsPreview(
              imageRefs: imageRefs,
              runtimeBaseUrl: runtimeBaseUrl,
              onOpenArtifact: onOpenArtifact,
            ),
            const SizedBox(height: 8),
          ],
          if (patchLines.isNotEmpty) ...[
            for (final line in patchLines) _PatchPreviewLine(line: line),
            const SizedBox(height: 8),
          ],
          for (final detail in details)
            _ShortDetailLine(
              label: detail.label,
              value: detail.value,
              color: detail.isError ? _red : _muted,
            ),
          if (showArtifactLink)
            Align(
              alignment: Alignment.centerRight,
              child: _InlineArtifactFileLink(
                link: ArtifactFileLink.fromPath(
                  summary.filePath,
                  workspacePath,
                ),
                onShowArtifactInReview: onShowArtifactInReview,
                onOpenBrowserTarget: onOpenBrowserTarget,
                onOpenArtifact: onOpenArtifact,
                fontSize: _responsiveToolCallFontSize(context),
              ),
            ),
        ],
      ),
    );
  }
}

class _ToolImageAssetRef {
  const _ToolImageAssetRef({
    required this.path,
    required this.url,
  });

  final String path;
  final String url;
}

List<_ToolImageAssetRef> _toolImageAssetRefs(
  Iterable<RuntimeTool> tools, {
  String workspacePath = '',
}) {
  final refs = <_ToolImageAssetRef>[];
  final seen = <String>{};

  void addRef(String rawPath, String rawUrl) {
    final path = rawPath.trim();
    final url = rawUrl.trim();
    if (isHttpUrl(path)) {
      final key = path;
      if (seen.add(key)) {
        refs.add(_ToolImageAssetRef(path: '', url: path));
      }
      return;
    }
    final pathUri = Uri.tryParse(path);
    if (pathUri != null && pathUri.scheme.toLowerCase() == 'file') {
      final filePath = pathUri.toFilePath();
      final key = filePath;
      if (key.isNotEmpty && seen.add(key)) {
        refs.add(_ToolImageAssetRef(path: filePath, url: url));
      }
      return;
    }
    final resolvedPath =
        path.isEmpty ? '' : artifactAbsolutePath(path, workspacePath);
    final key = resolvedPath.isNotEmpty ? resolvedPath : url;
    if (key.isEmpty || !seen.add(key)) {
      return;
    }
    refs.add(_ToolImageAssetRef(path: resolvedPath, url: url));
  }

  for (final tool in tools) {
    final count = math.max(tool.imagePaths.length, tool.imageUrls.length);
    for (var index = 0; index < count; index++) {
      final path =
          index < tool.imagePaths.length ? tool.imagePaths[index].trim() : '';
      final url =
          index < tool.imageUrls.length ? tool.imageUrls[index].trim() : '';
      addRef(path, url);
    }
    for (final path in [
      ...extractToolPaths(tool.output),
      ...extractToolPaths(tool.input),
    ]) {
      if (isImageAttachmentPath(path)) {
        addRef(path, '');
      }
    }
  }
  return refs;
}

class _ToolImageAssetsPreview extends StatelessWidget {
  const _ToolImageAssetsPreview({
    required this.imageRefs,
    required this.runtimeBaseUrl,
    required this.onOpenArtifact,
    this.compact = false,
  });

  final List<_ToolImageAssetRef> imageRefs;
  final String runtimeBaseUrl;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final refs = imageRefs
        .where((ref) => ref.path.trim().isNotEmpty || ref.url.trim().isNotEmpty)
        .toList(growable: false);
    if (refs.isEmpty) {
      return const SizedBox.shrink();
    }
    if (compact) {
      return SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (var index = 0; index < refs.length; index++) ...[
              _ToolImageAssetCard(
                imageRef: refs[index],
                runtimeBaseUrl: runtimeBaseUrl,
                compact: true,
                onOpenArtifact: onOpenArtifact,
              ),
              if (index != refs.length - 1) const SizedBox(width: 8),
            ],
          ],
        ),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (var index = 0; index < refs.length; index++) ...[
          _ToolImageAssetCard(
            imageRef: refs[index],
            runtimeBaseUrl: runtimeBaseUrl,
            onOpenArtifact: onOpenArtifact,
          ),
          if (index != refs.length - 1) const SizedBox(height: 8),
        ],
      ],
    );
  }
}

class _ToolImageAssetCard extends StatelessWidget {
  const _ToolImageAssetCard({
    required this.imageRef,
    required this.runtimeBaseUrl,
    required this.onOpenArtifact,
    this.labelOverride,
    this.compact = false,
  });

  final _ToolImageAssetRef imageRef;
  final String runtimeBaseUrl;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final String? labelOverride;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final path = imageRef.path.trim();
    final file = !kIsWeb && path.isNotEmpty ? io.File(path) : null;
    final exists = file?.existsSync() ?? false;
    final imageUrl = _resolvedRuntimeImageUrl(imageRef.url, runtimeBaseUrl);
    final label = _firstNonEmpty([
      labelOverride ?? '',
      _toolImageAssetLabel(imageRef),
    ]);
    final previewHeight = compact ? 96.0 : 220.0;
    final fallback = _ToolImageAssetFallback(
      label: label,
      height: compact ? 96.0 : 120.0,
    );
    Widget preview;
    if (exists && file != null) {
      preview = Image.file(
        file,
        width: double.infinity,
        height: previewHeight,
        fit: compact ? BoxFit.cover : BoxFit.contain,
        errorBuilder: (context, error, stackTrace) => fallback,
      );
    } else if (imageUrl.isNotEmpty) {
      preview = Image.network(
        imageUrl,
        width: double.infinity,
        height: previewHeight,
        fit: compact ? BoxFit.cover : BoxFit.contain,
        errorBuilder: (context, error, stackTrace) => fallback,
      );
    } else {
      preview = fallback;
    }
    return Container(
      width: compact ? 176 : double.infinity,
      constraints: compact ? null : const BoxConstraints(maxWidth: 420),
      decoration: BoxDecoration(
        color: const Color(0x14000000),
        border: Border.all(color: _line.withValues(alpha: 0.7)),
        borderRadius: BorderRadius.circular(compact ? 8 : 12),
      ),
      clipBehavior: Clip.antiAlias,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          InkWell(
            onTap: exists
                ? () => onOpenArtifact(path, ArtifactOpenAction.finder)
                : null,
            child: preview,
          ),
          Container(
            width: double.infinity,
            padding: EdgeInsets.symmetric(
              horizontal: compact ? 8 : 10,
              vertical: compact ? 6 : 8,
            ),
            decoration: const BoxDecoration(
              border: Border(top: BorderSide(color: _line)),
            ),
            child: Row(
              children: [
                const Icon(Icons.image_outlined, size: 15, color: _yellow),
                const SizedBox(width: 6),
                Expanded(
                  child: SelectableText(
                    label,
                    maxLines: 1,
                    style: TextStyle(
                      color: _muted,
                      fontSize: _responsiveToolCallDetailFontSize(context),
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
                if (!compact && exists) ...[
                  const SizedBox(width: 6),
                  TextButton.icon(
                    onPressed: () => onOpenArtifact(
                      path,
                      ArtifactOpenAction.finder,
                    ),
                    icon: const Icon(Icons.folder_open_outlined, size: 14),
                    label: Text(
                      'Reveal',
                      style: TextStyle(
                        fontSize: _responsiveToolCallDetailFontSize(context),
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _ToolImageAssetFallback extends StatelessWidget {
  const _ToolImageAssetFallback({
    required this.label,
    required this.height,
  });

  final String label;
  final double height;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      height: height,
      alignment: Alignment.center,
      color: _terminalBackground,
      padding: const EdgeInsets.all(12),
      child: Text(
        'Image asset: $label',
        textAlign: TextAlign.center,
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: _muted,
          fontSize: _responsiveToolCallDetailFontSize(context),
          fontWeight: _appFontWeight,
        ),
      ),
    );
  }
}

String _toolImageAssetLabel(_ToolImageAssetRef ref) {
  final path = ref.path.trim();
  if (path.isNotEmpty) {
    final name = path.split(RegExp(r'[\\/]')).last;
    return name.isEmpty ? path : name;
  }
  final urlName = _imageUrlBasename(ref.url);
  return urlName.isEmpty ? ref.url.trim() : urlName;
}

String _imageUrlBasename(String rawUrl) {
  final value = rawUrl.trim();
  if (value.isEmpty) {
    return '';
  }
  final uri = Uri.tryParse(value);
  if (uri == null) {
    return '';
  }
  final segments = uri.pathSegments;
  return segments.isEmpty ? '' : segments.last;
}

String _resolvedRuntimeImageUrl(String rawUrl, String runtimeBaseUrl) {
  final value = rawUrl.trim();
  if (value.isEmpty) {
    return '';
  }
  final uri = Uri.tryParse(value);
  if (uri != null && uri.hasScheme) {
    return uri.toString();
  }
  final base = Uri.tryParse(runtimeBaseUrl.trim().isEmpty
      ? _defaultApiBaseUrl
      : runtimeBaseUrl.trim());
  if (base == null || !base.hasScheme) {
    return '';
  }
  return base.resolve(value).toString();
}

class _PatchPreviewLine extends StatelessWidget {
  const _PatchPreviewLine({required this.line});

  final String line;

  @override
  Widget build(BuildContext context) {
    final added = line.startsWith('+');
    final removed = line.startsWith('-');
    final color = added
        ? _green
        : removed
            ? _red
            : _muted;
    final background = added
        ? const Color(0x1c83d982)
        : removed
            ? const Color(0x22ff6b8a)
            : Colors.transparent;
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 2),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      decoration: added || removed
          ? BoxDecoration(
              color: background,
              borderRadius: BorderRadius.circular(5),
            )
          : null,
      child: Text(
        line,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: _responsiveToolCallDetailFontSize(context),
          height: 1.25,
          fontFamily: 'monospace',
          fontWeight: added || removed ? _appFontWeight : _appFontWeight,
        ),
      ),
    );
  }
}

class _ShortDetailLine extends StatelessWidget {
  const _ShortDetailLine({
    required this.label,
    required this.value,
    this.color = _muted,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 64,
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: _muted,
                fontSize: _responsiveToolCallFontSize(context),
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: SelectableText(
              value,
              maxLines: 3,
              style: TextStyle(
                color: color,
                fontSize: _responsiveToolCallDetailFontSize(context),
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ],
      ),
    );
  }
}
