part of '../../main.dart';

const _defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: 'http://192.168.100.214:8765',
);

const _pairedRuntimeUrlKey = 'tastecode.pairedRuntimeUrl';
const _pairedRuntimeTokenKey = 'tastecode.pairedRuntimeToken';
const _sidebarProjectsKey = 'tastecode.sidebarProjects.v1';
