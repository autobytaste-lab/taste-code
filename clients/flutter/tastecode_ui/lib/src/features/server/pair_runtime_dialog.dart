// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _PairedRuntimeResult {
  const _PairedRuntimeResult({
    required this.baseUrl,
    required this.token,
  });

  final String baseUrl;
  final String token;
}

class _PairRuntimeDialog extends StatefulWidget {
  const _PairRuntimeDialog({
    required this.api,
  });

  final TasteCodeApi api;

  @override
  State<_PairRuntimeDialog> createState() => _PairRuntimeDialogState();
}

class _PairRuntimeDialogState extends State<_PairRuntimeDialog> {
  late final TextEditingController _urlController;
  late final TextEditingController _codeController;

  RuntimePairing? _localPairing;
  String _errorText = '';
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _urlController = TextEditingController(text: widget.api.baseUrl);
    _codeController = TextEditingController();
    unawaited(_loadPairing());
  }

  @override
  void dispose() {
    _urlController.dispose();
    _codeController.dispose();
    super.dispose();
  }

  Future<void> _loadPairing() async {
    try {
      final pairing = await widget.api.fetchPairing();
      if (!mounted) {
        return;
      }
      final preferredUrl = _preferredPairingUrl(pairing);
      setState(() {
        _localPairing = pairing;
        if (preferredUrl.trim().isNotEmpty) {
          _urlController.text = preferredUrl;
        }
        _loading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _errorText =
            'Current runtime pairing unavailable: ${_pairingErrorText(error)}';
        _loading = false;
      });
    }
  }

  String _preferredPairingUrl(RuntimePairing pairing) {
    final current = widget.api.baseUrl.trim();
    final base = pairing.baseUrl.trim();
    final public = pairing.publicUrl.trim();
    final currentHost = Uri.tryParse(current)?.host ?? '';
    for (final candidate in [public, base, ...pairing.lanUrls]) {
      final host = Uri.tryParse(candidate.trim())?.host ?? '';
      if (currentHost.isNotEmpty && host == currentHost) {
        return candidate.trim();
      }
    }
    if (public.isNotEmpty) {
      return public;
    }
    if (base.isNotEmpty) {
      return base;
    }
    for (final candidate in pairing.lanUrls) {
      final host = Uri.tryParse(candidate.trim())?.host ?? '';
      if (host.startsWith('192.168.')) {
        return candidate.trim();
      }
    }
    return pairing.lanUrls.isEmpty ? '' : pairing.lanUrls.first.trim();
  }

  String _pairingErrorText(Object error) {
    if (error is TasteCodeApiException) {
      return error.userMessage;
    }
    final text = error.toString();
    final lower = text.toLowerCase();
    if (error is TimeoutException ||
        error is io.SocketException ||
        lower.contains('timed out') ||
        lower.contains('failed host lookup') ||
        lower.contains('connection refused')) {
      return TasteCodeApiException(0, text).userMessage;
    }
    return text;
  }

  Future<void> _pair() async {
    final baseUrl = _urlController.text.trim().replaceAll(
          RegExp(r'/+$'),
          '',
        );
    final code = _codeController.text.trim();
    if (baseUrl.isEmpty || code.isEmpty) {
      setState(() {
        _errorText = 'Enter the Mac runtime URL and pairing code.';
      });
      return;
    }

    setState(() {
      _loading = true;
      _errorText = '';
    });

    TasteCodeApi? nextApi;
    try {
      nextApi = TasteCodeApi(baseUrl: baseUrl);
      final verified = await nextApi.verifyPairing(code);
      final pairedUrl = preferredMobileRuntimeUrl(verified, fallback: baseUrl);
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(pairedRuntimeUrlKey, pairedUrl);
      await preferences.setString(pairedRuntimeTokenKey, verified.token);
      nextApi.dispose();
      nextApi = null;
      if (!mounted) {
        return;
      }
      FocusManager.instance.primaryFocus?.unfocus();
      Navigator.of(context).pop(_PairedRuntimeResult(
        baseUrl: pairedUrl,
        token: verified.token,
      ));
    } catch (error) {
      nextApi?.dispose();
      if (!mounted) {
        return;
      }
      setState(() {
        _loading = false;
        _errorText = 'Pairing failed: ${_pairingErrorText(error)}';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final pairing = _localPairing;
    return AlertDialog(
      backgroundColor: context.tcPalette.surface,
      title: const Text('Pair Mac Runtime'),
      content: SizedBox(
        width: 420,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (pairing != null) ...[
              Text(
                'Code shown by this Mac runtime',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
              ),
              const SizedBox(height: 8),
              SelectableText(
                pairing.code,
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 30,
                  letterSpacing: 0,
                  fontWeight: tcAppStrongFontWeight,
                ),
              ),
              const SizedBox(height: 10),
              SelectableText(
                [
                  if (pairing.publicUrl.trim().isNotEmpty) pairing.publicUrl,
                  if (pairing.lanUrls.isEmpty) pairing.baseUrl,
                  if (pairing.lanUrls.isNotEmpty) ...pairing.lanUrls,
                ].where((value) => value.trim().isNotEmpty).join('\n'),
                style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
              ),
              const Divider(color: tcLine, height: 28),
            ],
            TextField(
              controller: _urlController,
              decoration: const InputDecoration(
                labelText: 'Mac runtime URL',
                hintText: 'http://192.168.1.20:8765',
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              controller: _codeController,
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(
                labelText: 'Pairing code',
              ),
              onSubmitted: (_) => _pair(),
            ),
            if (_errorText.trim().isNotEmpty) ...[
              const SizedBox(height: 12),
              Text(_errorText, style: const TextStyle(color: tcRed)),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: _loading ? null : () => Navigator.of(context).pop(),
          style: tcMiniTextButtonStyle(context),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _loading ? null : _pair,
          style: tcMiniFilledButtonStyle(context),
          child: Text(_loading ? 'Checking...' : 'Pair'),
        ),
      ],
    );
  }
}
