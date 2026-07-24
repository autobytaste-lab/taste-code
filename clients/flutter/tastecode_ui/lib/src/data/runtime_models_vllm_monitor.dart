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
      host: '${_vllmFirst(json, const ['host', 'hostname']) ?? ''}',
      port: _jsonInt(_vllmFirst(json, const ['port', 'sshPort', 'ssh_port'])),
      collectedAt: DateTime.tryParse(
            '${_vllmFirst(json, const [
                      'collectedAt',
                      'collected_at',
                      'timestamp'
                    ]) ?? ''}',
          ) ??
          DateTime.fromMillisecondsSinceEpoch(0),
      reachable: _vllmFirst(json, const ['reachable', 'online', 'ok']) == true,
      cpuUsagePercent: _jsonDouble(_vllmFirst(json, const [
        'cpuUsagePercent',
        'cpu_usage_percent',
        'cpuPercent',
        'cpu_percent',
        'cpu',
      ])),
      loadAverage1: _jsonDouble(_vllmFirst(json, const [
        'loadAverage1',
        'load_average_1',
        'load1',
        'load_1m',
      ])),
      memoryUsedMiB: _jsonDouble(_vllmFirst(json, const [
        'memoryUsedMiB',
        'memory_used_mib',
        'memoryUsedMB',
        'memory_used_mb',
      ])),
      memoryTotalMiB: _jsonDouble(_vllmFirst(json, const [
        'memoryTotalMiB',
        'memory_total_mib',
        'memoryTotalMB',
        'memory_total_mb',
      ])),
      systemTempC: _jsonDouble(_vllmFirst(json, const [
        'systemTempC',
        'system_temp_c',
        'cpuTempC',
        'cpu_temp_c',
        'cpuTemperatureC',
        'cpu_temperature_c',
        'temperatureC',
        'temperature_c',
        'tempC',
        'temp_c',
      ])),
      gpus: _vllmJsonList(_vllmFirst(json, const ['gpus', 'gpu', 'nvidiaGpus']))
          .map((item) => VLLMMonitorGPU.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _vllmJsonList(json['warnings']).map((item) => '$item').toList(),
      raw: _jsonMap(json['raw']).map((key, value) => MapEntry(key, '$value')),
      error: '${_vllmFirst(json, const ['error', 'message']) ?? ''}'.trim(),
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
      index: _jsonInt(_vllmFirst(json, const ['index', 'gpu', 'id'])),
      name: '${_vllmFirst(json, const ['name', 'gpuName', 'gpu_name']) ?? ''}',
      temperatureC: _jsonDouble(_vllmFirst(json, const [
        'temperatureC',
        'temperature_c',
        'temperature.gpu',
        'gpuTemperatureC',
        'gpu_temperature_c',
        'tempC',
        'temp_c',
      ])),
      utilizationPercent: _jsonDouble(_vllmFirst(json, const [
        'utilizationPercent',
        'utilization_percent',
        'utilization.gpu',
        'gpuUtilizationPercent',
        'gpu_utilization_percent',
        'util',
      ])),
      memoryUsedMiB: _jsonDouble(_vllmFirst(json, const [
        'memoryUsedMiB',
        'memory_used_mib',
        'memory.used',
        'memoryUsedMB',
        'memory_used_mb',
      ])),
      memoryTotalMiB: _jsonDouble(_vllmFirst(json, const [
        'memoryTotalMiB',
        'memory_total_mib',
        'memory.total',
        'memoryTotalMB',
        'memory_total_mb',
      ])),
      powerDrawW: _jsonDouble(_vllmFirst(json, const [
        'powerDrawW',
        'power_draw_w',
        'power.draw',
      ])),
      powerLimitW: _jsonDouble(_vllmFirst(json, const [
        'powerLimitW',
        'power_limit_w',
        'power.limit',
      ])),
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

Object? _vllmFirst(Map<String, dynamic> json, List<String> keys) {
  for (final key in keys) {
    if (json.containsKey(key) && json[key] != null) {
      return json[key];
    }
  }
  return null;
}

int _jsonInt(Object? value) {
  if (value is int) return value;
  if (value is num) return value.round();
  return int.tryParse('$value') ?? 0;
}

double? _jsonDouble(Object? value) {
  if (value == null) return null;
  if (value is num) return value.toDouble();
  final match = RegExp(r'[-+]?[0-9]*\.?[0-9]+').firstMatch('$value');
  if (match == null) return null;
  return double.tryParse(match.group(0) ?? '');
}

List<Object?> _vllmJsonList(Object? value) {
  if (value is List) {
    return value.cast<Object?>();
  }
  return const <Object?>[];
}
