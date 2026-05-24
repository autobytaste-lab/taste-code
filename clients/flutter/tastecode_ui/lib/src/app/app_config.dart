const defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: 'http://127.0.0.1:8765',
);

const tasteCodeAppVersion = String.fromEnvironment(
  'TASTECODE_APP_VERSION',
  defaultValue: '0.1.1',
);

const pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
