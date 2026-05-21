part of '../../../main.dart';

extension _TasteCodeIosPairingScreen on _TasteCodeIosHomeState {
  Widget _buildPairingPage() {
    return ListView(
      padding: const EdgeInsets.fromLTRB(20, 24, 20, 28),
      children: [
        const SizedBox(height: 24),
        const Text(
          'TasteCode',
          style: TextStyle(
            color: _text,
            fontSize: 32,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 8),
        const Text(
          'Pair your iPhone with the TasteCode runtime on your Mac.',
          style: TextStyle(color: _muted, fontSize: 15, height: 1.35),
        ),
        const SizedBox(height: 28),
        _IosPanel(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              TextField(
                key: const ValueKey('ios-pair-url'),
                controller: _pairUrlController,
                keyboardType: TextInputType.url,
                textInputAction: TextInputAction.next,
                decoration: const InputDecoration(
                  labelText: 'Runtime URL',
                  hintText: 'https://your-runtime.example.com',
                  prefixIcon: Icon(
                    Icons.link_rounded,
                    size: _iosSmallIconSize,
                  ),
                  prefixIconConstraints: BoxConstraints(minWidth: 36),
                ),
              ),
              const SizedBox(height: 12),
              TextField(
                key: const ValueKey('ios-pair-code'),
                controller: _pairCodeController,
                keyboardType: TextInputType.text,
                textInputAction: TextInputAction.done,
                autocorrect: false,
                enableSuggestions: false,
                enableInteractiveSelection: true,
                textCapitalization: TextCapitalization.characters,
                onChanged: (value) {
                  final normalized = _extractPairingCode(value);
                  if (normalized.isEmpty || normalized == value) {
                    return;
                  }
                  _pairCodeController.value = TextEditingValue(
                    text: normalized,
                    selection: TextSelection.collapsed(
                      offset: normalized.length,
                    ),
                  );
                },
                onSubmitted: (_) => _pairRuntime(),
                decoration: const InputDecoration(
                  labelText: 'Pairing code',
                  hintText: 'Paste or type 123456',
                  prefixIcon: Icon(
                    Icons.pin_outlined,
                    size: _iosSmallIconSize,
                  ),
                  prefixIconConstraints: BoxConstraints(minWidth: 36),
                ),
              ),
              const SizedBox(height: 10),
              Align(
                alignment: Alignment.centerLeft,
                child: TextButton.icon(
                  key: const ValueKey('ios-paste-pair-code-button'),
                  onPressed: _pairing ? null : _pastePairingCodeFromClipboard,
                  style: TextButton.styleFrom(
                    foregroundColor: _blue,
                    padding: const EdgeInsets.symmetric(
                      horizontal: 10,
                      vertical: 8,
                    ),
                    minimumSize: Size.zero,
                    tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                  ),
                  icon: const Icon(
                    Icons.content_paste_rounded,
                    size: _iosSmallIconSize,
                  ),
                  label: const Text('Paste pairing code'),
                ),
              ),
              const SizedBox(height: 16),
              TextButton.icon(
                key: const ValueKey('ios-pair-button'),
                onPressed: _pairing ? null : _pairRuntime,
                style: TextButton.styleFrom(
                  foregroundColor: _yellow,
                  padding: const EdgeInsets.symmetric(vertical: 12),
                ),
                icon: _pairing
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.ios_share, size: _iosSmallIconSize),
                label: Text(_pairing ? 'Pairing' : 'Pair Mac Runtime'),
              ),
            ],
          ),
        ),
        if (_errorText.trim().isNotEmpty) ...[
          const SizedBox(height: 14),
          _IosStatusBanner(text: _errorText, error: true),
        ],
        const SizedBox(height: 18),
        const _IosInfoTile(
          icon: Icons.wifi_tethering,
          title: 'Use Server Control on Mac',
          body:
              'Open the macOS app, start public runtime access, then enter the code shown there.',
        ),
        const SizedBox(height: 10),
        const _IosInfoTile(
          icon: Icons.notifications_active_outlined,
          title: 'Approvals come to your phone',
          body:
              'After pairing, enable push notifications so you can approve runtime requests from iPhone.',
        ),
      ],
    );
  }
}
