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
// ignore_for_file: non_constant_identifier_names

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:grpc/service_api.dart' as $grpc;
import 'package:protobuf/protobuf.dart' as $pb;

import 'turn.pb.dart' as $0;

export 'turn.pb.dart';

@$pb.GrpcServiceName('tastecode.ui.v1.TurnService')
class TurnServiceClient extends $grpc.Client {
  /// The hostname for this service.
  static const $core.String defaultHost = '';

  /// OAuth scopes needed for the client.
  static const $core.List<$core.String> oauthScopes = [
    '',
  ];

  TurnServiceClient(super.channel, {super.options, super.interceptors});

  $grpc.ResponseStream<$0.SubmitTurnResponse> submitTurn(
    $0.SubmitTurnRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createStreamingCall(
        _$submitTurn, $async.Stream.fromIterable([request]),
        options: options);
  }

  $grpc.ResponseFuture<$0.StopTurnResponse> stopTurn(
    $0.StopTurnRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$stopTurn, request, options: options);
  }

  // method descriptors

  static final _$submitTurn =
      $grpc.ClientMethod<$0.SubmitTurnRequest, $0.SubmitTurnResponse>(
          '/tastecode.ui.v1.TurnService/SubmitTurn',
          ($0.SubmitTurnRequest value) => value.writeToBuffer(),
          $0.SubmitTurnResponse.fromBuffer);
  static final _$stopTurn =
      $grpc.ClientMethod<$0.StopTurnRequest, $0.StopTurnResponse>(
          '/tastecode.ui.v1.TurnService/StopTurn',
          ($0.StopTurnRequest value) => value.writeToBuffer(),
          $0.StopTurnResponse.fromBuffer);
}

@$pb.GrpcServiceName('tastecode.ui.v1.TurnService')
abstract class TurnServiceBase extends $grpc.Service {
  $core.String get $name => 'tastecode.ui.v1.TurnService';

  TurnServiceBase() {
    $addMethod($grpc.ServiceMethod<$0.SubmitTurnRequest, $0.SubmitTurnResponse>(
        'SubmitTurn',
        submitTurn_Pre,
        false,
        true,
        ($core.List<$core.int> value) => $0.SubmitTurnRequest.fromBuffer(value),
        ($0.SubmitTurnResponse value) => value.writeToBuffer()));
    $addMethod($grpc.ServiceMethod<$0.StopTurnRequest, $0.StopTurnResponse>(
        'StopTurn',
        stopTurn_Pre,
        false,
        false,
        ($core.List<$core.int> value) => $0.StopTurnRequest.fromBuffer(value),
        ($0.StopTurnResponse value) => value.writeToBuffer()));
  }

  $async.Stream<$0.SubmitTurnResponse> submitTurn_Pre($grpc.ServiceCall $call,
      $async.Future<$0.SubmitTurnRequest> $request) async* {
    yield* submitTurn($call, await $request);
  }

  $async.Stream<$0.SubmitTurnResponse> submitTurn(
      $grpc.ServiceCall call, $0.SubmitTurnRequest request);

  $async.Future<$0.StopTurnResponse> stopTurn_Pre($grpc.ServiceCall $call,
      $async.Future<$0.StopTurnRequest> $request) async {
    return stopTurn($call, await $request);
  }

  $async.Future<$0.StopTurnResponse> stopTurn(
      $grpc.ServiceCall call, $0.StopTurnRequest request);
}
