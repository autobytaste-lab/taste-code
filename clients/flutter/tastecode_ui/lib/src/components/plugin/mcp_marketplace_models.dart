// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
  final hasSecretEnv = template.env.keys.any(beginnerMcpLooksLikeSecretKey) ||
      template.env.values.any(beginnerMcpLooksLikeSecretReference) ||
      template.headers.keys.any(beginnerMcpLooksLikeSecretKey) ||
      template.headers.values.any(beginnerMcpLooksLikeSecretReference);
  final hasOAuth = haystack.contains('oauth') ||
      haystack.contains('sign in') ||
      haystack.contains('login') ||
      haystack.contains('githubcopilot.com/mcp');
  if (hasOAuth) {
    return beginnerMcpSignInSetup;
  }
  if (hasSecretEnv ||
      haystack.contains('api key') ||
      haystack.contains('token')) {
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
        (id == key ||
            id.endsWith(':$key') ||
            runtime == key ||
            display == key)) {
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
    ...template.env.values,
    ...template.headers.keys,
    ...template.headers.values,
  ].join(' ').toLowerCase();
}

String beginnerMcpTemplateIconAsset(McpMarketplaceTemplate template) {
  final haystack = beginnerMcpTemplateHaystack(template);
  for (final entry in beginnerMcpIconAssetMatchers.entries) {
    if (entry.key.any(haystack.contains)) {
      return 'assets/mcp_marketplace_icons/${entry.value}.svg';
    }
  }
  return '';
}

const Map<List<String>, String> beginnerMcpIconAssetMatchers = {
  ['github', 'githubcopilot']: 'github',
  ['gitlab']: 'gitlab',
  ['vercel']: 'vercel',
  ['netlify']: 'netlify',
  ['railway']: 'railway',
  ['supabase']: 'supabase',
  ['notion']: 'notion',
  ['google drive', 'googledrive', 'drive.google']: 'googledrive',
  ['chrome', 'browser']: 'googlechrome',
  ['atlassian']: 'atlassian',
  ['jira']: 'jira',
  ['confluence']: 'confluence',
  ['figma']: 'figma',
  ['postgres', 'postgresql']: 'postgresql',
  ['sqlite']: 'sqlite',
  ['cloudflare']: 'cloudflare',
  ['docker']: 'docker',
  ['stripe']: 'stripe',
};

bool beginnerMcpLooksLikeSecretKey(String key) {
  final normalized = key.toLowerCase();
  return normalized.contains('token') ||
      normalized.contains('key') ||
      normalized.contains('secret');
}

bool beginnerMcpLooksLikeSecretReference(String value) {
  final normalized = value.toLowerCase();
  return normalized.contains(r'${') ||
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
  return beginnerMcpTemplateDisplayName(
    a,
  ).toLowerCase().compareTo(beginnerMcpTemplateDisplayName(b).toLowerCase());
}
