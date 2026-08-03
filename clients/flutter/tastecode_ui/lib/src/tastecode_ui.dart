// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';
import 'dart:convert';
import 'dart:io' as io;
import 'dart:math' as math;
import 'dart:ui' as ui;

import 'package:desktop_drop/desktop_drop.dart';
import 'package:excel/excel.dart' as xlsx;
import 'package:file_selector/file_selector.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:record/record.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:markdown/markdown.dart' as md;
import 'package:flutter_svg/flutter_svg.dart';
import 'package:http/http.dart' as http;
import 'package:path/path.dart' as p;
import 'package:qr_flutter/qr_flutter.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:google_sign_in/google_sign_in.dart';
import 'package:audioplayers/audioplayers.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:webview_flutter/webview_flutter.dart';
import 'package:webview_flutter_wkwebview/webview_flutter_wkwebview.dart';
import 'package:window_manager/window_manager.dart';
import 'package:xterm/xterm.dart';
import 'package:universal_file_viewer/universal_file_viewer.dart';

import 'app/app_config.dart';
import 'app/browser_visibility.dart' as browser;
import 'app/toast.dart';
import 'auth/auth_controller.dart';
import 'auth/auth_shell.dart';
import 'auth/clerk_auth_client.dart';
import 'auth/runtime_token_store.dart';
import 'data/chat_thinking_mode.dart';
import 'data/chat_performance_diagnostics.dart';
import 'data/clipboard_image.dart';
import 'data/deep_link_bridge.dart';
import 'data/diagnostics_probe.dart';
import 'data/diff_models.dart';
import 'data/file_entry.dart';
import 'data/mobile_runtime_models.dart';
import 'data/provider_usage_probe.dart';
import 'data/runtime_models.dart';
import 'data/realtime_voice_models.dart';
import 'data/realtime_voice_client.dart';
import 'data/runtime_pairing.dart';
import 'data/sidebar_project.dart';
import 'data/todo_models.dart';
import 'data/turn_summary.dart';
import 'data/web_audio_blob.dart';
import 'design/responsive.dart';
import 'design/theme.dart';
import 'design/tokens.dart';
import 'domain/browser_preview.dart';
import 'domain/file_icon.dart';
import 'domain/presentation_helpers.dart';
import 'domain/right_panel_protocol.dart';
import 'domain/workflow_modes.dart';

// Import Google OAuth files directly so they're available in the library
import 'auth/google_oauth_client.dart';
import 'auth/google_oauth_token_store.dart';
import 'license/license.dart';

export 'app/app_config.dart';
export 'app/toast.dart';
export 'auth/auth_controller.dart';
export 'auth/auth_shell.dart';
export 'auth/clerk_auth_client.dart';
export 'auth/google_oauth_client.dart'
    show GoogleOAuthClient, GoogleOAuthToken, GoogleOAuthStatus, OAuthUserInfo;
export 'auth/google_oauth_token_store.dart';
export 'auth/runtime_token_store.dart';
export 'data/chat_thinking_mode.dart';
export 'data/chat_performance_diagnostics.dart';
export 'data/clipboard_image.dart';
export 'data/deep_link_bridge.dart';
export 'data/diagnostics_probe.dart';
export 'data/diff_models.dart';
export 'data/file_entry.dart';
export 'data/ios_push_bridge.dart';
export 'data/mobile_runtime_models.dart';
export 'data/provider_usage_probe.dart';
export 'data/runtime_models.dart';
export 'data/realtime_voice_models.dart';
export 'data/realtime_voice_client.dart';
export 'data/runtime_pairing.dart';
export 'data/sidebar_project.dart';
export 'data/todo_models.dart';
export 'data/turn_summary.dart';
export 'design/responsive.dart';
export 'design/theme.dart';
export 'design/tokens.dart';
export 'domain/browser_preview.dart';
export 'domain/presentation_helpers.dart';
export 'domain/right_panel_protocol.dart';
export 'domain/workflow_modes.dart';

part 'audio/synthesized_audio_playback.dart';
part 'app/tastecode_logging.dart';
part 'app/bootstrap.dart';
part 'app/bundled_runtime.dart';
part 'app/taste_code_app.dart';
part 'app/taste_code_home_adapters.dart';
part 'app/taste_code_home_chat_history.dart';
part 'app/taste_code_home_conversation_state.dart';
part 'app/taste_code_home_content.dart';
part 'app/taste_code_home_dialogs.dart';
part 'app/taste_code_home_shell.dart';
part 'app/taste_code_home.dart';
part 'app/taste_code_home_projects_attachments.dart';
part 'app/taste_code_home_right_panel.dart';
part 'app/taste_code_home_runtime.dart';
part 'app/taste_code_home_settings.dart';
part 'app/taste_code_home_superpower.dart';
part 'app/taste_code_home_turn_events.dart';
part 'app/taste_code_home_turn_stream.dart';
part 'app/taste_code_home_turn_text.dart';
part 'app/taste_code_home_workspace.dart';
part 'app/scheduled_chat_tasks.dart';
part 'design/button_styles.dart';
part 'features/server/pair_runtime_dialog.dart';
part 'domain/chat_update_classification.dart';
part 'domain/chat_thinking_mode_visibility.dart';
part 'domain/completed_conversation_turn_segments.dart';
// Components are grouped by domain subfolder. Subfolders carry no dependency-
// rule meaning — the layer is still `components` (see ARCHITECTURE.md).

// composer/
part 'components/composer/composer.dart';
part 'components/composer/composer_actions.dart';
part 'components/composer/composer_attachments.dart';
part 'components/composer/composer_footer.dart';
part 'components/composer/composer_gsd.dart';
part 'components/composer/composer_input.dart';
part 'components/composer/composer_menus.dart';
part 'components/composer/composer_welcome.dart';

// conversation/
part 'components/conversation/conversation_activity.dart';
part 'components/conversation/conversation_artifacts.dart';
part 'components/conversation/conversation_ask.dart';
part 'components/conversation/conversation_header.dart';
part 'components/conversation/conversation_layout.dart';
part 'components/conversation/conversation_markdown.dart';
part 'components/conversation/conversation_message.dart';
part 'components/conversation/conversation_motion.dart';
part 'components/conversation/conversation_plugin_rich_media.dart';
part 'components/conversation/conversation_tool_assets.dart';
part 'components/conversation/conversation_tool_details.dart';
part 'components/conversation/conversation_tool_rows.dart';
part 'components/conversation/conversation_workforce.dart';

// plugin/ — MCP/plugin marketplace, provider detail, and sidebar panel.
part 'components/plugin/mcp_catalog_dialog.dart';
part 'components/plugin/mcp_custom_remote_dialog.dart';
part 'components/plugin/mcp_guide_dialog.dart';
part 'components/plugin/mcp_install_dialog.dart';
part 'components/plugin/mcp_marketplace_beginner_view.dart';
part 'components/plugin/mcp_marketplace_connect_dialog.dart';
part 'components/plugin/mcp_marketplace_models.dart';
part 'components/plugin/mcp_provider_widgets.dart';
part 'components/plugin/plugin_controls.dart';
part 'components/plugin/plugin_detail.dart';
part 'components/plugin/plugin_detail_meta.dart';
part 'components/plugin/plugin_discovery.dart';
part 'components/plugin/plugin_marketplace_page.dart';
part 'components/plugin/plugin_marketplace_widgets.dart';
part 'components/plugin/plugin_sidebar_panel.dart';
part 'components/plugin/tiktok_mcp_dialogs.dart';

// services/ — Google Workspace OAuth integration.
// Note: google_workspace_oauth_service.dart and google_oauth_callback_handler.dart
// are standalone files imported directly where needed.
// part 'services/google_workspace_oauth_service.dart';
// part 'services/google_oauth_callback_handler.dart';

// provider/ — LLM provider, model, and agent-brain configuration.
part 'components/provider/provider_agent_brain_actions.dart';
part 'components/provider/provider_agent_brain_view.dart';
part 'components/provider/provider_brain_widgets.dart';
part 'components/provider/provider_drafts.dart';
part 'components/provider/provider_google_workspace_oauth.dart';
part 'components/provider/google_workspace_oauth_settings_panel.dart';
// Note: google_workspace_oauth_config_dialog.dart is a standalone file.
// part 'components/provider/google_workspace_oauth_config_dialog.dart';
part 'components/provider/provider_model_actions.dart';
part 'components/provider/provider_models_view.dart';
part 'components/provider/provider_settings_dialogs.dart';
part 'components/provider/provider_settings_layout.dart';
part 'components/provider/provider_settings_mapper.dart';
part 'components/provider/provider_settings_panel.dart';
part 'components/provider/provider_settings_state.dart';
part 'components/provider/provider_usage_widgets.dart';
part 'components/provider/provider_widgets.dart';

// review_panel/ — right-panel review surface (diff, browser, mermaid, artifact).
part 'components/review_panel/review_panel.dart';
part 'components/review_panel/review_panel_artifacts.dart';
part 'components/review_panel/review_panel_browser.dart';
part 'components/review_panel/review_panel_google_workspace.dart';
part 'components/review_panel/review_panel_diff.dart';
part 'components/review_panel/review_panel_mermaid.dart';
part 'components/review_panel/review_panel_tabs.dart';
part 'components/review_panel/review_panel_trellis.dart';
part 'components/review_panel/review_panel_transcriber.dart';
part 'components/review_panel/review_panel_workspace.dart';
part 'components/review_panel/review_panel_xlsx.dart';

// right_sidebar/ — shared right-sidebar tab-strip infra.
part 'components/right_sidebar/right_sidebar.dart';

// runtime/ — server-control, diagnostics, and vLLM monitor panels.
part 'components/runtime/diagnostics_panel.dart';
part 'components/runtime/provider_token_usage_panel.dart';
part 'components/runtime/server_control.dart';
part 'components/runtime/vllm_monitor_panel.dart';

// settings/ — settings dialog (incl. the sidebar_settings entry).
part 'components/settings/settings_category_views.dart';
part 'components/settings/settings_dynamic_form.dart';
part 'components/settings/settings_form_state.dart';
part 'components/settings/settings_form_widgets.dart';
part 'components/settings/settings_layout.dart';
part 'components/settings/settings_legal.dart';
part 'components/settings/settings_modal.dart';
part 'components/settings/settings_navigation.dart';
part 'components/settings/settings_remote_actions.dart';
part 'components/settings/settings_session_persistence.dart';
part 'components/settings/settings_structure_actions.dart';
part 'components/settings/settings_tailscale_configuration.dart';
part 'components/settings/settings_tailscale_status.dart';
part 'components/settings/settings_value_helpers.dart';
part 'components/settings/sidebar_settings.dart';

// sidebar/ — project sidebar (chat history, projects, controls).
part 'components/sidebar/sidebar.dart';
part 'components/sidebar/sidebar_controls.dart';
part 'components/sidebar/sidebar_history.dart';
part 'components/sidebar/sidebar_projects.dart';

// skills/ — skill badges and manager page.
part 'components/skills/skill_badges.dart';
part 'components/skills/skills_manager_page.dart';

// superpower/ — AutoByTaste feature surface.
part 'components/superpower/superpower_panel.dart';

// terminal/ — embedded terminal and developer logs.
part 'components/terminal/terminal_panel.dart';

// workforce/ — agent workforce monitor UI.
part 'components/workforce/workforce_agent_detail.dart';
part 'components/workforce/workforce_agent_surface.dart';
part 'components/workforce/workforce_friendly_details.dart';
part 'components/workforce/workforce_friendly_summary.dart';
part 'components/workforce/workforce_monitor_table.dart';

// Compile-time build flags from dart-define.
const bool kRealtimeVoiceEnabled = const bool.fromEnvironment(
  'TASTECODE_REALTIME_VOICE_ENABLED',
  defaultValue: false,
);
