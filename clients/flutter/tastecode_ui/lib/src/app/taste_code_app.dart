// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

class TasteCodeApp extends StatefulWidget {
  const TasteCodeApp({
    super.key,
    required this.api,
    this.authController,
    this.licenseController,
    this.deepLinkBridge,
  });

  final TasteCodeApi api;
  final TasteCodeAuthController? authController;

  /// Optional license controller. When non-null, the app is gated behind a
  /// [LicenseGate] that shows the activation screen until a valid license is
  /// present. When null, licensing is treated as off (development builds).
  final LicenseController? licenseController;
  final TasteCodeDeepLinkBridge? deepLinkBridge;

  @override
  State<TasteCodeApp> createState() => _TasteCodeAppState();
}

class _TasteCodeAppState extends State<TasteCodeApp> {
  bool _darkPanelsMode = true;

  TasteCodePalette get _palette =>
      _darkPanelsMode ? tasteCodeDarkPanelsPalette : tasteCodeLightPalette;

  @override
  void initState() {
    super.initState();
  }

  @override
  void dispose() {
    super.dispose();
  }

  void _togglePaletteMode() {
    setState(() {
      _darkPanelsMode = !_darkPanelsMode;
    });
  }

  Widget _gate(Widget home) {
    // Wrap the (possibly authed) home in a license gate. If no controller is
    // wired, LicenseGate shows the child directly — so this is a no-op for
    // development builds.
    final license = widget.licenseController;
    if (license == null) return home;
    return LicenseGate(controller: license, child: home);
  }

  @override
  Widget build(BuildContext context) {
    final palette = _palette;
    return TasteCodePaletteScope(
      palette: palette,
      child: MaterialApp(
        debugShowCheckedModeBanner: false,
        title: 'TasteCode',
        // Browser refreshes can preserve client-side conversation paths such as
        // /chat/<id>. This app owns navigation in state rather than Navigator
        // routes, so always boot the Flutter shell from `/` instead of letting
        // MaterialApp try to resolve the browser path as an initial route.
        initialRoute: '/',
        theme: tasteCodeTheme(palette),
        home: widget.authController == null
            ? _gate(TasteCodeHome(
                api: widget.api,
                deepLinkBridge: widget.deepLinkBridge,
                darkPanelsMode: _darkPanelsMode,
                onTogglePaletteMode: _togglePaletteMode,
              ))
            : AuthGate(
                controller: widget.authController!,
                child: _AuthenticatedTasteCodeHome(
                  baseApi: widget.api,
                  authController: widget.authController!,
                  licenseController: widget.licenseController,
                  deepLinkBridge: widget.deepLinkBridge,
                  darkPanelsMode: _darkPanelsMode,
                  onTogglePaletteMode: _togglePaletteMode,
                ),
              ),
      ),
    );
  }
}

class _AuthenticatedTasteCodeHome extends StatefulWidget {
  const _AuthenticatedTasteCodeHome({
    required this.baseApi,
    required this.authController,
    this.licenseController,
    required this.deepLinkBridge,
    required this.darkPanelsMode,
    required this.onTogglePaletteMode,
  });

  final TasteCodeApi baseApi;
  final TasteCodeAuthController authController;
  final LicenseController? licenseController;
  final TasteCodeDeepLinkBridge? deepLinkBridge;
  final bool darkPanelsMode;
  final VoidCallback onTogglePaletteMode;

  @override
  State<_AuthenticatedTasteCodeHome> createState() =>
      _AuthenticatedTasteCodeHomeState();
}

class _AuthenticatedTasteCodeHomeState
    extends State<_AuthenticatedTasteCodeHome> {
  TasteCodeApi? _cachedApi;
  String? _cachedToken;

  TasteCodeApi _resolveApi() {
    final runtimeToken = widget.authController.state.runtimeToken.trim();
    if (_cachedApi != null && _cachedToken == runtimeToken) {
      return _cachedApi!;
    }
    _cachedToken = runtimeToken;
    _cachedApi = runtimeToken.isEmpty
        ? widget.baseApi
        : widget.baseApi.withRuntimeAuthToken(runtimeToken);
    // Keep the license controller bound to the same authenticated API so its
    // requests carry the runtime auth token. Cheap to call repeatedly.
    widget.licenseController?.rebindApi(_cachedApi!);
    return _cachedApi!;
  }

  @override
  void didUpdateWidget(covariant _AuthenticatedTasteCodeHome oldWidget) {
    super.didUpdateWidget(oldWidget);
    // If the base API changes, invalidate cache so _resolveApi rebuilds.
    if (widget.baseApi != oldWidget.baseApi) {
      _cachedApi = null;
      _cachedToken = null;
    }
  }

  // Stable key so TasteCodeHome persists across auth state changes (e.g.
  // checkingAuth → authenticated).  Without this, the home widget is fully
  // recreated whenever the auth token changes, which causes a brief white/blank
  // flash as the old and new widgets cross-fade.
  final _homeKey = GlobalKey();

  @override
  Widget build(BuildContext context) {
    final home = TasteCodeHome(
      key: _homeKey,
      api: _resolveApi(),
      deepLinkBridge: widget.deepLinkBridge,
      darkPanelsMode: widget.darkPanelsMode,
      onTogglePaletteMode: widget.onTogglePaletteMode,
      onSignOut: widget.authController.logout,
      account: widget.authController.state.account,
    );
    // Gate the home behind the license check when a controller is present.
    final license = widget.licenseController;
    if (license == null) return home;
    return LicenseGate(controller: license, child: home);
  }
}
