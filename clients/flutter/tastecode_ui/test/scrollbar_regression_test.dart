import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Scrollbars wrapping ListViews use explicit controllers', () {
    final files = [
      File('lib/src/components/sidebar.dart'),
      File('lib/src/components/review_panel.dart'),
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
}
