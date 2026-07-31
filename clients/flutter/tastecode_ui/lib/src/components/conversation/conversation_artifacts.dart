// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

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
    // RepaintBoundary prevents this image-heavy subtree from being re-painted
    // when streaming rebuilds affect the rest of the conversation message.
    return RepaintBoundary(
      child: Container(
        width: double.infinity,
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: Colors.transparent,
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
    final fileIcon = getFileIcon(link.displayPath);
    final language = getLanguageForExtension(link.displayPath);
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
                fileIcon.toIconWithLanguage(
                  size: 13,
                  language: language,
                  languageColor: context.tcPalette.muted,
                  fontSize: 10,
                ),
                const SizedBox(width: 6),
                Expanded(
                  child: Text(
                    link.displayPath,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 12,
                      fontWeight: tcAppFontWeight,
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
    this.color,
    this.fontSize = 12,
  });

  final ArtifactFileLink link;
  final ValueChanged<String> onShowArtifactInReview;
  final ValueChanged<String> onOpenBrowserTarget;
  final Future<void> Function(String path, ArtifactOpenAction action)
      onOpenArtifact;
  final Color? color;
  final double fontSize;

  @override
  Widget build(BuildContext context) {
    final fileIcon = getFileIcon(link.displayPath);
    final language = getLanguageForExtension(link.displayPath);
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
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              fileIcon.toIconWithLanguage(
                size: fontSize,
                language: language,
                languageColor: color ?? context.tcPalette.muted,
                fontSize: fontSize - 1,
              ),
              const SizedBox(width: 4),
              Flexible(
                child: Text(
                  link.displayPath,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: color ?? context.tcPalette.text,
                    fontSize: fontSize,
                    fontWeight: tcAppFontWeight,
                    decoration: TextDecoration.underline,
                    decorationColor: color ?? context.tcPalette.text,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
