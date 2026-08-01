// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

double contextProgressPercent({required int used, required int max}) {
  if (max <= 0) {
    return 0;
  }
  return (used / max).clamp(0.0, 1.0).toDouble();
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

bool runtimeContextDisplayChanged(
  RuntimeContext previous,
  RuntimeContext next,
) {
  if (previous.max != next.max || previous.overLimit != next.overLimit) {
    return true;
  }
  if (next.overLimit) {
    return false;
  }
  if (next.max > 0) {
    return _contextProgressBucket(previous.used, previous.max) !=
        _contextProgressBucket(next.used, next.max);
  }

  // Unknown-window providers only show the used token count. Keep updates coarse
  // so high-frequency context events cannot rebuild the whole chat on every
  // small accounting change.
  return (previous.rawUsed - next.rawUsed).abs() >= 1024;
}

int _contextProgressBucket(int used, int max) {
  if (max <= 0) {
    return 0;
  }
  final clampedUsed = displayContextUsed(used: used, max: max);
  final percentage = ((clampedUsed * 100) ~/ max).clamp(0, 100);
  // Coarse buckets for large windows to avoid excessive rebuilds.
  // At 256k, 5% buckets give ~20 bands; at 128k+ use 2%, below that use 1%.
  final bucketSize = max >= 256000 ? 5 : (max >= 128000 ? 2 : 1);
  return percentage - (percentage % bucketSize);
}

String formatRuntimeContextOverLimitNotice(RuntimeContext context) {
  if (!context.overLimit || context.max <= 0) {
    return '';
  }
  final rawUsed = math.max(context.rawUsed, context.used);
  return 'Context warning: context window over limit '
      '(${formatContextTokens(rawUsed)} used, limit '
      '${formatContextTokens(context.max)}). The runtime may compact '
      'automatically before continuing.';
}

String formatRuntimeCompactionNotice(
  RuntimeCompaction compaction, {
  bool continuing = true,
}) {
  final details = <String>[];
  if (compaction.beforeTokens > 0 && compaction.afterTokens > 0) {
    details.add(
      '${formatContextTokens(compaction.beforeTokens)} -> '
      '${formatContextTokens(compaction.afterTokens)}',
    );
  } else if (compaction.afterTokens > 0) {
    details.add('${formatContextTokens(compaction.afterTokens)} after');
  }
  if (compaction.removedMessageCount > 0) {
    final suffix = compaction.removedMessageCount == 1 ? '' : 's';
    details.add('removed ${compaction.removedMessageCount} message$suffix');
  }
  final tail = continuing ? '; continuing...' : '';
  if (details.isEmpty) {
    return 'context compacted$tail';
  }
  return 'context compacted (${details.join('; ')})$tail';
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
  final elapsed = message.elapsed(now);
  final durationText = formatTurnDuration(elapsed);
  if (!message.turnDone) {
    return 'Working for $durationText';
  }
  if (elapsed <= Duration.zero) {
    return 'Worked';
  }
  return 'Worked for $durationText';
}

String sentenceCase(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  return trimmed[0].toUpperCase() + trimmed.substring(1);
}

String finishReasonDisplayText(String reason) {
  final compact = reason.trim().replaceAll(RegExp(r'\s+'), ' ');
  if (compact.isEmpty) {
    return '';
  }
  return previewText(compact, max: 72);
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
    r'''(?:(?:/[^\s`"'<>()\[\]{}]+)|(?:(?:\.{1,2}/)?(?:[\w.-]+/)+[^\s`"'<>()\[\]{}]+)|(?:[\w.@-]+\.(?:xlsx|xlsm|xls)))''',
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
  final base = basenamePath(path).toLowerCase();
  if (base.isEmpty || base == '.' || base == '..') {
    return false;
  }
  if (base == 'dockerfile' || base == 'makefile') {
    return true;
  }
  return RegExp(
    r'''\.(go|dart|ts|tsx|js|jsx|mjs|cjs|py|md|json|yaml|yml|toml|rs|css|scss|sass|html|htm|sh|bash|zsh|fish|txt|lock|sql|xml|swift|kt|kts|java|c|cc|cpp|h|hpp|rb|php|vue|svelte|env|gradle|plist|proto|graphql|gql|png|jpg|jpeg|gif|webp|bmp|heic|heif|svg|pdf|csv|xlsx|xlsm|xls|mp4|mov|webm|mp3|wav|m4a|srt|vtt)$''',
  ).hasMatch(base);
}

bool isMarkdownArtifactPath(String path) {
  return basenamePath(path).toLowerCase().endsWith('.md');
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
  final base = basenamePath(path).toLowerCase();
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
      return basenamePath(absolute);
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
