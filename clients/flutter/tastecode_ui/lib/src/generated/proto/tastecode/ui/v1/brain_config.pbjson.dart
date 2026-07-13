// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// This is a generated file - do not edit.
//
// Generated from proto/tastecode/ui/v1/brain_config.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use jSONValueDescriptor instead')
const JSONValue$json = {
  '1': 'JSONValue',
  '2': [
    {'1': 'json', '3': 1, '4': 1, '5': 9, '10': 'json'},
  ],
};

/// Descriptor for `JSONValue`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List jSONValueDescriptor =
    $convert.base64Decode('CglKU09OVmFsdWUSEgoEanNvbhgBIAEoCVIEanNvbg==');

@$core.Deprecated('Use settingsSecretStateDescriptor instead')
const SettingsSecretState$json = {
  '1': 'SettingsSecretState',
  '2': [
    {'1': 'configured', '3': 1, '4': 1, '5': 8, '10': 'configured'},
    {'1': 'source', '3': 2, '4': 1, '5': 9, '10': 'source'},
    {'1': 'label', '3': 3, '4': 1, '5': 9, '10': 'label'},
  ],
};

/// Descriptor for `SettingsSecretState`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List settingsSecretStateDescriptor = $convert.base64Decode(
    'ChNTZXR0aW5nc1NlY3JldFN0YXRlEh4KCmNvbmZpZ3VyZWQYASABKAhSCmNvbmZpZ3VyZWQSFg'
    'oGc291cmNlGAIgASgJUgZzb3VyY2USFAoFbGFiZWwYAyABKAlSBWxhYmVs');

@$core.Deprecated('Use providerChoiceDescriptor instead')
const ProviderChoice$json = {
  '1': 'ProviderChoice',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'label', '3': 2, '4': 1, '5': 9, '10': 'label'},
    {'1': 'model', '3': 3, '4': 1, '5': 9, '10': 'model'},
    {'1': 'base_url', '3': 4, '4': 1, '5': 9, '10': 'baseUrl'},
    {'1': 'active', '3': 5, '4': 1, '5': 8, '10': 'active'},
    {'1': 'enabled', '3': 6, '4': 1, '5': 8, '10': 'enabled'},
    {'1': 'type', '3': 7, '4': 1, '5': 9, '10': 'type'},
    {'1': 'provider', '3': 8, '4': 1, '5': 9, '10': 'provider'},
    {'1': 'openai_api', '3': 9, '4': 1, '5': 9, '10': 'openaiApi'},
    {'1': 'auth', '3': 10, '4': 1, '5': 9, '10': 'auth'},
    {'1': 'local', '3': 11, '4': 1, '5': 8, '10': 'local'},
    {'1': 'available', '3': 12, '4': 1, '5': 8, '10': 'available'},
    {
      '1': 'conversation_display',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'conversationDisplay'
    },
    {'1': 'detail', '3': 14, '4': 1, '5': 9, '10': 'detail'},
  ],
};

/// Descriptor for `ProviderChoice`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List providerChoiceDescriptor = $convert.base64Decode(
    'Cg5Qcm92aWRlckNob2ljZRIOCgJpZBgBIAEoCVICaWQSFAoFbGFiZWwYAiABKAlSBWxhYmVsEh'
    'QKBW1vZGVsGAMgASgJUgVtb2RlbBIZCghiYXNlX3VybBgEIAEoCVIHYmFzZVVybBIWCgZhY3Rp'
    'dmUYBSABKAhSBmFjdGl2ZRIYCgdlbmFibGVkGAYgASgIUgdlbmFibGVkEhIKBHR5cGUYByABKA'
    'lSBHR5cGUSGgoIcHJvdmlkZXIYCCABKAlSCHByb3ZpZGVyEh0KCm9wZW5haV9hcGkYCSABKAlS'
    'CW9wZW5haUFwaRISCgRhdXRoGAogASgJUgRhdXRoEhQKBWxvY2FsGAsgASgIUgVsb2NhbBIcCg'
    'lhdmFpbGFibGUYDCABKAhSCWF2YWlsYWJsZRIxChRjb252ZXJzYXRpb25fZGlzcGxheRgNIAEo'
    'CVITY29udmVyc2F0aW9uRGlzcGxheRIWCgZkZXRhaWwYDiABKAlSBmRldGFpbA==');

@$core.Deprecated('Use brainConfigViewDescriptor instead')
const BrainConfigView$json = {
  '1': 'BrainConfigView',
  '2': [
    {
      '1': 'settings',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.JSONValue',
      '10': 'settings'
    },
    {
      '1': 'secrets',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.tastecode.ui.v1.BrainConfigView.SecretsEntry',
      '10': 'secrets'
    },
    {'1': 'schema_version', '3': 3, '4': 1, '5': 5, '10': 'schemaVersion'},
    {'1': 'warnings', '3': 4, '4': 3, '5': 9, '10': 'warnings'},
    {
      '1': 'providers',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.tastecode.ui.v1.ProviderChoice',
      '10': 'providers'
    },
    {
      '1': 'runtime_settings',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.JSONValue',
      '10': 'runtimeSettings'
    },
  ],
  '3': [BrainConfigView_SecretsEntry$json],
};

@$core.Deprecated('Use brainConfigViewDescriptor instead')
const BrainConfigView_SecretsEntry$json = {
  '1': 'SecretsEntry',
  '2': [
    {'1': 'key', '3': 1, '4': 1, '5': 9, '10': 'key'},
    {
      '1': 'value',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.SettingsSecretState',
      '10': 'value'
    },
  ],
  '7': {'7': true},
};

/// Descriptor for `BrainConfigView`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List brainConfigViewDescriptor = $convert.base64Decode(
    'Cg9CcmFpbkNvbmZpZ1ZpZXcSNgoIc2V0dGluZ3MYASABKAsyGi50YXN0ZWNvZGUudWkudjEuSl'
    'NPTlZhbHVlUghzZXR0aW5ncxJHCgdzZWNyZXRzGAIgAygLMi0udGFzdGVjb2RlLnVpLnYxLkJy'
    'YWluQ29uZmlnVmlldy5TZWNyZXRzRW50cnlSB3NlY3JldHMSJQoOc2NoZW1hX3ZlcnNpb24YAy'
    'ABKAVSDXNjaGVtYVZlcnNpb24SGgoId2FybmluZ3MYBCADKAlSCHdhcm5pbmdzEj0KCXByb3Zp'
    'ZGVycxgFIAMoCzIfLnRhc3RlY29kZS51aS52MS5Qcm92aWRlckNob2ljZVIJcHJvdmlkZXJzEk'
    'UKEHJ1bnRpbWVfc2V0dGluZ3MYBiABKAsyGi50YXN0ZWNvZGUudWkudjEuSlNPTlZhbHVlUg9y'
    'dW50aW1lU2V0dGluZ3MaYAoMU2VjcmV0c0VudHJ5EhAKA2tleRgBIAEoCVIDa2V5EjoKBXZhbH'
    'VlGAIgASgLMiQudGFzdGVjb2RlLnVpLnYxLlNldHRpbmdzU2VjcmV0U3RhdGVSBXZhbHVlOgI4'
    'AQ==');

@$core.Deprecated('Use getBrainConfigResponseDescriptor instead')
const GetBrainConfigResponse$json = {
  '1': 'GetBrainConfigResponse',
  '2': [
    {
      '1': 'config',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.BrainConfigView',
      '10': 'config'
    },
  ],
};

/// Descriptor for `GetBrainConfigResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getBrainConfigResponseDescriptor =
    $convert.base64Decode(
        'ChZHZXRCcmFpbkNvbmZpZ1Jlc3BvbnNlEjgKBmNvbmZpZxgBIAEoCzIgLnRhc3RlY29kZS51aS'
        '52MS5CcmFpbkNvbmZpZ1ZpZXdSBmNvbmZpZw==');

@$core.Deprecated('Use getBrainConfigRequestDescriptor instead')
const GetBrainConfigRequest$json = {
  '1': 'GetBrainConfigRequest',
};

/// Descriptor for `GetBrainConfigRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getBrainConfigRequestDescriptor =
    $convert.base64Decode('ChVHZXRCcmFpbkNvbmZpZ1JlcXVlc3Q=');

@$core.Deprecated('Use updateBrainConfigRequestDescriptor instead')
const UpdateBrainConfigRequest$json = {
  '1': 'UpdateBrainConfigRequest',
  '2': [
    {
      '1': 'settings',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.JSONValue',
      '10': 'settings'
    },
    {'1': 'settings_scope', '3': 2, '4': 1, '5': 9, '10': 'settingsScope'},
  ],
};

/// Descriptor for `UpdateBrainConfigRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateBrainConfigRequestDescriptor = $convert.base64Decode(
    'ChhVcGRhdGVCcmFpbkNvbmZpZ1JlcXVlc3QSNgoIc2V0dGluZ3MYASABKAsyGi50YXN0ZWNvZG'
    'UudWkudjEuSlNPTlZhbHVlUghzZXR0aW5ncxIlCg5zZXR0aW5nc19zY29wZRgCIAEoCVINc2V0'
    'dGluZ3NTY29wZQ==');

@$core.Deprecated('Use updateBrainConfigResponseDescriptor instead')
const UpdateBrainConfigResponse$json = {
  '1': 'UpdateBrainConfigResponse',
  '2': [
    {
      '1': 'config',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.BrainConfigView',
      '10': 'config'
    },
  ],
};

/// Descriptor for `UpdateBrainConfigResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List updateBrainConfigResponseDescriptor =
    $convert.base64Decode(
        'ChlVcGRhdGVCcmFpbkNvbmZpZ1Jlc3BvbnNlEjgKBmNvbmZpZxgBIAEoCzIgLnRhc3RlY29kZS'
        '51aS52MS5CcmFpbkNvbmZpZ1ZpZXdSBmNvbmZpZw==');

@$core.Deprecated('Use fetchProviderModelsRequestDescriptor instead')
const FetchProviderModelsRequest$json = {
  '1': 'FetchProviderModelsRequest',
  '2': [
    {'1': 'provider_id', '3': 1, '4': 1, '5': 9, '10': 'providerId'},
    {'1': 'type', '3': 2, '4': 1, '5': 9, '10': 'type'},
    {'1': 'base_url', '3': 3, '4': 1, '5': 9, '10': 'baseUrl'},
    {'1': 'auth', '3': 4, '4': 1, '5': 9, '10': 'auth'},
    {'1': 'api_key', '3': 5, '4': 1, '5': 9, '10': 'apiKey'},
    {'1': 'openai_api', '3': 6, '4': 1, '5': 9, '10': 'openaiApi'},
    {'1': 'oauth_provider', '3': 7, '4': 1, '5': 9, '10': 'oauthProvider'},
    {'1': 'oauth_token_env', '3': 8, '4': 1, '5': 9, '10': 'oauthTokenEnv'},
    {'1': 'oauth_token_path', '3': 9, '4': 1, '5': 9, '10': 'oauthTokenPath'},
    {'1': 'model', '3': 10, '4': 1, '5': 9, '10': 'model'},
  ],
};

/// Descriptor for `FetchProviderModelsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List fetchProviderModelsRequestDescriptor = $convert.base64Decode(
    'ChpGZXRjaFByb3ZpZGVyTW9kZWxzUmVxdWVzdBIfCgtwcm92aWRlcl9pZBgBIAEoCVIKcHJvdm'
    'lkZXJJZBISCgR0eXBlGAIgASgJUgR0eXBlEhkKCGJhc2VfdXJsGAMgASgJUgdiYXNlVXJsEhIK'
    'BGF1dGgYBCABKAlSBGF1dGgSFwoHYXBpX2tleRgFIAEoCVIGYXBpS2V5Eh0KCm9wZW5haV9hcG'
    'kYBiABKAlSCW9wZW5haUFwaRIlCg5vYXV0aF9wcm92aWRlchgHIAEoCVINb2F1dGhQcm92aWRl'
    'chImCg9vYXV0aF90b2tlbl9lbnYYCCABKAlSDW9hdXRoVG9rZW5FbnYSKAoQb2F1dGhfdG9rZW'
    '5fcGF0aBgJIAEoCVIOb2F1dGhUb2tlblBhdGgSFAoFbW9kZWwYCiABKAlSBW1vZGVs');

@$core.Deprecated('Use fetchProviderModelsResponseDescriptor instead')
const FetchProviderModelsResponse$json = {
  '1': 'FetchProviderModelsResponse',
  '2': [
    {'1': 'models', '3': 1, '4': 3, '5': 9, '10': 'models'},
  ],
};

/// Descriptor for `FetchProviderModelsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List fetchProviderModelsResponseDescriptor =
    $convert.base64Decode(
        'ChtGZXRjaFByb3ZpZGVyTW9kZWxzUmVzcG9uc2USFgoGbW9kZWxzGAEgAygJUgZtb2RlbHM=');

@$core.Deprecated('Use switchProviderRequestDescriptor instead')
const SwitchProviderRequest$json = {
  '1': 'SwitchProviderRequest',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'model', '3': 2, '4': 1, '5': 9, '10': 'model'},
    {'1': 'base_url', '3': 3, '4': 1, '5': 9, '10': 'baseUrl'},
  ],
};

/// Descriptor for `SwitchProviderRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List switchProviderRequestDescriptor = $convert.base64Decode(
    'ChVTd2l0Y2hQcm92aWRlclJlcXVlc3QSDgoCaWQYASABKAlSAmlkEhQKBW1vZGVsGAIgASgJUg'
    'Vtb2RlbBIZCghiYXNlX3VybBgDIAEoCVIHYmFzZVVybA==');

@$core.Deprecated('Use switchProviderResponseDescriptor instead')
const SwitchProviderResponse$json = {
  '1': 'SwitchProviderResponse',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'label', '3': 2, '4': 1, '5': 9, '10': 'label'},
    {'1': 'provider', '3': 3, '4': 1, '5': 9, '10': 'provider'},
    {'1': 'model', '3': 4, '4': 1, '5': 9, '10': 'model'},
    {'1': 'base_url', '3': 5, '4': 1, '5': 9, '10': 'baseUrl'},
    {'1': 'auth', '3': 6, '4': 1, '5': 9, '10': 'auth'},
    {'1': 'settings_path', '3': 7, '4': 1, '5': 9, '10': 'settingsPath'},
    {'1': 'context_max', '3': 8, '4': 1, '5': 13, '10': 'contextMax'},
  ],
};

/// Descriptor for `SwitchProviderResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List switchProviderResponseDescriptor = $convert.base64Decode(
    'ChZTd2l0Y2hQcm92aWRlclJlc3BvbnNlEg4KAmlkGAEgASgJUgJpZBIUCgVsYWJlbBgCIAEoCV'
    'IFbGFiZWwSGgoIcHJvdmlkZXIYAyABKAlSCHByb3ZpZGVyEhQKBW1vZGVsGAQgASgJUgVtb2Rl'
    'bBIZCghiYXNlX3VybBgFIAEoCVIHYmFzZVVybBISCgRhdXRoGAYgASgJUgRhdXRoEiMKDXNldH'
    'RpbmdzX3BhdGgYByABKAlSDHNldHRpbmdzUGF0aBIfCgtjb250ZXh0X21heBgIIAEoDVIKY29u'
    'dGV4dE1heA==');
