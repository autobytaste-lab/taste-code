import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

enum _RightSidebarTestMode { todos, plugin, review }

void main() {
  group('effectiveRightSidebarMode', () {
    test('keeps a selected plugin-like tab when it is available and open', () {
      expect(
        effectiveRightSidebarMode(
          mode: _RightSidebarTestMode.plugin,
          fallback: _RightSidebarTestMode.review,
          tabs: const [
            RightSidebarTabDescriptor(
              id: 'todos',
              mode: _RightSidebarTestMode.todos,
              label: 'Todos',
              icon: Icons.task_alt,
              open: true,
            ),
            RightSidebarTabDescriptor(
              id: 'plugin:video',
              mode: _RightSidebarTestMode.plugin,
              label: 'Video',
              icon: Icons.movie_outlined,
              open: true,
            ),
          ],
        ),
        _RightSidebarTestMode.plugin,
      );
    });

    test('falls back by descriptor order when a plugin-like tab is closed', () {
      expect(
        effectiveRightSidebarMode(
          mode: _RightSidebarTestMode.plugin,
          fallback: _RightSidebarTestMode.review,
          tabs: const [
            RightSidebarTabDescriptor(
              id: 'todos',
              mode: _RightSidebarTestMode.todos,
              label: 'Todos',
              icon: Icons.task_alt,
              open: true,
            ),
            RightSidebarTabDescriptor(
              id: 'plugin:video',
              mode: _RightSidebarTestMode.plugin,
              label: 'Video',
              icon: Icons.movie_outlined,
              open: false,
            ),
          ],
        ),
        _RightSidebarTestMode.todos,
      );
    });

    test('reports whether any descriptors are visible', () {
      expect(
        hasOpenRightSidebarTabs(const [
          RightSidebarTabDescriptor(
            id: 'plugin:video',
            mode: _RightSidebarTestMode.plugin,
            label: 'Video',
            icon: Icons.movie_outlined,
            open: false,
          ),
        ]),
        isFalse,
      );
      expect(
        hasOpenRightSidebarTabs(const [
          RightSidebarTabDescriptor(
            id: 'plugin:video',
            mode: _RightSidebarTestMode.plugin,
            label: 'Video',
            icon: Icons.movie_outlined,
            available: true,
            open: true,
          ),
        ]),
        isTrue,
      );
    });
  });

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

    test('keeps selected Settings mode when the tab is open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.settings,
          todosTabOpen: true,
          reviewTabOpen: true,
          settingsTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.settings,
      );
    });

    test('falls back to Todos when selected Settings is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.settings,
          todosTabOpen: true,
          reviewTabOpen: true,
          settingsTabOpen: false,
          gsdTabAvailable: false,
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

    test('keeps selected plugin mode when plugin tabs are open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.plugin,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasPluginTabs: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.plugin,
      );
    });

    test('falls back from plugin mode when no plugin tabs are open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.plugin,
          todosTabOpen: false,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasPluginTabs: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          superpowerTabAvailable: false,
          superpowerTabOpen: false,
        ),
        ReviewPanelMode.review,
      );
    });
  });
}
