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
  if (kIsWeb || _bundledRuntimeDisabled || !io.Platform.isMacOS) {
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
  final logFile = io.File('${supportDir.path}/tastecode-runtime.log');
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
  final macOSDir = resolvedExecutable.parent;
  final contentsDir = macOSDir.parent;
  final candidates = [
    io.File('${contentsDir.path}/Resources/tastecode-runtime/tastecode'),
    io.File('${macOSDir.path}/tastecode'),
  ];
  for (final candidate in candidates) {
    if (candidate.existsSync()) {
      return candidate;
    }
  }
  return null;
}

Future<io.Directory> _bundledRuntimeSupportDirectory() async {
  final home = io.Platform.environment['HOME'];
  final root = (home == null || home.trim().isEmpty)
      ? io.Directory.systemTemp.path
      : '$home/Library/Application Support/TasteCode';
  final directory = io.Directory(root);
  if (!await directory.exists()) {
    await directory.create(recursive: true);
  }
  return directory;
}

Future<bool> _runtimeHealthCheck(String baseUrl) async {
  final client = io.HttpClient()
    ..connectionTimeout = const Duration(seconds: 1);
  try {
    final request = await client.getUrl(Uri.parse('$baseUrl/api/session'));
    final response = await request.close().timeout(const Duration(seconds: 2));
    await response.drain<void>();
    return response.statusCode == 200 || response.statusCode == 401;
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
