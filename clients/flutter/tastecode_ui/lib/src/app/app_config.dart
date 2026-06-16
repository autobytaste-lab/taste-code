const defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: '',
);

const tasteCodeAppVersion = String.fromEnvironment(
  'TASTECODE_APP_VERSION',
  defaultValue: '0.1.1',
);

const pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
const sidebarPinnedChatsKey = 'tastecode.sidebarPinnedChats.v1';
