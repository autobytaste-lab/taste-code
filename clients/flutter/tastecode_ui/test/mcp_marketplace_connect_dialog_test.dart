import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  McpMarketplaceTemplate template({
    required String key,
    required String name,
    String description = '',
    String command = '',
    String transport = '',
    String url = '',
    Map<String, String> env = const {},
    Map<String, String> headers = const {},
  }) {
    return McpMarketplaceTemplate(
      key: key,
      name: name,
      description: description,
      transport: transport,
      command: command,
      args: const [],
      env: env,
      url: url,
      headers: headers,
      homepage: '',
      sourceUrl: '',
    );
  }

  Future<void> pumpDialog(
    WidgetTester tester, {
    required McpMarketplaceTemplate template,
    required Future<String?> Function(BeginnerMcpConnectInput input) onConnect,
  }) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (context) => Scaffold(
            body: Center(
              child: FilledButton(
                onPressed: () {
                  showDialog<void>(
                    context: context,
                    builder: (_) => McpMarketplaceConnectDialog(
                      template: template,
                      onConnect: onConnect,
                    ),
                  );
                },
                child: const Text('Open'),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
  }

  testWidgets('sign-in provider connects and closes', (tester) async {
    BeginnerMcpConnectInput? captured;
    await pumpDialog(
      tester,
      template: template(
        key: 'github',
        name: 'GitHub',
        description: 'OAuth sign in for repositories',
        transport: 'http',
        url: 'https://api.githubcopilot.com/mcp/',
      ),
      onConnect: (input) async {
        captured = input;
        return null;
      },
    );

    expect(find.text('Connect GitHub'), findsOneWidget);
    expect(find.text('Sign in with GitHub'), findsOneWidget);
    expect(find.text('OAuth'), findsOneWidget);

    await tester.tap(find.text('Sign in with GitHub'));
    await tester.pumpAndSettle();

    expect(captured, isNotNull);
    expect(captured!.template.key, 'github');
    expect(captured!.setupType.kind, BeginnerMcpSetupKind.signIn);
    expect(find.text('Connect GitHub'), findsNothing);
  });

  testWidgets('API key provider captures secret from obscured text field',
      (tester) async {
    BeginnerMcpConnectInput? captured;
    await pumpDialog(
      tester,
      template: template(
        key: 'firecrawl',
        name: 'Firecrawl',
        description: 'Web search API',
        env: {'FIRECRAWL_API_KEY': ''},
      ),
      onConnect: (input) async {
        captured = input;
        return '';
      },
    );

    expect(find.text('Paste your API key'), findsOneWidget);
    expect(find.text('Connect'), findsOneWidget);
    final textField = tester.widget<TextField>(find.byType(TextField));
    expect(textField.obscureText, isTrue);

    await tester.enterText(find.byType(TextField), '  secret-123  ');
    await tester.tap(find.text('Connect'));
    await tester.pumpAndSettle();

    expect(captured, isNotNull);
    expect(captured!.secretValue, 'secret-123');
    expect(captured!.setupType.kind, BeginnerMcpSetupKind.pasteKey);
    expect(find.text('Connect Firecrawl'), findsNothing);
  });

  testWidgets('failure keeps dialog open and changes primary action to Retry',
      (tester) async {
    await pumpDialog(
      tester,
      template: template(
        key: 'github',
        name: 'GitHub',
        description: 'OAuth sign in for repositories',
        transport: 'http',
        url: 'https://api.githubcopilot.com/mcp/',
      ),
      onConnect: (_) async => 'Sign-in did not finish. Please try again.',
    );

    await tester.tap(find.text('Sign in with GitHub'));
    await tester.pumpAndSettle();

    expect(find.text('Connect GitHub'), findsOneWidget);
    expect(
        find.text('Sign-in did not finish. Please try again.'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
  });
}
