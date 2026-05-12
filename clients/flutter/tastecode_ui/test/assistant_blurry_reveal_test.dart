import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('AssistantBlurryReveal starts blurred and settles sharp',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-1'),
            textLength: 80,
            isStreaming: true,
            child: Text('hello assistant'),
          ),
        ),
      ),
    );

    ImageFiltered filter() => tester.widget<ImageFiltered>(
          find.descendant(
            of: find.byType(AssistantBlurryReveal),
            matching: find.byType(ImageFiltered),
          ),
        );

    expect(filter().imageFilter, isA<ui.ImageFilter>());
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));

    await tester.pump(const Duration(milliseconds: 500));

    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('AssistantBlurryReveal restarts when reveal key changes',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-1'),
            textLength: 80,
            isStreaming: true,
            child: Text('hello assistant'),
          ),
        ),
      ),
    );
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('stream-2'),
            textLength: 90,
            isStreaming: true,
            child: Text('hello assistant again'),
          ),
        ),
      ),
    );

    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));
  });
  testWidgets(
      'AssistantBlurryReveal keeps artifact widgets outside caller control',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: Column(
            children: [
              AssistantBlurryReveal(
                revealKey: ValueKey('assistant-text'),
                textLength: 30,
                isStreaming: true,
                child: Text('assistant text'),
              ),
              Text('artifact preview outside reveal'),
            ],
          ),
        ),
      ),
    );

    final revealFinder = find.byType(AssistantBlurryReveal);
    expect(revealFinder, findsOneWidget);
    expect(
      find.descendant(of: revealFinder, matching: find.text('assistant text')),
      findsOneWidget,
    );
    expect(
      find.descendant(
        of: revealFinder,
        matching: find.text('artifact preview outside reveal'),
      ),
      findsNothing,
    );
  });

  testWidgets('AssistantBlurryReveal accepts final selectable markdown profile',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: ValueKey('final-markdown'),
            textLength: 28,
            isStreaming: false,
            child: SelectableText('final assistant markdown'),
          ),
        ),
      ),
    );

    expect(find.byType(AssistantBlurryReveal), findsOneWidget);
    expect(find.text('final assistant markdown'), findsOneWidget);
  });

  testWidgets('completed assistant reveal does not restart for same reveal key',
      (tester) async {
    Widget build(String label) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: Column(
            children: [
              Text(label),
              const AssistantBlurryReveal(
                revealKey: ValueKey('final-same-text'),
                textLength: 120,
                isStreaming: false,
                child: Text('completed assistant text'),
              ),
            ],
          ),
        ),
      );
    }

    await tester.pumpWidget(build('first'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(build('second'));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('hidden incomplete streaming chunks do not restart reveal',
      (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(
              text: visibleText,
              selectable: false,
            ),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk keeps growing'),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });

  testWidgets('completed streaming paragraph restarts reveal', (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(
              text: visibleText,
              selectable: false,
            ),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);

    await tester.pumpWidget(
      build('Complete paragraph.\n\nHidden chunk is complete.\n\n'),
    );
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, lessThan(1));
    expect(find.text('Complete paragraph.\n\nHidden chunk is complete.\n\n'),
        findsOneWidget);
  });

  testWidgets('streaming placeholder appears before first complete block',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Partial paragraph',
            selectable: false,
          ),
        ),
      ),
    );

    expect(find.text('Partial paragraph'), findsNothing);
    expect(find.text('Writing…'), findsOneWidget);
  });

  testWidgets('streaming placeholder is replaced by completed visible block',
      (tester) async {
    Widget build(String text) {
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: text,
            selectable: false,
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Partial paragraph'));
    expect(find.text('Writing…'), findsOneWidget);
    expect(find.text('Partial paragraph'), findsNothing);

    await tester.pumpWidget(build('Complete paragraph.\n\nHidden tail'));
    await tester.pump();

    expect(find.text('Writing…'), findsNothing);
    expect(find.text('Complete paragraph.\n\n'), findsOneWidget);
    expect(find.textContaining('Hidden tail'), findsNothing);
  });

  testWidgets('final selectable assistant text bypasses streaming placeholder',
      (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantStreamingTextTestHarness(
            text: 'Only paragraph without trailing blank line',
            selectable: true,
          ),
        ),
      ),
    );

    expect(find.text('Writing…'), findsNothing);
    expect(find.text('Only paragraph without trailing blank line'),
        findsOneWidget);
  });

  testWidgets('hidden first streaming paragraph keeps reveal key stable',
      (tester) async {
    Widget build(String rawText) {
      final visibleText = assistantVisibleStreamingText(rawText);
      return MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: AssistantBlurryReveal(
            revealKey: assistantRevealKey(
              text: visibleText,
              selectable: false,
            ),
            textLength: visibleText.length,
            isStreaming: true,
            child: Text(visibleText),
          ),
        ),
      );
    }

    await tester.pumpWidget(build('Partial'));
    await tester.pump(const Duration(milliseconds: 500));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
    expect(find.text(''), findsOneWidget);

    await tester.pumpWidget(build('Partial keeps growing'));
    expect(tester.widget<Opacity>(find.byType(Opacity)).opacity, 1);
  });
}
