import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  testWidgets('SkillsManagerPage creates a new skill from marketplace mode',
      (tester) async {
    String? createdName;
    String? createdMarkdown;

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SkillsManagerPage(
            skills: const [],
            selectedSkill: null,
            loading: false,
            saving: false,
            error: '',
            marketplaceMode: true,
            compact: true,
            onRefresh: () async {},
            onSelectSkill: (_) async {},
            onCreateSkill: (name, markdown) async {
              createdName = name;
              createdMarkdown = markdown;
            },
            onSaveSkill: (_, __) async {},
            onDeleteSkill: (_) async {},
            onCopySkill: (_, __) async {},
            onRunSkill: (_) async {},
            onAddSkillToChat: (_) async {},
          ),
        ),
      ),
    );

    expect(find.text('Add reusable instructions to TasteCode'), findsOneWidget);
    expect(find.text('Create skill'), findsOneWidget);

    await tester.tap(find.text('Create skill'));
    await tester.pumpAndSettle();

    expect(find.text('New Skill'), findsOneWidget);
    await tester.enterText(
        find.widgetWithText(TextField, 'Name'), 'Review helper');
    await tester.enterText(
      find.widgetWithText(TextField, 'Markdown'),
      '# Review helper\n\nUse this skill when reviewing code.',
    );
    await tester.tap(find.text('Create').last);
    await tester.pumpAndSettle();

    expect(createdName, 'Review helper');
    expect(createdMarkdown,
        '# Review helper\n\nUse this skill when reviewing code.');
  });
}
