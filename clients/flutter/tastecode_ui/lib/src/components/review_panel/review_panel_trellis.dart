// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

const _trellisDefaultApiBase = String.fromEnvironment(
  'TASTECODE_TRELLIS_API_BASE',
  defaultValue: '/api/trellis',
);

enum _TrellisGenerationPreset { standard, technicalDrawingHighAccuracy }

extension _TrellisGenerationPresetCopy on _TrellisGenerationPreset {
  String get label => switch (this) {
        _TrellisGenerationPreset.standard => 'Standard image',
        _TrellisGenerationPreset.technicalDrawingHighAccuracy =>
          'Technical drawing · high accuracy',
      };

  String get description => switch (this) {
        _TrellisGenerationPreset.standard =>
          'Balanced image-to-3D settings for photos and concept images.',
        _TrellisGenerationPreset.technicalDrawingHighAccuracy =>
          'Preserves drawing detail with deterministic seed, 1536px input, denser mesh, and 4K textures. Best with clean orthographic/front/side/top drawings.',
      };
}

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
  late final TextEditingController _decimationTargetController;
  late final TextEditingController _textureSizeController;
  late final TextEditingController _cadDepthController;
  XFile? _image;
  Uint8List? _imageBytes;
  bool _busy = false;
  bool _checking = false;
  bool _ocrBusy = false;
  bool _cadBusy = false;
  _TrellisGenerationPreset _preset = _TrellisGenerationPreset.standard;
  String _resolution = '512';
  bool _randomizeSeed = true;
  String _status = 'Choose an image, then generate a GLB with TRELLIS.2.';
  String _error = '';
  String _ocrText = '';
  List<String> _ocrFiles = const [];
  Map<String, dynamic>? _cadPlan;
  Uri? _glbUri;
  Uri? _gradioUri;

  @override
  void initState() {
    super.initState();
    _apiController = TextEditingController(text: _trellisDefaultApiBase);
    _seedController = TextEditingController(text: '0');
    _decimationTargetController = TextEditingController(text: '500000');
    _textureSizeController = TextEditingController(text: '2048');
    _cadDepthController = TextEditingController(text: '10');
    _refreshHealth();
  }

  @override
  void dispose() {
    _apiController.dispose();
    _seedController.dispose();
    _decimationTargetController.dispose();
    _textureSizeController.dispose();
    _cadDepthController.dispose();
    super.dispose();
  }

  void _applyPreset(_TrellisGenerationPreset preset) {
    setState(() {
      _preset = preset;
      switch (preset) {
        case _TrellisGenerationPreset.standard:
          _resolution = '512';
          _randomizeSeed = true;
          _decimationTargetController.text = '500000';
          _textureSizeController.text = '2048';
          _status = 'Standard image mode: balanced GLB generation.';
        case _TrellisGenerationPreset.technicalDrawingHighAccuracy:
          _resolution = '1536';
          _randomizeSeed = false;
          _seedController.text = '0';
          _decimationTargetController.text = '1500000';
          _textureSizeController.text = '4096';
          _status =
              'Technical drawing mode: high-detail deterministic GLB generation. Use clean orthographic drawings for best dimensional fidelity.';
      }
    });
  }

  String _numericFieldValue(TextEditingController controller, String fallback) {
    final value = controller.text.trim();
    final parsed = int.tryParse(value);
    if (parsed == null || parsed <= 0) {
      return fallback;
    }
    return parsed.toString();
  }

  String _cadFeatureSummary(Map<String, dynamic> feature) {
    final type = feature['type']?.toString().replaceAll('_', ' ') ?? 'feature';
    final count = feature['count']?.toString() ?? '1';
    final unit = feature['unit']?.toString() ?? '';
    final diameter = feature['diameter'];
    if (diameter != null) {
      return '$count× $type Ø$diameter $unit'.trim();
    }
    final width = feature['width'];
    final height = feature['height'];
    if (width != null && height != null) {
      return '$count× $type $width × $height $unit'.trim();
    }
    return '$count× $type'.trim();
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
              ? 'TRELLIS API is online, CUDA is ${data['cuda'] == true ? 'available' : 'not available'}, and Unlimited-OCR is ${data['ocr_loaded'] == true ? 'loaded' : 'ready to load on demand'}.'
              : 'TRELLIS API responded, model is still loading.';
          final controllerBase = _apiController.text.trim();
          _gradioUri = controllerBase.startsWith('/api/trellis')
              ? Uri.tryParse('/api/trellis/')
              : Uri.tryParse(controllerBase.replaceFirst(':7861', ':7860'));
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
      _ocrText = '';
      _ocrFiles = const [];
      _cadPlan = null;
      _error = '';
      _status = 'Ready to OCR or generate ${p.basename(file.path)}.';
    });
  }


  Future<void> _extractOcr() async {
    final image = _image;
    final imageBytes = _imageBytes;
    if (image == null || imageBytes == null) {
      setState(() => _error = 'Choose an image first.');
      return;
    }
    final uri = _apiUri('/ocr');
    if (uri == null) {
      setState(() => _error = 'Enter a valid TRELLIS/OCR API URL.');
      return;
    }
    setState(() {
      _ocrBusy = true;
      _error = '';
      _ocrText = '';
      _ocrFiles = const [];
      _status = 'Extracting drawing text and 2D dimensions with Unlimited-OCR…';
    });
    try {
      final request = http.MultipartRequest('POST', uri)
        ..fields['mode'] = 'base'
        ..fields['max_length'] = '32768'
        ..fields['save_results'] = 'true'
        ..fields['prompt'] =
            'document parsing. Extract all visible text, dimensions, units, arrows, labels, title blocks, tolerances, geometric notes, and view names from this technical drawing. Return structured markdown with a Dimensions table and unresolved ambiguities.'
        ..files.add(http.MultipartFile.fromBytes(
          'image',
          imageBytes,
          filename: image.name.isEmpty ? p.basename(image.path) : image.name,
        ));
      final streamed =
          await request.send().timeout(const Duration(minutes: 15));
      final response = await http.Response.fromStream(streamed);
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      final data = jsonDecode(response.body) as Map<String, dynamic>;
      final files = data['files'];
      setState(() {
        _ocrText = (data['text'] ?? '').toString().trim();
        _ocrFiles = files is List
            ? files.map((item) => item.toString()).toList(growable: false)
            : const [];
        _status =
            'Extracted OCR/dimensions in ${data['elapsed_seconds'] ?? '?'}s using ${data['model'] ?? 'Unlimited-OCR'}.';
        if (_ocrText.isEmpty) {
          _error = 'OCR completed but returned no text. Try a cleaner crop or higher-resolution source image.';
        }
      });
    } catch (error) {
      setState(() {
        _error = 'OCR failed: $error';
        _status = 'OCR failed.';
      });
    } finally {
      if (mounted) {
        setState(() => _ocrBusy = false);
      }
    }
  }

  Future<void> _generateCadDimensioned() async {
    final image = _image;
    final imageBytes = _imageBytes;
    if (image == null || imageBytes == null) {
      setState(() => _error = 'Choose a technical drawing image first.');
      return;
    }
    final uri = _apiUri('/cad-generate');
    if (uri == null) {
      setState(() => _error = 'Enter a valid TRELLIS/CAD API URL.');
      return;
    }
    setState(() {
      _cadBusy = true;
      _error = '';
      _glbUri = null;
      _cadPlan = null;
      _status = 'Running full CAD pipeline: OCR → dimension parser → dimension-preserving GLB…';
    });
    try {
      final request = http.MultipartRequest('POST', uri)
        ..fields['mode'] = 'base'
        ..fields['max_length'] = '32768'
        ..fields['default_depth'] = _numericFieldValue(_cadDepthController, '10')
        ..fields['default_unit'] = 'mm'
        ..fields['prompt'] =
            'document parsing. Extract all visible text, dimensions, units, arrows, labels, title blocks, tolerances, geometric notes, view names, width, height, depth/thickness/extrusion, diameter, radius, and scale from this CAD technical drawing. Return structured markdown with a Dimensions table.'
        ..files.add(http.MultipartFile.fromBytes(
          'image',
          imageBytes,
          filename: image.name.isEmpty ? p.basename(image.path) : image.name,
        ));
      final streamed = await request.send().timeout(const Duration(minutes: 20));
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
        _cadPlan = data['plan'] is Map<String, dynamic>
            ? data['plan'] as Map<String, dynamic>
            : null;
        final plan = _cadPlan;
        final dimensions = plan == null
            ? 'unknown dimensions'
            : '${plan['width']} × ${plan['height']} × ${plan['depth']} ${plan['units']}';
        _ocrText = ((data['ocr'] as Map<String, dynamic>?)?['text'] ?? _ocrText).toString().trim();
        _status =
            'Generated dimension-preserving CAD GLB in ${data['elapsed_seconds'] ?? '?'}s using parsed $dimensions.';
      });
    } catch (error) {
      setState(() {
        _error = 'CAD pipeline failed: $error';
        _status = 'CAD pipeline failed.';
      });
    } finally {
      if (mounted) {
        setState(() => _cadBusy = false);
      }
    }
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
      _cadPlan = null;
      _status = 'Generating 3D asset… this can take several minutes.';
    });
    try {
      final request = http.MultipartRequest('POST', uri)
        ..fields['resolution'] = _resolution
        ..fields['randomize_seed'] = _randomizeSeed.toString()
        ..fields['seed'] = _seedController.text.trim().isEmpty
            ? '0'
            : _seedController.text.trim()
        ..fields['decimation_target'] =
            _numericFieldValue(_decimationTargetController, '500000')
        ..fields['texture_size'] =
            _numericFieldValue(_textureSizeController, '2048')
        ..fields['preset'] = _preset.name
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
        _status =
            'Generated GLB in ${data['elapsed_seconds'] ?? '?'}s with ${_preset.label} settings.';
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
                      'Generate a high-accuracy GLB from an image or technical drawing',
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
                enabled: !_busy && !_ocrBusy && !_cadBusy,
                style: TextStyle(color: palette.text, fontSize: 12),
                decoration: InputDecoration(
                  labelText: 'TRELLIS API',
                  prefixIcon: Icon(Icons.http, size: 16, color: palette.muted),
                  suffixIcon: IconButton(
                    tooltip: 'Check health',
                    onPressed: _checking || _busy || _cadBusy ? null : _refreshHealth,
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
              Text(
                'Generation preset',
                style: TextStyle(
                  color: palette.text,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final preset in _TrellisGenerationPreset.values)
                    ChoiceChip(
                      label: Text(preset.label),
                      selected: _preset == preset,
                      onSelected: (_busy || _ocrBusy || _cadBusy) ? null : (_) => _applyPreset(preset),
                    ),
                ],
              ),
              const SizedBox(height: 6),
              Text(
                _preset.description,
                style:
                    TextStyle(color: palette.muted, fontSize: 11, height: 1.25),
              ),
              if (_preset ==
                  _TrellisGenerationPreset.technicalDrawingHighAccuracy) ...[
                const SizedBox(height: 8),
                Container(
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: palette.sidebarBackground,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: palette.line),
                  ),
                  child: Text(
                    'Accuracy tips: crop away title blocks/noisy backgrounds, use black lines on white paper, prefer orthographic front/side/top views, and keep one object per image. The generated GLB is AI-estimated geometry, not a dimension-certified CAD model.',
                    style: TextStyle(
                        color: palette.muted, fontSize: 11, height: 1.25),
                  ),
                ),
              ],
              const SizedBox(height: 12),
              OutlinedButton.icon(
                onPressed: (_busy || _cadBusy) ? null : _pickImage,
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
              OutlinedButton.icon(
                onPressed: (_busy || _ocrBusy || _cadBusy) ? null : _extractOcr,
                icon: _ocrBusy
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.document_scanner_outlined),
                label: Text(_ocrBusy
                    ? 'Extracting dimensions…'
                    : 'Extract 2D dimensions with Unlimited-OCR'),
              ),
              if (_ocrText.isNotEmpty) ...[
                const SizedBox(height: 10),
                Container(
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: palette.sidebarBackground,
                    borderRadius: BorderRadius.circular(12),
                    border: Border.all(color: palette.line),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(
                        children: [
                          Icon(Icons.straighten, size: 15, color: palette.text),
                          const SizedBox(width: 6),
                          Expanded(
                            child: Text(
                              'Unlimited-OCR extracted text / dimensions',
                              style: TextStyle(
                                color: palette.text,
                                fontSize: 12,
                                fontWeight: tcAppFontWeight,
                              ),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 8),
                      SelectableText(
                        _ocrText,
                        style: TextStyle(
                          color: palette.muted,
                          fontSize: 11,
                          height: 1.25,
                          fontFamily: tcMonospaceFontFamily,
                        ),
                      ),
                      if (_ocrFiles.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        Text(
                          'Saved OCR artifacts: ${_ocrFiles.take(3).join(', ')}${_ocrFiles.length > 3 ? ' …' : ''}',
                          style: TextStyle(
                            color: palette.muted,
                            fontSize: 10,
                            height: 1.2,
                          ),
                        ),
                      ],
                    ],
                  ),
                ),
              ],
              const SizedBox(height: 12),
              Container(
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: palette.sidebarBackground,
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(color: palette.line),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Icon(Icons.architecture_outlined,
                            size: 15, color: palette.text),
                        const SizedBox(width: 6),
                        Expanded(
                          child: Text(
                            'CAD-style dimension-preserving pipeline',
                            style: TextStyle(
                              color: palette.text,
                              fontSize: 12,
                              fontWeight: tcAppFontWeight,
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 6),
                    Text(
                      'Runs Unlimited-OCR, parses explicit dimensions/units, then exports a GLB with real metric scale. Use this when preserving 2D drawing dimensions matters more than AI-estimated organic shape.',
                      style: TextStyle(
                          color: palette.muted, fontSize: 11, height: 1.25),
                    ),
                    const SizedBox(height: 10),
                    TextField(
                      controller: _cadDepthController,
                      enabled: !_busy && !_ocrBusy && !_cadBusy,
                      keyboardType: TextInputType.number,
                      style: TextStyle(color: palette.text, fontSize: 12),
                      decoration: InputDecoration(
                        labelText: 'Fallback extrusion depth (mm)',
                        helperText: 'Used when drawing lacks depth/thickness',
                        filled: true,
                        fillColor: palette.surface,
                        border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(12)),
                      ),
                    ),
                    const SizedBox(height: 10),
                    FilledButton.icon(
                      onPressed: (_busy || _ocrBusy || _cadBusy)
                          ? null
                          : _generateCadDimensioned,
                      icon: _cadBusy
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.precision_manufacturing_outlined),
                      label: Text(_cadBusy
                          ? 'Building dimensioned CAD GLB…'
                          : 'Parse drawing + generate dimensioned CAD GLB'),
                    ),
                    if (_cadPlan != null) ...[
                      const SizedBox(height: 10),
                      SelectableText(
                        'Parsed plan: ${_cadPlan!['primitive']} · ${_cadPlan!['width']} × ${_cadPlan!['height']} × ${_cadPlan!['depth']} ${_cadPlan!['units']} · scale ${_cadPlan!['scale_to_meters']} m/unit',
                        style: TextStyle(
                          color: palette.muted,
                          fontSize: 11,
                          fontFamily: tcMonospaceFontFamily,
                        ),
                      ),
                      if (_cadPlan!['features'] is List &&
                          (_cadPlan!['features'] as List).isNotEmpty) ...[
                        const SizedBox(height: 6),
                        Text(
                          'Features: ${(_cadPlan!['features'] as List).whereType<Map<String, dynamic>>().map(_cadFeatureSummary).join('; ')}',
                          style: TextStyle(
                              color: palette.muted, fontSize: 10, height: 1.2),
                        ),
                      ],
                      if (_cadPlan!['assumptions'] is List &&
                          (_cadPlan!['assumptions'] as List).isNotEmpty) ...[
                        const SizedBox(height: 6),
                        Text(
                          'Assumptions: ${(_cadPlan!['assumptions'] as List).join('; ')}',
                          style: TextStyle(
                              color: palette.muted, fontSize: 10, height: 1.2),
                        ),
                      ],
                    ],
                  ],
                ),
              ),
              const SizedBox(height: 12),
              DropdownButtonFormField<String>(
                key: ValueKey('trellis-resolution-$_resolution'),
                initialValue: _resolution,
                dropdownColor: palette.surface,
                items: const [
                  DropdownMenuItem(value: '512', child: Text('512 · faster')),
                  DropdownMenuItem(
                      value: '1024', child: Text('1024 · higher quality')),
                  DropdownMenuItem(
                      value: '1536', child: Text('1536 · slowest')),
                ],
                onChanged: (_busy || _cadBusy)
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
              const SizedBox(height: 10),
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _decimationTargetController,
                      enabled: !_busy && !_cadBusy,
                      keyboardType: TextInputType.number,
                      style: TextStyle(color: palette.text, fontSize: 12),
                      decoration: InputDecoration(
                        labelText: 'Mesh target faces',
                        helperText: 'Higher keeps more technical detail',
                        filled: true,
                        fillColor: palette.sidebarBackground,
                        border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(12)),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: TextField(
                      controller: _textureSizeController,
                      enabled: !_busy && !_cadBusy,
                      keyboardType: TextInputType.number,
                      style: TextStyle(color: palette.text, fontSize: 12),
                      decoration: InputDecoration(
                        labelText: 'Texture size',
                        helperText: '2048 or 4096',
                        filled: true,
                        fillColor: palette.sidebarBackground,
                        border: OutlineInputBorder(
                            borderRadius: BorderRadius.circular(12)),
                      ),
                    ),
                  ),
                ],
              ),
              CheckboxListTile(
                value: _randomizeSeed,
                onChanged: (_busy || _cadBusy)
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
                  enabled: !_busy && !_cadBusy,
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
                onPressed: (_busy || _ocrBusy || _cadBusy) ? null : _generate,
                icon: _busy
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.auto_awesome),
                label: Text(_busy
                    ? 'Generating…'
                    : _preset ==
                            _TrellisGenerationPreset
                                .technicalDrawingHighAccuracy
                        ? 'Generate high-accuracy drawing GLB'
                        : 'Generate 3D GLB'),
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
