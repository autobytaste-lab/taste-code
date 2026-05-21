// Extracted from review_panel.dart to keep review UI maintainable.
part of '../../main.dart';

class _MarkdownArtifactHeader extends StatelessWidget {
  const _MarkdownArtifactHeader({required this.tab});

  final _MarkdownArtifactTab tab;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Icon(Icons.description_outlined, size: 16, color: _blue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.reviewPath,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: _text,
              fontWeight: _appFontWeight,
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
    return const Center(
      child: Padding(
        padding: EdgeInsets.all(24),
        child: Text(
          'No tabs open. Use + to reopen Todo or Review.',
          textAlign: TextAlign.center,
          style: TextStyle(color: _muted, height: 1.35),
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
                style: const TextStyle(color: _red, height: 1.35),
              ),
            ),
          );
        }
        final data = snapshot.data ?? '';
        if (data.trim().isEmpty) {
          return Center(
            child: Text(
              '${widget.tab.reviewPath} is empty.',
              style: const TextStyle(color: _muted),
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
      const TextStyle(
        color: _text,
        height: 1.5,
        fontSize: 13,
      ),
    );
    return Scrollbar(
      controller: _scrollController,
      child: ListView(
        controller: _scrollController,
        primary: false,
        padding: const EdgeInsets.fromLTRB(16, 14, 16, 28),
        children: [
          for (final block in blocks)
            if (block.isMermaid)
              _MermaidDiagramCard(source: block.content)
            else if (block.content.trim().isNotEmpty)
              MarkdownBody(
                data: block.content,
                selectable: true,
                softLineBreak: true,
                fitContent: false,
                styleSheet: styleSheet,
                syntaxHighlighter: _TasteCodeMarkdownSyntaxHighlighter(),
                onTapLink: (_, href, __) => _copyMarkdownHref(href),
              ),
        ],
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
    final fenceStart =
        RegExp(r'^```\s*([A-Za-z0-9_-]+)?\s*$').firstMatch(trimmed);
    if (!inFence && fenceStart != null) {
      inFence = true;
      mermaidFence = (fenceStart.group(1) ?? '').toLowerCase() == 'mermaid';
      if (mermaidFence) {
        flushMarkdown();
      } else {
        buffer.writeln(line);
      }
      continue;
    }
    if (inFence && trimmed == '```') {
      if (mermaidFence) {
        flushMermaid();
      } else {
        buffer.writeln(line);
      }
      inFence = false;
      mermaidFence = false;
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
