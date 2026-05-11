part of '../../main.dart';

class TasteCodeIosHome extends StatefulWidget {
  const TasteCodeIosHome({
    super.key,
    required this.api,
    this.initiallyPaired = false,
  });

  final TasteCodeApi api;
  final bool initiallyPaired;

  @override
  State<TasteCodeIosHome> createState() => _TasteCodeIosHomeState();
}

class _TasteCodeIosHomeState extends State<TasteCodeIosHome> {
  late TasteCodeApi _api;
  late bool _paired;
  RuntimeSession? _session;
  RuntimeWorkspaceList? _workspaces;
  MobilePushStatus? _pushStatus;
  bool _refreshing = false;
  bool _pairing = false;
  bool _sending = false;
  bool _registeringPush = false;
  String _status = 'Pair your Mac runtime';
  String _errorText = '';
  final _pairUrlController = TextEditingController(text: _defaultApiBaseUrl);
  final _pairCodeController = TextEditingController();
  final _composerController = TextEditingController();
  final _chatScrollController = ScrollController();
  final _messages = <ChatMessage>[];
  _IosMobileRightPanelMode _mobileRightPanelMode =
      _IosMobileRightPanelMode.approvals;

  RuntimeWorkspaceEntry? get _activeWorkspace {
    final workspaces = _workspaces;
    if (workspaces == null) {
      return null;
    }
    return workspaces.workspace ??
        (workspaces.workspaces.isEmpty ? null : workspaces.workspaces.first);
  }

  @override
  void initState() {
    super.initState();
    _api = widget.api;
    _paired = widget.initiallyPaired || widget.api.pairingToken.isNotEmpty;
    _pairUrlController.text =
        widget.api.baseUrl.isEmpty ? _defaultApiBaseUrl : widget.api.baseUrl;
    if (_paired) {
      _status = 'Checking runtime';
      unawaited(_refreshRuntime());
    }
  }

  @override
  void dispose() {
    _pairUrlController.dispose();
    _pairCodeController.dispose();
    _composerController.dispose();
    _chatScrollController.dispose();
    super.dispose();
  }

  Future<void> _refreshRuntime() async {
    if (!_paired || _refreshing) {
      return;
    }
    setState(() {
      _refreshing = true;
      _errorText = '';
      _status = 'Refreshing runtime';
    });
    try {
      final session = await _api.fetchSession();
      RuntimeWorkspaceList? workspaces;
      MobilePushStatus? pushStatus;
      try {
        workspaces = await _api.fetchWorkspaces();
      } catch (_) {
        workspaces = null;
      }
      try {
        pushStatus = await _api.fetchMobilePushStatus();
      } catch (_) {
        pushStatus = null;
      }
      if (!mounted) {
        return;
      }
      setState(() {
        _session = session;
        _workspaces = workspaces;
        _pushStatus = pushStatus;
        _status = 'Runtime online';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Runtime offline';
        _errorText = _friendlyError(error);
      });
    } finally {
      if (mounted) {
        setState(() {
          _refreshing = false;
        });
      }
    }
  }

  Future<void> _pairRuntime() async {
    final baseUrl = _pairUrlController.text.trim();
    final code = _pairCodeController.text.trim();
    if (baseUrl.isEmpty || code.isEmpty) {
      setState(() {
        _errorText = 'Enter the runtime URL and pairing code.';
      });
      return;
    }
    setState(() {
      _pairing = true;
      _errorText = '';
      _status = 'Pairing runtime';
    });
    final pairingApi = TasteCodeApi(baseUrl: baseUrl);
    try {
      final verified = await pairingApi.verifyPairing(code);
      final pairedUrl = preferredMobileRuntimeUrl(verified, fallback: baseUrl);
      final preferences = await SharedPreferences.getInstance();
      await preferences.setString(_pairedRuntimeUrlKey, pairedUrl);
      await preferences.setString(_pairedRuntimeTokenKey, verified.token);
      final pairedApi = TasteCodeApi(
        baseUrl: pairedUrl,
        pairingToken: verified.token,
      );
      if (!mounted) {
        pairedApi.dispose();
        return;
      }
      setState(() {
        _api.dispose();
        _api = pairedApi;
        _paired = true;
        _pairUrlController.text = pairedUrl;
        _pairCodeController.clear();
        _status = 'Runtime paired';
        _messages.clear();
      });
      _scheduleChatScrollToBottom();
      await _refreshRuntime();
      unawaited(_registerPush());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'Pairing failed';
        _errorText = _friendlyError(error);
      });
    } finally {
      pairingApi.dispose();
      if (mounted) {
        setState(() {
          _pairing = false;
        });
      }
    }
  }

  Future<void> _forgetRuntime() async {
    final preferences = await SharedPreferences.getInstance();
    await preferences.remove(_pairedRuntimeUrlKey);
    await preferences.remove(_pairedRuntimeTokenKey);
    final nextApi = TasteCodeApi(baseUrl: _defaultApiBaseUrl);
    setState(() {
      _api.dispose();
      _api = nextApi;
      _paired = false;
      _session = null;
      _workspaces = null;
      _pushStatus = null;
      _messages.clear();
      _status = 'Pair your Mac runtime';
      _errorText = '';
      _pairUrlController.text = _defaultApiBaseUrl;
    });
  }

  Future<void> _registerPush() async {
    if (!_paired || _registeringPush) {
      return;
    }
    setState(() {
      _registeringPush = true;
    });
    try {
      final token = await IosPushBridge().requestDeviceToken();
      if (token.trim().isEmpty) {
        if (mounted) {
          setState(() {
            _errorText = 'Push permission was not granted.';
          });
        }
        return;
      }
      final status = await _api.registerMobilePushDevice(
        MobilePushRegistration(deviceToken: token),
      );
      if (mounted) {
        setState(() {
          _pushStatus = status;
          _status = status.registered
              ? 'Push notifications enabled'
              : 'Push notifications pending';
        });
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          _errorText = _friendlyError(error);
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _registeringPush = false;
        });
      }
    }
  }

  Future<void> _sendPrompt() async {
    final input = _composerController.text.trim();
    if (input.isEmpty || _sending) {
      return;
    }
    if (!_paired) {
      setState(() {
        _errorText = 'Pair a Mac runtime before starting a chat.';
      });
      return;
    }
    _composerController.clear();
    final assistant = ChatMessage.assistant('', turnDone: false);
    setState(() {
      _sending = true;
      _errorText = '';
      _status = 'Streaming response';
      _messages
        ..add(ChatMessage.user(input))
        ..add(assistant);
    });
    _scheduleChatScrollToBottom();
    try {
      await for (final event in _api.streamTurn(
        input,
        workspaceRoot: _activeWorkspace?.path,
      )) {
        if (!mounted) {
          return;
        }
        setState(() {
          switch (event.type) {
            case 'text':
              assistant.appendText(event.text);
              break;
            case 'tool':
              final tool = event.tool;
              if (tool != null) {
                assistant.upsertTool(tool);
              }
              break;
            case 'ask':
              final ask = event.ask;
              if (ask != null) {
                assistant.appendAsk(ask);
              }
              break;
            case 'done':
              final output = event.result?.output.trim() ?? '';
              if (assistant.text.trim().isEmpty && output.isNotEmpty) {
                assistant.setText(output);
              }
              assistant.turnSummary = event.result?.turnSummary;
              assistant.markTurnDone();
              break;
          }
        });
        _scheduleChatScrollToBottom();
      }
      if (mounted) {
        setState(() {
          assistant.markTurnDone();
          _status = 'Ready';
        });
        _scheduleChatScrollToBottom();
        unawaited(_refreshRuntime());
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          assistant.markTurnDone();
          assistant.text = assistant.text.trim().isEmpty
              ? 'Request failed: ${_friendlyError(error)}'
              : assistant.text;
          _status = 'Request failed';
          _errorText = _friendlyError(error);
        });
        _scheduleChatScrollToBottom();
      }
    } finally {
      if (mounted) {
        setState(() {
          _sending = false;
        });
      }
    }
  }

  void _scheduleChatScrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_chatScrollController.hasClients) {
        return;
      }
      _chatScrollController.animateTo(
        _chatScrollController.position.maxScrollExtent,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
      );
    });
  }

  void _stopActiveTurn() {
    setState(() {
      _sending = false;
      _status = 'Stopped';
      for (final message in _messages.reversed) {
        if (message.role == MessageRole.assistant && !message.turnDone) {
          message.markTurnDone();
          break;
        }
      }
    });
  }

  void _copyChatTarget(String value) {
    final text = value.trim();
    if (text.isEmpty || !mounted) {
      return;
    }
    unawaited(Clipboard.setData(ClipboardData(text: text)));
    showTasteCodeToast(context, 'Copied');
  }

  Future<void> _copyChatArtifactPath(
    String path,
    ArtifactOpenAction action,
  ) async {
    final text = path.trim();
    if (text.isEmpty) {
      return;
    }
    await Clipboard.setData(ClipboardData(text: text));
    if (mounted) {
      showTasteCodeToast(context, 'Artifact path copied');
    }
  }

  void _setComposerPrompt(String prompt) {
    _composerController.text = prompt;
    _composerController.selection = TextSelection.collapsed(
      offset: _composerController.text.length,
    );
  }

  void _setMobileRightPanelMode(_IosMobileRightPanelMode mode) {
    if (_mobileRightPanelMode == mode) {
      return;
    }
    setState(() {
      _mobileRightPanelMode = mode;
    });
  }

  Future<void> _answerAsk(RuntimeAsk ask, String answer) async {
    if (ask.answered) {
      return;
    }
    setState(() {
      ask.answered = true;
      ask.answer = answer;
      ask.error = null;
    });
    try {
      await _api.answerAsk(ask.id, answer);
      if (mounted) {
        setState(() {
          _status = 'Approval sent';
        });
      }
    } catch (error) {
      if (mounted) {
        setState(() {
          ask.answered = false;
          ask.error = _friendlyError(error);
          _errorText = ask.error ?? '';
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!_paired) {
      return Scaffold(
        body: SafeArea(child: _buildPairingPage()),
      );
    }
    return Scaffold(
      body: SafeArea(
        child: _buildChatsPage(),
      ),
    );
  }

  String _friendlyError(Object error) {
    if (error is TasteCodeApiException) {
      return error.userMessage;
    }
    return error.toString();
  }
}
