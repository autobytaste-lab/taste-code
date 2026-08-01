// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class RuntimeWorkspaceEntry {
  RuntimeWorkspaceEntry({required this.name, required this.path});

  factory RuntimeWorkspaceEntry.fromJson(Map<String, dynamic> json) {
    final path = normalizeWorkspacePath(_string(json['path']));
    final name = _string(json['name'], fallback: projectNameFromPath(path));
    return RuntimeWorkspaceEntry(name: name, path: path);
  }

  final String name;
  final String path;

  Map<String, dynamic> toJson() => {'name': name, 'path': path};
}

class RuntimeWorkspaceList {
  RuntimeWorkspaceList({required this.workspaces, this.workspace});

  factory RuntimeWorkspaceList.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkspaceList(
      workspace: json['workspace'] == null
          ? null
          : RuntimeWorkspaceEntry.fromJson(_jsonMap(json['workspace'])),
      workspaces: _list(json['workspaces'])
          .map((item) => RuntimeWorkspaceEntry.fromJson(_jsonMap(item)))
          .where((workspace) => workspace.path.trim().isNotEmpty)
          .toList(),
    );
  }

  final RuntimeWorkspaceEntry? workspace;
  final List<RuntimeWorkspaceEntry> workspaces;
}

class RuntimeAuthProvider {
  RuntimeAuthProvider({
    required this.id,
    required this.label,
    required this.type,
    required this.enabled,
    this.loginUrl = '',
    this.required = false,
    this.nativeProviders = const [],
  });

  factory RuntimeAuthProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthProvider(
      id: _string(json['id']),
      label: _string(json['label'], fallback: _string(json['id'])),
      type: _string(json['type']),
      enabled: _bool(json['enabled']),
      loginUrl: _string(json['loginUrl'] ?? json['login_url']),
      required: _bool(json['required']),
      nativeProviders:
          _stringList(json['nativeProviders'] ?? json['native_providers'])
              .map((value) => value.trim())
              .where((value) => value.isNotEmpty)
              .toList(growable: false),
    );
  }

  final String id;
  final String label;
  final String type;
  final bool enabled;
  final String loginUrl;
  final bool required;
  final List<String> nativeProviders;
}

class RuntimeAuthUser {
  RuntimeAuthUser({
    required this.id,
    required this.primaryEmail,
    required this.displayName,
    this.avatarUrl = '',
  });

  factory RuntimeAuthUser.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthUser(
      id: _string(json['id']),
      primaryEmail: _string(json['primary_email'] ?? json['primaryEmail']),
      displayName: _string(json['display_name'] ?? json['displayName']),
      avatarUrl: _string(json['avatar_url'] ?? json['avatarUrl']),
    );
  }

  final String id;
  final String primaryEmail;
  final String displayName;
  final String avatarUrl;
}

class RuntimeAuthIdentity {
  RuntimeAuthIdentity({
    required this.id,
    required this.userId,
    required this.provider,
    required this.providerSubject,
    this.email = '',
    this.emailVerified = false,
    this.displayName = '',
    this.avatarUrl = '',
    this.tailnetUser = '',
    this.tailnetDevice = '',
    this.tailnetNodeId = '',
    this.groups = const [],
  });

  factory RuntimeAuthIdentity.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthIdentity(
      id: _string(json['id']),
      userId: _string(json['user_id'] ?? json['userId']),
      provider: _string(json['provider']),
      providerSubject:
          _string(json['provider_subject'] ?? json['providerSubject']),
      email: _string(json['email']),
      emailVerified: _bool(json['email_verified'] ?? json['emailVerified']),
      displayName: _string(json['display_name'] ?? json['displayName']),
      avatarUrl: _string(json['avatar_url'] ?? json['avatarUrl']),
      tailnetUser: _string(json['tailnet_user'] ?? json['tailnetUser']),
      tailnetDevice: _string(json['tailnet_device'] ?? json['tailnetDevice']),
      tailnetNodeId: _string(json['tailnet_node_id'] ?? json['tailnetNodeId']),
      groups: _stringList(json['groups']),
    );
  }

  final String id;
  final String userId;
  final String provider;
  final String providerSubject;
  final String email;
  final bool emailVerified;
  final String displayName;
  final String avatarUrl;
  final String tailnetUser;
  final String tailnetDevice;
  final String tailnetNodeId;
  final List<String> groups;
}

class RuntimeAuthSessionInfo {
  RuntimeAuthSessionInfo({
    required this.id,
    required this.userId,
    required this.identityId,
    required this.provider,
    required this.expiresAt,
  });

  factory RuntimeAuthSessionInfo.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthSessionInfo(
      id: _string(json['id']),
      userId: _string(json['user_id'] ?? json['userId']),
      identityId: _string(json['identity_id'] ?? json['identityId']),
      provider: _string(json['provider']),
      expiresAt:
          DateTime.tryParse(_string(json['expires_at'] ?? json['expiresAt'])) ??
              DateTime.fromMillisecondsSinceEpoch(0),
    );
  }

  final String id;
  final String userId;
  final String identityId;
  final String provider;
  final DateTime expiresAt;
}

class RuntimeAuthState {
  RuntimeAuthState({
    required this.authenticated,
    this.session,
    this.user,
    this.identity,
  });

  factory RuntimeAuthState.fromJson(Map<String, dynamic> json) {
    final sessionJson = _jsonMap(json['session']);
    final userJson = _jsonMap(json['user']);
    final identityJson = _jsonMap(json['identity']);
    return RuntimeAuthState(
      authenticated: _bool(json['authenticated']),
      session: sessionJson.isEmpty
          ? null
          : RuntimeAuthSessionInfo.fromJson(sessionJson),
      user: userJson.isEmpty ? null : RuntimeAuthUser.fromJson(userJson),
      identity: identityJson.isEmpty
          ? null
          : RuntimeAuthIdentity.fromJson(identityJson),
    );
  }

  final bool authenticated;
  final RuntimeAuthSessionInfo? session;
  final RuntimeAuthUser? user;
  final RuntimeAuthIdentity? identity;
}

class RuntimeAuthLoginResult extends RuntimeAuthState {
  RuntimeAuthLoginResult({
    required this.token,
    required RuntimeAuthSessionInfo session,
    required RuntimeAuthUser user,
    required RuntimeAuthIdentity identity,
  }) : super(
          authenticated: true,
          session: session,
          user: user,
          identity: identity,
        );

  factory RuntimeAuthLoginResult.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthLoginResult(
      token: _string(json['token']),
      session: RuntimeAuthSessionInfo.fromJson(_jsonMap(json['session'])),
      user: RuntimeAuthUser.fromJson(_jsonMap(json['user'])),
      identity: RuntimeAuthIdentity.fromJson(_jsonMap(json['identity'])),
    );
  }

  final String token;
}

class RuntimeAuthExchangeResult {
  RuntimeAuthExchangeResult({
    required this.token,
    required this.session,
    required this.user,
    required this.identity,
  });

  factory RuntimeAuthExchangeResult.fromJson(Map<String, dynamic> json) {
    return RuntimeAuthExchangeResult(
      token: _string(json['token']),
      session: RuntimeAuthSessionInfo.fromJson(_jsonMap(json['session'])),
      user: RuntimeAuthUser.fromJson(_jsonMap(json['user'])),
      identity: RuntimeAuthIdentity.fromJson(_jsonMap(json['identity'])),
    );
  }

  final String token;
  final RuntimeAuthSessionInfo session;
  final RuntimeAuthUser user;
  final RuntimeAuthIdentity identity;
}

class RuntimeAdminLoginResult {
  RuntimeAdminLoginResult({
    required this.token,
    required this.expiresAt,
    required this.displayName,
  });

  factory RuntimeAdminLoginResult.fromJson(Map<String, dynamic> json) {
    return RuntimeAdminLoginResult(
      token: _string(json['token']),
      expiresAt: _string(json['expiresAt'] ?? json['expires_at']),
      displayName: _string(json['displayName'] ?? json['display_name']),
    );
  }

  final String token;
  final String expiresAt;
  final String displayName;
}

class VoiceTranscription {
  const VoiceTranscription({
    required this.text,
    this.language = '',
    this.model = '',
  });

  factory VoiceTranscription.fromJson(Map<String, dynamic> json) {
    return VoiceTranscription(
      text: _string(json['text']).trim(),
      language: _string(json['language']).trim(),
      model: _string(json['model']).trim(),
    );
  }

  final String text;
  final String language;
  final String model;
}

class RuntimeSpeechAudio {
  const RuntimeSpeechAudio({
    required this.bytes,
    required this.contentType,
  });

  final Uint8List bytes;
  final String contentType;
}

class RuntimeUpload {
  const RuntimeUpload({
    required this.path,
    required this.name,
    this.contentType = '',
    this.size = 0,
  });

  factory RuntimeUpload.fromJson(Map<String, dynamic> json) {
    return RuntimeUpload(
      path: _string(json['path']).trim(),
      name: _string(json['name']).trim(),
      contentType: _string(json['contentType'] ?? json['content_type']).trim(),
      size: _int(json['size']),
    );
  }

  final String path;
  final String name;
  final String contentType;
  final int size;
}

class VoiceUpload extends RuntimeUpload {
  const VoiceUpload({
    required super.path,
    required super.name,
    super.contentType = '',
    super.size = 0,
  });

  factory VoiceUpload.fromJson(Map<String, dynamic> json) {
    final upload = RuntimeUpload.fromJson(json);
    return VoiceUpload(
      path: upload.path,
      name: upload.name,
      contentType: upload.contentType,
      size: upload.size,
    );
  }
}

class TikTokMcpOAuthCallbackResult {
  const TikTokMcpOAuthCallbackResult({
    required this.received,
    required this.code,
    required this.state,
    required this.error,
    required this.message,
  });

  factory TikTokMcpOAuthCallbackResult.fromJson(Map<String, Object?> json) {
    return TikTokMcpOAuthCallbackResult(
      received: json['received'] == true,
      code: _string(json['code']).trim(),
      state: _string(json['state']).trim(),
      error: _string(json['error']).trim(),
      message: _string(json['message']).trim(),
    );
  }

  final bool received;
  final String code;
  final String state;
  final String error;
  final String message;
}

class TasteCodeApi implements RuntimeApiClient {
  TasteCodeApi({
    required String baseUrl,
    String? pairingToken,
    String? runtimeAuthToken,
    http.Client? client,
    http.Client Function()? streamClientFactory,
  })  : baseUrl = baseUrl.replaceAll(RegExp(r'/+$'), ''),
        pairingToken = pairingToken?.trim() ?? '',
        runtimeAuthToken = runtimeAuthToken?.trim() ?? '',
        _client = _TasteCodeAuthClient(
          client ?? http.Client(),
          pairingToken: pairingToken?.trim() ?? '',
          runtimeAuthToken: runtimeAuthToken?.trim() ?? '',
        ),
        _streamClientFactory = (() {
          final paired = pairingToken?.trim() ?? '';
          final runtime = runtimeAuthToken?.trim() ?? '';
          final factory = streamClientFactory ?? http.Client.new;
          return () => _TasteCodeAuthClient(
                factory(),
                pairingToken: paired,
                runtimeAuthToken: runtime,
              );
        })();

  final String baseUrl;
  final String pairingToken;
  final String runtimeAuthToken;
  final http.Client _client;
  final http.Client Function() _streamClientFactory;
  String? _gitFallbackTerminalId;
  String _gitFallbackTerminalCWD = '';

  Map<String, dynamic>? get webSocketHeaders {
    final token = runtimeAuthToken.trim().isNotEmpty
        ? runtimeAuthToken.trim()
        : pairingToken.trim();
    if (token.isEmpty) {
      return null;
    }
    return {'Authorization': 'Bearer $token'};
  }

  @override
  Future<RuntimeOnboardingStatus> fetchOnboardingStatus() async {
    final response = await _client
        .get(_uri('/api/onboarding/status'))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeOnboardingStatus.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeAuthProvider>> fetchAuthProviders() async {
    final response = await _client
        .get(_uri('/api/auth/providers'))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['providers'])
        .map((item) => RuntimeAuthProvider.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeAuthState> fetchAuthState() async {
    final response =
        await _client.get(_uri('/api/auth/me')).timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthState.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthLoginResult> loginWithTailscale() async {
    final response = await _client
        .post(_uri('/api/auth/tailscale/login'))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthLoginResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthLoginResult> loginForDevelopment({
    String email = '',
    String displayName = '',
    String subject = '',
  }) async {
    final response = await _client
        .post(
          _uri('/api/auth/dev/login'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            if (email.trim().isNotEmpty) 'email': email.trim(),
            if (displayName.trim().isNotEmpty)
              'display_name': displayName.trim(),
            if (subject.trim().isNotEmpty) 'subject': subject.trim(),
          }),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthLoginResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAdminLoginResult> loginWithAdminPassword({
    required String username,
    required String password,
  }) async {
    final response = await _client
        .post(
          _uri('/api/auth/admin/login'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            'username': username.trim(),
            'password': password,
          }),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAdminLoginResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthExchangeResult> exchangeClerkToken(String token) async {
    final response = await _client
        .post(
          _uri('/api/auth/clerk/exchange'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({'token': token.trim()}),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthExchangeResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeAuthExchangeResult> exchangeGoogleToken({
    required String idToken,
    required String accessToken,
  }) async {
    final response = await _client
        .post(
          _uri('/api/auth/google/exchange'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            'id_token': idToken.trim(),
            'access_token': accessToken.trim(),
          }),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAuthExchangeResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<RuntimeSpeechAudio> synthesizeSpeech(
    String text, {
    String voice = '',
    String model = '',
    double speed = 1.0,
    String format = 'wav',
  }) async {
    final response = await _client
        .post(
          _uri('/api/audio-inference/speak'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            'text': text.trim(),
            if (voice.trim().isNotEmpty) 'voice': voice.trim(),
            if (model.trim().isNotEmpty) 'model': model.trim(),
            if (speed > 0) 'speed': speed,
            if (format.trim().isNotEmpty) 'format': format.trim(),
          }),
        )
        .timeout(const Duration(seconds: 60));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSpeechAudio(
      bytes: response.bodyBytes,
      contentType: response.headers['content-type'] ?? 'audio/wav',
    );
  }

  Future<void> logoutRuntimeAuth() async {
    final response = await _client
        .post(_uri('/api/auth/logout'))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  TasteCodeApi withRuntimeAuthToken(String token) {
    return TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairingToken,
      runtimeAuthToken: token.trim(),
      streamClientFactory: _streamClientFactory,
    );
  }

  Future<VLLMMonitorMetrics> fetchVLLMMonitorStatus({
    String host = '',
    int? port,
    String user = '',
    String password = '',
    String identityFile = '',
  }) async {
    final query = <String, String>{};
    void addQuery(String key, String value) {
      final trimmed = value.trim();
      if (trimmed.isNotEmpty) query[key] = trimmed;
    }

    addQuery('host', host);
    if (port != null && port > 0) query['port'] = '$port';
    addQuery('user', user);
    addQuery('password', password);
    addQuery('identityFile', identityFile);

    var uri = _uri('/api/vllm/monitor/status');
    if (query.isNotEmpty) {
      uri = uri.replace(queryParameters: {
        ...uri.queryParameters,
        ...query,
      });
    }
    final response =
        await _client.get(uri).timeout(const Duration(seconds: 15));
    final body = response.body;
    final decoded = _tryDecodeJsonMap(body);
    if (decoded.isNotEmpty) {
      final metrics = VLLMMonitorMetrics.fromJson(decoded);
      if (response.statusCode == 200) {
        return metrics;
      }
      // The monitor endpoint intentionally returns a best-effort metrics
      // snapshot even when SSH/collection fails.  Do not throw away partial
      // host data (host, port, collectedAt, raw output, warnings, error), or
      // the right-panel Monitor tab becomes an empty error state for hosts like
      // 192.168.100.103.  Surface the metrics object and let the panel render
      // the embedded error/warnings alongside any data that was collected.
      if (metrics.host.trim().isNotEmpty ||
          metrics.error.trim().isNotEmpty ||
          metrics.raw.isNotEmpty ||
          metrics.warnings.isNotEmpty) {
        return metrics;
      }
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, body);
    }
    return VLLMMonitorMetrics.fromJson(decoded);
  }

  Map<String, dynamic> _tryDecodeJsonMap(String body) {
    try {
      return _jsonMap(jsonDecode(body));
    } catch (_) {
      return const <String, dynamic>{};
    }
  }

  Future<RuntimeWorkspaceList> fetchWorkspaces() async {
    final response = await _client.get(_uri('/api/workspaces'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeWorkspaceList> addWorkspace({
    required String name,
    required String path,
  }) async {
    final response = await _client.post(
      _uri('/api/workspaces'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'name': name.trim(), 'path': path.trim()}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeWorkspaceList> removeWorkspace({
    required String path,
  }) async {
    final request = http.Request('DELETE', _uri('/api/workspaces'))
      ..headers['Content-Type'] = 'application/json'
      ..body = jsonEncode({'path': path.trim()});
    final streamedResponse = await _client.send(request);
    final response = await http.Response.fromStream(streamedResponse);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkspaceList.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeUpload> uploadAttachmentFile(XFile file) async {
    try {
      return await _uploadRuntimeFile(
        file,
        path: '/api/attachments/upload',
        fallbackName: 'attachment',
        parse: RuntimeUpload.fromJson,
      );
    } on TasteCodeApiException catch (error) {
      if (error.statusCode != 404 || !_isAudioUploadFile(file)) {
        rethrow;
      }
      final upload = await uploadVoiceFile(file);
      return RuntimeUpload(
        path: upload.path,
        name: upload.name,
        contentType: upload.contentType,
        size: upload.size,
      );
    }
  }

  Future<VoiceUpload> uploadVoiceFile(XFile file) {
    return _uploadRuntimeFile(
      file,
      path: '/api/voice/upload',
      fallbackName: 'speech.webm',
      parse: VoiceUpload.fromJson,
    );
  }

  Future<T> _uploadRuntimeFile<T extends RuntimeUpload>(
    XFile file, {
    required String path,
    required String fallbackName,
    required T Function(Map<String, dynamic>) parse,
  }) async {
    final request = http.MultipartRequest('POST', _uri(path));
    request.files.add(await multipartFileFromXFile(
      file,
      fallbackName: fallbackName,
    ));
    final streamed = await _client.send(request).timeout(
          const Duration(minutes: 3),
        );
    final response = await http.Response.fromStream(streamed);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return parse(_jsonMap(jsonDecode(response.body)));
  }

  Future<http.MultipartFile> multipartFileFromXFile(
    XFile file, {
    required String fallbackName,
  }) async {
    final filename = file.name.trim().isEmpty ? fallbackName : file.name.trim();
    final length = await file.length();
    return http.MultipartFile(
      'file',
      http.ByteStream(file.openRead()),
      length,
      filename: filename,
    );
  }

  bool _isAudioUploadFile(XFile file) {
    final mimeType = file.mimeType?.toLowerCase().trim() ?? '';
    if (mimeType.startsWith('audio/')) {
      return true;
    }
    final name = file.name.toLowerCase().trim();
    return name.endsWith('.m4a') ||
        name.endsWith('.mp3') ||
        name.endsWith('.wav') ||
        name.endsWith('.webm') ||
        name.endsWith('.ogg') ||
        name.endsWith('.aac') ||
        name.endsWith('.flac');
  }

  Future<VoiceTranscription> transcribeVoiceFile(
    XFile file, {
    String language = 'auto',
  }) async {
    final request = http.MultipartRequest(
      'POST',
      _uri('/api/voice/transcribe'),
    );
    request.fields['language'] =
        language.trim().isEmpty ? 'auto' : language.trim();
    request.files.add(await multipartFileFromXFile(
      file,
      fallbackName: 'speech.webm',
    ));
    final streamed = await _client.send(request).timeout(
          const Duration(minutes: 3),
        );
    final response = await http.Response.fromStream(streamed);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return VoiceTranscription.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSession> fetchSession() async {
    final response =
        await _client.get(_uri('/api/session')).timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSession.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimePairing> fetchPairing() async {
    final response =
        await _client.get(_uri('/api/pairing')).timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimePairing.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimePairing> verifyPairing(String code) async {
    final response = await _client
        .post(
          _uri('/api/pairing/verify'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode({'code': code.trim()}),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimePairing.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<MobilePushStatus> fetchMobilePushStatus() async {
    final response = await _client
        .get(_uri('/api/mobile/push/status'))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return MobilePushStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<MobilePushStatus> registerMobilePushDevice(
    MobilePushRegistration registration,
  ) async {
    final response = await _client
        .post(
          _uri('/api/mobile/push/register'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode(registration.toJson()),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return MobilePushStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<List<RuntimeProviderChoice>> fetchProviders() async {
    final response = await _client.get(_uri('/api/providers'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['providers'])
        .map((item) => RuntimeProviderChoice.fromJson(_jsonMap(item)))
        .toList();
  }

  @override
  Future<List<String>> fetchProviderModels() async {
    final response = await _client.get(_uri('/api/providers/models'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final error = _string(body['error']);
    if (error.trim().isNotEmpty) {
      throw TasteCodeApiException(response.statusCode, error);
    }
    return _providerModelStringsFromJson(body['models']).toList();
  }

  @override
  Future<List<String>> fetchProviderModelsForConfig(
    RuntimeProviderModelFetchRequest request,
  ) async {
    final response = await _client
        .post(
          _uri('/api/providers/models'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode(request.toJson()),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final error = _string(body['error']);
    if (error.trim().isNotEmpty) {
      throw TasteCodeApiException(response.statusCode, error);
    }
    return _providerModelStringsFromJson(body['models']).toList();
  }

  @override
  Future<RuntimeProviderState> switchProvider(
    String id, {
    String? model,
    String? baseUrl,
  }) async {
    final body = <String, String>{'id': id.trim()};
    final trimmedModel = model?.trim() ?? '';
    if (trimmedModel.isNotEmpty) {
      body['model'] = trimmedModel;
    }
    final trimmedBaseUrl = baseUrl?.trim() ?? '';
    if (trimmedBaseUrl.isNotEmpty) {
      body['baseUrl'] = trimmedBaseUrl;
    }
    final response = await _client.post(
      _uri('/api/providers/switch'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeProviderState.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeProviderAuthResult> reauthorizeOpenAIGPTOAuth() async {
    final response = await _client.post(
      _uri('/api/providers/openai-gpt/oauth/login'),
      headers: {'Content-Type': 'application/json'},
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeProviderAuthResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<FileEntry> fetchFiles({int depth = 3, String? cwd}) async {
    final response = await _client
        .get(_uri(_withWorkspaceQuery('/api/files?depth=$depth', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return FileEntry.fromJson(_jsonMap(body['root']));
  }

  Future<String> fetchFileContent(String path, {String? cwd}) async {
    final response = await _client.get(_uri(_withQuery('/api/file', {
      'path': path,
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _string(body['content']);
  }

  Future<Uint8List> fetchWorkspaceFileBytes(String path, {String? cwd}) async {
    final response = await _client.get(_uri(_withQuery('/api/file/bytes', {
      'path': path,
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return response.bodyBytes;
  }

  Future<void> saveWorkspaceFileBytes(
    String path,
    Uint8List bytes, {
    String? cwd,
  }) async {
    final response = await _client.put(
      _uri('/api/file/bytes'),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({
        'path': path,
        'contentBase64': base64Encode(bytes),
        if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Future<String> openWorkspaceFile(
    String path, {
    String app = 'default',
    String? cwd,
  }) async {
    final response = await _client
        .post(
          _uri('/api/file/open'),
          headers: const {'Content-Type': 'application/json'},
          body: jsonEncode({
            'path': path,
            'app': app,
            if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
          }),
        )
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final message = _string(body['message']);
    return message.isEmpty ? 'Opened file' : message;
  }

  @override
  Future<ProjectChatHistoryItem> createProjectChat({
    String? cwd,
    String title = 'New chat',
    ChatModelRoute modelRoute = ChatModelRoute.empty,
  }) async {
    final body = <String, dynamic>{
      'action': 'create',
      'title': title.trim().isEmpty ? 'New chat' : title.trim(),
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
      if (modelRoute.isNotEmpty) 'modelRoute': modelRoute.toJson(),
    };
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/chat-history', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201 && response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectChatHistoryItem.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory(
      {String? cwd}) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/chat-history', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return dedupeProjectChatHistory(
      _list(body['history'])
          .map((item) => ProjectChatHistoryItem.fromJson(_jsonMap(item))),
    );
  }

  @override
  Future<ProjectChatConversation> fetchProjectChatConversation(
    String chatId, {
    String? cwd,
    bool full = false,
  }) async {
    debugPrint(
        '[TasteCode API] fetchProjectChatConversation called: chatId=$chatId, cwd=$cwd, full=$full');
    final trimmedChatId = chatId.trim();
    if (trimmedChatId.isEmpty) {
      debugPrint(
          '[TasteCode API] fetchProjectChatConversation validation failed: empty chatId');
      throw TasteCodeApiException(400, 'chat id is required');
    }
    var path = '/api/chat-history/${Uri.encodeComponent(trimmedChatId)}';
    if (full) {
      path = '$path?full=true';
      debugPrint(
          '[TasteCode API] fetchProjectChatConversation full mode enabled');
    }
    final requestPath = _withWorkspaceQuery(path, cwd);
    debugPrint(
        '[TasteCode API] fetchProjectChatConversation request path: $requestPath');
    final response = await _client.get(_uri(requestPath));
    debugPrint(
        '[TasteCode API] fetchProjectChatConversation response status: ${response.statusCode}, body length: ${response.body.length}');
    if (response.statusCode != 200) {
      debugPrint(
          '[TasteCode API] fetchProjectChatConversation error response: ${response.body}');
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    debugPrint(
        '[TasteCode API] fetchProjectChatConversation parsing response body...');
    final result =
        ProjectChatConversation.fromJson(_jsonMap(jsonDecode(response.body)));
    debugPrint(
        '[TasteCode API] fetchProjectChatConversation success: chatId=${result.chatId}, messageCount=${result.messages.length}');
    return result;
  }

  @override
  Future<ChatDisplayState> fetchChatDisplayState(
    String chatId, {
    String? cwd,
  }) async {
    debugPrint(
        '[TasteCode API] fetchChatDisplayState called: chatId=$chatId, cwd=$cwd');
    final trimmedChatId = chatId.trim();
    if (trimmedChatId.isEmpty) {
      debugPrint(
          '[TasteCode API] fetchChatDisplayState validation failed: empty chatId');
      throw TasteCodeApiException(400, 'chat id is required');
    }
    final requestPath = _withWorkspaceQuery(
      '/api/chat-state/${Uri.encodeComponent(trimmedChatId)}',
      cwd,
    );
    debugPrint(
        '[TasteCode API] fetchChatDisplayState request path: $requestPath');
    final response = await _client.get(_uri(requestPath));
    debugPrint(
        '[TasteCode API] fetchChatDisplayState response status: ${response.statusCode}, body length: ${response.body.length}');
    if (response.statusCode != 200) {
      debugPrint(
          '[TasteCode API] fetchChatDisplayState error response: ${response.body}');
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    debugPrint(
        '[TasteCode API] fetchChatDisplayState parsing response body...');
    final result =
        ChatDisplayState.fromJson(_jsonMap(jsonDecode(response.body)));
    debugPrint(
        '[TasteCode API] fetchChatDisplayState success: chatId=${result.chatId}, metrics=${result.metrics}');
    return result;
  }

  @override
  Future<PagedActivityPage> fetchOlderChatActivity(
    String chatId, {
    required String cursor,
    String? cwd,
  }) async {
    final trimmedChatId = chatId.trim();
    final trimmedCursor = cursor.trim();
    if (trimmedChatId.isEmpty) {
      throw TasteCodeApiException(400, 'chat id is required');
    }
    if (trimmedCursor.isEmpty) {
      throw TasteCodeApiException(400, 'activity cursor is required');
    }
    var requestPath =
        '/api/chat-state/${Uri.encodeComponent(trimmedChatId)}/activity'
        '?cursor=${Uri.encodeQueryComponent(trimmedCursor)}';
    if (cwd?.trim().isNotEmpty ?? false) {
      requestPath = '$requestPath&cwd=${Uri.encodeQueryComponent(cwd!.trim())}';
    }
    final response =
        await _client.get(_uri(requestPath)).timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      final body = _jsonMap(jsonDecode(response.body));
      final error = _string(body['error']).trim();
      throw TasteCodeApiException(
        response.statusCode,
        error.isEmpty ? response.body : error,
      );
    }
    return PagedActivityPage.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<ChatHistoryMutationResult> archiveProjectChatHistory(
    String chatId, {
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery(
          '/api/chat-history/${Uri.encodeComponent(chatId)}', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'action': 'archive'}),
    );
    if ((response.statusCode == 400 || response.statusCode == 405) &&
        (cwd?.trim().isNotEmpty ?? false)) {
      final archived = await archiveLocalProjectChatHistoryFiles(
        workspacePath: cwd!,
        chatId: chatId,
      );
      return ChatHistoryMutationResult(archived: archived);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ChatHistoryMutationResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<ChatHistoryMutationResult> archiveAllProjectChatHistory({
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/chat-history', cwd)),
      headers: const {'Content-Type': 'application/json'},
      body: jsonEncode({'action': 'archive'}),
    );
    if ((response.statusCode == 400 || response.statusCode == 405) &&
        (cwd?.trim().isNotEmpty ?? false)) {
      final archived =
          await archiveLocalProjectChatHistoryFiles(workspacePath: cwd!);
      return ChatHistoryMutationResult(archived: archived);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ChatHistoryMutationResult.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<List<TodoListItem>> fetchTodos({String? chatId, String? cwd}) async {
    final params = <String, String>{};
    if (chatId != null && chatId.trim().isNotEmpty) {
      params['chatId'] = chatId.trim();
    }
    if (cwd != null && cwd.trim().isNotEmpty) {
      params['workspaceRoot'] = cwd.trim();
    }
    final response = await _client.get(_uri(_withQuery('/api/todos', params)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['todos'])
        .map((item) => TodoListItem.fromJson(_jsonMap(item)))
        .where((todo) => todo.content.trim().isNotEmpty)
        .toList();
  }

  Future<List<PluginSummaryItem>> fetchPlugins() async {
    final response = await _client.get(_uri('/api/plugins'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['plugins'])
        .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<SkillCatalogEntry>> fetchSkills({String? cwd}) async {
    final response = await _client.get(
      _uri(_withWorkspaceQuery('/api/skills', cwd)),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['skills'])
        .map((item) => SkillCatalogEntry.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<SkillDetail> fetchSkill(String id, {String? cwd}) async {
    final response = await _client.get(
      _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillDetail.fromJson(_jsonMap(body['skill']));
  }

  Future<SkillCatalogEntry> createSkill({
    required String name,
    required String markdown,
    String description = '',
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/skills', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'name': name,
        'description': description,
        'markdown': markdown,
      }),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillCatalogEntry.fromJson(_jsonMap(body['skill']));
  }

  Future<SkillDetail> updateSkill({
    required String id,
    required String markdown,
    String? cwd,
  }) async {
    final response = await _client.put(
      _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'markdown': markdown}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillDetail.fromJson(_jsonMap(body['skill']));
  }

  Future<void> deleteSkill(String id, {String? cwd}) async {
    final response = await _client.delete(
      _uri(_withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}', cwd)),
    );
    if (response.statusCode != 204) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Future<SkillCatalogEntry> copySkill({
    required String id,
    String name = '',
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(
        _withWorkspaceQuery('/api/skills/${Uri.encodeComponent(id)}/copy', cwd),
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'name': name}),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillCatalogEntry.fromJson(_jsonMap(body['skill']));
  }

  Future<SkillDoctorResult> fetchSkillDoctor({String? cwd}) async {
    final response = await _client.get(
      _uri(_withWorkspaceQuery('/api/skills/doctor', cwd)),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillDoctorResult.fromJson(_jsonMap(body['doctor']));
  }

  Future<SkillMarketplaceCatalog> fetchSkillMarketplaceCatalog({
    required String repository,
    String ref = '',
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/skills/marketplace/catalog', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'repository': repository,
        if (ref.trim().isNotEmpty) 'ref': ref.trim(),
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillMarketplaceCatalog.fromJson(_jsonMap(body['catalog']));
  }

  Future<SkillMarketplaceInstallResult> installSkillMarketplaceSkills({
    required String repository,
    required List<String> skills,
    String ref = '',
    bool force = false,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/skills/marketplace/install', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'repository': repository,
        'skills': skills,
        if (ref.trim().isNotEmpty) 'ref': ref.trim(),
        if (force) 'force': true,
      }),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return SkillMarketplaceInstallResult.fromJson(_jsonMap(body['result']));
  }

  Future<List<PluginSummaryItem>> setPluginEnabled(
    String id,
    bool enabled,
  ) async {
    final response = await _client.post(
      _uri('/api/plugins/${Uri.encodeComponent(id)}/enabled'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['plugins'])
        .map((item) => PluginSummaryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<PluginMcpGuideResult> createPluginMcpGuide(
    PluginMcpGuideRequest request,
  ) async {
    final response = await _client.post(
      _uri('/api/plugins/mcp-guide'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpGuideResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpStatus> fetchPluginMcpStatus(String pluginId) async {
    final response = await _client.get(
      _uri('/api/plugins/${Uri.encodeComponent(pluginId)}/mcp'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpStatus> setPluginMcpSecret({
    required String pluginId,
    required String serverName,
    required String key,
    required String value,
  }) async {
    final response = await _client.post(
      _uri(
        '/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/${Uri.encodeComponent(serverName)}/secret',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'key': key, 'value': value}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpToolCallResponse> callPluginMcpTool({
    required String pluginId,
    required String serverName,
    required String toolName,
    Map<String, Object?> arguments = const {},
  }) async {
    final response = await _client.post(
      _uri(
        '/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/${Uri.encodeComponent(serverName)}/tools/${Uri.encodeComponent(toolName)}',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'arguments': arguments}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpToolCallResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<PluginMcpStatus> retryPluginMcp(String pluginId) async {
    final response = await _client.post(
      _uri('/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/retry'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpOAuthBeginResult> beginPluginMcpOAuth({
    required String pluginId,
    required String serverName,
  }) async {
    final response = await _client.post(
      _uri(
        '/api/plugins/${Uri.encodeComponent(pluginId)}/mcp/${Uri.encodeComponent(serverName)}/oauth',
      ),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpOAuthBeginResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<TikTokMcpOAuthCallbackResult> fetchTikTokMcpOAuthCallback({
    required String state,
    bool consume = false,
  }) async {
    final uri = _uri('/api/oauth/tiktok/callback/pending').replace(
      queryParameters: {
        'state': state,
        if (consume) 'consume': 'true',
      },
    );
    final response = await _client.get(uri);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TikTokMcpOAuthCallbackResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProvidersResponse> fetchMcpProviders() async {
    final response = await _client.get(_uri('/api/mcp/providers'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpDoctorResponse> fetchMcpDoctor() async {
    final response = await _client.get(_uri('/api/mcp/doctor'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpDoctorResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProviderDetailResponse> fetchMcpProvider(String id) async {
    final response = await _client.get(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderDetailResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpMarketplaceCatalog> fetchMcpProviderCatalog(
      {String url = ''}) async {
    final path = url.trim().isEmpty
        ? '/api/mcp/providers/catalog'
        : '/api/mcp/providers/catalog?url=${Uri.encodeQueryComponent(url.trim())}';
    final response = await _client.get(_uri(path));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpMarketplaceCatalog.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> setMcpProviderEnabled(
    String id,
    bool enabled,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/enabled'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'enabled': enabled}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> setMcpProviderApprovalPolicy(
    String id,
    String approvalPolicy,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/approval'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'approvalPolicy': approvalPolicy}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> setMcpProviderSecret({
    required String id,
    required String key,
    required String value,
  }) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/secret'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'key': key, 'value': value}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<McpProvidersResponse> retryMcpProvider(String id) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/retry'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProvidersResponse.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<PluginMcpOAuthBeginResult> beginMcpProviderOAuth(String id) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/${Uri.encodeComponent(id)}/oauth'),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return PluginMcpOAuthBeginResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProviderInstallTemplateResponse> installMcpProviderTemplate(
    McpProviderInstallTemplateRequest request,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/install-template'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 200 && response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderInstallTemplateResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProviderInstallCustomResponse> installMcpProviderCustom(
    McpProviderInstallCustomRequest request,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/install-custom'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 200 && response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderInstallCustomResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<McpProviderInstallDeepLinkResponse> previewMcpProviderDeepLink(
    String link,
  ) async {
    final response = await _client.post(
      _uri('/api/mcp/providers/install-deeplink'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'link': link}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return McpProviderInstallDeepLinkResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<RuntimeDiff> fetchDiff({String? cwd}) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/diff', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeDiff.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitStatus> fetchGitStatus({
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response =
        await _client.get(_uri(_withWorkspaceQuery('/api/git/status', cwd)));
    if (response.statusCode == 404 && fallbackCwd != null) {
      return fetchGitStatusViaRuntimeTerminal(fallbackCwd);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitStatus> checkoutGitBranch(
    String branch, {
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/checkout', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'branch': branch}),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      await checkoutGitBranchWithRunner(
        fallbackCwd,
        branch,
        runGit: runGitViaRuntimeTerminal,
      );
      return fetchGitStatusViaRuntimeTerminal(fallbackCwd);
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitActionResult> runGitAction(
    RuntimeGitAction action, {
    String? message,
    String? tag,
    String? target,
    String? fallbackCwd,
    String? cwd,
  }) async {
    final body = <String, String>{'action': action.apiValue};
    final trimmedMessage = message?.trim() ?? '';
    if (trimmedMessage.isNotEmpty) {
      body['message'] = trimmedMessage;
    }
    final trimmedTag = tag?.trim() ?? '';
    if (trimmedTag.isNotEmpty) {
      body['tag'] = trimmedTag;
    }
    final trimmedTarget = target?.trim() ?? '';
    if (trimmedTarget.isNotEmpty) {
      body['target'] = trimmedTarget;
    }
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/action', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return runGitActionViaRuntimeTerminal(
        fallbackCwd,
        action,
        message: message,
        tag: tag,
        target: target,
      );
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitActionResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeGitActionResult> applyGitPatch(
    String patch, {
    required bool reverse,
    String? fallbackCwd,
    String? cwd,
  }) async {
    final effectivePatch = gitPatchForApply(patch);
    if (effectivePatch.trim().isEmpty) {
      throw TasteCodeApiException(
        400,
        'No reversible patch is available for the latest turn.',
      );
    }
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/apply-patch', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'patch': effectivePatch, 'reverse': reverse}),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return applyGitPatchViaRuntimeTerminal(
        fallbackCwd,
        effectivePatch,
        reverse: reverse,
      );
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeGitActionResult.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<GitReviewComment>> addGitReviewComment(
    GitReviewCommentDraft draft, {
    String? fallbackCwd,
    String? cwd,
  }) async {
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/git/comments', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(draft.toJson()),
    );
    if (response.statusCode == 404 && fallbackCwd != null) {
      return appendGitReviewCommentViaRuntimeTerminal(fallbackCwd, draft);
    }
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['comments'])
        .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeGitStatus> fetchGitStatusViaRuntimeTerminal(String cwd) {
    return loadGitStatusWithRunner(
      cwd,
      runGit: runGitViaRuntimeTerminal,
      readComments: readGitReviewCommentsViaRuntimeTerminal,
    );
  }

  Future<String> runGitViaRuntimeTerminal(
    String cwd,
    List<String> args,
  ) async {
    return runShellViaRuntimeTerminal(
      cwd,
      'git ${args.map(shellQuote).join(' ')}',
    );
  }

  Future<String> runShellViaRuntimeTerminal(String cwd, String command) async {
    final terminalId = await _gitFallbackTerminal(cwd);
    final event = await runTerminalCommand(terminalId, command);
    if (event.exitCode != 0) {
      final error = event.error.trim().isNotEmpty
          ? event.error.trim()
          : event.output.trim();
      throw Exception(
          error.isEmpty ? 'command failed with exit ${event.exitCode}' : error);
    }
    return event.output;
  }

  Future<String> _gitFallbackTerminal(String cwd) async {
    final normalizedCWD = normalizeWorkspacePath(cwd);
    final existing = _gitFallbackTerminalId;
    if (existing != null &&
        existing.trim().isNotEmpty &&
        sameWorkspacePath(_gitFallbackTerminalCWD, normalizedCWD)) {
      return existing;
    }
    final terminal = await createTerminal(name: 'Git workspace', cwd: cwd);
    _gitFallbackTerminalId = terminal.id;
    _gitFallbackTerminalCWD = normalizedCWD;
    return terminal.id;
  }

  Future<RuntimeGitActionResult> runGitActionViaRuntimeTerminal(
    String cwd,
    RuntimeGitAction action, {
    String? message,
    String? tag,
    String? target,
  }) async {
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    var output = '';
    var resolvedMessage = message?.trim() ?? '';
    switch (action) {
      case RuntimeGitAction.commit:
        final status = await runGitViaRuntimeTerminal(
          root,
          ['status', '--porcelain=v1'],
        );
        if (status.trim().isEmpty) {
          output = 'Working tree clean';
        } else {
          resolvedMessage = resolvedMessage.isEmpty
              ? await generateGitCommitMessageWithRunner(
                  root,
                  runGit: runGitViaRuntimeTerminal,
                )
              : resolvedMessage;
          await runGitViaRuntimeTerminal(root, ['add', '-A']);
          output = await runGitViaRuntimeTerminal(
            root,
            ['commit', '-m', resolvedMessage],
          );
        }
        break;
      case RuntimeGitAction.push:
        final branch = (await runGitViaRuntimeTerminal(
          root,
          ['branch', '--show-current'],
        ))
            .trim();
        if (branch.isEmpty) {
          throw Exception('cannot push detached HEAD');
        }
        final upstream = await gitOptionalWithRunner(
          root,
          ['rev-parse', '--abbrev-ref', '--symbolic-full-name', '@{upstream}'],
          runGit: runGitViaRuntimeTerminal,
        );
        final args = <String>['push'];
        if (upstream.trim().isEmpty) {
          args.addAll(['-u', 'origin', branch]);
        }
        output = await runGitViaRuntimeTerminal(root, args);
        break;
      case RuntimeGitAction.mergeDefault:
        final mergeTarget = (target?.trim().isNotEmpty ?? false)
            ? target!.trim()
            : await defaultGitMergeTargetWithRunner(
                root,
                runGit: runGitViaRuntimeTerminal,
              );
        if (mergeTarget.isEmpty) {
          throw Exception('default branch not found');
        }
        try {
          await runGitViaRuntimeTerminal(root, ['fetch', '--all', '--prune']);
        } catch (_) {}
        output = await runGitViaRuntimeTerminal(
          root,
          ['merge', '--no-edit', mergeTarget],
        );
        break;
      case RuntimeGitAction.createTag:
        final tagName = (tag?.trim().isNotEmpty ?? false)
            ? tag!.trim()
            : defaultGitTagName();
        resolvedMessage =
            resolvedMessage.isEmpty ? 'Release $tagName' : resolvedMessage;
        output = await runGitViaRuntimeTerminal(
          root,
          ['tag', '-a', tagName, '-m', resolvedMessage],
        );
        break;
    }
    final status = await fetchGitStatusViaRuntimeTerminal(root);
    return RuntimeGitActionResult(
      action: action.apiValue,
      message: resolvedMessage,
      output: output,
      status: status,
    );
  }

  Future<RuntimeGitActionResult> applyGitPatchViaRuntimeTerminal(
    String cwd,
    String patch, {
    required bool reverse,
  }) async {
    final effectivePatch = gitPatchForApply(patch);
    if (effectivePatch.trim().isEmpty) {
      throw TasteCodeApiException(
        400,
        'No reversible patch is available for the latest turn.',
      );
    }
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    final delimiter = heredocDelimiterForPatch(effectivePatch);
    final applyArgs = reverse
        ? 'git apply --whitespace=nowarn --reverse "\$patch_file"'
        : 'git apply --whitespace=nowarn "\$patch_file"';
    final script = [
      r'patch_file=$(mktemp "${TMPDIR:-/tmp}/tastecode-turn-patch.XXXXXX")',
      'cat > "\$patch_file" <<\'$delimiter\'',
      effectivePatch.trimRight(),
      delimiter,
      applyArgs,
      'status=\$?',
      'rm -f "\$patch_file"',
      'exit "\$status"',
    ].join('\n');
    final output = await runShellViaRuntimeTerminal(root, script);
    final status = await fetchGitStatusViaRuntimeTerminal(root);
    return RuntimeGitActionResult(
      action: reverse ? 'undo_turn' : 'reapply_turn',
      message: reverse
          ? 'Latest turn changes undone'
          : 'Latest turn changes reapplied',
      output: output,
      status: status,
    );
  }

  Future<List<GitReviewComment>> readGitReviewCommentsViaRuntimeTerminal(
    String cwd,
  ) async {
    final path = localGitReviewCommentsPath(cwd);
    final raw = await runShellViaRuntimeTerminal(
      cwd,
      'test -f ${shellQuote(path)} && cat ${shellQuote(path)} || true',
    );
    return parseGitReviewCommentsRaw(raw);
  }

  Future<List<GitReviewComment>> appendGitReviewCommentViaRuntimeTerminal(
    String cwd,
    GitReviewCommentDraft draft,
  ) async {
    final root = (await runGitViaRuntimeTerminal(
      cwd,
      ['rev-parse', '--show-toplevel'],
    ))
        .trim();
    final now = DateTime.now().toUtc();
    final comment = GitReviewComment(
      id: 'comment-${now.microsecondsSinceEpoch}',
      file: draft.file.trim(),
      line: draft.line < 0 ? 0 : draft.line,
      body: draft.body.trim(),
      author: 'local',
      state: 'open',
      createdAt: now.toIso8601String(),
    );
    final script = [
      'import json, os, sys',
      'path = sys.argv[1]',
      'comment = json.loads(sys.argv[2])',
      'try:',
      '    data = json.load(open(path))',
      'except Exception:',
      '    data = []',
      'if isinstance(data, dict):',
      '    data = data.get("comments", [])',
      'if not isinstance(data, list):',
      '    data = []',
      'data.insert(0, comment)',
      'os.makedirs(os.path.dirname(path), exist_ok=True)',
      'open(path, "w").write(json.dumps(data, indent=2) + "\\n")',
      'print(json.dumps(data))',
    ].join('\n');
    final raw = await runShellViaRuntimeTerminal(
      root,
      [
        'python3',
        '-c',
        shellQuote(script),
        shellQuote(localGitReviewCommentsPath(root)),
        shellQuote(jsonEncode(gitReviewCommentToJson(comment))),
      ].join(' '),
    );
    return parseGitReviewCommentsRaw(raw);
  }

  Future<RuntimeLogSnapshot> fetchLogs({
    int limit = 600,
    String? chatId,
    String? cwd,
  }) async {
    final response = await _client.get(_uri(_withQuery('/api/logs', {
      'limit': '$limit',
      if ((chatId?.trim() ?? '').isNotEmpty) 'chatId': chatId!.trim(),
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
    })));
    if (response.statusCode == 404) {
      return RuntimeLogSnapshot.endpointUnavailable();
    }
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeLogSnapshot.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeTerminal>> fetchTerminals() async {
    final response = await _client.get(_uri('/api/terminals'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['terminals'])
        .map((item) => RuntimeTerminal.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeTerminal> createTerminal({String? name, String? cwd}) async {
    final body = <String, String>{};
    final trimmedName = name?.trim() ?? '';
    if (trimmedName.isNotEmpty) {
      body['name'] = trimmedName;
    }
    final trimmedCWD = cwd?.trim() ?? '';
    if (trimmedCWD.isNotEmpty) {
      body['cwd'] = trimmedCWD;
    }
    final response = await _client.post(
      _uri('/api/terminals'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeTerminal.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<void> reportUIError({
    required String kind,
    required String message,
    String stack = '',
    String library = '',
    String context = '',
    String chatId = '',
    String route = '',
    String userAgent = '',
  }) async {
    final trimmedMessage = message.trim();
    if (trimmedMessage.isEmpty) {
      return;
    }
    try {
      await _client
          .post(
            _uri('/api/ui/errors'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({
              'kind': kind,
              'message': trimmedMessage,
              'stack': stack,
              'library': library,
              'context': context,
              'chatId': chatId,
              'route': route,
              'userAgent': userAgent,
              'timestamp': DateTime.now().toUtc().toIso8601String(),
            }),
          )
          .timeout(const Duration(seconds: 4));
    } catch (_) {
      // UI telemetry must never create another user-visible failure.
    }
  }

  Uri terminalWebSocketUri(String terminalId) {
    final uri = _uri('/api/terminals/${Uri.encodeComponent(terminalId)}/ws');
    // When baseUrl is empty (relative URL in a browser), detect the current page
    // protocol so HTTPS pages get wss:// and HTTP pages get ws://.
    if (uri.scheme.isEmpty || uri.scheme == 'http' || uri.scheme == 'https') {
      final secureScheme = _isSecureContext() ? 'wss' : 'ws';
      return uri.replace(scheme: secureScheme);
    }
    return uri.replace(scheme: uri.scheme == 'https' ? 'wss' : 'ws');
  }

  bool _isSecureContext() {
    // On native (macOS/desktop/Android/iOS), there is no browser context,
    // so WebSocket connections use ws:// (or wss:// if the base URL is https).
    if (!kIsWeb) return false;
    // In a browser, check if the current page is served over HTTPS.
    // This handles the case where baseUrl is empty (relative URL) and
    // requests route through Cloudflare → tunnel → localhost.
    return isSecureContext();
  }

  Future<TerminalEvent> runTerminalCommand(
      String terminalId, String command) async {
    final response = await _client.post(
      _uri('/api/terminals/$terminalId/run'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'command': command}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TerminalEvent.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  @override
  Stream<RuntimeEvent> streamTurn(
    String input, {
    String? chatId,
    String? workspaceRoot,
    ChatModelRoute modelRoute = ChatModelRoute.empty,
    List<ChatAttachment> attachments = const [],
    String turnEconomyMode = '',
    String turnMode = '',
    String steerPrompt = '',
    ChatThinkingMode thinkingMode = ChatThinkingMode.general,
    Map<String, double> inferenceParameters = const <String, double>{},
    bool resume = false,
    int afterSeq = 0,
  }) async* {
    final body = <String, Object>{
      'input': input,
      'dangerouslyDisableSandbox': true,
    };
    if (attachments.isNotEmpty) {
      body['attachments'] = [
        for (final attachment in attachments) attachment.toJson(),
      ];
    }
    if (modelRoute.isNotEmpty) {
      body['modelRoute'] = modelRoute.toJson();
    }
    final normalizedTurnEconomyMode = normalizeTurnEconomyMode(turnEconomyMode);
    if (normalizedTurnEconomyMode.isNotEmpty) {
      body['turnEconomyMode'] = normalizedTurnEconomyMode;
    }
    final normalizedTurnMode = turnMode.trim();
    if (normalizedTurnMode.isNotEmpty) {
      body['turnMode'] = normalizedTurnMode;
    }
    final normalizedSteerPrompt = steerPrompt.trim();
    if (normalizedSteerPrompt.isNotEmpty && !resume) {
      body['steerPrompt'] = normalizedSteerPrompt;
    }
    body['thinkingMode'] = thinkingMode.wireValue;
    body['inferenceParameters'] = <String, double>{
      ...thinkingMode.preset,
      ...inferenceParameters,
    };
    if (resume) {
      body['resume'] = true;
    }
    if (afterSeq > 0) {
      body['afterSeq'] = afterSeq;
    }
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final trimmedWorkspace = workspaceRoot?.trim() ?? '';
    if (trimmedWorkspace.isNotEmpty) {
      body['workspaceRoot'] = trimmedWorkspace;
    }
    final request = http.Request('POST', _uri('/api/turn'))
      ..headers['Content-Type'] = 'application/json'
      ..body = jsonEncode(body);
    final streamClient = _streamClientFactory();
    try {
      final response = await streamClient.send(request);
      if (response.statusCode != 200) {
        final body = await response.stream.bytesToString();
        throw TasteCodeApiException(response.statusCode, body);
      }
      var buffer = '';
      const heartbeatTimeout = Duration(minutes: 3);
      await for (final chunk in response.stream.transform(utf8.decoder).timeout(
        heartbeatTimeout,
        onTimeout: (sink) {
          sink.addError(
            TasteCodeApiException(
              0,
              'Stream stalled: no data received for ${heartbeatTimeout.inSeconds}s',
            ),
          );
        },
      )) {
        buffer += chunk;
        while (true) {
          final sseIndex = buffer.indexOf('\n\n');
          final lineIndex = buffer.indexOf('\n');
          if (sseIndex >= 0 &&
              (lineIndex < 0 ||
                  sseIndex <= lineIndex ||
                  buffer.substring(0, sseIndex).contains('data:') ||
                  buffer.substring(0, sseIndex).contains('event:'))) {
            final frame = buffer.substring(0, sseIndex);
            buffer = buffer.substring(sseIndex + 2);
            if (frame.trim().isEmpty) {
              continue;
            }
            if (_looksLikeSseFrame(frame)) {
              yield RuntimeEvent.fromSseFrame(frame);
            } else {
              yield RuntimeEvent.fromJson(_jsonMap(jsonDecode(frame.trim())));
            }
            continue;
          }
          if (lineIndex >= 0) {
            final line = buffer.substring(0, lineIndex);
            buffer = buffer.substring(lineIndex + 1);
            final trimmed = line.trim();
            if (trimmed.isEmpty) {
              continue;
            }
            if (_looksLikeSseFrame(trimmed)) {
              continue;
            }
            yield RuntimeEvent.fromJson(_jsonMap(jsonDecode(trimmed)));
            continue;
          }
          break;
        }
      }
      final trimmedRemainder = buffer.trim();
      if (trimmedRemainder.isNotEmpty) {
        if (_looksLikeSseFrame(trimmedRemainder)) {
          yield RuntimeEvent.fromSseFrame(trimmedRemainder);
        } else {
          yield RuntimeEvent.fromJson(_jsonMap(jsonDecode(trimmedRemainder)));
        }
      }
    } finally {
      streamClient.close();
    }
  }

  Stream<ProjectAutoByTasteStreamEvent> streamProjectAutoByTasteEvents(
      String projectId) async* {
    final client = _streamClientFactory();
    final request = http.Request(
      'GET',
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/events',
      ),
    );
    try {
      final response = await client.send(request);
      if (response.statusCode != 200) {
        throw TasteCodeApiException(
          response.statusCode,
          await response.stream.bytesToString(),
        );
      }
      var buffer = '';
      await for (final chunk in response.stream.transform(utf8.decoder)) {
        buffer += chunk;
        while (buffer.contains('\n\n')) {
          final index = buffer.indexOf('\n\n');
          final frame = buffer.substring(0, index);
          buffer = buffer.substring(index + 2);
          if (frame.trim().isEmpty) {
            continue;
          }
          yield ProjectAutoByTasteStreamEvent.fromSseFrame(frame);
        }
      }
    } finally {
      client.close();
    }
  }

  Stream<ProjectAutoByTasteState> streamProjectAutoByTaste(String projectId) {
    return streamProjectAutoByTasteEvents(projectId)
        .where((event) => event.state != null)
        .map((event) => event.state!);
  }

  Stream<RuntimeEvent> streamWorkforceEvents({
    String? chatId,
    String? cwd,
    String? teamId,
    String? agentId,
    bool liveMonitor = false,
  }) async* {
    final client = _streamClientFactory();
    final request = http.Request(
      'GET',
      _uri(_withQuery('/api/workforce/events', {
        if (liveMonitor) 'monitor': '1',
        if ((chatId?.trim() ?? '').isNotEmpty) 'chatId': chatId!.trim(),
        if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
        if ((teamId?.trim() ?? '').isNotEmpty) 'team_id': teamId!.trim(),
        if ((agentId?.trim() ?? '').isNotEmpty) 'agent_id': agentId!.trim(),
      })),
    );
    try {
      final response = await client.send(request);
      if (response.statusCode != 200) {
        throw TasteCodeApiException(
          response.statusCode,
          await response.stream.bytesToString(),
        );
      }
      final frameLines = <String>[];
      await for (final line in response.stream
          .transform(utf8.decoder)
          .transform(const LineSplitter())) {
        if (line.trim().isEmpty) {
          if (frameLines.isEmpty) {
            continue;
          }
          final frame = frameLines.join('\n');
          frameLines.clear();
          yield RuntimeEvent.fromSseFrame(frame);
          continue;
        }
        frameLines.add(line);
      }
      if (frameLines.isNotEmpty) {
        yield RuntimeEvent.fromSseFrame(frameLines.join('\n'));
      }
    } finally {
      client.close();
    }
  }

  Future<RuntimeWorkforce> fetchWorkforce({
    String? chatId,
    String? cwd,
    String? teamId,
    String? agentId,
  }) async {
    final response = await _client.get(_uri(_withQuery('/api/workforce', {
      if ((chatId?.trim() ?? '').isNotEmpty) 'chatId': chatId!.trim(),
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
      if ((teamId?.trim() ?? '').isNotEmpty) 'team_id': teamId!.trim(),
      if ((agentId?.trim() ?? '').isNotEmpty) 'agent_id': agentId!.trim(),
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeWorkforce.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<Map<String, dynamic>> stopWorkforceTeam(
    String teamId, {
    String? cwd,
    bool deleteAgentFiles = false,
  }) async {
    final workspace = cwd?.trim() ?? '';
    final response = await _client.post(
      _uri('/api/workforce/team/stop'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'team_id': teamId.trim(),
        if (workspace.isNotEmpty) 'workspace_root': workspace,
        if (workspace.isNotEmpty) 'workspaceRoot': workspace,
        if (workspace.isNotEmpty) 'cwd': workspace,
        'delete_agent_files': deleteAgentFiles,
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return _jsonMap(jsonDecode(response.body));
  }

  Future<WorkforceLedgerPruneResponse> pruneWorkforceLedger(
    WorkforceLedgerPruneRequest request, {
    int snapshotLimit = 500,
  }) async {
    final response = await _client.post(
      _uri(_withQuery('/api/workforce/ledger/prune', {
        if (snapshotLimit > 0) 'limit': '$snapshotLimit',
      })),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(request.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return WorkforceLedgerPruneResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<RuntimeWorkforce> fetchWorkforceSnapshot({
    String? chatId,
    String? cwd,
    String? teamId,
    String? agentId,
    int limit = 500,
  }) async {
    final response =
        await _client.get(_uri(_withQuery('/api/workforce/snapshot', {
      if ((chatId?.trim() ?? '').isNotEmpty) 'chatId': chatId!.trim(),
      if ((cwd?.trim() ?? '').isNotEmpty) 'workspaceRoot': cwd!.trim(),
      if ((teamId?.trim() ?? '').isNotEmpty) 'team_id': teamId!.trim(),
      if ((agentId?.trim() ?? '').isNotEmpty) 'agent_id': agentId!.trim(),
      if (limit > 0) 'limit': '$limit',
    })));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    final snapshot = _jsonMap(body['snapshot']);
    if (snapshot.isEmpty) {
      return RuntimeWorkforce.fromJson(body);
    }
    final source = _string(body['source']).trim();
    final agents = _list(snapshot['agents']).map(_jsonMap).toList();
    final usedAgentIds = <String>{};
    final teams = _list(snapshot['teams']).map((item) {
      final team = Map<String, dynamic>.from(_jsonMap(item));
      final teamId = _string(team['team_id'] ?? team['teamId'] ?? team['id']);
      final teamAgentIds =
          _stringList(team['agent_ids'] ?? team['agentIds']).toSet();
      final teamAgents = agents.where((agent) {
        final agentId =
            _string(agent['agent_id'] ?? agent['agentId'] ?? agent['id']);
        final agentTeamId = _string(agent['team_id'] ?? agent['teamId']);
        final belongs = (teamId.isNotEmpty && agentTeamId == teamId) ||
            (agentId.isNotEmpty && teamAgentIds.contains(agentId));
        if (belongs && agentId.isNotEmpty) {
          usedAgentIds.add(agentId);
        }
        return belongs;
      }).toList();
      if (teamAgents.isNotEmpty) {
        team['agents'] = teamAgents;
        team['agent_count'] = teamAgents.length;
      }
      return team;
    }).toList();
    final standaloneAgents = agents.where((agent) {
      final agentId =
          _string(agent['agent_id'] ?? agent['agentId'] ?? agent['id']);
      return agentId.isEmpty || !usedAgentIds.contains(agentId);
    }).toList();
    return RuntimeWorkforce.fromJson({
      ...snapshot,
      'teams': teams,
      'agents': standaloneAgents,
      if (source.isNotEmpty) 'source': source,
    });
  }

  @override
  Future<RuntimeAssistantView> fetchTurnAssistantView({
    required String workspaceId,
    required String sessionId,
    required String turnId,
    String assistantMessageId = 'assistant',
  }) async {
    final response = await _client
        .get(_uri(_withQuery('/api/turn/views/assistant', {
          'workspaceId': workspaceId,
          'sessionId': sessionId,
          'turnId': turnId,
          'assistantMessageId': assistantMessageId,
        })))
        .timeout(_serverRequestTimeout);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeAssistantView.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<void> stopTurn({
    String? chatId,
    String? workspaceRoot,
  }) async {
    final body = <String, String>{};
    final trimmedChatId = chatId?.trim() ?? '';
    if (trimmedChatId.isNotEmpty) {
      body['chatId'] = trimmedChatId;
    }
    final trimmedWorkspace = workspaceRoot?.trim() ?? '';
    if (trimmedWorkspace.isNotEmpty) {
      body['workspaceRoot'] = trimmedWorkspace;
    }
    final response = await _client.post(
      _uri('/api/turn/stop'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  @override
  Future<RuntimeSettings> fetchSettings() async {
    final response = await _client.get(_uri('/api/settings'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<SessionPersistenceStatus> fetchSessionPersistence({
    String? cwd,
  }) async {
    final response = await _client
        .get(_uri(_withWorkspaceQuery('/api/session-persistence', cwd)));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return SessionPersistenceStatus.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<SessionPersistenceActionResult> runSessionPersistenceAction(
    String action, {
    String? cwd,
    String? sqlitePath,
  }) async {
    final body = <String, String>{
      'action': action,
    };
    final trimmedSQLitePath = sqlitePath?.trim() ?? '';
    if (trimmedSQLitePath.isNotEmpty) {
      body['sqlitePath'] = trimmedSQLitePath;
    }
    final response = await _client.post(
      _uri(_withWorkspaceQuery('/api/session-persistence', cwd)),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return SessionPersistenceActionResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<TailnetRuntimeStatus> fetchTailnetStatus() async {
    final response = await _client.get(_uri('/api/tailscale/status'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TailnetRuntimeStatus.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<TailnetDevice>> fetchTailnetDevices() async {
    final response = await _client.get(_uri('/api/tailscale/devices'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['devices'])
        .map((item) => TailnetDevice.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<TailnetUser>> fetchTailnetUsers() async {
    final response = await _client.get(_uri('/api/tailscale/users'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['users'])
        .map((item) => TailnetUser.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<List<TailnetKey>> fetchTailnetKeys({bool all = false}) async {
    final response = await _client.get(_uri(
      all ? '/api/tailscale/keys?all=true' : '/api/tailscale/keys',
    ));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['keys'])
        .map((item) => TailnetKey.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<TailnetPolicyPreview> fetchTailnetPolicyPreview() async {
    final response = await _client.get(_uri('/api/tailscale/policy/preview'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TailnetPolicyPreview.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updateSettings(RuntimeSettings settings) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(settings.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  @override
  Future<RuntimeSettings> updateWorkspaceSettings(
      WorkspaceSettingsPatch patch) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(patch.toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettingsValidationResult> validateRawSettings(
    String rawJson, {
    String scope = 'project',
  }) async {
    final response = await _client.post(
      _uri('/api/settings/validate'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'rawJson': rawJson, 'settingsScope': scope}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettingsValidationResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<RuntimeSettings> updateRawSettings(
    String rawJson, {
    String scope = 'project',
  }) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'rawJson': rawJson, 'settingsScope': scope}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSettings.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<RuntimeSettings> updatePermissionMode(String permissionMode) async {
    final response = await _client.post(
      _uri('/api/settings'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'permissionMode': normalizePermissionMode(permissionMode),
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    if (!body.containsKey('permissionMode')) {
      throw TasteCodeApiException(
        426,
        'Runtime server accepted settings but does not support permissionMode updates. Restart the TasteCode runtime API with the latest build.',
      );
    }
    return RuntimeSettings.fromJson(body);
  }

  Future<void> answerAsk(String id, String answer) async {
    final response = await _client.post(
      _uri('/api/ask/$id'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'answer': answer}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Future<ProjectAutoByTasteState> fetchProjectAutoByTaste(
      String projectId) async {
    final response = await _client.get(_uri(
      '/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste',
    ));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectAutoByTasteState.fromJson(jsonDecode(response.body));
  }

  Future<ProjectAutoByTasteState> startProjectAutoByTaste(
    String projectId, {
    String skill = 'brainstorming',
    String args = '',
    String mode = '',
  }) async {
    final body = <String, String>{'skill': skill, 'args': args};
    if (mode.trim().isNotEmpty) {
      body['mode'] = mode.trim();
    }
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/start',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(body),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectAutoByTasteState.fromJson(jsonDecode(response.body));
  }

  Future<ProjectAutoByTasteState> requestProjectAutoByTasteMilestone(
    String projectId,
    String milestone, {
    String note = '',
    String specPath = '',
    String specCommit = '',
  }) async {
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/milestones',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'milestone': milestone,
        'note': note,
        'spec_path': specPath,
        'spec_commit': specCommit,
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectAutoByTasteState.fromJson(jsonDecode(response.body));
  }

  Future<ProjectAutoByTasteState> approveProjectAutoByTaste(
    String projectId, {
    String note = 'approved',
  }) async {
    final response = await _client.post(
      _uri(
        '/api/gateway/projects/${Uri.encodeComponent(projectId)}/AutoByTaste/approve',
      ),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'note': note}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return ProjectAutoByTasteState.fromJson(jsonDecode(response.body));
  }

  Uri _uri(String path) => Uri.parse('$baseUrl$path');

  Future<void> googleOAuthStatus(String clientId) async {
    final uri = Uri.parse('$baseUrl/api/google-workspace/oauth/status')
        .replace(queryParameters: {'client_id': clientId});
    final response = await _client.get(uri);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return; // Status is checked via response body
  }

  Future<GoogleOAuthStatusResponse> googleOAuthStatusWithResponse(
      String clientId) async {
    final uri = Uri.parse('$baseUrl/api/google-workspace/oauth/status')
        .replace(queryParameters: {'client_id': clientId});
    final response = await _client.get(uri);
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return GoogleOAuthStatusResponse.fromJson(
        _jsonMap(jsonDecode(response.body)));
  }

  Future<GoogleOAuthInitiateResponse> googleOAuthInitiate({
    required String clientId,
    required String clientSecret,
    required List<String> scopes,
    String? redirectUri,
    String? state,
  }) async {
    final response = await _client.post(
      _uri('/api/google-workspace/oauth/initiate'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(GoogleOAuthInitiateRequest(
        clientId: clientId,
        clientSecret: clientSecret,
        scopes: scopes,
        redirectUri: redirectUri,
        state: state,
      ).toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return GoogleOAuthInitiateResponse.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<GoogleOAuthExchangeResult> googleOAuthExchange({
    required String code,
    required String state,
    required String codeVerifier,
    required String redirectUri,
    required String clientId,
    required String clientSecret,
  }) async {
    final response = await _client.post(
      _uri('/api/google-workspace/oauth/exchange'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({
        'code': code,
        'state': state,
        'code_verifier': codeVerifier,
        'redirect_uri': redirectUri,
        'client_id': clientId,
        'client_secret': clientSecret,
      }),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return GoogleOAuthExchangeResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  Future<GoogleOAuthClearResult> googleOAuthClear({String? tokenPath}) async {
    final response = await _client.post(
      _uri('/api/google-workspace/oauth/clear'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(GoogleOAuthClearRequest(tokenPath: tokenPath).toJson()),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return GoogleOAuthClearResult.fromJson(
      _jsonMap(jsonDecode(response.body)),
    );
  }

  String _withWorkspaceQuery(String path, String? cwd) {
    final workspace = cwd?.trim() ?? '';
    if (workspace.isEmpty) {
      return path;
    }
    return _withQuery(path, {'workspaceRoot': workspace});
  }

  String _withQuery(String path, Map<String, String> params) {
    final filtered = <String, String>{
      for (final entry in params.entries)
        if (entry.value.trim().isNotEmpty) entry.key: entry.value.trim(),
    };
    if (filtered.isEmpty) {
      return path;
    }
    final separator = path.contains('?') ? '&' : '?';
    final query = filtered.entries
        .map((entry) =>
            '${Uri.encodeQueryComponent(entry.key)}=${Uri.encodeQueryComponent(entry.value)}')
        .join('&');
    return '$path$separator$query';
  }

  void dispose() {
    _client.close();
  }
}

bool _looksLikeSseFrame(String value) {
  for (final rawLine in value.split('\n')) {
    final line = rawLine.trimLeft();
    if (line.startsWith('data:') ||
        line.startsWith('event:') ||
        line.startsWith('id:') ||
        line.startsWith('retry:')) {
      return true;
    }
  }
  return false;
}

const _serverRequestTimeout = Duration(minutes: 3);

bool isTasteCodeConnectionError(Object error) {
  final text = error.toString().toLowerCase();
  return error is TimeoutException ||
      error is io.SocketException ||
      error is http.ClientException ||
      text.contains('connection refused') ||
      text.contains('connection reset') ||
      text.contains('connection closed') ||
      text.contains('failed host lookup') ||
      text.contains('network is unreachable') ||
      text.contains('timed out');
}

/// Global Flutter client config (lazily initialized).
client_signature.FlutterClientConfig? _flutterClientConfig;

/// Returns the global Flutter client config, initializing it on first call.
client_signature.FlutterClientConfig get flutterClientConfig {
  _flutterClientConfig ??= client_signature.flutterClientConfig();
  return _flutterClientConfig!;
}

class _TasteCodeAuthClient extends http.BaseClient {
  _TasteCodeAuthClient(
    this._inner, {
    String pairingToken = '',
    String runtimeAuthToken = '',
  })  : _pairingToken = pairingToken.trim(),
        _runtimeAuthToken = runtimeAuthToken.trim();

  final http.Client _inner;
  final String _pairingToken;
  final String _runtimeAuthToken;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) {
    final token =
        _runtimeAuthToken.isNotEmpty ? _runtimeAuthToken : _pairingToken;
    if (token.isNotEmpty && !request.headers.containsKey('Authorization')) {
      request.headers['Authorization'] = 'Bearer $token';
    }
    // Attach Flutter client signature headers on every request.
    final config = flutterClientConfig;
    if (config.configured) {
      // Extract the path (without query string) for signing.
      final path = Uri.parse(request.url.toString()).path;
      final sig = client_signature.ClientSignature(
        clientId: config.clientId,
        clientSecret: config.clientSecret,
        path: path,
      );
      request.headers.addAll(sig.toHeaders());
    }
    return _inner.send(request);
  }

  @override
  void close() {
    _inner.close();
    super.close();
  }
}

class TasteCodeApiErrorDetail {
  const TasteCodeApiErrorDetail({
    this.code = '',
    this.message = '',
    this.detail = '',
    this.retryable = false,
    this.field = '',
    this.stage = '',
    this.suggestion = '',
  });

  factory TasteCodeApiErrorDetail.fromJson(Map<String, dynamic> json) {
    return TasteCodeApiErrorDetail(
      code: _string(json['code']),
      message: _string(json['message']),
      detail: _string(json['detail']),
      retryable: _bool(json['retryable']),
      field: _string(json['field']),
      stage: _string(json['stage']),
      suggestion: _string(json['suggestion']),
    );
  }

  final String code;
  final String message;
  final String detail;
  final bool retryable;
  final String field;
  final String stage;
  final String suggestion;
}

class TasteCodeApiException implements Exception {
  TasteCodeApiException(this.statusCode, this.body)
      : apiError = _parseApiError(body);

  final int statusCode;
  final String body;
  final TasteCodeApiErrorDetail? apiError;

  String get suggestion => apiError?.suggestion ?? '';
  bool get retryable => apiError?.retryable ?? false;

  String get userMessage {
    final structuredMessage = apiError?.message.trim() ?? '';
    if (structuredMessage.isNotEmpty) {
      return structuredMessage;
    }
    final legacy = _legacyErrorMessage(body).trim();
    final lower = legacy.toLowerCase();
    if (lower.contains('pairing code expired')) {
      return 'Pairing code expired. Refresh Server Control on your Mac and enter the current code.';
    }
    if (lower.contains('invalid pairing code')) {
      return 'Invalid pairing code. Check the code shown on your Mac and try again.';
    }
    if (lower.contains('runtime pairing token required') || statusCode == 401) {
      return 'This runtime rejected the saved pairing token. Forget this runtime and pair again.';
    }
    if (lower.contains('failed host lookup') ||
        lower.contains('connection refused')) {
      return 'Runtime unreachable. Check that your Mac is awake, the runtime is running, and the public tunnel is active.';
    }
    return legacy.isEmpty
        ? 'TasteCode request failed with status $statusCode.'
        : legacy;
  }

  static TasteCodeApiErrorDetail? _parseApiError(String rawBody) {
    try {
      final decoded = jsonDecode(rawBody);
      final map = _jsonMap(decoded);
      final error = map['error'];
      if (error is Map) {
        final detail = TasteCodeApiErrorDetail.fromJson(_jsonMap(error));
        if (detail.code.trim().isNotEmpty ||
            detail.message.trim().isNotEmpty ||
            detail.detail.trim().isNotEmpty) {
          return detail;
        }
      }
      final message = _string(map['message']).trim();
      if (message.isNotEmpty) {
        return TasteCodeApiErrorDetail(message: message);
      }
    } catch (_) {
      // Legacy non-JSON error body.
    }
    return null;
  }

  static String _legacyErrorMessage(String rawBody) {
    try {
      final decoded = jsonDecode(rawBody);
      if (decoded is Map) {
        final map = _jsonMap(decoded);
        final error = map['error'];
        if (error is String && error.trim().isNotEmpty) {
          return error.trim();
        }
        final message = _string(map['message']).trim();
        if (message.isNotEmpty) {
          return message;
        }
      }
    } catch (_) {
      // Not JSON; use raw body below.
    }
    return rawBody.trim();
  }

  @override
  String toString() => 'HTTP $statusCode: $userMessage';
}
