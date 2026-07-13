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
// ignore_for_file: non_constant_identifier_names

import 'dart:async' as $async;
import 'dart:core' as $core;

import 'package:grpc/service_api.dart' as $grpc;
import 'package:protobuf/protobuf.dart' as $pb;

import 'brain_config.pb.dart' as $0;

export 'brain_config.pb.dart';

@$pb.GrpcServiceName('tastecode.ui.v1.BrainConfigService')
class BrainConfigServiceClient extends $grpc.Client {
  /// The hostname for this service.
  static const $core.String defaultHost = '';

  /// OAuth scopes needed for the client.
  static const $core.List<$core.String> oauthScopes = [
    '',
  ];

  BrainConfigServiceClient(super.channel, {super.options, super.interceptors});

  $grpc.ResponseFuture<$0.GetBrainConfigResponse> getBrainConfig(
    $0.GetBrainConfigRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$getBrainConfig, request, options: options);
  }

  $grpc.ResponseFuture<$0.UpdateBrainConfigResponse> updateBrainConfig(
    $0.UpdateBrainConfigRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$updateBrainConfig, request, options: options);
  }

  $grpc.ResponseFuture<$0.FetchProviderModelsResponse> fetchProviderModels(
    $0.FetchProviderModelsRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$fetchProviderModels, request, options: options);
  }

  $grpc.ResponseFuture<$0.SwitchProviderResponse> switchProvider(
    $0.SwitchProviderRequest request, {
    $grpc.CallOptions? options,
  }) {
    return $createUnaryCall(_$switchProvider, request, options: options);
  }

  // method descriptors

  static final _$getBrainConfig =
      $grpc.ClientMethod<$0.GetBrainConfigRequest, $0.GetBrainConfigResponse>(
          '/tastecode.ui.v1.BrainConfigService/GetBrainConfig',
          ($0.GetBrainConfigRequest value) => value.writeToBuffer(),
          $0.GetBrainConfigResponse.fromBuffer);
  static final _$updateBrainConfig = $grpc.ClientMethod<
          $0.UpdateBrainConfigRequest, $0.UpdateBrainConfigResponse>(
      '/tastecode.ui.v1.BrainConfigService/UpdateBrainConfig',
      ($0.UpdateBrainConfigRequest value) => value.writeToBuffer(),
      $0.UpdateBrainConfigResponse.fromBuffer);
  static final _$fetchProviderModels = $grpc.ClientMethod<
          $0.FetchProviderModelsRequest, $0.FetchProviderModelsResponse>(
      '/tastecode.ui.v1.BrainConfigService/FetchProviderModels',
      ($0.FetchProviderModelsRequest value) => value.writeToBuffer(),
      $0.FetchProviderModelsResponse.fromBuffer);
  static final _$switchProvider =
      $grpc.ClientMethod<$0.SwitchProviderRequest, $0.SwitchProviderResponse>(
          '/tastecode.ui.v1.BrainConfigService/SwitchProvider',
          ($0.SwitchProviderRequest value) => value.writeToBuffer(),
          $0.SwitchProviderResponse.fromBuffer);
}

@$pb.GrpcServiceName('tastecode.ui.v1.BrainConfigService')
abstract class BrainConfigServiceBase extends $grpc.Service {
  $core.String get $name => 'tastecode.ui.v1.BrainConfigService';

  BrainConfigServiceBase() {
    $addMethod($grpc.ServiceMethod<$0.GetBrainConfigRequest,
            $0.GetBrainConfigResponse>(
        'GetBrainConfig',
        getBrainConfig_Pre,
        false,
        false,
        ($core.List<$core.int> value) =>
            $0.GetBrainConfigRequest.fromBuffer(value),
        ($0.GetBrainConfigResponse value) => value.writeToBuffer()));
    $addMethod($grpc.ServiceMethod<$0.UpdateBrainConfigRequest,
            $0.UpdateBrainConfigResponse>(
        'UpdateBrainConfig',
        updateBrainConfig_Pre,
        false,
        false,
        ($core.List<$core.int> value) =>
            $0.UpdateBrainConfigRequest.fromBuffer(value),
        ($0.UpdateBrainConfigResponse value) => value.writeToBuffer()));
    $addMethod($grpc.ServiceMethod<$0.FetchProviderModelsRequest,
            $0.FetchProviderModelsResponse>(
        'FetchProviderModels',
        fetchProviderModels_Pre,
        false,
        false,
        ($core.List<$core.int> value) =>
            $0.FetchProviderModelsRequest.fromBuffer(value),
        ($0.FetchProviderModelsResponse value) => value.writeToBuffer()));
    $addMethod($grpc.ServiceMethod<$0.SwitchProviderRequest,
            $0.SwitchProviderResponse>(
        'SwitchProvider',
        switchProvider_Pre,
        false,
        false,
        ($core.List<$core.int> value) =>
            $0.SwitchProviderRequest.fromBuffer(value),
        ($0.SwitchProviderResponse value) => value.writeToBuffer()));
  }

  $async.Future<$0.GetBrainConfigResponse> getBrainConfig_Pre(
      $grpc.ServiceCall $call,
      $async.Future<$0.GetBrainConfigRequest> $request) async {
    return getBrainConfig($call, await $request);
  }

  $async.Future<$0.GetBrainConfigResponse> getBrainConfig(
      $grpc.ServiceCall call, $0.GetBrainConfigRequest request);

  $async.Future<$0.UpdateBrainConfigResponse> updateBrainConfig_Pre(
      $grpc.ServiceCall $call,
      $async.Future<$0.UpdateBrainConfigRequest> $request) async {
    return updateBrainConfig($call, await $request);
  }

  $async.Future<$0.UpdateBrainConfigResponse> updateBrainConfig(
      $grpc.ServiceCall call, $0.UpdateBrainConfigRequest request);

  $async.Future<$0.FetchProviderModelsResponse> fetchProviderModels_Pre(
      $grpc.ServiceCall $call,
      $async.Future<$0.FetchProviderModelsRequest> $request) async {
    return fetchProviderModels($call, await $request);
  }

  $async.Future<$0.FetchProviderModelsResponse> fetchProviderModels(
      $grpc.ServiceCall call, $0.FetchProviderModelsRequest request);

  $async.Future<$0.SwitchProviderResponse> switchProvider_Pre(
      $grpc.ServiceCall $call,
      $async.Future<$0.SwitchProviderRequest> $request) async {
    return switchProvider($call, await $request);
  }

  $async.Future<$0.SwitchProviderResponse> switchProvider(
      $grpc.ServiceCall call, $0.SwitchProviderRequest request);
}
