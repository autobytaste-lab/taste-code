import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('effectiveReviewPanelMode', () {
    test('keeps selected GSD mode when the tab is available and open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.gsd,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: true,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.gsd,
      );
    });

    test('falls back to Todos when selected GSD is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.gsd,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test(
        'falls back to Review when selected GSD is unavailable and Todos is closed',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.gsd,
          todosTabOpen: false,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.review,
      );
    });

    test('falls back to GSD before Superpower when defaults are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.gsd,
      );
    });

    test('keeps selected Superpower mode when the tab is available and open',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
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
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('falls back to Superpower when Todos, Review, and GSD are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.superpower,
      );
    });

    test('falls back to Markdown when no default or workflow tabs are open',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: true,
          superpowerTabAvailable: true,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.markdown,
      );
    });

    test(
        'falls back when selected Superpower is unavailable even if open flag is true',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.superpower,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('selects Superpower when it is the only available open workflow tab',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.review,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: true,
          superpowerTabOpen: true,
        ),
        ReviewPanelMode.superpower,
      );
    });
  });
}
