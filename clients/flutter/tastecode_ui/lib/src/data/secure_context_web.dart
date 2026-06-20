import 'dart:html' as html;

/// Returns `true` when the current page is served over HTTPS.
/// Only meaningful in a browser context.
bool isSecureContext() => html.window.location.protocol == 'https:';
