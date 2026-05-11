part of '../../main.dart';

Future<void> bootstrapTasteCodeIosApp() async {
  await runZonedGuarded<Future<void>>(() async {
    WidgetsFlutterBinding.ensureInitialized();
    final pairing = await IosPairingStore().load();
    final baseUrl =
        pairing.baseUrl.trim().isEmpty ? _defaultApiBaseUrl : pairing.baseUrl;
    final hasPairing = pairing.hasPairing;
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: hasPairing ? pairing.token : null,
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
