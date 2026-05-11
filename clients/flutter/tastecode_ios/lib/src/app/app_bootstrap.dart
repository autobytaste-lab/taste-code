part of '../../main.dart';

Future<void> bootstrapTasteCodeIosApp() async {
  await runZonedGuarded<Future<void>>(() async {
    WidgetsFlutterBinding.ensureInitialized();
    final preferences = await SharedPreferences.getInstance();
    final pairedUrl = preferences.getString(_pairedRuntimeUrlKey) ?? '';
    final pairedToken = preferences.getString(_pairedRuntimeTokenKey) ?? '';
    final baseUrl = pairedUrl.trim().isEmpty ? _defaultApiBaseUrl : pairedUrl;
    final hasPairing = pairedToken.trim().isNotEmpty;
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: hasPairing ? pairedToken : null,
    );
    _installTasteCodeUIErrorTracking(api);
    runApp(TasteCodeIosApp(api: api, initiallyPaired: hasPairing));
  }, (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'zone',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
  });
}
