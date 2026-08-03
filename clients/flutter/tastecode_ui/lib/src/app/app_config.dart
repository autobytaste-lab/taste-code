// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'package:flutter/foundation.dart';

const defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: '',
);

const tasteCodeAppVersion = String.fromEnvironment(
  'TASTECODE_APP_VERSION',
  defaultValue: '0.1.1',
);

const tasteCodeAppCommit = String.fromEnvironment(
  'TASTECODE_APP_COMMIT',
  defaultValue: '',
);

/// The Google OAuth Web client ID used by google_sign_in to obtain an OpenID
/// Connect `id_token`. On macOS/desktop, google_sign_in returns a null
/// `id_token` unless `serverClientId` is set, so this is required for the
/// Google sign-in flow to produce a verifiable token. It must match the same
/// Google OAuth client the runtime verifies against
/// (TASTECODE_GOOGLE_CLIENT_ID on the `tastecode web` host).
///
/// Pass via `--dart-define=TASTECODE_GOOGLE_SERVER_CLIENT_ID=...`. When empty,
/// sign-in falls back to the access token only (the runtime verifies that too).
const tasteCodeGoogleServerClientId = String.fromEnvironment(
  'TASTECODE_GOOGLE_SERVER_CLIENT_ID',
  defaultValue: '',
);

/// Whether the license gate is enabled on this build.
///
/// When true, the app constructs a [LicenseController] and wraps the home
/// screen in a [LicenseGate], requiring a valid license before premium
/// features unlock. When false (the default), licensing is off and the app
/// behaves as it did before licensing was introduced.
///
/// This is a compile-time switch so the gate cannot be toggled by an
/// attacker at runtime. Production builds pass
/// `--dart-define=TASTECODE_LICENSE_ENABLED=true`.
const tasteCodeLicenseEnabled = bool.fromEnvironment(
  'TASTECODE_LICENSE_ENABLED',
  defaultValue: false,
);

/// External checkout URL used by SaaS builds for new subscriptions.
///
/// This intentionally stays a compile-time value so branded/customer builds can
/// point at Stripe, Lemon Squeezy, Paddle, or the AutoByTaste/Supercomputer
/// payment service without hard-coding a provider in the Flutter client.
/// Example:
/// `--dart-define=TASTECODE_CHECKOUT_URL=https://billing.example.com/checkout/tastecode`.
const tasteCodeCheckoutUrl = String.fromEnvironment(
  'TASTECODE_CHECKOUT_URL',
  defaultValue: '',
);

/// External billing portal URL for managing an active TasteCode subscription.
const tasteCodeBillingPortalUrl = String.fromEnvironment(
  'TASTECODE_BILLING_PORTAL_URL',
  defaultValue: '',
);

/// Optional support/contact URL shown from licensing and onboarding surfaces.
const tasteCodeSupportUrl = String.fromEnvironment(
  'TASTECODE_SUPPORT_URL',
  defaultValue:
      'mailto:support@autobytaste.com?subject=TasteCode%20SaaS%20subscription',
);

/// Product-release feature gates for admin-only/optional TasteCode surfaces.
///
/// Flutter reads these from compile-time environment values, typically provided
/// from a release `.env` via `--dart-define-from-file=.env` or explicit
/// `--dart-define` flags.
///
/// Set these to `false` in product builds when TasteCode should not load or
/// display plugins, plugin right-panel tabs, or skill catalog/mentions.
const tasteCodePluginsEnabled = bool.fromEnvironment(
  'TASTECODE_PLUGINS_ENABLED',
  defaultValue: true,
);

const tasteCodePluginRightPanelEnabled = bool.fromEnvironment(
  'TASTECODE_PLUGIN_RIGHT_PANEL_ENABLED',
  defaultValue: true,
);

const tasteCodeSkillsEnabled = bool.fromEnvironment(
  'TASTECODE_SKILLS_ENABLED',
  defaultValue: true,
);

/// Comma-separated right-panel capability IDs that this build may expose.
///
/// Empty means the standard product set is released. Use `*` to explicitly
/// release every registered right-panel capability. Admin production builds can
/// provide a narrowed set, for example:
/// `--dart-define=TASTECODE_RELEASED_RIGHT_PANEL_TABS=todos,review,files`.
const tasteCodeReleasedRightPanelTabs = String.fromEnvironment(
  'TASTECODE_RELEASED_RIGHT_PANEL_TABS',
  defaultValue: '',
);

/// Comma-separated plugin IDs/names that this build may expose.
///
/// Empty or `*` means all runtime-enabled plugins remain available. When set,
/// plugin-backed right-panel tabs and plugin lists are filtered to only these
/// stable IDs/names.
const tasteCodeReleasedPlugins = String.fromEnvironment(
  'TASTECODE_RELEASED_PLUGINS',
  defaultValue: '',
);

Set<String> _tasteCodeCsvSet(String value) => value
    .split(',')
    .map((item) => item.trim().toLowerCase())
    .where((item) => item.isNotEmpty)
    .toSet();

bool tasteCodeRightPanelTabReleased(String id) {
  final released = _tasteCodeCsvSet(tasteCodeReleasedRightPanelTabs);
  if (released.isEmpty) {
    return const {
      'todos',
      'review',
      'files',
      'workforce',
      'settings',
      'provider-usage',
      'google-workspace',
      'gsd',
      'markdown',
      'xlsx',
      'file-viewer',
      'browser',
    }.contains(id.trim().toLowerCase());
  }
  return released.contains('*') || released.contains(id.trim().toLowerCase());
}

bool tasteCodePluginReleased({required String id, required String name}) {
  final released = _tasteCodeCsvSet(tasteCodeReleasedPlugins);
  if (released.isEmpty || released.contains('*')) {
    return true;
  }
  return released.contains(id.trim().toLowerCase()) ||
      released.contains(name.trim().toLowerCase());
}

/// Developer diagnostics/logging surfaces are disabled in Flutter release builds
/// unless this compile-time flag is explicitly set to true.
///
/// Configure from `.env` with `--dart-define-from-file=.env`:
/// `TASTECODE_DEVELOPER_LOGS_ENABLED=true`.
///
/// Debug/profile builds keep developer logs available by default for local
/// development; release builds hide the developer-log UI and skip developer-log
/// polling unless explicitly opted in.
const tasteCodeDeveloperLogsEnabledOverride = bool.fromEnvironment(
  'TASTECODE_DEVELOPER_LOGS_ENABLED',
  defaultValue: false,
);

const tasteCodeDeveloperLogsEnabled =
    !kReleaseMode || tasteCodeDeveloperLogsEnabledOverride;

const pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
const sidebarPinnedChatsKey = 'tastecode.sidebarPinnedChats.v1';
const sidebarUnreadCompletedChatsKey =
    'tastecode.sidebarUnreadCompletedChats.v1';
const scheduledChatTasksKey = 'tastecode.scheduledChatTasks.v1';
