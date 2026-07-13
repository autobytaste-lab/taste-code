// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class VLLMMonitorMetrics {
  const VLLMMonitorMetrics({
    required this.host,
    required this.port,
    required this.collectedAt,
    required this.reachable,
    required this.gpus,
    required this.warnings,
    required this.raw,
    this.cpuUsagePercent,
    this.loadAverage1,
    this.memoryUsedMiB,
    this.memoryTotalMiB,
    this.systemTempC,
    this.error = '',
  });

  factory VLLMMonitorMetrics.fromJson(Map<String, dynamic> json) {
    return VLLMMonitorMetrics(
      host: '${json['host'] ?? ''}',
      port: _jsonInt(json['port']),
      collectedAt: DateTime.tryParse('${json['collectedAt'] ?? ''}') ??
          DateTime.fromMillisecondsSinceEpoch(0),
      reachable: json['reachable'] == true,
      cpuUsagePercent: _jsonDouble(json['cpuUsagePercent']),
      loadAverage1: _jsonDouble(json['loadAverage1']),
      memoryUsedMiB: _jsonDouble(json['memoryUsedMiB']),
      memoryTotalMiB: _jsonDouble(json['memoryTotalMiB']),
      systemTempC: _jsonDouble(json['systemTempC']),
      gpus: _vllmJsonList(json['gpus'])
          .map((item) => VLLMMonitorGPU.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _vllmJsonList(json['warnings']).map((item) => '$item').toList(),
      raw: _jsonMap(json['raw']).map((key, value) => MapEntry(key, '$value')),
      error: '${json['error'] ?? ''}'.trim(),
    );
  }

  final String host;
  final int port;
  final DateTime collectedAt;
  final bool reachable;
  final double? cpuUsagePercent;
  final double? loadAverage1;
  final double? memoryUsedMiB;
  final double? memoryTotalMiB;
  final double? systemTempC;
  final List<VLLMMonitorGPU> gpus;
  final List<String> warnings;
  final Map<String, String> raw;
  final String error;
}

class VLLMMonitorGPU {
  const VLLMMonitorGPU({
    required this.index,
    required this.name,
    this.temperatureC,
    this.utilizationPercent,
    this.memoryUsedMiB,
    this.memoryTotalMiB,
    this.powerDrawW,
    this.powerLimitW,
  });

  factory VLLMMonitorGPU.fromJson(Map<String, dynamic> json) {
    return VLLMMonitorGPU(
      index: _jsonInt(json['index']),
      name: '${json['name'] ?? ''}',
      temperatureC: _jsonDouble(json['temperatureC']),
      utilizationPercent: _jsonDouble(json['utilizationPercent']),
      memoryUsedMiB: _jsonDouble(json['memoryUsedMiB']),
      memoryTotalMiB: _jsonDouble(json['memoryTotalMiB']),
      powerDrawW: _jsonDouble(json['powerDrawW']),
      powerLimitW: _jsonDouble(json['powerLimitW']),
    );
  }

  final int index;
  final String name;
  final double? temperatureC;
  final double? utilizationPercent;
  final double? memoryUsedMiB;
  final double? memoryTotalMiB;
  final double? powerDrawW;
  final double? powerLimitW;
}

int _jsonInt(Object? value) {
  if (value is int) return value;
  if (value is num) return value.round();
  return int.tryParse('$value') ?? 0;
}

double? _jsonDouble(Object? value) {
  if (value == null) return null;
  if (value is num) return value.toDouble();
  return double.tryParse('$value');
}

List<Object?> _vllmJsonList(Object? value) {
  if (value is List) {
    return value.cast<Object?>();
  }
  return const <Object?>[];
}
