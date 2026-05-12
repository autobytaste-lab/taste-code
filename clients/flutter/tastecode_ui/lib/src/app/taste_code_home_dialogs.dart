// Extracted from taste_code_home.dart to keep home state maintainable.
part of '../tastecode_ui.dart';

extension _TasteCodeHomeDialogs on _TasteCodeHomeState {
  Future<void> _showPairRuntimeDialog() async {
    if (!mounted) {
      return;
    }

    final result = await showDialog<_PairedRuntimeResult>(
      context: context,
      builder: (context) => _PairRuntimeDialog(api: _api),
    );
    if (!mounted || result == null) {
      return;
    }

    final oldApi = _api;
    final pairedApi = TasteCodeApi(
      baseUrl: result.baseUrl,
      pairingToken: result.token,
    );
    _setHomeState(() {
      _api = pairedApi;
      _session = null;
      _status = 'paired runtime';
      _chats.clear();
      _conversationStore.clear();
      _activeChatId = '';
      _activeWorkspacePath = '';
      _extraProjects = const [];
      _ensureLocalChat(activate: true);
    });
    oldApi.dispose();
    unawaited(_loadSession());
    unawaited(_loadWorkspaces());
    showTasteCodeToast(context, 'Paired with ${result.baseUrl}');
  }

  Future<void> _showServerControlDialog() async {
    if (!mounted) {
      return;
    }
    await showDialog<void>(
      context: context,
      builder: (context) => _ServerControlDialog(
        api: _api,
        workspacePath: _workspacePath,
        onPairRuntime: () {
          Navigator.of(context).pop();
          unawaited(_showPairRuntimeDialog());
        },
        onRuntimeAuthToken: (token) {
          final oldApi = _api;
          final nextApi = TasteCodeApi(
            baseUrl: oldApi.baseUrl,
            pairingToken: oldApi.pairingToken,
            runtimeAuthToken: token.trim(),
          );
          _setHomeState(() {
            _api = nextApi;
          });
          oldApi.dispose();
        },
      ),
    );
  }
}
