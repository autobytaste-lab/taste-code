part of '../tastecode_ui.dart';

class McpMarketplaceConnectDialog extends StatefulWidget {
  const McpMarketplaceConnectDialog({
    super.key,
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
  late final BeginnerMcpSetupType _setupType;
  bool _connecting = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _setupType = beginnerMcpSetupTypeFor(widget.template);
  }

  @override
  void dispose() {
    _secretController.dispose();
    super.dispose();
  }

  Future<void> _connect() async {
    if (_connecting) {
      return;
    }
    setState(() {
      _connecting = true;
      _error = null;
    });
    final input = BeginnerMcpConnectInput(
      template: widget.template,
      setupType: _setupType,
      secretValue: _secretController.text.trim(),
    );
    final message = await widget.onConnect(input);
    if (!mounted) {
      return;
    }
    if (message == null || message.trim().isEmpty) {
      Navigator.of(context).pop();
      return;
    }
    setState(() {
      _connecting = false;
      _error = message;
    });
  }

  @override
  Widget build(BuildContext context) {
    final providerName = beginnerMcpTemplateDisplayName(widget.template);
    final hasError = _error != null && _error!.trim().isNotEmpty;
    return AlertDialog(
      backgroundColor: tcSurface,
      title: Text(
        'Connect $providerName',
        style: const TextStyle(
          color: tcText,
          fontWeight: tcAppFontWeight,
        ),
      ),
      content: SizedBox(
        width: 440,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  McpMarketplaceSetupBadge(setupType: _setupType),
                ],
              ),
              const SizedBox(height: 14),
              Text(
                beginnerMcpTemplateDescription(widget.template),
                style: const TextStyle(
                  color: tcMuted,
                  fontSize: 13,
                  height: 1.35,
                ),
              ),
              const SizedBox(height: 16),
              _setupBody(providerName),
              if (hasError) ...[
                const SizedBox(height: 14),
                _PluginErrorBanner(message: _error!),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed:
              _connecting ? null : () => Navigator.of(context).maybePop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _connecting ? null : _connect,
          child: Text(_primaryLabel(providerName, hasError: hasError)),
        ),
      ],
    );
  }

  Widget _setupBody(String providerName) {
    switch (_setupType.kind) {
      case BeginnerMcpSetupKind.signIn:
        return const Text(
          'A browser sign-in may open so you can approve access.',
          style: TextStyle(color: tcMuted, fontSize: 12, height: 1.35),
        );
      case BeginnerMcpSetupKind.pasteKey:
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          mainAxisSize: MainAxisSize.min,
          children: [
            const Text(
              'Paste your API key',
              style: TextStyle(
                color: tcText,
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
            const SizedBox(height: 8),
            TextField(
              controller: _secretController,
              obscureText: true,
              enabled: !_connecting,
              style: const TextStyle(color: tcText, fontSize: 13),
              decoration: InputDecoration(
                hintText: 'API key',
                hintStyle: const TextStyle(color: Color(0xff777777)),
                isDense: true,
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
        return Text(
          'TasteCode will install and run $providerName on this computer.',
          style: const TextStyle(color: tcMuted, fontSize: 12, height: 1.35),
        );
    }
  }

  String _primaryLabel(String providerName, {required bool hasError}) {
    if (_connecting) {
      return 'Connecting…';
    }
    if (hasError) {
      return 'Retry';
    }
    switch (_setupType.kind) {
      case BeginnerMcpSetupKind.signIn:
        return 'Sign in with $providerName';
      case BeginnerMcpSetupKind.pasteKey:
      case BeginnerMcpSetupKind.runLocally:
        return 'Connect';
    }
  }
}

class McpMarketplaceSetupBadge extends StatelessWidget {
  const McpMarketplaceSetupBadge({
    super.key,
    required this.setupType,
  });

  final BeginnerMcpSetupType setupType;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(
        color: tcBlue.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: tcBlue.withValues(alpha: 0.36)),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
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
