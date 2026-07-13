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
// ignore_for_file: non_constant_identifier_names

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:grpc/service_api.dart' as $grpc;
import 'package:protobuf/protobuf.dart' as $pb;

import 'voice.pb.dart' as $0;

export 'voice.pb.dart';

@$pb.GrpcServiceName('tastecode.ui.v1.VoiceService')
class VoiceServiceClient extends $grpc.Client {
  /// The hostname for this service.
  static const $core.String defaultHost = '';

  /// OAuth scopes needed for the client.
  static const $core.List<$core.String> oauthScopes = [
    '',
  ];

  VoiceServiceClient(super.channel, {super.options, super.interceptors});

  $grpc.ResponseStream<$0.RealtimeVoiceEvent> realtimeVoice(
    $async.Stream<$0.RealtimeVoiceClientMessage> request, {
    $grpc.CallOptions? options,
  }) {
    return $createStreamingCall(_$realtimeVoice, request, options: options);
  }

  // method descriptors

  static final _$realtimeVoice =
      $grpc.ClientMethod<$0.RealtimeVoiceClientMessage, $0.RealtimeVoiceEvent>(
          '/tastecode.ui.v1.VoiceService/RealtimeVoice',
          ($0.RealtimeVoiceClientMessage value) => value.writeToBuffer(),
          $0.RealtimeVoiceEvent.fromBuffer);
}

@$pb.GrpcServiceName('tastecode.ui.v1.VoiceService')
abstract class VoiceServiceBase extends $grpc.Service {
  $core.String get $name => 'tastecode.ui.v1.VoiceService';

  VoiceServiceBase() {
    $addMethod($grpc.ServiceMethod<$0.RealtimeVoiceClientMessage,
            $0.RealtimeVoiceEvent>(
        'RealtimeVoice',
        realtimeVoice,
        true,
        true,
        ($core.List<$core.int> value) =>
            $0.RealtimeVoiceClientMessage.fromBuffer(value),
        ($0.RealtimeVoiceEvent value) => value.writeToBuffer()));
  }

  $async.Stream<$0.RealtimeVoiceEvent> realtimeVoice($grpc.ServiceCall call,
      $async.Stream<$0.RealtimeVoiceClientMessage> request);
}
