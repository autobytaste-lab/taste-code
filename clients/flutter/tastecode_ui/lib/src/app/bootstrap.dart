// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

TasteCodeApi? _uiErrorReportingApi;

Future<void> bootstrapTasteCodeApp() async {
  var appStarted = false;
  Zone? flutterZone;
  await runZonedGuarded<Future<void>>(() async {
    flutterZone = Zone.current;
    WidgetsFlutterBinding.ensureInitialized();
    runApp(const _TasteCodeStartupLoadingApp());
    await _configureMacOSWindow();
    final runtimePairing = await _loadRuntimePairingFromPreferences();
    final pairedUrl = runtimePairing.url;
    final pairedToken = runtimePairing.token;
    // Validate the stored pairing URL — if corrupted (e.g. "https://host:- http://..."),
    // treat it as empty so we fall back to bundled runtime or backend domain.
    final validPairedUrl =
        Uri.tryParse(pairedUrl.trim()) != null ? pairedUrl.trim() : '';
    final bundledUrl =
        validPairedUrl.isEmpty ? await _startBundledRuntimeIfAvailable() : null;
    String baseUrl;
    // NOTE: endpoint paths in TasteCodeApi already include the `/api` prefix
    // (e.g. `/api/session`), and `_uri` is plain concatenation
    // (`Uri.parse('$baseUrl$path')`). So the base must NEVER itself be `/api` —
    // that doubles the prefix and yields host-less URIs like `/api/api/session`.
    final pairedUrlTrimmed = validPairedUrl.trim();
    // Forget stale trycloudflare tunnel URLs — they are one-shot ephemeral
    // tunnels that don't persist across restarts.
    final isStaleTunnel = pairedUrlTrimmed.contains('trycloudflare.com');
    if (kIsWeb) {
      // Browser: route API calls through the same-origin reverse proxy, which
      // serves /api/* internally. Use an empty base so requests stay relative
      // (the browser resolves `/api/session` against the page origin). An
      // explicit TASTECODE_API_BASE override still wins, e.g. for local dev.
      baseUrl = defaultApiBaseUrl.isEmpty ? '' : defaultApiBaseUrl;
    } else if (validPairedUrl.trim().isNotEmpty && !isStaleTunnel) {
      // Native: no browser CORS limits, so hit the paired runtime directly
      // (works for both local 127.0.0.1 and remote pairings).
      baseUrl = validPairedUrl;
    } else if (bundledUrl != null) {
      baseUrl = bundledUrl;
    } else {
      baseUrl = defaultApiBaseUrl;
    }
    final api = TasteCodeApi(
      baseUrl: baseUrl,
      pairingToken: pairedToken.trim().isEmpty ? null : pairedToken,
    );
    _installTasteCodeUILogging(api: api);
    final authController = await _buildAuthControllerIfRequired(
      api: api,
      baseUrl: baseUrl,
      pairingToken: pairedToken,
    );
    if (authController != null) {
      unawaited(authController.start());
    }

    // Construct the license controller only on builds where the gate is
    // enabled. It rebinds to the authenticated API inside _AuthenticatedTasteCodeHome
    // once the runtime token is known; here we seed it with the base API so the
    // initial /api/license/status fetch can happen in parallel with auth.
    LicenseController? licenseController;
    if (tasteCodeLicenseEnabled) {
      licenseController = LicenseController(api: api);
      // The status fetch is best-effort: a transient runtime error just
      // leaves the controller in the "unknown" loading state.
      unawaited(licenseController.start());
    }

    appStarted = true;
    runApp(TasteCodeApp(
      api: api,
      authController: authController,
      licenseController: licenseController,
    ));
  }, (error, stackTrace) {
    _reportTasteCodeUIError(
      kind: 'zone',
      message: error.toString(),
      stack: stackTrace.toString(),
    );
    if (!appStarted) {
      appStarted = true;
      final zone = flutterZone;
      void showStartupError() => runApp(_TasteCodeStartupErrorApp(
            message: error.toString(),
            stack: stackTrace.toString(),
          ));
      if (zone == null) {
        showStartupError();
      } else {
        zone.run(showStartupError);
      }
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

class _TasteCodeStartupLoadingApp extends StatelessWidget {
  const _TasteCodeStartupLoadingApp();

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      color: tcAppBackground,
      home: Scaffold(
        backgroundColor: tcAppBackground,
        body: DecoratedBox(
          decoration: const BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [tcAppBackground, tcConversationBackground],
            ),
          ),
          child: Center(
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
              decoration: BoxDecoration(
                color: const Color(0xFF111827),
                borderRadius: BorderRadius.circular(18),
                border: Border.all(color: const Color(0xFF253244)),
                boxShadow: const [
                  BoxShadow(
                    color: Color(0x33000000),
                    blurRadius: 28,
                    offset: Offset(0, 16),
                  ),
                ],
              ),
              child: const Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  SizedBox(
                    width: 18,
                    height: 18,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: Color(0xFF60A5FA),
                    ),
                  ),
                  SizedBox(width: 12),
                  Text(
                    'Starting TasteCode…',
                    style: TextStyle(
                      color: Color(0xFFE5E7EB),
                      fontSize: 14,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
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
    final adminPasswordProvider =
        providers.cast<RuntimeAuthProvider?>().firstWhere(
              (p) => p?.id == 'admin-password' && p!.enabled,
              orElse: () => null,
            );
    if (adminPasswordProvider != null) {
      return TasteCodeAuthController(
        clerk: const UnconfiguredClerkAuthClient(),
        tokenStore: SecureRuntimeTokenStore(),
        googleOAuthClient: GoogleOAuthClient(
          clientId: '',
          clientSecret: '',
          apiBaseUrl: baseUrl,
        ),
        googleTokenStore: GoogleOAuthTokenStore(
          storage: const FlutterSecureStorage(),
        ),
        googleSignIn: GoogleSignIn(
          scopes: [
            'email',
            'profile',
          ],
          serverClientId: tasteCodeGoogleServerClientId.trim().isEmpty
              ? null
              : tasteCodeGoogleServerClientId.trim(),
        ),
        apiFactory: (runtimeToken) => TasteCodeRuntimeAuthApi(
          TasteCodeApi(
            baseUrl: baseUrl,
            pairingToken:
                pairingToken.trim().isEmpty ? null : pairingToken.trim(),
            runtimeAuthToken: runtimeToken?.trim().isEmpty == true
                ? null
                : runtimeToken?.trim(),
          ),
        ),
        authMode: AuthMode.password,
        baseApi: api,
      );
    }

    // Check for Google OAuth provider
    final googleProvider = providers.cast<RuntimeAuthProvider?>().firstWhere(
          (p) => p?.id == 'google-sign-in' && p!.enabled,
          orElse: () => null,
        );
    if (googleProvider != null) {
      return TasteCodeAuthController(
        clerk: const UnconfiguredClerkAuthClient(),
        tokenStore: SecureRuntimeTokenStore(),
        googleOAuthClient: GoogleOAuthClient(
          clientId: '',
          clientSecret: '',
          apiBaseUrl: baseUrl,
        ),
        googleTokenStore: GoogleOAuthTokenStore(
          storage: const FlutterSecureStorage(),
        ),
        googleSignIn: GoogleSignIn(
          scopes: [
            'email',
            'profile',
          ],
          serverClientId: tasteCodeGoogleServerClientId.trim().isEmpty
              ? null
              : tasteCodeGoogleServerClientId.trim(),
        ),
        apiFactory: (runtimeToken) => TasteCodeRuntimeAuthApi(
          TasteCodeApi(
            baseUrl: baseUrl,
            pairingToken: pairingToken.trim().isEmpty ? null : pairingToken,
            runtimeAuthToken: runtimeToken?.trim().isEmpty == true
                ? null
                : runtimeToken?.trim(),
          ),
        ),
        authMode: AuthMode.google,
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
    googleOAuthClient: GoogleOAuthClient(
      clientId: '',
      clientSecret: '',
      apiBaseUrl: baseUrl,
    ),
    googleTokenStore: GoogleOAuthTokenStore(
      storage: const FlutterSecureStorage(),
    ),
    googleSignIn: GoogleSignIn(
      scopes: [
        'email',
        'profile',
      ],
    ),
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
