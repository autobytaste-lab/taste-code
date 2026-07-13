// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// This is a generated file - do not edit.
//
// Generated from proto/tastecode/ui/v1/turn.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use turnAttachmentDescriptor instead')
const TurnAttachment$json = {
  '1': 'TurnAttachment',
  '2': [
    {'1': 'type', '3': 1, '4': 1, '5': 9, '10': 'type'},
    {'1': 'path', '3': 2, '4': 1, '5': 9, '10': 'path'},
    {'1': 'name', '3': 3, '4': 1, '5': 9, '10': 'name'},
    {'1': 'is_image', '3': 4, '4': 1, '5': 8, '10': 'isImage'},
    {'1': 'temporary', '3': 5, '4': 1, '5': 8, '10': 'temporary'},
    {'1': 'id', '3': 6, '4': 1, '5': 9, '10': 'id'},
    {'1': 'version', '3': 7, '4': 1, '5': 9, '10': 'version'},
    {'1': 'kind', '3': 8, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'description', '3': 9, '4': 1, '5': 9, '10': 'description'},
    {'1': 'icon', '3': 10, '4': 1, '5': 9, '10': 'icon'},
    {'1': 'enabled', '3': 11, '4': 1, '5': 8, '10': 'enabled'},
  ],
};

/// Descriptor for `TurnAttachment`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnAttachmentDescriptor = $convert.base64Decode(
    'Cg5UdXJuQXR0YWNobWVudBISCgR0eXBlGAEgASgJUgR0eXBlEhIKBHBhdGgYAiABKAlSBHBhdG'
    'gSEgoEbmFtZRgDIAEoCVIEbmFtZRIZCghpc19pbWFnZRgEIAEoCFIHaXNJbWFnZRIcCgl0ZW1w'
    'b3JhcnkYBSABKAhSCXRlbXBvcmFyeRIOCgJpZBgGIAEoCVICaWQSGAoHdmVyc2lvbhgHIAEoCV'
    'IHdmVyc2lvbhISCgRraW5kGAggASgJUgRraW5kEiAKC2Rlc2NyaXB0aW9uGAkgASgJUgtkZXNj'
    'cmlwdGlvbhISCgRpY29uGAogASgJUgRpY29uEhgKB2VuYWJsZWQYCyABKAhSB2VuYWJsZWQ=');

@$core.Deprecated('Use submitTurnRequestDescriptor instead')
const SubmitTurnRequest$json = {
  '1': 'SubmitTurnRequest',
  '2': [
    {'1': 'input', '3': 1, '4': 1, '5': 9, '10': 'input'},
    {'1': 'chat_id', '3': 2, '4': 1, '5': 9, '10': 'chatId'},
    {'1': 'workspace_root', '3': 3, '4': 1, '5': 9, '10': 'workspaceRoot'},
    {
      '1': 'model_route',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatModelRoute',
      '10': 'modelRoute'
    },
    {
      '1': 'attachments',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnAttachment',
      '10': 'attachments'
    },
    {'1': 'turn_economy_mode', '3': 6, '4': 1, '5': 9, '10': 'turnEconomyMode'},
    {'1': 'turn_mode', '3': 7, '4': 1, '5': 9, '10': 'turnMode'},
    {'1': 'steer_prompt', '3': 8, '4': 1, '5': 9, '10': 'steerPrompt'},
    {
      '1': 'dangerously_disable_sandbox',
      '3': 9,
      '4': 1,
      '5': 8,
      '10': 'dangerouslyDisableSandbox'
    },
    {'1': 'resume', '3': 10, '4': 1, '5': 8, '10': 'resume'},
    {'1': 'after_seq', '3': 11, '4': 1, '5': 3, '10': 'afterSeq'},
  ],
};

/// Descriptor for `SubmitTurnRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List submitTurnRequestDescriptor = $convert.base64Decode(
    'ChFTdWJtaXRUdXJuUmVxdWVzdBIUCgVpbnB1dBgBIAEoCVIFaW5wdXQSFwoHY2hhdF9pZBgCIA'
    'EoCVIGY2hhdElkEiUKDndvcmtzcGFjZV9yb290GAMgASgJUg13b3Jrc3BhY2VSb290EkAKC21v'
    'ZGVsX3JvdXRlGAQgASgLMh8udGFzdGVjb2RlLnVpLnYxLkNoYXRNb2RlbFJvdXRlUgptb2RlbF'
    'JvdXRlEkEKC2F0dGFjaG1lbnRzGAUgAygLMh8udGFzdGVjb2RlLnVpLnYxLlR1cm5BdHRhY2ht'
    'ZW50UgthdHRhY2htZW50cxIqChF0dXJuX2Vjb25vbXlfbW9kZRgGIAEoCVIPdHVybkVjb25vbX'
    'lNb2RlEhsKCXR1cm5fbW9kZRgHIAEoCVIIdHVybk1vZGUSIQoMc3RlZXJfcHJvbXB0GAggASgJ'
    'UgtzdGVlclByb21wdBI+ChtkYW5nZXJvdXNseV9kaXNhYmxlX3NhbmRib3gYCSABKAhSGWRhbm'
    'dlcm91c2x5RGlzYWJsZVNhbmRib3gSFgoGcmVzdW1lGAogASgIUgZyZXN1bWUSGwoJYWZ0ZXJf'
    'c2VxGAsgASgDUghhZnRlclNlcQ==');

@$core.Deprecated('Use stopTurnRequestDescriptor instead')
const StopTurnRequest$json = {
  '1': 'StopTurnRequest',
  '2': [
    {'1': 'chat_id', '3': 1, '4': 1, '5': 9, '10': 'chatId'},
    {'1': 'workspace_root', '3': 2, '4': 1, '5': 9, '10': 'workspaceRoot'},
  ],
};

/// Descriptor for `StopTurnRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stopTurnRequestDescriptor = $convert.base64Decode(
    'Cg9TdG9wVHVyblJlcXVlc3QSFwoHY2hhdF9pZBgBIAEoCVIGY2hhdElkEiUKDndvcmtzcGFjZV'
    '9yb290GAIgASgJUg13b3Jrc3BhY2VSb290');

@$core.Deprecated('Use stopTurnResponseDescriptor instead')
const StopTurnResponse$json = {
  '1': 'StopTurnResponse',
  '2': [
    {'1': 'stopped', '3': 1, '4': 1, '5': 8, '10': 'stopped'},
  ],
};

/// Descriptor for `StopTurnResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List stopTurnResponseDescriptor = $convert.base64Decode(
    'ChBTdG9wVHVyblJlc3BvbnNlEhgKB3N0b3BwZWQYASABKAhSB3N0b3BwZWQ=');

@$core.Deprecated('Use turnToolDescriptor instead')
const TurnTool$json = {
  '1': 'TurnTool',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
    {'1': 'input', '3': 3, '4': 1, '5': 9, '10': 'input'},
    {'1': 'output', '3': 4, '4': 1, '5': 9, '10': 'output'},
    {'1': 'image_paths', '3': 5, '4': 3, '5': 9, '10': 'imagePaths'},
    {'1': 'image_urls', '3': 6, '4': 3, '5': 9, '10': 'imageUrls'},
    {'1': 'is_error', '3': 7, '4': 1, '5': 8, '10': 'isError'},
    {'1': 'running', '3': 8, '4': 1, '5': 8, '10': 'running'},
  ],
};

/// Descriptor for `TurnTool`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnToolDescriptor = $convert.base64Decode(
    'CghUdXJuVG9vbBIOCgJpZBgBIAEoCVICaWQSEgoEbmFtZRgCIAEoCVIEbmFtZRIUCgVpbnB1dB'
    'gDIAEoCVIFaW5wdXQSFgoGb3V0cHV0GAQgASgJUgZvdXRwdXQSHwoLaW1hZ2VfcGF0aHMYBSAD'
    'KAlSCmltYWdlUGF0aHMSHQoKaW1hZ2VfdXJscxgGIAMoCVIJaW1hZ2VVcmxzEhkKCGlzX2Vycm'
    '9yGAcgASgIUgdpc0Vycm9yEhgKB3J1bm5pbmcYCCABKAhSB3J1bm5pbmc=');

@$core.Deprecated('Use turnAskDescriptor instead')
const TurnAsk$json = {
  '1': 'TurnAsk',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'question', '3': 2, '4': 1, '5': 9, '10': 'question'},
    {'1': 'options', '3': 3, '4': 3, '5': 9, '10': 'options'},
    {'1': 'multiple', '3': 4, '4': 1, '5': 8, '10': 'multiple'},
  ],
};

/// Descriptor for `TurnAsk`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnAskDescriptor = $convert.base64Decode(
    'CgdUdXJuQXNrEg4KAmlkGAEgASgJUgJpZBIaCghxdWVzdGlvbhgCIAEoCVIIcXVlc3Rpb24SGA'
    'oHb3B0aW9ucxgDIAMoCVIHb3B0aW9ucxIaCghtdWx0aXBsZRgEIAEoCFIIbXVsdGlwbGU=');

@$core.Deprecated('Use turnContextDescriptor instead')
const TurnContext$json = {
  '1': 'TurnContext',
  '2': [
    {'1': 'used', '3': 1, '4': 1, '5': 13, '10': 'used'},
    {'1': 'max', '3': 2, '4': 1, '5': 13, '10': 'max'},
    {'1': 'raw_used', '3': 3, '4': 1, '5': 13, '10': 'rawUsed'},
    {'1': 'over_limit', '3': 4, '4': 1, '5': 8, '10': 'overLimit'},
  ],
};

/// Descriptor for `TurnContext`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnContextDescriptor = $convert.base64Decode(
    'CgtUdXJuQ29udGV4dBISCgR1c2VkGAEgASgNUgR1c2VkEhAKA21heBgCIAEoDVIDbWF4EhkKCH'
    'Jhd191c2VkGAMgASgNUgdyYXdVc2VkEh0KCm92ZXJfbGltaXQYBCABKAhSCW92ZXJMaW1pdA==');

@$core.Deprecated('Use turnTokenSpeedDescriptor instead')
const TurnTokenSpeed$json = {
  '1': 'TurnTokenSpeed',
  '2': [
    {'1': 'output_tokens', '3': 1, '4': 1, '5': 13, '10': 'outputTokens'},
    {'1': 'tokens_per_second', '3': 2, '4': 1, '5': 1, '10': 'tokensPerSecond'},
    {
      '1': 'prompt_processing_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'promptProcessingMs'
    },
    {
      '1': 'time_to_first_token_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'timeToFirstTokenMs'
    },
    {'1': 'decode_ms', '3': 5, '4': 1, '5': 3, '10': 'decodeMs'},
  ],
};

/// Descriptor for `TurnTokenSpeed`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnTokenSpeedDescriptor = $convert.base64Decode(
    'Cg5UdXJuVG9rZW5TcGVlZBIjCg1vdXRwdXRfdG9rZW5zGAEgASgNUgxvdXRwdXRUb2tlbnMSKg'
    'oRdG9rZW5zX3Blcl9zZWNvbmQYAiABKAFSD3Rva2Vuc1BlclNlY29uZBIwChRwcm9tcHRfcHJv'
    'Y2Vzc2luZ19tcxgDIAEoA1IScHJvbXB0UHJvY2Vzc2luZ01zEjIKFnRpbWVfdG9fZmlyc3RfdG'
    '9rZW5fbXMYBCABKANSEnRpbWVUb0ZpcnN0VG9rZW5NcxIbCglkZWNvZGVfbXMYBSABKANSCGRl'
    'Y29kZU1z');

@$core.Deprecated('Use turnCompactionDescriptor instead')
const TurnCompaction$json = {
  '1': 'TurnCompaction',
  '2': [
    {'1': 'reason', '3': 1, '4': 1, '5': 9, '10': 'reason'},
    {'1': 'task_kind', '3': 2, '4': 1, '5': 9, '10': 'taskKind'},
    {'1': 'backup_id', '3': 3, '4': 1, '5': 9, '10': 'backupId'},
    {
      '1': 'removed_message_count',
      '3': 4,
      '4': 1,
      '5': 5,
      '10': 'removedMessageCount'
    },
    {'1': 'before_tokens', '3': 5, '4': 1, '5': 5, '10': 'beforeTokens'},
    {'1': 'after_tokens', '3': 6, '4': 1, '5': 5, '10': 'afterTokens'},
  ],
};

/// Descriptor for `TurnCompaction`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnCompactionDescriptor = $convert.base64Decode(
    'Cg5UdXJuQ29tcGFjdGlvbhIWCgZyZWFzb24YASABKAlSBnJlYXNvbhIbCgl0YXNrX2tpbmQYAi'
    'ABKAlSCHRhc2tLaW5kEhsKCWJhY2t1cF9pZBgDIAEoCVIIYmFja3VwSWQSMgoVcmVtb3ZlZF9t'
    'ZXNzYWdlX2NvdW50GAQgASgFUhNyZW1vdmVkTWVzc2FnZUNvdW50EiMKDWJlZm9yZV90b2tlbn'
    'MYBSABKAVSDGJlZm9yZVRva2VucxIhCgxhZnRlcl90b2tlbnMYBiABKAVSC2FmdGVyVG9rZW5z');

@$core.Deprecated('Use turnProviderDescriptor instead')
const TurnProvider$json = {
  '1': 'TurnProvider',
  '2': [
    {'1': 'model', '3': 1, '4': 1, '5': 9, '10': 'model'},
    {'1': 'provider', '3': 2, '4': 1, '5': 9, '10': 'provider'},
    {'1': 'provider_health', '3': 3, '4': 1, '5': 9, '10': 'providerHealth'},
    {'1': 'provider_error', '3': 4, '4': 1, '5': 9, '10': 'providerError'},
    {'1': 'context_max', '3': 5, '4': 1, '5': 13, '10': 'contextMax'},
  ],
};

/// Descriptor for `TurnProvider`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List turnProviderDescriptor = $convert.base64Decode(
    'CgxUdXJuUHJvdmlkZXISFAoFbW9kZWwYASABKAlSBW1vZGVsEhoKCHByb3ZpZGVyGAIgASgJUg'
    'hwcm92aWRlchInCg9wcm92aWRlcl9oZWFsdGgYAyABKAlSDnByb3ZpZGVySGVhbHRoEiUKDnBy'
    'b3ZpZGVyX2Vycm9yGAQgASgJUg1wcm92aWRlckVycm9yEh8KC2NvbnRleHRfbWF4GAUgASgNUg'
    'pjb250ZXh0TWF4');

@$core.Deprecated('Use submitTurnResponseDescriptor instead')
const SubmitTurnResponse$json = {
  '1': 'SubmitTurnResponse',
  '2': [
    {'1': 'seq', '3': 1, '4': 1, '5': 3, '10': 'seq'},
    {'1': 'type', '3': 2, '4': 1, '5': 9, '10': 'type'},
    {'1': 'text', '3': 3, '4': 1, '5': 9, '10': 'text'},
    {'1': 'reasoning', '3': 4, '4': 1, '5': 9, '10': 'reasoning'},
    {'1': 'status', '3': 5, '4': 1, '5': 9, '10': 'status'},
    {'1': 'finish_reason', '3': 6, '4': 1, '5': 9, '10': 'finishReason'},
    {
      '1': 'tool',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnTool',
      '10': 'tool'
    },
    {
      '1': 'ask',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnAsk',
      '10': 'ask'
    },
    {
      '1': 'context',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnContext',
      '10': 'context'
    },
    {
      '1': 'token_speed',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnTokenSpeed',
      '10': 'tokenSpeed'
    },
    {
      '1': 'compaction',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnCompaction',
      '10': 'compaction'
    },
    {
      '1': 'provider',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.TurnProvider',
      '10': 'provider'
    },
    {'1': 'result_json', '3': 13, '4': 1, '5': 9, '10': 'resultJson'},
    {'1': 'workforce_json', '3': 14, '4': 1, '5': 9, '10': 'workforceJson'},
    {'1': 'autobytaste_json', '3': 15, '4': 1, '5': 9, '10': 'autobytasteJson'},
    {'1': 'ui_errors_json', '3': 16, '4': 1, '5': 9, '10': 'uiErrorsJson'},
    {'1': 'error', '3': 17, '4': 1, '5': 9, '10': 'error'},
    {'1': 'duration_ms', '3': 18, '4': 1, '5': 3, '10': 'durationMs'},
  ],
};

/// Descriptor for `SubmitTurnResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List submitTurnResponseDescriptor = $convert.base64Decode(
    'ChJTdWJtaXRUdXJuUmVzcG9uc2USEAoDc2VxGAEgASgDUgNzZXESEgoEdHlwZRgCIAEoCVIEdH'
    'lwZRISCgR0ZXh0GAMgASgJUgR0ZXh0EhwKCXJlYXNvbmluZxgEIAEoCVIJcmVhc29uaW5nEhYK'
    'BnN0YXR1cxgFIAEoCVIGc3RhdHVzEiMKDWZpbmlzaF9yZWFzb24YBiABKAlSDGZpbmlzaFJlYX'
    'NvbhItCgR0b29sGAcgASgLMhkudGFzdGVjb2RlLnVpLnYxLlR1cm5Ub29sUgR0b29sEioKA2Fz'
    'axgIIAEoCzIYLnRhc3RlY29kZS51aS52MS5UdXJuQXNrUgNhc2sSNgoHY29udGV4dBgJIAEoCz'
    'IcLnRhc3RlY29kZS51aS52MS5UdXJuQ29udGV4dFIHY29udGV4dBJACgt0b2tlbl9zcGVlZBgK'
    'IAEoCzIfLnRhc3RlY29kZS51aS52MS5UdXJuVG9rZW5TcGVlZFIKdG9rZW5TcGVlZBI/Cgpjb2'
    '1wYWN0aW9uGAsgASgLMh8udGFzdGVjb2RlLnVpLnYxLlR1cm5Db21wYWN0aW9uUgpjb21wYWN0'
    'aW9uEjkKCHByb3ZpZGVyGAwgASgLMh0udGFzdGVjb2RlLnVpLnYxLlR1cm5Qcm92aWRlclIIcH'
    'JvdmlkZXISHwoLcmVzdWx0X2pzb24YDSABKAlSCnJlc3VsdEpzb24SJQoOd29ya2ZvcmNlX2pz'
    'b24YDiABKAlSDXdvcmtmb3JjZUpzb24SKQoQYXV0b2J5dGFzdGVfanNvbhgPIAEoCVIPYXV0b2'
    'J5dGFzdGVKc29uEiQKDnVpX2Vycm9yc19qc29uGBAgASgJUgx1aUVycm9yc0pzb24SFAoFZXJy'
    'b3IYESABKAlSBWVycm9yEh8KC2R1cmF0aW9uX21zGBIgASgDUgpkdXJhdGlvbk1z');
