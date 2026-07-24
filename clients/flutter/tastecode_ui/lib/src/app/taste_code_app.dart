// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../tastecode_ui.dart';

class TasteCodeApp extends StatefulWidget {
  const TasteCodeApp({
    super.key,
    required this.api,
    this.authController,
    this.deepLinkBridge,
  });

  final TasteCodeApi api;
  final TasteCodeAuthController? authController;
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
            ? TasteCodeHome(
                api: widget.api,
                deepLinkBridge: widget.deepLinkBridge,
                darkPanelsMode: _darkPanelsMode,
                onTogglePaletteMode: _togglePaletteMode,
              )
            : AuthGate(
                controller: widget.authController!,
                child: _AuthenticatedTasteCodeHome(
                  baseApi: widget.api,
                  controller: widget.authController!,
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
    required this.controller,
    required this.deepLinkBridge,
    required this.darkPanelsMode,
    required this.onTogglePaletteMode,
  });

  final TasteCodeApi baseApi;
  final TasteCodeAuthController controller;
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
    final runtimeToken = widget.controller.state.runtimeToken.trim();
    if (_cachedApi != null && _cachedToken == runtimeToken) {
      return _cachedApi!;
    }
    _cachedToken = runtimeToken;
    _cachedApi = runtimeToken.isEmpty
        ? widget.baseApi
        : widget.baseApi.withRuntimeAuthToken(runtimeToken);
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

  @override
  Widget build(BuildContext context) {
    final runtimeToken = widget.controller.state.runtimeToken.trim();
    final home = TasteCodeHome(
      key: ValueKey('tc_home_$runtimeToken'),
      api: _resolveApi(),
      deepLinkBridge: widget.deepLinkBridge,
      darkPanelsMode: widget.darkPanelsMode,
      onTogglePaletteMode: widget.onTogglePaletteMode,
      onSignOut: widget.controller.logout,
    );
    return home;
  }
}
