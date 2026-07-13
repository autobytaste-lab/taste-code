// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _VLLMMonitorPanel extends StatefulWidget {
  const _VLLMMonitorPanel({required this.onFetchStatus});

  final Future<VLLMMonitorMetrics> Function() onFetchStatus;

  @override
  State<_VLLMMonitorPanel> createState() => _VLLMMonitorPanelState();
}

class _VLLMMonitorPanelState extends State<_VLLMMonitorPanel> {
  VLLMMonitorMetrics? _metrics;
  bool _loading = false;
  String _error = '';
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _refresh();
    _timer = Timer.periodic(
        const Duration(seconds: 5), (_) => _refresh(quiet: true));
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _refresh({bool quiet = false}) async {
    if (_loading) return;
    if (!quiet) {
      setState(() {
        _loading = true;
        _error = '';
      });
    } else {
      _loading = true;
    }
    try {
      final metrics = await widget.onFetchStatus();
      if (!mounted) return;
      setState(() {
        _metrics = metrics;
        _error = metrics.error;
      });
    } catch (error) {
      if (!mounted) return;
      setState(() => _error = '$error');
    } finally {
      _loading = false;
      if (mounted && !quiet) setState(() {});
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final metrics = _metrics;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: Row(
            children: [
              Icon(
                metrics?.reachable == true ? Icons.sensors : Icons.sensors_off,
                size: 16,
                color: metrics?.reachable == true ? tcGreen : tcRed,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  metrics == null
                      ? 'vLLM host 192.168.100.103'
                      : '${metrics.host}:${metrics.port}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              Text(
                metrics == null ? '' : _timeLabel(metrics.collectedAt),
                style: TextStyle(
                  color: palette.muted,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
              const SizedBox(width: 6),
              _RightPanelIconButton(
                tooltip: 'Refresh monitor',
                onPressed: _loading ? null : _refresh,
                icon: Icons.refresh,
              ),
            ],
          ),
        ),
        Expanded(
          child: metrics == null && _loading
              ? const Center(child: CircularProgressIndicator(strokeWidth: 2))
              : ListView(
                  padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                  children: [
                    if (_error.isNotEmpty)
                      _VLLMMonitorNotice(
                        icon: Icons.error_outline,
                        color: tcRed,
                        text: _error,
                      ),
                    if (metrics != null) ...[
                      Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        children: [
                          _VLLMMetricCard(
                            label: 'CPU',
                            value: _percent(metrics.cpuUsagePercent),
                            icon: Icons.memory_outlined,
                          ),
                          _VLLMMetricCard(
                            label: 'Load 1m',
                            value: _number(metrics.loadAverage1),
                            icon: Icons.speed,
                          ),
                          _VLLMMetricCard(
                            label: 'Memory',
                            value: _memory(
                                metrics.memoryUsedMiB, metrics.memoryTotalMiB),
                            icon: Icons.storage_outlined,
                          ),
                          _VLLMMetricCard(
                            label: 'Temp',
                            value: _celsius(metrics.systemTempC),
                            icon: Icons.thermostat_outlined,
                          ),
                        ],
                      ),
                      const SizedBox(height: 10),
                      Text(
                        'GPUs',
                        style: TextStyle(
                          color: palette.text,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                      const SizedBox(height: 6),
                      if (metrics.gpus.isEmpty)
                        _VLLMMonitorNotice(
                          icon: Icons.videogame_asset_off_outlined,
                          color: palette.muted,
                          text: 'No NVIDIA GPU metrics returned.',
                        )
                      else
                        for (final gpu in metrics.gpus) _VLLMGPUCard(gpu: gpu),
                      if (metrics.warnings.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        for (final warning in metrics.warnings)
                          _VLLMMonitorNotice(
                            icon: Icons.warning_amber_outlined,
                            color: Colors.amber,
                            text: warning,
                          ),
                      ],
                    ],
                  ],
                ),
        ),
      ],
    );
  }
}

class _VLLMMetricCard extends StatelessWidget {
  const _VLLMMetricCard(
      {required this.label, required this.value, required this.icon});

  final String label;
  final String value;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      width: 118,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(children: [
            Icon(icon, size: 14, color: palette.muted),
            const SizedBox(width: 5),
            Text(label, style: TextStyle(color: palette.muted, fontSize: 11))
          ]),
          const SizedBox(height: 8),
          Text(value,
              style: TextStyle(
                  color: palette.text,
                  fontWeight: tcAppFontWeight,
                  fontSize: 15)),
        ],
      ),
    );
  }
}

class _VLLMGPUCard extends StatelessWidget {
  const _VLLMGPUCard({required this.gpu});

  final VLLMMonitorGPU gpu;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('GPU ${gpu.index} · ${gpu.name.isEmpty ? 'NVIDIA' : gpu.name}',
              style:
                  TextStyle(color: palette.text, fontWeight: tcAppFontWeight)),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 6,
            children: [
              _VLLMChip('Util', _percent(gpu.utilizationPercent)),
              _VLLMChip('Temp', _celsius(gpu.temperatureC)),
              _VLLMChip('VRAM', _memory(gpu.memoryUsedMiB, gpu.memoryTotalMiB)),
              _VLLMChip('Power', _power(gpu.powerDrawW, gpu.powerLimitW)),
            ],
          ),
        ],
      ),
    );
  }
}

class _VLLMChip extends StatelessWidget {
  const _VLLMChip(this.label, this.value);
  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    return Text('$label $value',
        style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: tcRightPanelSmallFontSize));
  }
}

class _VLLMMonitorNotice extends StatelessWidget {
  const _VLLMMonitorNotice(
      {required this.icon, required this.color, required this.text});
  final IconData icon;
  final Color color;
  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, size: 14, color: color),
          const SizedBox(width: 6),
          Expanded(
              child: Text(text,
                  style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: tcRightPanelSmallFontSize))),
        ],
      ),
    );
  }
}

String _percent(double? value) =>
    value == null ? '—' : '${value.toStringAsFixed(0)}%';
String _number(double? value) => value == null ? '—' : value.toStringAsFixed(2);
String _celsius(double? value) =>
    value == null ? '—' : '${value.toStringAsFixed(0)}°C';
String _memory(double? used, double? total) {
  if (used == null || total == null || total <= 0) return '—';
  return '${(used / 1024).toStringAsFixed(1)}/${(total / 1024).toStringAsFixed(1)} GiB';
}

String _power(double? draw, double? limit) {
  if (draw == null) return '—';
  if (limit == null || limit <= 0) return '${draw.toStringAsFixed(0)} W';
  return '${draw.toStringAsFixed(0)}/${limit.toStringAsFixed(0)} W';
}

String _timeLabel(DateTime time) {
  if (time.millisecondsSinceEpoch == 0) return '';
  final local = time.toLocal();
  return '${local.hour.toString().padLeft(2, '0')}:${local.minute.toString().padLeft(2, '0')}:${local.second.toString().padLeft(2, '0')}';
}
