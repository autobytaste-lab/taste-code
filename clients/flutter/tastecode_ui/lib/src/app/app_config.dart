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

const pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
const sidebarPinnedChatsKey = 'tastecode.sidebarPinnedChats.v1';
const sidebarUnreadCompletedChatsKey =
    'tastecode.sidebarUnreadCompletedChats.v1';
