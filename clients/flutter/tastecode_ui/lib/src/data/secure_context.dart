// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Conditional export: on web uses dart:html, on native uses stub.
export 'secure_context_web.dart'
    if (dart.library.io) 'secure_context_stub.dart';
