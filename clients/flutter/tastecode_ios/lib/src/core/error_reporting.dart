part of '../../main.dart';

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
