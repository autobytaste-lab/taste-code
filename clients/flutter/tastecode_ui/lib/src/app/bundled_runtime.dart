// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

const _bundledRuntimeHost = String.fromEnvironment(
  'TASTECODE_BUNDLED_RUNTIME_HOST',
  defaultValue: '127.0.0.1',
);
const _bundledRuntimePort = int.fromEnvironment(
  'TASTECODE_BUNDLED_RUNTIME_PORT',
  defaultValue: 8765,
);
const _bundledRuntimeDisabled = bool.fromEnvironment(
  'TASTECODE_DISABLE_BUNDLED_RUNTIME',
  defaultValue: false,
);

Future<String?> _startBundledRuntimeIfAvailable() async {
  if (kIsWeb ||
      _bundledRuntimeDisabled ||
      !(io.Platform.isMacOS || io.Platform.isWindows || io.Platform.isLinux)) {
    return null;
  }

  final executable = _bundledRuntimeExecutable();
  if (executable == null) {
    return null;
  }

  const baseUrl = 'http://$_bundledRuntimeHost:$_bundledRuntimePort';
  if (await _runtimeHealthCheck(baseUrl)) {
    return baseUrl;
  }

  final supportDir = await _bundledRuntimeSupportDirectory();
  final logFile = io.File(
      '${supportDir.path}${io.Platform.pathSeparator}tastecode-runtime.log');
  final configDir = await _bundledRuntimeConfigDirectory();
  final badgerKVDir = await _bundledRuntimeBadgerKVDirectory();
  final sessionBadgerDir = await _bundledRuntimeSessionBadgerDirectory();
  final process = await io.Process.start(
    executable.path,
    [
      'web',
      '--host',
      _bundledRuntimeHost,
      '--port',
      _bundledRuntimePort.toString(),
      '--no-open',
      '--local-only',
    ],
    workingDirectory: supportDir.path,
    mode: io.ProcessStartMode.detachedWithStdio,
    environment: {
      'TASTECODE_DESKTOP_BUNDLED': '1',
      'TASTECODE_DEV_AUTH': '1',
      'TASTECODE_CONFIG_DIR': configDir.path,
      'TASTECODE_STATE_DIR': supportDir.path,
      'TASTECODE_BADGER_KV_PATH': badgerKVDir.path,
      'TASTECODE_SESSION_PERSISTENCE_BADGER_PATH': sessionBadgerDir.path,
      'TASTECODE_AUDIO_INFERENCE_CWD': _bundledRuntimeDataPath('inference'),
    },
  );
  unawaited(_pipeRuntimeLogs(process, logFile));

  for (var attempt = 0; attempt < 40; attempt++) {
    if (await _runtimeHealthCheck(baseUrl)) {
      return baseUrl;
    }
    await Future<void>.delayed(const Duration(milliseconds: 250));
  }

  return baseUrl;
}

io.File? _bundledRuntimeExecutable() {
  final resolvedExecutable = io.File(io.Platform.resolvedExecutable);
  final executableDir = resolvedExecutable.parent;
  final candidates = <io.File>[];

  if (io.Platform.isMacOS) {
    final contentsDir = executableDir.parent;
    candidates.addAll([
      io.File('${contentsDir.path}/Resources/tastecode-runtime/tastecode'),
      io.File('${executableDir.path}/tastecode'),
    ]);
  } else if (io.Platform.isWindows) {
    candidates.addAll([
      io.File('${executableDir.path}\\tastecode-runtime\\tastecode.exe'),
      io.File('${executableDir.path}\\tastecode.exe'),
    ]);
  } else if (io.Platform.isLinux) {
    candidates.addAll([
      io.File('${executableDir.path}/tastecode-runtime/tastecode'),
      io.File(
          '${executableDir.path}/../lib/tastecode/tastecode-runtime/tastecode'),
      io.File('${executableDir.path}/tastecode'),
    ]);
  }

  for (final candidate in candidates) {
    if (candidate.existsSync()) {
      return candidate;
    }
  }
  return null;
}

String _bundledRuntimeDataPath(String name) {
  final resolvedExecutable = io.File(io.Platform.resolvedExecutable);
  final executableDir = resolvedExecutable.parent;

  if (io.Platform.isMacOS) {
    final contentsDir = executableDir.parent;
    return '${contentsDir.path}/Resources/tastecode-runtime/$name';
  }
  if (io.Platform.isWindows) {
    return '${executableDir.path}\\tastecode-runtime\\$name';
  }
  if (io.Platform.isLinux) {
    final direct =
        io.Directory('${executableDir.path}/tastecode-runtime/$name');
    if (direct.existsSync()) {
      return direct.path;
    }
    return '${executableDir.path}/../lib/tastecode/tastecode-runtime/$name';
  }
  return name;
}

Future<io.Directory> _bundledRuntimeSupportDirectory() async {
  final directory = io.Directory(_bundledRuntimeSupportRoot());
  if (!await directory.exists()) {
    await directory.create(recursive: true);
  }
  return directory;
}

Future<io.Directory> _bundledRuntimeConfigDirectory() async {
  final directory = io.Directory(_bundledRuntimeConfigRoot());
  if (!await directory.exists()) {
    await directory.create(recursive: true);
  }
  return directory;
}

Future<io.Directory> _bundledRuntimeBadgerKVDirectory() async {
  final directory = io.Directory(
      '${_bundledRuntimeSupportRoot()}${io.Platform.pathSeparator}badger-kv-ui');
  if (!await directory.exists()) {
    await directory.create(recursive: true);
  }
  return directory;
}

Future<io.Directory> _bundledRuntimeSessionBadgerDirectory() async {
  final directory = io.Directory(
      '${_bundledRuntimeSupportRoot()}${io.Platform.pathSeparator}badger-sessions-ui');
  if (!await directory.exists()) {
    await directory.create(recursive: true);
  }
  return directory;
}

String _bundledRuntimeConfigRoot() {
  if (io.Platform.isWindows) {
    final appData = io.Platform.environment['APPDATA'];
    if (appData != null && appData.trim().isNotEmpty) {
      return '$appData\\TasteCode';
    }
    final userProfile = io.Platform.environment['USERPROFILE'];
    if (userProfile != null && userProfile.trim().isNotEmpty) {
      return '$userProfile\\AppData\\Roaming\\TasteCode';
    }
    return '${io.Directory.systemTemp.path}\\TasteCode';
  }

  final home = io.Platform.environment['HOME'];
  if (home == null || home.trim().isEmpty) {
    return '${io.Directory.systemTemp.path}/TasteCode';
  }
  if (io.Platform.isLinux) {
    final xdgConfig = io.Platform.environment['XDG_CONFIG_HOME'];
    if (xdgConfig != null && xdgConfig.trim().isNotEmpty) {
      return '$xdgConfig/tastecode';
    }
    return '$home/.config/tastecode';
  }
  return '$home/Library/Application Support/TasteCode';
}

String _bundledRuntimeSupportRoot() {
  if (io.Platform.isWindows) {
    final localAppData = io.Platform.environment['LOCALAPPDATA'];
    if (localAppData != null && localAppData.trim().isNotEmpty) {
      return '$localAppData\\TasteCode';
    }
    final appData = io.Platform.environment['APPDATA'];
    if (appData != null && appData.trim().isNotEmpty) {
      return '$appData\\TasteCode';
    }
    final userProfile = io.Platform.environment['USERPROFILE'];
    if (userProfile != null && userProfile.trim().isNotEmpty) {
      return '$userProfile\\AppData\\Local\\TasteCode';
    }
    return '${io.Directory.systemTemp.path}\\TasteCode';
  }

  final home = io.Platform.environment['HOME'];
  if (home == null || home.trim().isEmpty) {
    return '${io.Directory.systemTemp.path}/TasteCode';
  }
  if (io.Platform.isLinux) {
    final xdgState = io.Platform.environment['XDG_STATE_HOME'];
    if (xdgState != null && xdgState.trim().isNotEmpty) {
      return '$xdgState/tastecode';
    }
    return '$home/.local/state/tastecode';
  }
  return '$home/Library/Application Support/TasteCode';
}

Future<bool> _runtimeHealthCheck(String baseUrl) async {
  final client = io.HttpClient()
    ..connectionTimeout = const Duration(seconds: 1);
  try {
    final request = await client.getUrl(Uri.parse('$baseUrl/api/health'));
    final response = await request.close().timeout(const Duration(seconds: 2));
    final body = await response.transform(utf8.decoder).join();
    if (response.statusCode != 200) {
      return false;
    }
    final decoded = jsonDecode(body);
    if (decoded is! Map<String, dynamic>) {
      return false;
    }
    return decoded['ok'] == true && decoded['desktopBundled'] == true;
  } catch (_) {
    return false;
  } finally {
    client.close(force: true);
  }
}

Future<void> _pipeRuntimeLogs(io.Process process, io.File logFile) async {
  final sink = logFile.openWrite(mode: io.FileMode.append);
  try {
    sink.writeln(
        '--- TasteCode bundled runtime ${DateTime.now().toIso8601String()} pid=${process.pid} ---');
    process.stdout.transform(utf8.decoder).listen(sink.write);
    process.stderr.transform(utf8.decoder).listen(sink.write);
    final exitCode = await process.exitCode;
    sink.writeln(
        '--- TasteCode bundled runtime exited $exitCode ${DateTime.now().toIso8601String()} ---');
  } finally {
    await sink.flush();
    await sink.close();
  }
}
