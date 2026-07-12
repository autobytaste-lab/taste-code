import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Scrollbars wrapping ListViews use explicit controllers', () {
    final files = [
      File('lib/src/components/sidebar/sidebar.dart'),
      File('lib/src/components/review_panel/review_panel.dart'),
      File('lib/src/components/composer/composer.dart'),
    ];

    for (final file in files) {
      final source = file.readAsStringSync();
      final unboundScrollbarListView = RegExp(
        r'Scrollbar\s*\(\s*child:\s*ListView\s*\(',
        multiLine: true,
      );
      expect(
        unboundScrollbarListView.hasMatch(source),
        isFalse,
        reason:
            '${file.path} has a Scrollbar wrapping a ListView without an explicit shared ScrollController.',
      );
    }
  });

  test('composer todo popup does not truncate the task list', () {
    final source = [
      File('lib/src/components/composer/composer.dart'),
      File('lib/src/components/composer/composer_attachments.dart'),
    ].map((file) => file.readAsStringSync()).join('\n');

    expect(
      source.contains('todos.take(6)'),
      isFalse,
      reason: 'The todo popup should scroll all tasks instead of showing six.',
    );
    expect(source.contains('itemCount: widget.todos.length'), isTrue);
  });
}
