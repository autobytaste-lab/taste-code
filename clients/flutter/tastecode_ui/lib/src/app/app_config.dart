// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

const pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
const sidebarPinnedChatsKey = 'tastecode.sidebarPinnedChats.v1';
const sidebarUnreadCompletedChatsKey =
    'tastecode.sidebarUnreadCompletedChats.v1';
