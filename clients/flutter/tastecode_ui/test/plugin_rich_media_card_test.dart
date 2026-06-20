import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  PluginRichResult readyResult(PluginRichMediaKind kind, String source) {
    return PluginRichResult(
      display: ToolDisplayMetadata(
        kind: kind,
        source: source,
        mimeType: kind == PluginRichMediaKind.audio
            ? 'audio/wav'
            : kind == PluginRichMediaKind.video
                ? 'video/mp4'
                : 'image/png',
        title: '${pluginRichMediaKindValue(kind)} result',
      ),
      provenance: const PluginToolProvenance(
        pluginId: 'media-mcp',
        serverName: 'media-mcp',
        toolName: 'media_generate',
      ),
      status: PluginRichMediaStatus.ready,
      sourceType: classifyPluginRichMediaSource(source),
      rawOutput: '{"status":"ok"}',
    );
  }

  Future<void> pumpCard(WidgetTester tester, PluginRichResult result) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: PluginRichResultCard(result: result),
        ),
      ),
    );
  }

  testWidgets('renders audio rich result card with raw details collapsed',
      (tester) async {
    await pumpCard(
        tester, readyResult(PluginRichMediaKind.audio, '/tmp/a.wav'));

    expect(find.text('audio result'), findsOneWidget);
    expect(find.text('AUDIO'), findsOneWidget);
    expect(find.text('media-mcp • media_generate'), findsOneWidget);
    expect(find.text('local file'), findsOneWidget);
    expect(find.text('Audio playback'), findsOneWidget);
    expect(find.text('{"status":"ok"}'), findsNothing);

    await tester.tap(find.text('Raw details'));
    await tester.pumpAndSettle();
    expect(find.text('{"status":"ok"}'), findsOneWidget);
  });

  testWidgets('renders video fallback shell', (tester) async {
    await pumpCard(
        tester, readyResult(PluginRichMediaKind.video, '/tmp/v.mp4'));

    expect(find.text('video result'), findsOneWidget);
    expect(find.text('VIDEO'), findsOneWidget);
    expect(find.text('Video preview'), findsOneWidget);
  });

  testWidgets('renders image preview shell', (tester) async {
    await pumpCard(
      tester,
      readyResult(PluginRichMediaKind.image, 'https://example.test/i.png'),
    );

    expect(find.text('image result'), findsOneWidget);
    expect(find.text('IMAGE'), findsOneWidget);
    expect(find.byType(Image), findsOneWidget);
  });

  testWidgets('renders blocked rich result as error-state card',
      (tester) async {
    const result = PluginRichResult(
      display: ToolDisplayMetadata(
        kind: PluginRichMediaKind.audio,
        source: 'javascript:alert(1)',
        title: 'Blocked audio',
      ),
      provenance: PluginToolProvenance(toolName: 'unsafe_tool'),
      status: PluginRichMediaStatus.blocked,
      sourceType: PluginRichMediaSourceType.unsupported,
      rawOutput: '{}',
      blockReason: 'unsupported media source',
    );

    await pumpCard(tester, result);

    expect(find.text('Blocked audio'), findsOneWidget);
    expect(find.text('Cannot render media'), findsOneWidget);
    expect(find.text('unsupported media source'), findsOneWidget);
  });

  testWidgets('conversation message renders approved plugin image result card',
      (tester) async {
    final message = ChatMessage.assistant('')
      ..upsertTool(RuntimeTool.fromJson({
        'id': 'tool-1',
        'name': 'render_image',
        'output': jsonEncode({
          'display': {
            'kind': 'image',
            'source': 'https://example.test/result.png',
            'title': 'Rendered image',
          }
        }),
        'pluginId': 'image-mcp',
        'serverName': 'image-mcp',
        'toolName': 'render_image',
      }));

    await tester.pumpWidget(
      ConversationMessageTestHarness(message: message),
    );

    expect(find.text('Rendered image'), findsOneWidget);
    expect(find.text('IMAGE'), findsOneWidget);
    expect(find.text('image-mcp • render_image'), findsOneWidget);
  });

  testWidgets(
      'conversation message keeps normal tool rendering without display',
      (tester) async {
    final message = ChatMessage.assistant('')
      ..upsertTool(RuntimeTool.fromJson({
        'id': 'tool-2',
        'name': 'bash',
        'input': '{"command":"echo hello"}',
        'output': 'hello',
      }));

    await tester.pumpWidget(
      ConversationMessageTestHarness(message: message),
    );

    expect(find.text('IMAGE'), findsNothing);
    expect(find.textContaining('hello'), findsWidgets);
  });
}
