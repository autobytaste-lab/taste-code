# Beginner MCP Provider Marketplace Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a beginner-friendly MCP Providers marketplace that groups providers by use case, shows friendly setup effort, and connects providers through a simple one-step modal while preserving advanced/manual flows.

**Architecture:** Keep `_PluginMarketplacePage` as the orchestration layer for loading catalog/providers and calling existing backend callbacks. Add focused Flutter part files for marketplace classification models, beginner marketplace widgets, and the connect modal. Backend changes are avoided for the first version by deriving category/setup labels from existing `McpMarketplaceTemplate` and `McpProviderItem` fields.

**Tech Stack:** Flutter/Dart UI, existing TasteCode part-file architecture under `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`, Flutter widget tests, existing Go web UI MCP APIs.

---

## File Structure

- Create `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_models.dart`
  - Pure Dart helper types and functions for beginner marketplace category grouping, setup labels, installed-provider matching, and plain-language error mapping.
  - No widget code and no backend calls.

- Create `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_beginner_view.dart`
  - Beginner marketplace page body widgets: explainer, category sections, provider cards, Advanced action.
  - Receives templates/providers/busy state/callbacks from `_PluginMarketplacePage`.

- Create `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_connect_dialog.dart`
  - One-step connect dialog for `Sign in`, `Paste a key`, and `Run locally` setup modes.
  - Calls a passed `Future<String?> Function(McpMarketplaceConnectInput input)` and renders success/failure state.

- Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
  - Add `part` declarations for the three new component files.

- Modify `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`
  - Load marketplace catalog when the MCP Providers tab is opened.
  - Replace the default MCP provider list body with the beginner marketplace view.
  - Add connect-flow handler that uses existing install, OAuth, secret, enable, and refresh callbacks.
  - Keep existing custom/manual install dialog behind **Advanced**.

- Modify or add tests:
  - `clients/flutter/tastecode_ui/test/mcp_marketplace_models_test.dart`
  - `clients/flutter/tastecode_ui/test/mcp_marketplace_connect_dialog_test.dart`
  - `clients/flutter/tastecode_ui/test/mcp_marketplace_beginner_view_test.dart`

---

### Task 1: Add pure marketplace classification and error models

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Test: `clients/flutter/tastecode_ui/test/mcp_marketplace_models_test.dart`

- [ ] **Step 1: Write failing model tests**

Create `clients/flutter/tastecode_ui/test/mcp_marketplace_models_test.dart`:

```dart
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

  test('setup type uses friendly label with technical detail', () {
    final oauth = template(
      key: 'github',
      name: 'GitHub',
      description: 'OAuth sign in for repositories',
      transport: 'http',
      url: 'https://api.githubcopilot.com/mcp/',
    );
    final apiKey = template(
      key: 'firecrawl',
      name: 'Firecrawl',
      description: 'Web search API',
      env: {'FIRECRAWL_API_KEY': ''},
    );
    final local = template(
      key: 'filesystem',
      name: 'Filesystem',
      command: 'npx',
    );

    expect(beginnerMcpSetupTypeFor(oauth).label, 'Sign in');
    expect(beginnerMcpSetupTypeFor(oauth).technicalLabel, 'OAuth');
    expect(beginnerMcpSetupTypeFor(apiKey).label, 'Paste a key');
    expect(beginnerMcpSetupTypeFor(apiKey).technicalLabel, 'API key');
    expect(beginnerMcpSetupTypeFor(local).label, 'Run locally');
    expect(beginnerMcpSetupTypeFor(local).technicalLabel, 'local command');
  });

  test('templates are grouped into beginner use-case categories', () {
    final sections = beginnerMcpMarketplaceSections([
      template(
        key: 'github',
        name: 'GitHub',
        description: 'Manage issues and pull requests',
      ),
      template(
        key: 'firecrawl',
        name: 'Firecrawl',
        description: 'Search and crawl the web',
      ),
      template(
        key: 'railway',
        name: 'Railway',
        description: 'Deploy apps and services',
      ),
    ]);

    expect(sections.map((section) => section.label), contains('Manage code'));
    expect(sections.map((section) => section.label), contains('Search the web'));
    expect(sections.map((section) => section.label), contains('Deploy apps'));
    expect(
      sections
          .singleWhere((section) => section.label == 'Manage code')
          .templates
          .single
          .key,
      'github',
    );
  });

  test('installed provider matching reports connected by provider id or name', () {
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

    expect(
      beginnerMcpInstalledProviderFor(
        template(key: 'github', name: 'GitHub'),
        [provider],
      ),
      provider,
    );
  });

  test('plain error mapping hides technical details', () {
    expect(
      beginnerMcpPlainError('template_missing_parameters: missing GITHUB_TOKEN'),
      'This provider needs a key before it can connect.',
    );
    expect(
      beginnerMcpPlainError('oauth expired while polling'),
      'Sign-in did not finish. Please try again.',
    );
    expect(
      beginnerMcpPlainError('dial tcp provider unreachable'),
      'TasteCode could not reach this provider.',
    );
    expect(
      beginnerMcpPlainError('spawn npx command not found'),
      'This provider could not start on your computer.',
    );
  });
}
```

- [ ] **Step 2: Run model tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/mcp_marketplace_models_test.dart
```

Expected: FAIL because `beginnerMcpSetupTypeFor`, `beginnerMcpMarketplaceSections`, `beginnerMcpInstalledProviderFor`, and `beginnerMcpPlainError` are not defined.

- [ ] **Step 3: Add new part declaration**

Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` and add this near the other component parts, before `plugin_marketplace_page.dart`:

```dart
part 'components/mcp_marketplace_models.dart';
```

- [ ] **Step 4: Implement pure model helpers**

Create `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_models.dart`:

```dart
part of '../tastecode_ui.dart';

enum BeginnerMcpSetupKind {
  signIn,
  pasteKey,
  runLocally,
}

class BeginnerMcpSetupType {
  const BeginnerMcpSetupType({
    required this.kind,
    required this.label,
    required this.technicalLabel,
  });

  final BeginnerMcpSetupKind kind;
  final String label;
  final String technicalLabel;
}

class BeginnerMcpMarketplaceSection {
  const BeginnerMcpMarketplaceSection({
    required this.label,
    required this.description,
    required this.templates,
  });

  final String label;
  final String description;
  final List<McpMarketplaceTemplate> templates;
}

class BeginnerMcpConnectInput {
  const BeginnerMcpConnectInput({
    required this.template,
    required this.setupType,
    this.secretValue = '',
  });

  final McpMarketplaceTemplate template;
  final BeginnerMcpSetupType setupType;
  final String secretValue;
}

const beginnerMcpSignInSetup = BeginnerMcpSetupType(
  kind: BeginnerMcpSetupKind.signIn,
  label: 'Sign in',
  technicalLabel: 'OAuth',
);

const beginnerMcpPasteKeySetup = BeginnerMcpSetupType(
  kind: BeginnerMcpSetupKind.pasteKey,
  label: 'Paste a key',
  technicalLabel: 'API key',
);

const beginnerMcpRunLocallySetup = BeginnerMcpSetupType(
  kind: BeginnerMcpSetupKind.runLocally,
  label: 'Run locally',
  technicalLabel: 'local command',
);

BeginnerMcpSetupType beginnerMcpSetupTypeFor(
  McpMarketplaceTemplate template,
) {
  final haystack = beginnerMcpTemplateHaystack(template);
  final hasSecretEnv = template.env.keys.any(beginnerMcpLooksLikeSecretKey) ||
      template.headers.values.any(beginnerMcpLooksLikeSecretReference);
  final hasOAuth = haystack.contains('oauth') ||
      haystack.contains('sign in') ||
      haystack.contains('login') ||
      haystack.contains('githubcopilot.com/mcp');
  if (hasOAuth) {
    return beginnerMcpSignInSetup;
  }
  if (hasSecretEnv || haystack.contains('api key') || haystack.contains('token')) {
    return beginnerMcpPasteKeySetup;
  }
  if (template.command.trim().isNotEmpty ||
      template.transport.trim().toLowerCase() == 'stdio') {
    return beginnerMcpRunLocallySetup;
  }
  return beginnerMcpSignInSetup;
}

List<BeginnerMcpMarketplaceSection> beginnerMcpMarketplaceSections(
  List<McpMarketplaceTemplate> templates,
) {
  final buckets = <String, List<McpMarketplaceTemplate>>{
    'Manage code': [],
    'Search the web': [],
    'Deploy apps': [],
    'Read documents': [],
    'Work with data': [],
    'Automation': [],
  };
  for (final template in templates) {
    buckets[beginnerMcpCategoryFor(template)]!.add(template);
  }
  return [
    for (final entry in buckets.entries)
      if (entry.value.isNotEmpty)
        BeginnerMcpMarketplaceSection(
          label: entry.key,
          description: beginnerMcpCategoryDescription(entry.key),
          templates: List.unmodifiable(entry.value..sort(compareMcpTemplates)),
        ),
  ];
}

McpProviderItem? beginnerMcpInstalledProviderFor(
  McpMarketplaceTemplate template,
  List<McpProviderItem> providers,
) {
  final key = template.key.trim().toLowerCase();
  final name = template.name.trim().toLowerCase();
  for (final provider in providers) {
    final id = provider.id.trim().toLowerCase();
    final runtime = provider.runtimeName.trim().toLowerCase();
    final display = provider.displayName.trim().toLowerCase();
    if (key.isNotEmpty &&
        (id == key || id.endsWith(':$key') || runtime == key || display == key)) {
      return provider;
    }
    if (name.isNotEmpty && (display == name || runtime == name)) {
      return provider;
    }
  }
  return null;
}

String beginnerMcpPlainError(Object error) {
  final message = error.toString().toLowerCase();
  if (message.contains('missing') ||
      message.contains('secret') ||
      message.contains('credential') ||
      message.contains('api key') ||
      message.contains('token')) {
    return 'This provider needs a key before it can connect.';
  }
  if (message.contains('oauth') ||
      message.contains('sign-in') ||
      message.contains('sign in') ||
      message.contains('expired')) {
    return 'Sign-in did not finish. Please try again.';
  }
  if (message.contains('unreachable') ||
      message.contains('timeout') ||
      message.contains('dial tcp') ||
      message.contains('connection refused')) {
    return 'TasteCode could not reach this provider.';
  }
  if (message.contains('command') ||
      message.contains('spawn') ||
      message.contains('npx') ||
      message.contains('stdio')) {
    return 'This provider could not start on your computer.';
  }
  return 'Could not connect this provider. Please try again.';
}

String beginnerMcpTemplateDisplayName(McpMarketplaceTemplate template) {
  final name = template.name.trim();
  return name.isNotEmpty ? name : template.key.trim();
}

String beginnerMcpTemplateDescription(McpMarketplaceTemplate template) {
  final description = template.description.trim();
  return description.isNotEmpty
      ? description
      : 'Connect TasteCode to ${beginnerMcpTemplateDisplayName(template)}.';
}

String beginnerMcpCategoryFor(McpMarketplaceTemplate template) {
  final haystack = beginnerMcpTemplateHaystack(template);
  if (containsAny(haystack, const [
    'github',
    'gitlab',
    'repository',
    'repo',
    'pull request',
    'issue',
    'code',
  ])) {
    return 'Manage code';
  }
  if (containsAny(haystack, const [
    'web',
    'search',
    'crawl',
    'browser',
    'firecrawl',
    'scrape',
  ])) {
    return 'Search the web';
  }
  if (containsAny(haystack, const [
    'deploy',
    'railway',
    'vercel',
    'netlify',
    'hosting',
    'cloud',
  ])) {
    return 'Deploy apps';
  }
  if (containsAny(haystack, const [
    'docs',
    'document',
    'drive',
    'notion',
    'file',
    'pdf',
  ])) {
    return 'Read documents';
  }
  if (containsAny(haystack, const [
    'data',
    'database',
    'postgres',
    'sqlite',
    'supabase',
    'sheet',
  ])) {
    return 'Work with data';
  }
  return 'Automation';
}

String beginnerMcpCategoryDescription(String label) {
  switch (label) {
    case 'Manage code':
      return 'Connect repositories, issues, and pull requests.';
    case 'Search the web':
      return 'Let TasteCode search, crawl, and read web pages.';
    case 'Deploy apps':
      return 'Connect deployment and hosting tools.';
    case 'Read documents':
      return 'Connect docs, files, and knowledge sources.';
    case 'Work with data':
      return 'Connect databases, sheets, and data tools.';
    default:
      return 'Connect automation tools and services.';
  }
}

String beginnerMcpTemplateHaystack(McpMarketplaceTemplate template) {
  return [
    template.key,
    template.name,
    template.description,
    template.transport,
    template.command,
    template.url,
    template.homepage,
    template.sourceUrl,
    ...template.env.keys,
    ...template.headers.keys,
    ...template.headers.values,
  ].join(' ').toLowerCase();
}

bool beginnerMcpLooksLikeSecretKey(String key) {
  final normalized = key.toLowerCase();
  return normalized.contains('token') ||
      normalized.contains('key') ||
      normalized.contains('secret');
}

bool beginnerMcpLooksLikeSecretReference(String value) {
  final normalized = value.toLowerCase();
  return normalized.contains('\u0000') ||
      normalized.contains('bearer') ||
      normalized.contains('token') ||
      normalized.contains('key');
}

bool containsAny(String haystack, List<String> needles) {
  return needles.any(haystack.contains);
}

int compareMcpTemplates(
  McpMarketplaceTemplate a,
  McpMarketplaceTemplate b,
) {
  return beginnerMcpTemplateDisplayName(a)
      .toLowerCase()
      .compareTo(beginnerMcpTemplateDisplayName(b).toLowerCase());
}
```

- [ ] **Step 5: Fix the placeholder secret-reference bug before running tests**

In `mcp_marketplace_models.dart`, replace the accidental impossible `normalized.contains('\u0000')` check in `beginnerMcpLooksLikeSecretReference` with a dollar-brace environment reference check:

```dart
bool beginnerMcpLooksLikeSecretReference(String value) {
  final normalized = value.toLowerCase();
  return normalized.contains(r'${') ||
      normalized.contains('bearer') ||
      normalized.contains('token') ||
      normalized.contains('key');
}
```

- [ ] **Step 6: Run model tests and format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/mcp_marketplace_models.dart test/mcp_marketplace_models_test.dart
flutter test test/mcp_marketplace_models_test.dart
```

Expected: PASS.

- [ ] **Step 7: Commit model helpers**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_models_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add beginner mcp marketplace models"
```

---

### Task 2: Add one-step connect dialog

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_connect_dialog.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Test: `clients/flutter/tastecode_ui/test/mcp_marketplace_connect_dialog_test.dart`

- [ ] **Step 1: Write failing dialog widget tests**

Create `clients/flutter/tastecode_ui/test/mcp_marketplace_connect_dialog_test.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  McpMarketplaceTemplate template({
    String key = 'github',
    String name = 'GitHub',
    String description = 'Code hosting',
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

  Future<void> pumpDialog(
    WidgetTester tester, {
    required McpMarketplaceTemplate template,
    required Future<String?> Function(dynamic input) onConnect,
  }) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (context) => TextButton(
            onPressed: () => showDialog<void>(
              context: context,
              builder: (context) => McpMarketplaceConnectDialog(
                template: template,
                onConnect: (input) => onConnect(input),
              ),
            ),
            child: const Text('Open'),
          ),
        ),
      ),
    );
    await tester.tap(find.text('Open'));
    await tester.pumpAndSettle();
  }

  testWidgets('sign-in provider shows one sign-in action', (tester) async {
    var called = false;
    await pumpDialog(
      tester,
      template: template(description: 'OAuth sign in'),
      onConnect: (input) async {
        called = true;
        return null;
      },
    );

    expect(find.text('Connect GitHub'), findsOneWidget);
    expect(find.text('Sign in with GitHub'), findsOneWidget);
    expect(find.text('OAuth'), findsOneWidget);

    await tester.tap(find.text('Sign in with GitHub'));
    await tester.pumpAndSettle();

    expect(called, isTrue);
    expect(find.text('Connect GitHub'), findsNothing);
  });

  testWidgets('api key provider shows password field and connect action',
      (tester) async {
    String capturedSecret = '';
    await pumpDialog(
      tester,
      template: template(
        key: 'firecrawl',
        name: 'Firecrawl',
        env: {'FIRECRAWL_API_KEY': ''},
      ),
      onConnect: (input) async {
        capturedSecret = input.secretValue as String;
        return null;
      },
    );

    expect(find.text('Paste your API key'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'secret-value');
    await tester.tap(find.text('Connect'));
    await tester.pumpAndSettle();

    expect(capturedSecret, 'secret-value');
  });

  testWidgets('failure keeps dialog open with plain retry message',
      (tester) async {
    await pumpDialog(
      tester,
      template: template(env: {'GITHUB_TOKEN': ''}),
      onConnect: (_) async => 'Could not connect GitHub. Please try again.',
    );

    await tester.enterText(find.byType(TextField), 'bad-secret');
    await tester.tap(find.text('Connect'));
    await tester.pumpAndSettle();

    expect(find.text('Could not connect GitHub. Please try again.'), findsOneWidget);
    expect(find.text('Retry'), findsOneWidget);
    expect(find.text('Connect GitHub'), findsOneWidget);
  });
}
```

- [ ] **Step 2: Run dialog tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/mcp_marketplace_connect_dialog_test.dart
```

Expected: FAIL because `McpMarketplaceConnectDialog` does not exist.

- [ ] **Step 3: Add part declaration**

Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` and add this after `mcp_marketplace_models.dart`:

```dart
part 'components/mcp_marketplace_connect_dialog.dart';
```

- [ ] **Step 4: Implement the connect dialog**

Create `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_connect_dialog.dart`:

```dart
part of '../tastecode_ui.dart';

class McpMarketplaceConnectDialog extends StatefulWidget {
  const McpMarketplaceConnectDialog({
    required this.template,
    required this.onConnect,
  });

  final McpMarketplaceTemplate template;
  final Future<String?> Function(BeginnerMcpConnectInput input) onConnect;

  @override
  State<McpMarketplaceConnectDialog> createState() =>
      McpMarketplaceConnectDialogState();
}

class McpMarketplaceConnectDialogState
    extends State<McpMarketplaceConnectDialog> {
  final _secretController = TextEditingController();
  bool _busy = false;
  String _error = '';

  @override
  void dispose() {
    _secretController.dispose();
    super.dispose();
  }

  Future<void> _connect() async {
    if (_busy) {
      return;
    }
    final setupType = beginnerMcpSetupTypeFor(widget.template);
    setState(() {
      _busy = true;
      _error = '';
    });
    final error = await widget.onConnect(
      BeginnerMcpConnectInput(
        template: widget.template,
        setupType: setupType,
        secretValue: _secretController.text.trim(),
      ),
    );
    if (!mounted) {
      return;
    }
    if (error == null || error.trim().isEmpty) {
      Navigator.of(context).maybePop();
      return;
    }
    setState(() {
      _busy = false;
      _error = error.trim();
    });
  }

  @override
  Widget build(BuildContext context) {
    final setupType = beginnerMcpSetupTypeFor(widget.template);
    final name = beginnerMcpTemplateDisplayName(widget.template);
    return AlertDialog(
      backgroundColor: tcSurface,
      title: Text('Connect $name', style: const TextStyle(color: tcText)),
      content: SizedBox(
        width: 460,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            McpMarketplaceSetupBadge(setupType: setupType),
            const SizedBox(height: 14),
            _buildStep(setupType, name),
            if (_error.isNotEmpty) ...[
              const SizedBox(height: 14),
              _PluginErrorBanner(message: _error),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: _busy ? null : () => Navigator.of(context).maybePop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _busy ? null : _connect,
          child: _busy
              ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : Text(_error.isNotEmpty ? 'Retry' : _primaryActionLabel(setupType, name)),
        ),
      ],
    );
  }

  Widget _buildStep(BeginnerMcpSetupType setupType, String name) {
    switch (setupType.kind) {
      case BeginnerMcpSetupKind.signIn:
        return Text(
          'Sign in to let TasteCode connect to $name.',
          style: const TextStyle(color: tcMuted, fontSize: 13, height: 1.35),
        );
      case BeginnerMcpSetupKind.pasteKey:
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            const Text(
              'Paste your API key',
              style: TextStyle(
                color: tcText,
                fontSize: 14,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(height: 10),
            TextField(
              controller: _secretController,
              obscureText: true,
              style: const TextStyle(color: tcText, fontSize: 13),
              decoration: InputDecoration(
                hintText: 'API key',
                hintStyle: const TextStyle(color: Color(0xff777777)),
                filled: true,
                fillColor: tcSidebarBackground,
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: tcLine),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: tcLine),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: tcBlue),
                ),
              ),
            ),
          ],
        );
      case BeginnerMcpSetupKind.runLocally:
        return const Text(
          'This provider runs on your computer. TasteCode will connect it using the marketplace setup.',
          style: TextStyle(color: tcMuted, fontSize: 13, height: 1.35),
        );
    }
  }

  String _primaryActionLabel(BeginnerMcpSetupType setupType, String name) {
    switch (setupType.kind) {
      case BeginnerMcpSetupKind.signIn:
        return 'Sign in with $name';
      case BeginnerMcpSetupKind.pasteKey:
      case BeginnerMcpSetupKind.runLocally:
        return 'Connect';
    }
  }
}

class McpMarketplaceSetupBadge extends StatelessWidget {
  const McpMarketplaceSetupBadge({required this.setupType});

  final BeginnerMcpSetupType setupType;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
        decoration: BoxDecoration(
          color: const Color(0x33242424),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(color: tcLine),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              setupType.label,
              style: const TextStyle(
                color: tcText,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(width: 6),
            Text(
              setupType.technicalLabel,
              style: const TextStyle(color: tcMuted, fontSize: 11),
            ),
          ],
        ),
      ),
    );
  }
}
```

- [ ] **Step 5: Run dialog tests and format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/mcp_marketplace_connect_dialog.dart test/mcp_marketplace_connect_dialog_test.dart
flutter test test/mcp_marketplace_connect_dialog_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit connect dialog**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_connect_dialog.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_connect_dialog_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add beginner mcp connect dialog"
```

---

### Task 3: Add beginner marketplace category view

**Files:**
- Create: `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_beginner_view.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart`
- Test: `clients/flutter/tastecode_ui/test/mcp_marketplace_beginner_view_test.dart`

- [ ] **Step 1: Write failing beginner view tests**

Create `clients/flutter/tastecode_ui/test/mcp_marketplace_beginner_view_test.dart`:

```dart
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

  testWidgets('renders explainer, categories, setup labels, and advanced action',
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

    expect(find.textContaining('MCP Providers let TasteCode connect'), findsOneWidget);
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

  testWidgets('shows connected state for installed active provider', (tester) async {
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

  testWidgets('connect button calls selected template callback', (tester) async {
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
```

- [ ] **Step 2: Run beginner view tests and verify they fail**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/mcp_marketplace_beginner_view_test.dart
```

Expected: FAIL because `McpMarketplaceBeginnerView` does not exist.

- [ ] **Step 3: Add part declaration**

Modify `clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart` and add this after `mcp_marketplace_connect_dialog.dart`:

```dart
part 'components/mcp_marketplace_beginner_view.dart';
```

- [ ] **Step 4: Implement beginner marketplace view**

Create `clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_beginner_view.dart`:

```dart
part of '../tastecode_ui.dart';

class McpMarketplaceBeginnerView extends StatelessWidget {
  const McpMarketplaceBeginnerView({
    required this.compact,
    required this.templates,
    required this.providers,
    required this.busyId,
    required this.loading,
    required this.error,
    required this.onConnect,
    required this.onAdvanced,
    required this.onLoadMarketplace,
  });

  final bool compact;
  final List<McpMarketplaceTemplate> templates;
  final List<McpProviderItem> providers;
  final String? busyId;
  final bool loading;
  final String error;
  final ValueChanged<McpMarketplaceTemplate> onConnect;
  final VoidCallback onAdvanced;
  final VoidCallback onLoadMarketplace;

  @override
  Widget build(BuildContext context) {
    final sections = beginnerMcpMarketplaceSections(templates);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Text(
            'Connect TasteCode to your tools',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: tcText,
              fontSize: compact ? 16 : 18,
              fontWeight: tcAppFontWeight,
              letterSpacing: 0,
              height: 1.08,
            ),
          ),
        ),
        SizedBox(height: compact ? 10 : 12),
        const Text(
          'MCP Providers let TasteCode connect to apps and tools, so it can search, read, deploy, or manage work for you.',
          textAlign: TextAlign.center,
          style: TextStyle(color: tcMuted, fontSize: 13, height: 1.35),
        ),
        SizedBox(height: compact ? 16 : 22),
        Row(
          children: [
            Expanded(
              child: _PluginTopButton(
                icon: Icons.refresh,
                label: loading ? 'Loading' : 'Refresh marketplace',
                busy: loading,
                onTap: loading ? null : onLoadMarketplace,
              ),
            ),
            const SizedBox(width: 10),
            _PluginTopButton(
              icon: Icons.tune,
              label: 'Advanced',
              onTap: busyId == null ? onAdvanced : null,
            ),
          ],
        ),
        if (error.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _PluginErrorBanner(message: error.trim()),
        ],
        const SizedBox(height: 18),
        if (loading && templates.isEmpty)
          const Center(
            child: SizedBox(
              width: 26,
              height: 26,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
          )
        else if (templates.isEmpty)
          const _PluginEmptyState(label: 'No marketplace providers found.')
        else
          for (final section in sections) ...[
            McpMarketplaceCategorySection(
              section: section,
              providers: providers,
              busyId: busyId,
              compact: compact,
              onConnect: onConnect,
            ),
            SizedBox(height: compact ? 18 : 24),
          ],
      ],
    );
  }
}

class McpMarketplaceCategorySection extends StatelessWidget {
  const McpMarketplaceCategorySection({
    required this.section,
    required this.providers,
    required this.busyId,
    required this.compact,
    required this.onConnect,
  });

  final BeginnerMcpMarketplaceSection section;
  final List<McpProviderItem> providers;
  final String? busyId;
  final bool compact;
  final ValueChanged<McpMarketplaceTemplate> onConnect;

  @override
  Widget build(BuildContext context) {
    final cards = [
      for (final template in section.templates)
        McpMarketplaceBeginnerCard(
          template: template,
          provider: beginnerMcpInstalledProviderFor(template, providers),
          busyId: busyId,
          onConnect: () => onConnect(template),
        ),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(
          section.label,
          style: const TextStyle(
            color: tcText,
            fontSize: 14,
            fontWeight: tcAppFontWeight,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          section.description,
          style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.3),
        ),
        const SizedBox(height: 10),
        if (compact)
          Column(children: cards)
        else
          Wrap(
            spacing: 12,
            runSpacing: 12,
            children: [
              for (final card in cards) SizedBox(width: 300, child: card),
            ],
          ),
      ],
    );
  }
}

class McpMarketplaceBeginnerCard extends StatelessWidget {
  const McpMarketplaceBeginnerCard({
    required this.template,
    required this.provider,
    required this.busyId,
    required this.onConnect,
  });

  final McpMarketplaceTemplate template;
  final McpProviderItem? provider;
  final String? busyId;
  final VoidCallback onConnect;

  @override
  Widget build(BuildContext context) {
    final setupType = beginnerMcpSetupTypeFor(template);
    final connected = provider?.active == true && provider?.isReady == true;
    final busy = busyId == 'mcp-marketplace-connect:${template.key}';
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: tcSidebarBackground,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: connected ? tcGreen : tcLine),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  beginnerMcpTemplateDisplayName(template),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: tcText,
                    fontSize: 14,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ),
              if (connected)
                const Icon(Icons.check_circle, color: tcGreen, size: 18),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            beginnerMcpTemplateDescription(template),
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.3),
          ),
          const SizedBox(height: 12),
          McpMarketplaceSetupBadge(setupType: setupType),
          const SizedBox(height: 12),
          Align(
            alignment: Alignment.centerRight,
            child: _PluginTopButton(
              icon: connected ? Icons.check : Icons.add,
              label: connected ? 'Connected' : busy ? 'Connecting' : 'Connect',
              busy: busy,
              onTap: connected || busy || busyId != null ? null : onConnect,
            ),
          ),
        ],
      ),
    );
  }
}
```

- [ ] **Step 5: Run beginner view tests and format**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/tastecode_ui.dart lib/src/components/mcp_marketplace_beginner_view.dart test/mcp_marketplace_beginner_view_test.dart
flutter test test/mcp_marketplace_beginner_view_test.dart
```

Expected: PASS.

- [ ] **Step 6: Commit beginner view**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_beginner_view.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_beginner_view_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add beginner mcp marketplace view"
```

---

### Task 4: Wire beginner view into MCP Providers page

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`
- Test: existing tests plus manual smoke check

- [ ] **Step 1: Add catalog load trigger when MCP tab is selected**

In `_PluginMarketplacePageState`, add this helper near `_handleSearchChanged()`:

```dart
void _selectTab(_PluginMarketplaceTab tab) {
  if (_tab == tab) {
    return;
  }
  setState(() {
    _tab = tab;
    _selectedPluginId = '';
    _selectedMcpProviderId = '';
  });
  if (tab == _PluginMarketplaceTab.mcpProviders) {
    if (!_mcpProvidersLoaded) {
      unawaited(_refreshMcpProviders());
    }
    if (!_mcpCatalogLoaded) {
      unawaited(_loadMcpMarketplaceCatalog());
    }
  }
}
```

Find tab-selection callbacks in `plugin_marketplace_page.dart` that currently assign `_tab = ...` directly. Replace those assignments with `_selectTab(...)`. The expected pattern should become:

```dart
onTap: () => _selectTab(_PluginMarketplaceTab.mcpProviders),
```

- [ ] **Step 2: Add beginner connect handler**

In `_PluginMarketplacePageState`, add this method near `_openMcpMarketplaceInstallDialog`:

```dart
Future<void> _openBeginnerMcpConnectDialog(
  McpMarketplaceTemplate template,
) async {
  if (_busyId != null) {
    return;
  }
  await showDialog<void>(
    context: context,
    builder: (context) => McpMarketplaceConnectDialog(
      template: template,
      onConnect: _connectBeginnerMcpProvider,
    ),
  );
}

Future<String?> _connectBeginnerMcpProvider(
  BeginnerMcpConnectInput input,
) async {
  if (_busyId != null) {
    return 'TasteCode is already connecting another provider. Please try again.';
  }
  final template = input.template;
  setState(() {
    _busyId = 'mcp-marketplace-connect:${template.key}';
    _error = null;
  });
  try {
    final request = McpProviderInstallTemplateRequest(
      template: template,
      secretEnv: _secretEnvForBeginnerConnect(input),
      enabled: true,
    );
    final result = await widget.onInstallMcpProviderTemplate(request);
    final doctor = await _loadMcpDoctorQuietly();
    if (!mounted) {
      return null;
    }
    setState(() {
      _mcpProviders = result.providers.providers;
      if (doctor != null) {
        _mcpDoctor = doctor;
      }
      _mcpProvidersLoaded = true;
      _selectedMcpProviderId = '';
      _tab = _PluginMarketplaceTab.mcpProviders;
      _clearMissingSelectedMcpProvider();
    });
    return null;
  } catch (error) {
    return beginnerMcpPlainError(error);
  } finally {
    if (mounted) {
      setState(() {
        _busyId = null;
      });
    }
  }
}

Map<String, String> _secretEnvForBeginnerConnect(
  BeginnerMcpConnectInput input,
) {
  final secret = input.secretValue.trim();
  if (secret.isEmpty) {
    return const {};
  }
  final secretKey = input.template.env.keys.firstWhere(
    beginnerMcpLooksLikeSecretKey,
    orElse: () => '',
  );
  if (secretKey.trim().isEmpty) {
    return const {};
  }
  return {secretKey: secret};
}
```

- [ ] **Step 3: Replace MCP providers content body with beginner view**

In `_buildMcpProvidersContent`, keep `final loading = ...`, then replace the body after the title with this structure:

```dart
    return McpMarketplaceBeginnerView(
      compact: compact,
      templates: _mcpCatalogTemplates,
      providers: providers,
      busyId: _busyId,
      loading: loading || _busyId == '__mcp_catalog__',
      error: _error ?? '',
      onConnect: (template) => unawaited(_openBeginnerMcpConnectDialog(template)),
      onAdvanced: _busyId == null ? _openMcpAdvancedMenu : () {},
      onLoadMarketplace: () {
        if (_busyId == null) {
          unawaited(_loadMcpMarketplaceCatalog());
          if (!_mcpProvidersLoaded) {
            unawaited(_refreshMcpProviders());
          }
        }
      },
    );
```

Then add `_openMcpAdvancedMenu` near `_openMcpCustomRemoteDialog`:

```dart
void _openMcpAdvancedMenu() {
  showModalBottomSheet<void>(
    context: context,
    backgroundColor: tcSurface,
    builder: (context) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          ListTile(
            leading: const Icon(Icons.storefront_outlined, color: tcText),
            title: const Text('Browse raw marketplace', style: TextStyle(color: tcText)),
            subtitle: const Text(
              'Open the existing template installer.',
              style: TextStyle(color: tcMuted),
            ),
            onTap: () {
              Navigator.of(context).pop();
              unawaited(_openMcpMarketplaceDialog());
            },
          ),
          ListTile(
            leading: const Icon(Icons.link, color: tcText),
            title: const Text('Add custom MCP provider', style: TextStyle(color: tcText)),
            subtitle: const Text(
              'Use a URL, server key, headers, or advanced settings.',
              style: TextStyle(color: tcMuted),
            ),
            onTap: () {
              Navigator.of(context).pop();
              unawaited(_openMcpCustomRemoteDialog());
            },
          ),
        ],
      ),
    ),
  );
}
```

- [ ] **Step 4: Resolve compile details**

Run analyzer to find any direct replacement mistakes:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze lib/src/components/plugin_marketplace_page.dart lib/src/components/mcp_marketplace_beginner_view.dart lib/src/components/mcp_marketplace_connect_dialog.dart lib/src/components/mcp_marketplace_models.dart
```

Expected: no analyzer errors. If there are errors from `onAdvanced` accepting a nullable callback, change `McpMarketplaceBeginnerView.onAdvanced` to `VoidCallback?` and guard it in the Advanced button.

- [ ] **Step 5: Run focused Flutter tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/mcp_marketplace_models_test.dart test/mcp_marketplace_connect_dialog_test.dart test/mcp_marketplace_beginner_view_test.dart test/mcp_connect_plugin_ui_test.dart
```

Expected: PASS.

- [ ] **Step 6: Format and commit page wiring**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart format lib/src/components/plugin_marketplace_page.dart
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart
git -C /Users/dev/autobytaste/taste-code commit -m "feat: wire beginner mcp marketplace flow"
```

---

### Task 5: Add page-wiring regression checks

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart` if checks uncover wiring gaps
- Test: existing focused tests from Tasks 1-3 and `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`

- [ ] **Step 1: Run focused regression tests after page wiring**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/mcp_marketplace_models_test.dart \
  test/mcp_marketplace_connect_dialog_test.dart \
  test/mcp_marketplace_beginner_view_test.dart \
  test/mcp_connect_plugin_ui_test.dart
```

Expected: PASS.

- [ ] **Step 2: Add one page-wiring assertion to an accessible app-level test if needed**

If there is an existing public app/widget harness in `test/widget_test.dart` that can open the marketplace without private class access, add this assertion after navigating to MCP Providers:

```dart
expect(find.textContaining('MCP Providers let TasteCode connect'), findsOneWidget);
expect(find.text('Advanced'), findsOneWidget);
```

If no public harness exists, do not add a brittle private-widget test. The focused tests from Tasks 1-3 plus analyzer coverage are the automated acceptance tests for this feature.

- [ ] **Step 3: Commit page-wiring regression changes if any test file changed**

If Step 2 changed an existing test, run:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/widget_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "test: cover beginner mcp marketplace wiring"
```

Expected: skip this commit if Step 2 did not change tests.

---

### Task 6: Final verification and cleanup

**Files:**
- Verify: all modified Flutter files and tests

- [ ] **Step 1: Run focused analyzer**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
dart analyze \
  lib/src/tastecode_ui.dart \
  lib/src/components/mcp_marketplace_models.dart \
  lib/src/components/mcp_marketplace_connect_dialog.dart \
  lib/src/components/mcp_marketplace_beginner_view.dart \
  lib/src/components/plugin_marketplace_page.dart
```

Expected: no analyzer errors.

- [ ] **Step 2: Run focused tests**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test \
  test/mcp_marketplace_models_test.dart \
  test/mcp_marketplace_connect_dialog_test.dart \
  test/mcp_marketplace_beginner_view_test.dart \
  test/mcp_marketplace_page_test.dart \
  test/mcp_connect_plugin_ui_test.dart \
  test/runtime_models_test.dart
```

Expected: PASS.

- [ ] **Step 3: Inspect git diff for accidental unrelated changes**

Run:

```bash
git -C /Users/dev/autobytaste/taste-code status --short
git -C /Users/dev/autobytaste/taste-code diff --stat
```

Expected: only intended Flutter marketplace/model/test files are changed, plus existing unrelated working tree changes if they were already present before implementation. Do not commit unrelated pre-existing files unless they are part of this feature.

- [ ] **Step 4: Commit final cleanup if needed**

If Step 1 or Step 2 required fixes after the previous commits, commit only those fixes:

```bash
git -C /Users/dev/autobytaste/taste-code add \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/tastecode_ui.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_models.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_connect_dialog.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/mcp_marketplace_beginner_view.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_models_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_connect_dialog_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_beginner_view_test.dart \
  /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/test/mcp_marketplace_page_test.dart
git -C /Users/dev/autobytaste/taste-code commit -m "chore: finalize beginner mcp marketplace"
```

Expected: no commit is needed if all previous task commits already contain the final passing state.

---

## Self-Review

- Spec coverage:
  - Category browsing: Task 1 model grouping, Task 3 view, Task 4 page wiring.
  - Friendly setup labels with technical detail: Task 1 setup model, Task 2 dialog, Task 3 cards.
  - One-step connect modal: Task 2 and Task 4.
  - Success closes modal and card becomes Connected: Task 2 dialog behavior, Task 3 connected card, Task 4 provider refresh.
  - Failure shows one plain-language error with Retry: Task 1 error mapper, Task 2 dialog test/implementation.
  - Advanced/manual flow preserved behind Advanced: Task 3 Advanced button, Task 4 bottom sheet to existing dialogs.
  - Minimal backend changes: plan avoids backend modifications.

- Placeholder scan: no task uses TBD/TODO/fill-in placeholders. The plan avoids testing private widgets directly; focused public helper/widget tests cover the new units, and page wiring is checked by analyzer plus existing accessible regression tests.

- Type consistency: `BeginnerMcpSetupType`, `BeginnerMcpConnectInput`, `McpMarketplaceConnectDialog`, and `McpMarketplaceBeginnerView` are defined before page wiring uses them. Function names are consistent across tasks.
