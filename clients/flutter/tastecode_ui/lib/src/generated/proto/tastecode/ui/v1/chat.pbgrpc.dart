// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// This is a generated file - do not edit.
//
// Generated from proto/tastecode/ui/v1/chat.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:grpc/service_api.dart' as $grpc;
import 'package:protobuf/protobuf.dart' as $pb;

import 'chat.pb.dart' as $0;

export 'chat.pb.dart';

@$pb.GrpcServiceName('tastecode.ui.v1.ChatService')
class ChatServiceClient extends $grpc.Client {
  /// The hostname for this service.
  static const $core.String defaultHost = '';

  /// OAuth scopes needed for the client.
  static const $core.List<$core.String> oauthScopes = [
    '',
  ];

  ChatServiceClient(super.channel, {super.options, super.interceptors});

  $grpc.ResponseFuture<$0.ListChatHistoryResponse> listChatHistory(
    $0.ListChatHistoryRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$listChatHistory, request, options: options);
  }

  $grpc.ResponseFuture<$0.GetChatResponse> getChat(
    $0.GetChatRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$getChat, request, options: options);
  }

  $grpc.ResponseFuture<$0.ArchiveChatResponse> archiveChat(
    $0.ArchiveChatRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$archiveChat, request, options: options);
  }

  $grpc.ResponseFuture<$0.ArchiveAllChatsResponse> archiveAllChats(
    $0.ArchiveAllChatsRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$archiveAllChats, request, options: options);
  }

  // method descriptors

  static final _$listChatHistory =
      $grpc.ClientMethod<$0.ListChatHistoryRequest, $0.ListChatHistoryResponse>(
          '/tastecode.ui.v1.ChatService/ListChatHistory',
          ($0.ListChatHistoryRequest value) => value.writeToBuffer(),
          $0.ListChatHistoryResponse.fromBuffer);
  static final _$getChat =
      $grpc.ClientMethod<$0.GetChatRequest, $0.GetChatResponse>(
          '/tastecode.ui.v1.ChatService/GetChat',
          ($0.GetChatRequest value) => value.writeToBuffer(),
          $0.GetChatResponse.fromBuffer);
  static final _$archiveChat =
      $grpc.ClientMethod<$0.ArchiveChatRequest, $0.ArchiveChatResponse>(
          '/tastecode.ui.v1.ChatService/ArchiveChat',
          ($0.ArchiveChatRequest value) => value.writeToBuffer(),
          $0.ArchiveChatResponse.fromBuffer);
  static final _$archiveAllChats =
      $grpc.ClientMethod<$0.ArchiveAllChatsRequest, $0.ArchiveAllChatsResponse>(
          '/tastecode.ui.v1.ChatService/ArchiveAllChats',
          ($0.ArchiveAllChatsRequest value) => value.writeToBuffer(),
          $0.ArchiveAllChatsResponse.fromBuffer);
}

@$pb.GrpcServiceName('tastecode.ui.v1.ChatService')
abstract class ChatServiceBase extends $grpc.Service {
  $core.String get $name => 'tastecode.ui.v1.ChatService';

  ChatServiceBase() {
    $addMethod($grpc.ServiceMethod<$0.ListChatHistoryRequest,
            $0.ListChatHistoryResponse>(
        'ListChatHistory',
        listChatHistory_Pre,
        false,
        false,
        ($core.List<$core.int> value) =>
            $0.ListChatHistoryRequest.fromBuffer(value),
        ($0.ListChatHistoryResponse value) => value.writeToBuffer()));
    $addMethod($grpc.ServiceMethod<$0.GetChatRequest, $0.GetChatResponse>(
        'GetChat',
        getChat_Pre,
        false,
        false,
        ($core.List<$core.int> value) => $0.GetChatRequest.fromBuffer(value),
        ($0.GetChatResponse value) => value.writeToBuffer()));
    $addMethod(
        $grpc.ServiceMethod<$0.ArchiveChatRequest, $0.ArchiveChatResponse>(
            'ArchiveChat',
            archiveChat_Pre,
            false,
            false,
            ($core.List<$core.int> value) =>
                $0.ArchiveChatRequest.fromBuffer(value),
            ($0.ArchiveChatResponse value) => value.writeToBuffer()));
    $addMethod($grpc.ServiceMethod<$0.ArchiveAllChatsRequest,
            $0.ArchiveAllChatsResponse>(
        'ArchiveAllChats',
        archiveAllChats_Pre,
        false,
        false,
        ($core.List<$core.int> value) =>
            $0.ArchiveAllChatsRequest.fromBuffer(value),
        ($0.ArchiveAllChatsResponse value) => value.writeToBuffer()));
  }

  $async.Future<$0.ListChatHistoryResponse> listChatHistory_Pre(
      $grpc.ServiceCall $call,
      $async.Future<$0.ListChatHistoryRequest> $request) async {
    return listChatHistory($call, await $request);
  }

  $async.Future<$0.ListChatHistoryResponse> listChatHistory(
      $grpc.ServiceCall call, $0.ListChatHistoryRequest request);

  $async.Future<$0.GetChatResponse> getChat_Pre($grpc.ServiceCall $call,
      $async.Future<$0.GetChatRequest> $request) async {
    return getChat($call, await $request);
  }

  $async.Future<$0.GetChatResponse> getChat(
      $grpc.ServiceCall call, $0.GetChatRequest request);

  $async.Future<$0.ArchiveChatResponse> archiveChat_Pre($grpc.ServiceCall $call,
      $async.Future<$0.ArchiveChatRequest> $request) async {
    return archiveChat($call, await $request);
  }

  $async.Future<$0.ArchiveChatResponse> archiveChat(
      $grpc.ServiceCall call, $0.ArchiveChatRequest request);

  $async.Future<$0.ArchiveAllChatsResponse> archiveAllChats_Pre(
      $grpc.ServiceCall $call,
      $async.Future<$0.ArchiveAllChatsRequest> $request) async {
    return archiveAllChats($call, await $request);
  }

  $async.Future<$0.ArchiveAllChatsResponse> archiveAllChats(
      $grpc.ServiceCall call, $0.ArchiveAllChatsRequest request);
}
