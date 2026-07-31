// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from conversation.dart to keep conversation UI maintainable.
part of '../../tastecode_ui.dart';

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
    final label = firstNonEmpty([
      labelOverride ?? '',
      _toolImageAssetLabel(imageRef),
    ]);
    final previewHeight = compact ? 96.0 : 220.0;
    final fallback = _ToolImageAssetFallback(
      label: label,
      height: compact ? 96.0 : 120.0,
    );
    Widget preview;
    // Decode image to display height rather than native resolution. Width is
    // unconstrained so we only cap the height; aspect ratio is preserved.
    final cacheHeight =
        (previewHeight * MediaQuery.devicePixelRatioOf(context)).round();
    if (exists && file != null) {
      // Decode at target display resolution instead of native. The container
      // is double.infinity width but clipped to 176–420, so cap both axes.
      final cacheWidth =
          ((compact ? 176.0 : 420.0) * MediaQuery.devicePixelRatioOf(context))
              .round();
      preview = Image.file(
        file,
        width: double.infinity,
        height: previewHeight,
        fit: compact ? BoxFit.cover : BoxFit.contain,
        cacheWidth: cacheWidth,
        cacheHeight: cacheHeight,
        errorBuilder: (context, error, stackTrace) => fallback,
      );
    } else if (imageUrl.isNotEmpty) {
      preview = Image.network(
        imageUrl,
        width: double.infinity,
        height: previewHeight,
        fit: compact ? BoxFit.cover : BoxFit.contain,
        cacheHeight: cacheHeight,
        errorBuilder: (context, error, stackTrace) => fallback,
      );
    } else {
      preview = fallback;
    }
    return Container(
      width: compact ? 176 : double.infinity,
      constraints: compact ? null : const BoxConstraints(maxWidth: 420),
      decoration: BoxDecoration(
        color: Colors.transparent,
        border: Border.all(color: tcLine.withValues(alpha: 0.7)),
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
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: context.tcPalette.line)),
            ),
            child: Row(
              children: [
                Icon(Icons.image_outlined,
                    size: 15, color: context.tcPalette.text),
                const SizedBox(width: 6),
                Expanded(
                  child: SelectableText(
                    label,
                    maxLines: 1,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: responsiveToolCallDetailFontSize(context),
                      fontWeight: tcAppFontWeight,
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
                        fontSize: responsiveToolCallDetailFontSize(context),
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
      color: Colors.transparent,
      padding: const EdgeInsets.all(12),
      child: Text(
        'Image asset: $label',
        textAlign: TextAlign.center,
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: context.tcPalette.muted,
          fontSize: responsiveToolCallDetailFontSize(context),
          fontWeight: tcAppFontWeight,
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
      ? defaultApiBaseUrl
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
        ? tcGreen
        : removed
            ? tcRed
            : tcMuted;
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 2),
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
      child: Text(
        line,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: responsiveToolCallDetailFontSize(context),
          height: 1.25,
          fontFamily: 'monospace',
          fontWeight: added || removed ? tcAppFontWeight : tcAppFontWeight,
        ),
      ),
    );
  }
}

class _ShortDetailLine extends StatelessWidget {
  const _ShortDetailLine({
    required this.label,
    required this.value,
    this.color = tcMuted,
  });

  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final displayValue = previewText(value, max: 260);
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          SizedBox(
            width: 64,
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: responsiveToolCallFontSize(context),
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Expanded(
            child: Tooltip(
              message: value,
              waitDuration: const Duration(milliseconds: 450),
              child: Text(
                displayValue,
                maxLines: 1,
                softWrap: false,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: color,
                  fontSize: responsiveToolCallDetailFontSize(context),
                  height: 1.25,
                  fontFamily: 'monospace',
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
