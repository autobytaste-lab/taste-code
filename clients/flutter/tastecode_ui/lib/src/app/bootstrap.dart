part of '../tastecode_ui.dart';

TasteCodeApi? _uiErrorReportingApi;

Future<void> bootstrapTasteCodeApp() async {
  await runZonedGuarded<Future<void>>(() async {
    WidgetsFlutterBinding.ensureInitialized();
    await _configureMacOSWindow();
    final preferences = await SharedPreferences.getInstance();
    final pairedUrl = preferences.getString(pairedRuntimeUrlKey) ?? '';
    final pairedToken = preferences.getString(pairedRuntimeTokenKey) ?? '';
    final bundledUrl = pairedUrl.trim().isEmpty
        ? await _startBundledRuntimeIfAvailable()
        : null;
    final baseUrl = pairedUrl.trim().isEmpty
        ? (bundledUrl ?? defaultApiBaseUrl)
        : pairedUrl;
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairedToken.trim().isEmpty ? null : pairedToken,
    );
    final authController = await _buildAuthControllerIfRequired(
      api: api,
      baseUrl: baseUrl,
      pairingToken: pairedToken,
    );
    if (authController != null) {
      unawaited(authController.start());
    }
    _installTasteCodeUIErrorTracking(api);
    runApp(TasteCodeApp(api: api, authController: authController));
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
    backgroundColor: tcAppBackground,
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

Future<TasteCodeAuthController?> _buildAuthControllerIfRequired({
  required TasteCodeApi api,
  required String baseUrl,
  required String pairingToken,
}) async {
  try {
    final providers = await api.fetchAuthProviders();
    final clerkRequired = providers.any(
      (provider) =>
          provider.id == 'clerk' && provider.enabled && provider.required,
    );
    if (!clerkRequired) {
      return null;
    }
  } catch (_) {
    return null;
  }

  return TasteCodeAuthController(
    clerk: const UnconfiguredClerkAuthClient(),
    tokenStore: SecureRuntimeTokenStore(),
    apiFactory: (runtimeToken) => TasteCodeRuntimeAuthApi(
      TasteCodeApi(
        baseUrl: baseUrl,
        pairingToken: pairingToken.trim().isEmpty ? null : pairingToken,
        runtimeAuthToken:
            runtimeToken?.trim().isEmpty == true ? null : runtimeToken?.trim(),
      ),
    ),
  );
}
