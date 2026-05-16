import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('deferred latest assistant rendering uses cheap plain text',
      (tester) async {
    const text = '## Streaming Heading\n\n- first item\n- second item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: false,
        deferRichContent: true,
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsOneWidget);
    expect(find.text(text), findsOneWidget);
    expect(find.text('Streaming Heading'), findsNothing);
    expect(find.text('first item'), findsNothing);
  });

  testWidgets('completed assistant rendering upgrades back to rich markdown',
      (tester) async {
    const text = '## Completed Heading\n\n- first item\n- second item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: true,
        deferRichContent: false,
      ),
    );
    await tester.pump();

    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
    expect(find.text(text), findsNothing);
    expect(find.text('Completed Heading'), findsOneWidget);
    expect(find.text('first item'), findsOneWidget);
  });

  testWidgets('completed rich display survives row containment',
      (tester) async {
    const text = '## Stable Heading\n\n- stable item';

    await tester.pumpWidget(
      ConversationElementWidgetsTestHarness(
        elements: [ConversationElement.text(text)],
        assistantText: text,
        selectableText: true,
        deferRichContent: false,
      ),
    );
    await tester.pump();

    expect(find.text('Stable Heading'), findsOneWidget);
    expect(find.text('stable item'), findsOneWidget);
    expect(find.byKey(const ValueKey('cheap-streaming-assistant-text')),
        findsNothing);
  });
}
