// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../tastecode_ui.dart';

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
        ? tcRed
        : tool.running
            ? tcToolRunningText
            : tcGreen;
    final titleColor = failed
        ? tcRed
        : tool.running
            ? tcToolRunningText
            : tcToolDoneText;
    final success = toolLineSucceeded(tool);
    final hasDetails = tool.input.trim().isNotEmpty ||
        tool.output.trim().isNotEmpty ||
        imageRefs.isNotEmpty;
    final previewUrls = detectLocalPreviewUrls(
      '${tool.input}\\n${terminalToolDisplayOutput(tool)}',
      sourceKey: tool.key,
    );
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
                            fontSize: responsiveToolCallFontSize(context),
                            fontWeight: tcAppFontWeight,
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
                              fontSize: responsiveToolCallFontSize(context),
                            )
                          : Text(
                              summary.title,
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
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: tcMuted,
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
                    size: 16,
                    color: tcMuted,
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
            if (previewUrls.isNotEmpty) ...[
              const SizedBox(height: 6),
              _ToolBrowserPreviewActions(
                urls: previewUrls,
                onOpenBrowserTarget: widget.onOpenBrowserTarget,
              ),
            ],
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
            color: tcRed,
          ),
        ),
      ),
    );
  }
}

class _ToolBrowserPreviewActions extends StatelessWidget {
  const _ToolBrowserPreviewActions({
    required this.urls,
    required this.onOpenBrowserTarget,
  });

  final List<DetectedPreviewUrl> urls;
  final ValueChanged<String> onOpenBrowserTarget;

  @override
  Widget build(BuildContext context) {
    if (urls.isEmpty) {
      return const SizedBox.shrink();
    }
    if (urls.length == 1) {
      final url = urls.single;
      return Align(
        alignment: Alignment.centerLeft,
        child: TextButton.icon(
          key: const ValueKey('tool-open-browser-preview'),
          onPressed: () => onOpenBrowserTarget(url.uri.toString()),
          icon: const Icon(Icons.web_asset_outlined, size: 14),
          label:
              Text('${browserPreviewActionLabel(urls)} · ${url.displayLabel}'),
        ),
      );
    }
    return Align(
      alignment: Alignment.centerLeft,
      child: PopupMenuButton<String>(
        key: const ValueKey('tool-open-browser-preview-menu'),
        tooltip: 'Open Browser preview',
        color: tcSurface,
        onSelected: onOpenBrowserTarget,
        itemBuilder: (context) => [
          for (final url in urls)
            PopupMenuItem(
              value: url.uri.toString(),
              child: Text(url.displayLabel),
            ),
        ],
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              const Icon(Icons.web_asset_outlined, size: 14, color: tcBlue),
              const SizedBox(width: 6),
              Text(
                browserPreviewActionLabel(urls),
                style: const TextStyle(color: tcBlue, fontSize: 12),
              ),
            ],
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
    final label = success ? successStatusMeta(text) : text;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (success)
          const Tooltip(
            message: 'success',
            child: Icon(
              Icons.check_rounded,
              size: 15,
              color: tcGreen,
            ),
          ),
        if (label.isNotEmpty) ...[
          if (success) const SizedBox(width: 4),
          !success && label == 'running'
              ? _RunningToolRevealText(
                  label,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: responsiveToolCallFontSize(context),
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                )
              : Text(
                  label,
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
