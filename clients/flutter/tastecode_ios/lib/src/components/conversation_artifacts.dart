// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../main.dart';

class _ArtifactLinkWrap extends StatelessWidget {
  const _ArtifactLinkWrap({
    required this.links,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final List<ArtifactFileLink> links;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;

  @override
  Widget build(BuildContext context) {
    if (links.isEmpty) {
      return const SizedBox.shrink();
    }
    final visibleLinks = links.take(10).toList(growable: false);
    final imageLinks =
        visibleLinks.where(_artifactLinkIsImage).toList(growable: false);
    final fileLinks = visibleLinks
        .where((link) => !_artifactLinkIsImage(link))
        .toList(growable: false);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x0df0d35a),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x22f0d35a)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (imageLinks.isNotEmpty) ...[
            SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: Row(
                children: [
                  for (var index = 0; index < imageLinks.length; index++) ...[
                    _ToolImageAssetCard(
                      imageRef: _ToolImageAssetRef(
                        path: imageLinks[index].absolutePath,
                        url: '',
                      ),
                      runtimeBaseUrl: '',
                      labelOverride: imageLinks[index].displayPath,
                      compact: true,
                      onOpenArtifact: onOpenArtifact,
                    ),
                    if (index != imageLinks.length - 1)
                      const SizedBox(width: 8),
                  ],
                ],
              ),
            ),
            if (fileLinks.isNotEmpty) const SizedBox(height: 8),
          ],
          for (var index = 0; index < fileLinks.length; index++) ...[
            _ArtifactLinkChip(
              link: fileLinks[index],
              onShowArtifactInReview: onShowArtifactInReview,
              onOpenBrowserTarget: onOpenBrowserTarget,
              onOpenArtifact: onOpenArtifact,
            ),
            if (index != fileLinks.length - 1) const SizedBox(height: 4),
          ],
        ],
      ),
    );
  }
}

bool _artifactLinkIsImage(ArtifactFileLink link) {
  return isImageAttachmentPath(link.absolutePath) ||
      isImageAttachmentPath(link.reviewPath) ||
      isImageAttachmentPath(link.displayPath);
}

class _ArtifactLinkChip extends StatelessWidget {
  const _ArtifactLinkChip({
    required this.link,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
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
          message: 'Left click to review, right click for actions',
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
            child: Row(
              children: [
                const Icon(
                  Icons.insert_drive_file_outlined,
                  size: 13,
                  color: _text,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    link.displayPath,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 12,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _InlineArtifactFileLink extends StatelessWidget {
  const _InlineArtifactFileLink({
    required this.link,
    required this.onShowArtifactInReview,
    required this.onOpenBrowserTarget,
    required this.onOpenArtifact,
    this.color = _blue,
    this.fontSize = 12,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final Color color;
  final double fontSize;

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
        child: Text(
          link.displayPath,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: color,
            fontSize: fontSize,
            fontWeight: _appFontWeight,
            decoration: TextDecoration.underline,
            decorationColor: color,
          ),
        ),
      ),
    );
  }
}

class _AnimatedDots extends StatefulWidget {
  const _AnimatedDots({required this.color});

  final Color color;

  @override
  State<_AnimatedDots> createState() => _AnimatedDotsState();
}

class _AnimatedDotsState extends State<_AnimatedDots>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 900),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        return Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (var index = 0; index < 3; index++)
              Opacity(
                opacity: _dotOpacity(index),
                child: Container(
                  width: 4,
                  height: 4,
                  margin: EdgeInsets.only(right: index == 2 ? 0 : 4),
                  decoration: BoxDecoration(
                    color: widget.color,
                    shape: BoxShape.circle,
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  double _dotOpacity(int index) {
    final shifted = (_controller.value + (index * 0.18)) % 1.0;
    if (shifted < 0.5) {
      return 0.3 + shifted * 1.4;
    }
    return 1.0 - ((shifted - 0.5) * 1.2).clamp(0.0, 0.7);
  }
}

class _WorkingPulse extends StatefulWidget {
  const _WorkingPulse({
    required this.size,
    required this.color,
  });

  final double size;
  final Color color;

  @override
  State<_WorkingPulse> createState() => _WorkingPulseState();
}

class _WorkingPulseState extends State<_WorkingPulse>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1050),
    )..repeat(reverse: true);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, _) {
        final scale = 0.72 + (_controller.value * 0.28);
        final haloOpacity = 0.08 + (_controller.value * 0.22);
        return SizedBox(
          width: widget.size,
          height: widget.size,
          child: Stack(
            alignment: Alignment.center,
            children: [
              Transform.scale(
                scale: scale,
                child: Container(
                  width: widget.size,
                  height: widget.size,
                  decoration: BoxDecoration(
                    color: widget.color.withValues(alpha: haloOpacity),
                    shape: BoxShape.circle,
                  ),
                ),
              ),
              Container(
                width: widget.size * 0.48,
                height: widget.size * 0.48,
                decoration: BoxDecoration(
                  color: widget.color,
                  shape: BoxShape.circle,
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}
