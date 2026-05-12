part of '../tastecode_ui.dart';

class TasteCodeApp extends StatelessWidget {
  const TasteCodeApp({super.key, required this.api, this.authController});

  final TasteCodeApi api;
  final TasteCodeAuthController? authController;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: tasteCodeTheme(),
      home: authController == null
          ? TasteCodeHome(api: api)
          : AuthGate(
              controller: authController!,
              child: _AuthenticatedTasteCodeHome(
                baseApi: api,
                controller: authController!,
              ),
            ),
    );
  }
}

class _AuthenticatedTasteCodeHome extends StatelessWidget {
  const _AuthenticatedTasteCodeHome({
    required this.baseApi,
    required this.controller,
  });

  final TasteCodeApi baseApi;
  final TasteCodeAuthController controller;

  @override
  Widget build(BuildContext context) {
    final runtimeToken = controller.state.runtimeToken.trim();
    return TasteCodeHome(
      api: runtimeToken.isEmpty
          ? baseApi
          : baseApi.withRuntimeAuthToken(runtimeToken),
    );
  }
}
