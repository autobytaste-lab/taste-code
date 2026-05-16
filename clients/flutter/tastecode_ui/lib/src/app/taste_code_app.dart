part of '../tastecode_ui.dart';

class TasteCodeApp extends StatelessWidget {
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
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: tasteCodeTheme(),
      home: authController == null
          ? TasteCodeHome(api: api, deepLinkBridge: deepLinkBridge)
          : AuthGate(
              controller: authController!,
              child: _AuthenticatedTasteCodeHome(
                baseApi: api,
                controller: authController!,
                deepLinkBridge: deepLinkBridge,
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
  });

  final TasteCodeApi baseApi;
  final TasteCodeAuthController controller;
  final TasteCodeDeepLinkBridge? deepLinkBridge;

  @override
  Widget build(BuildContext context) {
    final runtimeToken = controller.state.runtimeToken.trim();
    final home = TasteCodeHome(
      api: runtimeToken.isEmpty
          ? baseApi
          : baseApi.withRuntimeAuthToken(runtimeToken),
      deepLinkBridge: deepLinkBridge,
    );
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
                color: tcSurface.withValues(alpha: 0.92),
                borderRadius: BorderRadius.circular(999),
                border: Border.all(color: tcLine),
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
