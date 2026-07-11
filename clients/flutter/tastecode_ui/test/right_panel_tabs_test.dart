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

    test('separates visible and restorable descriptors', () {
      const tabs = [
        RightSidebarTabDescriptor(
          id: 'todos',
          mode: _RightSidebarTestMode.todos,
          label: 'Todos',
          icon: Icons.task_alt,
          group: RightSidebarTabGroup.defaultTabs,
          open: true,
          pinned: true,
        ),
        RightSidebarTabDescriptor(
          id: 'review',
          mode: _RightSidebarTestMode.review,
          label: 'Review',
          icon: Icons.fact_check_outlined,
          group: RightSidebarTabGroup.defaultTabs,
          open: false,
          restorable: true,
        ),
        RightSidebarTabDescriptor(
          id: 'plugin:video',
          mode: _RightSidebarTestMode.plugin,
          label: 'Video',
          icon: Icons.movie_outlined,
          group: RightSidebarTabGroup.plugin,
          open: false,
        ),
      ];

      expect(visibleRightSidebarTabs(tabs).map((tab) => tab.id), ['todos']);
      expect(restorableRightSidebarTabs(tabs).map((tab) => tab.id), [
        'review',
      ]);
    });

    test('groups tabs by manager group', () {
      final grouped = rightSidebarTabsByGroup(const [
        RightSidebarTabDescriptor(
          id: 'todos',
          mode: _RightSidebarTestMode.todos,
          label: 'Todos',
          icon: Icons.task_alt,
          group: RightSidebarTabGroup.defaultTabs,
        ),
        RightSidebarTabDescriptor(
          id: 'plugin:video',
          mode: _RightSidebarTestMode.plugin,
          label: 'Video',
          icon: Icons.movie_outlined,
          group: RightSidebarTabGroup.plugin,
        ),
      ]);

      expect(grouped[RightSidebarTabGroup.defaultTabs]!.single.id, 'todos');
      expect(grouped[RightSidebarTabGroup.plugin]!.single.id, 'plugin:video');
      expect(rightSidebarTabGroupLabel(RightSidebarTabGroup.plugin), 'Plugins');
    });

    test('bulk close excludes pinned tabs and closed tabs', () {
      var closed = false;
      final closeable = RightSidebarTabDescriptor(
        id: 'plugin:video',
        mode: _RightSidebarTestMode.plugin,
        label: 'Video',
        icon: Icons.movie_outlined,
        group: RightSidebarTabGroup.plugin,
        open: true,
        onClose: () {
          closed = true;
        },
      );
      final pinned = RightSidebarTabDescriptor(
        id: 'todos',
        mode: _RightSidebarTestMode.todos,
        label: 'Todos',
        icon: Icons.task_alt,
        group: RightSidebarTabGroup.defaultTabs,
        open: true,
        pinned: true,
        onClose: () {},
      );
      final closedTab = RightSidebarTabDescriptor(
        id: 'review',
        mode: _RightSidebarTestMode.review,
        label: 'Review',
        icon: Icons.fact_check_outlined,
        open: false,
        onClose: () {},
      );

      expect(rightSidebarCanBulkClose(closeable), isTrue);
      closeable.onClose?.call();
      expect(closed, isTrue);
      expect(rightSidebarCanBulkClose(pinned), isFalse);
      expect(rightSidebarCanBulkClose(closedTab), isFalse);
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.settings,
      );
    });

    test('keeps selected Diagnostics mode when the tab is open', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.diagnostics,
          todosTabOpen: true,
          reviewTabOpen: true,
          diagnosticsTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.diagnostics,
      );
    });

    test('falls back to Todos when selected Diagnostics is closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.diagnostics,
          todosTabOpen: true,
          reviewTabOpen: true,
          diagnosticsTabOpen: false,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.todos,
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.review,
      );
    });

    test('falls back to GSD before AutoByTaste when defaults are closed', () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: true,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.gsd,
      );
    });

    test('keeps selected AutoByTaste mode when the tab is available and open',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.AutoByTaste,
      );
    });

    test(
        'falls back to Todos before AutoByTaste when selected AutoByTaste is closed',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('falls back to AutoByTaste when Todos, Review, and GSD are closed',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.todos,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.AutoByTaste,
      );
    });

    test('falls back to Markdown when no default or workflow tabs are open',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: false,
          reviewTabOpen: false,
          gsdTabAvailable: true,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: true,
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.markdown,
      );
    });

    test(
        'falls back when selected AutoByTaste is unavailable even if open flag is true',
        () {
      expect(
        effectiveReviewPanelMode(
          mode: ReviewPanelMode.AutoByTaste,
          todosTabOpen: true,
          reviewTabOpen: true,
          gsdTabAvailable: false,
          gsdTabOpen: false,
          hasBrowserTabs: false,
          hasMarkdownTabs: false,
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.todos,
      );
    });

    test('selects AutoByTaste when it is the only available open workflow tab',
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
          AutoByTasteTabAvailable: true,
          AutoByTasteTabOpen: true,
        ),
        ReviewPanelMode.AutoByTaste,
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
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
          AutoByTasteTabAvailable: false,
          AutoByTasteTabOpen: false,
        ),
        ReviewPanelMode.review,
      );
    });
  });

  group('upsertBrowserPanelTab', () {
    test('replaces an existing tab for the same URL instead of duplicating',
        () {
      final first = BrowserPanelTabData(
        id: 'http://localhost:3000/',
        uri: Uri.parse('http://localhost:3000/'),
        title: 'localhost',
      );
      final second = BrowserPanelTabData(
        id: 'http://localhost:3000/',
        uri: Uri.parse('http://localhost:3000/'),
        title: 'localhost:3000',
      );
      final other = BrowserPanelTabData(
        id: 'http://localhost:5173/',
        uri: Uri.parse('http://localhost:5173/'),
        title: 'localhost:5173',
      );

      final tabs = upsertBrowserPanelTab([first, other], second);

      expect(tabs, hasLength(2));
      expect(tabs.where((tab) => tab.id == second.id), hasLength(1));
      expect(tabs.last.id, second.id);
    });
  });

  group('AutoByTaste right-sidebar tab ownership', () {
    PluginSummaryItem pluginWithTab({
      required String name,
      required String tabId,
      String title = 'AutoByTaste',
    }) {
      return PluginSummaryItem.fromJson({
        'id': name,
        'name': name,
        'enabled': true,
        'ui': {
          'rightSidebarTabs': [
            {
              'id': tabId,
              'title': title,
              'icon': 'bolt',
              'renderer': 'workflowPanel',
              'defaultOpen': true,
            }
          ],
        },
      });
    }

    test('dedicated AutoByTaste plugin tab is filtered from plugin tabs', () {
      final plugin = pluginWithTab(name: 'AutoByTaste', tabId: 'AutoByTaste');
      final tab = plugin.ui.rightSidebarTabs.single;

      expect(isDedicatedAutoByTastePluginTab(plugin, tab), isTrue);
      expect(isDedicatedBuiltinPluginTab(plugin, tab), isTrue);
      expect(pluginRightSidebarTabs([plugin]), isEmpty);
    });

    test('dedicated Tailscale plugin tab is filtered from plugin tabs', () {
      final plugin = pluginWithTab(
        name: 'tailscale',
        tabId: 'tailscale',
        title: 'Tailscale',
      );
      final tab = plugin.ui.rightSidebarTabs.single;

      expect(isDedicatedTailscalePluginTab(plugin, tab), isTrue);
      expect(isDedicatedBuiltinPluginTab(plugin, tab), isTrue);
      expect(pluginRightSidebarTabs([plugin]), isEmpty);
    });

    test('non-builtin plugin tabs are still available', () {
      final plugin = pluginWithTab(
        name: 'video',
        tabId: 'studio',
        title: 'Video Studio',
      );
      final tab = plugin.ui.rightSidebarTabs.single;

      expect(isDedicatedAutoByTastePluginTab(plugin, tab), isFalse);
      expect(isDedicatedTailscalePluginTab(plugin, tab), isFalse);
      expect(isDedicatedBuiltinPluginTab(plugin, tab), isFalse);
      expect(pluginRightSidebarTabs([plugin]), hasLength(1));
    });
  });
}
