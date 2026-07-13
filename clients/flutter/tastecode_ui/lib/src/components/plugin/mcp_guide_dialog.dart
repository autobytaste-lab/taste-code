// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _PluginMcpGuideDialog extends StatefulWidget {
  const _PluginMcpGuideDialog();

  @override
  State<_PluginMcpGuideDialog> createState() => _PluginMcpGuideDialogState();
}

class _PluginMcpGuideDialogState extends State<_PluginMcpGuideDialog> {
  final _sourceController = TextEditingController();
  final _serverController = TextEditingController();
  final _bundleController = TextEditingController(text: 'user-mcp');
  final _secretKeyController = TextEditingController();
  final _secretPromptController = TextEditingController();
  final _smokeNameController = TextEditingController(text: 'list tools');
  final _smokeToolController = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _sourceController.dispose();
    _serverController.dispose();
    _bundleController.dispose();
    _secretKeyController.dispose();
    _secretPromptController.dispose();
    _smokeNameController.dispose();
    _smokeToolController.dispose();
    super.dispose();
  }

  void _submit() {
    final source = _sourceController.text.trim();
    final serverName = _serverController.text.trim();
    final smokeTool = _smokeToolController.text.trim();
    if (source.isEmpty || serverName.isEmpty || smokeTool.isEmpty) {
      setState(() {
        _error = 'Source, server name, and smoke-test tool are required.';
      });
      return;
    }
    final secretKey = _secretKeyController.text.trim();
    final secrets = <String, String>{};
    if (secretKey.isNotEmpty) {
      secrets[secretKey] = _secretPromptController.text.trim().isEmpty
          ? secretKey
          : _secretPromptController.text.trim();
    }
    Navigator.of(context).pop(
      PluginMcpGuideRequest(
        source: source,
        serverName: serverName,
        bundleName: _bundleController.text.trim().isEmpty
            ? 'user-mcp'
            : _bundleController.text.trim(),
        requiredSecrets: secrets,
        smokeTests: [
          PluginMcpSmokeTestSpec(
            name: _smokeNameController.text.trim().isEmpty
                ? smokeTool
                : _smokeNameController.text.trim(),
            tool: smokeTool,
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text('Add MCP server',
          style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 520,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'Create a user plugin bundle from an install command, local project path, or repository URL. Secret values are never requested here.',
                style: TextStyle(
                    color: context.tcPalette.muted, fontSize: 12, height: 1.35),
              ),
              const SizedBox(height: 12),
              _PluginGuideTextField(
                controller: _sourceController,
                label: 'Source',
                hint: 'npx -y @modelcontextprotocol/server-github',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _serverController,
                label: 'Server name',
                hint: 'github',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _bundleController,
                label: 'Plugin bundle',
                hint: 'user-mcp',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _secretKeyController,
                label: 'Required secret key (optional)',
                hint: 'GITHUB_TOKEN',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _secretPromptController,
                label: 'Secret prompt (optional)',
                hint: 'GitHub token',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _smokeNameController,
                label: 'Smoke test name',
                hint: 'list tools',
              ),
              const SizedBox(height: 10),
              _PluginGuideTextField(
                controller: _smokeToolController,
                label: 'Smoke test tool',
                hint: 'search_repositories',
              ),
              if (_error != null) ...[
                const SizedBox(height: 10),
                Text(_error!,
                    style: const TextStyle(color: tcRed, fontSize: 12)),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _submit,
          child: const Text('Create MCP plugin'),
        ),
      ],
    );
  }
}

class _PluginGuideTextField extends StatelessWidget {
  const _PluginGuideTextField({
    required this.controller,
    required this.label,
    required this.hint,
  });

  final TextEditingController controller;
  final String label;
  final String hint;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      style: TextStyle(color: context.tcPalette.text, fontSize: 13),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: TextStyle(color: context.tcPalette.muted),
        hintText: hint,
        hintStyle: const TextStyle(color: Color(0xff777777)),
        isDense: true,
        filled: true,
        fillColor: context.tcPalette.sidebarBackground,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.text),
        ),
      ),
    );
  }
}
