// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
/// Conditional export: on web uses dart:html, on native uses stub.
export 'browser_visibility_stub.dart'
    if (dart.library.html) 'browser_visibility_web.dart';
