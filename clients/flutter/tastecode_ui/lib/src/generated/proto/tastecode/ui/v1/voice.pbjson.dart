// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// This is a generated file - do not edit.
//
// Generated from proto/tastecode/ui/v1/voice.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use voiceAudioFormatDescriptor instead')
const VoiceAudioFormat$json = {
  '1': 'VoiceAudioFormat',
  '2': [
    {'1': 'encoding', '3': 1, '4': 1, '5': 9, '10': 'encoding'},
    {'1': 'sample_rate', '3': 2, '4': 1, '5': 5, '10': 'sampleRate'},
    {'1': 'channels', '3': 3, '4': 1, '5': 5, '10': 'channels'},
  ],
};

/// Descriptor for `VoiceAudioFormat`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List voiceAudioFormatDescriptor = $convert.base64Decode(
    'ChBWb2ljZUF1ZGlvRm9ybWF0EhoKCGVuY29kaW5nGAEgASgJUghlbmNvZGluZxIfCgtzYW1wbG'
    'VfcmF0ZRgCIAEoBVIKc2FtcGxlUmF0ZRIaCghjaGFubmVscxgDIAEoBVIIY2hhbm5lbHM=');

@$core.Deprecated('Use realtimeVoiceClientMessageDescriptor instead')
const RealtimeVoiceClientMessage$json = {
  '1': 'RealtimeVoiceClientMessage',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'session_id', '3': 2, '4': 1, '5': 9, '10': 'sessionId'},
    {'1': 'conversation_id', '3': 3, '4': 1, '5': 9, '10': 'conversationId'},
    {'1': 'workspace_root', '3': 4, '4': 1, '5': 9, '10': 'workspaceRoot'},
    {'1': 'audio', '3': 5, '4': 1, '5': 12, '10': 'audio'},
    {
      '1': 'audio_format',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.VoiceAudioFormat',
      '10': 'audioFormat'
    },
    {'1': 'text', '3': 7, '4': 1, '5': 9, '10': 'text'},
  ],
};

/// Descriptor for `RealtimeVoiceClientMessage`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List realtimeVoiceClientMessageDescriptor = $convert.base64Decode(
    'ChpSZWFsdGltZVZvaWNlQ2xpZW50TWVzc2FnZRISCgRraW5kGAEgASgJUgRraW5kEh0KCnNlc3'
    'Npb25faWQYAiABKAlSCXNlc3Npb25JZBInCg9jb252ZXJzYXRpb25faWQYAyABKAlSDmNvbnZl'
    'cnNhdGlvbklkEiUKDndvcmtzcGFjZV9yb290GAQgASgJUg13b3Jrc3BhY2VSb290EhQKBWF1ZG'
    'lvGAUgASgMUgVhdWRpbxJECgxhdWRpb19mb3JtYXQYBiABKAsyIS50YXN0ZWNvZGUudWkudjEu'
    'Vm9pY2VBdWRpb0Zvcm1hdFILYXVkaW9Gb3JtYXQSEgoEdGV4dBgHIAEoCVIEdGV4dA==');

@$core.Deprecated('Use realtimeVoiceEventDescriptor instead')
const RealtimeVoiceEvent$json = {
  '1': 'RealtimeVoiceEvent',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'session_id', '3': 2, '4': 1, '5': 9, '10': 'sessionId'},
    {'1': 'conversation_id', '3': 3, '4': 1, '5': 9, '10': 'conversationId'},
    {'1': 'state', '3': 4, '4': 1, '5': 9, '10': 'state'},
    {'1': 'text', '3': 5, '4': 1, '5': 9, '10': 'text'},
    {'1': 'audio', '3': 6, '4': 1, '5': 12, '10': 'audio'},
    {
      '1': 'audio_format',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.VoiceAudioFormat',
      '10': 'audioFormat'
    },
    {'1': 'final', '3': 8, '4': 1, '5': 8, '10': 'final'},
    {'1': 'error', '3': 9, '4': 1, '5': 9, '10': 'error'},
  ],
};

/// Descriptor for `RealtimeVoiceEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List realtimeVoiceEventDescriptor = $convert.base64Decode(
    'ChJSZWFsdGltZVZvaWNlRXZlbnQSEgoEa2luZBgBIAEoCVIEa2luZBIdCgpzZXNzaW9uX2lkGA'
    'IgASgJUglzZXNzaW9uSWQSJwoPY29udmVyc2F0aW9uX2lkGAMgASgJUg5jb252ZXJzYXRpb25J'
    'ZBIUCgVzdGF0ZRgEIAEoCVIFc3RhdGUSEgoEdGV4dBgFIAEoCVIEdGV4dBIUCgVhdWRpbxgGIA'
    'EoDFIFYXVkaW8SRAoMYXVkaW9fZm9ybWF0GAcgASgLMiEudGFzdGVjb2RlLnVpLnYxLlZvaWNl'
    'QXVkaW9Gb3JtYXRSC2F1ZGlvRm9ybWF0EhQKBWZpbmFsGAggASgIUgVmaW5hbBIUCgVlcnJvch'
    'gJIAEoCVIFZXJyb3I=');
