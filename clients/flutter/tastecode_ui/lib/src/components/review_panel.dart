// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../main.dart';

class _ReviewPanel extends StatelessWidget {
  const _ReviewPanel({
    required this.diff,
    required this.todos,
    required this.latestTurnSummary,
    required this.selectedArtifactPath,
    required this.mode,
    required this.onModeChanged,
    required this.onRefresh,
  });

  final RuntimeDiff? diff;
  final List<TodoListItem> todos;
  final TurnToolSummary? latestTurnSummary;
  final String selectedArtifactPath;
  final ReviewPanelMode mode;
  final ValueChanged<ReviewPanelMode> onModeChanged;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final totals = _diffTotals(diff);
    final reviewSummary = latestTurnSummary;
    final hasReviewSummaryChanges = reviewSummary?.hasChanges ?? false;
    final reviewTotals = reviewSummary == null
        ? const _DiffTotals(files: 0, added: 0, removed: 0)
        : _DiffTotals(
            files: reviewSummary.changedFiles.length,
            added: reviewSummary.added,
            removed: reviewSummary.removed,
          );
    final headerTotals = mode == ReviewPanelMode.review
        ? (hasReviewSummaryChanges ? reviewTotals : totals)
        : totals;
    final todoProgress = buildTodoProgress(todos);
    return Container(
      decoration: const BoxDecoration(
        color: _sidebarBackground,
        border: Border(left: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(18, 16, 14, 12),
            child: Column(
              children: [
                Row(
                  children: [
                    const Icon(
                      Icons.segment_outlined,
                      size: 20,
                      color: _muted,
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: SingleChildScrollView(
                        scrollDirection: Axis.horizontal,
                        child: Row(
                          children: [
                            _ReviewModeTab(
                              label: 'Todos',
                              icon: Icons.task_alt,
                              selected: mode == ReviewPanelMode.todos,
                              onTap: () => onModeChanged(ReviewPanelMode.todos),
                            ),
                            const SizedBox(width: 8),
                            _ReviewModeTab(
                              label: 'Review',
                              icon: Icons.fact_check_outlined,
                              selected: mode == ReviewPanelMode.review,
                              onTap: () =>
                                  onModeChanged(ReviewPanelMode.review),
                            ),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    IconButton(
                      tooltip: 'Refresh diff',
                      onPressed: onRefresh,
                      icon: const Icon(Icons.refresh, size: 18, color: _muted),
                    ),
                    const Padding(
                      padding: EdgeInsets.symmetric(horizontal: 8),
                      child: Icon(
                        Icons.open_in_full,
                        size: 17,
                        color: Color(0xff6f7787),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 16),
                if (mode == ReviewPanelMode.todos)
                  _TodoProgressHeader(progress: todoProgress)
                else
                  Row(
                    children: [
                      const Text(
                        'Latest turn',
                        style: TextStyle(
                          color: _text,
                          fontWeight: FontWeight.w400,
                          fontSize: 14,
                        ),
                      ),
                      const Icon(Icons.expand_more, size: 16, color: _muted),
                      const Spacer(),
                      const Icon(Icons.more_horiz, size: 18, color: _muted),
                      const SizedBox(width: 12),
                      Text(
                        '${headerTotals.files} files',
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        '+${headerTotals.added}',
                        style: const TextStyle(
                            color: _green, fontWeight: FontWeight.w400),
                      ),
                      const SizedBox(width: 4),
                      Text(
                        '-${headerTotals.removed}',
                        style: const TextStyle(
                            color: _red, fontWeight: FontWeight.w400),
                      ),
                    ],
                  ),
              ],
            ),
          ),
          const Divider(height: 1, color: _line),
          Expanded(
            child: mode == ReviewPanelMode.todos
                ? _TodoSidebarView(todos: todos, progress: todoProgress)
                : _LatestTurnReviewView(
                    summary: reviewSummary,
                    diff: diff,
                    selectedArtifactPath: selectedArtifactPath,
                    onRefresh: onRefresh,
                  ),
          ),
        ],
      ),
    );
  }
}

enum ReviewPanelMode { todos, review }

class _TodoProgressHeader extends StatelessWidget {
  const _TodoProgressHeader({required this.progress});

  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    final percent = (progress.percent * 100).round();
    return Row(
      children: [
        const Text(
          'Todo progress',
          style: TextStyle(
            color: _text,
            fontWeight: FontWeight.w400,
            fontSize: 14,
          ),
        ),
        const Spacer(),
        Text(
          '${progress.completed}/${progress.total}',
          style: const TextStyle(
            color: _green,
            fontSize: 12,
            fontWeight: FontWeight.w400,
          ),
        ),
        const _TerminalSplitDivider(axis: Axis.vertical),
        Text(
          '$percent%',
          style: const TextStyle(color: _muted, fontSize: 12),
        ),
      ],
    );
  }
}

class _TodoSidebarView extends StatelessWidget {
  const _TodoSidebarView({
    required this.todos,
    required this.progress,
  });

  final List<TodoListItem> todos;
  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    if (todos.isEmpty) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No todos yet. .tastecode-todos.json has no tasks.',
            textAlign: TextAlign.center,
            style: TextStyle(color: _muted, height: 1.35),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        _TodoProgressCard(progress: progress),
        const SizedBox(height: 10),
        for (final todo in todos) _TodoSidebarTile(todo: todo),
      ],
    );
  }
}

class _TodoProgressCard extends StatelessWidget {
  const _TodoProgressCard({required this.progress});

  final TodoProgress progress;

  @override
  Widget build(BuildContext context) {
    final complete = progress.total > 0 && progress.completed == progress.total;
    final progressColor = complete ? _green : _yellow;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                complete ? Icons.check_circle : Icons.task_alt,
                size: 16,
                color: complete ? _green : _muted,
              ),
              const SizedBox(width: 8),
              const Expanded(
                child: Text(
                  'Current plan',
                  style: TextStyle(
                    color: _text,
                    fontWeight: FontWeight.w400,
                    fontSize: 12,
                  ),
                ),
              ),
              Text(
                '${(progress.percent * 100).round()}%',
                style: TextStyle(
                  color: progressColor,
                  fontSize: 12,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ],
          ),
          const SizedBox(height: 10),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: LinearProgressIndicator(
              minHeight: 8,
              value: progress.percent,
              backgroundColor: const Color(0x303b4352),
              valueColor: AlwaysStoppedAnimation(progressColor),
            ),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              _SummaryPill(
                label: 'done',
                value: '${progress.completed}',
                color: _green,
              ),
              _SummaryPill(
                label: 'active',
                value: '${progress.inProgress}',
                color: _yellow,
              ),
              _SummaryPill(
                label: 'pending',
                value: '${progress.pending}',
                color: _muted,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _TodoSidebarTile extends StatelessWidget {
  const _TodoSidebarTile({required this.todo});

  final TodoListItem todo;

  @override
  Widget build(BuildContext context) {
    final statusColor = todoStatusColor(todo.status);
    final contentColor = todo.status == TodoStatus.completed ? _muted : _text;
    final activeForm = todo.activeForm.trim();
    return Padding(
      padding: const EdgeInsets.fromLTRB(2, 0, 2, 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(todoStatusIcon(todo.status), size: 16, color: statusColor),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  todo.content,
                  style: TextStyle(
                    color: contentColor,
                    fontSize: 12,
                    height: 1.35,
                    fontWeight: todo.status == TodoStatus.inProgress
                        ? FontWeight.w400
                        : FontWeight.w400,
                    decoration: todo.status == TodoStatus.completed
                        ? TextDecoration.lineThrough
                        : TextDecoration.none,
                  ),
                ),
                if (activeForm.isNotEmpty && activeForm != todo.content) ...[
                  const SizedBox(height: 3),
                  Text(
                    activeForm,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 11,
                      height: 1.25,
                      fontWeight: FontWeight.w400,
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

class _ReviewModeTab extends StatelessWidget {
  const _ReviewModeTab({
    required this.label,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final IconData icon;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(11),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 7),
        decoration: BoxDecoration(
          color: selected ? const Color(0xff242426) : Colors.transparent,
          borderRadius: BorderRadius.circular(11),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _text : _muted),
            const SizedBox(width: 6),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontWeight: selected ? FontWeight.w400 : FontWeight.w400,
                fontSize: 13,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _LatestTurnReviewView extends StatelessWidget {
  const _LatestTurnReviewView({
    required this.summary,
    required this.diff,
    required this.selectedArtifactPath,
    required this.onRefresh,
  });

  final TurnToolSummary? summary;
  final RuntimeDiff? diff;
  final String selectedArtifactPath;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final current = summary;
    final turnDiffText = current?.rawDiff.trim() ?? '';
    final currentDiff = turnDiffText.isNotEmpty
        ? RuntimeDiff(
            diff: turnDiffText,
            hasChanges: true,
            truncated: false,
            error: '',
          )
        : diff;
    final diffFiles = parseReviewDiffFiles(currentDiff?.diff ?? '');
    if (currentDiff != null && diffFiles.isNotEmpty) {
      return _DiffCodeReviewView(
        diff: currentDiff,
        fallbackFiles: current?.changedFiles ?? const [],
        emptyLabel: 'No file changes in the latest turn.',
        showFullFileNotice: true,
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
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        if (selectedArtifactPath.trim().isNotEmpty)
          _SelectedArtifactNotice(path: selectedArtifactPath),
        for (final file in orderDiffSummariesBySelection(
          current.changedFiles,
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

class _DiffCodeReviewView extends StatelessWidget {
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
  Widget build(BuildContext context) {
    final files = parseReviewDiffFiles(diff.diff);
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
    if (files.isEmpty && fallbackFiles.isEmpty) {
      return Center(
        child: Text(emptyLabel, style: const TextStyle(color: _muted)),
      );
    }
    return Scrollbar(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(12, 14, 12, 24),
        children: [
          if (selectedArtifactPath.trim().isNotEmpty)
            _SelectedArtifactNotice(
              path: selectedArtifactPath,
              matched: selectedHasMatch,
            ),
          if (diff.truncated || diff.error.trim().isNotEmpty)
            Container(
              margin: const EdgeInsets.only(bottom: 14),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: const Color(0x22ff6b8a),
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: const Color(0x55ff6b8a)),
              ),
              child: Text(
                diff.error.trim().isNotEmpty
                    ? diff.error
                    : 'Diff output was truncated.',
                style: const TextStyle(color: _red, fontSize: 12),
              ),
            ),
          if (orderedFiles.isNotEmpty)
            for (final file in orderedFiles)
              _DiffCodeFileView(
                file: file,
                showFullFileNotice: showFullFileNotice,
                selected:
                    artifactPathMatchesDiff(selectedArtifactPath, file.path),
                onRefresh: onRefresh,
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
                fontWeight: FontWeight.w400,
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
                            fontWeight: FontWeight.w400,
                          ),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Text(
                        '+${file.added}',
                        style: const TextStyle(
                          color: Color(0xff35df8c),
                          fontSize: 13,
                          fontWeight: FontWeight.w400,
                        ),
                      ),
                      const SizedBox(width: 6),
                      Text(
                        '-${file.removed}',
                        style: const TextStyle(
                          color: Color(0xffff4f61),
                          fontSize: 13,
                          fontWeight: FontWeight.w400,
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
              fontWeight: FontWeight.w400,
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
                fontWeight: FontWeight.w400,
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
            fontWeight: FontWeight.w400,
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
                fontWeight: FontWeight.w400,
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
                    fontWeight: FontWeight.w400,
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
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '+${file.added}',
            style: const TextStyle(color: _green, fontWeight: FontWeight.w400),
          ),
          const SizedBox(width: 6),
          Text(
            '-${file.removed}',
            style: const TextStyle(color: _red, fontWeight: FontWeight.w400),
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
