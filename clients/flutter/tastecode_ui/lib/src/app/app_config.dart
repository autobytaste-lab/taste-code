const defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: 'http://192.168.100.214:8765',
);

const pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
