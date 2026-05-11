part of '../../main.dart';

class IosPairingCredentials {
  const IosPairingCredentials({
    required this.baseUrl,
    required this.token,
  });

  final String baseUrl;
  final String token;

  bool get hasPairing => token.trim().isNotEmpty;
}

class IosPairingStore {
  IosPairingStore({
    SharedPreferences? preferences,
    MethodChannel? secureChannel,
  })  : _preferences = preferences,
        _secureChannel = secureChannel ?? _defaultSecureChannel;

  static const MethodChannel _defaultSecureChannel =
      MethodChannel('tastecode/secure_store');
  static const _tokenKey = 'pairingToken';

  final SharedPreferences? _preferences;
  final MethodChannel _secureChannel;

  Future<IosPairingCredentials> load() async {
    final preferences = await _resolvedPreferences();
    final pairedUrl = preferences.getString(_pairedRuntimeUrlKey) ?? '';
    var token = await _readSecureValue(_tokenKey);
    final legacyToken = preferences.getString(_pairedRuntimeTokenKey) ?? '';
    if (token.trim().isEmpty && legacyToken.trim().isNotEmpty) {
      token = legacyToken.trim();
      await _writeSecureValue(_tokenKey, token);
    }
    if (legacyToken.trim().isNotEmpty) {
      await preferences.remove(_pairedRuntimeTokenKey);
    }
    return IosPairingCredentials(
      baseUrl: pairedUrl.trim(),
      token: token.trim(),
    );
  }

  Future<void> save({
    required String baseUrl,
    required String token,
  }) async {
    final preferences = await _resolvedPreferences();
    await preferences.setString(_pairedRuntimeUrlKey, baseUrl.trim());
    await _writeSecureValue(_tokenKey, token.trim());
    await preferences.remove(_pairedRuntimeTokenKey);
  }

  Future<void> clear() async {
    final preferences = await _resolvedPreferences();
    await preferences.remove(_pairedRuntimeUrlKey);
    await preferences.remove(_pairedRuntimeTokenKey);
    await _deleteSecureValue(_tokenKey);
  }

  Future<SharedPreferences> _resolvedPreferences() async {
    return _preferences ?? SharedPreferences.getInstance();
  }

  Future<String> _readSecureValue(String key) async {
    try {
      return await _secureChannel.invokeMethod<String>('read', {'key': key}) ??
          '';
    } on MissingPluginException {
      return '';
    } on PlatformException {
      return '';
    }
  }

  Future<void> _writeSecureValue(String key, String value) async {
    try {
      await _secureChannel.invokeMethod<void>(
        'write',
        {'key': key, 'value': value},
      );
    } on MissingPluginException {
      final preferences = await _resolvedPreferences();
      await preferences.setString(_pairedRuntimeTokenKey, value);
    } on PlatformException {
      final preferences = await _resolvedPreferences();
      await preferences.setString(_pairedRuntimeTokenKey, value);
    }
  }

  Future<void> _deleteSecureValue(String key) async {
    try {
      await _secureChannel.invokeMethod<void>('delete', {'key': key});
    } on MissingPluginException {
      return;
    } on PlatformException {
      return;
    }
  }
}
