// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:html' as html;

/// Check if the browser tab is currently visible using the Page Visibility API.
bool? getBrowserVisibilityState() {
  try {
    final visibilityState = html.document.visibilityState;
    return visibilityState != 'hidden' && visibilityState != 'prerender';
  } catch (_) {
    return null;
  }
}

/// Register a listener for browser document.visibilitychange events.
///
/// Returns a disposer that removes the DOM listener. Callers should invoke it
/// from their lifecycle cleanup; otherwise the browser keeps the closure alive
/// after the owning widget is disposed.
void Function()? registerVisibilityChangeListener(void Function() onVisible) {
  try {
    void listener(html.Event e) {
      final isVisible = getBrowserVisibilityState();
      if (isVisible == true) {
        onVisible();
      }
    }

    html.document.addEventListener('visibilitychange', listener);
    return () =>
        html.document.removeEventListener('visibilitychange', listener);
  } catch (_) {
    // Silently ignore if document or addEventListener is not available.
    return null;
  }
}
