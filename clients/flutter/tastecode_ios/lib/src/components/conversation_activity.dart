// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../main.dart';

class TurnChangeSummaryControls {
  const TurnChangeSummaryControls({
    required this.reverted,
    required this.busy,
    required this.error,
    required this.onPressed,
  });

  final bool reverted;
  final bool busy;
  final String error;
  final VoidCallback onPressed;

  String get tooltip =>
      reverted ? 'Reapply latest turn changes' : 'Undo latest turn changes';

  IconData get icon => reverted ? Icons.redo : Icons.undo;
}

class _TurnChangeSummaryButton extends StatelessWidget {
  const _TurnChangeSummaryButton({required this.controls});

  final TurnChangeSummaryControls controls;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: controls.busy ? 'Applying latest turn patch' : controls.tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: controls.busy ? null : controls.onPressed,
        child: SizedBox(
          width: 28,
          height: 28,
          child: Center(
            child: controls.busy
                ? const SizedBox(
                    width: 13,
                    height: 13,
                    child: CircularProgressIndicator(
                      strokeWidth: 1.6,
                      color: _yellow,
                    ),
                  )
                : Icon(controls.icon, size: 16, color: _yellow),
          ),
        ),
      ),
    );
  }
}

class _TurnSummaryFileRow extends StatelessWidget {
  const _TurnSummaryFileRow({
    required this.file,
    required this.workspacePath,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final DiffFileSummary file;
  final String workspacePath;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Expanded(
          child: _InlineArtifactFileLink(
            link: ArtifactFileLink.fromPath(
              file.path,
              workspacePath,
            ),
            onShowArtifactInReview: onShowArtifactInReview,
            onOpenBrowserTarget: onOpenBrowserTarget,
            onOpenArtifact: onOpenArtifact,
            color: _text,
          ),
        ),
        const SizedBox(width: 8),
        Text(
          '+${file.added}',
          style: const TextStyle(
            color: _green,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
        const SizedBox(width: 6),
        Text(
          '-${file.removed}',
          style: const TextStyle(
            color: _red,
            fontSize: 12,
            fontWeight: _appFontWeight,
          ),
        ),
      ],
    );
  }
}

class _TurnActivitySummary extends StatefulWidget {
  const _TurnActivitySummary({
    required this.display,
    this.onStopRunningTool,
    this.turnChangeControls,
    required this.workspacePath,
    required this.runtimeBaseUrl,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final TurnActivitySummaryDisplay display;
  final VoidCallback? onStopRunningTool;
  final TurnChangeSummaryControls? turnChangeControls;
  final String workspacePath;
  final String runtimeBaseUrl;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  State<_TurnActivitySummary> createState() => _TurnActivitySummaryState();
}

class _TurnActivitySummaryState extends State<_TurnActivitySummary> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final display = widget.display;
    if (!display.hasActivity) {
      return const SizedBox.shrink();
    }
    final running = display.status == TurnActivityStatus.running;
    final failed = display.status == TurnActivityStatus.failed;
    final success = display.status == TurnActivityStatus.success;
    final latestTool = display.tools.isEmpty ? null : display.tools.last.tool;
    final statusColor = failed
        ? _red
        : running
            ? _toolRunningText
            : success
                ? _green
                : _muted;
    final titleColor = failed
        ? _red
        : running
            ? _toolRunningText
            : success
                ? _toolDoneText
                : _muted;
    final hasExpandedDetails =
        display.tools.isNotEmpty || display.changedFiles.isNotEmpty;
    final changedFiles = display.changedFiles.take(8).toList();
    final extraFiles = display.changedFiles.length - changedFiles.length;
    final imageRefs = _toolImageAssetRefs(
      display.tools.map((toolDisplay) => toolDisplay.tool),
      workspacePath: widget.workspacePath,
    );
    final controls = widget.turnChangeControls;
    return InkWell(
      key: const ValueKey('turn-activity-summary'),
      onTap: !hasExpandedDetails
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
          color: running
              ? const Color(0x129ca3af)
              : failed
                  ? const Color(0x0fff6b8a)
                  : Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  _expanded
                      ? Icons.keyboard_arrow_down
                      : Icons.keyboard_arrow_right,
                  size: 16,
                  color: _muted,
                ),
                const SizedBox(width: 4),
                Icon(
                  latestTool == null
                      ? Icons.difference_outlined
                      : toolIcon(latestTool.name, latestTool.input),
                  size: 15,
                  color: titleColor,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: running
                      ? _RunningToolRevealText(
                          display.collapsedLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        )
                      : Text(
                          display.collapsedLabel,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: titleColor,
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        ),
                ),
                if (running && widget.onStopRunningTool != null) ...[
                  const SizedBox(width: 6),
                  _ToolStopButton(onStop: widget.onStopRunningTool!),
                ] else if (controls != null) ...[
                  const SizedBox(width: 6),
                  _TurnChangeSummaryButton(controls: controls),
                ] else if (!running && latestTool == null) ...[
                  const SizedBox(width: 8),
                  Icon(
                    success ? Icons.check_rounded : Icons.circle,
                    size: success ? 15 : 7,
                    color: statusColor,
                  ),
                ],
              ],
            ),
            if ((controls?.error.trim().isNotEmpty ?? false)) ...[
              const SizedBox(height: 6),
              Text(
                controls!.error,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _red,
                  fontSize: 12,
                  height: 1.25,
                ),
              ),
            ],
            if (!_expanded && imageRefs.isNotEmpty) ...[
              const SizedBox(height: 8),
              _ToolImageAssetsPreview(
                imageRefs: imageRefs.take(6).toList(growable: false),
                runtimeBaseUrl: widget.runtimeBaseUrl,
                compact: true,
                onOpenArtifact: widget.onOpenArtifact,
              ),
            ],
            if (_expanded) ...[
              const SizedBox(height: 8),
              for (final toolDisplay in display.tools) ...[
                _ToolRow(
                  tool: toolDisplay.tool,
                  onStopRunningTool: widget.onStopRunningTool,
                  workspacePath: widget.workspacePath,
                  runtimeBaseUrl: widget.runtimeBaseUrl,
                  onShowArtifactInReview: widget.onShowArtifactInReview,
                  onOpenBrowserTarget: widget.onOpenBrowserTarget,
                  onOpenArtifact: widget.onOpenArtifact,
                ),
                const SizedBox(height: 4),
              ],
              if (changedFiles.isNotEmpty) ...[
                const SizedBox(height: 2),
                for (var index = 0; index < changedFiles.length; index++) ...[
                  _TurnSummaryFileRow(
                    file: changedFiles[index],
                    workspacePath: widget.workspacePath,
                    onShowArtifactInReview: widget.onShowArtifactInReview,
                    onOpenBrowserTarget: widget.onOpenBrowserTarget,
                    onOpenArtifact: widget.onOpenArtifact,
                  ),
                  if (index != changedFiles.length - 1)
                    const SizedBox(height: 6),
                ],
                if (extraFiles > 0) ...[
                  const SizedBox(height: 6),
                  Text(
                    '+$extraFiles more files',
                    style: TextStyle(
                      color: _muted,
                      fontSize: _responsiveToolCallFontSize(context),
                    ),
                  ),
                ],
              ],
            ],
          ],
        ),
      ),
    );
  }
}

class _SummaryPill extends StatelessWidget {
  const _SummaryPill({
    required this.label,
    required this.value,
    required this.color,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Text(
      '$label $value',
      style: TextStyle(
        color: color,
        fontSize: 11,
        fontWeight: _appFontWeight,
      ),
    );
  }
}

class _RunningToolRevealText extends StatefulWidget {
  const _RunningToolRevealText(
    this.text, {
    required this.style,
    this.maxLines,
    this.overflow,
  });

  final String text;
  final TextStyle style;
  final int? maxLines;
  final TextOverflow? overflow;

  @override
  State<_RunningToolRevealText> createState() => _RunningToolRevealTextState();
}

class _RunningToolRevealTextState extends State<_RunningToolRevealText>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2500),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final effectiveStyle = widget.style.copyWith(
      color: Colors.white,
      fontWeight: widget.style.fontWeight ?? _appFontWeight,
      letterSpacing: widget.style.letterSpacing ?? 0,
    );
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        return ShaderMask(
          blendMode: BlendMode.srcIn,
          shaderCallback: (bounds) {
            final width = math.max(bounds.width, 1);
            final left = -width + (width * 2 * _controller.value);
            return const LinearGradient(
              begin: Alignment.centerLeft,
              end: Alignment.centerRight,
              colors: [
                Color(0xff999999),
                Colors.white,
                Color(0xff999999),
              ],
              stops: [0.2, 0.5, 0.8],
            ).createShader(Rect.fromLTWH(left, 0, width * 2, bounds.height));
          },
          child: child,
        );
      },
      child: Text(
        widget.text,
        maxLines: widget.maxLines,
        overflow: widget.overflow,
        style: effectiveStyle,
      ),
    );
  }
}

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
    final imageRefs = _toolImageAssetRefs(
      [tool],
      workspacePath: widget.workspacePath,
    );
    final summary = buildToolLineSummary(tool);
    final statusText = toolLineStatusText(tool);
    final secondaryMeta = toolLineSecondaryMeta(tool, summary);
    final changeArtifactLink = summary.filePath.trim().isEmpty ||
            tool.running ||
            !isFileChangeTool(tool)
        ? null
        : ArtifactFileLink.fromPath(summary.filePath, widget.workspacePath);
    final failed = toolLineFailed(tool);
    final statusColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _green;
    final titleColor = failed
        ? _red
        : tool.running
            ? _toolRunningText
            : _toolDoneText;
    final success = toolLineSucceeded(tool);
    final hasDetails = tool.input.trim().isNotEmpty ||
        tool.output.trim().isNotEmpty ||
        imageRefs.isNotEmpty;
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
          color: tool.running
              ? const Color(0x149ca3af)
              : failed
                  ? const Color(0x10ff6b8a)
                  : Colors.transparent,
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
                  child: tool.running
                      ? _RunningToolRevealText(
                          summary.title,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            fontSize: _responsiveToolCallFontSize(context),
                            fontWeight: _appFontWeight,
                            letterSpacing: 0,
                          ),
                        )
                      : changeArtifactLink != null
                          ? _InlineArtifactFileLink(
                              link: changeArtifactLink,
                              onShowArtifactInReview:
                                  widget.onShowArtifactInReview,
                              onOpenBrowserTarget: widget.onOpenBrowserTarget,
                              onOpenArtifact: widget.onOpenArtifact,
                              color: titleColor,
                              fontSize: _responsiveToolCallFontSize(context),
                            )
                          : Text(
                              summary.title,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: titleColor,
                                fontSize: _responsiveToolCallFontSize(context),
                                fontWeight: _appFontWeight,
                                letterSpacing: 0,
                              ),
                            ),
                ),
                if (secondaryMeta.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      secondaryMeta,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: _muted,
                        fontSize: _responsiveToolCallFontSize(context),
                      ),
                    ),
                  ),
                ],
                if (summary.added > 0) ...[
                  const SizedBox(width: 6),
                  _ToolDeltaChip(
                    value: '+${summary.added}',
                    color: _green,
                  ),
                ],
                if (summary.removed > 0) ...[
                  const SizedBox(width: 4),
                  _ToolDeltaChip(
                    value: '-${summary.removed}',
                    color: _red,
                  ),
                ],
                if (hasDetails) ...[
                  const SizedBox(width: 4),
                  Icon(
                    _expanded
                        ? Icons.keyboard_arrow_up
                        : Icons.keyboard_arrow_down,
                    size: 16,
                    color: _muted,
                  ),
                ],
                if (statusText.isNotEmpty || success) ...[
                  const SizedBox(width: 8),
                  AnimatedSwitcher(
                    duration: const Duration(milliseconds: 160),
                    child: _ToolStatusIndicator(
                      key: ValueKey('$success:$statusText'),
                      text: statusText,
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
            if (_expanded || imageRefs.isNotEmpty) ...[
              const SizedBox(height: 8),
              if (simplifyToolName(tool.name) == 'terminal')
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
        size: 16,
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
        radius: 13,
        borderRadius: BorderRadius.circular(999),
        child: const SizedBox(
          width: 22,
          height: 22,
          child: Icon(
            Icons.stop_rounded,
            size: 14,
            color: _red,
          ),
        ),
      ),
    );
  }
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
    final label = success ? _successStatusMeta(text) : text;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (success)
          const Icon(
            Icons.check_rounded,
            size: 15,
            color: _green,
          ),
        if (label.isNotEmpty) ...[
          if (success) const SizedBox(width: 4),
          !success && label == 'running'
              ? _RunningToolRevealText(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: _responsiveToolCallFontSize(context),
                    fontWeight: _appFontWeight,
                    letterSpacing: 0,
                  ),
                )
              : Text(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: success ? _muted : color,
                    fontSize: _responsiveToolCallFontSize(context),
                    fontWeight: _appFontWeight,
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
        fontSize: _responsiveToolCallFontSize(context),
        fontWeight: _appFontWeight,
      ),
    );
  }
}
