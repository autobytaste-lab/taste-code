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

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'chat.pb.dart' as $1;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class TurnAttachment extends $pb.GeneratedMessage {
  factory TurnAttachment({
    $core.String? type,
    $core.String? path,
    $core.String? name,
    $core.bool? isImage,
    $core.bool? temporary,
    $core.String? id,
    $core.String? version,
    $core.String? kind,
    $core.String? description,
    $core.String? icon,
    $core.bool? enabled,
  }) {
    final result = create();
    if (type != null) result.type = type;
    if (path != null) result.path = path;
    if (name != null) result.name = name;
    if (isImage != null) result.isImage = isImage;
    if (temporary != null) result.temporary = temporary;
    if (id != null) result.id = id;
    if (version != null) result.version = version;
    if (kind != null) result.kind = kind;
    if (description != null) result.description = description;
    if (icon != null) result.icon = icon;
    if (enabled != null) result.enabled = enabled;
    return result;
  }

  TurnAttachment._();

  factory TurnAttachment.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnAttachment.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnAttachment',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'type')
    ..aOS(2, _omitFieldNames ? '' : 'path')
    ..aOS(3, _omitFieldNames ? '' : 'name')
    ..aOB(4, _omitFieldNames ? '' : 'isImage')
    ..aOB(5, _omitFieldNames ? '' : 'temporary')
    ..aOS(6, _omitFieldNames ? '' : 'id')
    ..aOS(7, _omitFieldNames ? '' : 'version')
    ..aOS(8, _omitFieldNames ? '' : 'kind')
    ..aOS(9, _omitFieldNames ? '' : 'description')
    ..aOS(10, _omitFieldNames ? '' : 'icon')
    ..aOB(11, _omitFieldNames ? '' : 'enabled')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnAttachment clone() => TurnAttachment()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnAttachment copyWith(void Function(TurnAttachment) updates) =>
      super.copyWith((message) => updates(message as TurnAttachment))
          as TurnAttachment;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnAttachment create() => TurnAttachment._();
  @$core.override
  TurnAttachment createEmptyInstance() => create();
  static $pb.PbList<TurnAttachment> createRepeated() =>
      $pb.PbList<TurnAttachment>();
  @$core.pragma('dart2js:noInline')
  static TurnAttachment getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TurnAttachment>(create);
  static TurnAttachment? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get type => $_getSZ(0);
  @$pb.TagNumber(1)
  set type($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasType() => $_has(0);
  @$pb.TagNumber(1)
  void clearType() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get path => $_getSZ(1);
  @$pb.TagNumber(2)
  set path($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasPath() => $_has(1);
  @$pb.TagNumber(2)
  void clearPath() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get name => $_getSZ(2);
  @$pb.TagNumber(3)
  set name($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasName() => $_has(2);
  @$pb.TagNumber(3)
  void clearName() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get isImage => $_getBF(3);
  @$pb.TagNumber(4)
  set isImage($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasIsImage() => $_has(3);
  @$pb.TagNumber(4)
  void clearIsImage() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get temporary => $_getBF(4);
  @$pb.TagNumber(5)
  set temporary($core.bool value) => $_setBool(4, value);
  @$pb.TagNumber(5)
  $core.bool hasTemporary() => $_has(4);
  @$pb.TagNumber(5)
  void clearTemporary() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get id => $_getSZ(5);
  @$pb.TagNumber(6)
  set id($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasId() => $_has(5);
  @$pb.TagNumber(6)
  void clearId() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get version => $_getSZ(6);
  @$pb.TagNumber(7)
  set version($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasVersion() => $_has(6);
  @$pb.TagNumber(7)
  void clearVersion() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get kind => $_getSZ(7);
  @$pb.TagNumber(8)
  set kind($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasKind() => $_has(7);
  @$pb.TagNumber(8)
  void clearKind() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get description => $_getSZ(8);
  @$pb.TagNumber(9)
  set description($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasDescription() => $_has(8);
  @$pb.TagNumber(9)
  void clearDescription() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get icon => $_getSZ(9);
  @$pb.TagNumber(10)
  set icon($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasIcon() => $_has(9);
  @$pb.TagNumber(10)
  void clearIcon() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get enabled => $_getBF(10);
  @$pb.TagNumber(11)
  set enabled($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasEnabled() => $_has(10);
  @$pb.TagNumber(11)
  void clearEnabled() => $_clearField(11);
}

class SubmitTurnRequest extends $pb.GeneratedMessage {
  factory SubmitTurnRequest({
    $core.String? input,
    $core.String? chatId,
    $core.String? workspaceRoot,
    $1.ChatModelRoute? modelRoute,
    $core.Iterable<TurnAttachment>? attachments,
    $core.String? turnEconomyMode,
    $core.String? turnMode,
    $core.String? steerPrompt,
    $core.bool? dangerouslyDisableSandbox,
    $core.bool? resume,
    $fixnum.Int64? afterSeq,
  }) {
    final result = create();
    if (input != null) result.input = input;
    if (chatId != null) result.chatId = chatId;
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    if (modelRoute != null) result.modelRoute = modelRoute;
    if (attachments != null) result.attachments.addAll(attachments);
    if (turnEconomyMode != null) result.turnEconomyMode = turnEconomyMode;
    if (turnMode != null) result.turnMode = turnMode;
    if (steerPrompt != null) result.steerPrompt = steerPrompt;
    if (dangerouslyDisableSandbox != null)
      result.dangerouslyDisableSandbox = dangerouslyDisableSandbox;
    if (resume != null) result.resume = resume;
    if (afterSeq != null) result.afterSeq = afterSeq;
    return result;
  }

  SubmitTurnRequest._();

  factory SubmitTurnRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory SubmitTurnRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubmitTurnRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'input')
    ..aOS(2, _omitFieldNames ? '' : 'chatId')
    ..aOS(3, _omitFieldNames ? '' : 'workspaceRoot')
    ..aOM<$1.ChatModelRoute>(4, _omitFieldNames ? '' : 'modelRoute',
        subBuilder: $1.ChatModelRoute.create)
    ..pc<TurnAttachment>(
        5, _omitFieldNames ? '' : 'attachments', $pb.PbFieldType.PM,
        subBuilder: TurnAttachment.create)
    ..aOS(6, _omitFieldNames ? '' : 'turnEconomyMode')
    ..aOS(7, _omitFieldNames ? '' : 'turnMode')
    ..aOS(8, _omitFieldNames ? '' : 'steerPrompt')
    ..aOB(9, _omitFieldNames ? '' : 'dangerouslyDisableSandbox')
    ..aOB(10, _omitFieldNames ? '' : 'resume')
    ..aInt64(11, _omitFieldNames ? '' : 'afterSeq')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitTurnRequest clone() => SubmitTurnRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitTurnRequest copyWith(void Function(SubmitTurnRequest) updates) =>
      super.copyWith((message) => updates(message as SubmitTurnRequest))
          as SubmitTurnRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SubmitTurnRequest create() => SubmitTurnRequest._();
  @$core.override
  SubmitTurnRequest createEmptyInstance() => create();
  static $pb.PbList<SubmitTurnRequest> createRepeated() =>
      $pb.PbList<SubmitTurnRequest>();
  @$core.pragma('dart2js:noInline')
  static SubmitTurnRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SubmitTurnRequest>(create);
  static SubmitTurnRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get input => $_getSZ(0);
  @$pb.TagNumber(1)
  set input($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasInput() => $_has(0);
  @$pb.TagNumber(1)
  void clearInput() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get chatId => $_getSZ(1);
  @$pb.TagNumber(2)
  set chatId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasChatId() => $_has(1);
  @$pb.TagNumber(2)
  void clearChatId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get workspaceRoot => $_getSZ(2);
  @$pb.TagNumber(3)
  set workspaceRoot($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasWorkspaceRoot() => $_has(2);
  @$pb.TagNumber(3)
  void clearWorkspaceRoot() => $_clearField(3);

  @$pb.TagNumber(4)
  $1.ChatModelRoute get modelRoute => $_getN(3);
  @$pb.TagNumber(4)
  set modelRoute($1.ChatModelRoute value) => $_setField(4, value);
  @$pb.TagNumber(4)
  $core.bool hasModelRoute() => $_has(3);
  @$pb.TagNumber(4)
  void clearModelRoute() => $_clearField(4);
  @$pb.TagNumber(4)
  $1.ChatModelRoute ensureModelRoute() => $_ensure(3);

  @$pb.TagNumber(5)
  $pb.PbList<TurnAttachment> get attachments => $_getList(4);

  @$pb.TagNumber(6)
  $core.String get turnEconomyMode => $_getSZ(5);
  @$pb.TagNumber(6)
  set turnEconomyMode($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasTurnEconomyMode() => $_has(5);
  @$pb.TagNumber(6)
  void clearTurnEconomyMode() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get turnMode => $_getSZ(6);
  @$pb.TagNumber(7)
  set turnMode($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasTurnMode() => $_has(6);
  @$pb.TagNumber(7)
  void clearTurnMode() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get steerPrompt => $_getSZ(7);
  @$pb.TagNumber(8)
  set steerPrompt($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasSteerPrompt() => $_has(7);
  @$pb.TagNumber(8)
  void clearSteerPrompt() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.bool get dangerouslyDisableSandbox => $_getBF(8);
  @$pb.TagNumber(9)
  set dangerouslyDisableSandbox($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(9)
  $core.bool hasDangerouslyDisableSandbox() => $_has(8);
  @$pb.TagNumber(9)
  void clearDangerouslyDisableSandbox() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.bool get resume => $_getBF(9);
  @$pb.TagNumber(10)
  set resume($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(10)
  $core.bool hasResume() => $_has(9);
  @$pb.TagNumber(10)
  void clearResume() => $_clearField(10);

  @$pb.TagNumber(11)
  $fixnum.Int64 get afterSeq => $_getI64(10);
  @$pb.TagNumber(11)
  set afterSeq($fixnum.Int64 value) => $_setInt64(10, value);
  @$pb.TagNumber(11)
  $core.bool hasAfterSeq() => $_has(10);
  @$pb.TagNumber(11)
  void clearAfterSeq() => $_clearField(11);
}

class StopTurnRequest extends $pb.GeneratedMessage {
  factory StopTurnRequest({
    $core.String? chatId,
    $core.String? workspaceRoot,
  }) {
    final result = create();
    if (chatId != null) result.chatId = chatId;
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    return result;
  }

  StopTurnRequest._();

  factory StopTurnRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory StopTurnRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StopTurnRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'chatId')
    ..aOS(2, _omitFieldNames ? '' : 'workspaceRoot')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StopTurnRequest clone() => StopTurnRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StopTurnRequest copyWith(void Function(StopTurnRequest) updates) =>
      super.copyWith((message) => updates(message as StopTurnRequest))
          as StopTurnRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StopTurnRequest create() => StopTurnRequest._();
  @$core.override
  StopTurnRequest createEmptyInstance() => create();
  static $pb.PbList<StopTurnRequest> createRepeated() =>
      $pb.PbList<StopTurnRequest>();
  @$core.pragma('dart2js:noInline')
  static StopTurnRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StopTurnRequest>(create);
  static StopTurnRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get chatId => $_getSZ(0);
  @$pb.TagNumber(1)
  set chatId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasChatId() => $_has(0);
  @$pb.TagNumber(1)
  void clearChatId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get workspaceRoot => $_getSZ(1);
  @$pb.TagNumber(2)
  set workspaceRoot($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasWorkspaceRoot() => $_has(1);
  @$pb.TagNumber(2)
  void clearWorkspaceRoot() => $_clearField(2);
}

class StopTurnResponse extends $pb.GeneratedMessage {
  factory StopTurnResponse({
    $core.bool? stopped,
  }) {
    final result = create();
    if (stopped != null) result.stopped = stopped;
    return result;
  }

  StopTurnResponse._();

  factory StopTurnResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory StopTurnResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'StopTurnResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'stopped')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StopTurnResponse clone() => StopTurnResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  StopTurnResponse copyWith(void Function(StopTurnResponse) updates) =>
      super.copyWith((message) => updates(message as StopTurnResponse))
          as StopTurnResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static StopTurnResponse create() => StopTurnResponse._();
  @$core.override
  StopTurnResponse createEmptyInstance() => create();
  static $pb.PbList<StopTurnResponse> createRepeated() =>
      $pb.PbList<StopTurnResponse>();
  @$core.pragma('dart2js:noInline')
  static StopTurnResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<StopTurnResponse>(create);
  static StopTurnResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get stopped => $_getBF(0);
  @$pb.TagNumber(1)
  set stopped($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasStopped() => $_has(0);
  @$pb.TagNumber(1)
  void clearStopped() => $_clearField(1);
}

class TurnTool extends $pb.GeneratedMessage {
  factory TurnTool({
    $core.String? id,
    $core.String? name,
    $core.String? input,
    $core.String? output,
    $core.Iterable<$core.String>? imagePaths,
    $core.Iterable<$core.String>? imageUrls,
    $core.bool? isError,
    $core.bool? running,
  }) {
    final result = create();
    if (id != null) result.id = id;
    if (name != null) result.name = name;
    if (input != null) result.input = input;
    if (output != null) result.output = output;
    if (imagePaths != null) result.imagePaths.addAll(imagePaths);
    if (imageUrls != null) result.imageUrls.addAll(imageUrls);
    if (isError != null) result.isError = isError;
    if (running != null) result.running = running;
    return result;
  }

  TurnTool._();

  factory TurnTool.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnTool.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnTool',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'name')
    ..aOS(3, _omitFieldNames ? '' : 'input')
    ..aOS(4, _omitFieldNames ? '' : 'output')
    ..pPS(5, _omitFieldNames ? '' : 'imagePaths')
    ..pPS(6, _omitFieldNames ? '' : 'imageUrls')
    ..aOB(7, _omitFieldNames ? '' : 'isError')
    ..aOB(8, _omitFieldNames ? '' : 'running')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnTool clone() => TurnTool()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnTool copyWith(void Function(TurnTool) updates) =>
      super.copyWith((message) => updates(message as TurnTool)) as TurnTool;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnTool create() => TurnTool._();
  @$core.override
  TurnTool createEmptyInstance() => create();
  static $pb.PbList<TurnTool> createRepeated() => $pb.PbList<TurnTool>();
  @$core.pragma('dart2js:noInline')
  static TurnTool getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TurnTool>(create);
  static TurnTool? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get name => $_getSZ(1);
  @$pb.TagNumber(2)
  set name($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasName() => $_has(1);
  @$pb.TagNumber(2)
  void clearName() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get input => $_getSZ(2);
  @$pb.TagNumber(3)
  set input($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasInput() => $_has(2);
  @$pb.TagNumber(3)
  void clearInput() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get output => $_getSZ(3);
  @$pb.TagNumber(4)
  set output($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasOutput() => $_has(3);
  @$pb.TagNumber(4)
  void clearOutput() => $_clearField(4);

  @$pb.TagNumber(5)
  $pb.PbList<$core.String> get imagePaths => $_getList(4);

  @$pb.TagNumber(6)
  $pb.PbList<$core.String> get imageUrls => $_getList(5);

  @$pb.TagNumber(7)
  $core.bool get isError => $_getBF(6);
  @$pb.TagNumber(7)
  set isError($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(7)
  $core.bool hasIsError() => $_has(6);
  @$pb.TagNumber(7)
  void clearIsError() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.bool get running => $_getBF(7);
  @$pb.TagNumber(8)
  set running($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasRunning() => $_has(7);
  @$pb.TagNumber(8)
  void clearRunning() => $_clearField(8);
}

class TurnAsk extends $pb.GeneratedMessage {
  factory TurnAsk({
    $core.String? id,
    $core.String? question,
    $core.Iterable<$core.String>? options,
    $core.bool? multiple,
  }) {
    final result = create();
    if (id != null) result.id = id;
    if (question != null) result.question = question;
    if (options != null) result.options.addAll(options);
    if (multiple != null) result.multiple = multiple;
    return result;
  }

  TurnAsk._();

  factory TurnAsk.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnAsk.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnAsk',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'question')
    ..pPS(3, _omitFieldNames ? '' : 'options')
    ..aOB(4, _omitFieldNames ? '' : 'multiple')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnAsk clone() => TurnAsk()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnAsk copyWith(void Function(TurnAsk) updates) =>
      super.copyWith((message) => updates(message as TurnAsk)) as TurnAsk;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnAsk create() => TurnAsk._();
  @$core.override
  TurnAsk createEmptyInstance() => create();
  static $pb.PbList<TurnAsk> createRepeated() => $pb.PbList<TurnAsk>();
  @$core.pragma('dart2js:noInline')
  static TurnAsk getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<TurnAsk>(create);
  static TurnAsk? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get question => $_getSZ(1);
  @$pb.TagNumber(2)
  set question($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasQuestion() => $_has(1);
  @$pb.TagNumber(2)
  void clearQuestion() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<$core.String> get options => $_getList(2);

  @$pb.TagNumber(4)
  $core.bool get multiple => $_getBF(3);
  @$pb.TagNumber(4)
  set multiple($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasMultiple() => $_has(3);
  @$pb.TagNumber(4)
  void clearMultiple() => $_clearField(4);
}

class TurnContext extends $pb.GeneratedMessage {
  factory TurnContext({
    $core.int? used,
    $core.int? max,
    $core.int? rawUsed,
    $core.bool? overLimit,
  }) {
    final result = create();
    if (used != null) result.used = used;
    if (max != null) result.max = max;
    if (rawUsed != null) result.rawUsed = rawUsed;
    if (overLimit != null) result.overLimit = overLimit;
    return result;
  }

  TurnContext._();

  factory TurnContext.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnContext.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnContext',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(1, _omitFieldNames ? '' : 'used', $pb.PbFieldType.OU3)
    ..a<$core.int>(2, _omitFieldNames ? '' : 'max', $pb.PbFieldType.OU3)
    ..a<$core.int>(3, _omitFieldNames ? '' : 'rawUsed', $pb.PbFieldType.OU3)
    ..aOB(4, _omitFieldNames ? '' : 'overLimit')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnContext clone() => TurnContext()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnContext copyWith(void Function(TurnContext) updates) =>
      super.copyWith((message) => updates(message as TurnContext))
          as TurnContext;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnContext create() => TurnContext._();
  @$core.override
  TurnContext createEmptyInstance() => create();
  static $pb.PbList<TurnContext> createRepeated() => $pb.PbList<TurnContext>();
  @$core.pragma('dart2js:noInline')
  static TurnContext getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TurnContext>(create);
  static TurnContext? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get used => $_getIZ(0);
  @$pb.TagNumber(1)
  set used($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasUsed() => $_has(0);
  @$pb.TagNumber(1)
  void clearUsed() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get max => $_getIZ(1);
  @$pb.TagNumber(2)
  set max($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasMax() => $_has(1);
  @$pb.TagNumber(2)
  void clearMax() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get rawUsed => $_getIZ(2);
  @$pb.TagNumber(3)
  set rawUsed($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasRawUsed() => $_has(2);
  @$pb.TagNumber(3)
  void clearRawUsed() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.bool get overLimit => $_getBF(3);
  @$pb.TagNumber(4)
  set overLimit($core.bool value) => $_setBool(3, value);
  @$pb.TagNumber(4)
  $core.bool hasOverLimit() => $_has(3);
  @$pb.TagNumber(4)
  void clearOverLimit() => $_clearField(4);
}

class TurnTokenSpeed extends $pb.GeneratedMessage {
  factory TurnTokenSpeed({
    $core.int? outputTokens,
    $core.double? tokensPerSecond,
    $fixnum.Int64? promptProcessingMs,
    $fixnum.Int64? timeToFirstTokenMs,
    $fixnum.Int64? decodeMs,
  }) {
    final result = create();
    if (outputTokens != null) result.outputTokens = outputTokens;
    if (tokensPerSecond != null) result.tokensPerSecond = tokensPerSecond;
    if (promptProcessingMs != null)
      result.promptProcessingMs = promptProcessingMs;
    if (timeToFirstTokenMs != null)
      result.timeToFirstTokenMs = timeToFirstTokenMs;
    if (decodeMs != null) result.decodeMs = decodeMs;
    return result;
  }

  TurnTokenSpeed._();

  factory TurnTokenSpeed.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnTokenSpeed.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnTokenSpeed',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(
        1, _omitFieldNames ? '' : 'outputTokens', $pb.PbFieldType.OU3)
    ..a<$core.double>(
        2, _omitFieldNames ? '' : 'tokensPerSecond', $pb.PbFieldType.OD)
    ..aInt64(3, _omitFieldNames ? '' : 'promptProcessingMs')
    ..aInt64(4, _omitFieldNames ? '' : 'timeToFirstTokenMs')
    ..aInt64(5, _omitFieldNames ? '' : 'decodeMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnTokenSpeed clone() => TurnTokenSpeed()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnTokenSpeed copyWith(void Function(TurnTokenSpeed) updates) =>
      super.copyWith((message) => updates(message as TurnTokenSpeed))
          as TurnTokenSpeed;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnTokenSpeed create() => TurnTokenSpeed._();
  @$core.override
  TurnTokenSpeed createEmptyInstance() => create();
  static $pb.PbList<TurnTokenSpeed> createRepeated() =>
      $pb.PbList<TurnTokenSpeed>();
  @$core.pragma('dart2js:noInline')
  static TurnTokenSpeed getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TurnTokenSpeed>(create);
  static TurnTokenSpeed? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get outputTokens => $_getIZ(0);
  @$pb.TagNumber(1)
  set outputTokens($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasOutputTokens() => $_has(0);
  @$pb.TagNumber(1)
  void clearOutputTokens() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.double get tokensPerSecond => $_getN(1);
  @$pb.TagNumber(2)
  set tokensPerSecond($core.double value) => $_setDouble(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTokensPerSecond() => $_has(1);
  @$pb.TagNumber(2)
  void clearTokensPerSecond() => $_clearField(2);

  @$pb.TagNumber(3)
  $fixnum.Int64 get promptProcessingMs => $_getI64(2);
  @$pb.TagNumber(3)
  set promptProcessingMs($fixnum.Int64 value) => $_setInt64(2, value);
  @$pb.TagNumber(3)
  $core.bool hasPromptProcessingMs() => $_has(2);
  @$pb.TagNumber(3)
  void clearPromptProcessingMs() => $_clearField(3);

  @$pb.TagNumber(4)
  $fixnum.Int64 get timeToFirstTokenMs => $_getI64(3);
  @$pb.TagNumber(4)
  set timeToFirstTokenMs($fixnum.Int64 value) => $_setInt64(3, value);
  @$pb.TagNumber(4)
  $core.bool hasTimeToFirstTokenMs() => $_has(3);
  @$pb.TagNumber(4)
  void clearTimeToFirstTokenMs() => $_clearField(4);

  @$pb.TagNumber(5)
  $fixnum.Int64 get decodeMs => $_getI64(4);
  @$pb.TagNumber(5)
  set decodeMs($fixnum.Int64 value) => $_setInt64(4, value);
  @$pb.TagNumber(5)
  $core.bool hasDecodeMs() => $_has(4);
  @$pb.TagNumber(5)
  void clearDecodeMs() => $_clearField(5);
}

class TurnCompaction extends $pb.GeneratedMessage {
  factory TurnCompaction({
    $core.String? reason,
    $core.String? taskKind,
    $core.String? backupId,
    $core.int? removedMessageCount,
    $core.int? beforeTokens,
    $core.int? afterTokens,
  }) {
    final result = create();
    if (reason != null) result.reason = reason;
    if (taskKind != null) result.taskKind = taskKind;
    if (backupId != null) result.backupId = backupId;
    if (removedMessageCount != null)
      result.removedMessageCount = removedMessageCount;
    if (beforeTokens != null) result.beforeTokens = beforeTokens;
    if (afterTokens != null) result.afterTokens = afterTokens;
    return result;
  }

  TurnCompaction._();

  factory TurnCompaction.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnCompaction.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnCompaction',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'reason')
    ..aOS(2, _omitFieldNames ? '' : 'taskKind')
    ..aOS(3, _omitFieldNames ? '' : 'backupId')
    ..a<$core.int>(
        4, _omitFieldNames ? '' : 'removedMessageCount', $pb.PbFieldType.O3)
    ..a<$core.int>(5, _omitFieldNames ? '' : 'beforeTokens', $pb.PbFieldType.O3)
    ..a<$core.int>(6, _omitFieldNames ? '' : 'afterTokens', $pb.PbFieldType.O3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnCompaction clone() => TurnCompaction()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnCompaction copyWith(void Function(TurnCompaction) updates) =>
      super.copyWith((message) => updates(message as TurnCompaction))
          as TurnCompaction;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnCompaction create() => TurnCompaction._();
  @$core.override
  TurnCompaction createEmptyInstance() => create();
  static $pb.PbList<TurnCompaction> createRepeated() =>
      $pb.PbList<TurnCompaction>();
  @$core.pragma('dart2js:noInline')
  static TurnCompaction getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TurnCompaction>(create);
  static TurnCompaction? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get reason => $_getSZ(0);
  @$pb.TagNumber(1)
  set reason($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasReason() => $_has(0);
  @$pb.TagNumber(1)
  void clearReason() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get taskKind => $_getSZ(1);
  @$pb.TagNumber(2)
  set taskKind($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTaskKind() => $_has(1);
  @$pb.TagNumber(2)
  void clearTaskKind() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get backupId => $_getSZ(2);
  @$pb.TagNumber(3)
  set backupId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasBackupId() => $_has(2);
  @$pb.TagNumber(3)
  void clearBackupId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get removedMessageCount => $_getIZ(3);
  @$pb.TagNumber(4)
  set removedMessageCount($core.int value) => $_setSignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasRemovedMessageCount() => $_has(3);
  @$pb.TagNumber(4)
  void clearRemovedMessageCount() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get beforeTokens => $_getIZ(4);
  @$pb.TagNumber(5)
  set beforeTokens($core.int value) => $_setSignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasBeforeTokens() => $_has(4);
  @$pb.TagNumber(5)
  void clearBeforeTokens() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get afterTokens => $_getIZ(5);
  @$pb.TagNumber(6)
  set afterTokens($core.int value) => $_setSignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAfterTokens() => $_has(5);
  @$pb.TagNumber(6)
  void clearAfterTokens() => $_clearField(6);
}

class TurnProvider extends $pb.GeneratedMessage {
  factory TurnProvider({
    $core.String? model,
    $core.String? provider,
    $core.String? providerHealth,
    $core.String? providerError,
    $core.int? contextMax,
  }) {
    final result = create();
    if (model != null) result.model = model;
    if (provider != null) result.provider = provider;
    if (providerHealth != null) result.providerHealth = providerHealth;
    if (providerError != null) result.providerError = providerError;
    if (contextMax != null) result.contextMax = contextMax;
    return result;
  }

  TurnProvider._();

  factory TurnProvider.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory TurnProvider.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'TurnProvider',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'model')
    ..aOS(2, _omitFieldNames ? '' : 'provider')
    ..aOS(3, _omitFieldNames ? '' : 'providerHealth')
    ..aOS(4, _omitFieldNames ? '' : 'providerError')
    ..a<$core.int>(5, _omitFieldNames ? '' : 'contextMax', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnProvider clone() => TurnProvider()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  TurnProvider copyWith(void Function(TurnProvider) updates) =>
      super.copyWith((message) => updates(message as TurnProvider))
          as TurnProvider;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static TurnProvider create() => TurnProvider._();
  @$core.override
  TurnProvider createEmptyInstance() => create();
  static $pb.PbList<TurnProvider> createRepeated() =>
      $pb.PbList<TurnProvider>();
  @$core.pragma('dart2js:noInline')
  static TurnProvider getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<TurnProvider>(create);
  static TurnProvider? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get model => $_getSZ(0);
  @$pb.TagNumber(1)
  set model($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasModel() => $_has(0);
  @$pb.TagNumber(1)
  void clearModel() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get provider => $_getSZ(1);
  @$pb.TagNumber(2)
  set provider($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasProvider() => $_has(1);
  @$pb.TagNumber(2)
  void clearProvider() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get providerHealth => $_getSZ(2);
  @$pb.TagNumber(3)
  set providerHealth($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasProviderHealth() => $_has(2);
  @$pb.TagNumber(3)
  void clearProviderHealth() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get providerError => $_getSZ(3);
  @$pb.TagNumber(4)
  set providerError($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasProviderError() => $_has(3);
  @$pb.TagNumber(4)
  void clearProviderError() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get contextMax => $_getIZ(4);
  @$pb.TagNumber(5)
  set contextMax($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasContextMax() => $_has(4);
  @$pb.TagNumber(5)
  void clearContextMax() => $_clearField(5);
}

class SubmitTurnResponse extends $pb.GeneratedMessage {
  factory SubmitTurnResponse({
    $fixnum.Int64? seq,
    $core.String? type,
    $core.String? text,
    $core.String? reasoning,
    $core.String? status,
    $core.String? finishReason,
    TurnTool? tool,
    TurnAsk? ask,
    TurnContext? context,
    TurnTokenSpeed? tokenSpeed,
    TurnCompaction? compaction,
    TurnProvider? provider,
    $core.String? resultJson,
    $core.String? workforceJson,
    $core.String? autobytasteJson,
    $core.String? uiErrorsJson,
    $core.String? error,
    $fixnum.Int64? durationMs,
  }) {
    final result = create();
    if (seq != null) result.seq = seq;
    if (type != null) result.type = type;
    if (text != null) result.text = text;
    if (reasoning != null) result.reasoning = reasoning;
    if (status != null) result.status = status;
    if (finishReason != null) result.finishReason = finishReason;
    if (tool != null) result.tool = tool;
    if (ask != null) result.ask = ask;
    if (context != null) result.context = context;
    if (tokenSpeed != null) result.tokenSpeed = tokenSpeed;
    if (compaction != null) result.compaction = compaction;
    if (provider != null) result.provider = provider;
    if (resultJson != null) result.resultJson = resultJson;
    if (workforceJson != null) result.workforceJson = workforceJson;
    if (autobytasteJson != null) result.autobytasteJson = autobytasteJson;
    if (uiErrorsJson != null) result.uiErrorsJson = uiErrorsJson;
    if (error != null) result.error = error;
    if (durationMs != null) result.durationMs = durationMs;
    return result;
  }

  SubmitTurnResponse._();

  factory SubmitTurnResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory SubmitTurnResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SubmitTurnResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aInt64(1, _omitFieldNames ? '' : 'seq')
    ..aOS(2, _omitFieldNames ? '' : 'type')
    ..aOS(3, _omitFieldNames ? '' : 'text')
    ..aOS(4, _omitFieldNames ? '' : 'reasoning')
    ..aOS(5, _omitFieldNames ? '' : 'status')
    ..aOS(6, _omitFieldNames ? '' : 'finishReason')
    ..aOM<TurnTool>(7, _omitFieldNames ? '' : 'tool',
        subBuilder: TurnTool.create)
    ..aOM<TurnAsk>(8, _omitFieldNames ? '' : 'ask', subBuilder: TurnAsk.create)
    ..aOM<TurnContext>(9, _omitFieldNames ? '' : 'context',
        subBuilder: TurnContext.create)
    ..aOM<TurnTokenSpeed>(10, _omitFieldNames ? '' : 'tokenSpeed',
        subBuilder: TurnTokenSpeed.create)
    ..aOM<TurnCompaction>(11, _omitFieldNames ? '' : 'compaction',
        subBuilder: TurnCompaction.create)
    ..aOM<TurnProvider>(12, _omitFieldNames ? '' : 'provider',
        subBuilder: TurnProvider.create)
    ..aOS(13, _omitFieldNames ? '' : 'resultJson')
    ..aOS(14, _omitFieldNames ? '' : 'workforceJson')
    ..aOS(15, _omitFieldNames ? '' : 'autobytasteJson')
    ..aOS(16, _omitFieldNames ? '' : 'uiErrorsJson')
    ..aOS(17, _omitFieldNames ? '' : 'error')
    ..aInt64(18, _omitFieldNames ? '' : 'durationMs')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitTurnResponse clone() => SubmitTurnResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SubmitTurnResponse copyWith(void Function(SubmitTurnResponse) updates) =>
      super.copyWith((message) => updates(message as SubmitTurnResponse))
          as SubmitTurnResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SubmitTurnResponse create() => SubmitTurnResponse._();
  @$core.override
  SubmitTurnResponse createEmptyInstance() => create();
  static $pb.PbList<SubmitTurnResponse> createRepeated() =>
      $pb.PbList<SubmitTurnResponse>();
  @$core.pragma('dart2js:noInline')
  static SubmitTurnResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SubmitTurnResponse>(create);
  static SubmitTurnResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $fixnum.Int64 get seq => $_getI64(0);
  @$pb.TagNumber(1)
  set seq($fixnum.Int64 value) => $_setInt64(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSeq() => $_has(0);
  @$pb.TagNumber(1)
  void clearSeq() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get type => $_getSZ(1);
  @$pb.TagNumber(2)
  set type($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get text => $_getSZ(2);
  @$pb.TagNumber(3)
  set text($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasText() => $_has(2);
  @$pb.TagNumber(3)
  void clearText() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get reasoning => $_getSZ(3);
  @$pb.TagNumber(4)
  set reasoning($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasReasoning() => $_has(3);
  @$pb.TagNumber(4)
  void clearReasoning() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get status => $_getSZ(4);
  @$pb.TagNumber(5)
  set status($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasStatus() => $_has(4);
  @$pb.TagNumber(5)
  void clearStatus() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get finishReason => $_getSZ(5);
  @$pb.TagNumber(6)
  set finishReason($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasFinishReason() => $_has(5);
  @$pb.TagNumber(6)
  void clearFinishReason() => $_clearField(6);

  @$pb.TagNumber(7)
  TurnTool get tool => $_getN(6);
  @$pb.TagNumber(7)
  set tool(TurnTool value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasTool() => $_has(6);
  @$pb.TagNumber(7)
  void clearTool() => $_clearField(7);
  @$pb.TagNumber(7)
  TurnTool ensureTool() => $_ensure(6);

  @$pb.TagNumber(8)
  TurnAsk get ask => $_getN(7);
  @$pb.TagNumber(8)
  set ask(TurnAsk value) => $_setField(8, value);
  @$pb.TagNumber(8)
  $core.bool hasAsk() => $_has(7);
  @$pb.TagNumber(8)
  void clearAsk() => $_clearField(8);
  @$pb.TagNumber(8)
  TurnAsk ensureAsk() => $_ensure(7);

  @$pb.TagNumber(9)
  TurnContext get context => $_getN(8);
  @$pb.TagNumber(9)
  set context(TurnContext value) => $_setField(9, value);
  @$pb.TagNumber(9)
  $core.bool hasContext() => $_has(8);
  @$pb.TagNumber(9)
  void clearContext() => $_clearField(9);
  @$pb.TagNumber(9)
  TurnContext ensureContext() => $_ensure(8);

  @$pb.TagNumber(10)
  TurnTokenSpeed get tokenSpeed => $_getN(9);
  @$pb.TagNumber(10)
  set tokenSpeed(TurnTokenSpeed value) => $_setField(10, value);
  @$pb.TagNumber(10)
  $core.bool hasTokenSpeed() => $_has(9);
  @$pb.TagNumber(10)
  void clearTokenSpeed() => $_clearField(10);
  @$pb.TagNumber(10)
  TurnTokenSpeed ensureTokenSpeed() => $_ensure(9);

  @$pb.TagNumber(11)
  TurnCompaction get compaction => $_getN(10);
  @$pb.TagNumber(11)
  set compaction(TurnCompaction value) => $_setField(11, value);
  @$pb.TagNumber(11)
  $core.bool hasCompaction() => $_has(10);
  @$pb.TagNumber(11)
  void clearCompaction() => $_clearField(11);
  @$pb.TagNumber(11)
  TurnCompaction ensureCompaction() => $_ensure(10);

  @$pb.TagNumber(12)
  TurnProvider get provider => $_getN(11);
  @$pb.TagNumber(12)
  set provider(TurnProvider value) => $_setField(12, value);
  @$pb.TagNumber(12)
  $core.bool hasProvider() => $_has(11);
  @$pb.TagNumber(12)
  void clearProvider() => $_clearField(12);
  @$pb.TagNumber(12)
  TurnProvider ensureProvider() => $_ensure(11);

  @$pb.TagNumber(13)
  $core.String get resultJson => $_getSZ(12);
  @$pb.TagNumber(13)
  set resultJson($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasResultJson() => $_has(12);
  @$pb.TagNumber(13)
  void clearResultJson() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get workforceJson => $_getSZ(13);
  @$pb.TagNumber(14)
  set workforceJson($core.String value) => $_setString(13, value);
  @$pb.TagNumber(14)
  $core.bool hasWorkforceJson() => $_has(13);
  @$pb.TagNumber(14)
  void clearWorkforceJson() => $_clearField(14);

  @$pb.TagNumber(15)
  $core.String get autobytasteJson => $_getSZ(14);
  @$pb.TagNumber(15)
  set autobytasteJson($core.String value) => $_setString(14, value);
  @$pb.TagNumber(15)
  $core.bool hasAutobytasteJson() => $_has(14);
  @$pb.TagNumber(15)
  void clearAutobytasteJson() => $_clearField(15);

  @$pb.TagNumber(16)
  $core.String get uiErrorsJson => $_getSZ(15);
  @$pb.TagNumber(16)
  set uiErrorsJson($core.String value) => $_setString(15, value);
  @$pb.TagNumber(16)
  $core.bool hasUiErrorsJson() => $_has(15);
  @$pb.TagNumber(16)
  void clearUiErrorsJson() => $_clearField(16);

  @$pb.TagNumber(17)
  $core.String get error => $_getSZ(16);
  @$pb.TagNumber(17)
  set error($core.String value) => $_setString(16, value);
  @$pb.TagNumber(17)
  $core.bool hasError() => $_has(16);
  @$pb.TagNumber(17)
  void clearError() => $_clearField(17);

  @$pb.TagNumber(18)
  $fixnum.Int64 get durationMs => $_getI64(17);
  @$pb.TagNumber(18)
  set durationMs($fixnum.Int64 value) => $_setInt64(17, value);
  @$pb.TagNumber(18)
  $core.bool hasDurationMs() => $_has(17);
  @$pb.TagNumber(18)
  void clearDurationMs() => $_clearField(18);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
