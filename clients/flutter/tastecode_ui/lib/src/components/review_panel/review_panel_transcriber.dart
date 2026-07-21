// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

const _transcriberApiBaseOverride = String.fromEnvironment(
  'TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE',
  defaultValue: '',
);
const _transcriberPublicWebDefault = '/api/transcriber';

String transcriberApiBaseFromRuntimeUrl(String runtimeUrl) {
  if (_transcriberApiBaseOverride.trim().isNotEmpty) {
    return _transcriberApiBaseOverride.trim();
  }
  final uri = Uri.tryParse(runtimeUrl.trim());
  if (uri == null || uri.host.isEmpty) {
    return '';
  }
  if (uri.host == 'codes.autobytaste.uk') {
    return _transcriberPublicWebDefault;
  }
  final scheme = uri.scheme.isEmpty ? 'http' : uri.scheme;
  return Uri(
    scheme: scheme,
    host: uri.host,
    port: uri.hasPort ? uri.port : null,
    path: _transcriberPublicWebDefault,
  ).toString().replaceFirst(RegExp(r'/$'), '');
}

Future<String> _loadTranscriberDefaultApiBase() async {
  if (_transcriberApiBaseOverride.trim().isNotEmpty) {
    return _transcriberApiBaseOverride.trim();
  }
  try {
    final preferences = await SharedPreferences.getInstance()
        .timeout(const Duration(seconds: 2));
    final pairedRuntimeUrl = preferences.getString(pairedRuntimeUrlKey) ?? '';
    final remoteApiBase = transcriberApiBaseFromRuntimeUrl(pairedRuntimeUrl);
    if (remoteApiBase.isNotEmpty) {
      return remoteApiBase;
    }
  } catch (_) {
    // Fall through to the empty same-origin/default field below.
  }
  return '';
}

class _TranscriberPanelHeader extends StatelessWidget {
  const _TranscriberPanelHeader();

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(Icons.record_voice_over_outlined,
            size: 14, color: context.tcPalette.text),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            'Employee Seller Sample',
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
            'voice feature · embedding',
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

class _TranscriberSectionCard extends StatelessWidget {
  const _TranscriberSectionCard({
    required this.title,
    required this.children,
  });

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      margin: const EdgeInsets.only(bottom: 12),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: palette.sidebarBackground,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: palette.line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              color: palette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
          const SizedBox(height: 10),
          ...children,
        ],
      ),
    );
  }
}

class _VietnameseConversationTranscriberPanel extends StatefulWidget {
  const _VietnameseConversationTranscriberPanel({super.key});

  @override
  State<_VietnameseConversationTranscriberPanel> createState() =>
      _VietnameseConversationTranscriberPanelState();
}

class _VietnameseConversationTranscriberPanelState
    extends State<_VietnameseConversationTranscriberPanel> {
  late final TextEditingController _apiController;
  late final TextEditingController _tokenController;
  late final TextEditingController _staffIdController;
  late final TextEditingController _staffNameController;
  late final TextEditingController _staffRoleController;
  late final TextEditingController _domainController;
  XFile? _audio;
  Uint8List? _audioBytes;
  XFile? _staffAudio;
  Uint8List? _staffAudioBytes;
  bool _checking = false;
  bool _busy = false;
  bool _staffBusy = false;
  bool _modelsBusy = false;
  bool _configBusy = false;
  int _targetSpeakers = 2;
  String _accuracyProfile = 'high';
  String _activeView = 'segments';
  String _status =
      'Connect to the deployed Vietnamese conversation transcriber service.';
  String _error = '';
  String _staffStatus = 'No employee seller embedding extracted yet.';
  List<Map<String, dynamic>> _staffSpeakers = const <Map<String, dynamic>>[];
  Map<String, dynamic>? _health;
  Map<String, dynamic>? _config;
  Map<String, dynamic>? _models;
  Map<String, dynamic>? _result;
  String _plainText = '';
  String _srtText = '';
  String _jsonText = '';

  @override
  void initState() {
    super.initState();
    _apiController = TextEditingController();
    _tokenController = TextEditingController();
    _staffIdController = TextEditingController();
    _staffNameController = TextEditingController();
    _staffRoleController = TextEditingController(text: 'sales_consultant');
    _domainController = TextEditingController(text: 'skincare_sales');
    unawaited(_initializeDefaultApiBase());
  }

  Future<void> _initializeDefaultApiBase() async {
    final apiBase = await _loadTranscriberDefaultApiBase();
    if (!mounted) return;
    setState(() {
      _apiController.text = apiBase;
      _status = apiBase.isEmpty
          ? 'Enter the deployed service URL or use same-origin /api/transcriber.'
          : 'Deployed transcriber service: $apiBase';
    });
    if (apiBase.isNotEmpty) {
      await _refreshHealth(loadStaff: true);
    }
  }

  @override
  void dispose() {
    _apiController.dispose();
    _tokenController.dispose();
    _staffIdController.dispose();
    _staffNameController.dispose();
    _staffRoleController.dispose();
    _domainController.dispose();
    super.dispose();
  }

  Uri? _apiUri(String path) {
    final base = _apiController.text.trim();
    if (base.isEmpty) return null;
    final normalized =
        base.endsWith('/') ? base.substring(0, base.length - 1) : base;
    return Uri.tryParse('$normalized$path');
  }

  bool get _usesRuntimeProxy =>
      _apiController.text.trim().isEmpty ||
      _apiController.text.trim().startsWith('/api/transcriber');

  Map<String, String> _authHeaders() {
    final token = _tokenController.text.trim();
    if (_usesRuntimeProxy) {
      return const <String, String>{};
    }
    return token.isEmpty
        ? const <String, String>{}
        : {'Authorization': 'Bearer $token'};
  }

  String _selectedAudioName(XFile? audio, String fallback) {
    if (audio == null) return fallback;
    return audio.name.isEmpty ? p.basename(audio.path) : audio.name;
  }

  Future<void> _refreshHealth({bool loadStaff = false}) async {
    final uri = _apiUri('/health');
    if (uri == null) {
      setState(() => _error = 'Enter a valid deployed transcriber API URL.');
      return;
    }
    setState(() {
      _checking = true;
      _error = '';
    });
    try {
      final response = await http.get(uri).timeout(const Duration(seconds: 20));
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      final data = jsonDecode(response.body) as Map<String, dynamic>;
      setState(() {
        _health = data;
        _status = data['loaded'] == true
            ? 'Ready: ${data['model'] ?? 'ASR'} on ${data['device'] ?? 'device'} · ${data['enrolled_speakers'] ?? 0} enrolled seller(s).'
            : 'Service online; models will load on first transcription.';
        _targetSpeakers =
            (data['target_speakers'] as num?)?.toInt() ?? _targetSpeakers;
      });
      if (loadStaff) {
        await _refreshStaffSpeakers(silent: true);
      }
    } catch (error) {
      setState(() => _error = 'Health check failed: $error');
    } finally {
      if (mounted) setState(() => _checking = false);
    }
  }

  Future<void> _loadModels() async {
    final uri = _apiUri('/v1/models');
    if (uri == null) {
      setState(() => _error = 'Enter a valid deployed transcriber API URL.');
      return;
    }
    setState(() {
      _modelsBusy = true;
      _error = '';
      _status = 'Loading deployed model list…';
    });
    try {
      final response = await http
          .get(uri, headers: _authHeaders())
          .timeout(const Duration(seconds: 30));
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      setState(() {
        _models = jsonDecode(response.body) as Map<String, dynamic>;
        _status = 'Model list loaded from deployed service.';
      });
    } catch (error) {
      setState(() => _error = 'Could not load models: $error');
    } finally {
      if (mounted) setState(() => _modelsBusy = false);
    }
  }

  Future<void> _loadConfig() async {
    final uri = _apiUri('/debug/config');
    if (uri == null) {
      setState(() => _error = 'Enter a valid deployed transcriber API URL.');
      return;
    }
    setState(() {
      _configBusy = true;
      _error = '';
      _status = 'Loading deployed transcriber config…';
    });
    try {
      final response = await http
          .get(uri, headers: _authHeaders())
          .timeout(const Duration(seconds: 30));
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      setState(() {
        _config = jsonDecode(response.body) as Map<String, dynamic>;
        _status = 'Config loaded. Secrets are redacted by the service.';
      });
    } catch (error) {
      setState(() => _error = 'Could not load debug config: $error');
    } finally {
      if (mounted) setState(() => _configBusy = false);
    }
  }

  Future<void> _pickAudio() async {
    final file = await openFile(
      acceptedTypeGroups: const [
        XTypeGroup(
          label: 'Audio',
          extensions: [
            'wav',
            'mp3',
            'm4a',
            'aac',
            'flac',
            'ogg',
            'opus',
            'webm'
          ],
          mimeTypes: ['audio/*', 'video/webm'],
        ),
      ],
    );
    if (file == null) return;
    final bytes = await file.readAsBytes();
    if (!mounted) return;
    setState(() {
      _audio = file;
      _audioBytes = bytes;
      _result = null;
      _plainText = '';
      _srtText = '';
      _jsonText = '';
      _activeView = 'segments';
      _error = '';
      _status =
          'Ready to transcribe ${_selectedAudioName(file, 'selected file')}.';
    });
  }

  Future<void> _pickStaffAudio() async {
    final file = await openFile(
      acceptedTypeGroups: const [
        XTypeGroup(
          label: 'Audio',
          extensions: [
            'wav',
            'mp3',
            'm4a',
            'aac',
            'flac',
            'ogg',
            'opus',
            'webm'
          ],
          mimeTypes: ['audio/*', 'video/webm'],
        ),
      ],
    );
    if (file == null) return;
    final bytes = await file.readAsBytes();
    if (!mounted) return;
    setState(() {
      _staffAudio = file;
      _staffAudioBytes = bytes;
      _error = '';
      _staffStatus =
          'Ready to enroll ${_selectedAudioName(file, 'selected staff sample')}.';
    });
  }

  Future<void> _refreshStaffSpeakers({bool silent = false}) async {
    final uri = _apiUri('/v1/speakers/staff');
    if (uri == null) {
      setState(() => _error = 'Enter a valid deployed transcriber API URL.');
      return;
    }
    setState(() {
      _staffBusy = true;
      _error = '';
      if (!silent) _staffStatus = 'Loading enrolled seller voiceprints…';
    });
    try {
      final response = await http
          .get(uri, headers: _authHeaders())
          .timeout(const Duration(seconds: 30));
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      final data = jsonDecode(response.body) as Map<String, dynamic>;
      final speakers = (data['speakers'] as List?)
              ?.whereType<Map>()
              .map((entry) => Map<String, dynamic>.from(entry))
              .toList() ??
          const <Map<String, dynamic>>[];
      setState(() {
        _staffSpeakers = speakers;
        _staffStatus = '${speakers.length} enrolled seller voiceprint(s).';
      });
    } catch (error) {
      setState(() => _error = 'Could not load seller voiceprints: $error');
    } finally {
      if (mounted) setState(() => _staffBusy = false);
    }
  }

  Future<void> _extractStaffEmbedding() async {
    final audio = _staffAudio;
    final audioBytes = _staffAudioBytes;
    final staffId = _staffIdController.text.trim();
    if (audio == null || audioBytes == null) {
      setState(() =>
          _error = 'Choose an employee seller reference recording first.');
      return;
    }
    if (staffId.isEmpty) {
      setState(() => _error = 'Enter a stable employee seller ID first.');
      return;
    }
    final uri = _apiUri('/v1/speakers/staff/enroll');
    if (uri == null) {
      setState(() => _error = 'Enter a valid deployed transcriber API URL.');
      return;
    }
    setState(() {
      _staffBusy = true;
      _error = '';
      _staffStatus = 'Uploading reference sample and enrolling voiceprint…';
    });
    try {
      final request = http.MultipartRequest('POST', uri)
        ..fields['staff_id'] = staffId
        ..fields['display_name'] = _staffNameController.text.trim().isEmpty
            ? staffId
            : _staffNameController.text.trim()
        ..fields['role'] = _staffRoleController.text.trim().isEmpty
            ? 'sales_consultant'
            : _staffRoleController.text.trim()
        ..headers.addAll(_authHeaders())
        ..files.add(http.MultipartFile.fromBytes(
          'file',
          audioBytes,
          filename: _selectedAudioName(audio, 'staff.wav'),
        ));
      final streamed = await request.send().timeout(const Duration(hours: 2));
      final response = await http.Response.fromStream(streamed);
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      final data = jsonDecode(response.body) as Map<String, dynamic>;
      setState(() {
        _staffStatus =
            'Enrolled ${data['display_name'] ?? data['staff_id'] ?? staffId}: ${data['embedding_count'] ?? 1} embedding(s) from ${data['sample_count'] ?? 1} sample(s).';
      });
      await _refreshStaffSpeakers();
      await _refreshHealth();
    } catch (error) {
      setState(() => _error = 'Voiceprint enrollment failed: $error');
    } finally {
      if (mounted) setState(() => _staffBusy = false);
    }
  }

  Future<void> _deleteStaffSpeaker(String staffId) async {
    final uri = _apiUri('/v1/speakers/staff/${Uri.encodeComponent(staffId)}');
    if (uri == null) {
      setState(() => _error = 'Enter a valid deployed transcriber API URL.');
      return;
    }
    setState(() {
      _staffBusy = true;
      _error = '';
      _staffStatus = 'Deleting $staffId voiceprint…';
    });
    try {
      final response = await http
          .delete(uri, headers: _authHeaders())
          .timeout(const Duration(seconds: 30));
      if (response.statusCode < 200 || response.statusCode >= 300) {
        throw Exception('HTTP ${response.statusCode}: ${response.body}');
      }
      await _refreshStaffSpeakers();
      await _refreshHealth();
    } catch (error) {
      setState(() => _error = 'Could not delete $staffId: $error');
    } finally {
      if (mounted) setState(() => _staffBusy = false);
    }
  }

  Future<String> _submit({required String responseFormat}) async {
    final audio = _audio;
    final audioBytes = _audioBytes;
    if (audio == null || audioBytes == null) {
      throw Exception('Choose an audio file first.');
    }
    final uri = _apiUri('/v1/audio/conversation/transcriptions');
    if (uri == null) {
      throw Exception('Enter a valid deployed transcriber API URL.');
    }
    final request = http.MultipartRequest('POST', uri)
      ..fields['target_speakers'] = _targetSpeakers.toString()
      ..fields['response_format'] = responseFormat
      ..fields['domain'] = _domainController.text.trim().isEmpty
          ? 'skincare_sales'
          : _domainController.text.trim()
      ..fields['accuracy_profile'] = _accuracyProfile
      ..files.add(http.MultipartFile.fromBytes(
        'file',
        audioBytes,
        filename: _selectedAudioName(audio, 'conversation.wav'),
      ));
    request.headers.addAll(_authHeaders());
    final streamed = await request.send().timeout(const Duration(hours: 2));
    final response = await http.Response.fromStream(streamed);
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw Exception('HTTP ${response.statusCode}: ${response.body}');
    }
    return response.body;
  }

  Future<void> _transcribe() async {
    setState(() {
      _busy = true;
      _error = '';
      _status =
          'Uploading to deployed service… first run may load large models.';
      _result = null;
      _plainText = '';
      _srtText = '';
      _jsonText = '';
      _activeView = 'segments';
    });
    try {
      final raw = await _submit(responseFormat: 'json');
      final data = jsonDecode(raw) as Map<String, dynamic>;
      const encoder = JsonEncoder.withIndent('  ');
      setState(() {
        _result = data;
        _plainText = data['text']?.toString() ?? '';
        _jsonText = encoder.convert(data);
        _status =
            'Transcribed ${((data['segments'] as List?) ?? const []).length} segments in ${data['processing_seconds'] ?? '?'}s.';
      });
    } catch (error) {
      setState(() {
        _error = 'Transcription failed: $error';
        _status = 'Transcription failed.';
      });
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _loadText() async {
    setState(() {
      _busy = true;
      _error = '';
      _status = 'Requesting plain text output…';
    });
    try {
      final text = await _submit(responseFormat: 'text');
      setState(() {
        _plainText = text;
        _activeView = 'text';
        _status = 'Plain text output ready.';
      });
    } catch (error) {
      setState(() => _error = 'Text request failed: $error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _loadSrt() async {
    setState(() {
      _busy = true;
      _error = '';
      _status = 'Requesting SRT output…';
    });
    try {
      final text = await _submit(responseFormat: 'srt');
      setState(() {
        _srtText = text;
        _activeView = 'srt';
        _status = 'SRT output ready.';
      });
    } catch (error) {
      setState(() => _error = 'SRT request failed: $error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _formatTime(Object? value) {
    final seconds = value is num ? value.toDouble() : 0.0;
    final minutes = seconds ~/ 60;
    final secs = (seconds % 60).toStringAsFixed(2).padLeft(5, '0');
    return '$minutes:$secs';
  }

  String _fmtPercent(Object? value) {
    if (value is! num) return '—';
    return '${(value.toDouble() * 100).round()}%';
  }

  Widget _miniMetric(String label, String value) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: palette.line),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(label,
            style: TextStyle(
                color: palette.muted, fontSize: tcRightPanelSmallFontSize)),
        const SizedBox(height: 2),
        Text(value,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: palette.text, fontWeight: tcAppFontWeight)),
      ]),
    );
  }

  Widget _resultView(Map<String, dynamic>? result) {
    final palette = context.tcPalette;
    if (_activeView == 'text') {
      return SelectableText(
        _plainText.isEmpty
            ? 'Generate or transcribe to view plain text.'
            : _plainText,
        style: TextStyle(color: palette.text),
      );
    }
    if (_activeView == 'srt') {
      return SelectableText(
        _srtText.isEmpty ? 'Generate SRT to view subtitles.' : _srtText,
        style: TextStyle(color: palette.text, fontFamily: 'monospace'),
      );
    }
    if (_activeView == 'json') {
      return SelectableText(
        _jsonText.isEmpty ? 'Transcribe JSON to view raw response.' : _jsonText,
        style: TextStyle(color: palette.text, fontFamily: 'monospace'),
      );
    }
    final segments =
        (result?['segments'] as List?)?.whereType<Map>().toList() ??
            const <Map>[];
    if (segments.isEmpty) {
      return Text('No segments returned yet.',
          style: TextStyle(color: palette.muted));
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final seg in segments) _segmentCard(seg),
      ],
    );
  }

  Widget _segmentCard(Map seg) {
    final palette = context.tcPalette;
    final speakerConfidence = seg['speaker_confidence'];
    final confidenceLabel = speakerConfidence is num
        ? '${(speakerConfidence * 100).round()}% speaker'
        : 'speaker confidence —';
    final identityConfidence = seg['identity_confidence'];
    final identityName = seg['speaker_name']?.toString() ?? '';
    final needsReview = seg['needs_review'] == true;
    final role = seg['role']?.toString() ?? '';
    final source = seg['speaker_source']?.toString() ?? 'diarization';
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: palette.surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
            color:
                needsReview ? tcYellow.withValues(alpha: .75) : palette.line),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
            decoration: BoxDecoration(
              color: (seg['speaker']?.toString().endsWith('01') ?? false)
                  ? const Color(0xFF8B5CF6).withValues(alpha: .18)
                  : tcBlue.withValues(alpha: .18),
              borderRadius: BorderRadius.circular(999),
            ),
            child: Text(
              identityName.isEmpty
                  ? (seg['speaker']?.toString() ?? 'SPEAKER')
                  : '${seg['speaker'] ?? 'SPEAKER'} · $identityName',
              style: TextStyle(
                color: palette.text,
                fontWeight: tcAppFontWeight,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ),
          const SizedBox(width: 6),
          if (role.isNotEmpty)
            Flexible(
              child: Text(role,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                      color: palette.muted,
                      fontSize: tcRightPanelSmallFontSize)),
            ),
          const Spacer(),
          Text('${_formatTime(seg['start'])} → ${_formatTime(seg['end'])}',
              style: TextStyle(
                  color: palette.muted, fontSize: tcRightPanelSmallFontSize)),
        ]),
        const SizedBox(height: 6),
        Wrap(spacing: 6, runSpacing: 4, children: [
          _TranscriberSegmentBadge(
              label: confidenceLabel,
              color: needsReview ? tcYellow : palette.muted),
          _TranscriberSegmentBadge(label: source, color: palette.muted),
          if (identityConfidence is num)
            _TranscriberSegmentBadge(
                label: 'voice ${_fmtPercent(identityConfidence)}',
                color: needsReview ? tcYellow : tcGreen),
          if (seg['staff_id'] != null)
            _TranscriberSegmentBadge(
                label: 'staff ${seg['staff_id']}', color: tcGreen),
          if (seg['overlap'] == true)
            const _TranscriberSegmentBadge(label: 'overlap', color: tcYellow),
          if (needsReview)
            const _TranscriberSegmentBadge(
                label: 'review speaker', color: tcYellow),
        ]),
        const SizedBox(height: 6),
        SelectableText(seg['text']?.toString() ?? '',
            style: TextStyle(color: palette.text)),
      ]),
    );
  }

  List<Widget> _speakerIdentityWidgets(Map<String, dynamic> result) {
    final palette = context.tcPalette;
    final speakers = (result['speakers'] as Map?)?.cast<String, dynamic>() ??
        const <String, dynamic>{};
    if (speakers.isEmpty) return const <Widget>[];
    return [
      const SizedBox(height: 10),
      Text('Speaker identities',
          style: TextStyle(color: palette.text, fontWeight: tcAppFontWeight)),
      const SizedBox(height: 6),
      for (final entry in speakers.entries)
        Builder(builder: (context) {
          final value = entry.value is Map
              ? Map<String, dynamic>.from(entry.value as Map)
              : const <String, dynamic>{};
          final matched = value['matched'] == true;
          final candidates =
              (value['candidates'] as List?)?.whereType<Map>().toList() ??
                  const <Map>[];
          return Container(
            margin: const EdgeInsets.only(bottom: 6),
            padding: const EdgeInsets.all(8),
            decoration: BoxDecoration(
              color: palette.surface,
              borderRadius: BorderRadius.circular(8),
              border: Border.all(color: palette.line),
            ),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(
                  child: Text(
                    matched
                        ? '${entry.key} → ${value['display_name'] ?? value['staff_id'] ?? 'matched seller'}'
                        : '${entry.key} → unidentified',
                    style: TextStyle(
                        color: palette.text, fontWeight: tcAppFontWeight),
                  ),
                ),
                _TranscriberSegmentBadge(
                    label: _fmtPercent(value['confidence']),
                    color: value['needs_review'] == true ? tcYellow : tcGreen),
              ]),
              if (value['role'] != null || value['staff_id'] != null) ...[
                const SizedBox(height: 4),
                Text(
                  [value['staff_id'], value['role']]
                      .where(
                          (item) => item != null && item.toString().isNotEmpty)
                      .join(' · '),
                  style: TextStyle(
                      color: palette.muted,
                      fontSize: tcRightPanelSmallFontSize),
                ),
              ],
              if (candidates.isNotEmpty) ...[
                const SizedBox(height: 4),
                Text(
                  'Candidates: ${candidates.map((candidate) => '${candidate['display_name'] ?? candidate['staff_id']} ${_fmtPercent(candidate['confidence'])}').join(', ')}',
                  style: TextStyle(
                      color: palette.muted,
                      fontSize: tcRightPanelSmallFontSize),
                ),
              ],
            ]),
          );
        }),
    ];
  }

  Widget _analysisCard(Map<String, dynamic> result) {
    final palette = context.tcPalette;
    final analysis = result['analysis'] is Map
        ? Map<String, dynamic>.from(result['analysis'] as Map)
        : const <String, dynamic>{};
    if (analysis.isEmpty) return const SizedBox.shrink();
    Widget listLine(String title, Object? value) {
      final values = value is List
          ? value.map((e) => e.toString()).where((e) => e.isNotEmpty).toList()
          : const <String>[];
      if (values.isEmpty) return const SizedBox.shrink();
      return Padding(
        padding: const EdgeInsets.only(top: 6),
        child: Text('$title: ${values.join(', ')}',
            style: TextStyle(
                color: palette.muted, fontSize: tcRightPanelSmallFontSize)),
      );
    }

    final speakerRoles = analysis['speaker_roles'] is Map
        ? (analysis['speaker_roles'] as Map)
            .entries
            .map((entry) => '${entry.key}: ${entry.value}')
            .join(', ')
        : '';
    return _TranscriberSectionCard(
      title: 'Conversation analysis',
      children: [
        Text('Domain: ${analysis['domain'] ?? _domainController.text}',
            style: TextStyle(color: palette.text, fontWeight: tcAppFontWeight)),
        if (speakerRoles.isNotEmpty) ...[
          const SizedBox(height: 6),
          Text('Roles: $speakerRoles',
              style: TextStyle(
                  color: palette.muted, fontSize: tcRightPanelSmallFontSize)),
        ],
        listLine('Topics', analysis['topics']),
        listLine('Action items', analysis['action_items']),
        listLine('Quality notes', analysis['quality_notes']),
      ],
    );
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final audioName =
        _selectedAudioName(_audio, 'No sales conversation selected');
    final staffAudioName =
        _selectedAudioName(_staffAudio, 'No seller reference sample selected');
    final result = _result;
    final warnings =
        (result?['warnings'] as List?)?.map((e) => e.toString()).toList() ??
            const <String>[];
    final health = _health;
    return ListView(
      key: const ValueKey('vietnamese-transcriber-panel'),
      padding: const EdgeInsets.all(12),
      children: [
        _TranscriberSectionCard(
          title: 'Deployed service connection',
          children: [
            TextField(
              controller: _apiController,
              style: TextStyle(
                  color: palette.text, fontSize: tcRightPanelBaseFontSize),
              decoration: const InputDecoration(
                labelText: 'Transcriber API base URL',
                helperText:
                    'Use /api/transcriber through TasteCode Codes, or direct LAN URL such as http://192.168.100.103:8767.',
              ),
            ),
            const SizedBox(height: 8),
            TextField(
              controller: _tokenController,
              obscureText: true,
              enabled: !_usesRuntimeProxy,
              style: TextStyle(
                  color: palette.text, fontSize: tcRightPanelBaseFontSize),
              decoration: InputDecoration(
                labelText: _usesRuntimeProxy
                    ? 'Bearer token handled by runtime proxy'
                    : 'Bearer token for direct deployed service',
                helperText: _usesRuntimeProxy
                    ? 'The Go web proxy injects TASTECODE_VIETNAMESE_TRANSCRIBER_API_KEY; no browser secret needed.'
                    : 'Required when calling the deployed service directly and TRANSCRIBE_API_KEY is enabled.',
              ),
            ),
            const SizedBox(height: 10),
            Wrap(
                spacing: 8,
                runSpacing: 8,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  OutlinedButton.icon(
                    onPressed: _checking || _busy
                        ? null
                        : () => _refreshHealth(loadStaff: true),
                    icon: _checking
                        ? const SizedBox(
                            width: 12,
                            height: 12,
                            child: CircularProgressIndicator(strokeWidth: 2))
                        : const Icon(Icons.favorite_border),
                    label: const Text('Health'),
                  ),
                  OutlinedButton.icon(
                    onPressed: _modelsBusy ? null : _loadModels,
                    icon: _modelsBusy
                        ? const SizedBox(
                            width: 12,
                            height: 12,
                            child: CircularProgressIndicator(strokeWidth: 2))
                        : const Icon(Icons.model_training_outlined),
                    label: const Text('Models'),
                  ),
                  OutlinedButton.icon(
                    onPressed: _configBusy ? null : _loadConfig,
                    icon: _configBusy
                        ? const SizedBox(
                            width: 12,
                            height: 12,
                            child: CircularProgressIndicator(strokeWidth: 2))
                        : const Icon(Icons.tune),
                    label: const Text('Config'),
                  ),
                ]),
            const SizedBox(height: 10),
            Text(_status,
                style: TextStyle(
                    color: palette.muted, fontSize: tcRightPanelSmallFontSize)),
            if (health != null) ...[
              const SizedBox(height: 10),
              Wrap(spacing: 8, runSpacing: 8, children: [
                _miniMetric('Loaded', health['loaded'] == true ? 'yes' : 'no'),
                _miniMetric('Device', '${health['device'] ?? '—'}'),
                _miniMetric('Speakers', '${health['target_speakers'] ?? '—'}'),
                _miniMetric('Enrolled', '${health['enrolled_speakers'] ?? 0}'),
              ]),
            ],
            if (_models != null) ...[
              const SizedBox(height: 10),
              SelectableText(
                'Models: ${((_models?['data'] as List?) ?? const []).map((m) => m is Map ? m['id'] : m).join(' · ')}',
                style: TextStyle(
                    color: palette.muted, fontSize: tcRightPanelSmallFontSize),
              ),
            ],
            if (_config != null) ...[
              const SizedBox(height: 10),
              SelectableText(
                'Config: max upload ${_config?['max_upload_mb'] ?? '—'} MB · domain ${_config?['default_domain'] ?? '—'} · embedding ${_config?['embedding_model_loaded'] == true ? 'ready' : 'not loaded'}',
                style: TextStyle(
                    color: palette.muted, fontSize: tcRightPanelSmallFontSize),
              ),
            ],
          ],
        ),
        const SizedBox(height: 10),
        _TranscriberSectionCard(
          title: 'Seller voiceprint enrollment',
          children: [
            Text(
              "Enroll consented employee seller reference audio. The deployed service stores pyannote embeddings and uses them to identify sellers inside sales-call transcripts.",
              style: TextStyle(
                  color: palette.muted, fontSize: tcRightPanelSmallFontSize),
            ),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                  child: Text(staffAudioName,
                      style: TextStyle(
                          color: palette.text, fontWeight: tcAppFontWeight))),
              const SizedBox(width: 8),
              OutlinedButton.icon(
                onPressed: _staffBusy ? null : _pickStaffAudio,
                icon: const Icon(Icons.audio_file_outlined),
                label: const Text('Sample'),
              ),
            ]),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                child: TextField(
                  controller: _staffIdController,
                  style: TextStyle(
                      color: palette.text, fontSize: tcRightPanelBaseFontSize),
                  decoration: const InputDecoration(
                      labelText: 'Seller ID', hintText: 'hanh'),
                ),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: TextField(
                  controller: _staffNameController,
                  style: TextStyle(
                      color: palette.text, fontSize: tcRightPanelBaseFontSize),
                  decoration: const InputDecoration(
                      labelText: 'Display name', hintText: 'Hạnh'),
                ),
              ),
            ]),
            const SizedBox(height: 8),
            TextField(
              controller: _staffRoleController,
              style: TextStyle(
                  color: palette.text, fontSize: tcRightPanelBaseFontSize),
              decoration: const InputDecoration(labelText: 'Role'),
            ),
            const SizedBox(height: 10),
            Wrap(
                spacing: 8,
                runSpacing: 8,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  OutlinedButton.icon(
                    onPressed: _staffBusy ? null : _refreshStaffSpeakers,
                    icon: const Icon(Icons.refresh),
                    label: const Text('Refresh'),
                  ),
                  FilledButton.icon(
                    onPressed: _staffBusy || _staffAudioBytes == null
                        ? null
                        : _extractStaffEmbedding,
                    icon: _staffBusy
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2))
                        : const Icon(Icons.fingerprint),
                    label: const Text('Enroll voiceprint'),
                  ),
                ]),
            const SizedBox(height: 8),
            Text(_staffStatus,
                style: TextStyle(
                    color: palette.muted, fontSize: tcRightPanelSmallFontSize)),
            if (_staffSpeakers.isNotEmpty) ...[
              const SizedBox(height: 10),
              for (final speaker in _staffSpeakers)
                Container(
                  margin: const EdgeInsets.only(bottom: 6),
                  padding: const EdgeInsets.all(8),
                  decoration: BoxDecoration(
                    color: palette.surface,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: palette.line),
                  ),
                  child: Row(children: [
                    Expanded(
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              '${speaker['display_name'] ?? speaker['staff_id'] ?? 'seller'} · ${speaker['staff_id'] ?? 'id'}',
                              style: TextStyle(
                                  color: palette.text,
                                  fontWeight: tcAppFontWeight),
                            ),
                            Text(
                              '${speaker['role'] ?? 'staff'} · ${speaker['sample_count'] ?? 0} sample(s) · ${speaker['embedding_count'] ?? 0} embedding(s)',
                              style: TextStyle(
                                  color: palette.muted,
                                  fontSize: tcRightPanelSmallFontSize),
                            ),
                          ]),
                    ),
                    IconButton(
                      tooltip: 'Delete seller voiceprint',
                      onPressed: _staffBusy || speaker['staff_id'] == null
                          ? null
                          : () => _deleteStaffSpeaker(
                              speaker['staff_id'].toString()),
                      icon: const Icon(Icons.delete_outline),
                    ),
                  ]),
                ),
            ],
          ],
        ),
        const SizedBox(height: 10),
        _TranscriberSectionCard(
          title: 'Sales conversation transcription',
          children: [
            Row(children: [
              Expanded(
                  child: Text(audioName,
                      style: TextStyle(
                          color: palette.text, fontWeight: tcAppFontWeight))),
              const SizedBox(width: 8),
              OutlinedButton.icon(
                onPressed: _busy ? null : _pickAudio,
                icon: const Icon(Icons.audio_file_outlined),
                label: const Text('Conversation'),
              ),
            ]),
            const SizedBox(height: 10),
            Row(children: [
              Expanded(
                child: TextField(
                  controller: _domainController,
                  style: TextStyle(
                      color: palette.text, fontSize: tcRightPanelBaseFontSize),
                  decoration: const InputDecoration(
                      labelText: 'Domain', hintText: 'skincare_sales'),
                ),
              ),
              const SizedBox(width: 8),
              DropdownButton<String>(
                value: _accuracyProfile,
                dropdownColor: palette.surface,
                items: const [
                  DropdownMenuItem(value: 'fast', child: Text('fast')),
                  DropdownMenuItem(value: 'balanced', child: Text('balanced')),
                  DropdownMenuItem(value: 'high', child: Text('high')),
                  DropdownMenuItem(value: 'max', child: Text('max')),
                ],
                onChanged: _busy
                    ? null
                    : (value) =>
                        setState(() => _accuracyProfile = value ?? 'high'),
              ),
            ]),
            const SizedBox(height: 10),
            Row(children: [
              Text('Target speakers',
                  style: TextStyle(
                      color: palette.muted,
                      fontSize: tcRightPanelSmallFontSize)),
              const SizedBox(width: 10),
              DropdownButton<int>(
                value: _targetSpeakers,
                dropdownColor: palette.surface,
                items: [
                  for (var i = 1; i <= 8; i++)
                    DropdownMenuItem(value: i, child: Text('$i'))
                ],
                onChanged: _busy
                    ? null
                    : (value) => setState(() => _targetSpeakers = value ?? 2),
              ),
              const Spacer(),
              FilledButton.icon(
                onPressed: _busy || _audioBytes == null ? null : _transcribe,
                icon: _busy
                    ? const SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(strokeWidth: 2))
                    : const Icon(Icons.play_arrow),
                label: const Text('Transcribe'),
              ),
            ]),
            const SizedBox(height: 8),
            Wrap(spacing: 8, runSpacing: 8, children: [
              OutlinedButton(
                  onPressed: _busy || _audioBytes == null ? null : _loadText,
                  child: const Text('Text')),
              OutlinedButton(
                  onPressed: _busy || _audioBytes == null ? null : _loadSrt,
                  child: const Text('SRT')),
              if (result != null)
                OutlinedButton(
                    onPressed: () => setState(() => _activeView = 'json'),
                    child: const Text('JSON')),
            ]),
          ],
        ),
        if (_error.isNotEmpty) ...[
          const SizedBox(height: 10),
          Text(_error, style: const TextStyle(color: tcRed)),
        ],
        if (result != null) ...[
          const SizedBox(height: 10),
          _TranscriberSummaryCard(result: result),
          if (warnings.isNotEmpty) ...[
            const SizedBox(height: 8),
            for (final warning in warnings)
              Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: Text('⚠ $warning',
                    style: const TextStyle(
                        color: tcYellow, fontSize: tcRightPanelSmallFontSize)),
              ),
          ],
          ..._speakerIdentityWidgets(result),
          const SizedBox(height: 10),
          _analysisCard(result),
          const SizedBox(height: 10),
          _TranscriberSectionCard(
            title: 'Transcript output',
            children: [
              Wrap(spacing: 8, runSpacing: 8, children: [
                ChoiceChip(
                    label: const Text('Segments'),
                    selected: _activeView == 'segments',
                    onSelected: (_) =>
                        setState(() => _activeView = 'segments')),
                ChoiceChip(
                    label: const Text('Text'),
                    selected: _activeView == 'text',
                    onSelected: (_) => setState(() => _activeView = 'text')),
                ChoiceChip(
                    label: const Text('SRT'),
                    selected: _activeView == 'srt',
                    onSelected: (_) => setState(() => _activeView = 'srt')),
                ChoiceChip(
                    label: const Text('JSON'),
                    selected: _activeView == 'json',
                    onSelected: (_) => setState(() => _activeView = 'json')),
              ]),
              const SizedBox(height: 10),
              _resultView(result),
            ],
          ),
        ] else if (_plainText.isNotEmpty || _srtText.isNotEmpty) ...[
          const SizedBox(height: 10),
          _TranscriberSectionCard(
            title: 'Transcript output',
            children: [
              Wrap(spacing: 8, runSpacing: 8, children: [
                ChoiceChip(
                    label: const Text('Text'),
                    selected: _activeView == 'text',
                    onSelected: (_) => setState(() => _activeView = 'text')),
                ChoiceChip(
                    label: const Text('SRT'),
                    selected: _activeView == 'srt',
                    onSelected: (_) => setState(() => _activeView = 'srt')),
              ]),
              const SizedBox(height: 10),
              _resultView(result),
            ],
          ),
        ],
      ],
    );
  }
}

class _TranscriberSegmentBadge extends StatelessWidget {
  const _TranscriberSegmentBadge({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: .45)),
      ),
      child: Text(
        label,
        style: TextStyle(color: color, fontSize: tcRightPanelSmallFontSize),
      ),
    );
  }
}

class _TranscriberSummaryCard extends StatelessWidget {
  const _TranscriberSummaryCard({required this.result});

  final Map<String, dynamic> result;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    Widget metric(String label, String value) => Expanded(
          child: Container(
            padding: const EdgeInsets.all(8),
            decoration: BoxDecoration(
                color: palette.surface,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(color: palette.line)),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(label,
                  style: TextStyle(
                      color: palette.muted,
                      fontSize: tcRightPanelSmallFontSize)),
              const SizedBox(height: 3),
              Text(value,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                      color: palette.text, fontWeight: tcAppFontWeight)),
            ]),
          ),
        );
    return Row(children: [
      metric('Speakers', '${result['speaker_count'] ?? '—'}'),
      const SizedBox(width: 8),
      metric('Duration', '${result['duration'] ?? '—'}s'),
      const SizedBox(width: 8),
      metric('Processing', '${result['processing_seconds'] ?? '—'}s'),
    ]);
  }
}
