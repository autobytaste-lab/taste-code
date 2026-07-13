// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class PluginRichResultCard extends StatelessWidget {
  const PluginRichResultCard({super.key, required this.result});

  final PluginRichResult result;

  @override
  Widget build(BuildContext context) => _PluginRichResultCard(result: result);
}

class _PluginRichResultCard extends StatelessWidget {
  const _PluginRichResultCard({required this.result});

  final PluginRichResult result;

  @override
  Widget build(BuildContext context) {
    final display = result.display;
    final title = display.title.trim().isEmpty
        ? '${pluginRichMediaKindValue(display.kind)} result'
        : display.title.trim();
    final sourceLabel = result.sourceType == PluginRichMediaSourceType.remoteUrl
        ? 'remote URL'
        : result.sourceType == PluginRichMediaSourceType.localPath
            ? 'local file'
            : 'unsupported source';
    final pluginLabel = [
      displayPluginName(result.provenance),
      result.provenance.toolName.trim(),
    ].where((part) => part.isNotEmpty).join(' • ');
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.panel,
        borderRadius: BorderRadius.circular(14),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.72)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              _PluginRichMediaKindBadge(kind: display.kind),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontWeight: tcAppStrongFontWeight,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Text(
                sourceLabel,
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
            ],
          ),
          if (pluginLabel.isNotEmpty) ...[
            const SizedBox(height: 6),
            Text(
              pluginLabel,
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
          ],
          const SizedBox(height: 10),
          if (result.canRender)
            _PluginRichMediaPreview(result: result)
          else
            _PluginRichMediaError(result: result),
          const SizedBox(height: 8),
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            childrenPadding: EdgeInsets.zero,
            title: Text(
              'Raw details',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            ),
            children: [
              Align(
                alignment: Alignment.centerLeft,
                child: SelectableText(
                  result.rawOutput.trim().isEmpty
                      ? '(no raw output)'
                      : result.rawOutput,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: responsiveToolCallDetailFontSize(context),
                    fontFamily: 'monospace',
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

String displayPluginName(PluginToolProvenance provenance) {
  return provenance.pluginId.trim().isNotEmpty
      ? provenance.pluginId.trim()
      : provenance.serverName.trim();
}

class _PluginRichMediaKindBadge extends StatelessWidget {
  const _PluginRichMediaKindBadge({required this.kind});

  final PluginRichMediaKind kind;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: tcChatAccentBlue.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        pluginRichMediaKindValue(kind).toUpperCase(),
        style: const TextStyle(
          color: tcChatAccentBlue,
          fontSize: 10,
          fontWeight: FontWeight.w700,
          letterSpacing: 0.4,
        ),
      ),
    );
  }
}

class _PluginRichMediaPreview extends StatelessWidget {
  const _PluginRichMediaPreview({required this.result});

  final PluginRichResult result;

  @override
  Widget build(BuildContext context) {
    switch (result.display.kind) {
      case PluginRichMediaKind.audio:
        return _PluginRichMediaShell(
          icon: Icons.graphic_eq,
          title: 'Audio playback',
          source: _safeSourceLabel(result.display.source),
        );
      case PluginRichMediaKind.video:
        return _PluginRichMediaShell(
          icon: Icons.movie_outlined,
          title: 'Video preview',
          source: _safeSourceLabel(result.display.source),
        );
      case PluginRichMediaKind.image:
        final imageSource = result.display.source.trim();
        final cacheHeight =
            (180 * MediaQuery.devicePixelRatioOf(context)).round();
        if (result.sourceType == PluginRichMediaSourceType.remoteUrl) {
          return ClipRRect(
            borderRadius: BorderRadius.circular(10),
            child: Image.network(
              imageSource,
              height: 180,
              fit: BoxFit.contain,
              cacheHeight: cacheHeight,
              loadingBuilder: (context, child, progress) {
                if (progress == null) return child;
                return _PluginRichMediaShell(
                  icon: Icons.broken_image_outlined,
                  title: 'Loading image…',
                  source: _safeSourceLabel(imageSource),
                );
              },
              errorBuilder: (context, error, stackTrace) =>
                  _PluginRichMediaShell(
                icon: Icons.broken_image_outlined,
                title: 'Image preview',
                source: _safeSourceLabel(imageSource),
              ),
            ),
          );
        } else {
          return _PluginLocalImagePreview(
            source: imageSource,
            cacheHeight: cacheHeight,
          );
        }
    }
  }
}

/// Renders a plugin rich-media image sourced from the local filesystem.
/// Resolves [io.File.existsSync] once in [initState] instead of on every
/// build so the UI isolate isn't blocked.
class _PluginLocalImagePreview extends StatefulWidget {
  const _PluginLocalImagePreview({
    required this.source,
    required this.cacheHeight,
  });

  final String source;
  final int cacheHeight;

  @override
  State<_PluginLocalImagePreview> createState() =>
      _PluginLocalImagePreviewState();
}

class _PluginLocalImagePreviewState extends State<_PluginLocalImagePreview> {
  late final bool _exists = !kIsWeb && io.File(widget.source).existsSync();

  @override
  Widget build(BuildContext context) {
    if (!_exists) {
      return ClipRRect(
        borderRadius: BorderRadius.circular(10),
        child: _PluginRichMediaShell(
          icon: Icons.broken_image_outlined,
          title: 'Image preview',
          source: _safeSourceLabel(widget.source),
        ),
      );
    }
    return ClipRRect(
      borderRadius: BorderRadius.circular(10),
      child: Image.file(
        io.File(widget.source),
        height: 180,
        fit: BoxFit.contain,
        cacheHeight: widget.cacheHeight,
        errorBuilder: (context, error, stackTrace) => _PluginRichMediaShell(
          icon: Icons.broken_image_outlined,
          title: 'Image preview',
          source: _safeSourceLabel(widget.source),
        ),
      ),
    );
  }
}

class _PluginRichMediaShell extends StatelessWidget {
  const _PluginRichMediaShell({
    required this.icon,
    required this.title,
    required this.source,
  });

  final IconData icon;
  final String title;
  final String source;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        borderRadius: BorderRadius.circular(10),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.64)),
      ),
      child: Row(
        children: [
          Icon(icon, color: tcChatAccentBlue, size: 22),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, style: TextStyle(color: context.tcPalette.text)),
                const SizedBox(height: 3),
                Text(
                  source,
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 12),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _PluginRichMediaError extends StatelessWidget {
  const _PluginRichMediaError({required this.result});

  final PluginRichResult result;

  @override
  Widget build(BuildContext context) {
    return _PluginRichMediaShell(
      icon: Icons.block_outlined,
      title: 'Cannot render media',
      source: result.blockReason.trim().isEmpty
          ? 'media result is not available'
          : result.blockReason.trim(),
    );
  }
}

String _safeSourceLabel(String source) {
  final trimmed = source.trim();
  if (trimmed.isEmpty) {
    return 'no source';
  }
  if (classifyPluginRichMediaSource(trimmed) ==
      PluginRichMediaSourceType.localPath) {
    final segments = trimmed
        .split(RegExp(r'[/\\]+'))
        .where((part) => part.isNotEmpty)
        .toList();
    return segments.isEmpty ? 'local file' : segments.last;
  }
  return trimmed;
}
