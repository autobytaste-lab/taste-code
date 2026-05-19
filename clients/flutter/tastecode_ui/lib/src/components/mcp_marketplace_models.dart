part of '../tastecode_ui.dart';

enum BeginnerMcpSetupKind { signIn, pasteKey, runLocally }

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
  final envRequiresSecret = template.env.entries.any(
    (entry) =>
        beginnerMcpLooksLikeSecretKey(entry.key) ||
        beginnerMcpLooksLikeSecretReference(entry.value),
  );
  final headersRequireSecret = template.headers.entries.any(
    (entry) =>
        beginnerMcpLooksLikeSecretKey(entry.key) ||
        beginnerMcpLooksLikeSecretReference(entry.value),
  );
  final looksOAuth = containsAny(haystack, const [
    'oauth',
    'sign in',
    'signin',
    'login',
    'githubcopilot',
    'github',
  ]);

  if (looksOAuth && !envRequiresSecret) {
    return beginnerMcpSignInSetup;
  }
  if (envRequiresSecret || headersRequireSecret) {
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
  final grouped = <String, List<McpMarketplaceTemplate>>{};
  for (final template in templates) {
    final category = beginnerMcpCategoryFor(template);
    grouped
        .putIfAbsent(category, () => <McpMarketplaceTemplate>[])
        .add(template);
  }

  final sections = <BeginnerMcpMarketplaceSection>[];
  for (final label in _beginnerMcpCategoryOrder) {
    final categoryTemplates = grouped.remove(label);
    if (categoryTemplates == null || categoryTemplates.isEmpty) {
      continue;
    }
    categoryTemplates.sort(compareMcpTemplates);
    sections.add(
      BeginnerMcpMarketplaceSection(
        label: label,
        description: beginnerMcpCategoryDescription(label),
        templates: List.unmodifiable(categoryTemplates),
      ),
    );
  }

  final remainingLabels = grouped.keys.toList()..sort();
  for (final label in remainingLabels) {
    final categoryTemplates = grouped[label]!..sort(compareMcpTemplates);
    sections.add(
      BeginnerMcpMarketplaceSection(
        label: label,
        description: beginnerMcpCategoryDescription(label),
        templates: List.unmodifiable(categoryTemplates),
      ),
    );
  }
  return List.unmodifiable(sections);
}

McpProviderItem? beginnerMcpInstalledProviderFor(
  McpMarketplaceTemplate template,
  List<McpProviderItem> providers,
) {
  final templateKey = _beginnerMcpToken(template.key);
  final templateName =
      _beginnerMcpToken(beginnerMcpTemplateDisplayName(template));
  if (templateKey.isEmpty && templateName.isEmpty) {
    return null;
  }

  for (final provider in providers) {
    final fields = [
      provider.id,
      provider.displayName,
      provider.declaredName,
      provider.runtimeName,
      provider.pluginName,
    ].map(_beginnerMcpToken).where((value) => value.isNotEmpty);
    for (final field in fields) {
      if (_beginnerMcpTokenMatches(field, templateKey) ||
          _beginnerMcpTokenMatches(field, templateName)) {
        return provider;
      }
    }
  }
  return null;
}

String beginnerMcpPlainError(Object error) {
  final text = error.toString().trim();
  final normalized = text.toLowerCase();
  if (containsAny(normalized, const [
    'template_missing_parameters',
    'missing token',
    'missing secret',
    'missing api key',
    'missing key',
  ])) {
    return 'This provider needs a key before it can connect.';
  }
  if (containsAny(normalized, const [
    'oauth',
    'sign-in',
    'sign in',
    'signin',
    'expired',
    'authorization',
  ])) {
    return 'Sign-in did not finish. Please try again.';
  }
  if (containsAny(normalized, const [
    'dial tcp',
    'unreachable',
    'connection refused',
    'connection reset',
    'timeout',
    'timed out',
    'network is unreachable',
  ])) {
    return 'TasteCode could not reach this provider.';
  }
  if (containsAny(normalized, const [
    'spawn',
    'command not found',
    'executable file not found',
    'enoent',
  ])) {
    return 'This provider could not start on your computer.';
  }
  return text.isEmpty ? 'Something went wrong. Please try again.' : text;
}

String beginnerMcpTemplateDisplayName(McpMarketplaceTemplate template) {
  final name = template.name.trim();
  if (name.isNotEmpty) {
    return name;
  }
  final key = template.key.trim();
  if (key.isEmpty) {
    return 'MCP provider';
  }
  return key
      .split(RegExp(r'[-_\s]+'))
      .where((part) => part.isNotEmpty)
      .map((part) => part[0].toUpperCase() + part.substring(1))
      .join(' ');
}

String beginnerMcpTemplateDescription(McpMarketplaceTemplate template) {
  final description = template.description.trim();
  if (description.isNotEmpty) {
    return description;
  }
  return 'Connect ${beginnerMcpTemplateDisplayName(template)} to TasteCode.';
}

String beginnerMcpCategoryFor(McpMarketplaceTemplate template) {
  final haystack = beginnerMcpTemplateHaystack(template);
  if (containsAny(haystack, const [
    'github',
    'gitlab',
    'bitbucket',
    'issue',
    'pull request',
    'repository',
    'repo',
    'code',
  ])) {
    return 'Manage code';
  }
  if (containsAny(haystack, const [
    'firecrawl',
    'search',
    'crawl',
    'browser',
    'web',
  ])) {
    return 'Search the web';
  }
  if (containsAny(haystack, const [
    'railway',
    'deploy',
    'deployment',
    'hosting',
    'vercel',
    'netlify',
  ])) {
    return 'Deploy apps';
  }
  return 'More providers';
}

String beginnerMcpCategoryDescription(String category) {
  switch (category) {
    case 'Manage code':
      return 'Work with repositories, issues, pull requests, and code hosting.';
    case 'Search the web':
      return 'Find, search, and crawl web content from your conversations.';
    case 'Deploy apps':
      return 'Ship, host, and manage applications from TasteCode.';
    default:
      return 'Connect more tools and services to TasteCode.';
  }
}

String beginnerMcpTemplateHaystack(McpMarketplaceTemplate template) {
  return [
    template.key,
    template.name,
    template.description,
    template.transport,
    template.command,
    template.args.join(' '),
    template.env.keys.join(' '),
    template.env.values.join(' '),
    template.url,
    template.headers.keys.join(' '),
    template.headers.values.join(' '),
    template.homepage,
    template.sourceUrl,
  ].join(' ').toLowerCase();
}

bool beginnerMcpLooksLikeSecretKey(String value) {
  final normalized = value.trim().toLowerCase();
  if (normalized.isEmpty) {
    return false;
  }
  return containsAny(normalized, const [
    'api_key',
    'apikey',
    'access_key',
    'secret',
    'token',
    'pat',
    'bearer',
  ]);
}

bool beginnerMcpLooksLikeSecretReference(String value) {
  final normalized = value.trim().toLowerCase();
  return normalized.contains(r'${');
}

bool containsAny(String text, Iterable<String> needles) {
  final normalized = text.toLowerCase();
  return needles.any((needle) => normalized.contains(needle.toLowerCase()));
}

int compareMcpTemplates(McpMarketplaceTemplate a, McpMarketplaceTemplate b) {
  final categoryComparison = _beginnerMcpCategoryRank(
    beginnerMcpCategoryFor(a),
  ).compareTo(_beginnerMcpCategoryRank(beginnerMcpCategoryFor(b)));
  if (categoryComparison != 0) {
    return categoryComparison;
  }
  return beginnerMcpTemplateDisplayName(
    a,
  ).toLowerCase().compareTo(beginnerMcpTemplateDisplayName(b).toLowerCase());
}

const _beginnerMcpCategoryOrder = [
  'Manage code',
  'Search the web',
  'Deploy apps',
  'More providers',
];

int _beginnerMcpCategoryRank(String label) {
  final index = _beginnerMcpCategoryOrder.indexOf(label);
  return index == -1 ? _beginnerMcpCategoryOrder.length : index;
}

String _beginnerMcpToken(String value) =>
    value.toLowerCase().replaceAll(RegExp(r'[^a-z0-9]+'), '');

bool _beginnerMcpTokenMatches(String field, String templateToken) {
  if (field.isEmpty || templateToken.isEmpty) {
    return false;
  }
  return field == templateToken ||
      field == 'marketplace$templateToken' ||
      field.contains(templateToken) ||
      templateToken.contains(field);
}
