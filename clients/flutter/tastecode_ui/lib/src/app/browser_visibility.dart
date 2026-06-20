/// Conditional export: on web uses dart:html, on native uses stub.
export 'browser_visibility_stub.dart'
    if (dart.library.html) 'browser_visibility_web.dart';
