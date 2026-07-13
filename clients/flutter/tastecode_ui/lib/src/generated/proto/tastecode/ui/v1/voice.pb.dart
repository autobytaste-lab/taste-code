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

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class VoiceAudioFormat extends $pb.GeneratedMessage {
  factory VoiceAudioFormat({
    $core.String? encoding,
    $core.int? sampleRate,
    $core.int? channels,
  }) {
    final result = create();
    if (encoding != null) result.encoding = encoding;
    if (sampleRate != null) result.sampleRate = sampleRate;
    if (channels != null) result.channels = channels;
    return result;
  }

  VoiceAudioFormat._();

  factory VoiceAudioFormat.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory VoiceAudioFormat.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'VoiceAudioFormat',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'encoding')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'sampleRate', $pb.PbFieldType.O3)
    ..a<$core.int>(3, _omitFieldNames ? '' : 'channels', $pb.PbFieldType.O3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  VoiceAudioFormat clone() => VoiceAudioFormat()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  VoiceAudioFormat copyWith(void Function(VoiceAudioFormat) updates) =>
      super.copyWith((message) => updates(message as VoiceAudioFormat))
          as VoiceAudioFormat;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static VoiceAudioFormat create() => VoiceAudioFormat._();
  @$core.override
  VoiceAudioFormat createEmptyInstance() => create();
  static $pb.PbList<VoiceAudioFormat> createRepeated() =>
      $pb.PbList<VoiceAudioFormat>();
  @$core.pragma('dart2js:noInline')
  static VoiceAudioFormat getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<VoiceAudioFormat>(create);
  static VoiceAudioFormat? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get encoding => $_getSZ(0);
  @$pb.TagNumber(1)
  set encoding($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasEncoding() => $_has(0);
  @$pb.TagNumber(1)
  void clearEncoding() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get sampleRate => $_getIZ(1);
  @$pb.TagNumber(2)
  set sampleRate($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSampleRate() => $_has(1);
  @$pb.TagNumber(2)
  void clearSampleRate() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.int get channels => $_getIZ(2);
  @$pb.TagNumber(3)
  set channels($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasChannels() => $_has(2);
  @$pb.TagNumber(3)
  void clearChannels() => $_clearField(3);
}

class RealtimeVoiceClientMessage extends $pb.GeneratedMessage {
  factory RealtimeVoiceClientMessage({
    $core.String? kind,
    $core.String? sessionId,
    $core.String? conversationId,
    $core.String? workspaceRoot,
    $core.List<$core.int>? audio,
    VoiceAudioFormat? audioFormat,
    $core.String? text,
  }) {
    final result = create();
    if (kind != null) result.kind = kind;
    if (sessionId != null) result.sessionId = sessionId;
    if (conversationId != null) result.conversationId = conversationId;
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    if (audio != null) result.audio = audio;
    if (audioFormat != null) result.audioFormat = audioFormat;
    if (text != null) result.text = text;
    return result;
  }

  RealtimeVoiceClientMessage._();

  factory RealtimeVoiceClientMessage.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory RealtimeVoiceClientMessage.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RealtimeVoiceClientMessage',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'kind')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..aOS(3, _omitFieldNames ? '' : 'conversationId')
    ..aOS(4, _omitFieldNames ? '' : 'workspaceRoot')
    ..a<$core.List<$core.int>>(
        5, _omitFieldNames ? '' : 'audio', $pb.PbFieldType.OY)
    ..aOM<VoiceAudioFormat>(6, _omitFieldNames ? '' : 'audioFormat',
        subBuilder: VoiceAudioFormat.create)
    ..aOS(7, _omitFieldNames ? '' : 'text')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RealtimeVoiceClientMessage clone() =>
      RealtimeVoiceClientMessage()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RealtimeVoiceClientMessage copyWith(
          void Function(RealtimeVoiceClientMessage) updates) =>
      super.copyWith(
              (message) => updates(message as RealtimeVoiceClientMessage))
          as RealtimeVoiceClientMessage;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RealtimeVoiceClientMessage create() => RealtimeVoiceClientMessage._();
  @$core.override
  RealtimeVoiceClientMessage createEmptyInstance() => create();
  static $pb.PbList<RealtimeVoiceClientMessage> createRepeated() =>
      $pb.PbList<RealtimeVoiceClientMessage>();
  @$core.pragma('dart2js:noInline')
  static RealtimeVoiceClientMessage getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RealtimeVoiceClientMessage>(create);
  static RealtimeVoiceClientMessage? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get kind => $_getSZ(0);
  @$pb.TagNumber(1)
  set kind($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get conversationId => $_getSZ(2);
  @$pb.TagNumber(3)
  set conversationId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasConversationId() => $_has(2);
  @$pb.TagNumber(3)
  void clearConversationId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get workspaceRoot => $_getSZ(3);
  @$pb.TagNumber(4)
  set workspaceRoot($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasWorkspaceRoot() => $_has(3);
  @$pb.TagNumber(4)
  void clearWorkspaceRoot() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.List<$core.int> get audio => $_getN(4);
  @$pb.TagNumber(5)
  set audio($core.List<$core.int> value) => $_setBytes(4, value);
  @$pb.TagNumber(5)
  $core.bool hasAudio() => $_has(4);
  @$pb.TagNumber(5)
  void clearAudio() => $_clearField(5);

  @$pb.TagNumber(6)
  VoiceAudioFormat get audioFormat => $_getN(5);
  @$pb.TagNumber(6)
  set audioFormat(VoiceAudioFormat value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasAudioFormat() => $_has(5);
  @$pb.TagNumber(6)
  void clearAudioFormat() => $_clearField(6);
  @$pb.TagNumber(6)
  VoiceAudioFormat ensureAudioFormat() => $_ensure(5);

  @$pb.TagNumber(7)
  $core.String get text => $_getSZ(6);
  @$pb.TagNumber(7)
  set text($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasText() => $_has(6);
  @$pb.TagNumber(7)
  void clearText() => $_clearField(7);
}

class RealtimeVoiceEvent extends $pb.GeneratedMessage {
  factory RealtimeVoiceEvent({
    $core.String? kind,
    $core.String? sessionId,
    $core.String? conversationId,
    $core.String? state,
    $core.String? text,
    $core.List<$core.int>? audio,
    VoiceAudioFormat? audioFormat,
    $core.bool? final_8,
    $core.String? error,
  }) {
    final result = create();
    if (kind != null) result.kind = kind;
    if (sessionId != null) result.sessionId = sessionId;
    if (conversationId != null) result.conversationId = conversationId;
    if (state != null) result.state = state;
    if (text != null) result.text = text;
    if (audio != null) result.audio = audio;
    if (audioFormat != null) result.audioFormat = audioFormat;
    if (final_8 != null) result.final_8 = final_8;
    if (error != null) result.error = error;
    return result;
  }

  RealtimeVoiceEvent._();

  factory RealtimeVoiceEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory RealtimeVoiceEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RealtimeVoiceEvent',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'kind')
    ..aOS(2, _omitFieldNames ? '' : 'sessionId')
    ..aOS(3, _omitFieldNames ? '' : 'conversationId')
    ..aOS(4, _omitFieldNames ? '' : 'state')
    ..aOS(5, _omitFieldNames ? '' : 'text')
    ..a<$core.List<$core.int>>(
        6, _omitFieldNames ? '' : 'audio', $pb.PbFieldType.OY)
    ..aOM<VoiceAudioFormat>(7, _omitFieldNames ? '' : 'audioFormat',
        subBuilder: VoiceAudioFormat.create)
    ..aOB(8, _omitFieldNames ? '' : 'final')
    ..aOS(9, _omitFieldNames ? '' : 'error')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RealtimeVoiceEvent clone() => RealtimeVoiceEvent()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RealtimeVoiceEvent copyWith(void Function(RealtimeVoiceEvent) updates) =>
      super.copyWith((message) => updates(message as RealtimeVoiceEvent))
          as RealtimeVoiceEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static RealtimeVoiceEvent create() => RealtimeVoiceEvent._();
  @$core.override
  RealtimeVoiceEvent createEmptyInstance() => create();
  static $pb.PbList<RealtimeVoiceEvent> createRepeated() =>
      $pb.PbList<RealtimeVoiceEvent>();
  @$core.pragma('dart2js:noInline')
  static RealtimeVoiceEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RealtimeVoiceEvent>(create);
  static RealtimeVoiceEvent? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get kind => $_getSZ(0);
  @$pb.TagNumber(1)
  set kind($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasKind() => $_has(0);
  @$pb.TagNumber(1)
  void clearKind() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get conversationId => $_getSZ(2);
  @$pb.TagNumber(3)
  set conversationId($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasConversationId() => $_has(2);
  @$pb.TagNumber(3)
  void clearConversationId() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get state => $_getSZ(3);
  @$pb.TagNumber(4)
  set state($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasState() => $_has(3);
  @$pb.TagNumber(4)
  void clearState() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get text => $_getSZ(4);
  @$pb.TagNumber(5)
  set text($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasText() => $_has(4);
  @$pb.TagNumber(5)
  void clearText() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.List<$core.int> get audio => $_getN(5);
  @$pb.TagNumber(6)
  set audio($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAudio() => $_has(5);
  @$pb.TagNumber(6)
  void clearAudio() => $_clearField(6);

  @$pb.TagNumber(7)
  VoiceAudioFormat get audioFormat => $_getN(6);
  @$pb.TagNumber(7)
  set audioFormat(VoiceAudioFormat value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasAudioFormat() => $_has(6);
  @$pb.TagNumber(7)
  void clearAudioFormat() => $_clearField(7);
  @$pb.TagNumber(7)
  VoiceAudioFormat ensureAudioFormat() => $_ensure(6);

  @$pb.TagNumber(8)
  $core.bool get final_8 => $_getBF(7);
  @$pb.TagNumber(8)
  set final_8($core.bool value) => $_setBool(7, value);
  @$pb.TagNumber(8)
  $core.bool hasFinal_8() => $_has(7);
  @$pb.TagNumber(8)
  void clearFinal_8() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get error => $_getSZ(8);
  @$pb.TagNumber(9)
  set error($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasError() => $_has(8);
  @$pb.TagNumber(9)
  void clearError() => $_clearField(9);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
