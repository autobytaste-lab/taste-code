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

import 'dart:core' as $core;

import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class JSONValue extends $pb.GeneratedMessage {
  factory JSONValue({
    $core.String? json,
  }) {
    final result = create();
    if (json != null) result.json = json;
    return result;
  }

  JSONValue._();

  factory JSONValue.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory JSONValue.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'JSONValue',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'json')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  JSONValue clone() => JSONValue()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  JSONValue copyWith(void Function(JSONValue) updates) =>
      super.copyWith((message) => updates(message as JSONValue)) as JSONValue;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static JSONValue create() => JSONValue._();
  @$core.override
  JSONValue createEmptyInstance() => create();
  static $pb.PbList<JSONValue> createRepeated() => $pb.PbList<JSONValue>();
  @$core.pragma('dart2js:noInline')
  static JSONValue getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<JSONValue>(create);
  static JSONValue? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get json => $_getSZ(0);
  @$pb.TagNumber(1)
  set json($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasJson() => $_has(0);
  @$pb.TagNumber(1)
  void clearJson() => $_clearField(1);
}

class SettingsSecretState extends $pb.GeneratedMessage {
  factory SettingsSecretState({
    $core.bool? configured,
    $core.String? source,
    $core.String? label,
  }) {
    final result = create();
    if (configured != null) result.configured = configured;
    if (source != null) result.source = source;
    if (label != null) result.label = label;
    return result;
  }

  SettingsSecretState._();

  factory SettingsSecretState.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory SettingsSecretState.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SettingsSecretState',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOB(1, _omitFieldNames ? '' : 'configured')
    ..aOS(2, _omitFieldNames ? '' : 'source')
    ..aOS(3, _omitFieldNames ? '' : 'label')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SettingsSecretState clone() => SettingsSecretState()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SettingsSecretState copyWith(void Function(SettingsSecretState) updates) =>
      super.copyWith((message) => updates(message as SettingsSecretState))
          as SettingsSecretState;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SettingsSecretState create() => SettingsSecretState._();
  @$core.override
  SettingsSecretState createEmptyInstance() => create();
  static $pb.PbList<SettingsSecretState> createRepeated() =>
      $pb.PbList<SettingsSecretState>();
  @$core.pragma('dart2js:noInline')
  static SettingsSecretState getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SettingsSecretState>(create);
  static SettingsSecretState? _defaultInstance;

  @$pb.TagNumber(1)
  $core.bool get configured => $_getBF(0);
  @$pb.TagNumber(1)
  set configured($core.bool value) => $_setBool(0, value);
  @$pb.TagNumber(1)
  $core.bool hasConfigured() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfigured() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get source => $_getSZ(1);
  @$pb.TagNumber(2)
  set source($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSource() => $_has(1);
  @$pb.TagNumber(2)
  void clearSource() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get label => $_getSZ(2);
  @$pb.TagNumber(3)
  set label($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasLabel() => $_has(2);
  @$pb.TagNumber(3)
  void clearLabel() => $_clearField(3);
}

class ProviderChoice extends $pb.GeneratedMessage {
  factory ProviderChoice({
    $core.String? id,
    $core.String? label,
    $core.String? model,
    $core.String? baseUrl,
    $core.bool? active,
    $core.bool? enabled,
    $core.String? type,
    $core.String? provider,
    $core.String? openaiApi,
    $core.String? auth,
    $core.bool? local,
    $core.bool? available,
    $core.String? conversationDisplay,
    $core.String? detail,
  }) {
    final result = create();
    if (id != null) result.id = id;
    if (label != null) result.label = label;
    if (model != null) result.model = model;
    if (baseUrl != null) result.baseUrl = baseUrl;
    if (active != null) result.active = active;
    if (enabled != null) result.enabled = enabled;
    if (type != null) result.type = type;
    if (provider != null) result.provider = provider;
    if (openaiApi != null) result.openaiApi = openaiApi;
    if (auth != null) result.auth = auth;
    if (local != null) result.local = local;
    if (available != null) result.available = available;
    if (conversationDisplay != null)
      result.conversationDisplay = conversationDisplay;
    if (detail != null) result.detail = detail;
    return result;
  }

  ProviderChoice._();

  factory ProviderChoice.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ProviderChoice.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ProviderChoice',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'label')
    ..aOS(3, _omitFieldNames ? '' : 'model')
    ..aOS(4, _omitFieldNames ? '' : 'baseUrl')
    ..aOB(5, _omitFieldNames ? '' : 'active')
    ..aOB(6, _omitFieldNames ? '' : 'enabled')
    ..aOS(7, _omitFieldNames ? '' : 'type')
    ..aOS(8, _omitFieldNames ? '' : 'provider')
    ..aOS(9, _omitFieldNames ? '' : 'openaiApi')
    ..aOS(10, _omitFieldNames ? '' : 'auth')
    ..aOB(11, _omitFieldNames ? '' : 'local')
    ..aOB(12, _omitFieldNames ? '' : 'available')
    ..aOS(13, _omitFieldNames ? '' : 'conversationDisplay')
    ..aOS(14, _omitFieldNames ? '' : 'detail')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ProviderChoice clone() => ProviderChoice()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ProviderChoice copyWith(void Function(ProviderChoice) updates) =>
      super.copyWith((message) => updates(message as ProviderChoice))
          as ProviderChoice;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ProviderChoice create() => ProviderChoice._();
  @$core.override
  ProviderChoice createEmptyInstance() => create();
  static $pb.PbList<ProviderChoice> createRepeated() =>
      $pb.PbList<ProviderChoice>();
  @$core.pragma('dart2js:noInline')
  static ProviderChoice getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ProviderChoice>(create);
  static ProviderChoice? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get label => $_getSZ(1);
  @$pb.TagNumber(2)
  set label($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasLabel() => $_has(1);
  @$pb.TagNumber(2)
  void clearLabel() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get model => $_getSZ(2);
  @$pb.TagNumber(3)
  set model($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasModel() => $_has(2);
  @$pb.TagNumber(3)
  void clearModel() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get baseUrl => $_getSZ(3);
  @$pb.TagNumber(4)
  set baseUrl($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasBaseUrl() => $_has(3);
  @$pb.TagNumber(4)
  void clearBaseUrl() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.bool get active => $_getBF(4);
  @$pb.TagNumber(5)
  set active($core.bool value) => $_setBool(4, value);
  @$pb.TagNumber(5)
  $core.bool hasActive() => $_has(4);
  @$pb.TagNumber(5)
  void clearActive() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.bool get enabled => $_getBF(5);
  @$pb.TagNumber(6)
  set enabled($core.bool value) => $_setBool(5, value);
  @$pb.TagNumber(6)
  $core.bool hasEnabled() => $_has(5);
  @$pb.TagNumber(6)
  void clearEnabled() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get type => $_getSZ(6);
  @$pb.TagNumber(7)
  set type($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasType() => $_has(6);
  @$pb.TagNumber(7)
  void clearType() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get provider => $_getSZ(7);
  @$pb.TagNumber(8)
  set provider($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasProvider() => $_has(7);
  @$pb.TagNumber(8)
  void clearProvider() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get openaiApi => $_getSZ(8);
  @$pb.TagNumber(9)
  set openaiApi($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasOpenaiApi() => $_has(8);
  @$pb.TagNumber(9)
  void clearOpenaiApi() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get auth => $_getSZ(9);
  @$pb.TagNumber(10)
  set auth($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasAuth() => $_has(9);
  @$pb.TagNumber(10)
  void clearAuth() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get local => $_getBF(10);
  @$pb.TagNumber(11)
  set local($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasLocal() => $_has(10);
  @$pb.TagNumber(11)
  void clearLocal() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.bool get available => $_getBF(11);
  @$pb.TagNumber(12)
  set available($core.bool value) => $_setBool(11, value);
  @$pb.TagNumber(12)
  $core.bool hasAvailable() => $_has(11);
  @$pb.TagNumber(12)
  void clearAvailable() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get conversationDisplay => $_getSZ(12);
  @$pb.TagNumber(13)
  set conversationDisplay($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasConversationDisplay() => $_has(12);
  @$pb.TagNumber(13)
  void clearConversationDisplay() => $_clearField(13);

  @$pb.TagNumber(14)
  $core.String get detail => $_getSZ(13);
  @$pb.TagNumber(14)
  set detail($core.String value) => $_setString(13, value);
  @$pb.TagNumber(14)
  $core.bool hasDetail() => $_has(13);
  @$pb.TagNumber(14)
  void clearDetail() => $_clearField(14);
}

class BrainConfigView extends $pb.GeneratedMessage {
  factory BrainConfigView({
    JSONValue? settings,
    $core.Iterable<$core.MapEntry<$core.String, SettingsSecretState>>? secrets,
    $core.int? schemaVersion,
    $core.Iterable<$core.String>? warnings,
    $core.Iterable<ProviderChoice>? providers,
    JSONValue? runtimeSettings,
  }) {
    final result = create();
    if (settings != null) result.settings = settings;
    if (secrets != null) result.secrets.addEntries(secrets);
    if (schemaVersion != null) result.schemaVersion = schemaVersion;
    if (warnings != null) result.warnings.addAll(warnings);
    if (providers != null) result.providers.addAll(providers);
    if (runtimeSettings != null) result.runtimeSettings = runtimeSettings;
    return result;
  }

  BrainConfigView._();

  factory BrainConfigView.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory BrainConfigView.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'BrainConfigView',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<JSONValue>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: JSONValue.create)
    ..m<$core.String, SettingsSecretState>(2, _omitFieldNames ? '' : 'secrets',
        entryClassName: 'BrainConfigView.SecretsEntry',
        keyFieldType: $pb.PbFieldType.OS,
        valueFieldType: $pb.PbFieldType.OM,
        valueCreator: SettingsSecretState.create,
        valueDefaultOrMaker: SettingsSecretState.getDefault,
        packageName: const $pb.PackageName('tastecode.ui.v1'))
    ..a<$core.int>(
        3, _omitFieldNames ? '' : 'schemaVersion', $pb.PbFieldType.O3)
    ..pPS(4, _omitFieldNames ? '' : 'warnings')
    ..pc<ProviderChoice>(
        5, _omitFieldNames ? '' : 'providers', $pb.PbFieldType.PM,
        subBuilder: ProviderChoice.create)
    ..aOM<JSONValue>(6, _omitFieldNames ? '' : 'runtimeSettings',
        subBuilder: JSONValue.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrainConfigView clone() => BrainConfigView()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  BrainConfigView copyWith(void Function(BrainConfigView) updates) =>
      super.copyWith((message) => updates(message as BrainConfigView))
          as BrainConfigView;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static BrainConfigView create() => BrainConfigView._();
  @$core.override
  BrainConfigView createEmptyInstance() => create();
  static $pb.PbList<BrainConfigView> createRepeated() =>
      $pb.PbList<BrainConfigView>();
  @$core.pragma('dart2js:noInline')
  static BrainConfigView getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<BrainConfigView>(create);
  static BrainConfigView? _defaultInstance;

  @$pb.TagNumber(1)
  JSONValue get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(JSONValue value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  JSONValue ensureSettings() => $_ensure(0);

  @$pb.TagNumber(2)
  $pb.PbMap<$core.String, SettingsSecretState> get secrets => $_getMap(1);

  @$pb.TagNumber(3)
  $core.int get schemaVersion => $_getIZ(2);
  @$pb.TagNumber(3)
  set schemaVersion($core.int value) => $_setSignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasSchemaVersion() => $_has(2);
  @$pb.TagNumber(3)
  void clearSchemaVersion() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<$core.String> get warnings => $_getList(3);

  @$pb.TagNumber(5)
  $pb.PbList<ProviderChoice> get providers => $_getList(4);

  @$pb.TagNumber(6)
  JSONValue get runtimeSettings => $_getN(5);
  @$pb.TagNumber(6)
  set runtimeSettings(JSONValue value) => $_setField(6, value);
  @$pb.TagNumber(6)
  $core.bool hasRuntimeSettings() => $_has(5);
  @$pb.TagNumber(6)
  void clearRuntimeSettings() => $_clearField(6);
  @$pb.TagNumber(6)
  JSONValue ensureRuntimeSettings() => $_ensure(5);
}

class GetBrainConfigResponse extends $pb.GeneratedMessage {
  factory GetBrainConfigResponse({
    BrainConfigView? config,
  }) {
    final result = create();
    if (config != null) result.config = config;
    return result;
  }

  GetBrainConfigResponse._();

  factory GetBrainConfigResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory GetBrainConfigResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetBrainConfigResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<BrainConfigView>(1, _omitFieldNames ? '' : 'config',
        subBuilder: BrainConfigView.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetBrainConfigResponse clone() =>
      GetBrainConfigResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetBrainConfigResponse copyWith(
          void Function(GetBrainConfigResponse) updates) =>
      super.copyWith((message) => updates(message as GetBrainConfigResponse))
          as GetBrainConfigResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetBrainConfigResponse create() => GetBrainConfigResponse._();
  @$core.override
  GetBrainConfigResponse createEmptyInstance() => create();
  static $pb.PbList<GetBrainConfigResponse> createRepeated() =>
      $pb.PbList<GetBrainConfigResponse>();
  @$core.pragma('dart2js:noInline')
  static GetBrainConfigResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetBrainConfigResponse>(create);
  static GetBrainConfigResponse? _defaultInstance;

  @$pb.TagNumber(1)
  BrainConfigView get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(BrainConfigView value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  BrainConfigView ensureConfig() => $_ensure(0);
}

class GetBrainConfigRequest extends $pb.GeneratedMessage {
  factory GetBrainConfigRequest() => create();

  GetBrainConfigRequest._();

  factory GetBrainConfigRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory GetBrainConfigRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetBrainConfigRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetBrainConfigRequest clone() =>
      GetBrainConfigRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetBrainConfigRequest copyWith(
          void Function(GetBrainConfigRequest) updates) =>
      super.copyWith((message) => updates(message as GetBrainConfigRequest))
          as GetBrainConfigRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetBrainConfigRequest create() => GetBrainConfigRequest._();
  @$core.override
  GetBrainConfigRequest createEmptyInstance() => create();
  static $pb.PbList<GetBrainConfigRequest> createRepeated() =>
      $pb.PbList<GetBrainConfigRequest>();
  @$core.pragma('dart2js:noInline')
  static GetBrainConfigRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetBrainConfigRequest>(create);
  static GetBrainConfigRequest? _defaultInstance;
}

class UpdateBrainConfigRequest extends $pb.GeneratedMessage {
  factory UpdateBrainConfigRequest({
    JSONValue? settings,
    $core.String? settingsScope,
  }) {
    final result = create();
    if (settings != null) result.settings = settings;
    if (settingsScope != null) result.settingsScope = settingsScope;
    return result;
  }

  UpdateBrainConfigRequest._();

  factory UpdateBrainConfigRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory UpdateBrainConfigRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateBrainConfigRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<JSONValue>(1, _omitFieldNames ? '' : 'settings',
        subBuilder: JSONValue.create)
    ..aOS(2, _omitFieldNames ? '' : 'settingsScope')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateBrainConfigRequest clone() =>
      UpdateBrainConfigRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateBrainConfigRequest copyWith(
          void Function(UpdateBrainConfigRequest) updates) =>
      super.copyWith((message) => updates(message as UpdateBrainConfigRequest))
          as UpdateBrainConfigRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpdateBrainConfigRequest create() => UpdateBrainConfigRequest._();
  @$core.override
  UpdateBrainConfigRequest createEmptyInstance() => create();
  static $pb.PbList<UpdateBrainConfigRequest> createRepeated() =>
      $pb.PbList<UpdateBrainConfigRequest>();
  @$core.pragma('dart2js:noInline')
  static UpdateBrainConfigRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateBrainConfigRequest>(create);
  static UpdateBrainConfigRequest? _defaultInstance;

  @$pb.TagNumber(1)
  JSONValue get settings => $_getN(0);
  @$pb.TagNumber(1)
  set settings(JSONValue value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasSettings() => $_has(0);
  @$pb.TagNumber(1)
  void clearSettings() => $_clearField(1);
  @$pb.TagNumber(1)
  JSONValue ensureSettings() => $_ensure(0);

  @$pb.TagNumber(2)
  $core.String get settingsScope => $_getSZ(1);
  @$pb.TagNumber(2)
  set settingsScope($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSettingsScope() => $_has(1);
  @$pb.TagNumber(2)
  void clearSettingsScope() => $_clearField(2);
}

class UpdateBrainConfigResponse extends $pb.GeneratedMessage {
  factory UpdateBrainConfigResponse({
    BrainConfigView? config,
  }) {
    final result = create();
    if (config != null) result.config = config;
    return result;
  }

  UpdateBrainConfigResponse._();

  factory UpdateBrainConfigResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory UpdateBrainConfigResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'UpdateBrainConfigResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<BrainConfigView>(1, _omitFieldNames ? '' : 'config',
        subBuilder: BrainConfigView.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateBrainConfigResponse clone() =>
      UpdateBrainConfigResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  UpdateBrainConfigResponse copyWith(
          void Function(UpdateBrainConfigResponse) updates) =>
      super.copyWith((message) => updates(message as UpdateBrainConfigResponse))
          as UpdateBrainConfigResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static UpdateBrainConfigResponse create() => UpdateBrainConfigResponse._();
  @$core.override
  UpdateBrainConfigResponse createEmptyInstance() => create();
  static $pb.PbList<UpdateBrainConfigResponse> createRepeated() =>
      $pb.PbList<UpdateBrainConfigResponse>();
  @$core.pragma('dart2js:noInline')
  static UpdateBrainConfigResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<UpdateBrainConfigResponse>(create);
  static UpdateBrainConfigResponse? _defaultInstance;

  @$pb.TagNumber(1)
  BrainConfigView get config => $_getN(0);
  @$pb.TagNumber(1)
  set config(BrainConfigView value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConfig() => $_has(0);
  @$pb.TagNumber(1)
  void clearConfig() => $_clearField(1);
  @$pb.TagNumber(1)
  BrainConfigView ensureConfig() => $_ensure(0);
}

class FetchProviderModelsRequest extends $pb.GeneratedMessage {
  factory FetchProviderModelsRequest({
    $core.String? providerId,
    $core.String? type,
    $core.String? baseUrl,
    $core.String? auth,
    $core.String? apiKey,
    $core.String? openaiApi,
    $core.String? oauthProvider,
    $core.String? oauthTokenEnv,
    $core.String? oauthTokenPath,
    $core.String? model,
  }) {
    final result = create();
    if (providerId != null) result.providerId = providerId;
    if (type != null) result.type = type;
    if (baseUrl != null) result.baseUrl = baseUrl;
    if (auth != null) result.auth = auth;
    if (apiKey != null) result.apiKey = apiKey;
    if (openaiApi != null) result.openaiApi = openaiApi;
    if (oauthProvider != null) result.oauthProvider = oauthProvider;
    if (oauthTokenEnv != null) result.oauthTokenEnv = oauthTokenEnv;
    if (oauthTokenPath != null) result.oauthTokenPath = oauthTokenPath;
    if (model != null) result.model = model;
    return result;
  }

  FetchProviderModelsRequest._();

  factory FetchProviderModelsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory FetchProviderModelsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'FetchProviderModelsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'providerId')
    ..aOS(2, _omitFieldNames ? '' : 'type')
    ..aOS(3, _omitFieldNames ? '' : 'baseUrl')
    ..aOS(4, _omitFieldNames ? '' : 'auth')
    ..aOS(5, _omitFieldNames ? '' : 'apiKey')
    ..aOS(6, _omitFieldNames ? '' : 'openaiApi')
    ..aOS(7, _omitFieldNames ? '' : 'oauthProvider')
    ..aOS(8, _omitFieldNames ? '' : 'oauthTokenEnv')
    ..aOS(9, _omitFieldNames ? '' : 'oauthTokenPath')
    ..aOS(10, _omitFieldNames ? '' : 'model')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  FetchProviderModelsRequest clone() =>
      FetchProviderModelsRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  FetchProviderModelsRequest copyWith(
          void Function(FetchProviderModelsRequest) updates) =>
      super.copyWith(
              (message) => updates(message as FetchProviderModelsRequest))
          as FetchProviderModelsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static FetchProviderModelsRequest create() => FetchProviderModelsRequest._();
  @$core.override
  FetchProviderModelsRequest createEmptyInstance() => create();
  static $pb.PbList<FetchProviderModelsRequest> createRepeated() =>
      $pb.PbList<FetchProviderModelsRequest>();
  @$core.pragma('dart2js:noInline')
  static FetchProviderModelsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<FetchProviderModelsRequest>(create);
  static FetchProviderModelsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get providerId => $_getSZ(0);
  @$pb.TagNumber(1)
  set providerId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProviderId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProviderId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get type => $_getSZ(1);
  @$pb.TagNumber(2)
  set type($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasType() => $_has(1);
  @$pb.TagNumber(2)
  void clearType() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get baseUrl => $_getSZ(2);
  @$pb.TagNumber(3)
  set baseUrl($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasBaseUrl() => $_has(2);
  @$pb.TagNumber(3)
  void clearBaseUrl() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get auth => $_getSZ(3);
  @$pb.TagNumber(4)
  set auth($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasAuth() => $_has(3);
  @$pb.TagNumber(4)
  void clearAuth() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get apiKey => $_getSZ(4);
  @$pb.TagNumber(5)
  set apiKey($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasApiKey() => $_has(4);
  @$pb.TagNumber(5)
  void clearApiKey() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get openaiApi => $_getSZ(5);
  @$pb.TagNumber(6)
  set openaiApi($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasOpenaiApi() => $_has(5);
  @$pb.TagNumber(6)
  void clearOpenaiApi() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get oauthProvider => $_getSZ(6);
  @$pb.TagNumber(7)
  set oauthProvider($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasOauthProvider() => $_has(6);
  @$pb.TagNumber(7)
  void clearOauthProvider() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get oauthTokenEnv => $_getSZ(7);
  @$pb.TagNumber(8)
  set oauthTokenEnv($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasOauthTokenEnv() => $_has(7);
  @$pb.TagNumber(8)
  void clearOauthTokenEnv() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get oauthTokenPath => $_getSZ(8);
  @$pb.TagNumber(9)
  set oauthTokenPath($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasOauthTokenPath() => $_has(8);
  @$pb.TagNumber(9)
  void clearOauthTokenPath() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.String get model => $_getSZ(9);
  @$pb.TagNumber(10)
  set model($core.String value) => $_setString(9, value);
  @$pb.TagNumber(10)
  $core.bool hasModel() => $_has(9);
  @$pb.TagNumber(10)
  void clearModel() => $_clearField(10);
}

class FetchProviderModelsResponse extends $pb.GeneratedMessage {
  factory FetchProviderModelsResponse({
    $core.Iterable<$core.String>? models,
  }) {
    final result = create();
    if (models != null) result.models.addAll(models);
    return result;
  }

  FetchProviderModelsResponse._();

  factory FetchProviderModelsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory FetchProviderModelsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'FetchProviderModelsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..pPS(1, _omitFieldNames ? '' : 'models')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  FetchProviderModelsResponse clone() =>
      FetchProviderModelsResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  FetchProviderModelsResponse copyWith(
          void Function(FetchProviderModelsResponse) updates) =>
      super.copyWith(
              (message) => updates(message as FetchProviderModelsResponse))
          as FetchProviderModelsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static FetchProviderModelsResponse create() =>
      FetchProviderModelsResponse._();
  @$core.override
  FetchProviderModelsResponse createEmptyInstance() => create();
  static $pb.PbList<FetchProviderModelsResponse> createRepeated() =>
      $pb.PbList<FetchProviderModelsResponse>();
  @$core.pragma('dart2js:noInline')
  static FetchProviderModelsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<FetchProviderModelsResponse>(create);
  static FetchProviderModelsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<$core.String> get models => $_getList(0);
}

class SwitchProviderRequest extends $pb.GeneratedMessage {
  factory SwitchProviderRequest({
    $core.String? id,
    $core.String? model,
    $core.String? baseUrl,
  }) {
    final result = create();
    if (id != null) result.id = id;
    if (model != null) result.model = model;
    if (baseUrl != null) result.baseUrl = baseUrl;
    return result;
  }

  SwitchProviderRequest._();

  factory SwitchProviderRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory SwitchProviderRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SwitchProviderRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'model')
    ..aOS(3, _omitFieldNames ? '' : 'baseUrl')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SwitchProviderRequest clone() =>
      SwitchProviderRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SwitchProviderRequest copyWith(
          void Function(SwitchProviderRequest) updates) =>
      super.copyWith((message) => updates(message as SwitchProviderRequest))
          as SwitchProviderRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SwitchProviderRequest create() => SwitchProviderRequest._();
  @$core.override
  SwitchProviderRequest createEmptyInstance() => create();
  static $pb.PbList<SwitchProviderRequest> createRepeated() =>
      $pb.PbList<SwitchProviderRequest>();
  @$core.pragma('dart2js:noInline')
  static SwitchProviderRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SwitchProviderRequest>(create);
  static SwitchProviderRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get model => $_getSZ(1);
  @$pb.TagNumber(2)
  set model($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasModel() => $_has(1);
  @$pb.TagNumber(2)
  void clearModel() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get baseUrl => $_getSZ(2);
  @$pb.TagNumber(3)
  set baseUrl($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasBaseUrl() => $_has(2);
  @$pb.TagNumber(3)
  void clearBaseUrl() => $_clearField(3);
}

class SwitchProviderResponse extends $pb.GeneratedMessage {
  factory SwitchProviderResponse({
    $core.String? id,
    $core.String? label,
    $core.String? provider,
    $core.String? model,
    $core.String? baseUrl,
    $core.String? auth,
    $core.String? settingsPath,
    $core.int? contextMax,
  }) {
    final result = create();
    if (id != null) result.id = id;
    if (label != null) result.label = label;
    if (provider != null) result.provider = provider;
    if (model != null) result.model = model;
    if (baseUrl != null) result.baseUrl = baseUrl;
    if (auth != null) result.auth = auth;
    if (settingsPath != null) result.settingsPath = settingsPath;
    if (contextMax != null) result.contextMax = contextMax;
    return result;
  }

  SwitchProviderResponse._();

  factory SwitchProviderResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory SwitchProviderResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'SwitchProviderResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'id')
    ..aOS(2, _omitFieldNames ? '' : 'label')
    ..aOS(3, _omitFieldNames ? '' : 'provider')
    ..aOS(4, _omitFieldNames ? '' : 'model')
    ..aOS(5, _omitFieldNames ? '' : 'baseUrl')
    ..aOS(6, _omitFieldNames ? '' : 'auth')
    ..aOS(7, _omitFieldNames ? '' : 'settingsPath')
    ..a<$core.int>(8, _omitFieldNames ? '' : 'contextMax', $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SwitchProviderResponse clone() =>
      SwitchProviderResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  SwitchProviderResponse copyWith(
          void Function(SwitchProviderResponse) updates) =>
      super.copyWith((message) => updates(message as SwitchProviderResponse))
          as SwitchProviderResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static SwitchProviderResponse create() => SwitchProviderResponse._();
  @$core.override
  SwitchProviderResponse createEmptyInstance() => create();
  static $pb.PbList<SwitchProviderResponse> createRepeated() =>
      $pb.PbList<SwitchProviderResponse>();
  @$core.pragma('dart2js:noInline')
  static SwitchProviderResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<SwitchProviderResponse>(create);
  static SwitchProviderResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get id => $_getSZ(0);
  @$pb.TagNumber(1)
  set id($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasId() => $_has(0);
  @$pb.TagNumber(1)
  void clearId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get label => $_getSZ(1);
  @$pb.TagNumber(2)
  set label($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasLabel() => $_has(1);
  @$pb.TagNumber(2)
  void clearLabel() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get provider => $_getSZ(2);
  @$pb.TagNumber(3)
  set provider($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasProvider() => $_has(2);
  @$pb.TagNumber(3)
  void clearProvider() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get model => $_getSZ(3);
  @$pb.TagNumber(4)
  set model($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasModel() => $_has(3);
  @$pb.TagNumber(4)
  void clearModel() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get baseUrl => $_getSZ(4);
  @$pb.TagNumber(5)
  set baseUrl($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasBaseUrl() => $_has(4);
  @$pb.TagNumber(5)
  void clearBaseUrl() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get auth => $_getSZ(5);
  @$pb.TagNumber(6)
  set auth($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasAuth() => $_has(5);
  @$pb.TagNumber(6)
  void clearAuth() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get settingsPath => $_getSZ(6);
  @$pb.TagNumber(7)
  set settingsPath($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasSettingsPath() => $_has(6);
  @$pb.TagNumber(7)
  void clearSettingsPath() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get contextMax => $_getIZ(7);
  @$pb.TagNumber(8)
  set contextMax($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasContextMax() => $_has(7);
  @$pb.TagNumber(8)
  void clearContextMax() => $_clearField(8);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
