// Extracted from review_panel.dart to keep review UI maintainable.
part of '../../main.dart';

class _ReviewDiffView extends StatelessWidget {
  const _ReviewDiffView({
    required this.scope,
    required this.summary,
    required this.diff,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final ReviewDiffScope scope;
  final TurnToolSummary? summary;
  final RuntimeDiff? diff;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    if (scope == ReviewDiffScope.defaultBranch) {
      final workspaceDiff = diff;
      if (workspaceDiff == null) {
        return Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text(
                  'Default branch diff is not loaded yet.',
                  textAlign: TextAlign.center,
                  style: TextStyle(color: _muted, height: 1.35),
                ),
                const SizedBox(height: 12),
                OutlinedButton.icon(
                  onPressed: onRefresh,
                  icon: const Icon(Icons.refresh, size: 16),
                  label: const Text('Refresh diff'),
                ),
              ],
            ),
          ),
        );
      }
      return _DiffCodeReviewView(
        diff: workspaceDiff,
        fallbackFiles: const [],
        emptyLabel: 'No changes compared with the default branch.',
        showFullFileNotice: false,
        selectedArtifactPath: selectedArtifactPath,
        onRefresh: onRefresh,
      );
    }

    final current = summary;
    final turnDiffText = current?.rawDiff.trim() ?? '';
    final currentDiff = turnDiffText.isNotEmpty
        ? RuntimeDiff(
            diff: turnDiffText,
            hasChanges: true,
            truncated: false,
            error: '',
          )
        : null;
    final diffFiles = parseReviewDiffFiles(currentDiff?.diff ?? '');
    if (currentDiff != null && diffFiles.isNotEmpty) {
      return _DiffCodeReviewView(
        diff: currentDiff,
        fallbackFiles: current?.changedFiles ?? const [],
        emptyLabel: 'No file changes in the latest turn.',
        showFullFileNotice: false,
        selectedArtifactPath: selectedArtifactPath,
        onRefresh: onRefresh,
      );
    }
    if (current == null) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No assistant turn yet.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    if (!current.hasChanges) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No file changes in the latest turn.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    final displayedFiles = current.changedFiles.isNotEmpty
        ? current.changedFiles
        : [
            DiffFileSummary(
              path: 'Latest turn changes',
              added: current.totalAdded,
              removed: current.totalRemoved,
            ),
          ];
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        if (selectedArtifactPath.trim().isNotEmpty)
          _SelectedArtifactNotice(path: selectedArtifactPath),
        for (final file in orderDiffSummariesBySelection(
          displayedFiles,
          selectedArtifactPath,
        ))
          _DiffFileCard(
            file: file,
            selected: artifactPathMatchesDiff(selectedArtifactPath, file.path),
          ),
      ],
    );
  }
}

class _DiffCodeReviewView extends StatefulWidget {
  const _DiffCodeReviewView({
    required this.diff,
    required this.fallbackFiles,
    required this.emptyLabel,
    required this.showFullFileNotice,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final RuntimeDiff diff;
  final List<DiffFileSummary> fallbackFiles;
  final String emptyLabel;
  final bool showFullFileNotice;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  State<_DiffCodeReviewView> createState() => _DiffCodeReviewViewState();
}

class _DiffCodeReviewViewState extends State<_DiffCodeReviewView> {
  final _scrollController = ScrollController();

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final files = parseReviewDiffFiles(widget.diff.diff);
    final fallbackFiles = widget.fallbackFiles;
    final selectedArtifactPath = widget.selectedArtifactPath;
    final orderedFiles = orderReviewDiffFilesBySelection(
      files,
      selectedArtifactPath,
    );
    final orderedFallbackFiles = orderDiffSummariesBySelection(
      fallbackFiles,
      selectedArtifactPath,
    );
    final selectedHasMatch = selectedArtifactPath.trim().isNotEmpty &&
        (files.any((file) =>
                artifactPathMatchesDiff(selectedArtifactPath, file.path)) ||
            fallbackFiles.any((file) =>
                artifactPathMatchesDiff(selectedArtifactPath, file.path)));
    final baselineWarning = widget.diff.warning.trim();
    final baselineLabel = _reviewDiffBaselineLabel(widget.diff);
    if (files.isEmpty && fallbackFiles.isEmpty) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 24),
        children: [
          if (baselineWarning.isNotEmpty)
            _ReviewDiffNotice(
              message: baselineWarning,
              color: _yellow,
              icon: Icons.warning_amber_outlined,
            ),
          if (baselineLabel.isNotEmpty)
            _ReviewDiffBaselineNotice(message: baselineLabel),
          Center(
            child: Padding(
              padding: const EdgeInsets.only(top: 24),
              child: Text(widget.emptyLabel,
                  style: const TextStyle(color: _muted)),
            ),
          ),
        ],
      );
    }
    return Scrollbar(
      controller: _scrollController,
      child: ListView(
        controller: _scrollController,
        primary: false,
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 24),
        children: [
          if (baselineWarning.isNotEmpty)
            _ReviewDiffNotice(
              message: baselineWarning,
              color: _yellow,
              icon: Icons.warning_amber_outlined,
            ),
          if (baselineLabel.isNotEmpty)
            _ReviewDiffBaselineNotice(message: baselineLabel),
          if (selectedArtifactPath.trim().isNotEmpty)
            _SelectedArtifactNotice(
              path: selectedArtifactPath,
              matched: selectedHasMatch,
            ),
          if (widget.diff.truncated || widget.diff.error.trim().isNotEmpty)
            Container(
              margin: const EdgeInsets.only(bottom: 14),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: const Color(0x22ff6b8a),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: const Color(0x55ff6b8a)),
              ),
              child: Text(
                widget.diff.error.trim().isNotEmpty
                    ? widget.diff.error
                    : 'Diff output was truncated.',
                style: const TextStyle(color: _red, fontSize: 12),
              ),
            ),
          if (orderedFiles.isNotEmpty)
            for (final file in orderedFiles)
              _DiffCodeFileView(
                file: file,
                showFullFileNotice: widget.showFullFileNotice,
                selected:
                    artifactPathMatchesDiff(selectedArtifactPath, file.path),
                onRefresh: widget.onRefresh,
              )
          else
            for (final file in orderedFallbackFiles)
              _DiffFileCard(
                file: file,
                selected: artifactPathMatchesDiff(
                  selectedArtifactPath,
                  file.path,
                ),
              ),
        ],
      ),
    );
  }
}

String _reviewDiffBaselineLabel(RuntimeDiff diff) {
  final defaultBranch = diff.defaultBranch.trim();
  final baseRef = diff.baseRef.trim();
  final headRef = diff.headRef.trim();
  if (defaultBranch.isEmpty && baseRef.isEmpty && headRef.isEmpty) {
    return '';
  }
  final parts = <String>[];
  if (defaultBranch.isNotEmpty) {
    parts.add('default $defaultBranch');
  }
  if (baseRef.isNotEmpty) {
    parts.add('base ${_shortGitRef(baseRef)}');
  }
  if (headRef.isNotEmpty) {
    parts.add('head ${_shortGitRef(headRef)}');
  }
  return 'Review baseline: ${parts.join(' · ')}';
}

String _shortGitRef(String value) {
  final trimmed = value.trim();
  if (trimmed.length > 12 && RegExp(r'^[0-9a-fA-F]+$').hasMatch(trimmed)) {
    return trimmed.substring(0, 12);
  }
  return trimmed;
}

class _ReviewDiffBaselineNotice extends StatelessWidget {
  const _ReviewDiffBaselineNotice({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Icon(
            Icons.account_tree_outlined,
            size: 13,
            color: _muted,
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Text(
              message,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                fontWeight: _appFontWeight,
                height: 1.25,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ReviewDiffNotice extends StatelessWidget {
  const _ReviewDiffNotice({
    required this.message,
    required this.color,
    required this.icon,
  });

  final String message;
  final Color color;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.10),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 15, color: color),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: TextStyle(
                color: color,
                fontSize: 12,
                fontWeight: _appFontWeight,
                height: 1.3,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _SelectedArtifactNotice extends StatelessWidget {
  const _SelectedArtifactNotice({
    required this.path,
    this.matched = true,
  });

  final String path;
  final bool matched;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x123b82f6),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x383b82f6)),
      ),
      child: Row(
        children: [
          Icon(
            matched ? Icons.visibility_outlined : Icons.info_outline,
            size: 15,
            color: matched ? _blue : _muted,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              matched ? 'Reviewing $path' : 'No diff found for $path',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: matched ? _blue : _muted,
                fontSize: 12,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffCodeFileView extends StatefulWidget {
  const _DiffCodeFileView({
    required this.file,
    required this.showFullFileNotice,
    required this.selected,
    required this.onRefresh,
  });

  final ReviewDiffFile file;
  final bool showFullFileNotice;
  final bool selected;
  final Future<void> Function() onRefresh;

  @override
  State<_DiffCodeFileView> createState() => _DiffCodeFileViewState();
}

class _DiffCodeFileViewState extends State<_DiffCodeFileView> {
  var _expanded = true;

  @override
  Widget build(BuildContext context) {
    final file = widget.file;
    return Padding(
      padding: const EdgeInsets.only(bottom: 22),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: widget.selected ? const Color(0x0f3b82f6) : Colors.transparent,
          borderRadius: BorderRadius.circular(9),
          border: Border.all(
            color:
                widget.selected ? const Color(0x663b82f6) : Colors.transparent,
          ),
        ),
        child: Padding(
          padding: EdgeInsets.all(widget.selected ? 8 : 0),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              InkWell(
                borderRadius: BorderRadius.circular(8),
                onTap: () => setState(() => _expanded = !_expanded),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(vertical: 5, horizontal: 2),
                  child: Row(
                    children: [
                      Expanded(
                        child: Text(
                          file.path,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: widget.selected ? _blue : _text,
                            fontSize: 13,
                            fontWeight: _appFontWeight,
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Text(
                        '+${file.added}',
                        style: const TextStyle(
                          color: Color(0xff35df8c),
                          fontSize: 13,
                          fontWeight: _appFontWeight,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '-${file.removed}',
                        style: const TextStyle(
                          color: Color(0xffff4f61),
                          fontSize: 13,
                          fontWeight: _appFontWeight,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Icon(
                        _expanded
                            ? Icons.keyboard_arrow_up
                            : Icons.keyboard_arrow_down,
                        color: _muted,
                        size: 18,
                      ),
                    ],
                  ),
                ),
              ),
              if (_expanded) ...[
                if (widget.showFullFileNotice) ...[
                  const SizedBox(height: 10),
                  _DiffFullFileNotice(onRefresh: widget.onRefresh),
                ],
                const SizedBox(height: 9),
                _DiffCodeBlock(lines: file.lines),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _DiffFullFileNotice extends StatelessWidget {
  const _DiffFullFileNotice({required this.onRefresh});

  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Expanded(
          child: Text(
            'Full file content failed to load',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: _muted,
              fontSize: 13,
              fontWeight: _appFontWeight,
            ),
          ),
        ),
        const SizedBox(width: 10),
        InkWell(
          borderRadius: BorderRadius.circular(18),
          onTap: onRefresh,
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
            decoration: BoxDecoration(
              color: const Color(0xff242426),
              borderRadius: BorderRadius.circular(18),
              border: Border.all(color: const Color(0xff3a3a3d)),
            ),
            child: const Text(
              'Retry',
              style: TextStyle(
                color: _text,
                fontSize: 13,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _DiffCodeBlock extends StatelessWidget {
  const _DiffCodeBlock({required this.lines});

  final List<ReviewDiffLine> lines;

  @override
  Widget build(BuildContext context) {
    final preferredWidth = _diffCodePreferredWidth(lines);
    final gutterWidth = _diffLineNumberGutterWidth(lines);
    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth > preferredWidth
            ? constraints.maxWidth
            : preferredWidth;
        return SizedBox(
          width: double.infinity,
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: const Color(0xff141414),
              borderRadius: BorderRadius.circular(7),
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(7),
              child: SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: SizedBox(
                  width: width,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      for (final line in lines)
                        _DiffCodeLineView(
                          line: line,
                          gutterWidth: gutterWidth,
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

class _DiffCodeLineView extends StatelessWidget {
  const _DiffCodeLineView({
    required this.line,
    required this.gutterWidth,
  });

  final ReviewDiffLine line;
  final double gutterWidth;

  @override
  Widget build(BuildContext context) {
    if (line.kind == ReviewDiffLineKind.collapsed) {
      return Container(
        margin: const EdgeInsets.symmetric(vertical: 6),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
        decoration: BoxDecoration(
          color: const Color(0xff1d2025),
          borderRadius: BorderRadius.circular(6),
        ),
        child: Text(
          line.text,
          style: const TextStyle(
            color: _muted,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
      );
    }

    final added = line.kind == ReviewDiffLineKind.added;
    final removed = line.kind == ReviewDiffLineKind.removed;
    final number = added
        ? line.newNumber
        : removed
            ? line.oldNumber
            : line.newNumber ?? line.oldNumber;
    final foreground = added
        ? const Color(0xff39e58b)
        : removed
            ? const Color(0xffff4f61)
            : _muted;
    final rowColor = added
        ? const Color(0x3018a058)
        : removed
            ? const Color(0x30ef4444)
            : Colors.transparent;
    final gutterColor = added
        ? const Color(0x3318a058)
        : removed
            ? const Color(0x33ef4444)
            : const Color(0xff141414);
    final stripeColor = added
        ? const Color(0xff35df8c)
        : removed
            ? const Color(0xffff4f61)
            : Colors.transparent;

    return Container(
      constraints: const BoxConstraints(minHeight: 24),
      decoration: BoxDecoration(
        color: rowColor,
        border: Border(left: BorderSide(color: stripeColor, width: 3)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: gutterWidth,
            padding: const EdgeInsets.only(top: 4, right: 7, bottom: 4),
            color: gutterColor,
            alignment: Alignment.topRight,
            child: Text(
              number == null ? '' : '$number',
              style: TextStyle(
                color: foreground,
                fontFamily: 'Menlo',
                fontSize: _reviewDiffFontSize,
                height: _reviewDiffLineHeight,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(8, 4, 10, 4),
              child: RichText(
                softWrap: false,
                overflow: TextOverflow.visible,
                text: TextSpan(
                  style: const TextStyle(
                    color: Color(0xfff2f4f8),
                    fontFamily: 'Menlo',
                    fontSize: _reviewDiffFontSize,
                    height: _reviewDiffLineHeight,
                    fontWeight: _appFontWeight,
                  ),
                  children: _diffCodeSpans(line.text),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffFileCard extends StatelessWidget {
  const _DiffFileCard({
    required this.file,
    this.selected = false,
  });

  final DiffFileSummary file;
  final bool selected;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 8),
      decoration: BoxDecoration(
        color: selected ? const Color(0x0f3b82f6) : Colors.transparent,
        borderRadius: BorderRadius.circular(8),
        border: selected
            ? Border.all(color: const Color(0x663b82f6))
            : Border.all(color: Colors.transparent),
      ),
      child: Row(
        children: [
          Icon(
            file.added == 0 && file.removed > 0
                ? Icons.remove_circle_outline
                : Icons.description_outlined,
            size: 16,
            color: _muted,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              file.path,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: selected ? _blue : _text,
                fontSize: 12,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '+${file.added}',
            style: const TextStyle(color: _green, fontWeight: _appFontWeight),
          ),
          const SizedBox(width: 6),
          Text(
            '-${file.removed}',
            style: const TextStyle(color: _red, fontWeight: _appFontWeight),
          ),
        ],
      ),
    );
  }
}

class _DiffTotals {
  const _DiffTotals({
    required this.files,
    required this.added,
    required this.removed,
  });

  final int files;
  final int added;
  final int removed;
}

class DiffFileSummary {
  const DiffFileSummary({
    required this.path,
    required this.added,
    required this.removed,
  });

  final String path;
  final int added;
  final int removed;
}

enum ReviewDiffLineKind { context, added, removed, meta, collapsed }

class ReviewDiffLine {
  const ReviewDiffLine({
    required this.kind,
    required this.text,
    this.oldNumber,
    this.newNumber,
  });

  final ReviewDiffLineKind kind;
  final String text;
  final int? oldNumber;
  final int? newNumber;
}

class ReviewDiffFile {
  const ReviewDiffFile({
    required this.path,
    required this.added,
    required this.removed,
    required this.lines,
  });

  final String path;
  final int added;
  final int removed;
  final List<ReviewDiffLine> lines;
}

List<ReviewDiffFile> orderReviewDiffFilesBySelection(
  List<ReviewDiffFile> files,
  String selectedPath,
) {
  if (selectedPath.trim().isEmpty) {
    return files;
  }
  return [
    for (final file in files)
      if (artifactPathMatchesDiff(selectedPath, file.path)) file,
    for (final file in files)
      if (!artifactPathMatchesDiff(selectedPath, file.path)) file,
  ];
}

List<DiffFileSummary> orderDiffSummariesBySelection(
  List<DiffFileSummary> files,
  String selectedPath,
) {
  if (selectedPath.trim().isEmpty) {
    return files;
  }
  return [
    for (final file in files)
      if (artifactPathMatchesDiff(selectedPath, file.path)) file,
    for (final file in files)
      if (!artifactPathMatchesDiff(selectedPath, file.path)) file,
  ];
}

List<ReviewDiffFile> parseReviewDiffFiles(String rawDiff) {
  final files = <ReviewDiffFile>[];
  String? currentPath;
  var added = 0;
  var removed = 0;
  var rows = <ReviewDiffLine>[];
  int? oldLine;
  int? newLine;
  int? lastNewLine;

  void flush() {
    final path = currentPath?.trim();
    if (path == null || path.isEmpty) {
      return;
    }
    files.add(ReviewDiffFile(
      path: path,
      added: added,
      removed: removed,
      lines: List<ReviewDiffLine>.unmodifiable(rows),
    ));
    currentPath = null;
    added = 0;
    removed = 0;
    rows = <ReviewDiffLine>[];
    oldLine = null;
    newLine = null;
    lastNewLine = null;
  }

  void addCollapsed(int count) {
    if (count <= 0) {
      return;
    }
    rows.add(ReviewDiffLine(
      kind: ReviewDiffLineKind.collapsed,
      text: '$count unmodified ${count == 1 ? 'line' : 'lines'}',
    ));
  }

  for (final line in rawDiff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      flush();
      currentPath = _reviewDiffPathFromGitLine(line);
      continue;
    }
    if (line.startsWith('+++ ')) {
      final path = _reviewDiffPathFromFileMarker(line.substring(4));
      if (path.isNotEmpty) {
        currentPath = path;
      }
      continue;
    }
    if (line.startsWith('@@ ')) {
      final hunk = RegExp(
        r'^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@',
      ).firstMatch(line);
      if (hunk == null) {
        rows.add(ReviewDiffLine(
          kind: ReviewDiffLineKind.meta,
          text: line,
        ));
        continue;
      }
      oldLine = int.tryParse(hunk.group(1) ?? '');
      newLine = int.tryParse(hunk.group(2) ?? '');
      final nextLine = newLine;
      if (nextLine != null) {
        final hiddenBefore =
            rows.isEmpty ? nextLine - 1 : nextLine - (lastNewLine ?? 0) - 1;
        addCollapsed(hiddenBefore);
      }
      continue;
    }
    if (currentPath == null || oldLine == null || newLine == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      final number = newLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.added,
        newNumber: number,
        text: line.substring(1),
      ));
      newLine = number + 1;
      lastNewLine = number;
      added++;
      continue;
    }
    if (line.startsWith('-') && !line.startsWith('---')) {
      final number = oldLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.removed,
        oldNumber: number,
        text: line.substring(1),
      ));
      oldLine = number + 1;
      removed++;
      continue;
    }
    if (line.startsWith(' ')) {
      final oldNumber = oldLine!;
      final newNumber = newLine!;
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.context,
        oldNumber: oldNumber,
        newNumber: newNumber,
        text: line.substring(1),
      ));
      oldLine = oldNumber + 1;
      newLine = newNumber + 1;
      lastNewLine = newNumber;
      continue;
    }
    if (line.startsWith('\\')) {
      rows.add(ReviewDiffLine(
        kind: ReviewDiffLineKind.meta,
        text: line,
      ));
    }
  }
  flush();
  return files
      .where(
          (file) => file.lines.isNotEmpty || file.added > 0 || file.removed > 0)
      .toList();
}

String _reviewDiffPathFromGitLine(String line) {
  final marker = RegExp(r' b/(.+)$').firstMatch(line);
  if (marker != null) {
    return marker.group(1)?.replaceAll('"', '').trim() ?? '';
  }
  return line.replaceFirst('diff --git ', '').replaceAll('"', '').trim();
}

String _reviewDiffPathFromFileMarker(String marker) {
  final path = marker.trim().replaceAll('"', '');
  if (path == '/dev/null') {
    return '';
  }
  if (path.startsWith('b/')) {
    return path.substring(2);
  }
  if (path.startsWith('a/')) {
    return path.substring(2);
  }
  return path;
}

double _diffCodePreferredWidth(List<ReviewDiffLine> lines) {
  final gutterWidth = _diffLineNumberGutterWidth(lines);
  var width = 620.0;
  for (final line in lines) {
    final candidate = gutterWidth + 24 + (line.text.length * 7.4);
    if (candidate > width) {
      width = candidate;
    }
  }
  if (width > 2200) {
    return 2200;
  }
  return width;
}

double _diffLineNumberGutterWidth(List<ReviewDiffLine> lines) {
  var maxNumber = 0;
  for (final line in lines) {
    maxNumber = math.max(maxNumber, line.oldNumber ?? 0);
    maxNumber = math.max(maxNumber, line.newNumber ?? 0);
  }
  final digits = maxNumber <= 0 ? 1 : maxNumber.toString().length;
  return (20 + (digits * 7)).clamp(34.0, 58.0).toDouble();
}

List<TextSpan> _diffCodeSpans(String code) {
  final text = code.isEmpty ? ' ' : code;
  final pattern = RegExp(
    r'''(`[^`]*`|"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|//.*|\b(?:package|import|func|type|struct|interface|return|if|else|for|range|switch|case|default|var|const|final|class|extends|required|async|await|try|catch|new|nil|null|true|false)\b|\b[A-Z][A-Za-z0-9_]*\??\b|\b\d+(?:\.\d+)?\b)''',
  );
  final spans = <TextSpan>[];
  var index = 0;
  for (final match in pattern.allMatches(text)) {
    if (match.start > index) {
      spans.add(TextSpan(text: text.substring(index, match.start)));
    }
    final token = match.group(0) ?? '';
    spans.add(TextSpan(
      text: token,
      style: TextStyle(color: _diffCodeTokenColor(token)),
    ));
    index = match.end;
  }
  if (index < text.length) {
    spans.add(TextSpan(text: text.substring(index)));
  }
  return spans;
}

Color _diffCodeTokenColor(String token) {
  if (token.startsWith('"') || token.startsWith("'") || token.startsWith('`')) {
    return const Color(0xff8ef28e);
  }
  if (token.startsWith('//')) {
    return const Color(0xff7f8792);
  }
  if (RegExp(r'^\d').hasMatch(token)) {
    return _blue;
  }
  if (RegExp(r'^[A-Z]').hasMatch(token)) {
    return const Color(0xffb875ff);
  }
  return const Color(0xffff7b7b);
}

List<DiffFileSummary> parseDiffFileSummaries(String rawDiff) {
  final files = <DiffFileSummary>[];
  String? currentPath;
  var added = 0;
  var removed = 0;

  void flush() {
    if (currentPath == null) {
      return;
    }
    files.add(DiffFileSummary(
      path: currentPath!,
      added: added,
      removed: removed,
    ));
    currentPath = null;
    added = 0;
    removed = 0;
  }

  for (final line in rawDiff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      flush();
      final marker = RegExp(r' b/(.+)$').firstMatch(line);
      currentPath = marker?.group(1) ?? line.replaceFirst('diff --git ', '');
      continue;
    }
    if (currentPath == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  flush();
  return files;
}

List<DiffFileSummary> parsePatchFileSummaries(String rawPatch) {
  final files = <DiffFileSummary>[];
  String? currentPath;
  var added = 0;
  var removed = 0;

  void flush() {
    if (currentPath == null) {
      return;
    }
    files.add(DiffFileSummary(
      path: currentPath!,
      added: added,
      removed: removed,
    ));
    currentPath = null;
    added = 0;
    removed = 0;
  }

  for (final line in rawPatch.split('\n')) {
    final fileMatch = RegExp(
      r'^\*\*\* (?:Add|Update|Delete) File:\s*(.+)$',
    ).firstMatch(line);
    if (fileMatch != null) {
      flush();
      currentPath = fileMatch.group(1)?.trim();
      continue;
    }
    final moveMatch = RegExp(r'^\*\*\* Move to:\s*(.+)$').firstMatch(line);
    if (moveMatch != null) {
      currentPath = moveMatch.group(1)?.trim();
      continue;
    }
    if (currentPath == null) {
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  flush();
  return files.where((file) => file.path.trim().isNotEmpty).toList();
}

_DiffTotals _diffTotals(RuntimeDiff? diff) {
  if (diff == null || diff.diff.trim().isEmpty) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  final files = parseDiffFileSummaries(diff.diff);
  final added = files.fold<int>(0, (sum, file) => sum + file.added);
  final removed = files.fold<int>(0, (sum, file) => sum + file.removed);
  return _DiffTotals(files: files.length, added: added, removed: removed);
}
