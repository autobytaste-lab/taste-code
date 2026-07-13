// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:html' as html;

/// Returns `true` when the current page is served over HTTPS.
/// Only meaningful in a browser context.
bool isSecureContext() => html.window.location.protocol == 'https:';
