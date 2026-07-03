part of '../tastecode_ui.dart';

TasteCodeApi? _uiErrorReportingApi;

Future<void> bootstrapTasteCodeApp() async {
  var appStarted = false;
  await runZonedGuarded<Future<void>>(() async {
    WidgetsFlutterBinding.ensureInitialized();
    await _configureMacOSWindow();
    final runtimePairing = await _loadRuntimePairingFromPreferences();
    final pairedUrl = runtimePairing.url;
    final pairedToken = runtimePairing.token;
    // Validate the stored pairing URL — if corrupted (e.g. "https://host:- http://..."),
    // treat it as empty so we fall back to bundled runtime or backend domain.
    final _validPairedUrl = Uri.tryParse(pairedUrl.trim()) != null
        ? pairedUrl.trim()
        : '';
    final bundledUrl = _validPairedUrl.isEmpty
        ? await _startBundledRuntimeIfAvailable()
        : null;
    String baseUrl;
    // On web, a remembered localhost/Tailscale pairing URL is unreachable
    // from the browser (it points to the server's machine, not the client's).
    // Fall back to the backend domain so API calls route through Cloudflare.
    final _pairedUrlTrimmed = _validPairedUrl.trim();
    final _isLocalPairing = kIsWeb && _pairedUrlTrimmed.isNotEmpty && (
      _pairedUrlTrimmed.startsWith('http://127.') ||
      _pairedUrlTrimmed.startsWith('http://localhost') ||
      _pairedUrlTrimmed.startsWith('http://0.0.0.0') ||
      _pairedUrlTrimmed.startsWith('http://[::1]') ||
      _pairedUrlTrimmed.startsWith('http://192.168.') ||
      _pairedUrlTrimmed.startsWith('http://10.')
    );
    // Forget stale trycloudflare tunnel URLs — they are one-shot ephemeral
    // tunnels that don't persist across restarts.
    final _isStaleTunnel = kIsWeb && _pairedUrlTrimmed.contains('trycloudflare.com');
    if (_isLocalPairing || _isStaleTunnel) {
      baseUrl = 'https://backends.autobytaste.uk';
    } else if (_validPairedUrl.trim().isNotEmpty) {
      baseUrl = _validPairedUrl;
    } else if (bundledUrl != null) {
      baseUrl = bundledUrl;
    } else if (kIsWeb && defaultApiBaseUrl.isEmpty) {
      // When running in a browser with no explicit API base, use the
      // backends domain so API calls go via backends.autobytaste.uk.
      baseUrl = 'https://backends.autobytaste.uk';
    } else {
      baseUrl = defaultApiBaseUrl;
    }
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairedToken.trim().isEmpty ? null : pairedToken,
    );
    _installTasteCodeUIErrorTracking(api);
    final authController = await _buildAuthControllerIfRequired(
      api: api,
      baseUrl: baseUrl,
      pairingToken: pairedToken,
    );
    if (authController != null) {
      unawaited(authController.start());
    }
    appStarted = true;
    runApp(TasteCodeApp(api: api, authController: authController));
  }, (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'zone',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
    if (!appStarted) {
      appStarted = true;
      runApp(_TasteCodeStartupErrorApp(
        message: error.toString(),
        stack: stackTrace.toString(),
      ));
    }
  });
}

({String url, String token}) _emptyRuntimePairing() => (url: '', token: '');

Future<({String url, String token})>
    _loadRuntimePairingFromPreferences() async {
  try {
    final preferences = await SharedPreferences.getInstance()
        .timeout(const Duration(seconds: 2));
    return (
      url: preferences.getString(pairedRuntimeUrlKey) ?? '',
      token: preferences.getString(pairedRuntimeTokenKey) ?? '',
    );
  } catch (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'startup-preferences',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
    return _emptyRuntimePairing();
  }
}

class _TasteCodeStartupErrorApp extends StatelessWidget {
  const _TasteCodeStartupErrorApp({
    required this.message,
    required this.stack,
  });

  final String message;
  final String stack;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode startup error',
      home: Scaffold(
        backgroundColor: tcAppBackground,
        body: SafeArea(
          child: Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 760),
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: Colors.white,
                    borderRadius: BorderRadius.circular(24),
                    border: Border.all(color: const Color(0xFFE5E7EB)),
                    boxShadow: const [
                      BoxShadow(
                        color: Color(0x1A000000),
                        blurRadius: 30,
                        offset: Offset(0, 16),
                      ),
                    ],
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(24),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text(
                          'TasteCode could not start',
                          style: TextStyle(
                            fontSize: 24,
                            fontWeight: FontWeight.w800,
                            color: Color(0xFF111827),
                          ),
                        ),
                        const SizedBox(height: 12),
                        Text(
                          message,
                          style: const TextStyle(
                            fontSize: 14,
                            color: Color(0xFF374151),
                          ),
                        ),
                        if (stack.trim().isNotEmpty) ...[
                          const SizedBox(height: 16),
                          ConstrainedBox(
                            constraints: const BoxConstraints(maxHeight: 260),
                            child: SingleChildScrollView(
                              child: SelectableText(
                                stack,
                                style: const TextStyle(
                                  fontFamily: 'monospace',
                                  fontSize: 12,
                                  color: Color(0xFF6B7280),
                                ),
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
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
    final providers =
        await api.fetchAuthProviders().timeout(const Duration(seconds: 3));

    // Check for admin-password provider first (username/password auth).
    final adminPasswordProvider = providers.cast<RuntimeAuthProvider?>().firstWhere(
      (p) => p?.id == 'admin-password' && p!.enabled,
      orElse: () => null,
    );
    if (adminPasswordProvider != null) {
      return TasteCodeAuthController(
        clerk: const UnconfiguredClerkAuthClient(),
        tokenStore: SecureRuntimeTokenStore(),
        apiFactory: (runtimeToken) => TasteCodeRuntimeAuthApi(
          TasteCodeApi(
            baseUrl: baseUrl,
            pairingToken: pairingToken,
            runtimeAuthToken:
                runtimeToken?.trim().isEmpty == true ? null : runtimeToken?.trim(),
          ),
        ),
        authMode: AuthMode.password,
        baseApi: api,
      );
    }

    // Fall back to Clerk auth if required.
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
