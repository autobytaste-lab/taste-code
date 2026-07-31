// This is a generated file - do not edit.
//
// Generated from proto/tastecode/ui/v1/chat.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

class ChatModelRoute extends $pb.GeneratedMessage {
  factory ChatModelRoute({
    $core.String? providerId,
    $core.String? providerLabel,
    $core.String? model,
    $core.String? baseUrl,
    $core.String? modelProfileId,
  }) {
    final result = create();
    if (providerId != null) result.providerId = providerId;
    if (providerLabel != null) result.providerLabel = providerLabel;
    if (model != null) result.model = model;
    if (baseUrl != null) result.baseUrl = baseUrl;
    if (modelProfileId != null) result.modelProfileId = modelProfileId;
    return result;
  }

  ChatModelRoute._();

  factory ChatModelRoute.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ChatModelRoute.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChatModelRoute',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'providerId')
    ..aOS(2, _omitFieldNames ? '' : 'providerLabel')
    ..aOS(3, _omitFieldNames ? '' : 'model')
    ..aOS(4, _omitFieldNames ? '' : 'baseUrl')
    ..aOS(5, _omitFieldNames ? '' : 'modelProfileId')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatModelRoute clone() => ChatModelRoute()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatModelRoute copyWith(void Function(ChatModelRoute) updates) =>
      super.copyWith((message) => updates(message as ChatModelRoute))
          as ChatModelRoute;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ChatModelRoute create() => ChatModelRoute._();
  @$core.override
  ChatModelRoute createEmptyInstance() => create();
  static $pb.PbList<ChatModelRoute> createRepeated() =>
      $pb.PbList<ChatModelRoute>();
  @$core.pragma('dart2js:noInline')
  static ChatModelRoute getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChatModelRoute>(create);
  static ChatModelRoute? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get providerId => $_getSZ(0);
  @$pb.TagNumber(1)
  set providerId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasProviderId() => $_has(0);
  @$pb.TagNumber(1)
  void clearProviderId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get providerLabel => $_getSZ(1);
  @$pb.TagNumber(2)
  set providerLabel($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasProviderLabel() => $_has(1);
  @$pb.TagNumber(2)
  void clearProviderLabel() => $_clearField(2);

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
  $core.String get modelProfileId => $_getSZ(4);
  @$pb.TagNumber(5)
  set modelProfileId($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasModelProfileId() => $_has(4);
  @$pb.TagNumber(5)
  void clearModelProfileId() => $_clearField(5);
}

class ChatHistoryRow extends $pb.GeneratedMessage {
  factory ChatHistoryRow({
    $core.String? chatId,
    $core.String? sessionGroupId,
    $core.String? title,
    $core.String? preview,
    $core.String? createdAt,
    $core.String? updated,
    $core.int? turnCount,
    $core.int? userCount,
    $core.int? assistantCount,
    $core.int? messageCount,
    $core.bool? active,
    $core.bool? running,
    $core.String? status,
    ChatModelRoute? modelRoute,
  }) {
    final result = create();
    if (chatId != null) result.chatId = chatId;
    if (sessionGroupId != null) result.sessionGroupId = sessionGroupId;
    if (title != null) result.title = title;
    if (preview != null) result.preview = preview;
    if (createdAt != null) result.createdAt = createdAt;
    if (updated != null) result.updated = updated;
    if (turnCount != null) result.turnCount = turnCount;
    if (userCount != null) result.userCount = userCount;
    if (assistantCount != null) result.assistantCount = assistantCount;
    if (messageCount != null) result.messageCount = messageCount;
    if (active != null) result.active = active;
    if (running != null) result.running = running;
    if (status != null) result.status = status;
    if (modelRoute != null) result.modelRoute = modelRoute;
    return result;
  }

  ChatHistoryRow._();

  factory ChatHistoryRow.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ChatHistoryRow.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChatHistoryRow',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'chatId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionGroupId')
    ..aOS(3, _omitFieldNames ? '' : 'title')
    ..aOS(4, _omitFieldNames ? '' : 'preview')
    ..aOS(5, _omitFieldNames ? '' : 'createdAt')
    ..aOS(6, _omitFieldNames ? '' : 'updated')
    ..a<$core.int>(7, _omitFieldNames ? '' : 'turnCount', $pb.PbFieldType.O3)
    ..a<$core.int>(8, _omitFieldNames ? '' : 'userCount', $pb.PbFieldType.O3)
    ..a<$core.int>(
        9, _omitFieldNames ? '' : 'assistantCount', $pb.PbFieldType.O3)
    ..a<$core.int>(
        10, _omitFieldNames ? '' : 'messageCount', $pb.PbFieldType.O3)
    ..aOB(11, _omitFieldNames ? '' : 'active')
    ..aOB(12, _omitFieldNames ? '' : 'running')
    ..aOS(13, _omitFieldNames ? '' : 'status')
    ..aOM<ChatModelRoute>(14, _omitFieldNames ? '' : 'modelRoute',
        subBuilder: ChatModelRoute.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatHistoryRow clone() => ChatHistoryRow()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatHistoryRow copyWith(void Function(ChatHistoryRow) updates) =>
      super.copyWith((message) => updates(message as ChatHistoryRow))
          as ChatHistoryRow;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ChatHistoryRow create() => ChatHistoryRow._();
  @$core.override
  ChatHistoryRow createEmptyInstance() => create();
  static $pb.PbList<ChatHistoryRow> createRepeated() =>
      $pb.PbList<ChatHistoryRow>();
  @$core.pragma('dart2js:noInline')
  static ChatHistoryRow getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChatHistoryRow>(create);
  static ChatHistoryRow? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get chatId => $_getSZ(0);
  @$pb.TagNumber(1)
  set chatId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasChatId() => $_has(0);
  @$pb.TagNumber(1)
  void clearChatId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionGroupId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionGroupId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionGroupId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionGroupId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get title => $_getSZ(2);
  @$pb.TagNumber(3)
  set title($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasTitle() => $_has(2);
  @$pb.TagNumber(3)
  void clearTitle() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get preview => $_getSZ(3);
  @$pb.TagNumber(4)
  set preview($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasPreview() => $_has(3);
  @$pb.TagNumber(4)
  void clearPreview() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get createdAt => $_getSZ(4);
  @$pb.TagNumber(5)
  set createdAt($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasCreatedAt() => $_has(4);
  @$pb.TagNumber(5)
  void clearCreatedAt() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get updated => $_getSZ(5);
  @$pb.TagNumber(6)
  set updated($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasUpdated() => $_has(5);
  @$pb.TagNumber(6)
  void clearUpdated() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.int get turnCount => $_getIZ(6);
  @$pb.TagNumber(7)
  set turnCount($core.int value) => $_setSignedInt32(6, value);
  @$pb.TagNumber(7)
  $core.bool hasTurnCount() => $_has(6);
  @$pb.TagNumber(7)
  void clearTurnCount() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.int get userCount => $_getIZ(7);
  @$pb.TagNumber(8)
  set userCount($core.int value) => $_setSignedInt32(7, value);
  @$pb.TagNumber(8)
  $core.bool hasUserCount() => $_has(7);
  @$pb.TagNumber(8)
  void clearUserCount() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get assistantCount => $_getIZ(8);
  @$pb.TagNumber(9)
  set assistantCount($core.int value) => $_setSignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasAssistantCount() => $_has(8);
  @$pb.TagNumber(9)
  void clearAssistantCount() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get messageCount => $_getIZ(9);
  @$pb.TagNumber(10)
  set messageCount($core.int value) => $_setSignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasMessageCount() => $_has(9);
  @$pb.TagNumber(10)
  void clearMessageCount() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get active => $_getBF(10);
  @$pb.TagNumber(11)
  set active($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasActive() => $_has(10);
  @$pb.TagNumber(11)
  void clearActive() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.bool get running => $_getBF(11);
  @$pb.TagNumber(12)
  set running($core.bool value) => $_setBool(11, value);
  @$pb.TagNumber(12)
  $core.bool hasRunning() => $_has(11);
  @$pb.TagNumber(12)
  void clearRunning() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.String get status => $_getSZ(12);
  @$pb.TagNumber(13)
  set status($core.String value) => $_setString(12, value);
  @$pb.TagNumber(13)
  $core.bool hasStatus() => $_has(12);
  @$pb.TagNumber(13)
  void clearStatus() => $_clearField(13);

  @$pb.TagNumber(14)
  ChatModelRoute get modelRoute => $_getN(13);
  @$pb.TagNumber(14)
  set modelRoute(ChatModelRoute value) => $_setField(14, value);
  @$pb.TagNumber(14)
  $core.bool hasModelRoute() => $_has(13);
  @$pb.TagNumber(14)
  void clearModelRoute() => $_clearField(14);
  @$pb.TagNumber(14)
  ChatModelRoute ensureModelRoute() => $_ensure(13);
}

class ChatMessage extends $pb.GeneratedMessage {
  factory ChatMessage({
    $core.String? role,
    $core.String? text,
    $core.String? createdAt,
    $core.String? reasoning,
    $core.String? conversationDisplayMode,
    $core.String? elementsJson,
    $core.String? toolsJson,
    $core.String? attachmentsJson,
    $core.String? id,
    $fixnum.Int64? seq,
  }) {
    final result = create();
    if (role != null) result.role = role;
    if (text != null) result.text = text;
    if (createdAt != null) result.createdAt = createdAt;
    if (reasoning != null) result.reasoning = reasoning;
    if (conversationDisplayMode != null)
      result.conversationDisplayMode = conversationDisplayMode;
    if (elementsJson != null) result.elementsJson = elementsJson;
    if (toolsJson != null) result.toolsJson = toolsJson;
    if (attachmentsJson != null) result.attachmentsJson = attachmentsJson;
    if (id != null) result.id = id;
    if (seq != null) result.seq = seq;
    return result;
  }

  ChatMessage._();

  factory ChatMessage.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ChatMessage.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChatMessage',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'role')
    ..aOS(2, _omitFieldNames ? '' : 'text')
    ..aOS(3, _omitFieldNames ? '' : 'createdAt')
    ..aOS(4, _omitFieldNames ? '' : 'reasoning')
    ..aOS(5, _omitFieldNames ? '' : 'conversationDisplayMode')
    ..aOS(6, _omitFieldNames ? '' : 'elementsJson')
    ..aOS(7, _omitFieldNames ? '' : 'toolsJson')
    ..aOS(8, _omitFieldNames ? '' : 'attachmentsJson')
    ..aOS(9, _omitFieldNames ? '' : 'id')
    ..aInt64(10, _omitFieldNames ? '' : 'seq')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatMessage clone() => ChatMessage()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatMessage copyWith(void Function(ChatMessage) updates) =>
      super.copyWith((message) => updates(message as ChatMessage))
          as ChatMessage;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ChatMessage create() => ChatMessage._();
  @$core.override
  ChatMessage createEmptyInstance() => create();
  static $pb.PbList<ChatMessage> createRepeated() => $pb.PbList<ChatMessage>();
  @$core.pragma('dart2js:noInline')
  static ChatMessage getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChatMessage>(create);
  static ChatMessage? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get role => $_getSZ(0);
  @$pb.TagNumber(1)
  set role($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasRole() => $_has(0);
  @$pb.TagNumber(1)
  void clearRole() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get text => $_getSZ(1);
  @$pb.TagNumber(2)
  set text($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasText() => $_has(1);
  @$pb.TagNumber(2)
  void clearText() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get createdAt => $_getSZ(2);
  @$pb.TagNumber(3)
  set createdAt($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasCreatedAt() => $_has(2);
  @$pb.TagNumber(3)
  void clearCreatedAt() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.String get reasoning => $_getSZ(3);
  @$pb.TagNumber(4)
  set reasoning($core.String value) => $_setString(3, value);
  @$pb.TagNumber(4)
  $core.bool hasReasoning() => $_has(3);
  @$pb.TagNumber(4)
  void clearReasoning() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.String get conversationDisplayMode => $_getSZ(4);
  @$pb.TagNumber(5)
  set conversationDisplayMode($core.String value) => $_setString(4, value);
  @$pb.TagNumber(5)
  $core.bool hasConversationDisplayMode() => $_has(4);
  @$pb.TagNumber(5)
  void clearConversationDisplayMode() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.String get elementsJson => $_getSZ(5);
  @$pb.TagNumber(6)
  set elementsJson($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasElementsJson() => $_has(5);
  @$pb.TagNumber(6)
  void clearElementsJson() => $_clearField(6);

  @$pb.TagNumber(7)
  $core.String get toolsJson => $_getSZ(6);
  @$pb.TagNumber(7)
  set toolsJson($core.String value) => $_setString(6, value);
  @$pb.TagNumber(7)
  $core.bool hasToolsJson() => $_has(6);
  @$pb.TagNumber(7)
  void clearToolsJson() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get attachmentsJson => $_getSZ(7);
  @$pb.TagNumber(8)
  set attachmentsJson($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasAttachmentsJson() => $_has(7);
  @$pb.TagNumber(8)
  void clearAttachmentsJson() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.String get id => $_getSZ(8);
  @$pb.TagNumber(9)
  set id($core.String value) => $_setString(8, value);
  @$pb.TagNumber(9)
  $core.bool hasId() => $_has(8);
  @$pb.TagNumber(9)
  void clearId() => $_clearField(9);

  @$pb.TagNumber(10)
  $fixnum.Int64 get seq => $_getI64(9);
  @$pb.TagNumber(10)
  set seq($fixnum.Int64 value) => $_setInt64(9, value);
  @$pb.TagNumber(10)
  $core.bool hasSeq() => $_has(9);
  @$pb.TagNumber(10)
  void clearSeq() => $_clearField(10);
}

class ChatConversation extends $pb.GeneratedMessage {
  factory ChatConversation({
    $core.String? chatId,
    $core.String? sessionGroupId,
    $core.String? title,
    $core.Iterable<ChatMessage>? messages,
    ChatModelRoute? modelRoute,
    $core.String? loadedThrough,
    $fixnum.Int64? loadedThroughSeq,
    $core.String? error,
    $core.int? displayWindowFrom,
    $core.int? displayWindowTo,
    $core.int? totalMessages,
    $core.bool? hasMoreBefore,
    $core.bool? running,
    $fixnum.Int64? activeTurnStartSeq,
    $fixnum.Int64? activeTurnLastSeq,
  }) {
    final result = create();
    if (chatId != null) result.chatId = chatId;
    if (sessionGroupId != null) result.sessionGroupId = sessionGroupId;
    if (title != null) result.title = title;
    if (messages != null) result.messages.addAll(messages);
    if (modelRoute != null) result.modelRoute = modelRoute;
    if (loadedThrough != null) result.loadedThrough = loadedThrough;
    if (loadedThroughSeq != null) result.loadedThroughSeq = loadedThroughSeq;
    if (error != null) result.error = error;
    if (displayWindowFrom != null) result.displayWindowFrom = displayWindowFrom;
    if (displayWindowTo != null) result.displayWindowTo = displayWindowTo;
    if (totalMessages != null) result.totalMessages = totalMessages;
    if (hasMoreBefore != null) result.hasMoreBefore = hasMoreBefore;
    if (running != null) result.running = running;
    if (activeTurnStartSeq != null)
      result.activeTurnStartSeq = activeTurnStartSeq;
    if (activeTurnLastSeq != null) result.activeTurnLastSeq = activeTurnLastSeq;
    return result;
  }

  ChatConversation._();

  factory ChatConversation.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ChatConversation.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChatConversation',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'chatId')
    ..aOS(2, _omitFieldNames ? '' : 'sessionGroupId')
    ..aOS(3, _omitFieldNames ? '' : 'title')
    ..pc<ChatMessage>(4, _omitFieldNames ? '' : 'messages', $pb.PbFieldType.PM,
        subBuilder: ChatMessage.create)
    ..aOM<ChatModelRoute>(5, _omitFieldNames ? '' : 'modelRoute',
        subBuilder: ChatModelRoute.create)
    ..aOS(6, _omitFieldNames ? '' : 'loadedThrough')
    ..aInt64(7, _omitFieldNames ? '' : 'loadedThroughSeq')
    ..aOS(8, _omitFieldNames ? '' : 'error')
    ..a<$core.int>(
        9, _omitFieldNames ? '' : 'displayWindowFrom', $pb.PbFieldType.O3)
    ..a<$core.int>(
        10, _omitFieldNames ? '' : 'displayWindowTo', $pb.PbFieldType.O3)
    ..a<$core.int>(
        11, _omitFieldNames ? '' : 'totalMessages', $pb.PbFieldType.O3)
    ..aOB(12, _omitFieldNames ? '' : 'hasMoreBefore')
    ..aOB(13, _omitFieldNames ? '' : 'running')
    ..aInt64(14, _omitFieldNames ? '' : 'activeTurnStartSeq')
    ..aInt64(15, _omitFieldNames ? '' : 'activeTurnLastSeq')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatConversation clone() => ChatConversation()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatConversation copyWith(void Function(ChatConversation) updates) =>
      super.copyWith((message) => updates(message as ChatConversation))
          as ChatConversation;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ChatConversation create() => ChatConversation._();
  @$core.override
  ChatConversation createEmptyInstance() => create();
  static $pb.PbList<ChatConversation> createRepeated() =>
      $pb.PbList<ChatConversation>();
  @$core.pragma('dart2js:noInline')
  static ChatConversation getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChatConversation>(create);
  static ChatConversation? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get chatId => $_getSZ(0);
  @$pb.TagNumber(1)
  set chatId($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasChatId() => $_has(0);
  @$pb.TagNumber(1)
  void clearChatId() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.String get sessionGroupId => $_getSZ(1);
  @$pb.TagNumber(2)
  set sessionGroupId($core.String value) => $_setString(1, value);
  @$pb.TagNumber(2)
  $core.bool hasSessionGroupId() => $_has(1);
  @$pb.TagNumber(2)
  void clearSessionGroupId() => $_clearField(2);

  @$pb.TagNumber(3)
  $core.String get title => $_getSZ(2);
  @$pb.TagNumber(3)
  set title($core.String value) => $_setString(2, value);
  @$pb.TagNumber(3)
  $core.bool hasTitle() => $_has(2);
  @$pb.TagNumber(3)
  void clearTitle() => $_clearField(3);

  @$pb.TagNumber(4)
  $pb.PbList<ChatMessage> get messages => $_getList(3);

  @$pb.TagNumber(5)
  ChatModelRoute get modelRoute => $_getN(4);
  @$pb.TagNumber(5)
  set modelRoute(ChatModelRoute value) => $_setField(5, value);
  @$pb.TagNumber(5)
  $core.bool hasModelRoute() => $_has(4);
  @$pb.TagNumber(5)
  void clearModelRoute() => $_clearField(5);
  @$pb.TagNumber(5)
  ChatModelRoute ensureModelRoute() => $_ensure(4);

  @$pb.TagNumber(6)
  $core.String get loadedThrough => $_getSZ(5);
  @$pb.TagNumber(6)
  set loadedThrough($core.String value) => $_setString(5, value);
  @$pb.TagNumber(6)
  $core.bool hasLoadedThrough() => $_has(5);
  @$pb.TagNumber(6)
  void clearLoadedThrough() => $_clearField(6);

  @$pb.TagNumber(7)
  $fixnum.Int64 get loadedThroughSeq => $_getI64(6);
  @$pb.TagNumber(7)
  set loadedThroughSeq($fixnum.Int64 value) => $_setInt64(6, value);
  @$pb.TagNumber(7)
  $core.bool hasLoadedThroughSeq() => $_has(6);
  @$pb.TagNumber(7)
  void clearLoadedThroughSeq() => $_clearField(7);

  @$pb.TagNumber(8)
  $core.String get error => $_getSZ(7);
  @$pb.TagNumber(8)
  set error($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasError() => $_has(7);
  @$pb.TagNumber(8)
  void clearError() => $_clearField(8);

  @$pb.TagNumber(9)
  $core.int get displayWindowFrom => $_getIZ(8);
  @$pb.TagNumber(9)
  set displayWindowFrom($core.int value) => $_setSignedInt32(8, value);
  @$pb.TagNumber(9)
  $core.bool hasDisplayWindowFrom() => $_has(8);
  @$pb.TagNumber(9)
  void clearDisplayWindowFrom() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get displayWindowTo => $_getIZ(9);
  @$pb.TagNumber(10)
  set displayWindowTo($core.int value) => $_setSignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasDisplayWindowTo() => $_has(9);
  @$pb.TagNumber(10)
  void clearDisplayWindowTo() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.int get totalMessages => $_getIZ(10);
  @$pb.TagNumber(11)
  set totalMessages($core.int value) => $_setSignedInt32(10, value);
  @$pb.TagNumber(11)
  $core.bool hasTotalMessages() => $_has(10);
  @$pb.TagNumber(11)
  void clearTotalMessages() => $_clearField(11);

  @$pb.TagNumber(12)
  $core.bool get hasMoreBefore => $_getBF(11);
  @$pb.TagNumber(12)
  set hasMoreBefore($core.bool value) => $_setBool(11, value);
  @$pb.TagNumber(12)
  $core.bool hasHasMoreBefore() => $_has(11);
  @$pb.TagNumber(12)
  void clearHasMoreBefore() => $_clearField(12);

  @$pb.TagNumber(13)
  $core.bool get running => $_getBF(12);
  @$pb.TagNumber(13)
  set running($core.bool value) => $_setBool(12, value);
  @$pb.TagNumber(13)
  $core.bool hasRunning() => $_has(12);
  @$pb.TagNumber(13)
  void clearRunning() => $_clearField(13);

  @$pb.TagNumber(14)
  $fixnum.Int64 get activeTurnStartSeq => $_getI64(13);
  @$pb.TagNumber(14)
  set activeTurnStartSeq($fixnum.Int64 value) => $_setInt64(13, value);
  @$pb.TagNumber(14)
  $core.bool hasActiveTurnStartSeq() => $_has(13);
  @$pb.TagNumber(14)
  void clearActiveTurnStartSeq() => $_clearField(14);

  @$pb.TagNumber(15)
  $fixnum.Int64 get activeTurnLastSeq => $_getI64(14);
  @$pb.TagNumber(15)
  set activeTurnLastSeq($fixnum.Int64 value) => $_setInt64(14, value);
  @$pb.TagNumber(15)
  $core.bool hasActiveTurnLastSeq() => $_has(14);
  @$pb.TagNumber(15)
  void clearActiveTurnLastSeq() => $_clearField(15);
}

class GetChatResponse extends $pb.GeneratedMessage {
  factory GetChatResponse({
    ChatConversation? conversation,
  }) {
    final result = create();
    if (conversation != null) result.conversation = conversation;
    return result;
  }

  GetChatResponse._();

  factory GetChatResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory GetChatResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetChatResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<ChatConversation>(1, _omitFieldNames ? '' : 'conversation',
        subBuilder: ChatConversation.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetChatResponse clone() => GetChatResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetChatResponse copyWith(void Function(GetChatResponse) updates) =>
      super.copyWith((message) => updates(message as GetChatResponse))
          as GetChatResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetChatResponse create() => GetChatResponse._();
  @$core.override
  GetChatResponse createEmptyInstance() => create();
  static $pb.PbList<GetChatResponse> createRepeated() =>
      $pb.PbList<GetChatResponse>();
  @$core.pragma('dart2js:noInline')
  static GetChatResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetChatResponse>(create);
  static GetChatResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ChatConversation get conversation => $_getN(0);
  @$pb.TagNumber(1)
  set conversation(ChatConversation value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasConversation() => $_has(0);
  @$pb.TagNumber(1)
  void clearConversation() => $_clearField(1);
  @$pb.TagNumber(1)
  ChatConversation ensureConversation() => $_ensure(0);
}

class ListChatHistoryRequest extends $pb.GeneratedMessage {
  factory ListChatHistoryRequest({
    $core.String? workspaceRoot,
    $core.int? limit,
  }) {
    final result = create();
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    if (limit != null) result.limit = limit;
    return result;
  }

  ListChatHistoryRequest._();

  factory ListChatHistoryRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ListChatHistoryRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListChatHistoryRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'workspaceRoot')
    ..a<$core.int>(2, _omitFieldNames ? '' : 'limit', $pb.PbFieldType.O3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListChatHistoryRequest clone() =>
      ListChatHistoryRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListChatHistoryRequest copyWith(
          void Function(ListChatHistoryRequest) updates) =>
      super.copyWith((message) => updates(message as ListChatHistoryRequest))
          as ListChatHistoryRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListChatHistoryRequest create() => ListChatHistoryRequest._();
  @$core.override
  ListChatHistoryRequest createEmptyInstance() => create();
  static $pb.PbList<ListChatHistoryRequest> createRepeated() =>
      $pb.PbList<ListChatHistoryRequest>();
  @$core.pragma('dart2js:noInline')
  static ListChatHistoryRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListChatHistoryRequest>(create);
  static ListChatHistoryRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get workspaceRoot => $_getSZ(0);
  @$pb.TagNumber(1)
  set workspaceRoot($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasWorkspaceRoot() => $_has(0);
  @$pb.TagNumber(1)
  void clearWorkspaceRoot() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get limit => $_getIZ(1);
  @$pb.TagNumber(2)
  set limit($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasLimit() => $_has(1);
  @$pb.TagNumber(2)
  void clearLimit() => $_clearField(2);
}

class ListChatHistoryResponse extends $pb.GeneratedMessage {
  factory ListChatHistoryResponse({
    $core.Iterable<ChatHistoryRow>? history,
  }) {
    final result = create();
    if (history != null) result.history.addAll(history);
    return result;
  }

  ListChatHistoryResponse._();

  factory ListChatHistoryResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ListChatHistoryResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ListChatHistoryResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..pc<ChatHistoryRow>(
        1, _omitFieldNames ? '' : 'history', $pb.PbFieldType.PM,
        subBuilder: ChatHistoryRow.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListChatHistoryResponse clone() =>
      ListChatHistoryResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ListChatHistoryResponse copyWith(
          void Function(ListChatHistoryResponse) updates) =>
      super.copyWith((message) => updates(message as ListChatHistoryResponse))
          as ListChatHistoryResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ListChatHistoryResponse create() => ListChatHistoryResponse._();
  @$core.override
  ListChatHistoryResponse createEmptyInstance() => create();
  static $pb.PbList<ListChatHistoryResponse> createRepeated() =>
      $pb.PbList<ListChatHistoryResponse>();
  @$core.pragma('dart2js:noInline')
  static ListChatHistoryResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ListChatHistoryResponse>(create);
  static ListChatHistoryResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $pb.PbList<ChatHistoryRow> get history => $_getList(0);
}

class GetChatRequest extends $pb.GeneratedMessage {
  factory GetChatRequest({
    $core.String? chatId,
    $core.String? workspaceRoot,
    $core.bool? full,
  }) {
    final result = create();
    if (chatId != null) result.chatId = chatId;
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    if (full != null) result.full = full;
    return result;
  }

  GetChatRequest._();

  factory GetChatRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory GetChatRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'GetChatRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'chatId')
    ..aOS(2, _omitFieldNames ? '' : 'workspaceRoot')
    ..aOB(3, _omitFieldNames ? '' : 'full')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetChatRequest clone() => GetChatRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  GetChatRequest copyWith(void Function(GetChatRequest) updates) =>
      super.copyWith((message) => updates(message as GetChatRequest))
          as GetChatRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static GetChatRequest create() => GetChatRequest._();
  @$core.override
  GetChatRequest createEmptyInstance() => create();
  static $pb.PbList<GetChatRequest> createRepeated() =>
      $pb.PbList<GetChatRequest>();
  @$core.pragma('dart2js:noInline')
  static GetChatRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<GetChatRequest>(create);
  static GetChatRequest? _defaultInstance;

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

  @$pb.TagNumber(3)
  $core.bool get full => $_getBF(2);
  @$pb.TagNumber(3)
  set full($core.bool value) => $_setBool(2, value);
  @$pb.TagNumber(3)
  $core.bool hasFull() => $_has(2);
  @$pb.TagNumber(3)
  void clearFull() => $_clearField(3);
}

class ArchiveChatRequest extends $pb.GeneratedMessage {
  factory ArchiveChatRequest({
    $core.String? chatId,
    $core.String? workspaceRoot,
  }) {
    final result = create();
    if (chatId != null) result.chatId = chatId;
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    return result;
  }

  ArchiveChatRequest._();

  factory ArchiveChatRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ArchiveChatRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ArchiveChatRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'chatId')
    ..aOS(2, _omitFieldNames ? '' : 'workspaceRoot')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveChatRequest clone() => ArchiveChatRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveChatRequest copyWith(void Function(ArchiveChatRequest) updates) =>
      super.copyWith((message) => updates(message as ArchiveChatRequest))
          as ArchiveChatRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ArchiveChatRequest create() => ArchiveChatRequest._();
  @$core.override
  ArchiveChatRequest createEmptyInstance() => create();
  static $pb.PbList<ArchiveChatRequest> createRepeated() =>
      $pb.PbList<ArchiveChatRequest>();
  @$core.pragma('dart2js:noInline')
  static ArchiveChatRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ArchiveChatRequest>(create);
  static ArchiveChatRequest? _defaultInstance;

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

class ArchiveAllChatsRequest extends $pb.GeneratedMessage {
  factory ArchiveAllChatsRequest({
    $core.String? workspaceRoot,
  }) {
    final result = create();
    if (workspaceRoot != null) result.workspaceRoot = workspaceRoot;
    return result;
  }

  ArchiveAllChatsRequest._();

  factory ArchiveAllChatsRequest.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ArchiveAllChatsRequest.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ArchiveAllChatsRequest',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOS(1, _omitFieldNames ? '' : 'workspaceRoot')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveAllChatsRequest clone() =>
      ArchiveAllChatsRequest()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveAllChatsRequest copyWith(
          void Function(ArchiveAllChatsRequest) updates) =>
      super.copyWith((message) => updates(message as ArchiveAllChatsRequest))
          as ArchiveAllChatsRequest;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ArchiveAllChatsRequest create() => ArchiveAllChatsRequest._();
  @$core.override
  ArchiveAllChatsRequest createEmptyInstance() => create();
  static $pb.PbList<ArchiveAllChatsRequest> createRepeated() =>
      $pb.PbList<ArchiveAllChatsRequest>();
  @$core.pragma('dart2js:noInline')
  static ArchiveAllChatsRequest getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ArchiveAllChatsRequest>(create);
  static ArchiveAllChatsRequest? _defaultInstance;

  @$pb.TagNumber(1)
  $core.String get workspaceRoot => $_getSZ(0);
  @$pb.TagNumber(1)
  set workspaceRoot($core.String value) => $_setString(0, value);
  @$pb.TagNumber(1)
  $core.bool hasWorkspaceRoot() => $_has(0);
  @$pb.TagNumber(1)
  void clearWorkspaceRoot() => $_clearField(1);
}

class ChatHistoryMutationResponse extends $pb.GeneratedMessage {
  factory ChatHistoryMutationResponse({
    $core.int? archived,
    $core.int? removed,
    $core.Iterable<ChatHistoryRow>? history,
  }) {
    final result = create();
    if (archived != null) result.archived = archived;
    if (removed != null) result.removed = removed;
    if (history != null) result.history.addAll(history);
    return result;
  }

  ChatHistoryMutationResponse._();

  factory ChatHistoryMutationResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ChatHistoryMutationResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ChatHistoryMutationResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..a<$core.int>(1, _omitFieldNames ? '' : 'archived', $pb.PbFieldType.O3)
    ..a<$core.int>(2, _omitFieldNames ? '' : 'removed', $pb.PbFieldType.O3)
    ..pc<ChatHistoryRow>(
        3, _omitFieldNames ? '' : 'history', $pb.PbFieldType.PM,
        subBuilder: ChatHistoryRow.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatHistoryMutationResponse clone() =>
      ChatHistoryMutationResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ChatHistoryMutationResponse copyWith(
          void Function(ChatHistoryMutationResponse) updates) =>
      super.copyWith(
              (message) => updates(message as ChatHistoryMutationResponse))
          as ChatHistoryMutationResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ChatHistoryMutationResponse create() =>
      ChatHistoryMutationResponse._();
  @$core.override
  ChatHistoryMutationResponse createEmptyInstance() => create();
  static $pb.PbList<ChatHistoryMutationResponse> createRepeated() =>
      $pb.PbList<ChatHistoryMutationResponse>();
  @$core.pragma('dart2js:noInline')
  static ChatHistoryMutationResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ChatHistoryMutationResponse>(create);
  static ChatHistoryMutationResponse? _defaultInstance;

  @$pb.TagNumber(1)
  $core.int get archived => $_getIZ(0);
  @$pb.TagNumber(1)
  set archived($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasArchived() => $_has(0);
  @$pb.TagNumber(1)
  void clearArchived() => $_clearField(1);

  @$pb.TagNumber(2)
  $core.int get removed => $_getIZ(1);
  @$pb.TagNumber(2)
  set removed($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2)
  $core.bool hasRemoved() => $_has(1);
  @$pb.TagNumber(2)
  void clearRemoved() => $_clearField(2);

  @$pb.TagNumber(3)
  $pb.PbList<ChatHistoryRow> get history => $_getList(2);
}

class ArchiveChatResponse extends $pb.GeneratedMessage {
  factory ArchiveChatResponse({
    ChatHistoryMutationResponse? result,
  }) {
    final result$ = create();
    if (result != null) result$.result = result;
    return result$;
  }

  ArchiveChatResponse._();

  factory ArchiveChatResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ArchiveChatResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ArchiveChatResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<ChatHistoryMutationResponse>(1, _omitFieldNames ? '' : 'result',
        subBuilder: ChatHistoryMutationResponse.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveChatResponse clone() => ArchiveChatResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveChatResponse copyWith(void Function(ArchiveChatResponse) updates) =>
      super.copyWith((message) => updates(message as ArchiveChatResponse))
          as ArchiveChatResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ArchiveChatResponse create() => ArchiveChatResponse._();
  @$core.override
  ArchiveChatResponse createEmptyInstance() => create();
  static $pb.PbList<ArchiveChatResponse> createRepeated() =>
      $pb.PbList<ArchiveChatResponse>();
  @$core.pragma('dart2js:noInline')
  static ArchiveChatResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ArchiveChatResponse>(create);
  static ArchiveChatResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ChatHistoryMutationResponse get result => $_getN(0);
  @$pb.TagNumber(1)
  set result(ChatHistoryMutationResponse value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasResult() => $_has(0);
  @$pb.TagNumber(1)
  void clearResult() => $_clearField(1);
  @$pb.TagNumber(1)
  ChatHistoryMutationResponse ensureResult() => $_ensure(0);
}

class ArchiveAllChatsResponse extends $pb.GeneratedMessage {
  factory ArchiveAllChatsResponse({
    ChatHistoryMutationResponse? result,
  }) {
    final result$ = create();
    if (result != null) result$.result = result;
    return result$;
  }

  ArchiveAllChatsResponse._();

  factory ArchiveAllChatsResponse.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromBuffer(data, registry);
  factory ArchiveAllChatsResponse.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      create()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'ArchiveAllChatsResponse',
      package:
          const $pb.PackageName(_omitMessageNames ? '' : 'tastecode.ui.v1'),
      createEmptyInstance: create)
    ..aOM<ChatHistoryMutationResponse>(1, _omitFieldNames ? '' : 'result',
        subBuilder: ChatHistoryMutationResponse.create)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveAllChatsResponse clone() =>
      ArchiveAllChatsResponse()..mergeFromMessage(this);
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  ArchiveAllChatsResponse copyWith(
          void Function(ArchiveAllChatsResponse) updates) =>
      super.copyWith((message) => updates(message as ArchiveAllChatsResponse))
          as ArchiveAllChatsResponse;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  static ArchiveAllChatsResponse create() => ArchiveAllChatsResponse._();
  @$core.override
  ArchiveAllChatsResponse createEmptyInstance() => create();
  static $pb.PbList<ArchiveAllChatsResponse> createRepeated() =>
      $pb.PbList<ArchiveAllChatsResponse>();
  @$core.pragma('dart2js:noInline')
  static ArchiveAllChatsResponse getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<ArchiveAllChatsResponse>(create);
  static ArchiveAllChatsResponse? _defaultInstance;

  @$pb.TagNumber(1)
  ChatHistoryMutationResponse get result => $_getN(0);
  @$pb.TagNumber(1)
  set result(ChatHistoryMutationResponse value) => $_setField(1, value);
  @$pb.TagNumber(1)
  $core.bool hasResult() => $_has(0);
  @$pb.TagNumber(1)
  void clearResult() => $_clearField(1);
  @$pb.TagNumber(1)
  ChatHistoryMutationResponse ensureResult() => $_ensure(0);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
