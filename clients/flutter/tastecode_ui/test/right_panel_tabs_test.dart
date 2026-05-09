import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('effectiveReviewPanelMode', () {
    test('keeps selected Superpower mode when the tab is available and open',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: true,
          reviewTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.superpower,
      );
    });

    test(
        'falls back to Todos before Superpower when selected Superpower is closed',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: true,
          reviewTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('falls back to Superpower when Todos and Review are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.superpower,
      );
    });

    test('falls back to Markdown when no default or Superpower tabs are open',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: false,
          reviewTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: true,
          superpowerTabAvailable: true,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.markdown,
      );
    });
  });
}
