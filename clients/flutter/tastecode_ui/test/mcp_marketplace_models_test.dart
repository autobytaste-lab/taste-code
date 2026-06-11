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
    expect(
        sections.map((section) => section.label), contains('Search the web'));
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

  test('installed provider matching reports connected by provider id or name',
      () {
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

  test('MCP marketplace template parses display capabilities', () {
    final entry = McpMarketplaceTemplate.fromJson({
      'key': 'voice-mcp',
      'id': 'voice-mcp',
      'serverName': 'voice-mcp',
      'name': 'Voice MCP',
      'tools': [
        {
          'name': 'voice_generate',
          'display': {
            'kinds': ['audio'],
            'rendererIds': ['voice.playback'],
            'allowLocalFiles': true,
            'allowRemoteUrls': true,
          },
        },
      ],
    });

    expect(entry.displayCapabilities, hasLength(1));
    expect(entry.displayCapabilities.single.toolName, 'voice_generate');
    expect(entry.displayCapabilities.single.kinds, {PluginRichMediaKind.audio});
  });

  test('plain error mapping hides technical details', () {
    expect(
      beginnerMcpPlainError(
          'template_missing_parameters: missing GITHUB_TOKEN'),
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
