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
  bool _darkPanelsMode = false;

  TasteCodePalette get _palette =>
      _darkPanelsMode ? tasteCodeDarkPanelsPalette : tasteCodeLightPalette;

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

class _AuthenticatedTasteCodeHome extends StatelessWidget {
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
  Widget build(BuildContext context) {
    final runtimeToken = controller.state.runtimeToken.trim();
    final home = TasteCodeHome(
      api: runtimeToken.isEmpty
          ? baseApi
          : baseApi.withRuntimeAuthToken(runtimeToken),
      deepLinkBridge: deepLinkBridge,
      darkPanelsMode: darkPanelsMode,
      onTogglePaletteMode: onTogglePaletteMode,
    );
    final palette = context.tcPalette;
    return Stack(
      children: [
        home,
        Positioned(
          top: 12,
          right: 16,
          child: Material(
            color: Colors.transparent,
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: palette.surface.withValues(alpha: 0.92),
                borderRadius: BorderRadius.circular(999),
                border: Border.all(color: palette.line),
              ),
              child: Padding(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 320),
                  child: AuthAccountBar(controller: controller),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}
