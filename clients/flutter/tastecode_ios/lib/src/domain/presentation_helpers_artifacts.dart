// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

enum ArtifactOpenAction {
  browserTab,
  externalBrowser,
  finder,
  terminal,
  vscode,
  copyPath
}

class ArtifactFileLink {
  const ArtifactFileLink({
    required this.displayPath,
    required this.reviewPath,
    required this.absolutePath,
  });

  factory ArtifactFileLink.fromPath(String path, String workspacePath) {
    final reviewPath = artifactReviewPath(path, workspacePath);
    final displayPath = reviewPath.trim().isEmpty ? path.trim() : reviewPath;
    return ArtifactFileLink(
      displayPath: displayPath,
      reviewPath: reviewPath,
      absolutePath: artifactAbsolutePath(path, workspacePath),
    );
  }

  final String displayPath;
  final String reviewPath;
  final String absolutePath;
}

Future<void> showArtifactLinkMenu(
  BuildContext context,
  Offset position,
  ArtifactFileLink link,
  Future<void> Function(String path, ArtifactOpenAction action) onOpenArtifact,
) async {
  final selected = await showMenu<ArtifactOpenAction>(
    context: context,
    position: RelativeRect.fromLTRB(
      position.dx,
      position.dy,
      position.dx,
      position.dy,
    ),
    color: _surface,
    items: [
      if (isBrowserPreviewablePath(link.reviewPath)) ...const [
        PopupMenuItem(
          value: ArtifactOpenAction.browserTab,
          child: _ArtifactMenuRow(
            icon: Icons.web_asset_outlined,
            label: 'Open in browser tab',
          ),
        ),
        PopupMenuItem(
          value: ArtifactOpenAction.externalBrowser,
          child: _ArtifactMenuRow(
            icon: Icons.open_in_browser,
            label: 'Open in external browser',
          ),
        ),
        PopupMenuDivider(),
      ],
      const PopupMenuItem(
        value: ArtifactOpenAction.finder,
        child: _ArtifactMenuRow(
          icon: Icons.folder_open_outlined,
          label: 'Reveal in Finder',
        ),
      ),
      const PopupMenuItem(
        value: ArtifactOpenAction.terminal,
        child: _ArtifactMenuRow(
          icon: Icons.terminal,
          label: 'Open in Terminal',
        ),
      ),
      const PopupMenuItem(
        value: ArtifactOpenAction.vscode,
        child: _ArtifactMenuRow(
          icon: Icons.code,
          label: 'Open in VS Code',
        ),
      ),
      const PopupMenuDivider(),
      const PopupMenuItem(
        value: ArtifactOpenAction.copyPath,
        child: _ArtifactMenuRow(
          icon: Icons.copy,
          label: 'Copy path',
        ),
      ),
    ],
  );
  if (selected == null) {
    return;
  }
  await onOpenArtifact(link.reviewPath, selected);
}

class _ArtifactMenuRow extends StatelessWidget {
  const _ArtifactMenuRow({
    required this.icon,
    required this.label,
  });

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(icon, size: 16, color: _muted),
        const SizedBox(width: 10),
        Text(
          label,
          style: const TextStyle(
            color: _text,
            fontSize: 13,
            fontWeight: _appFontWeight,
          ),
        ),
      ],
    );
  }
}

double contextProgressPercent({required int used, required int max}) {
  if (max <= 0) {
    return 0;
  }
  return (used / max).clamp(0.0, 1.0).toDouble();
}

int displayContextUsed({required int used, required int max}) {
  if (max > 0 && used > max) {
    return max;
  }
  return used < 0 ? 0 : used;
}

String formatContextUsage({
  required int used,
  required int max,
  bool overLimit = false,
}) {
  final clamped = displayContextUsed(used: used, max: max);
  final suffix = overLimit || (max > 0 && used > max) ? '+' : '';
  return '${formatContextTokens(clamped)}$suffix';
}

RuntimeContext? freshChatRuntimeContext(RuntimeSession? session) {
  if (session == null) {
    return null;
  }
  return RuntimeContext(used: 0, max: session.contextMax);
}

String newLocalChatId(int sequence, {DateTime? now}) {
  final timestamp = (now ?? DateTime.now()).microsecondsSinceEpoch;
  return 'local-$timestamp-$sequence';
}

String formatContextTokens(int tokens) {
  if (tokens >= 1000000) {
    final value = tokens / 1000000;
    return '${value.toStringAsFixed(value >= 10 ? 0 : 1)}m';
  }
  if (tokens >= 1000) {
    return '${(tokens / 1000).round()}k';
  }
  return tokens.toString();
}

String assistantTurnStatusLabel(ChatMessage message, DateTime now) {
  if (!message.turnDone) {
    return '* ${_assistantActiveTurnState(message)}';
  }
  return 'Worked for ${formatTurnDuration(message.elapsed(now))}';
}

String _assistantActiveTurnState(ChatMessage message) {
  final elements = message.displayElements;
  for (final element in elements.reversed) {
    if (element.kind == ConversationElementKind.text &&
        element.text.trim().isNotEmpty) {
      return 'Answering';
    }
    if (element.kind == ConversationElementKind.tool) {
      return (element.tool?.running ?? false) ? 'Running tool' : 'Using Tool';
    }
  }
  final hasRunningTool = message.tools.values.any((tool) => tool.running);
  if (hasRunningTool) {
    return 'Running tool';
  }
  if (message.tools.isNotEmpty) {
    return 'Using Tool';
  }
  if (message.text.trim().isNotEmpty) {
    return 'Answering';
  }
  return 'Thinking';
}

String formatConversationMessageTimestamp(ChatMessage message) {
  return formatConversationDateTime(message.startedAt);
}

String formatConversationDateTime(DateTime value) {
  final local = value.toLocal();
  final year = local.year.toString().padLeft(4, '0');
  final month = local.month.toString().padLeft(2, '0');
  final day = local.day.toString().padLeft(2, '0');
  final hour = local.hour.toString().padLeft(2, '0');
  final minute = local.minute.toString().padLeft(2, '0');
  return '$year-$month-$day $hour:$minute';
}

String formatTurnDuration(Duration duration) {
  if (duration.isNegative) {
    duration = Duration.zero;
  }
  final milliseconds = duration.inMilliseconds;
  if (milliseconds < 1000) {
    return '${milliseconds}ms';
  }
  if (duration.inMinutes < 1) {
    return '${(milliseconds / 1000).toStringAsFixed(1)}s';
  }
  if (duration.inHours < 1) {
    return '${duration.inMinutes}m ${duration.inSeconds.remainder(60)}s';
  }
  return '${duration.inHours}h ${duration.inMinutes.remainder(60)}m';
}

List<String> extractToolPaths(String raw) {
  final paths = <String>{};
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return const [];
  }
  try {
    _collectPaths(jsonDecode(trimmed), paths);
  } catch (_) {
    for (final match in RegExp(
      r'((?:[\w.-]+/)+[\w.@-]+\.[A-Za-z0-9]+)',
    ).allMatches(trimmed)) {
      paths.add(match.group(1)!);
    }
  }
  return paths.take(12).toList();
}

List<ArtifactFileLink> extractArtifactFileLinks(
  String raw,
  String workspacePath,
) {
  final links = <ArtifactFileLink>[];
  final seen = <String>{};
  for (final candidate in extractArtifactFilePathCandidates(raw)) {
    final link = ArtifactFileLink.fromPath(candidate, workspacePath);
    final key = normalizeArtifactComparePath(link.reviewPath);
    if (key.isEmpty || !seen.add(key)) {
      continue;
    }
    links.add(link);
  }
  return links.take(12).toList(growable: false);
}

List<String> extractArtifactFilePathCandidates(String raw) {
  final text = raw.trim();
  if (text.isEmpty) {
    return const [];
  }
  final candidates = <String>{};
  for (final match in RegExp(
    r'''(?:(?:/[^\s`"'<>()\[\]{}]+)|(?:(?:\.{1,2}/)?(?:[\w.-]+/)+[^\s`"'<>()\[\]{}]+))''',
  ).allMatches(text)) {
    if (match.start >= 1 && text.substring(0, match.start).endsWith(':')) {
      continue;
    }
    final value = cleanArtifactCandidate(match.group(0) ?? '');
    if (looksLikeArtifactFilePath(value)) {
      candidates.add(value);
    }
  }
  return candidates.toList(growable: false);
}

String cleanArtifactCandidate(String raw) {
  var value = raw.trim();
  while (value.isNotEmpty && RegExp(r'''[.,;:!?'"`\])}>]$''').hasMatch(value)) {
    value = value.substring(0, value.length - 1).trimRight();
  }
  return value;
}

bool looksLikeArtifactFilePath(String value) {
  final path = value.trim();
  if (path.isEmpty || _looksLikeExternalLink(path)) {
    return false;
  }
  if (path.contains('://') || path.startsWith('//')) {
    return false;
  }
  final base = _basename(path).toLowerCase();
  if (base.isEmpty || base == '.' || base == '..') {
    return false;
  }
  if (base == 'dockerfile' || base == 'makefile') {
    return true;
  }
  return RegExp(
    r'''\.(go|dart|ts|tsx|js|jsx|mjs|cjs|py|md|json|yaml|yml|toml|rs|css|scss|sass|html|htm|sh|bash|zsh|fish|txt|lock|sql|xml|swift|kt|kts|java|c|cc|cpp|h|hpp|rb|php|vue|svelte|env|gradle|plist|proto|graphql|gql|png|jpg|jpeg|gif|webp|bmp|heic|heif|svg|pdf|csv|mp4|mov|webm|mp3|wav|m4a|srt|vtt)$''',
  ).hasMatch(base);
}

bool _isMarkdownArtifactPath(String path) {
  return _basename(path).toLowerCase().endsWith('.md');
}

bool _looksLikeExternalLink(String value) {
  final lower = value.trim().toLowerCase();
  return lower.startsWith('http://') ||
      lower.startsWith('https://') ||
      lower.startsWith('mailto:') ||
      lower.startsWith('tel:');
}

bool isHttpUrl(String value) {
  final uri = Uri.tryParse(value.trim());
  return uri != null && (uri.scheme == 'http' || uri.scheme == 'https');
}

bool isBrowserPreviewablePath(String path) {
  final base = _basename(path).toLowerCase();
  return base.endsWith('.html') || base.endsWith('.htm');
}

bool isBrowserPreviewableTarget(String value) {
  final target = value.trim();
  return isHttpUrl(target) || isBrowserPreviewablePath(target);
}

Uri browserUriForTarget(String target, String workspacePath) {
  final value = target.trim();
  if (isHttpUrl(value)) {
    return Uri.parse(value);
  }
  return Uri.file(artifactAbsolutePath(value, workspacePath));
}

String markdownArtifactPath(String href, String workspacePath) {
  final value = href.trim();
  if (value.isEmpty || _looksLikeExternalLink(value)) {
    return '';
  }
  if (value.startsWith('artifact://')) {
    final encoded = value.substring('artifact://'.length);
    return Uri.decodeComponent(encoded);
  }
  final path = cleanArtifactCandidate(value);
  return looksLikeArtifactFilePath(path)
      ? artifactReviewPath(path, workspacePath)
      : '';
}

String artifactAbsolutePath(String path, String workspacePath) {
  var value = cleanArtifactCandidate(path).replaceAll('\\', '/');
  if (value.isEmpty) {
    return '';
  }
  if (value.startsWith('~/') && !kIsWeb) {
    final home = io.Platform.environment['HOME'] ?? '';
    if (home.isNotEmpty) {
      value = joinWorkspacePath(home, [value.substring(2)]);
    }
  }
  final isWindowsAbsolute = RegExp(r'^[A-Za-z]:[\\/]').hasMatch(value);
  if (value.startsWith('/') || isWindowsAbsolute) {
    return normalizeWorkspacePath(value);
  }
  final workspace = normalizeWorkspacePath(workspacePath);
  if (workspace.isEmpty) {
    return normalizeWorkspacePath(value);
  }
  return normalizeWorkspacePath(joinWorkspacePath(workspace, [value]));
}

String artifactReviewPath(String path, String workspacePath) {
  final original = cleanArtifactCandidate(path).replaceAll('\\', '/');
  if (original.isEmpty) {
    return '';
  }
  final workspace = normalizeWorkspacePath(workspacePath).replaceAll('\\', '/');
  final absolute =
      artifactAbsolutePath(original, workspacePath).replaceAll('\\', '/');
  if (workspace.isNotEmpty) {
    final prefix = workspace.endsWith('/') ? workspace : '$workspace/';
    if (absolute == workspace) {
      return _basename(absolute);
    }
    if (absolute.startsWith(prefix)) {
      return absolute.substring(prefix.length);
    }
  }
  if (!original.startsWith('/') && !RegExp(r'^[A-Za-z]:/').hasMatch(original)) {
    return normalizeArtifactComparePath(original);
  }
  return absolute;
}

String normalizeArtifactComparePath(String path) {
  return cleanArtifactCandidate(path)
      .replaceAll('\\', '/')
      .replaceAll(RegExp(r'/+'), '/')
      .replaceFirst(RegExp(r'^\./'), '')
      .trim();
}

bool artifactPathMatchesDiff(String selectedPath, String diffPath) {
  final selected = normalizeArtifactComparePath(selectedPath);
  final diff = normalizeArtifactComparePath(diffPath);
  if (selected.isEmpty || diff.isEmpty) {
    return false;
  }
  if (selected == diff) {
    return true;
  }
  return selected.endsWith('/$diff') || diff.endsWith('/$selected');
}

Future<String> openArtifactPath(
  String absolutePath,
  ArtifactOpenAction action,
) async {
  final target = normalizeWorkspacePath(absolutePath);
  if (target.isEmpty) {
    return '';
  }
  if (kIsWeb) {
    switch (action) {
      case ArtifactOpenAction.browserTab:
      case ArtifactOpenAction.copyPath:
        return '';
      case ArtifactOpenAction.externalBrowser:
      case ArtifactOpenAction.finder:
      case ArtifactOpenAction.terminal:
      case ArtifactOpenAction.vscode:
        throw UnsupportedError('Opening local files is unavailable on web');
    }
  }
  switch (action) {
    case ArtifactOpenAction.browserTab:
      return '';
    case ArtifactOpenAction.externalBrowser:
      await openExternalBrowser(Uri.file(target).toString());
      return 'Opened in external browser';
    case ArtifactOpenAction.finder:
      if (io.Platform.isMacOS) {
        final args = await io.File(target).exists()
            ? ['-R', target]
            : [await artifactParentDirectory(target)];
        await runOpenArtifactProcess('/usr/bin/open', args);
        return 'Opened in Finder';
      }
      final command = io.Platform.isWindows ? 'explorer' : 'xdg-open';
      await runOpenArtifactProcess(
          command, [await artifactParentDirectory(target)]);
      return 'Opened folder';
    case ArtifactOpenAction.terminal:
      final directory = await artifactParentDirectory(target);
      if (io.Platform.isMacOS) {
        await runOpenArtifactProcess(
            '/usr/bin/open', ['-a', 'Terminal', directory]);
        return 'Opened in Terminal';
      }
      if (io.Platform.isWindows) {
        await runOpenArtifactProcess(
            'cmd', ['/c', 'start', 'cmd', '/K', 'cd', '/d', directory]);
        return 'Opened in Terminal';
      }
      await runOpenArtifactProcess(
          'x-terminal-emulator', ['--working-directory', directory]);
      return 'Opened in Terminal';
    case ArtifactOpenAction.vscode:
      try {
        await runOpenArtifactProcess('code', ['-g', target]);
      } catch (_) {
        if (!io.Platform.isMacOS) {
          rethrow;
        }
        await runOpenArtifactProcess(
            '/usr/bin/open', ['-a', 'Visual Studio Code', target]);
      }
      return 'Opened in VS Code';
    case ArtifactOpenAction.copyPath:
      return '';
  }
}

Future<String> artifactParentDirectory(String absolutePath) async {
  if (kIsWeb) {
    final parts = normalizeWorkspacePath(absolutePath)
        .split(RegExp(r'[/\\]+'))
        .where((part) => part.trim().isNotEmpty)
        .toList();
    if (parts.isEmpty) {
      return '';
    }
    return parts.take(parts.length - 1).join('/');
  }
  final directory = io.Directory(absolutePath);
  if (await directory.exists()) {
    return normalizeWorkspacePath(directory.path);
  }
  return normalizeWorkspacePath(io.File(absolutePath).parent.path);
}

Future<void> openExternalBrowser(String target) async {
  final value = target.trim();
  if (value.isEmpty || kIsWeb) {
    return;
  }
  if (io.Platform.isMacOS) {
    await runOpenArtifactProcess('/usr/bin/open', [value]);
    return;
  }
  if (io.Platform.isWindows) {
    await runOpenArtifactProcess('cmd', ['/c', 'start', '', value]);
    return;
  }
  await runOpenArtifactProcess('xdg-open', [value]);
}

Future<void> runOpenArtifactProcess(String command, List<String> args) async {
  if (kIsWeb) {
    throw UnsupportedError('Running local processes is unavailable on web');
  }
  final result = await io.Process.run(command, args);
  final stderr = result.stderr?.toString().trim() ?? '';
  final stdout = result.stdout?.toString().trim() ?? '';
  if (result.exitCode != 0) {
    throw Exception(stderr.isNotEmpty
        ? stderr
        : stdout.isNotEmpty
            ? stdout
            : '$command exited ${result.exitCode}');
  }
}

void _collectPaths(Object? value, Set<String> paths) {
  if (value is Map) {
    for (final entry in value.entries) {
      final key = entry.key.toString().toLowerCase();
      final item = entry.value;
      if ((key.contains('path') || key == 'file') && item != null) {
        final text = item.toString();
        if (_looksLikePath(text)) {
          paths.add(text);
        }
      }
      _collectPaths(item, paths);
    }
  } else if (value is List) {
    for (final item in value) {
      _collectPaths(item, paths);
    }
  } else if (value is String && _looksLikePath(value)) {
    paths.add(value);
  }
}

bool _looksLikePath(String value) {
  return value.contains('/') ||
      RegExp(r'\.(go|dart|ts|tsx|js|jsx|py|md|json|yaml|yml|toml|rs|css|html)$')
          .hasMatch(value);
}

bool _hasPatchChangeInput(String raw) {
  return _patchToolFilePath(raw).isNotEmpty;
}

String _patchToolFilePath(String raw) {
  final match = RegExp(
    r'^\*\*\* (?:Add|Update|Delete) File:\s*(.+)$',
    multiLine: true,
  ).firstMatch(raw);
  return match?.group(1)?.trim() ?? '';
}

String _patchToolVerb(String raw) {
  final match = RegExp(
    r'^\*\*\* (Add|Update|Delete) File:',
    multiLine: true,
  ).firstMatch(raw);
  return switch (match?.group(1)) {
    'Add' => 'created',
    'Update' => 'edited',
    'Delete' => 'deleted',
    _ => '',
  };
}

String _basename(String path) {
  final parts = path.split(RegExp(r'[/\\]+'));
  return parts.isEmpty ? path : parts.last;
}
