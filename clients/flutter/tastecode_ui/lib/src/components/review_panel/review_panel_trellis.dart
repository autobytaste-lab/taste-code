// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

const _trellisDefaultApiBase = String.fromEnvironment(
  'TASTECODE_TRELLIS_API_BASE',
  defaultValue: '/api/trellis',
);

class _TrellisPanelHeader extends StatelessWidget {
  const _TrellisPanelHeader();

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(Icons.view_in_ar_outlined,
            size: 14, color: context.tcPalette.text),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            'TRELLIS.2 Image → 3D',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
        ),
        const SizedBox(width: 6),
        Flexible(
          child: Text(
            'dev@192.168.100.103:7861',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.end,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: tcRightPanelSmallFontSize,
            ),
          ),
        ),
      ],
    );
  }
}

class _TrellisImageTo3DPanel extends StatefulWidget {
  const _TrellisImageTo3DPanel({super.key});

  @override
  State<_TrellisImageTo3DPanel> createState() => _TrellisImageTo3DPanelState();
}

class _TrellisImageTo3DPanelState extends State<_TrellisImageTo3DPanel> {
  late final TextEditingController _apiController;
  late final TextEditingController _seedController;
  XFile? _image;
  Uint8List? _imageBytes;
  bool _busy = false;
  bool _checking = false;
  String _resolution = '512';
  bool _randomizeSeed = true;
  String _status = 'Choose an image, then generate a GLB with TRELLIS.2.';
  String _error = '';
  Uri? _glbUri;
  Uri? _gradioUri;

  @override
  void initState() {
    super.initState();
    _apiController = TextEditingController(text: _trellisDefaultApiBase);
    _seedController = TextEditingController(text: '0');
    _refreshHealth();
  }

  @override
  void dispose() {
    _apiController.dispose();
    _seedController.dispose();
    super.dispose();
  }

  Uri? _apiUri(String path) {
    final base = _apiController.text.trim();
    if (base.isEmpty) {
      return null;
    }
    final normalized =
        base.endsWith('/') ? base.substring(0, base.length - 1) : base;
    return Uri.tryParse('$normalized$path');
  }

  Future<void> _refreshHealth() async {
    final uri = _apiUri('/health');
    if (uri == null) {
      setState(() => _error = 'Enter a valid TRELLIS API URL.');
      return;
    }
    setState(() {
      _checking = true;
      _error = '';
    });
    try {
      final response = await http.get(uri).timeout(const Duration(seconds: 20));
      if (response.statusCode >= 200 && response.statusCode < 300) {
        final data = jsonDecode(response.body) as Map<String, dynamic>;
        setState(() {
          _status = data['ok'] == true
              ? 'TRELLIS API is online and CUDA is ${data['cuda'] == true ? 'available' : 'not available'}.'
              : 'TRELLIS API responded, model is still loading.';
          _gradioUri = Uri.tryParse(
            final controllerBase = _apiController.text.trim();
            _gradioUri = controllerBase.startsWith('/api/trellis')
                ? Uri.tryParse('/api/trellis/')
                : Uri.tryParse(controllerBase.replaceFirst(':7861', ':7860'));
          );
        });
      } else {
        setState(
            () => _error = 'Health check failed: HTTP ${response.statusCode}');
      }
    } catch (error) {
      setState(() => _error = 'Health check failed: $error');
    } finally {
      if (mounted) {
        setState(() => _checking = false);
      }
    }
  }

  Future<void> _pickImage() async {
    final file = await openFile(
      acceptedTypeGroups: const [
        XTypeGroup(
          label: 'Images',
          extensions: ['png', 'jpg', 'jpeg', 'webp'],
          mimeTypes: ['image/png', 'image/jpeg', 'image/webp'],
        ),
      ],
    );
    if (file == null) {
      return;
    }
    final bytes = await file.readAsBytes();
    if (!mounted) {
      return;
    }
    setState(() {
      _image = file;
      _imageBytes = bytes;
      _glbUri = null;
      _error = '';
      _status = 'Ready to generate ${p.basename(file.path)}.';
    });
  }

  Future<void> _generate() async {
    final image = _image;
    final imageBytes = _imageBytes;
    if (image == null || imageBytes == null) {
      setState(() => _error = 'Choose an image first.');
      return;
    }
    final uri = _apiUri('/generate');
    if (uri == null) {
      setState(() => _error = 'Enter a valid TRELLIS API URL.');
      return;
    }
    setState(() {
      _busy = true;
      _error = '';
      _glbUri = null;
      _status = 'Generating 3D asset… this can take several minutes.';
    });
    try {
      final request = http.MultipartRequest('POST', uri)
        ..fields['resolution'] = _resolution
        ..fields['randomize_seed'] = _randomizeSeed.toString()
        ..fields['seed'] = _seedController.text.trim().isEmpty
            ? '0'
            : _seedController.text.trim()
        ..fields['decimation_target'] = '500000'
        ..fields['texture_size'] = '2048'
        ..files.add(http.MultipartFile.fromBytes(
          'image',
          imageBytes,
          filename: image.name.isEmpty ? p.basename(image.path) : image.name,
        ));
      final streamed =
          await request.send().timeout(const Duration(minutes: 30));
      final response = await http.Response.fromStream(streamed);
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      final data = jsonDecode(response.body) as Map<String, dynamic>;
      final url = data['glb_url']?.toString() ?? '';
      final absoluteUrl = url.startsWith('http')
          ? url
          : '${_apiController.text.trim().replaceFirst(RegExp(r'/+$'), '')}$url';
      setState(() {
        _glbUri = Uri.tryParse(absoluteUrl);
        _status = 'Generated GLB in ${data['elapsed_seconds'] ?? '?'}s.';
      });
    } catch (error) {
      setState(() {
        _error = 'Generation failed: $error';
        _status = 'Generation failed.';
      });
    } finally {
      if (mounted) {
        setState(() => _busy = false);
      }
    }
  }

  Future<void> _openUri(Uri? uri) async {
    if (uri == null) {
      return;
    }
    try {
      await io.Process.run('open', [uri.toString()]);
    } catch (_) {
      // Native-only convenience; web/native sandbox failures are non-fatal.
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return ListView(
      key: const ValueKey('trellis-image-to-3d-panel'),
      padding: const EdgeInsets.all(12),
      children: [
        Container(
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: palette.surface,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: palette.line),
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  Icon(Icons.view_in_ar_outlined,
                      color: palette.text, size: 24),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'Generate a 3D GLB from an image',
                      style: TextStyle(
                        color: palette.text,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              Text(
                _status,
                style:
                    TextStyle(color: palette.muted, fontSize: 12, height: 1.3),
              ),
              if (_error.isNotEmpty) ...[
                const SizedBox(height: 8),
                Text(_error,
                    style: const TextStyle(color: tcRed, fontSize: 12)),
              ],
              const SizedBox(height: 12),
              TextField(
                controller: _apiController,
                enabled: !_busy,
                style: TextStyle(color: palette.text, fontSize: 12),
                decoration: InputDecoration(
                  labelText: 'TRELLIS API',
                  prefixIcon: Icon(Icons.http, size: 16, color: palette.muted),
                  suffixIcon: IconButton(
                    tooltip: 'Check health',
                    onPressed: _checking || _busy ? null : _refreshHealth,
                    icon: _checking
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.refresh),
                  ),
                  filled: true,
                  fillColor: palette.sidebarBackground,
                  border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12)),
                ),
              ),
              const SizedBox(height: 12),
              OutlinedButton.icon(
                onPressed: _busy ? null : _pickImage,
                icon: const Icon(Icons.upload_file_outlined),
                label: Text(
                    _image == null ? 'Choose image' : p.basename(_image!.path)),
              ),
              if (_imageBytes != null) ...[
                const SizedBox(height: 10),
                ClipRRect(
                  borderRadius: BorderRadius.circular(12),
                  child: Image.memory(
                    _imageBytes!,
                    height: 180,
                    fit: BoxFit.contain,
                    errorBuilder: (_, __, ___) => Container(
                      height: 120,
                      alignment: Alignment.center,
                      color: palette.sidebarBackground,
                      child: Text('Image preview unavailable',
                          style: TextStyle(color: palette.muted)),
                    ),
                  ),
                ),
              ],
              const SizedBox(height: 12),
              DropdownButtonFormField<String>(
                initialValue: _resolution,
                dropdownColor: palette.surface,
                items: const [
                  DropdownMenuItem(value: '512', child: Text('512 · faster')),
                  DropdownMenuItem(
                      value: '1024', child: Text('1024 · higher quality')),
                  DropdownMenuItem(
                      value: '1536', child: Text('1536 · slowest')),
                ],
                onChanged: _busy
                    ? null
                    : (value) => setState(() => _resolution = value ?? '512'),
                decoration: InputDecoration(
                  labelText: 'Resolution',
                  filled: true,
                  fillColor: palette.sidebarBackground,
                  border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12)),
                ),
              ),
              CheckboxListTile(
                value: _randomizeSeed,
                onChanged: _busy
                    ? null
                    : (value) => setState(() => _randomizeSeed = value ?? true),
                dense: true,
                contentPadding: EdgeInsets.zero,
                title: Text('Randomize seed',
                    style: TextStyle(color: palette.text, fontSize: 12)),
              ),
              if (!_randomizeSeed)
                TextField(
                  controller: _seedController,
                  enabled: !_busy,
                  keyboardType: TextInputType.number,
                  style: TextStyle(color: palette.text, fontSize: 12),
                  decoration: InputDecoration(
                    labelText: 'Seed',
                    filled: true,
                    fillColor: palette.sidebarBackground,
                    border: OutlineInputBorder(
                        borderRadius: BorderRadius.circular(12)),
                  ),
                ),
              const SizedBox(height: 12),
              FilledButton.icon(
                onPressed: _busy ? null : _generate,
                icon: _busy
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.auto_awesome),
                label: Text(_busy ? 'Generating…' : 'Generate 3D GLB'),
              ),
            ],
          ),
        ),
        if (_glbUri != null) ...[
          const SizedBox(height: 12),
          Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: palette.surface,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: palette.line),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text('Result GLB',
                    style: TextStyle(
                        color: palette.text, fontWeight: tcAppFontWeight)),
                const SizedBox(height: 6),
                SelectableText(_glbUri.toString(),
                    style: TextStyle(color: palette.muted, fontSize: 12)),
                const SizedBox(height: 10),
                FilledButton.icon(
                  onPressed: () => _openUri(_glbUri),
                  icon: const Icon(Icons.open_in_browser),
                  label: const Text('Open / download GLB'),
                ),
              ],
            ),
          ),
        ],
        const SizedBox(height: 12),
        OutlinedButton.icon(
          onPressed: _gradioUri == null ? null : () => _openUri(_gradioUri),
          icon: const Icon(Icons.web_asset_outlined),
          label: const Text('Open full TRELLIS Gradio UI'),
        ),
      ],
    );
  }
}
