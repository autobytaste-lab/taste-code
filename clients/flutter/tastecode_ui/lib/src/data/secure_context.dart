// Conditional export: on web uses dart:html, on native uses stub.
export 'secure_context_web.dart'
    if (dart.library.io) 'secure_context_stub.dart';
