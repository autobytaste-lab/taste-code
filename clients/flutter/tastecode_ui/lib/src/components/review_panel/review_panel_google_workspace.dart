// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class GoogleWorkspaceCliPanel extends StatefulWidget {
  const GoogleWorkspaceCliPanel({super.key});

  @override
  State<GoogleWorkspaceCliPanel> createState() =>
      _GoogleWorkspaceCliPanelState();
}

class _GoogleWorkspaceCliPanelState extends State<GoogleWorkspaceCliPanel> {
  final TextEditingController _argvController = TextEditingController();
  final TextEditingController _paramsController = TextEditingController();
  String _service = 'gmail';
  String _method = 'users.messages.list';
  bool _dryRun = false;
  bool _running = false;
  String _output = 'Choose a quick action or enter gws arguments, then run.';

  static const _quickActions = <_GoogleWorkspaceQuickAction>[
    _GoogleWorkspaceQuickAction(
      label: 'Gmail inbox',
      service: 'gmail',
      method: 'users.messages.list',
      params: '{"userId":"me","maxResults":10}',
    ),
    _GoogleWorkspaceQuickAction(
      label: 'Gmail labels',
      service: 'gmail',
      method: 'users.labels.list',
      params: '{"userId":"me"}',
    ),
    _GoogleWorkspaceQuickAction(
      label: 'Drive files',
      service: 'drive',
      method: 'files.list',
      params: '{"pageSize":10,"fields":"files(id,name,mimeType,modifiedTime)"}',
    ),
    _GoogleWorkspaceQuickAction(
      label: 'Sheets metadata',
      service: 'sheets',
      method: 'spreadsheets.get',
      params: '{"spreadsheetId":"PASTE_SPREADSHEET_ID"}',
    ),
    _GoogleWorkspaceQuickAction(
      label: 'Docs document',
      service: 'docs',
      method: 'documents.get',
      params: '{"documentId":"PASTE_DOCUMENT_ID"}',
    ),
  ];

  @override
  void initState() {
    super.initState();
    _syncArgvFromForm();
  }

  @override
  void dispose() {
    _argvController.dispose();
    _paramsController.dispose();
    super.dispose();
  }

  void _applyQuickAction(_GoogleWorkspaceQuickAction action) {
    setState(() {
      _service = action.service;
      _method = action.method;
      _paramsController.text = action.params;
      _syncArgvFromForm();
    });
  }

  void _syncArgvFromForm() {
    final params = _paramsController.text.trim();
    final parts = <String>[_service, _method];
    if (params.isNotEmpty) {
      parts.addAll(['--params', params]);
    }
    _argvController.text = parts.join(' ');
  }

  Future<void> _runStatus() => _runGoogleWorkspaceCli(['status']);
  Future<void> _runAuthGuide() => _runGoogleWorkspaceCli(['auth']);
  Future<void> _runSchema() => _runGoogleWorkspaceCli([
        'schema',
        _service,
        _method,
      ]);

  Future<void> _runCurrent() {
    final args = _splitShellLike(_argvController.text);
    if (args.isEmpty) {
      setState(() => _output = 'Enter gws arguments first.');
      return Future.value();
    }
    return _runGoogleWorkspaceCli(args, dryRun: _dryRun);
  }

  Future<void> _runGoogleWorkspaceCli(
    List<String> args, {
    bool dryRun = false,
  }) async {
    if (_running) return;
    setState(() {
      _running = true;
      _output = 'Running: gws ${args.join(' ')}${dryRun ? ' --dry-run' : ''}\n';
    });
    try {
      final executable = _resolveGwsExecutable();
      final effectiveArgs = <String>[...args];
      if (dryRun && !effectiveArgs.contains('--dry-run')) {
        effectiveArgs.add('--dry-run');
      }
      final result = await io.Process.run(
        executable,
        effectiveArgs,
        runInShell: true,
      ).timeout(const Duration(seconds: 60));
      if (!mounted) return;
      final stdoutText = (result.stdout ?? '').toString().trimRight();
      final stderrText = (result.stderr ?? '').toString().trimRight();
      setState(() {
        _output = [
          'Exit code: ${result.exitCode}',
          if (stdoutText.isNotEmpty) '\nstdout:\n$stdoutText',
          if (stderrText.isNotEmpty) '\nstderr:\n$stderrText',
          if (stdoutText.isEmpty && stderrText.isEmpty) '\n(no output)',
        ].join('\n');
      });
    } on Object catch (error) {
      if (!mounted) return;
      setState(() {
        _output = 'Failed to run Google Workspace CLI.\n$error\n\n'
            'Install/authenticate `gws`, or use the Auth guide button for setup instructions.';
      });
    } finally {
      if (mounted) {
        setState(() => _running = false);
      }
    }
  }

  String _resolveGwsExecutable() {
    final candidates = <String>[
      '/opt/homebrew/bin/gws',
      '/usr/local/bin/gws',
      'gws',
    ];
    for (final candidate in candidates) {
      if (candidate == 'gws') return candidate;
      if (io.File(candidate).existsSync()) return candidate;
    }
    return 'gws';
  }

  List<String> _splitShellLike(String input) {
    final result = <String>[];
    final buffer = StringBuffer();
    var quote = '';
    var escaping = false;
    for (final rune in input.runes) {
      final ch = String.fromCharCode(rune);
      if (escaping) {
        buffer.write(ch);
        escaping = false;
        continue;
      }
      if (ch == r'\') {
        escaping = true;
        continue;
      }
      if (quote.isNotEmpty) {
        if (ch == quote) {
          quote = '';
        } else {
          buffer.write(ch);
        }
        continue;
      }
      if (ch == '"' || ch == "'") {
        quote = ch;
        continue;
      }
      if (ch.trim().isEmpty) {
        if (buffer.isNotEmpty) {
          result.add(buffer.toString());
          buffer.clear();
        }
      } else {
        buffer.write(ch);
      }
    }
    if (buffer.isNotEmpty) {
      result.add(buffer.toString());
    }
    return result;
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return ListView(
      padding: const EdgeInsets.all(12),
      children: [
        _GoogleWorkspaceCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Interact with Gmail, Drive, Sheets, Docs, Calendar and more through the local `gws` CLI.',
                style: TextStyle(color: palette.text, fontSize: 12),
              ),
              const SizedBox(height: 10),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  _GoogleWorkspaceActionButton(
                    icon: Icons.health_and_safety_outlined,
                    label: 'Status',
                    onPressed: _running ? null : _runStatus,
                  ),
                  _GoogleWorkspaceActionButton(
                    icon: Icons.login_outlined,
                    label: 'Auth guide',
                    onPressed: _running ? null : _runAuthGuide,
                  ),
                  _GoogleWorkspaceActionButton(
                    icon: Icons.schema_outlined,
                    label: 'Schema',
                    onPressed: _running ? null : _runSchema,
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        _GoogleWorkspaceCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('Quick actions',
                  style: TextStyle(
                      color: palette.text, fontWeight: tcAppFontWeight)),
              const SizedBox(height: 8),
              Wrap(
                spacing: 6,
                runSpacing: 6,
                children: [
                  for (final action in _quickActions)
                    _GoogleWorkspaceActionButton(
                      icon: Icons.play_arrow_outlined,
                      label: action.label,
                      onPressed:
                          _running ? null : () => _applyQuickAction(action),
                    ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        _GoogleWorkspaceCard(
          child: Column(
            children: [
              Row(
                children: [
                  Expanded(
                      child: _smallTextField(
                          'Service',
                          _service,
                          (v) => setState(() {
                                _service = v;
                                _syncArgvFromForm();
                              }))),
                  const SizedBox(width: 8),
                  Expanded(
                      child: _smallTextField(
                          'Method',
                          _method,
                          (v) => setState(() {
                                _method = v;
                                _syncArgvFromForm();
                              }))),
                ],
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _paramsController,
                minLines: 2,
                maxLines: 5,
                onChanged: (_) => _syncArgvFromForm(),
                decoration: const InputDecoration(labelText: 'JSON params'),
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _argvController,
                minLines: 1,
                maxLines: 4,
                decoration: const InputDecoration(labelText: 'gws arguments'),
              ),
              const SizedBox(height: 8),
              Row(
                children: [
                  Checkbox(
                      value: _dryRun,
                      onChanged: (v) => setState(() => _dryRun = v ?? false)),
                  Text('Dry run',
                      style: TextStyle(color: palette.muted, fontSize: 12)),
                  const Spacer(),
                  FilledButton.icon(
                    onPressed: _running ? null : _runCurrent,
                    icon: _running
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2))
                        : const Icon(Icons.terminal_outlined, size: 16),
                    label: const Text('Run'),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        _GoogleWorkspaceCard(
          child: SelectableText(
            _output,
            style: TextStyle(
              color: palette.text,
              fontSize: 11,
              fontFamily: 'monospace',
            ),
          ),
        ),
      ],
    );
  }

  Widget _smallTextField(
      String label, String value, ValueChanged<String> onChanged) {
    return TextFormField(
      initialValue: value,
      onChanged: onChanged,
      decoration: InputDecoration(labelText: label),
    );
  }
}

class _GoogleWorkspaceQuickAction {
  const _GoogleWorkspaceQuickAction({
    required this.label,
    required this.service,
    required this.method,
    required this.params,
  });

  final String label;
  final String service;
  final String method;
  final String params;
}

class _GoogleWorkspaceCard extends StatelessWidget {
  const _GoogleWorkspaceCard({required this.child});
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: palette.elevatedSurface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
            color: palette.lineSubtle.withValues(alpha: 0.7), width: 0.5),
      ),
      child: child,
    );
  }
}

class _GoogleWorkspaceActionButton extends StatelessWidget {
  const _GoogleWorkspaceActionButton({
    required this.icon,
    required this.label,
    required this.onPressed,
  });

  final IconData icon;
  final String label;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    return OutlinedButton.icon(
      onPressed: onPressed,
      icon: Icon(icon, size: 14),
      label: Text(label),
    );
  }
}
