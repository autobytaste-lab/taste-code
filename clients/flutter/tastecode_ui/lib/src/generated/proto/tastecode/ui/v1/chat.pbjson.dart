// This is a generated file - do not edit.
//
// Generated from proto/tastecode/ui/v1/chat.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use chatModelRouteDescriptor instead')
const ChatModelRoute$json = {
  '1': 'ChatModelRoute',
  '2': [
    {'1': 'provider_id', '3': 1, '4': 1, '5': 9, '10': 'providerId'},
    {'1': 'provider_label', '3': 2, '4': 1, '5': 9, '10': 'providerLabel'},
    {'1': 'model', '3': 3, '4': 1, '5': 9, '10': 'model'},
    {'1': 'base_url', '3': 4, '4': 1, '5': 9, '10': 'baseUrl'},
    {'1': 'model_profile_id', '3': 5, '4': 1, '5': 9, '10': 'modelProfileId'},
  ],
};

/// Descriptor for `ChatModelRoute`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List chatModelRouteDescriptor = $convert.base64Decode(
    'Cg5DaGF0TW9kZWxSb3V0ZRIfCgtwcm92aWRlcl9pZBgBIAEoCVIKcHJvdmlkZXJJZBIlCg5wcm'
    '92aWRlcl9sYWJlbBgCIAEoCVINcHJvdmlkZXJMYWJlbBIUCgVtb2RlbBgDIAEoCVIFbW9kZWwS'
    'GQoIYmFzZV91cmwYBCABKAlSB2Jhc2VVcmwSKAoQbW9kZWxfcHJvZmlsZV9pZBgFIAEoCVIObW'
    '9kZWxQcm9maWxlSWQ=');

@$core.Deprecated('Use chatHistoryRowDescriptor instead')
const ChatHistoryRow$json = {
  '1': 'ChatHistoryRow',
  '2': [
    {'1': 'chat_id', '3': 1, '4': 1, '5': 9, '10': 'chatId'},
    {'1': 'session_group_id', '3': 2, '4': 1, '5': 9, '10': 'sessionGroupId'},
    {'1': 'title', '3': 3, '4': 1, '5': 9, '10': 'title'},
    {'1': 'preview', '3': 4, '4': 1, '5': 9, '10': 'preview'},
    {'1': 'created_at', '3': 5, '4': 1, '5': 9, '10': 'createdAt'},
    {'1': 'updated', '3': 6, '4': 1, '5': 9, '10': 'updated'},
    {'1': 'turn_count', '3': 7, '4': 1, '5': 5, '10': 'turnCount'},
    {'1': 'user_count', '3': 8, '4': 1, '5': 5, '10': 'userCount'},
    {'1': 'assistant_count', '3': 9, '4': 1, '5': 5, '10': 'assistantCount'},
    {'1': 'message_count', '3': 10, '4': 1, '5': 5, '10': 'messageCount'},
    {'1': 'active', '3': 11, '4': 1, '5': 8, '10': 'active'},
    {'1': 'running', '3': 12, '4': 1, '5': 8, '10': 'running'},
    {'1': 'status', '3': 13, '4': 1, '5': 9, '10': 'status'},
    {
      '1': 'model_route',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatModelRoute',
      '10': 'modelRoute'
    },
  ],
};

/// Descriptor for `ChatHistoryRow`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List chatHistoryRowDescriptor = $convert.base64Decode(
    'Cg5DaGF0SGlzdG9yeVJvdxIXCgdjaGF0X2lkGAEgASgJUgZjaGF0SWQSKAoQc2Vzc2lvbl9ncm'
    '91cF9pZBgCIAEoCVIOc2Vzc2lvbkdyb3VwSWQSFAoFdGl0bGUYAyABKAlSBXRpdGxlEhgKB3By'
    'ZXZpZXcYBCABKAlSB3ByZXZpZXcSHQoKY3JlYXRlZF9hdBgFIAEoCVIJY3JlYXRlZEF0EhgKB3'
    'VwZGF0ZWQYBiABKAlSB3VwZGF0ZWQSHQoKdHVybl9jb3VudBgHIAEoBVIJdHVybkNvdW50Eh0K'
    'CnVzZXJfY291bnQYCCABKAVSCXVzZXJDb3VudBInCg9hc3Npc3RhbnRfY291bnQYCSABKAVSDm'
    'Fzc2lzdGFudENvdW50EiMKDW1lc3NhZ2VfY291bnQYCiABKAVSDG1lc3NhZ2VDb3VudBIWCgZh'
    'Y3RpdmUYCyABKAhSBmFjdGl2ZRIYCgdydW5uaW5nGAwgASgIUgdydW5uaW5nEhYKBnN0YXR1cx'
    'gNIAEoCVIGc3RhdHVzEkAKC21vZGVsX3JvdXRlGA4gASgLMh8udGFzdGVjb2RlLnVpLnYxLkNo'
    'YXRNb2RlbFJvdXRlUgptb2RlbFJvdXRl');

@$core.Deprecated('Use chatMessageDescriptor instead')
const ChatMessage$json = {
  '1': 'ChatMessage',
  '2': [
    {'1': 'role', '3': 1, '4': 1, '5': 9, '10': 'role'},
    {'1': 'text', '3': 2, '4': 1, '5': 9, '10': 'text'},
    {'1': 'created_at', '3': 3, '4': 1, '5': 9, '10': 'createdAt'},
    {'1': 'reasoning', '3': 4, '4': 1, '5': 9, '10': 'reasoning'},
    {
      '1': 'conversation_display_mode',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'conversationDisplayMode'
    },
    {'1': 'elements_json', '3': 6, '4': 1, '5': 9, '10': 'elementsJson'},
    {'1': 'tools_json', '3': 7, '4': 1, '5': 9, '10': 'toolsJson'},
    {'1': 'attachments_json', '3': 8, '4': 1, '5': 9, '10': 'attachmentsJson'},
    {'1': 'id', '3': 9, '4': 1, '5': 9, '10': 'id'},
    {'1': 'seq', '3': 10, '4': 1, '5': 3, '10': 'seq'},
  ],
};

/// Descriptor for `ChatMessage`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List chatMessageDescriptor = $convert.base64Decode(
    'CgtDaGF0TWVzc2FnZRISCgRyb2xlGAEgASgJUgRyb2xlEhIKBHRleHQYAiABKAlSBHRleHQSHQ'
    'oKY3JlYXRlZF9hdBgDIAEoCVIJY3JlYXRlZEF0EhwKCXJlYXNvbmluZxgEIAEoCVIJcmVhc29u'
    'aW5nEjoKGWNvbnZlcnNhdGlvbl9kaXNwbGF5X21vZGUYBSABKAlSF2NvbnZlcnNhdGlvbkRpc3'
    'BsYXlNb2RlEiMKDWVsZW1lbnRzX2pzb24YBiABKAlSDGVsZW1lbnRzSnNvbhIdCgp0b29sc19q'
    'c29uGAcgASgJUgl0b29sc0pzb24SKQoQYXR0YWNobWVudHNfanNvbhgIIAEoCVIPYXR0YWNobW'
    'VudHNKc29uEg4KAmlkGAkgASgJUgJpZBIQCgNzZXEYCiABKANSA3NlcQ==');

@$core.Deprecated('Use chatConversationDescriptor instead')
const ChatConversation$json = {
  '1': 'ChatConversation',
  '2': [
    {'1': 'chat_id', '3': 1, '4': 1, '5': 9, '10': 'chatId'},
    {'1': 'session_group_id', '3': 2, '4': 1, '5': 9, '10': 'sessionGroupId'},
    {'1': 'title', '3': 3, '4': 1, '5': 9, '10': 'title'},
    {
      '1': 'messages',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatMessage',
      '10': 'messages'
    },
    {
      '1': 'model_route',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatModelRoute',
      '10': 'modelRoute'
    },
    {'1': 'loaded_through', '3': 6, '4': 1, '5': 9, '10': 'loadedThrough'},
    {
      '1': 'loaded_through_seq',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'loadedThroughSeq'
    },
    {'1': 'error', '3': 8, '4': 1, '5': 9, '10': 'error'},
    {
      '1': 'display_window_from',
      '3': 9,
      '4': 1,
      '5': 5,
      '10': 'displayWindowFrom'
    },
    {
      '1': 'display_window_to',
      '3': 10,
      '4': 1,
      '5': 5,
      '10': 'displayWindowTo'
    },
    {'1': 'total_messages', '3': 11, '4': 1, '5': 5, '10': 'totalMessages'},
    {'1': 'has_more_before', '3': 12, '4': 1, '5': 8, '10': 'hasMoreBefore'},
    {'1': 'running', '3': 13, '4': 1, '5': 8, '10': 'running'},
    {
      '1': 'active_turn_start_seq',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'activeTurnStartSeq'
    },
    {
      '1': 'active_turn_last_seq',
      '3': 15,
      '4': 1,
      '5': 3,
      '10': 'activeTurnLastSeq'
    },
  ],
};

/// Descriptor for `ChatConversation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List chatConversationDescriptor = $convert.base64Decode(
    'ChBDaGF0Q29udmVyc2F0aW9uEhcKB2NoYXRfaWQYASABKAlSBmNoYXRJZBIoChBzZXNzaW9uX2'
    'dyb3VwX2lkGAIgASgJUg5zZXNzaW9uR3JvdXBJZBIUCgV0aXRsZRgDIAEoCVIFdGl0bGUSOAoI'
    'bWVzc2FnZXMYBCADKAsyHC50YXN0ZWNvZGUudWkudjEuQ2hhdE1lc3NhZ2VSCG1lc3NhZ2VzEk'
    'AKC21vZGVsX3JvdXRlGAUgASgLMh8udGFzdGVjb2RlLnVpLnYxLkNoYXRNb2RlbFJvdXRlUgpt'
    'b2RlbFJvdXRlEiUKDmxvYWRlZF90aHJvdWdoGAYgASgJUg1sb2FkZWRUaHJvdWdoEiwKEmxvYW'
    'RlZF90aHJvdWdoX3NlcRgHIAEoA1IQbG9hZGVkVGhyb3VnaFNlcRIUCgVlcnJvchgIIAEoCVIF'
    'ZXJyb3ISLgoTZGlzcGxheV93aW5kb3dfZnJvbRgJIAEoBVIRZGlzcGxheVdpbmRvd0Zyb20SKg'
    'oRZGlzcGxheV93aW5kb3dfdG8YCiABKAVSD2Rpc3BsYXlXaW5kb3dUbxIlCg50b3RhbF9tZXNz'
    'YWdlcxgLIAEoBVINdG90YWxNZXNzYWdlcxImCg9oYXNfbW9yZV9iZWZvcmUYDCABKAhSDWhhc0'
    '1vcmVCZWZvcmUSGAoHcnVubmluZxgNIAEoCFIHcnVubmluZxIxChVhY3RpdmVfdHVybl9zdGFy'
    'dF9zZXEYDiABKANSEmFjdGl2ZVR1cm5TdGFydFNlcRIvChRhY3RpdmVfdHVybl9sYXN0X3NlcR'
    'gPIAEoA1IRYWN0aXZlVHVybkxhc3RTZXE=');

@$core.Deprecated('Use getChatResponseDescriptor instead')
const GetChatResponse$json = {
  '1': 'GetChatResponse',
  '2': [
    {
      '1': 'conversation',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatConversation',
      '10': 'conversation'
    },
  ],
};

/// Descriptor for `GetChatResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getChatResponseDescriptor = $convert.base64Decode(
    'Cg9HZXRDaGF0UmVzcG9uc2USRQoMY29udmVyc2F0aW9uGAEgASgLMiEudGFzdGVjb2RlLnVpLn'
    'YxLkNoYXRDb252ZXJzYXRpb25SDGNvbnZlcnNhdGlvbg==');

@$core.Deprecated('Use listChatHistoryRequestDescriptor instead')
const ListChatHistoryRequest$json = {
  '1': 'ListChatHistoryRequest',
  '2': [
    {'1': 'workspace_root', '3': 1, '4': 1, '5': 9, '10': 'workspaceRoot'},
    {'1': 'limit', '3': 2, '4': 1, '5': 5, '10': 'limit'},
  ],
};

/// Descriptor for `ListChatHistoryRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listChatHistoryRequestDescriptor =
    $convert.base64Decode(
        'ChZMaXN0Q2hhdEhpc3RvcnlSZXF1ZXN0EiUKDndvcmtzcGFjZV9yb290GAEgASgJUg13b3Jrc3'
        'BhY2VSb290EhQKBWxpbWl0GAIgASgFUgVsaW1pdA==');

@$core.Deprecated('Use listChatHistoryResponseDescriptor instead')
const ListChatHistoryResponse$json = {
  '1': 'ListChatHistoryResponse',
  '2': [
    {
      '1': 'history',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatHistoryRow',
      '10': 'history'
    },
  ],
};

/// Descriptor for `ListChatHistoryResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listChatHistoryResponseDescriptor =
    $convert.base64Decode(
        'ChdMaXN0Q2hhdEhpc3RvcnlSZXNwb25zZRI5CgdoaXN0b3J5GAEgAygLMh8udGFzdGVjb2RlLn'
        'VpLnYxLkNoYXRIaXN0b3J5Um93UgdoaXN0b3J5');

@$core.Deprecated('Use getChatRequestDescriptor instead')
const GetChatRequest$json = {
  '1': 'GetChatRequest',
  '2': [
    {'1': 'chat_id', '3': 1, '4': 1, '5': 9, '10': 'chatId'},
    {'1': 'workspace_root', '3': 2, '4': 1, '5': 9, '10': 'workspaceRoot'},
    {'1': 'full', '3': 3, '4': 1, '5': 8, '10': 'full'},
  ],
};

/// Descriptor for `GetChatRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List getChatRequestDescriptor = $convert.base64Decode(
    'Cg5HZXRDaGF0UmVxdWVzdBIXCgdjaGF0X2lkGAEgASgJUgZjaGF0SWQSJQoOd29ya3NwYWNlX3'
    'Jvb3QYAiABKAlSDXdvcmtzcGFjZVJvb3QSEgoEZnVsbBgDIAEoCFIEZnVsbA==');

@$core.Deprecated('Use archiveChatRequestDescriptor instead')
const ArchiveChatRequest$json = {
  '1': 'ArchiveChatRequest',
  '2': [
    {'1': 'chat_id', '3': 1, '4': 1, '5': 9, '10': 'chatId'},
    {'1': 'workspace_root', '3': 2, '4': 1, '5': 9, '10': 'workspaceRoot'},
  ],
};

/// Descriptor for `ArchiveChatRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List archiveChatRequestDescriptor = $convert.base64Decode(
    'ChJBcmNoaXZlQ2hhdFJlcXVlc3QSFwoHY2hhdF9pZBgBIAEoCVIGY2hhdElkEiUKDndvcmtzcG'
    'FjZV9yb290GAIgASgJUg13b3Jrc3BhY2VSb290');

@$core.Deprecated('Use archiveAllChatsRequestDescriptor instead')
const ArchiveAllChatsRequest$json = {
  '1': 'ArchiveAllChatsRequest',
  '2': [
    {'1': 'workspace_root', '3': 1, '4': 1, '5': 9, '10': 'workspaceRoot'},
  ],
};

/// Descriptor for `ArchiveAllChatsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List archiveAllChatsRequestDescriptor =
    $convert.base64Decode(
        'ChZBcmNoaXZlQWxsQ2hhdHNSZXF1ZXN0EiUKDndvcmtzcGFjZV9yb290GAEgASgJUg13b3Jrc3'
        'BhY2VSb290');

@$core.Deprecated('Use chatHistoryMutationResponseDescriptor instead')
const ChatHistoryMutationResponse$json = {
  '1': 'ChatHistoryMutationResponse',
  '2': [
    {'1': 'archived', '3': 1, '4': 1, '5': 5, '10': 'archived'},
    {'1': 'removed', '3': 2, '4': 1, '5': 5, '10': 'removed'},
    {
      '1': 'history',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatHistoryRow',
      '10': 'history'
    },
  ],
};

/// Descriptor for `ChatHistoryMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List chatHistoryMutationResponseDescriptor =
    $convert.base64Decode(
        'ChtDaGF0SGlzdG9yeU11dGF0aW9uUmVzcG9uc2USGgoIYXJjaGl2ZWQYASABKAVSCGFyY2hpdm'
        'VkEhgKB3JlbW92ZWQYAiABKAVSB3JlbW92ZWQSOQoHaGlzdG9yeRgDIAMoCzIfLnRhc3RlY29k'
        'ZS51aS52MS5DaGF0SGlzdG9yeVJvd1IHaGlzdG9yeQ==');

@$core.Deprecated('Use archiveChatResponseDescriptor instead')
const ArchiveChatResponse$json = {
  '1': 'ArchiveChatResponse',
  '2': [
    {
      '1': 'result',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatHistoryMutationResponse',
      '10': 'result'
    },
  ],
};

/// Descriptor for `ArchiveChatResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List archiveChatResponseDescriptor = $convert.base64Decode(
    'ChNBcmNoaXZlQ2hhdFJlc3BvbnNlEkQKBnJlc3VsdBgBIAEoCzIsLnRhc3RlY29kZS51aS52MS'
    '5DaGF0SGlzdG9yeU11dGF0aW9uUmVzcG9uc2VSBnJlc3VsdA==');

@$core.Deprecated('Use archiveAllChatsResponseDescriptor instead')
const ArchiveAllChatsResponse$json = {
  '1': 'ArchiveAllChatsResponse',
  '2': [
    {
      '1': 'result',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.tastecode.ui.v1.ChatHistoryMutationResponse',
      '10': 'result'
    },
  ],
};

/// Descriptor for `ArchiveAllChatsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List archiveAllChatsResponseDescriptor =
    $convert.base64Decode(
        'ChdBcmNoaXZlQWxsQ2hhdHNSZXNwb25zZRJECgZyZXN1bHQYASABKAsyLC50YXN0ZWNvZGUudW'
        'kudjEuQ2hhdEhpc3RvcnlNdXRhdGlvblJlc3BvbnNlUgZyZXN1bHQ=');
