import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  McpMarketplaceTemplate template({
    required String key,
    required String name,
    String description = '',
    String command = '',
    Map<String, String> env = const {},
  }) {
    return McpMarketplaceTemplate(
      key: key,
      name: name,
      description: description,
      transport: '',
      command: command,
      args: const [],
      env: env,
      url: '',
      headers: const {},
      homepage: '',
      sourceUrl: '',
    );
  }

  testWidgets(
      'renders explainer, categories, setup labels, and advanced action',
      (tester) async {
    var advancedTapped = false;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: McpMarketplaceBeginnerView(
              compact: false,
              templates: [
                template(
                  key: 'github',
                  name: 'GitHub',
                  description: 'Manage issues and pull requests',
                ),
                template(
                  key: 'firecrawl',
                  name: 'Firecrawl',
                  description: 'Search and crawl the web',
                  env: {'FIRECRAWL_API_KEY': ''},
                ),
              ],
              providers: const [],
              busyId: null,
              loading: false,
              error: '',
              onConnect: (_) {},
              onAdvanced: () => advancedTapped = true,
              onLoadMarketplace: () {},
            ),
          ),
        ),
      ),
    );

    expect(
      find.textContaining('MCP Providers let TasteCode connect'),
      findsOneWidget,
    );
    expect(find.text('Manage code'), findsOneWidget);
    expect(find.text('Search the web'), findsOneWidget);
    expect(find.text('GitHub'), findsOneWidget);
    expect(find.text('Firecrawl'), findsOneWidget);
    expect(find.text('Sign in'), findsOneWidget);
    expect(find.text('Paste a key'), findsOneWidget);
    expect(find.text('Advanced'), findsOneWidget);

    await tester.tap(find.text('Advanced'));
    expect(advancedTapped, isTrue);
  });

  testWidgets('shows connected state for installed active provider',
      (tester) async {
    final provider = McpProviderItem.fromJson({
      'id': 'marketplace:github',
      'displayName': 'GitHub',
      'description': 'Code hosting',
      'origin': 'marketplace',
      'runtimeName': 'github',
      'transport': 'http',
      'active': true,
      'status': 'ready',
      'authType': 'oauth',
    });

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: McpMarketplaceBeginnerView(
            compact: false,
            templates: [template(key: 'github', name: 'GitHub')],
            providers: [provider],
            busyId: null,
            loading: false,
            error: '',
            onConnect: (_) {},
            onAdvanced: () {},
            onLoadMarketplace: () {},
          ),
        ),
      ),
    );

    expect(find.text('Connected'), findsOneWidget);
    expect(find.text('Connect'), findsNothing);
  });

  testWidgets('connect button calls selected template callback',
      (tester) async {
    McpMarketplaceTemplate? selected;
    final github = template(key: 'github', name: 'GitHub');
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: McpMarketplaceBeginnerView(
            compact: false,
            templates: [github],
            providers: const [],
            busyId: null,
            loading: false,
            error: '',
            onConnect: (template) => selected = template,
            onAdvanced: () {},
            onLoadMarketplace: () {},
          ),
        ),
      ),
    );

    await tester.tap(find.text('Connect'));
    expect(selected, github);
  });
}
