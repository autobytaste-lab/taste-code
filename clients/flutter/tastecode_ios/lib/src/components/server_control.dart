// Extracted from main.dart to keep server runtime controls maintainable.
part of '../../main.dart';

class _ServerControlDialog extends StatefulWidget {
  const _ServerControlDialog({
    required this.api,
    required this.workspacePath,
    required this.onPairRuntime,
    required this.onRuntimeAuthToken,
  });

  final TasteCodeApi api;
  final String workspacePath;
  final VoidCallback onPairRuntime;
  final ValueChanged<String> onRuntimeAuthToken;

  @override
  State<_ServerControlDialog> createState() => _ServerControlDialogState();
}

class _ServerControlDialogState extends State<_ServerControlDialog> {
  RuntimeSession? _session;
  RuntimePairing? _pairing;
  MobilePushStatus? _pushStatus;
  RuntimeAuthState? _authState;
  List<RuntimeAuthProvider> _authProviders = const [];
  String _status = 'checking runtime';
  String _errorText = '';
  String _pushErrorText = '';
  String _authErrorText = '';
  bool _pushLoading = false;
  bool _authLoading = false;

  @override
  void initState() {
    super.initState();
    unawaited(_refreshRuntime());
    unawaited(_refreshPushStatus());
    unawaited(_refreshAuth());
  }

  Future<void> _refreshAuth() async {
    setState(() {
      _authLoading = true;
      _authErrorText = '';
    });
    try {
      final results = await Future.wait<Object>([
        widget.api.fetchAuthProviders(),
        widget.api.fetchAuthState(),
      ]);
      if (!mounted) {
        return;
      }
      setState(() {
        _authProviders = (results[0] as List<RuntimeAuthProvider>);
        _authState = results[1] as RuntimeAuthState;
        _authLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _authLoading = false;
        _authErrorText = error is TasteCodeApiException
            ? error.userMessage
            : error.toString();
      });
    }
  }

  Future<void> _loginWithTailscale() async {
    setState(() {
      _authLoading = true;
      _authErrorText = '';
    });
    try {
      final result = await widget.api.loginWithTailscale();
      widget.onRuntimeAuthToken(result.token);
      if (!mounted) {
        return;
      }
      setState(() {
        _authState = result;
        _authLoading = false;
      });
      showTasteCodeToast(context, 'Signed in with Tailscale');
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _authLoading = false;
        _authErrorText = error is TasteCodeApiException
            ? error.userMessage
            : error.toString();
      });
    }
  }

  Future<void> _loginForDevelopment() async {
    setState(() {
      _authLoading = true;
      _authErrorText = '';
    });
    try {
      final result = await widget.api.loginForDevelopment();
      widget.onRuntimeAuthToken(result.token);
      if (!mounted) {
        return;
      }
      setState(() {
        _authState = result;
        _authLoading = false;
      });
      showTasteCodeToast(context, 'Signed in with development auth');
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _authLoading = false;
        _authErrorText = error is TasteCodeApiException
            ? error.userMessage
            : error.toString();
      });
    }
  }

  Future<void> _logoutRuntimeAuth() async {
    setState(() {
      _authLoading = true;
      _authErrorText = '';
    });
    try {
      await widget.api.logoutRuntimeAuth();
      widget.onRuntimeAuthToken('');
      if (!mounted) {
        return;
      }
      setState(() {
        _authState = RuntimeAuthState(authenticated: false);
        _authLoading = false;
      });
      showTasteCodeToast(context, 'Signed out');
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _authLoading = false;
        _authErrorText = error is TasteCodeApiException
            ? error.userMessage
            : error.toString();
      });
    }
  }

  Future<void> _refreshPushStatus() async {
    setState(() {
      _pushLoading = true;
      _pushErrorText = '';
    });
    try {
      final status = await widget.api.fetchMobilePushStatus();
      if (!mounted) {
        return;
      }
      setState(() {
        _pushStatus = status;
        _pushLoading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _pushLoading = false;
        _pushErrorText = error.toString();
      });
    }
  }

  Future<void> _refreshRuntime() async {
    setState(() {
      _status = 'checking runtime';
      _errorText = '';
    });
    try {
      final results = await Future.wait<Object>([
        widget.api.fetchSession(),
        widget.api.fetchPairing(),
      ]);
      if (!mounted) {
        return;
      }
      setState(() {
        _session = results[0] as RuntimeSession;
        _pairing = results[1] as RuntimePairing;
        _status = 'runtime online';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'runtime offline';
        _errorText = error.toString();
      });
    }
  }

  Future<void> _copy(String value) async {
    final text = value.trim();
    if (text.isEmpty) {
      return;
    }
    await Clipboard.setData(ClipboardData(text: text));
    if (!mounted) {
      return;
    }
    showTasteCodeToast(context, 'Copied');
  }

  Future<void> _open(String value) async {
    final text = value.trim();
    if (text.isEmpty) {
      return;
    }
    await io.Process.run('/usr/bin/open', [text]);
  }

  Future<void> _openTerminalWithCommand(String command) async {
    final text = command.trim();
    if (text.isEmpty) {
      return;
    }
    final script = 'tell application "Terminal"\n'
        'activate\n'
        'do script ${jsonEncode(text)}\n'
        'end tell';
    await io.Process.run('/usr/bin/osascript', ['-e', script]);
  }

  String get _serverScriptPath {
    final workspace = widget.workspacePath.trim();
    if (workspace.isEmpty) {
      return './server.sh';
    }
    return '$workspace/server.sh';
  }

  String get _serverLogPath {
    final workspace = widget.workspacePath.trim();
    if (workspace.isEmpty) {
      return '.tastecode/server-control.log';
    }
    return '$workspace/.tastecode/server-control.log';
  }

  String get _defaultCommand =>
      'cd ${shellQuote(widget.workspacePath)} && ./server.sh';

  String get _localOnlyCommand =>
      'cd ${shellQuote(widget.workspacePath)} && ./server.sh --no-tunnel';

  String get _tunnelCommand =>
      'cd ${shellQuote(widget.workspacePath)} && ./server.sh --tunnel';

  String get _mobilePairingText {
    final pairing = _pairing;
    if (pairing == null) {
      return '';
    }
    final publicUrl = pairing.publicUrl.trim();
    final url = publicUrl.isNotEmpty ? publicUrl : widget.api.baseUrl;
    return 'TasteCode runtime\nURL: $url\nPairing code: ${pairing.code}\nExpires: ${pairing.expiresAt}';
  }

  @override
  Widget build(BuildContext context) {
    final pairing = _pairing;
    final publicUrl = pairing?.publicUrl.trim() ?? '';
    final diagnosticsUrl = preferredMobileRuntimeUrl(
      pairing,
      fallback: widget.api.baseUrl,
    );
    final urls = <String>[
      if (publicUrl.isNotEmpty) publicUrl,
      widget.api.baseUrl,
      if (pairing != null) ...pairing.lanUrls,
    ].where((url) => url.trim().isNotEmpty).toSet().toList();

    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('Server Control'),
      content: SizedBox(
        width: 760,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              _ServerStatusStrip(
                status: _status,
                online: _session != null,
                tunnelOnline: publicUrl.isNotEmpty,
                session: _session,
                apiBaseUrl: widget.api.baseUrl,
              ),
              const SizedBox(height: 12),
              _ServerMetricGrid(
                session: _session,
                pairing: pairing,
                apiBaseUrl: widget.api.baseUrl,
              ),
              if (_errorText.trim().isNotEmpty) ...[
                const SizedBox(height: 12),
                Text(_errorText, style: const TextStyle(color: _red)),
              ],
              const SizedBox(height: 16),
              _ServerSectionHeader(
                icon: Icons.verified_user_outlined,
                title: 'Runtime Access',
                actionLabel: _authLoading ? null : 'Refresh',
                onAction: _authLoading ? null : _refreshAuth,
              ),
              const SizedBox(height: 8),
              _RuntimeAuthPanel(
                authState: _authState,
                providers: _authProviders,
                loading: _authLoading,
                errorText: _authErrorText,
                onTailscaleLogin: _authLoading ? null : _loginWithTailscale,
                onDevLogin: _authLoading ? null : _loginForDevelopment,
                onLogout: _authLoading ? null : _logoutRuntimeAuth,
              ),
              const SizedBox(height: 18),
              _ServerSectionHeader(
                icon: Icons.phone_iphone,
                title: 'Mobile Pairing',
                actionLabel: pairing == null ? null : 'Copy Invite',
                onAction:
                    pairing == null ? null : () => _copy(_mobilePairingText),
              ),
              const SizedBox(height: 8),
              if (pairing == null)
                const Text(
                  'Runtime pairing is unavailable until the server is online.',
                  style: TextStyle(color: _muted, fontSize: 13),
                )
              else
                _MobilePairingPanel(
                  pairing: pairing,
                  publicUrl: publicUrl,
                  fallbackUrl: widget.api.baseUrl,
                  onCopy: _copy,
                ),
              const SizedBox(height: 18),
              _ServerSectionHeader(
                icon: Icons.monitor_heart_outlined,
                title: 'Mobile Diagnostics',
                actionLabel: _pushLoading ? null : 'Refresh',
                onAction: _pushLoading ? null : _refreshPushStatus,
              ),
              const SizedBox(height: 8),
              _MobileDiagnosticsPanel(
                pairing: pairing,
                pushStatus: _pushStatus,
                pushLoading: _pushLoading,
                pushErrorText: _pushErrorText,
                publicUrl: publicUrl,
                preferredUrl: diagnosticsUrl,
                fallbackUrl: widget.api.baseUrl,
              ),
              const SizedBox(height: 18),
              const _ServerSectionHeader(
                icon: Icons.link,
                title: 'Runtime URLs',
              ),
              const SizedBox(height: 8),
              for (final url in urls)
                _ServerUrlRow(
                  url: url,
                  primary: url == publicUrl,
                  onCopy: () => _copy(url),
                  onOpen: () => _open(url),
                ),
              const Divider(color: _line, height: 28),
              const _ServerSectionHeader(
                icon: Icons.terminal,
                title: 'Terminal Control',
              ),
              const SizedBox(height: 8),
              _ServerCommandRow(
                icon: Icons.cloud_done_outlined,
                label: 'Default mobile server',
                command: _defaultCommand,
                onCopy: _copy,
              ),
              FilledButton.icon(
                onPressed: () => unawaited(
                  _openTerminalWithCommand(_defaultCommand),
                ),
                icon: const Icon(Icons.open_in_new, size: 18),
                label: const Text('Open Mobile Runtime'),
              ),
              const SizedBox(height: 8),
              _ServerCommandRow(
                icon: Icons.cloud_outlined,
                label: 'Force public tunnel',
                command: _tunnelCommand,
                onCopy: _copy,
              ),
              _ServerCommandRow(
                icon: Icons.wifi_tethering_off_outlined,
                label: 'LAN/local only',
                command: _localOnlyCommand,
                onCopy: _copy,
              ),
              _ServerCommandRow(
                icon: Icons.stop,
                label: 'Stop server',
                command: 'Press Ctrl-C in the Terminal running server.sh',
                onCopy: _copy,
              ),
              const SizedBox(height: 10),
              _ServerOpsBar(
                onRefresh: _refreshRuntime,
                onOpenScript: () => _open(_serverScriptPath),
                onOpenLog: () => _open(_serverLogPath),
                onCopyLogPath: () => _copy(_serverLogPath),
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: widget.onPairRuntime,
          child: const Text('Pair Device'),
        ),
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Close'),
        ),
      ],
    );
  }
}

class _RuntimeAuthPanel extends StatelessWidget {
  const _RuntimeAuthPanel({
    required this.authState,
    required this.providers,
    required this.loading,
    required this.errorText,
    required this.onTailscaleLogin,
    required this.onDevLogin,
    required this.onLogout,
  });

  final RuntimeAuthState? authState;
  final List<RuntimeAuthProvider> providers;
  final bool loading;
  final String errorText;
  final VoidCallback? onTailscaleLogin;
  final VoidCallback? onDevLogin;
  final VoidCallback? onLogout;

  RuntimeAuthProvider? _provider(String id) {
    for (final provider in providers) {
      if (provider.id == id) {
        return provider;
      }
    }
    return null;
  }

  @override
  Widget build(BuildContext context) {
    final state = authState;
    final identity = state?.identity;
    final user = state?.user;
    final signedIn = state?.authenticated == true;
    final tailscale = _provider('tailscale');
    final dev = _provider('dev');
    final displayName = [
      identity?.displayName ?? '',
      user?.displayName ?? '',
      identity?.email ?? '',
      user?.primaryEmail ?? '',
    ].firstWhere((value) => value.trim().isNotEmpty, orElse: () => 'Signed in');
    final subtitle = signedIn
        ? [
            identity?.provider ?? '',
            identity?.email ?? user?.primaryEmail ?? '',
            identity?.tailnetDevice ?? '',
          ].where((value) => value.trim().isNotEmpty).join(' · ')
        : 'Quickly sign in to this runtime. More identity providers are coming soon.';
    final plannedProviders = providers
        .where((provider) =>
            provider.id != 'tailscale' &&
            provider.id != 'dev' &&
            !provider.enabled)
        .toList(growable: false);

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: Color.alphaBlend(_blue.withValues(alpha: 0.025), _softGrey),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: _line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: 30,
                height: 30,
                decoration: BoxDecoration(
                  color: signedIn
                      ? const Color(0x163ecf8e)
                      : const Color(0x18f0d35a),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  signedIn
                      ? Icons.verified_user_outlined
                      : Icons.lock_outline_rounded,
                  color: signedIn ? _green : _yellow,
                  size: 17,
                ),
              ),
              const SizedBox(width: 9),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            loading
                                ? 'Checking access...'
                                : signedIn
                                    ? displayName
                                    : 'Choose sign-in',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: _text,
                              fontSize: 13,
                              fontWeight: _appStrongFontWeight,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        _RuntimeAuthStatusChip(
                          label: signedIn ? 'Connected' : 'Secure',
                          color: signedIn ? _green : _yellow,
                        ),
                      ],
                    ),
                    const SizedBox(height: 2),
                    Text(
                      subtitle,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11.5),
                    ),
                  ],
                ),
              ),
            ],
          ),
          if (errorText.trim().isNotEmpty) ...[
            const SizedBox(height: 10),
            Text(
              errorText.trim(),
              style: const TextStyle(color: _red, fontSize: 12),
            ),
          ],
          const SizedBox(height: 10),
          Wrap(
            spacing: 7,
            runSpacing: 7,
            children: [
              if (!signedIn)
                FilledButton.icon(
                  style: FilledButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding:
                        const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                  ),
                  onPressed: tailscale?.enabled == true && !loading
                      ? onTailscaleLogin
                      : null,
                  icon: const Icon(Icons.vpn_lock_outlined, size: 16),
                  label: const Text('Tailscale'),
                ),
              if (!signedIn && dev != null)
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding:
                        const EdgeInsets.symmetric(horizontal: 11, vertical: 8),
                  ),
                  onPressed: dev.enabled && !loading ? onDevLogin : null,
                  icon: const Icon(Icons.code, size: 16),
                  label: const Text('Dev'),
                ),
              if (signedIn)
                OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    visualDensity: VisualDensity.compact,
                    padding:
                        const EdgeInsets.symmetric(horizontal: 11, vertical: 8),
                  ),
                  onPressed: loading ? null : onLogout,
                  icon: const Icon(Icons.logout, size: 16),
                  label: const Text('Sign out'),
                ),
              if (plannedProviders.isNotEmpty)
                _RuntimeAuthStatusChip(
                  label: '${plannedProviders.length} planned',
                  color: _muted,
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _RuntimeAuthStatusChip extends StatelessWidget {
  const _RuntimeAuthStatusChip({required this.label, required this.color});

  final String label;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 22,
      padding: const EdgeInsets.symmetric(horizontal: 8),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.10),
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: color.withValues(alpha: 0.22)),
      ),
      alignment: Alignment.center,
      child: Text(
        label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: color,
          fontSize: 10.5,
          fontWeight: _appFontWeight,
        ),
      ),
    );
  }
}

class _MobileDiagnosticsPanel extends StatelessWidget {
  const _MobileDiagnosticsPanel({
    required this.pairing,
    required this.pushStatus,
    required this.pushLoading,
    required this.pushErrorText,
    required this.publicUrl,
    required this.preferredUrl,
    required this.fallbackUrl,
  });

  final RuntimePairing? pairing;
  final MobilePushStatus? pushStatus;
  final bool pushLoading;
  final String pushErrorText;
  final String publicUrl;
  final String preferredUrl;
  final String fallbackUrl;

  @override
  Widget build(BuildContext context) {
    final status = pushStatus;
    final hasPublicUrl = publicUrl.trim().isNotEmpty;
    final pushLabel = pushLoading
        ? 'checking'
        : status == null
            ? 'unavailable'
            : !status.enabled
                ? 'disabled'
                : status.registered
                    ? 'registered'
                    : 'not registered';
    final pushColor = pushLoading
        ? _yellow
        : status == null
            ? _muted
            : status.degraded
                ? _yellow
                : status.enabled && status.registered
                    ? _green
                    : _muted;
    final details = <Widget>[
      _MobileDiagnosticRow(
        label: 'Public URL',
        value: hasPublicUrl ? publicUrl : 'not advertised',
        ok: hasPublicUrl,
      ),
      _MobileDiagnosticRow(
        label: 'Preferred mobile URL',
        value: preferredUrl.trim().isEmpty ? fallbackUrl : preferredUrl,
        ok: preferredUrl.trim().isNotEmpty || fallbackUrl.trim().isNotEmpty,
      ),
      _MobileDiagnosticRow(
        label: 'Pairing',
        value: pairing == null ? 'unavailable' : 'code ${pairing!.code}',
        ok: pairing != null,
      ),
      _MobileDiagnosticRow(
        label: 'Push',
        value: pushLabel,
        ok: status != null && status.enabled && !status.degraded,
        valueColor: pushColor,
      ),
    ];
    if (status != null && status.relayUrl.trim().isNotEmpty) {
      details.add(_MobileDiagnosticRow(
        label: 'Push relay',
        value: status.relayUrl,
        ok: true,
      ));
    }
    if (status != null && status.lastEvent.trim().isNotEmpty) {
      details.add(_MobileDiagnosticRow(
        label: 'Last push event',
        value: status.lastEvent,
        ok: true,
      ));
    }
    final pushError = status?.lastError.trim() ?? '';
    if (pushError.isNotEmpty || pushErrorText.trim().isNotEmpty) {
      details.add(_MobileDiagnosticRow(
        label: 'Push issue',
        value: pushError.isNotEmpty ? pushError : pushErrorText,
        ok: false,
      ));
    }

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: _line),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'Use these checks before pairing an iPhone for public runtime access and push wakeups.',
            style: TextStyle(color: _muted, fontSize: 13),
          ),
          const SizedBox(height: 10),
          ...details,
        ],
      ),
    );
  }
}

class _MobileDiagnosticRow extends StatelessWidget {
  const _MobileDiagnosticRow({
    required this.label,
    required this.value,
    required this.ok,
    this.valueColor,
  });

  final String label;
  final String value;
  final bool ok;
  final Color? valueColor;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 360;
        final valueText = Text(
          value.trim().isEmpty ? '—' : value.trim(),
          softWrap: true,
          overflow: TextOverflow.fade,
          style: TextStyle(
            color: valueColor ?? _text,
            fontSize: 12,
            fontWeight: _appStrongFontWeight,
          ),
        );
        return Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Icon(
                ok ? Icons.check_circle_outline : Icons.info_outline,
                color: ok ? _green : _yellow,
                size: 16,
              ),
              const SizedBox(width: 8),
              if (compact)
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        label,
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                      const SizedBox(height: 2),
                      valueText,
                    ],
                  ),
                )
              else ...[
                SizedBox(
                  width: 150,
                  child: Text(
                    label,
                    style: const TextStyle(color: _muted, fontSize: 12),
                  ),
                ),
                Expanded(child: valueText),
              ],
            ],
          ),
        );
      },
    );
  }
}

class _ServerSectionHeader extends StatelessWidget {
  const _ServerSectionHeader({
    required this.icon,
    required this.title,
    this.actionLabel,
    this.onAction,
  });

  final IconData icon;
  final String title;
  final String? actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(icon, size: 16, color: _muted),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            title,
            style: const TextStyle(color: _muted, fontSize: 12),
          ),
        ),
        if (actionLabel != null)
          TextButton(
            onPressed: onAction,
            child: Text(actionLabel!),
          ),
      ],
    );
  }
}

class _ServerMetricGrid extends StatelessWidget {
  const _ServerMetricGrid({
    required this.session,
    required this.pairing,
    required this.apiBaseUrl,
  });

  final RuntimeSession? session;
  final RuntimePairing? pairing;
  final String apiBaseUrl;

  @override
  Widget build(BuildContext context) {
    final publicUrl = pairing?.publicUrl.trim() ?? '';
    return LayoutBuilder(
      builder: (context, constraints) {
        final compact = constraints.maxWidth < 640;
        final cards = [
          _ServerMetricCard(
            icon: session == null ? Icons.error_outline : Icons.check_circle,
            label: 'Runtime',
            value: session == null ? 'Offline' : 'Online',
            color: session == null ? _red : _green,
          ),
          _ServerMetricCard(
            icon: publicUrl.isEmpty
                ? Icons.cloud_off_outlined
                : Icons.cloud_done_outlined,
            label: 'Tunnel',
            value: publicUrl.isEmpty ? 'Local only' : 'Public',
            color: publicUrl.isEmpty ? _yellow : _green,
          ),
          _ServerMetricCard(
            icon: pairing == null ? Icons.qr_code_2_outlined : Icons.key,
            label: 'Pairing',
            value: pairing?.code ?? 'Unavailable',
            color: pairing == null ? _muted : _yellow,
          ),
          _ServerMetricCard(
            icon: Icons.memory_outlined,
            label: 'Model',
            value: session?.model.trim().isNotEmpty == true
                ? session!.model
                : apiBaseUrl,
            color: _blue,
          ),
        ];
        return GridView.count(
          crossAxisCount: compact ? 2 : 4,
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          crossAxisSpacing: 8,
          mainAxisSpacing: 8,
          childAspectRatio: compact ? 2.35 : 2.25,
          children: cards,
        );
      },
    );
  }
}

class _ServerMetricCard extends StatelessWidget {
  const _ServerMetricCard({
    required this.icon,
    required this.label,
    required this.value,
    required this.color,
  });

  final IconData icon;
  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: _line),
      ),
      child: Row(
        children: [
          Icon(icon, size: 17, color: color),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                Text(label,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _muted, fontSize: 11)),
                const SizedBox(height: 3),
                Text(value,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _text, fontSize: 12)),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _MobilePairingPanel extends StatelessWidget {
  const _MobilePairingPanel({
    required this.pairing,
    required this.publicUrl,
    required this.fallbackUrl,
    required this.onCopy,
  });

  final RuntimePairing pairing;
  final String publicUrl;
  final String fallbackUrl;
  final ValueChanged<String> onCopy;

  @override
  Widget build(BuildContext context) {
    final url = publicUrl.trim().isNotEmpty ? publicUrl.trim() : fallbackUrl;
    final details = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SelectableText(
          pairing.code,
          style: const TextStyle(
            color: _yellow,
            fontSize: 26,
            letterSpacing: 0,
          ),
        ),
        const SizedBox(height: 5),
        SelectableText(
          url,
          style: const TextStyle(color: _text, fontSize: 12),
        ),
        const SizedBox(height: 3),
        Text(
          publicUrl.trim().isEmpty
              ? 'Local network pairing only. Start the tunnel command for mobile access outside LAN.'
              : 'Public mobile access is available through Cloudflare Tunnel.',
          style: const TextStyle(color: _muted, fontSize: 12),
        ),
      ],
    );
    final buttons = [
      IconButton(
        tooltip: 'Copy pairing code',
        onPressed: () => onCopy(pairing.code),
        icon: const Icon(Icons.copy, size: 16, color: _muted),
      ),
      IconButton(
        tooltip: 'Copy URL',
        onPressed: () => onCopy(url),
        icon: const Icon(Icons.link, size: 16, color: _muted),
      ),
    ];

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: _line),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 360;
          if (compact) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Icon(
                      Icons.qr_code_2_outlined,
                      size: 22,
                      color: _yellow,
                    ),
                    const SizedBox(width: 12),
                    Expanded(child: details),
                  ],
                ),
                const SizedBox(height: 6),
                Wrap(spacing: 4, runSpacing: 4, children: buttons),
              ],
            );
          }
          return Row(
            children: [
              const Icon(Icons.qr_code_2_outlined, size: 22, color: _yellow),
              const SizedBox(width: 12),
              Expanded(child: details),
              ...buttons,
            ],
          );
        },
      ),
    );
  }
}

class _ServerOpsBar extends StatelessWidget {
  const _ServerOpsBar({
    required this.onRefresh,
    required this.onOpenScript,
    required this.onOpenLog,
    required this.onCopyLogPath,
  });

  final Future<void> Function() onRefresh;
  final VoidCallback onOpenScript;
  final VoidCallback onOpenLog;
  final VoidCallback onCopyLogPath;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        TextButton.icon(
          onPressed: onRefresh,
          icon: const Icon(Icons.refresh, size: 18),
          label: const Text('Refresh'),
        ),
        TextButton.icon(
          onPressed: onOpenScript,
          icon: const Icon(Icons.description_outlined, size: 18),
          label: const Text('Open Script'),
        ),
        TextButton.icon(
          onPressed: onOpenLog,
          icon: const Icon(Icons.article_outlined, size: 18),
          label: const Text('Open Log'),
        ),
        TextButton.icon(
          onPressed: onCopyLogPath,
          icon: const Icon(Icons.copy, size: 18),
          label: const Text('Copy Log Path'),
        ),
      ],
    );
  }
}

class _ServerStatusStrip extends StatelessWidget {
  const _ServerStatusStrip({
    required this.status,
    required this.online,
    required this.tunnelOnline,
    required this.session,
    required this.apiBaseUrl,
  });

  final String status;
  final bool online;
  final bool tunnelOnline;
  final RuntimeSession? session;
  final String apiBaseUrl;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: _line),
      ),
      child: Row(
        children: [
          Icon(
            tunnelOnline
                ? Icons.cloud_done_outlined
                : online
                    ? Icons.dns
                    : Icons.dns_outlined,
            color: tunnelOnline
                ? _green
                : online
                    ? _yellow
                    : _muted,
            size: 20,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(status, style: const TextStyle(color: _text)),
                const SizedBox(height: 3),
                Text(
                  '${session?.provider ?? 'runtime'} • $apiBaseUrl',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _muted, fontSize: 12),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _ServerCommandRow extends StatelessWidget {
  const _ServerCommandRow({
    required this.icon,
    required this.label,
    required this.command,
    required this.onCopy,
  });

  final IconData icon;
  final String label;
  final String command;
  final ValueChanged<String> onCopy;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
      decoration: BoxDecoration(
        color: _terminalBackground,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: _line),
      ),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 360;
          final commandText = SelectableText(
            command,
            style: const TextStyle(color: _terminalText, fontSize: 12),
          );
          final copyButton = IconButton(
            tooltip: 'Copy command',
            onPressed: () => onCopy(command),
            icon: const Icon(Icons.copy, size: 16, color: _muted),
          );
          if (compact) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(icon, size: 16, color: _terminalAccent),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        label,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 12),
                      ),
                    ),
                    copyButton,
                  ],
                ),
                commandText,
              ],
            );
          }
          return Row(
            children: [
              Icon(icon, size: 16, color: _terminalAccent),
              const SizedBox(width: 8),
              SizedBox(
                width: 130,
                child: Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _muted, fontSize: 12),
                ),
              ),
              Expanded(child: commandText),
              copyButton,
            ],
          );
        },
      ),
    );
  }
}

class _ServerUrlRow extends StatelessWidget {
  const _ServerUrlRow({
    required this.url,
    required this.primary,
    required this.onCopy,
    required this.onOpen,
  });

  final String url;
  final bool primary;
  final VoidCallback onCopy;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: LayoutBuilder(
        builder: (context, constraints) {
          final compact = constraints.maxWidth < 360;
          final icon = Icon(
            primary ? Icons.cloud_done_outlined : Icons.link,
            size: 16,
            color: primary ? _green : _muted,
          );
          final urlText = SelectableText(
            url,
            style: const TextStyle(color: _text, fontSize: 12),
          );
          final actions = [
            IconButton(
              tooltip: 'Copy URL',
              onPressed: onCopy,
              icon: const Icon(Icons.copy, size: 16, color: _muted),
            ),
            IconButton(
              tooltip: 'Open URL',
              onPressed: onOpen,
              icon: const Icon(Icons.open_in_browser, size: 16, color: _muted),
            ),
          ];
          if (compact) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(children: [icon, const SizedBox(width: 8), ...actions]),
                Padding(
                  padding: const EdgeInsets.only(left: 24),
                  child: urlText,
                ),
              ],
            );
          }
          return Row(
            children: [
              icon,
              const SizedBox(width: 8),
              Expanded(child: urlText),
              ...actions,
            ],
          );
        },
      ),
    );
  }
}
