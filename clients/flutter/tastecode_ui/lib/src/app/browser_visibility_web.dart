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
void registerVisibilityChangeListener(void Function() onVisible) {
  try {
    html.document.addEventListener('visibilitychange', (html.Event e) {
      final isVisible = getBrowserVisibilityState();
      if (isVisible == true) {
        onVisible();
      }
    });
  } catch (_) {
    // Silently ignore if document or addEventListener is not available.
  }
}
