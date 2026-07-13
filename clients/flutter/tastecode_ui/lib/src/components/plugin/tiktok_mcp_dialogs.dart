// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _TikTokMcpSetupDialog extends StatelessWidget {
  const _TikTokMcpSetupDialog();

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text(
        'Connect TikTok to TasteCode',
        style: TextStyle(color: context.tcPalette.text),
      ),
      content: SizedBox(
        width: 520,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                'TasteCode will open TikTok in your browser so you can sign in '
                'and say “yes” to connecting your account.',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  height: 1.4,
                ),
              ),
              const SizedBox(height: 14),
              const _TikTokMcpSetupStep(
                icon: Icons.open_in_browser,
                title: '1. We open TikTok for you',
                body:
                    'You will use the normal TikTok sign-in page in your browser.',
              ),
              const SizedBox(height: 10),
              const _TikTokMcpSetupStep(
                icon: Icons.verified_user_outlined,
                title: '2. You approve the connection',
                body:
                    'TikTok asks if TasteCode can connect. You stay in control and can cancel there.',
              ),
              const SizedBox(height: 10),
              const _TikTokMcpSetupStep(
                icon: Icons.check_circle_outline,
                title: '3. TasteCode finishes automatically',
                body:
                    'After TikTok sends you back, TasteCode saves the login securely on this device.',
              ),
              const SizedBox(height: 14),
              Text(
                'You do not need to choose folders, paste codes, or change any developer settings.',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  height: 1.35,
                ),
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).maybePop(false),
          child: const Text('Not now'),
        ),
        FilledButton(
          onPressed: () => Navigator.of(context).pop(true),
          child: const Text('Continue to TikTok'),
        ),
      ],
    );
  }
}

class _TikTokMcpSetupStep extends StatelessWidget {
  const _TikTokMcpSetupStep({
    required this.icon,
    required this.title,
    required this.body,
  });

  final IconData icon;
  final String title;
  final String body;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: context.tcPalette.blue.withValues(alpha: 0.12),
            borderRadius: BorderRadius.circular(10),
          ),
          child: Icon(icon, color: context.tcPalette.blue, size: 18),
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
                  fontWeight: FontWeight.w700,
                  height: 1.25,
                ),
              ),
              const SizedBox(height: 3),
              Text(
                body,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  height: 1.35,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _TikTokMcpCallbackInput {
  const _TikTokMcpCallbackInput({
    required this.code,
    required this.state,
  });

  final String code;
  final String state;
}

class _TikTokMcpCallbackDialog extends StatefulWidget {
  const _TikTokMcpCallbackDialog({
    required this.opened,
    required this.authorizationUrl,
    required this.state,
    required this.pollCallback,
  });

  final bool opened;
  final String authorizationUrl;
  final String state;
  final Future<TikTokMcpOAuthCallbackResult> Function() pollCallback;

  @override
  State<_TikTokMcpCallbackDialog> createState() =>
      _TikTokMcpCallbackDialogState();
}

class _TikTokMcpCallbackDialogState extends State<_TikTokMcpCallbackDialog> {
  Timer? _pollTimer;
  String _status = 'Waiting for TikTok redirect...';
  String _error = '';

  @override
  void initState() {
    super.initState();
    _pollTimer = Timer.periodic(const Duration(seconds: 1), (_) => _poll());
    unawaited(_poll());
  }

  @override
  void dispose() {
    _pollTimer?.cancel();
    super.dispose();
  }

  Future<void> _poll() async {
    try {
      final callback = await widget.pollCallback();
      if (!mounted || !callback.received) {
        return;
      }
      if (callback.error.isNotEmpty) {
        setState(() {
          _error = callback.message.isEmpty ? callback.error : callback.message;
          _status = 'TikTok login failed.';
        });
        return;
      }
      if (callback.code.isNotEmpty) {
        _pollTimer?.cancel();
        Navigator.of(context).pop(
          _TikTokMcpCallbackInput(code: callback.code, state: callback.state),
        );
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: Text(
        'Finish TikTok login',
        style: TextStyle(color: context.tcPalette.text),
      ),
      content: SizedBox(
        width: 560,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (widget.authorizationUrl.trim().isNotEmpty) ...[
                SelectableText(
                  widget.authorizationUrl.trim(),
                  maxLines: 4,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 11,
                    height: 1.3,
                  ),
                ),
                const SizedBox(height: 12),
              ],
              Text(
                widget.opened
                    ? _status
                    : 'Open the URL above, authorize TikTok, then TasteCode will finish automatically.',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 13,
                  height: 1.35,
                ),
              ),
              const SizedBox(height: 10),
              Text(
                'No copy/paste is needed. Keep this dialog open while TikTok redirects back to TasteCode.',
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  height: 1.35,
                ),
              ),
              if (_error.trim().isNotEmpty) ...[
                const SizedBox(height: 10),
                Text(
                  _error.trim(),
                  style: const TextStyle(
                    color: Color(0xffff6b6b),
                    fontSize: 12,
                    height: 1.35,
                  ),
                ),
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
          onPressed: _poll,
          child: const Text('Check now'),
        ),
      ],
    );
  }
}
