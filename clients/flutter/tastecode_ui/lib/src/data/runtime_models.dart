// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep UI components and runtime models maintainable.
import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;

import 'package:file_selector/file_selector.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:fixnum/fixnum.dart' as fixnum;
import 'package:grpc/grpc.dart' as grpc;
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';
import 'package:xterm/xterm.dart';

import '../design/tokens.dart';
import '../domain/right_panel_protocol.dart';
import '../domain/workflow_modes.dart';
import 'file_entry.dart';
import 'chat_thinking_mode.dart';
import 'client_signature.dart' as client_signature;
import 'mobile_runtime_models.dart';
import 'runtime_pairing.dart';
import 'todo_models.dart';
import 'secure_context.dart';
import '../generated/proto/tastecode/ui/v1/chat.pbgrpc.dart' as chatpb;
import '../generated/proto/tastecode/ui/v1/brain_config.pbgrpc.dart' as brainpb;
import '../generated/proto/tastecode/ui/v1/turn.pbgrpc.dart' as turnpb;

import 'turn_summary.dart';

part 'runtime_models_chat.dart';
part 'runtime_chat_display.dart';
part 'runtime_chat_model_route.dart';
part 'runtime_chat_conversation.dart';
part 'runtime_running_chat_cache.dart';
part 'runtime_chat_history.dart';
part 'runtime_conversation_element.dart';
part 'runtime_conversation_feed.dart';
part 'runtime_chat_message.dart';
part 'runtime_conversation_tool_parser.dart';
part 'runtime_assistant_text_dedupe.dart';
part 'runtime_chat_attachment.dart';
part 'runtime_chat_workforce_scope.dart';
part 'runtime_completed_history_turns.dart';
part 'runtime_chat_attachment_prompts.dart';
part 'runtime_temporary_attachment_store.dart';
part 'runtime_chat_attachment_media.dart';
part 'runtime_chat_provider_selection.dart';
part 'runtime_assistant_text_normalization.dart';
part 'runtime_api_client.dart';
part 'runtime_models_api.dart';
part 'runtime_models_settings.dart';
part 'runtime_models_plugins.dart';
part 'runtime_provider_models.dart';
part 'runtime_project_automation_models.dart';
part 'runtime_session_model.dart';
part 'runtime_conversation_summary.dart';
part 'runtime_conversation_store.dart';
part 'runtime_project_chat_history.dart';
part 'runtime_chat_display_state.dart';
part 'runtime_project_chat_models.dart';
part 'runtime_skill_models.dart';
part 'runtime_mcp_diagnostic_models.dart';
part 'runtime_mcp_marketplace_models.dart';
part 'runtime_mcp_provider_models.dart';
part 'runtime_plugin_mcp_models.dart';
part 'runtime_plugin_ui_models.dart';
part 'runtime_models_plugin_rich_media.dart';
part 'runtime_models_git.dart';
part 'runtime_models_runtime.dart';
part 'runtime_turn_views.dart';
part 'runtime_models_workforce.dart';
part 'runtime_models_vllm_monitor.dart';

part 'runtime_models_onboarding.dart';
part 'runtime_models_google_workspace_oauth.dart';
