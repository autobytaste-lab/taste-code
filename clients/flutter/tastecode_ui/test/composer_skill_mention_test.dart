import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

// Import the library implementation directly so this regression can exercise
// private composer mention parsing helpers.
import 'package:tastecode_ui/src/tastecode_ui.dart';

void main() {
  TextEditingValue editingValue(String text) => TextEditingValue(
        text: text,
        selection: TextSelection.collapsed(offset: text.length),
      );

  const docsSkill = SkillCatalogEntry(
    id: 'skill-docs',
    name: 'Docs Writer',
    slug: 'docs',
    source: 'user',
    format: 'markdown',
    editable: true,
    readOnly: false,
  );

  group('skill mention detection', () {
    test('detects only @-prefixed skill mentions', () {
      expect(skillMentionGuideQueryForTesting(editingValue('@docs')), 'docs');
      expect(
          skillMentionGuideQueryForTesting(editingValue('use @docs')), 'docs');
      expect(
          skillMentionGuideQueryForTesting(editingValue('use docs')), isNull);
      expect(skillMentionGuideQueryForTesting(editingValue('docs')), isNull);
    });

    test('normalizes only explicit @ mention inputs', () {
      expect(normalizeSkillMentionInputForTesting('@Writing Skills'),
          'writing-skills');
      expect(normalizeSkillMentionInputForTesting('Writing Skills'), isEmpty);
      expect(normalizeSkillMentionInputForTesting('docs'), isEmpty);
    });

    test('strips recognized skill mentions before sending prompt text', () {
      expect(
        inputWithoutRecognizedSkillMentionsForTesting(
          '@docs write the README',
          [docsSkill],
        ),
        'write the README',
      );
      expect(
        inputWithoutRecognizedSkillMentionsForTesting(
          'please use @docs for this',
          [docsSkill],
        ),
        'please use for this',
      );
      expect(
        inputWithoutRecognizedSkillMentionsForTesting('@docs', [docsSkill]),
        isEmpty,
      );
    });

    test('does not strip unknown @ tokens', () {
      expect(
        inputWithoutRecognizedSkillMentionsForTesting(
          'ask @someone and @docs',
          [docsSkill],
        ),
        'ask @someone and',
      );
    });
  });
}
