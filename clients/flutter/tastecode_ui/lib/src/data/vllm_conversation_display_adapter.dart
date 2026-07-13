// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// This file is intentionally left as a compatibility placeholder.
//
// The active vLLM conversation display parsing implementation lives in
// `runtime_conversation_tool_parser.dart`, which is included by
// `runtime_models.dart` as a `part` and provides:
//
// - `_vLLMConversationElementsForText`
// - `_normaliseVLLMDisplaySegment`
//
// A previous copy of this file contained compacted session-history text in the
// Dart source, which broke Flutter analysis/builds. Keeping this as a regular
// standalone library prevents analyzer failures while avoiding duplicate private
// symbols in the `runtime_models.dart` library.
