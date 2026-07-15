// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Extracted from main.dart to keep UI components and runtime models maintainable.
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../app/toast.dart';
import '../data/diff_models.dart';
import '../data/runtime_models.dart';
import '../data/sidebar_project.dart';
import '../data/todo_models.dart';
import '../data/turn_summary.dart';
import '../design/tokens.dart';

part 'presentation_turn_changes.dart';
part 'presentation_tool_activity.dart';
part 'presentation_tool_summaries.dart';
part 'presentation_tool_change_details.dart';
part 'presentation_tool_friendly_details.dart';
part 'presentation_terminal_output.dart';
part 'presentation_transcript_logs.dart';
part 'presentation_attached_context_chips.dart';
part 'presentation_tool_output_preview.dart';
part 'presentation_tool_dialog_todos.dart';
part 'presentation_tool_identity_artifacts.dart';
part 'presentation_context_artifact_paths.dart';
part 'presentation_artifact_opening_paths.dart';
part 'presentation_ansi_projects.dart';
