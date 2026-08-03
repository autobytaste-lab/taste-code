// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _MarkdownArtifactHeader extends StatelessWidget {
  const _MarkdownArtifactHeader({required this.tab});

  final _MarkdownArtifactTab tab;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(Icons.description_outlined,
            size: 16, color: context.tcPalette.text),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.reviewPath,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: 13,
            ),
          ),
        ),
      ],
    );
  }
}

class _FileViewerArtifactHeader extends StatelessWidget {
  const _FileViewerArtifactHeader({required this.tab});

  final _FileViewerArtifactTab tab;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        getFileIcon(tab.reviewPath).toIconWithLanguage(
          size: 16,
          language: getLanguageForExtension(tab.reviewPath),
          languageColor: context.tcPalette.muted,
          fontSize: 10,
        ),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.reviewPath,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: 13,
            ),
          ),
        ),
      ],
    );
  }
}

class _EmptyRightPanelTabsView extends StatelessWidget {
  const _EmptyRightPanelTabsView();

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Text(
          'No tabs open. Use + to reopen Todo or Review.',
          textAlign: TextAlign.center,
          style: TextStyle(color: context.tcPalette.muted, height: 1.35),
        ),
      ),
    );
  }
}

class _MarkdownArtifactView extends StatefulWidget {
  const _MarkdownArtifactView({
    required this.tab,
    required this.onRead,
  });

  final _MarkdownArtifactTab tab;
  final Future<String> Function(_MarkdownArtifactTab tab) onRead;

  @override
  State<_MarkdownArtifactView> createState() => _MarkdownArtifactViewState();
}

class _MarkdownArtifactViewState extends State<_MarkdownArtifactView> {
  late Future<String> _content;

  @override
  void initState() {
    super.initState();
    _content = _readMarkdownFile();
  }

  @override
  void didUpdateWidget(covariant _MarkdownArtifactView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.tab.absolutePath != widget.tab.absolutePath) {
      _content = _readMarkdownFile();
    }
  }

  Future<String> _readMarkdownFile() async {
    return widget.onRead(widget.tab);
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<String>(
      future: _content,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return const Center(
            child: SizedBox(
              width: 22,
              height: 22,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          );
        }
        if (snapshot.hasError) {
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: Text(
                'Could not read ${widget.tab.reviewPath}: ${snapshot.error}',
                textAlign: TextAlign.center,
                style: const TextStyle(color: tcRed, height: 1.35),
              ),
            ),
          );
        }
        final data = snapshot.data ?? '';
        if (data.trim().isEmpty) {
          return Center(
            child: Text(
              '${widget.tab.reviewPath} is empty.',
              style: TextStyle(color: context.tcPalette.muted),
            ),
          );
        }
        return _MarkdownArtifactDocument(data: data);
      },
    );
  }
}

class _MarkdownArtifactDocument extends StatefulWidget {
  const _MarkdownArtifactDocument({required this.data});

  final String data;

  @override
  State<_MarkdownArtifactDocument> createState() =>
      _MarkdownArtifactDocumentState();
}

class _MarkdownArtifactDocumentState extends State<_MarkdownArtifactDocument> {
  final _scrollController = ScrollController();

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final blocks = _splitMarkdownArtifactBlocks(widget.data);
    final styleSheet = _assistantMarkdownStyleSheet(
      context,
      TextStyle(
        color: context.tcPalette.text,
        height: 1.5,
        fontSize: 13,
      ),
    );
    final visibleBlocks = blocks
        .where((block) => block.isMermaid || block.content.trim().isNotEmpty)
        .toList(growable: false);
    return Scrollbar(
      controller: _scrollController,
      child: ListView.builder(
        controller: _scrollController,
        primary: false,
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 28),
        itemCount: visibleBlocks.length,
        itemBuilder: (context, index) {
          final block = visibleBlocks[index];
          if (block.isMermaid) {
            return _MermaidDiagramCard(source: block.content);
          }
          return MarkdownBody(
            data: block.content,
            selectable: true,
            softLineBreak: true,
            fitContent: false,
            styleSheet: styleSheet,
            syntaxHighlighter:
                _TasteCodeMarkdownSyntaxHighlighter(context.tcPalette),
            onTapLink: (_, href, __) => _copyMarkdownHref(href),
          );
        },
      ),
    );
  }
}

class _MarkdownArtifactBlock {
  const _MarkdownArtifactBlock({
    required this.content,
    required this.isMermaid,
  });

  final String content;
  final bool isMermaid;
}

List<_MarkdownArtifactBlock> _splitMarkdownArtifactBlocks(String data) {
  final blocks = <_MarkdownArtifactBlock>[];
  final buffer = StringBuffer();
  final mermaid = StringBuffer();
  var inFence = false;
  var mermaidFence = false;
  var fenceMarker = '';

  void flushMarkdown() {
    final text = buffer.toString();
    if (text.trim().isNotEmpty) {
      blocks.add(_MarkdownArtifactBlock(content: text, isMermaid: false));
    }
    buffer.clear();
  }

  void flushMermaid() {
    final text = mermaid.toString().trim();
    if (text.isNotEmpty) {
      blocks.add(_MarkdownArtifactBlock(content: text, isMermaid: true));
    }
    mermaid.clear();
  }

  for (final line in data.split('\n')) {
    final trimmed = line.trimRight();
    final fenceStart = RegExp(r'^\s{0,3}(```|~~~)\s*([A-Za-z0-9_-]+)?\s*$')
        .firstMatch(trimmed);
    if (!inFence && fenceStart != null) {
      inFence = true;
      fenceMarker = fenceStart.group(1) ?? '';
      mermaidFence = (fenceStart.group(2) ?? '').toLowerCase() == 'mermaid';
      if (mermaidFence) {
        flushMarkdown();
      } else {
        buffer.writeln(line);
      }
      continue;
    }
    if (inFence &&
        fenceMarker.isNotEmpty &&
        RegExp(r'^\s{0,3}' + RegExp.escape(fenceMarker) + r'\s*$')
            .hasMatch(trimmed)) {
      if (mermaidFence) {
        flushMermaid();
      } else {
        buffer.writeln(line);
      }
      inFence = false;
      mermaidFence = false;
      fenceMarker = '';
      continue;
    }
    if (inFence && mermaidFence) {
      mermaid.writeln(line);
    } else {
      buffer.writeln(line);
    }
  }
  if (mermaidFence) {
    flushMermaid();
  }
  flushMarkdown();
  return blocks;
}

const _mermaidDiagramBackgroundColor = Color(0xff0b1118);
const _mermaidMinHeight = 160.0;
const _mermaidPreviewMaxHeight = 420.0;
const _mermaidDefaultZoom = 1.0;
const _mermaidMinZoom = 0.5;
const _mermaidMaxZoom = 2.5;
const _mermaidZoomStep = 0.2;

@visibleForTesting
class FileViewerArtifactPreviewForTest extends StatelessWidget {
  const FileViewerArtifactPreviewForTest({
    super.key,
    required this.path,
    this.reviewPath,
  });

  final String path;
  final String? reviewPath;

  @override
  Widget build(BuildContext context) {
    return _UniversalFileArtifactView(
      tab: _FileViewerArtifactTab.fromPath(
        reviewPath: reviewPath ?? path,
        absolutePath: path,
      ),
    );
  }
}

class _UniversalFileArtifactView extends StatelessWidget {
  const _UniversalFileArtifactView({required this.tab});

  final _FileViewerArtifactTab tab;

  @override
  Widget build(BuildContext context) {
    final path = tab.absolutePath.trim();
    if (path.isEmpty) {
      return const _EmptyRightPanelTabsView();
    }
    final file = io.File(path);
    final exists = file.existsSync();
    final palette = context.tcPalette;
    return Container(
      color: palette.surface,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            decoration: BoxDecoration(
              color: palette.sidebarBackground,
              border: Border(bottom: BorderSide(color: palette.line)),
            ),
            child: Row(
              children: [
                getFileIcon(tab.reviewPath).toIconWithLanguage(
                  size: 16,
                  language: getLanguageForExtension(tab.reviewPath),
                  languageColor: palette.muted,
                  fontSize: 10,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    tab.reviewPath,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: palette.text,
                      fontSize: tcRightPanelSmallFontSize,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                _RightPanelIconButton(
                  tooltip: 'Copy absolute path',
                  icon: Icons.copy_outlined,
                  onPressed: () async {
                    await Clipboard.setData(ClipboardData(text: path));
                    if (context.mounted) {
                      showTasteCodeToast(context, 'File path copied');
                    }
                  },
                ),
              ],
            ),
          ),
          Expanded(
            child: !exists
                ? Center(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Text(
                        'File not found:\n$path',
                        textAlign: TextAlign.center,
                        style: TextStyle(color: palette.muted, height: 1.35),
                      ),
                    ),
                  )
                : _isTextArtifactPath(tab.reviewPath)
                    ? _TextArtifactFileView(
                        file: file,
                        reviewPath: tab.reviewPath,
                      )
                    : UniversalFileViewer(
                        key: ValueKey(path),
                        file: file,
                        backgroundColor: palette.surface,
                        padding: const EdgeInsets.all(12),
                      ),
          ),
        ],
      ),
    );
  }
}

class _TextArtifactFileView extends StatefulWidget {
  const _TextArtifactFileView({
    required this.file,
    required this.reviewPath,
  });

  final io.File file;
  final String reviewPath;

  @override
  State<_TextArtifactFileView> createState() => _TextArtifactFileViewState();
}

class _TextArtifactFileViewState extends State<_TextArtifactFileView> {
  late Future<String> _content;

  @override
  void initState() {
    super.initState();
    _content = _read();
  }

  @override
  void didUpdateWidget(covariant _TextArtifactFileView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.file.path != widget.file.path) {
      _content = _read();
    }
  }

  Future<String> _read() async {
    final bytes = widget.file.readAsBytesSync();
    return utf8.decode(bytes, allowMalformed: true);
  }

  @override
  Widget build(BuildContext context) {
    return FutureBuilder<String>(
      future: _content,
      builder: (context, snapshot) {
        if (snapshot.connectionState != ConnectionState.done) {
          return const Center(
            child: SizedBox(
              width: 22,
              height: 22,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          );
        }
        if (snapshot.hasError) {
          return Center(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Text(
                'Could not read file:\n${snapshot.error}',
                textAlign: TextAlign.center,
                style: const TextStyle(color: tcRed, height: 1.35),
              ),
            ),
          );
        }
        final text = snapshot.data ?? '';
        if (text.trim().isEmpty) {
          return Center(
            child: Text(
              '${widget.reviewPath} is empty.',
              style: TextStyle(color: context.tcPalette.muted),
            ),
          );
        }
        return _RichTextArtifactCodePreview(
          text: text,
          reviewPath: widget.reviewPath,
        );
      },
    );
  }
}

class _RichTextArtifactCodePreview extends StatefulWidget {
  const _RichTextArtifactCodePreview({
    required this.text,
    required this.reviewPath,
  });

  final String text;
  final String reviewPath;

  @override
  State<_RichTextArtifactCodePreview> createState() =>
      _RichTextArtifactCodePreviewState();
}

class _RichTextArtifactCodePreviewState
    extends State<_RichTextArtifactCodePreview> {
  final _verticalScrollController = ScrollController();
  final _horizontalScrollController = ScrollController();

  @override
  void dispose() {
    _verticalScrollController.dispose();
    _horizontalScrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final language = getLanguageForExtension(widget.reviewPath) ??
        _languageLabelForTextArtifactPath(widget.reviewPath);
    final lineCount = _artifactLineCount(widget.text);
    final highlighter = _TasteCodeMarkdownSyntaxHighlighter(palette);
    final highlighted = highlighter.format(widget.text);
    final codeStyle = highlighted.style ??
        TextStyle(
          color: palette.text,
          fontFamily: 'Menlo',
          fontSize: 12,
          height: 1.45,
        );
    final gutterStyle = codeStyle.copyWith(
      color: palette.muted.withValues(alpha: 0.72),
      fontFeatures: const [ui.FontFeature.tabularFigures()],
    );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 7),
          decoration: BoxDecoration(
            color: palette.elevatedSurface.withValues(alpha: 0.55),
            border: Border(bottom: BorderSide(color: palette.line)),
          ),
          child: Row(
            children: [
              Icon(Icons.code_rounded, size: 15, color: palette.muted),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  '$language • $lineCount ${lineCount == 1 ? 'line' : 'lines'}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 11,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              _RightPanelIconButton(
                tooltip: 'Copy file contents',
                icon: Icons.content_copy_outlined,
                onPressed: () async {
                  await Clipboard.setData(ClipboardData(text: widget.text));
                  if (context.mounted) {
                    showTasteCodeToast(context, 'File contents copied');
                  }
                },
              ),
            ],
          ),
        ),
        Expanded(
          child: Scrollbar(
            controller: _verticalScrollController,
            child: SingleChildScrollView(
              controller: _verticalScrollController,
              padding: const EdgeInsets.fromLTRB(12, 12, 12, 20),
              child: Scrollbar(
                controller: _horizontalScrollController,
                notificationPredicate: (notification) =>
                    notification.metrics.axis == Axis.horizontal,
                child: SingleChildScrollView(
                  controller: _horizontalScrollController,
                  scrollDirection: Axis.horizontal,
                  padding: const EdgeInsets.only(bottom: 12),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      SelectableText(
                        _lineNumberGutter(lineCount),
                        style: gutterStyle,
                        textAlign: TextAlign.right,
                      ),
                      Container(
                        width: 1,
                        margin: const EdgeInsets.symmetric(horizontal: 12),
                        constraints: BoxConstraints(
                          minHeight: math.max(24, lineCount * 17.4),
                        ),
                        color: palette.line,
                      ),
                      SelectableText.rich(highlighted),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

int _artifactLineCount(String text) {
  if (text.isEmpty) {
    return 0;
  }
  var count = '\n'.allMatches(text).length + 1;
  if (text.endsWith('\n') && count > 1) {
    count -= 1;
  }
  return count;
}

String _lineNumberGutter(int lineCount) {
  if (lineCount <= 0) {
    return '';
  }
  final width = lineCount.toString().length;
  return List<String>.generate(
    lineCount,
    (index) => (index + 1).toString().padLeft(width),
    growable: false,
  ).join('\n');
}

String _languageLabelForTextArtifactPath(String path) {
  final extension = p.extension(path).toLowerCase();
  return switch (extension) {
    '.json' => 'JSON',
    '.yaml' || '.yml' => 'YAML',
    '.toml' => 'TOML',
    '.xml' => 'XML',
    '.html' => 'HTML',
    '.css' => 'CSS',
    '.sql' => 'SQL',
    '.md' => 'Markdown',
    '.csv' => 'CSV',
    '.diff' || '.patch' => 'Diff',
    '.log' => 'Log',
    '.sh' || '.bash' || '.zsh' => 'Shell',
    '.txt' => 'Text',
    _ => extension.isEmpty ? 'Text' : extension.substring(1).toUpperCase(),
  };
}

bool _isTextArtifactPath(String path) {
  final extension = p.extension(path).toLowerCase();
  return const {
    '.bash',
    '.c',
    '.cc',
    '.cfg',
    '.conf',
    '.cpp',
    '.cs',
    '.css',
    '.csv',
    '.dart',
    '.diff',
    '.go',
    '.h',
    '.hpp',
    '.html',
    '.java',
    '.js',
    '.json',
    '.jsx',
    '.kt',
    '.log',
    '.md',
    '.mjs',
    '.patch',
    '.php',
    '.properties',
    '.py',
    '.rb',
    '.rs',
    '.sh',
    '.sql',
    '.swift',
    '.toml',
    '.ts',
    '.tsx',
    '.txt',
    '.xml',
    '.yaml',
    '.yml',
    '.zsh',
  }.contains(extension);
}
