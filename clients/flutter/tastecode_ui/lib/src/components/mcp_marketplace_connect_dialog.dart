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
              : Text(
                  _error.isNotEmpty
                      ? 'Retry'
                      : _primaryActionLabel(setupType, name),
                ),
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
  const McpMarketplaceSetupBadge({super.key, required this.setupType});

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
