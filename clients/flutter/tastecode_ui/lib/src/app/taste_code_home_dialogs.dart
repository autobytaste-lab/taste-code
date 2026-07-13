// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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

    final pairedApi = TasteCodeApi(
      baseUrl: result.baseUrl,
      pairingToken: result.token,
    );
    _setHomeState(() {
      _replaceRuntimeApi(pairedApi);
      _session = null;
      _status = 'paired runtime';
      _chats.clear();
      _conversationStore.clear();
      _activeChatId = '';
      _activeWorkspacePath = '';
      _extraProjects = const [];
      _ensureLocalChat(activate: true);
    });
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
            _replaceRuntimeApi(nextApi);
          });
        },
      ),
    );
  }

  /// Shows the admin password login dialog when the runtime returns 401
  /// and password auth is available. On success, stores the token and
  /// recreates the API client so subsequent calls are authenticated.
  Future<void> _showAdminLoginDialog() async {
    if (!mounted) return;

    final usernameController = TextEditingController();
    final passwordController = TextEditingController();
    String? errorText;

    final loggedIn = await showDialog<bool>(
      context: context,
      barrierDismissible: false,
      builder: (ctx) {
        return StatefulBuilder(
          builder: (context, setDialogState) {
            return AlertDialog(
              backgroundColor: ctx.tcPalette.surface,
              title: const Text('Admin Login'),
              content: SizedBox(
                width: 360,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    const Text(
                      'Sign in to access this runtime.',
                      style: TextStyle(fontSize: 14),
                    ),
                    const SizedBox(height: 16),
                    TextField(
                      controller: usernameController,
                      decoration: const InputDecoration(
                        labelText: 'Username',
                        hintText: 'admin',
                      ),
                      autofocus: true,
                      onSubmitted: (_) =>
                          FocusScope.of(context).requestFocus(FocusNode()),
                    ),
                    const SizedBox(height: 12),
                    TextField(
                      controller: passwordController,
                      obscureText: true,
                      decoration: const InputDecoration(
                        labelText: 'Password',
                      ),
                      onSubmitted: (_) {
                        // Trigger login via the button action below.
                      },
                    ),
                    if (errorText != null && errorText!.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Text(errorText!,
                          style: const TextStyle(color: tcRed, fontSize: 13)),
                    ],
                  ],
                ),
              ),
              actions: [
                TextButton(
                  onPressed: () => Navigator.of(ctx).pop(false),
                  style: tcMiniTextButtonStyle(ctx),
                  child: const Text('Cancel'),
                ),
                FilledButton(
                  onPressed: () async {
                    final username = usernameController.text.trim();
                    final password = passwordController.text;
                    if (username.isEmpty || password.isEmpty) {
                      setDialogState(() {
                        errorText = 'Enter username and password.';
                      });
                      return;
                    }
                    try {
                      final result = await _api.loginWithAdminPassword(
                        username: username,
                        password: password,
                      );
                      final prefs = await SharedPreferences.getInstance();
                      await prefs.setString(
                          pairedRuntimeTokenKey, result.token);
                      await prefs.setString(pairedRuntimeUrlKey, _api.baseUrl);
                      Navigator.of(ctx).pop(true);
                    } catch (error) {
                      final msg = error is TasteCodeApiException
                          ? error.userMessage
                          : error.toString();
                      setDialogState(() {
                        errorText = msg;
                      });
                    }
                  },
                  style: tcMiniFilledButtonStyle(ctx),
                  child: const Text('Sign In'),
                ),
              ],
            );
          },
        );
      },
    );

    usernameController.dispose();
    passwordController.dispose();

    if (!mounted || loggedIn != true) {
      _adminLoginAttempted = false; // Allow retry on cancel/wrong password
      return;
    }

    // Recreate the API with the new token and reload the session.
    final oldApi = _api;
    final prefs = await SharedPreferences.getInstance();
    final token = prefs.getString(pairedRuntimeTokenKey) ?? '';
    final nextApi = TasteCodeApi(
      baseUrl: oldApi.baseUrl,
      pairingToken: token.trim().isEmpty ? null : token.trim(),
    );
    _setHomeState(() {
      _replaceRuntimeApi(nextApi);
      _session = null;
      _status = 'authenticating';
      _chats.clear();
      _conversationStore.clear();
      _activeChatId = '';
      _activeWorkspacePath = '';
      _extraProjects = const [];
      _ensureLocalChat(activate: true);
    });
    unawaited(_loadSession());
    unawaited(_loadWorkspaces());
  }
}
