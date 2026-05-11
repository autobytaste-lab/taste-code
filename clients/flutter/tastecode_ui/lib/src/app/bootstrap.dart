part of '../../main.dart';

TasteCodeApi? _uiErrorReportingApi;

Future<void> _bootstrapTasteCodeApp() async {
  await runZonedGuarded<Future<void>>(() async {
    WidgetsFlutterBinding.ensureInitialized();
    await _configureMacOSWindow();
    final preferences = await SharedPreferences.getInstance();
    final pairedUrl = preferences.getString(_pairedRuntimeUrlKey) ?? '';
    final pairedToken = preferences.getString(_pairedRuntimeTokenKey) ?? '';
    final baseUrl = pairedUrl.trim().isEmpty ? _defaultApiBaseUrl : pairedUrl;
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairedToken.trim().isEmpty ? null : pairedToken,
    );
    _installTasteCodeUIErrorTracking(api);
    runApp(TasteCodeApp(api: api));
  }, (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'zone',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
  });
}

Future<void> _configureMacOSWindow() async {
  if (kIsWeb || !io.Platform.isMacOS) {
    return;
  }
  await windowManager.ensureInitialized();
  const options = WindowOptions(
    title: 'TasteCode',
    titleBarStyle: TitleBarStyle.hidden,
    backgroundColor: _appBackground,
  );
  windowManager.waitUntilReadyToShow(options, () async {
    await windowManager.show();
    await windowManager.focus();
  });
}

void _installTasteCodeUIErrorTracking(TasteCodeApi api) {
  _uiErrorReportingApi = api;
  FlutterError.onError = (details) {
    FlutterError.presentError(details);
    _reportTasteCodeUIError(
      kind: 'flutter',
      message: details.exceptionAsString(),
      stack: details.stack?.toString() ?? '',
      library: details.library ?? '',
      context: details.context?.toDescription() ?? '',
    );
  };
  ui.PlatformDispatcher.instance.onError = (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'platform',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
    return true;
  };
}

void _reportTasteCodeUIError({
  required String kind,
  required String message,
  String stack = '',
  String library = '',
  String context = '',
  String chatId = '',
}) {
  final api = _uiErrorReportingApi;
  if (api == null || message.trim().isEmpty) {
    return;
  }
  unawaited(api.reportUIError(
    kind: kind,
    message: message,
    stack: stack,
    library: library,
    context: context,
    chatId: chatId,
  ));
}
