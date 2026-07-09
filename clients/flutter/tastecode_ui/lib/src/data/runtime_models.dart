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
import 'package:xterm/xterm.dart';

import '../design/tokens.dart';
import '../domain/right_panel_protocol.dart';
import '../domain/workflow_modes.dart';
import 'file_entry.dart';
import 'chat_thinking_mode.dart';
import 'mobile_runtime_models.dart';
import 'runtime_pairing.dart';
import 'todo_models.dart';
import 'secure_context.dart';
import '../generated/proto/tastecode/ui/v1/chat.pbgrpc.dart' as chatpb;
import '../generated/proto/tastecode/ui/v1/brain_config.pbgrpc.dart' as brainpb;
import '../generated/proto/tastecode/ui/v1/turn.pbgrpc.dart' as turnpb;

import 'turn_summary.dart';

part 'runtime_models_chat.dart';
part 'runtime_api_client.dart';
part 'runtime_models_api.dart';
part 'runtime_models_settings.dart';
part 'runtime_models_plugins.dart';
part 'runtime_models_plugin_rich_media.dart';
part 'runtime_models_git.dart';
part 'runtime_models_runtime.dart';
part 'runtime_models_workforce.dart';
part 'runtime_models_vllm_monitor.dart';

part 'runtime_models_onboarding.dart';
