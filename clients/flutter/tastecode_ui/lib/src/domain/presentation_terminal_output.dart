// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

const String _repairableToolFailurePrefix =
    'Tool execution failed. Diagnose the failure and retry with a corrected tool call when possible.';
const String _repairableToolFailureOutputMarker = 'Output:';

String terminalToolDisplayOutput(RuntimeTool tool) {
  if (!isExecutionTool(tool)) {
    return tool.output.trim().isNotEmpty ? tool.output : tool.input;
  }
  final outputMap = _terminalToolDisplayOutputMap(tool);
  if (outputMap.isNotEmpty) {
    final stdout = _firstKnownToolString(outputMap, const ['stdout']);
    final stderr = _nonLegacyTimeoutStderrLines(
      _firstKnownToolString(outputMap, const ['stderr']),
    ).join('\n');
    final error = _firstKnownToolString(outputMap, const [
      'error',
      'message',
      'detail',
    ]);
    final parts = <String>[
      if (stdout.trim().isNotEmpty) stdout.trimRight(),
      if (stderr.trim().isNotEmpty) stderr.trimRight(),
      if (error.trim().isNotEmpty) error.trimRight(),
    ];
    if (parts.isNotEmpty) {
      return parts.join('\n');
    }
    if (outputMap['noOutputExpected'] == true) {
      return '';
    }
  }

  final stripped = _stripRepairableToolFailureWrapper(tool.output);
  if (stripped.trim().isNotEmpty) {
    return stripped.trimRight();
  }
  return tool.output.trim().isNotEmpty ? tool.output : '';
}

Map<String, dynamic> _terminalToolDisplayOutputMap(RuntimeTool tool) {
  if (!isExecutionTool(tool)) {
    return const <String, dynamic>{};
  }
  final direct = _decodeToolMap(tool.output);
  if (direct.isNotEmpty) {
    return direct;
  }
  final stripped = _stripRepairableToolFailureWrapper(tool.output);
  if (stripped.trim().isEmpty) {
    return const <String, dynamic>{};
  }
  final embedded = _decodeToolMap(stripped);
  if (embedded.isNotEmpty) {
    return embedded;
  }
  final jsonObject = _leadingJsonObjectText(stripped);
  if (jsonObject.isEmpty) {
    return const <String, dynamic>{};
  }
  return _decodeToolMap(jsonObject);
}

String _stripRepairableToolFailureWrapper(String raw) {
  final normalized = raw.replaceAll('\r\n', '\n').replaceAll('\r', '\n').trim();
  if (!normalized.startsWith(_repairableToolFailurePrefix)) {
    return '';
  }
  var body =
      normalized.substring(_repairableToolFailurePrefix.length).trimLeft();
  if (body.startsWith(_repairableToolFailureOutputMarker)) {
    body = body.substring(_repairableToolFailureOutputMarker.length).trimLeft();
  }
  final lines = body.split('\n');
  while (lines.isNotEmpty && _isRepairableToolFailureErrorLine(lines.last)) {
    lines.removeLast();
  }
  return lines.join('\n').trimRight();
}

bool _isRepairableToolFailureErrorLine(String line) {
  final trimmed = line.trim();
  if (trimmed.isEmpty) {
    return true;
  }
  final lower = trimmed.toLowerCase();
  return lower.startsWith('error: bash command failed') ||
      lower.startsWith('error: command failed') ||
      lower.startsWith('error: tool execution failed');
}

String _leadingJsonObjectText(String text) {
  final trimmed = text.trimLeft();
  if (!trimmed.startsWith('{')) {
    return '';
  }
  var depth = 0;
  var inString = false;
  var escaping = false;
  for (var index = 0; index < trimmed.length; index += 1) {
    final codeUnit = trimmed.codeUnitAt(index);
    if (inString) {
      if (escaping) {
        escaping = false;
      } else if (codeUnit == 0x5c) {
        escaping = true;
      } else if (codeUnit == 0x22) {
        inString = false;
      }
      continue;
    }
    if (codeUnit == 0x22) {
      inString = true;
    } else if (codeUnit == 0x7b) {
      depth += 1;
    } else if (codeUnit == 0x7d) {
      depth -= 1;
      if (depth == 0) {
        return trimmed.substring(0, index + 1);
      }
    }
  }
  return '';
}

String toolStatusMeta(RuntimeTool tool) {
  final outputMap = isExecutionTool(tool)
      ? _terminalToolDisplayOutputMap(tool)
      : _decodeToolMap(tool.output);
  final status = _toolStatusLabel(tool, outputMap);
  final duration = _toolDurationLabel(outputMap);
  return [
    if (status.isNotEmpty) status,
    if (duration.isNotEmpty) duration,
  ].join(' · ');
}

String _toolStatusLabel(RuntimeTool tool, Map<String, dynamic> outputMap) {
  if (tool.running) {
    return 'running';
  }
  if (_bashOutputLooksFailedDespiteLegacyTimeout(outputMap)) {
    return 'error';
  }
  if (_bashOutputLooksCompletedDespiteLegacyTimeout(outputMap)) {
    return '';
  }
  if (_bool(outputMap['interrupted'])) {
    final reason = _string(outputMap['returnCodeInterpretation'],
            fallback: _string(outputMap['return_code_interpretation']))
        .trim();
    return reason.isEmpty ? 'interrupted' : reason;
  }
  final interpretation = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim();
  if (interpretation.startsWith('exit_code:')) {
    final code = interpretation.substring('exit_code:'.length).trim();
    return code == '0' ? '' : 'exit $code';
  }
  if (interpretation.isNotEmpty) {
    if (interpretation == 'ok' ||
        interpretation == 'done' ||
        interpretation == 'completed') {
      return '';
    }
    return interpretation.replaceAll('_', ' ');
  }
  final exitCode = _optionalInt(outputMap['exitCode']) ??
      _optionalInt(outputMap['exit_code']) ??
      _optionalInt(outputMap['returnCode']) ??
      _optionalInt(outputMap['return_code']);
  if (exitCode != null) {
    return exitCode == 0 ? '' : 'exit $exitCode';
  }
  if (simplifyToolName(tool.name) == 'terminal' &&
      _toolFailureEvidenceTextLooksLikeFailure(
        outputMap.isEmpty ? tool.output : _toolFailureEvidenceText(outputMap),
      )) {
    return 'error';
  }
  if (tool.isError) {
    return 'error';
  }
  final status = _string(outputMap['status']).trim().toLowerCase();
  if (status.isNotEmpty) {
    if (status == 'ok' || status == 'done' || status == 'completed') {
      return '';
    }
    return status;
  }
  if (tool.output.trim().isNotEmpty) {
    return '';
  }
  return '';
}

bool _bashOutputLooksCompletedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  if (_bashOutputLooksFailedDespiteLegacyTimeout(outputMap)) {
    return false;
  }
  final stdout = _string(outputMap['stdout']).trim();
  if (stdout.isEmpty) {
    return false;
  }
  return _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).isEmpty;
}

bool _bashOutputLooksFailedDespiteLegacyTimeout(
  Map<String, dynamic> outputMap,
) {
  if (!_bool(outputMap['interrupted'])) {
    return false;
  }
  final reason = _string(outputMap['returnCodeInterpretation'],
          fallback: _string(outputMap['return_code_interpretation']))
      .trim()
      .toLowerCase();
  if (!_isLegacyTimeoutReason(reason)) {
    return false;
  }
  return _toolFailureEvidenceTextLooksLikeFailure(
    _toolFailureEvidenceText(outputMap),
  );
}

bool _isLegacyTimeoutReason(String reason) {
  return reason == 'timeout' ||
      reason == 'idle_timeout' ||
      reason == 'idle timeout';
}

List<String> _nonLegacyTimeoutStderrLines(String stderr) {
  final lines = stderr
      .split('\n')
      .map((line) => line.trimRight())
      .where((line) => line.trim().isNotEmpty)
      .toList();
  return [
    for (final line in lines)
      if (!_isLegacyTimeoutMarker(line)) line,
  ];
}

bool _isLegacyTimeoutMarker(String text) {
  final lower = text.trim().toLowerCase();
  return lower == 'command interrupted: timeout' ||
      lower == 'command interrupted: idle_timeout' ||
      lower == 'command interrupted: idle timeout' ||
      lower == 'command exceeded timeout' ||
      lower.startsWith('command exceeded timeout of ');
}

String _toolFailureEvidenceText(Map<String, dynamic> outputMap) {
  return [
    _string(outputMap['stdout']),
    _nonLegacyTimeoutStderrLines(_string(outputMap['stderr'])).join('\n'),
    _string(outputMap['error']),
    _string(outputMap['message']),
    _string(outputMap['detail']),
  ].where((item) => item.trim().isNotEmpty).join('\n');
}

bool _toolFailureEvidenceTextLooksLikeFailure(String text) {
  final lower = text.toLowerCase();
  if (lower.trim().isEmpty) {
    return false;
  }
  return lower.contains('traceback (most recent call last)') ||
      lower.contains('filenotfounderror') ||
      lower.contains('modulenotfounderror') ||
      lower.contains('permissionerror') ||
      lower.contains('syntaxerror') ||
      lower.contains('systemexit') ||
      lower.contains('target block not found') ||
      lower.contains('no such file or directory') ||
      lower.contains('file not found');
}

String _toolDurationLabel(Map<String, dynamic> outputMap) {
  final durationMs = _optionalInt(outputMap['durationMs']) ??
      _optionalInt(outputMap['duration_ms']) ??
      _optionalInt(outputMap['elapsedMs']) ??
      _optionalInt(outputMap['elapsed_ms']);
  if (durationMs == null || durationMs <= 0) {
    return '';
  }
  if (durationMs < 1000) {
    return '${durationMs}ms';
  }
  final seconds = durationMs / 1000;
  return seconds >= 10
      ? '${seconds.toStringAsFixed(0)}s'
      : '${seconds.toStringAsFixed(1)}s';
}

int? _optionalInt(Object? value) {
  if (value == null) {
    return null;
  }
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value.toString());
}

String _firstKnownToolString(Map<String, dynamic> map, List<String> keys) {
  for (final key in keys) {
    final value = _string(map[key]).trim();
    if (value.isNotEmpty) {
      return value;
    }
  }
  for (final key in keys) {
    final value = _findNestedToolValue(map, key);
    final text = _string(value).trim();
    if (text.isNotEmpty) {
      return text;
    }
  }
  return '';
}

String _friendlyToolValue(Object? value) {
  if (value == null) {
    return '';
  }
  if (value is String) {
    final trimmed = value.trim();
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed;
  }
  if (value is num || value is bool) {
    return value.toString();
  }
  if (value is List) {
    if (value.isEmpty) {
      return '';
    }
    return value.take(6).map(_friendlyToolValue).where((item) {
      return item.trim().isNotEmpty;
    }).join('\n');
  }
  if (value is Map) {
    final map = _jsonMap(value);
    for (final key in const ['message', 'summary', 'status', 'path', 'name']) {
      final text = _string(map[key]).trim();
      if (text.isNotEmpty) {
        return text;
      }
    }
    return '${map.length} fields';
  }
  return value.toString();
}
