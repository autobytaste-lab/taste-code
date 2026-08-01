// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

/// Directory where TasteCode UI logs are written.
const String _tastecodeUiLogDir = '.tastecode/ui';

/// Soft cap beyond which the active UI log file is rotated. Without rotation
/// the file grew unbounded for the app lifetime and appends got slower over a
/// long session — it is written on the streaming hot path.
const int _uiLogRotateBytes = 5 * 1024 * 1024; // 5 MB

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

/// Rotates the log file if it has grown past [_uiLogRotateBytes] by renaming
/// the current file to a single archived slot (`logs.log.1`), overwriting any
/// previous archive. Keeps the file from growing without bound across a long
/// session. Failures are swallowed (logging is best-effort).
void _rotateUiLogFileIfNeeded(io.File file) {
  try {
    final length = file.lengthSync();
    if (length < _uiLogRotateBytes) return;
    final rotated = io.File('${file.path}.1');
    if (rotated.existsSync()) {
      rotated.deleteSync();
    }
    file.renameSync(rotated.path);
    // Re-create an empty active file so subsequent appends succeed.
    file.createSync(recursive: true);
  } catch (_) {
    // Rotation is best-effort; never let it break logging.
  }
}

/// Appends [line] to the UI log file on disk with a timestamp. Used for
/// unconditional records (errors, lifecycle, app-level diagnostics).
Future<void> _writeUiLog(String line) async {
  _uiLogWriteQueue = _uiLogWriteQueue.then((_) => _writeUiLogNow(line));
  return _uiLogWriteQueue;
}

/// Appends a per-event trace line (tool/message traces emitted on the
/// streaming hot path). These fire on every tool and message phase during a
/// turn, so they are only written in debug builds to avoid unbounded disk I/O
/// and queue buildup in release profiles.
Future<void> _writeUiLogTrace(String line) async {
  if (!tasteCodeDeveloperLogsEnabled) return;
  _uiLogWriteQueue = _uiLogWriteQueue.then((_) => _writeUiLogNow(line));
  return _uiLogWriteQueue;
}

Future<void> _writeUiLogNow(String line) async {
  try {
    await _ensureUiLogFile();
    final file = _uiLogFile;
    if (file == null) return;

    // Rotate before appending so a long-running session never lets the file
    // grow past the cap. lengthSync() is cheap relative to the write itself.
    _rotateUiLogFileIfNeeded(file);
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
