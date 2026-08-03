// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _VLLMMonitorPanel extends StatefulWidget {
  const _VLLMMonitorPanel({required this.onFetchStatus});

  final Future<VLLMMonitorMetrics> Function({
    String host,
    int? port,
    String user,
    String password,
    String identityFile,
  }) onFetchStatus;

  @override
  State<_VLLMMonitorPanel> createState() => _VLLMMonitorPanelState();
}

class _VLLMMonitorPanelState extends State<_VLLMMonitorPanel> {
  final _hostController = TextEditingController(text: '192.168.100.103');
  final _portController = TextEditingController(text: '22');
  final _userController = TextEditingController(text: 'dev');
  final _passwordController = TextEditingController();
  final _identityFileController = TextEditingController();

  VLLMMonitorMetrics? _metrics;
  bool _loading = false;
  bool _showConnectionSettings = false;
  bool _obscurePassword = true;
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
    _hostController.dispose();
    _portController.dispose();
    _userController.dispose();
    _passwordController.dispose();
    _identityFileController.dispose();
    super.dispose();
  }

  int? get _configuredPort {
    final raw = _portController.text.trim();
    if (raw.isEmpty) return null;
    final parsed = int.tryParse(raw);
    return parsed != null && parsed > 0 ? parsed : null;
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
      final metrics = await widget.onFetchStatus(
        host: _hostController.text,
        port: _configuredPort,
        user: _userController.text,
        password: _passwordController.text,
        identityFile: _identityFileController.text,
      );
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
                      ? 'vLLM host ${_hostController.text.trim().isEmpty ? 'default' : _hostController.text.trim()}'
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
                tooltip: 'vLLM SSH settings',
                onPressed: () => setState(
                    () => _showConnectionSettings = !_showConnectionSettings),
                icon: Icons.tune,
              ),
              const SizedBox(width: 4),
              _RightPanelIconButton(
                tooltip: 'Refresh monitor',
                onPressed: _loading ? null : _refresh,
                icon: Icons.refresh,
              ),
            ],
          ),
        ),
        if (_showConnectionSettings) _buildConnectionSettings(context),
        Expanded(
          child: metrics == null && _loading
              ? const Center(child: CircularProgressIndicator(strokeWidth: 2))
              : CustomScrollView(
                  slivers: [
                    SliverPadding(
                      padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                      sliver: SliverList(
                        delegate: SliverChildListDelegate([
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
                                  value: _memory(metrics.memoryUsedMiB,
                                      metrics.memoryTotalMiB),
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
                              ),
                          ],
                        ]),
                      ),
                    ),
                    if (metrics != null && metrics.gpus.isNotEmpty)
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                        sliver: SliverList.builder(
                          itemCount: metrics.gpus.length,
                          itemBuilder: (context, index) =>
                              _VLLMGPUCard(gpu: metrics.gpus[index]),
                        ),
                      ),
                    if (metrics != null && metrics.warnings.isNotEmpty)
                      SliverPadding(
                        padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
                        sliver: SliverList.builder(
                          itemCount: metrics.warnings.length + 1,
                          itemBuilder: (context, index) {
                            if (index == 0) return const SizedBox(height: 8);
                            return _VLLMMonitorNotice(
                              icon: Icons.warning_amber_outlined,
                              color: Colors.amber,
                              text: metrics.warnings[index - 1],
                            );
                          },
                        ),
                      ),
                  ],
                ),
        ),
      ],
    );
  }

  Widget _buildConnectionSettings(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      margin: const EdgeInsets.fromLTRB(10, 0, 10, 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(Icons.terminal, size: 14, color: palette.muted),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  'SSH connection',
                  style: TextStyle(
                    color: palette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: tcRightPanelSmallFontSize,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Row(
            children: [
              Expanded(
                flex: 3,
                child: _VLLMMonitorTextField(
                  controller: _hostController,
                  label: 'Host',
                  hint: '192.168.100.103',
                ),
              ),
              const SizedBox(width: 8),
              SizedBox(
                width: 72,
                child: _VLLMMonitorTextField(
                  controller: _portController,
                  label: 'Port',
                  hint: '22',
                  keyboardType: TextInputType.number,
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          _VLLMMonitorTextField(
            controller: _userController,
            label: 'SSH user',
            hint: 'dev',
          ),
          const SizedBox(height: 8),
          _VLLMMonitorTextField(
            controller: _passwordController,
            label: 'Password',
            hint: 'optional password auth',
            obscureText: _obscurePassword,
            suffixIcon: IconButton(
              tooltip: _obscurePassword ? 'Show password' : 'Hide password',
              icon: Icon(
                _obscurePassword ? Icons.visibility : Icons.visibility_off,
                size: 16,
              ),
              onPressed: () =>
                  setState(() => _obscurePassword = !_obscurePassword),
            ),
          ),
          const SizedBox(height: 8),
          _VLLMMonitorTextField(
            controller: _identityFileController,
            label: 'Identity file',
            hint: '~/.ssh/id_ed25519 (optional)',
          ),
          const SizedBox(height: 8),
          Row(
            children: [
              Expanded(
                child: Text(
                  'Password or key path is sent to this paired runtime only for the monitor request.',
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: tcRightPanelSmallFontSize,
                  ),
                ),
              ),
              const SizedBox(width: 8),
              FilledButton.icon(
                onPressed: _loading ? null : _refresh,
                icon: _loading
                    ? const SizedBox(
                        width: 12,
                        height: 12,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.play_arrow, size: 16),
                label: const Text('Apply'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _VLLMMonitorTextField extends StatelessWidget {
  const _VLLMMonitorTextField({
    required this.controller,
    required this.label,
    required this.hint,
    this.keyboardType,
    this.obscureText = false,
    this.suffixIcon,
  });

  final TextEditingController controller;
  final String label;
  final String hint;
  final TextInputType? keyboardType;
  final bool obscureText;
  final Widget? suffixIcon;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return TextField(
      controller: controller,
      keyboardType: keyboardType,
      obscureText: obscureText,
      style:
          TextStyle(color: palette.text, fontSize: tcRightPanelSmallFontSize),
      decoration: InputDecoration(
        isDense: true,
        labelText: label,
        hintText: hint,
        labelStyle: TextStyle(color: palette.muted),
        hintStyle: TextStyle(color: palette.muted.withValues(alpha: 0.65)),
        suffixIcon: suffixIcon,
        filled: true,
        fillColor: palette.inputBackground,
        contentPadding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: palette.line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: palette.line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: const BorderSide(color: tcBlue),
        ),
      ),
      onSubmitted: (_) => FocusScope.of(context).unfocus(),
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
