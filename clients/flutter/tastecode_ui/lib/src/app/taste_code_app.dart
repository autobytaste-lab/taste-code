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
  static const int _darkModeStartHour = 18;
  static const int _darkModeEndHour = 6;

  bool _darkPanelsMode = _darkPanelsModeForTimeline(DateTime.now());
  Timer? _paletteTimelineTimer;

  static bool _darkPanelsModeForTimeline(DateTime now) {
    return now.hour >= _darkModeStartHour || now.hour < _darkModeEndHour;
  }

  static DateTime _nextPaletteTimelineChangeAfter(DateTime now) {
    final dayStart = DateTime(now.year, now.month, now.day);
    final lightStart = dayStart.add(const Duration(hours: _darkModeEndHour));
    final darkStart = dayStart.add(const Duration(hours: _darkModeStartHour));
    if (now.isBefore(lightStart)) {
      return lightStart;
    }
    if (now.isBefore(darkStart)) {
      return darkStart;
    }
    return dayStart
        .add(const Duration(days: 1))
        .add(const Duration(hours: _darkModeEndHour));
  }

  TasteCodePalette get _palette =>
      _darkPanelsMode ? tasteCodeDarkPanelsPalette : tasteCodeLightPalette;

  @override
  void initState() {
    super.initState();
    _schedulePaletteTimelineSync();
  }

  @override
  void dispose() {
    _paletteTimelineTimer?.cancel();
    super.dispose();
  }

  void _togglePaletteMode() {
    setState(() {
      _darkPanelsMode = !_darkPanelsMode;
    });
    _schedulePaletteTimelineSync();
  }

  void _schedulePaletteTimelineSync() {
    _paletteTimelineTimer?.cancel();
    final now = DateTime.now();
    final nextChange = _nextPaletteTimelineChangeAfter(now);
    final delay = nextChange.difference(now);
    _paletteTimelineTimer = Timer(
      delay.isNegative || delay == Duration.zero
          ? const Duration(minutes: 1)
          : delay,
      _syncPaletteModeWithTimeline,
    );
  }

  void _syncPaletteModeWithTimeline() {
    if (!mounted) {
      return;
    }
    final timelineDarkPanelsMode = _darkPanelsModeForTimeline(DateTime.now());
    if (timelineDarkPanelsMode == _darkPanelsMode) {
      _schedulePaletteTimelineSync();
      return;
    }
    setState(() {
      _darkPanelsMode = timelineDarkPanelsMode;
    });
    _schedulePaletteTimelineSync();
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
