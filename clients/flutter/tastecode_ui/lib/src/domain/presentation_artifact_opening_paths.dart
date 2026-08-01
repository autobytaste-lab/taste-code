// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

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
      RegExp(
        r'\.(go|dart|ts|tsx|js|jsx|py|md|json|yaml|yml|toml|rs|css|html|xlsx|xlsm|xls)$',
        caseSensitive: false,
      ).hasMatch(value);
}

String _embeddedToolFilePath(String raw) {
  for (final pattern in const [
    r'"filePath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"file_path"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"filepath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"path"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"absolutePath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"absolute_path"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"targetPath"\s*:\s*"((?:\\.|[^"\\])+)"',
    r'"target_path"\s*:\s*"((?:\\.|[^"\\])+)"',
  ]) {
    final match = RegExp(pattern).firstMatch(raw);
    final encoded = match?.group(1);
    if (encoded == null) {
      continue;
    }
    final value = _decodeJsonStringContent(encoded).trim();
    if (value.isNotEmpty && _looksLikePath(value)) {
      return value;
    }
  }
  return '';
}

String _decodeJsonStringContent(String value) {
  try {
    return jsonDecode('"$value"').toString();
  } catch (_) {
    return value.replaceAll(r'\/', '/');
  }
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

String basenamePath(String path) {
  final parts = path.split(RegExp(r'[/\\]+'));
  return parts.isEmpty ? path : parts.last;
}

String terminalPrompt(String cwd) {
  final base = basenamePath(cwd.trim());
  return base.isEmpty ? '~' : base;
}
