part of '../tastecode_ui.dart';

class _McpProviderList extends StatelessWidget {
  const _McpProviderList({
    required this.providers,
    required this.busyId,
    required this.compact,
    required this.onOpen,
    required this.onToggle,
  });

  final List<McpProviderItem> providers;
  final String? busyId;
  final bool compact;
  final ValueChanged<McpProviderItem> onOpen;
  final ValueChanged<McpProviderItem> onToggle;

  @override
  Widget build(BuildContext context) {
    if (compact) {
      return Column(
        children: [
          for (final provider in providers)
            _McpProviderCard(
              provider: provider,
              busyId: busyId,
              onOpen: () => onOpen(provider),
              onToggle: () => onToggle(provider),
            ),
        ],
      );
    }
    final left = <McpProviderItem>[];
    final right = <McpProviderItem>[];
    for (var i = 0; i < providers.length; i += 1) {
      (i.isEven ? left : right).add(providers[i]);
    }
    Widget columnFor(List<McpProviderItem> items) {
      return Column(
        children: [
          for (final provider in items)
            _McpProviderCard(
              provider: provider,
              busyId: busyId,
              onOpen: () => onOpen(provider),
              onToggle: () => onToggle(provider),
            ),
        ],
      );
    }

    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(child: columnFor(left)),
        const SizedBox(width: 24),
        Expanded(child: columnFor(right)),
      ],
    );
  }
}

class _McpProviderCard extends StatelessWidget {
  const _McpProviderCard({
    required this.provider,
    required this.busyId,
    required this.onOpen,
    required this.onToggle,
  });

  final McpProviderItem provider;
  final String? busyId;
  final VoidCallback onOpen;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    final busy = busyId == 'mcp-provider:${provider.id}';
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onOpen,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 60),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 8),
            child: Row(
              children: [
                _McpProviderStatusIcon(provider: provider, size: 38),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      _McpProviderCardTitle(provider: provider),
                      const SizedBox(height: 4),
                      _McpProviderCardSubtitle(provider: provider),
                    ],
                  ),
                ),
                const SizedBox(width: 8),
                _PluginInstallControl(
                  enabled: provider.active,
                  busy: busy,
                  onTap: onToggle,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _McpProviderCardTitle extends StatelessWidget {
  const _McpProviderCardTitle({required this.provider});

  final McpProviderItem provider;

  @override
  Widget build(BuildContext context) {
    return Text(
      provider.displayName,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: TextStyle(
        color: context.tcPalette.text,
        fontSize: 13,
        fontWeight: tcAppFontWeight,
        height: 1.1,
        letterSpacing: 0,
      ),
    );
  }
}

class _McpProviderCardSubtitle extends StatelessWidget {
  const _McpProviderCardSubtitle({required this.provider});

  final McpProviderItem provider;

  @override
  Widget build(BuildContext context) {
    final description = provider.description.trim();
    final subtitle =
        description.isNotEmpty ? description : 'No description provided';
    return Text(
      subtitle,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: const TextStyle(
        color: Color(0xffababab),
        fontSize: 12,
        fontWeight: tcAppFontWeight,
        height: 1.16,
      ),
    );
  }
}

class _McpProviderCardMeta extends StatelessWidget {
  const _McpProviderCardMeta({
    required this.provider,
    required this.toolText,
    required this.promptText,
    required this.resourceText,
  });

  final McpProviderItem provider;
  final String toolText;
  final String promptText;
  final String resourceText;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      children: [
        _McpProviderPill(
          label: _mcpProviderStatusLabel(provider),
          color: _mcpProviderStatusColor(provider),
        ),
        _McpProviderPill(label: _mcpProviderOriginLabel(provider.origin)),
        if (provider.transport.trim().isNotEmpty)
          _McpProviderPill(label: provider.transport.trim()),
        _McpProviderPill(label: toolText),
        if (provider.promptCount > 0) _McpProviderPill(label: promptText),
        if (provider.resourceCount > 0) _McpProviderPill(label: resourceText),
      ],
    );
  }
}

class _McpProviderDetailHeader extends StatelessWidget {
  const _McpProviderDetailHeader({
    required this.provider,
    required this.diagnostic,
    required this.busyId,
    required this.onToggle,
    required this.onRetry,
    required this.onOAuth,
  });

  final McpProviderItem provider;
  final McpReadinessDiagnostic? diagnostic;
  final String? busyId;
  final VoidCallback onToggle;
  final VoidCallback onRetry;
  final VoidCallback? onOAuth;

  @override
  Widget build(BuildContext context) {
    final busy = busyId == 'mcp-provider:${provider.id}' ||
        busyId == 'mcp-provider-retry:${provider.id}' ||
        busyId == 'mcp-provider-oauth:${provider.id}';
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: context.tcPalette.panelSoft,
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _McpProviderStatusIcon(provider: provider, size: 34),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  provider.displayName,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 18,
                    fontWeight: tcAppFontWeight,
                    letterSpacing: 0,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  provider.runtimeName,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 12),
                ),
                const SizedBox(height: 10),
                _McpProviderCardMeta(
                  provider: provider,
                  toolText: _mcpProviderToolSummary(provider),
                  promptText: provider.promptCount == 1
                      ? '1 prompt'
                      : '${provider.promptCount} prompts',
                  resourceText: provider.resourceCount == 1
                      ? '1 resource'
                      : '${provider.resourceCount} resources',
                ),
                if (diagnostic?.hasNextAction ?? false) ...[
                  const SizedBox(height: 10),
                  _McpProviderInlineAction(diagnostic: diagnostic!),
                ],
              ],
            ),
          ),
          const SizedBox(width: 12),
          if (busy)
            const SizedBox(
              width: 22,
              height: 22,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          else
            Wrap(
              spacing: 8,
              runSpacing: 8,
              alignment: WrapAlignment.end,
              children: [
                if (onOAuth != null)
                  _McpProviderHeaderButton(
                    icon: Icons.login,
                    label: 'OAuth',
                    onTap: onOAuth,
                  ),
                _McpProviderHeaderButton(
                  icon: Icons.refresh,
                  label: 'Retry',
                  onTap: onRetry,
                ),
                _McpProviderHeaderButton(
                  icon: provider.active ? Icons.toggle_on : Icons.toggle_off,
                  label: provider.active ? 'Disable' : 'Enable',
                  onTap: onToggle,
                ),
              ],
            ),
        ],
      ),
    );
  }
}

class _McpProviderDetailBody extends StatelessWidget {
  const _McpProviderDetailBody({
    required this.provider,
    required this.diagnostic,
    required this.compact,
    required this.busyId,
    required this.onSetSecret,
    required this.onSetApprovalPolicy,
  });

  final McpProviderItem provider;
  final McpReadinessDiagnostic? diagnostic;
  final bool compact;
  final String? busyId;
  final ValueChanged<McpProviderMissingSecret> onSetSecret;
  final ValueChanged<String> onSetApprovalPolicy;

  @override
  Widget build(BuildContext context) {
    final details = _McpProviderDetailFields(
      provider: provider,
      busyId: busyId,
      onSetApprovalPolicy: onSetApprovalPolicy,
    );
    final authPanel = _McpProviderAuthPanel(
      provider: provider,
      diagnostic: diagnostic,
    );
    final tools = _McpProviderTools(provider: provider);
    final prompts = _McpProviderPrompts(provider: provider);
    final resources = _McpProviderResources(provider: provider);
    if (compact) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          details,
          const SizedBox(height: 12),
          authPanel,
          if (provider.missingSecrets.isNotEmpty) ...[
            const SizedBox(height: 12),
            _McpProviderSecrets(
              provider: provider,
              busyId: busyId,
              onSetSecret: onSetSecret,
            ),
          ],
          const SizedBox(height: 12),
          tools,
          const SizedBox(height: 12),
          prompts,
          const SizedBox(height: 12),
          resources,
        ],
      );
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          flex: 2,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              details,
              const SizedBox(height: 12),
              authPanel,
              if (provider.missingSecrets.isNotEmpty) ...[
                const SizedBox(height: 12),
                _McpProviderSecrets(
                  provider: provider,
                  busyId: busyId,
                  onSetSecret: onSetSecret,
                ),
              ],
            ],
          ),
        ),
        const SizedBox(width: 14),
        Expanded(
          flex: 3,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              tools,
              const SizedBox(height: 12),
              prompts,
              const SizedBox(height: 12),
              resources,
            ],
          ),
        ),
      ],
    );
  }
}

class _McpProviderDetailFields extends StatelessWidget {
  const _McpProviderDetailFields({
    required this.provider,
    required this.busyId,
    required this.onSetApprovalPolicy,
  });

  final McpProviderItem provider;
  final String? busyId;
  final ValueChanged<String> onSetApprovalPolicy;

  @override
  Widget build(BuildContext context) {
    final rows = <MapEntry<String, String>>[
      MapEntry('Origin', _mcpProviderOriginLabel(provider.origin)),
      if (provider.configScope.trim().isNotEmpty)
        MapEntry('Scope', provider.configScope.trim()),
      if (provider.transport.trim().isNotEmpty)
        MapEntry('Transport', provider.transport.trim()),
      if (provider.url.trim().isNotEmpty) MapEntry('URL', provider.url.trim()),
      if (provider.command.trim().isNotEmpty)
        MapEntry('Command', provider.command.trim()),
      if (provider.authType.trim().isNotEmpty)
        MapEntry('Auth', provider.authType.trim()),
      if (provider.configKeys.isNotEmpty)
        MapEntry('Config keys', provider.configKeys.join(', ')),
      if (provider.lastError.trim().isNotEmpty)
        MapEntry('Last error', provider.lastError.trim()),
      if (provider.lastTestResult.trim().isNotEmpty)
        MapEntry('Last test', provider.lastTestResult.trim()),
    ];
    return _McpProviderPanel(
      title: 'Details',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final row in rows)
            _McpProviderField(
              label: row.key,
              value: row.value,
              copyable: row.key == 'Last error' || row.key == 'Last test',
            ),
          _McpProviderApprovalControl(
            provider: provider,
            busy: busyId == 'mcp-provider-approval:${provider.id}',
            onChanged: onSetApprovalPolicy,
          ),
        ],
      ),
    );
  }
}

class _McpProviderSecrets extends StatelessWidget {
  const _McpProviderSecrets({
    required this.provider,
    required this.busyId,
    required this.onSetSecret,
  });

  final McpProviderItem provider;
  final String? busyId;
  final ValueChanged<McpProviderMissingSecret> onSetSecret;

  @override
  Widget build(BuildContext context) {
    return _McpProviderPanel(
      title: 'Secrets',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final secret in provider.missingSecrets) ...[
            Row(
              children: [
                Expanded(
                  child: Text(
                    secret.key,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 12,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                _McpProviderHeaderButton(
                  icon: Icons.key,
                  label: 'Set',
                  onTap: busyId ==
                          'mcp-provider-secret:${provider.id}:${secret.key}'
                      ? null
                      : () => onSetSecret(secret),
                ),
              ],
            ),
            if (secret.prompt.trim().isNotEmpty) ...[
              const SizedBox(height: 4),
              Text(
                secret.prompt.trim(),
                style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
              ),
            ],
            const SizedBox(height: 10),
          ],
        ],
      ),
    );
  }
}

class _McpProviderTools extends StatelessWidget {
  const _McpProviderTools({required this.provider});

  final McpProviderItem provider;

  @override
  Widget build(BuildContext context) {
    final tools = provider.tools;
    final declared = provider.declaredToolNames
        .where((name) => name.trim().isNotEmpty)
        .toList();
    return _McpProviderPanel(
      title: 'Tools',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (tools.isEmpty && declared.isEmpty)
            Text(
              _mcpProviderSupportsToolPreview(provider)
                  ? 'Tool support declared by remote MCP server. Connect or retry discovery to preview exact tools.'
                  : 'No tools discovered.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            )
          else if (tools.isEmpty)
            for (final name in declared)
              _McpProviderToolRow(name: name, description: 'Declared preview'),
          for (final tool in tools)
            _McpProviderToolRow(
              name: tool.name,
              description: tool.description,
            ),
        ],
      ),
    );
  }
}

class _McpProviderToolRow extends StatelessWidget {
  const _McpProviderToolRow({
    required this.name,
    required this.description,
  });

  final String name;
  final String description;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.build_outlined, color: context.tcPalette.muted, size: 15),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (description.trim().isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    description.trim(),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _McpProviderPrompts extends StatelessWidget {
  const _McpProviderPrompts({required this.provider});

  final McpProviderItem provider;

  @override
  Widget build(BuildContext context) {
    final prompts = provider.prompts;
    return _McpProviderPanel(
      title: 'Prompts',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (prompts.isEmpty)
            Text(
              provider.promptCount > 0
                  ? '${provider.promptCount} prompts discovered.'
                  : 'No prompts discovered.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            )
          else
            for (final prompt in prompts) _McpProviderPromptRow(prompt: prompt),
        ],
      ),
    );
  }
}

class _McpProviderPromptRow extends StatelessWidget {
  const _McpProviderPromptRow({required this.prompt});

  final McpProviderPromptItem prompt;

  @override
  Widget build(BuildContext context) {
    final argumentText = prompt.arguments
        .map((argument) =>
            argument.required ? '${argument.name} required' : argument.name)
        .where((value) => value.trim().isNotEmpty)
        .join(', ');
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.chat_bubble_outline,
              color: context.tcPalette.muted, size: 15),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  prompt.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (argumentText.isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    argumentText,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
                if (prompt.description.trim().isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    prompt.description.trim(),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _McpProviderResources extends StatelessWidget {
  const _McpProviderResources({required this.provider});

  final McpProviderItem provider;

  @override
  Widget build(BuildContext context) {
    final resources = provider.resources;
    return _McpProviderPanel(
      title: 'Resources',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (resources.isEmpty)
            Text(
              provider.resourceCount > 0
                  ? '${provider.resourceCount} resources discovered.'
                  : 'No resources discovered.',
              style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
            )
          else
            for (final resource in resources)
              _McpProviderResourceRow(resource: resource),
        ],
      ),
    );
  }
}

class _McpProviderResourceRow extends StatelessWidget {
  const _McpProviderResourceRow({required this.resource});

  final McpProviderResourceItem resource;

  @override
  Widget build(BuildContext context) {
    final title = resource.name.trim().isNotEmpty
        ? resource.name.trim()
        : resource.uri.trim();
    final subtitleParts = <String>[
      if (resource.uri.trim().isNotEmpty && title != resource.uri.trim())
        resource.uri.trim(),
      if (resource.mimeType.trim().isNotEmpty) resource.mimeType.trim(),
    ];
    final description = resource.description.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(Icons.insert_drive_file_outlined,
              color: context.tcPalette.muted, size: 15),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                if (subtitleParts.isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    subtitleParts.join(' · '),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
                if (description.isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    description,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _McpProviderReadinessBanner extends StatelessWidget {
  const _McpProviderReadinessBanner({required this.doctor});

  final McpDoctorResponse doctor;

  @override
  Widget build(BuildContext context) {
    final color = doctor.ready
        ? tcGreen
        : doctor.blockedCount > 0
            ? tcYellow
            : tcRed;
    final title = doctor.serverCount == 0
        ? 'No MCP servers configured yet'
        : doctor.ready
            ? 'MCP is ready'
            : '${doctor.readyCount}/${doctor.serverCount} MCP servers ready';
    final subtitle = doctor.serverCount == 0
        ? 'Install a provider from Marketplace or create an MCP plugin bundle to get started.'
        : '${doctor.blockedCount} blocked · ${doctor.degradedCount} degraded · ${doctor.readyCount} ready';
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.07),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(
            doctor.ready ? Icons.verified_outlined : Icons.health_and_safety,
            color: color,
            size: 20,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  title,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 13,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  subtitle,
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 12),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _McpProviderInlineAction extends StatelessWidget {
  const _McpProviderInlineAction({required this.diagnostic});

  final McpReadinessDiagnostic diagnostic;

  @override
  Widget build(BuildContext context) {
    final action = diagnostic.nextAction;
    final text = action.label.trim().isNotEmpty
        ? action.label.trim()
        : action.message.trim().isNotEmpty
            ? action.message.trim()
            : 'Action required';
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: tcYellow.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(7),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.tips_and_updates_outlined,
              color: tcYellow, size: 14),
          const SizedBox(width: 6),
          Flexible(
            child: Text(
              text,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _McpProviderAuthPanel extends StatelessWidget {
  const _McpProviderAuthPanel({
    required this.provider,
    required this.diagnostic,
  });

  final McpProviderItem provider;
  final McpReadinessDiagnostic? diagnostic;

  @override
  Widget build(BuildContext context) {
    final auth = diagnostic?.auth ?? McpAuthDiagnostic.empty;
    final rows = <MapEntry<String, String>>[
      MapEntry('Type',
          provider.authType.trim().isEmpty ? 'none' : provider.authType.trim()),
      MapEntry(
          'Required', (provider.authRequired || auth.required) ? 'yes' : 'no'),
      if (auth.source.trim().isNotEmpty)
        MapEntry('Source', _mcpAuthSourceLabel(auth.source)),
      if (auth.header.trim().isNotEmpty) MapEntry('Header', auth.header.trim()),
      if (auth.message.trim().isNotEmpty)
        MapEntry('Message', auth.message.trim()),
      if (diagnostic?.reason.trim().isNotEmpty ?? false)
        MapEntry('Readiness', diagnostic!.reason.trim()),
      if (diagnostic?.lastError.trim().isNotEmpty ?? false)
        MapEntry('Last error', diagnostic!.lastError.trim()),
    ];
    return _McpProviderPanel(
      title: 'Auth & readiness',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Icon(
                auth.configured
                    ? Icons.lock_open_outlined
                    : (provider.authRequired || auth.required)
                        ? Icons.lock_outline
                        : Icons.no_encryption_outlined,
                color: auth.configured
                    ? tcGreen
                    : (provider.authRequired || auth.required)
                        ? tcYellow
                        : tcMuted,
                size: 16,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  auth.configured
                      ? 'Credentials configured without exposing values.'
                      : (provider.authRequired || auth.required)
                          ? 'Credentials required before this provider is ready.'
                          : 'No credentials required.',
                  style: TextStyle(color: context.tcPalette.text, fontSize: 12),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          for (final row in rows)
            _McpProviderField(
              label: row.key,
              value: row.value,
              copyable: row.key == 'Last error' || row.key == 'Last test',
            ),
          if (diagnostic?.hasNextAction ?? false)
            _McpProviderField(
              label: 'Next action',
              value: _mcpNextActionText(diagnostic!.nextAction),
            ),
        ],
      ),
    );
  }
}

class _McpProviderPanel extends StatelessWidget {
  const _McpProviderPanel({
    required this.title,
    required this.child,
  });

  final String title;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
      decoration: BoxDecoration(
        color: context.tcPalette.surface.withValues(alpha: 0.55),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(height: 12),
          child,
        ],
      ),
    );
  }
}

class _McpProviderField extends StatelessWidget {
  const _McpProviderField({
    required this.label,
    required this.value,
    this.copyable = false,
  });

  final String label;
  final String value;
  final bool copyable;

  @override
  Widget build(BuildContext context) {
    final fieldValue = value.trim();
    return Padding(
      padding: const EdgeInsets.only(bottom: 9),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Text(
                  label,
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
              ),
              if (copyable && fieldValue.isNotEmpty)
                Tooltip(
                  message: 'Copy ${label.toLowerCase()}',
                  child: InkWell(
                    borderRadius: BorderRadius.circular(6),
                    onTap: () async {
                      await Clipboard.setData(ClipboardData(text: fieldValue));
                      if (context.mounted) {
                        showTasteCodeToast(
                          context,
                          'Copied ${label.toLowerCase()} to clipboard',
                        );
                      }
                    },
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 4,
                        vertical: 2,
                      ),
                      child: Icon(
                        Icons.copy,
                        color: context.tcPalette.muted,
                        size: 13,
                      ),
                    ),
                  ),
                ),
            ],
          ),
          const SizedBox(height: 2),
          Text(
            fieldValue,
            maxLines: 3,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(color: context.tcPalette.text, fontSize: 12),
          ),
        ],
      ),
    );
  }
}

class _McpProviderApprovalControl extends StatelessWidget {
  const _McpProviderApprovalControl({
    required this.provider,
    required this.busy,
    required this.onChanged,
  });

  final McpProviderItem provider;
  final bool busy;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    final value = _mcpProviderApprovalLabel(provider.approvalPolicy);
    return Padding(
      padding: const EdgeInsets.only(top: 2),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Approval',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 11),
          ),
          const SizedBox(height: 6),
          if (busy)
            const SizedBox(
              width: 18,
              height: 18,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          else
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                for (final option in const ['never', 'once', 'always'])
                  ChoiceChip(
                    label: Text(option),
                    selected: value == option,
                    onSelected: (_) => onChanged(option),
                    labelStyle: TextStyle(
                      color: value == option
                          ? context.tcPalette.text
                          : context.tcPalette.text,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
                    ),
                    selectedColor: context.tcPalette.selectedFill,
                    backgroundColor: context.tcPalette.softGrey,
                    side: BorderSide(
                      color: value == option
                          ? context.tcPalette.selectedBorder
                          : context.tcPalette.line,
                    ),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(8),
                    ),
                  ),
              ],
            ),
        ],
      ),
    );
  }
}

class _McpProviderBackButton extends StatelessWidget {
  const _McpProviderBackButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: SizedBox(
          height: 30,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(Icons.arrow_back,
                    color: context.tcPalette.muted, size: 15),
                const SizedBox(width: 6),
                Text(
                  'MCP Providers',
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _McpProviderHeaderButton extends StatelessWidget {
  const _McpProviderHeaderButton({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: Container(
          height: 30,
          padding: const EdgeInsets.symmetric(horizontal: 9),
          decoration: BoxDecoration(
            color:
                onTap == null ? Colors.transparent : context.tcPalette.softGrey,
            borderRadius: BorderRadius.circular(8),
            border: Border.all(
              color: onTap == null
                  ? context.tcPalette.line.withValues(alpha: 0.55)
                  : context.tcPalette.line,
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(icon, size: 15, color: onTap == null ? tcMuted : tcText),
              const SizedBox(width: 5),
              Text(
                label,
                style: TextStyle(
                  color: onTap == null ? tcMuted : tcText,
                  fontSize: 12,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _McpProviderStatusIcon extends StatelessWidget {
  const _McpProviderStatusIcon({
    required this.provider,
    this.size = 28,
  });

  final McpProviderItem provider;
  final double size;

  @override
  Widget build(BuildContext context) {
    final color = _mcpProviderStatusColor(provider);
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.16),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: color.withValues(alpha: 0.45)),
      ),
      child: Icon(
        provider.isBlocked
            ? Icons.lock_outline
            : provider.isDisabled
                ? Icons.power_settings_new
                : provider.isReady
                    ? Icons.check
                    : Icons.sync,
        color: color,
        size: size * 0.56,
      ),
    );
  }
}

class _McpProviderPill extends StatelessWidget {
  const _McpProviderPill({
    required this.label,
    this.color,
  });

  final String label;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final foreground = color ?? tcMuted;
    return Container(
      height: 20,
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: foreground.withValues(alpha: color == null ? 0.04 : 0.08),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Center(
        child: Text(
          label,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: TextStyle(
            color: foreground,
            fontSize: 11,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

String _mcpProviderOriginLabel(String origin) {
  switch (origin) {
    case 'bundled_plugin':
      return 'Bundled plugin';
    case 'external_plugin':
      return 'External plugin';
    case 'builtin_plugin':
      return 'Built-in';
    case 'mcp_connect':
      return 'MCP Connect';
    case 'marketplace':
      return 'Marketplace';
    case 'manual':
      return 'Manual';
    default:
      return origin.trim().isEmpty ? 'Provider' : origin;
  }
}

String _mcpProviderToolSummary(McpProviderItem provider) {
  final declaredCount = provider.declaredToolNames
      .where((name) => name.trim().isNotEmpty)
      .toSet()
      .length;
  if (provider.toolCount > 0) {
    return provider.toolCount == 1 ? '1 tool' : '${provider.toolCount} tools';
  }
  if (declaredCount > 0) {
    return declaredCount == 1
        ? '1 preview tool'
        : '$declaredCount preview tools';
  }
  if (_mcpProviderSupportsToolPreview(provider)) {
    return 'tools supported';
  }
  return '0 tools';
}

String _mcpProviderApprovalLabel(String policy) {
  switch (policy.trim().toLowerCase()) {
    case 'always':
      return 'always';
    case 'once':
      return 'once';
    default:
      return 'never';
  }
}

bool _mcpProviderSupportsToolPreview(McpProviderItem provider) {
  if (provider.toolCount > 0 || provider.tools.isNotEmpty) {
    return true;
  }
  if (provider.declaredToolNames.any((name) => name.trim().isNotEmpty)) {
    return true;
  }
  final transport = provider.transport.trim().toLowerCase();
  if (transport == 'http' ||
      transport == 'https' ||
      transport == 'sse' ||
      transport == 'websocket' ||
      transport == 'ws' ||
      transport == 'wss') {
    return true;
  }
  final url = provider.url.trim().toLowerCase();
  return url.startsWith('http://') ||
      url.startsWith('https://') ||
      url.startsWith('ws://') ||
      url.startsWith('wss://');
}

String _mcpAuthSourceLabel(String source) {
  final trimmed = source.trim();
  if (trimmed.startsWith('env:')) {
    return 'Environment variable ${trimmed.substring(4)}';
  }
  switch (trimmed) {
    case 'configured_header':
      return 'Configured header';
    case 'stored_oauth':
      return 'Stored OAuth token';
    case 'stored_oauth_expired':
      return 'Expired OAuth token';
    case 'missing':
      return 'Missing credentials';
    case 'none':
      return 'None';
    default:
      return trimmed.isEmpty ? 'Unknown' : trimmed;
  }
}

String _mcpNextActionText(McpNextAction action) {
  final parts = <String>[
    if (action.label.trim().isNotEmpty) action.label.trim(),
    if (action.message.trim().isNotEmpty) action.message.trim(),
    if (action.envVar.trim().isNotEmpty) 'Set ${action.envVar.trim()}',
    if (action.command.trim().isNotEmpty) action.command.trim(),
    if (action.url.trim().isNotEmpty) action.url.trim(),
  ];
  return parts.isEmpty ? 'Review provider setup.' : parts.join(' · ');
}

String _mcpProviderStatusLabel(McpProviderItem provider) {
  if (provider.isBlocked) {
    return 'Needs secret';
  }
  if (provider.isDisabled) {
    return 'Disabled';
  }
  switch (provider.status) {
    case 'ready':
      return 'Ready';
    case 'configured':
      return 'Configured';
    case 'failed':
      return 'Failed';
    case 'degraded':
      return 'Degraded';
    case 'starting':
      return 'Starting';
    default:
      return provider.status.trim().isEmpty ? 'Configured' : provider.status;
  }
}

Color _mcpProviderStatusColor(McpProviderItem provider) {
  if (provider.isBlocked) {
    return tcYellow;
  }
  if (provider.isDisabled) {
    return tcMuted;
  }
  switch (provider.status) {
    case 'ready':
      return tcGreen;
    case 'failed':
    case 'degraded':
      return tcRed;
    case 'starting':
      return tcBlue;
    default:
      return tcMuted;
  }
}
