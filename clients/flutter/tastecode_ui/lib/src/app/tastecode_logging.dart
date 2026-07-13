// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

/// Directory where TasteCode UI logs are written.
const String _tastecodeUiLogDir = '.tastecode/ui';

/// Global log file handle for appending UI diagnostics.
io.File? _uiLogFile;

Future<void> _uiLogWriteQueue = Future<void>.value();

/// Ensures the UI log directory and file exist, opening the file for append.
Future<void> _ensureUiLogFile() async {
  if (kIsWeb) return;
  if (_uiLogFile != null) return;

  final home =
      io.Platform.environment['HOME'] ?? io.Platform.environment['USERPROFILE'];
  if (home == null || home.isEmpty) return;

  final dir = io.Directory(p.join(home, _tastecodeUiLogDir));
  if (!dir.existsSync()) {
    dir.createSync(recursive: true);
  }

  final file = io.File(p.join(dir.path, 'logs.log'));
  if (!file.existsSync()) {
    await file.create(recursive: true);
  }

  _uiLogFile = file;
}

/// Appends [line] to the UI log file on disk with a timestamp.
Future<void> _writeUiLog(String line) async {
  _uiLogWriteQueue = _uiLogWriteQueue.then((_) => _writeUiLogNow(line));
  return _uiLogWriteQueue;
}

Future<void> _writeUiLogNow(String line) async {
  try {
    await _ensureUiLogFile();
    final file = _uiLogFile;
    if (file == null) return;

    await file.writeAsString('${_timestampUiLogLine(line)}\n',
        mode: io.FileMode.append);
  } catch (_) {
    // Silently ignore write failures.
  }
}

String _timestampUiLogLine(String line) {
  final now = DateTime.now();
  final ts = '${now.year}-${_pad(now.month)}-${_pad(now.day)} '
      '${_pad(now.hour)}:${_pad(now.minute)}:${_pad(now.second)}.'
      '${now.millisecond.toString().padLeft(3, '0')}';
  return '[$ts] $line';
}

String _pad(int value) => value.toString().padLeft(2, '0');

/// Installs the TasteCode UI file logger, capturing Flutter error handlers
/// and platform errors to `~/.tastecode/ui/logs.log`.
///
/// Note: `debugPrint` cannot be overridden in Flutter 3.41+ because it is a
/// final variable. Error diagnostics are still captured via [FlutterError.onError]
/// and [PlatformDispatcher.onError].
Future<void> _installTasteCodeUILogging({
  required TasteCodeApi api,
}) async {
  if (!kIsWeb) {
    await _ensureUiLogFile();
  }

  // Log the bootstrap start.
  unawaited(_writeUiLog('TasteCode UI starting — base=$defaultApiBaseUrl'));

  // Log unhandled errors from FlutterError.
  FlutterError.onError = (details) {
    FlutterError.presentError(details);
    final log = 'FlutterError [${details.library}]: '
        '${details.exceptionAsString()}\n${details.stack ?? details.context?.toDescription() ?? ''}';
    unawaited(_writeUiLog(log));
    _reportTasteCodeUIError(
      kind: 'flutter',
      message: details.exceptionAsString(),
      stack: details.stack?.toString() ?? '',
      library: details.library ?? '',
      context: details.context?.toDescription() ?? '',
    );
  };

  // Log platform dispatcher errors.
  ui.PlatformDispatcher.instance.onError = (error, stackTrace) {
    final log = 'PlatformError: $error\n$stackTrace';
    unawaited(_writeUiLog(log));
    _reportTasteCodeUIError(
      kind: 'platform',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
    return true;
  };

  // Log that logging is ready.
  unawaited(_writeUiLog('TasteCode UI ready'));
}
