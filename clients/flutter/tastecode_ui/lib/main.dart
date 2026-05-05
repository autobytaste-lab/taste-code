import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;

const _defaultApiBaseUrl = String.fromEnvironment(
  'TASTECODE_API_BASE',
  defaultValue: 'http://127.0.0.1:8765',
);

const _blue = Color(0xff7dd3fc);
const _appBackground = Color(0xff151923);
const _surface = Color(0xff202635);
const _sidebarBackground = Color(0xff171c28);
const _line = Color(0xff3b4352);
const _text = Color(0xfff2f4f8);
const _muted = Color(0xffa8b0c0);
const _softGrey = Color(0xff242b3a);
const _softBlue = Color(0x187dd3fc);
const _green = Color(0xff83d982);
const _red = Color(0xffff6b8a);
const _yellow = Color(0xfff0d35a);

void main() {
  runApp(TasteCodeApp(api: TasteCodeApi(baseUrl: _defaultApiBaseUrl)));
}

class TasteCodeApp extends StatelessWidget {
  const TasteCodeApp({super.key, required this.api});

  final TasteCodeApi api;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'TasteCode',
      theme: ThemeData(
        useMaterial3: true,
        brightness: Brightness.dark,
        colorScheme: ColorScheme.fromSeed(
          seedColor: _yellow,
          brightness: Brightness.dark,
          primary: _yellow,
          surface: _surface,
        ),
        scaffoldBackgroundColor: _appBackground,
        dividerColor: _line,
        fontFamily: 'monospace',
        textTheme: ThemeData.dark().textTheme.apply(
              bodyColor: _text,
              displayColor: _text,
            ),
      ),
      home: TasteCodeHome(api: api),
    );
  }
}

class TasteCodeHome extends StatefulWidget {
  const TasteCodeHome({super.key, required this.api});

  final TasteCodeApi api;

  @override
  State<TasteCodeHome> createState() => _TasteCodeHomeState();
}

class _TasteCodeHomeState extends State<TasteCodeHome> {
  final _messages = <ChatMessage>[];
  final _toolFeed = <RuntimeTool>[];
  final _inputController = TextEditingController();
  final _terminalInputController = TextEditingController();
  final _scrollController = ScrollController();
  final _focusNode = FocusNode();

  RuntimeSession? _session;
  RuntimeContext? _context;
  FileEntry? _projectRoot;
  RuntimeDiff? _diff;
  List<ProjectChatHistoryItem> _chatHistory = const [];
  List<RuntimeTerminal> _terminals = const [];
  String? _activeTerminalId;
  ChatMessage? _activeAssistant;
  bool _busy = false;
  bool _terminalVisible = false;
  String _status = 'ready';

  @override
  void initState() {
    super.initState();
    _loadSession();
  }

  @override
  void dispose() {
    _inputController.dispose();
    _terminalInputController.dispose();
    _scrollController.dispose();
    _focusNode.dispose();
    widget.api.dispose();
    super.dispose();
  }

  Future<void> _loadSession() async {
    setState(() {
      _status = 'connecting';
    });
    try {
      final session = await widget.api.fetchSession();
      if (!mounted) {
        return;
      }
      setState(() {
        _session = session;
        _context =
            RuntimeContext(used: session.contextUsed, max: session.contextMax);
        _status = 'ready';
      });
      unawaited(_loadWorkspacePanels());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'runtime offline';
        _messages
            .add(ChatMessage.assistant('Runtime connection failed: $error'));
      });
    }
  }

  Future<void> _loadWorkspacePanels() async {
    try {
      final files = await widget.api.fetchFiles();
      final chatHistory = await widget.api.fetchProjectChatHistory();
      final diff = await widget.api.fetchDiff();
      final terminals = await widget.api.fetchTerminals();
      if (!mounted) {
        return;
      }
      setState(() {
        _projectRoot = files;
        _chatHistory = chatHistory;
        _diff = diff;
        _terminals = terminals;
        _activeTerminalId ??= terminals.isEmpty ? null : terminals.first.id;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'workspace panel error';
      });
    }
  }

  Future<void> _refreshDiff() async {
    try {
      final diff = await widget.api.fetchDiff();
      if (!mounted) {
        return;
      }
      setState(() {
        _diff = diff;
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'diff refresh failed';
      });
    }
  }

  Future<void> _createTerminal() async {
    try {
      final terminal = await widget.api.createTerminal();
      if (!mounted) {
        return;
      }
      setState(() {
        _terminals = [..._terminals, terminal];
        _activeTerminalId = terminal.id;
        _terminalVisible = true;
      });
    } catch (_) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'terminal create failed';
      });
    }
  }

  Future<void> _runTerminalCommand() async {
    final terminal = _activeTerminal;
    final command = _terminalInputController.text.trim();
    if (terminal == null || command.isEmpty) {
      return;
    }
    _terminalInputController.clear();
    setState(() {
      _status = 'terminal running';
    });
    try {
      final event = await widget.api.runTerminalCommand(terminal.id, command);
      if (!mounted) {
        return;
      }
      setState(() {
        _terminals = [
          for (final item in _terminals)
            if (item.id == terminal.id) item.withEvent(event) else item,
        ];
        _status =
            event.exitCode == 0 ? 'ready' : 'terminal exit ${event.exitCode}';
      });
      unawaited(_refreshDiff());
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _status = 'terminal error';
      });
    }
  }

  RuntimeTerminal? get _activeTerminal {
    final id = _activeTerminalId;
    if (id == null) {
      return _terminals.isEmpty ? null : _terminals.first;
    }
    for (final terminal in _terminals) {
      if (terminal.id == id) {
        return terminal;
      }
    }
    return _terminals.isEmpty ? null : _terminals.first;
  }

  String get _activeChatTitle {
    for (final item in _chatHistory) {
      if (item.active && item.title.trim().isNotEmpty) {
        return item.title;
      }
    }
    if (_chatHistory.isNotEmpty && _chatHistory.first.title.trim().isNotEmpty) {
      return _chatHistory.first.title;
    }
    return 'New chat';
  }

  String get _projectName {
    final name = _projectRoot?.name.trim();
    if (name != null && name.isNotEmpty) {
      return name;
    }
    final cwd = _session?.cwd.trim();
    if (cwd != null && cwd.isNotEmpty) {
      return cwd.split(RegExp(r'[/\\]+')).last;
    }
    return 'taste-code';
  }

  Future<void> _sendCurrentInput() async {
    if (_busy) {
      return;
    }
    final input = _inputController.text.trim();
    if (input.isEmpty) {
      return;
    }
    _inputController.clear();
    final user = ChatMessage.user(input);
    final assistant = ChatMessage.assistant('');
    setState(() {
      _busy = true;
      _status = 'running';
      _messages.add(user);
      _messages.add(assistant);
      _activeAssistant = assistant;
      _toolFeed.clear();
    });
    _scrollToBottom();

    try {
      await for (final event in widget.api.streamTurn(input)) {
        if (!mounted) {
          return;
        }
        _applyEvent(event);
      }
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _ensureAssistant().appendText('\nError: $error');
        _status = 'error';
      });
      _scrollToBottom();
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          if (_status != 'error') {
            _status = 'ready';
          }
        });
        _focusNode.requestFocus();
      }
    }
  }

  void _applyEvent(RuntimeEvent event) {
    setState(() {
      switch (event.type) {
        case 'start':
          _status = 'running';
          break;
        case 'text':
          _ensureAssistant().appendText(event.text);
          break;
        case 'tool':
          final tool = event.tool;
          if (tool != null) {
            _ensureAssistant().upsertTool(tool);
            _upsertToolFeed(tool);
          }
          break;
        case 'ask':
          final ask = event.ask;
          if (ask != null) {
            _status = 'waiting';
            _ensureAssistant().asks.add(ask);
          }
          break;
        case 'context':
          if (event.context != null) {
            _context = event.context;
          }
          break;
        case 'provider':
          final provider = event.provider;
          final session = _session;
          if (provider != null && session != null) {
            _session = session.copyWith(
              model: provider.model.isEmpty ? null : provider.model,
              provider: provider.provider.isEmpty ? null : provider.provider,
              contextMax: provider.contextMax == 0 ? null : provider.contextMax,
            );
            if (provider.contextMax > 0 && _context != null) {
              _context = RuntimeContext(
                  used: _context!.used, max: provider.contextMax);
            }
          }
          break;
        case 'token_speed':
          final speed = event.tokenSpeed;
          if (speed != null) {
            _status =
                'prompt ${speed.promptProcessingMs}ms / ttft ${speed.timeToFirstTokenMs}ms / decode ${speed.decodeMs}ms';
          }
          break;
        case 'compaction':
          final compaction = event.compaction;
          if (compaction != null) {
            _ensureAssistant().appendText(
              '\n[context compacted: ${compaction.afterTokens} tokens]\n',
            );
          }
          break;
        case 'workforce':
          final workforce = event.workforce;
          if (workforce != null) {
            final count = workforce.teams.length + workforce.agents.length;
            if (count > 0) {
              _status = 'workforce $count active';
            }
          }
          break;
        case 'error':
          if (event.result?.output.trim().isNotEmpty ?? false) {
            _ensureAssistant().appendText(event.result!.output);
          }
          _ensureAssistant().appendText('\nError: ${event.error}');
          if (event.result?.context != null) {
            _context = event.result!.context;
          }
          _status = 'error';
          break;
        case 'done':
          final result = event.result;
          if (result != null) {
            final assistant = _ensureAssistant();
            if (assistant.text.trim().isEmpty &&
                result.output.trim().isNotEmpty) {
              assistant.text = result.output;
            }
            for (final tool in result.tools) {
              assistant.upsertTool(tool);
              _upsertToolFeed(tool);
            }
            _context = result.context;
            final provider = result.provider;
            final session = _session;
            if (provider != null && session != null) {
              _session = session.copyWith(
                model: provider.model.isEmpty ? null : provider.model,
                provider: provider.provider.isEmpty ? null : provider.provider,
                contextMax:
                    provider.contextMax == 0 ? null : provider.contextMax,
              );
            }
          }
          _status = 'ready';
          break;
      }
    });
    _scrollToBottom();
  }

  Future<void> _answerAsk(RuntimeAsk ask, String answer) async {
    final trimmed = answer.trim();
    if (trimmed.isEmpty || ask.answered) {
      return;
    }
    setState(() {
      _status = 'answering';
    });
    try {
      await widget.api.answerAsk(ask.id, trimmed);
      if (!mounted) {
        return;
      }
      setState(() {
        ask.answer = trimmed;
        ask.answered = true;
        _status = _busy ? 'running' : 'ready';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        ask.error = error.toString();
        _status = 'answer failed';
      });
    }
  }

  ChatMessage _ensureAssistant() {
    if (_activeAssistant != null) {
      return _activeAssistant!;
    }
    final assistant = ChatMessage.assistant('');
    _activeAssistant = assistant;
    _messages.add(assistant);
    return assistant;
  }

  void _upsertToolFeed(RuntimeTool tool) {
    final index = _toolFeed.indexWhere((item) => item.key == tool.key);
    if (index >= 0) {
      _toolFeed[index] = tool;
      return;
    }
    _toolFeed.insert(0, tool);
    if (_toolFeed.length > 30) {
      _toolFeed.removeLast();
    }
  }

  void _scrollToBottom() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!_scrollController.hasClients) {
        return;
      }
      _scrollController.animateTo(
        _scrollController.position.maxScrollExtent,
        duration: const Duration(milliseconds: 180),
        curve: Curves.easeOut,
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: SafeArea(
        child: Column(
          children: [
            _Header(
              session: _session,
              contextWindow: _context,
              title: _activeChatTitle,
              projectName: _projectName,
              diff: _diff,
              status: _status,
              apiBaseUrl: widget.api.baseUrl,
              terminalVisible: _terminalVisible,
              onToggleTerminal: () {
                setState(() {
                  _terminalVisible = !_terminalVisible;
                  if (_terminalVisible && _terminals.isEmpty) {
                    unawaited(_createTerminal());
                  }
                });
              },
            ),
            Expanded(
              child: LayoutBuilder(
                builder: (context, constraints) {
                  final showLeft = constraints.maxWidth >= 920;
                  final showRight = constraints.maxWidth >= 1180;
                  final terminalHeight =
                      constraints.maxHeight.clamp(280.0, 420.0).toDouble();
                  return Stack(
                    children: [
                      Positioned.fill(
                        child: Row(
                          children: [
                            if (showLeft)
                              SizedBox(
                                width: 292,
                                child: _ProjectSidebar(
                                  root: _projectRoot,
                                  history: _chatHistory,
                                  onRefresh: _loadWorkspacePanels,
                                ),
                              ),
                            Expanded(
                              child: Column(
                                children: [
                                  Expanded(child: _buildConversation()),
                                  _Composer(
                                    controller: _inputController,
                                    focusNode: _focusNode,
                                    busy: _busy,
                                    session: _session,
                                    status: _status,
                                    onSubmit: _sendCurrentInput,
                                  ),
                                ],
                              ),
                            ),
                            if (showRight)
                              SizedBox(
                                width: 560,
                                child: _ReviewPanel(
                                  diff: _diff,
                                  tools: _toolFeed,
                                  onRefresh: _refreshDiff,
                                ),
                              ),
                          ],
                        ),
                      ),
                      if (_terminalVisible)
                        Positioned(
                          left: 16,
                          right: 16,
                          bottom: 16,
                          height: terminalHeight,
                          child: _TerminalPanel(
                            terminals: _terminals,
                            activeTerminalId: _activeTerminal?.id,
                            controller: _terminalInputController,
                            onSelectTerminal: (id) {
                              setState(() {
                                _activeTerminalId = id;
                              });
                            },
                            onCreateTerminal: _createTerminal,
                            onRunCommand: _runTerminalCommand,
                            onClose: () {
                              setState(() {
                                _terminalVisible = false;
                              });
                            },
                          ),
                        ),
                    ],
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildConversation() {
    if (_messages.isEmpty) {
      return Container(
        color: _surface,
        child: const Center(
          child: Text(
            'Start a TasteCode turn or run a slash command.',
            style: TextStyle(color: _muted),
          ),
        ),
      );
    }
    return Container(
      color: _surface,
      child: ListView.builder(
        controller: _scrollController,
        padding: const EdgeInsets.fromLTRB(24, 26, 24, 18),
        itemCount: _messages.length,
        itemBuilder: (context, index) {
          return Center(
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 850),
              child: _MessageView(
                message: _messages[index],
                onAnswerAsk: _answerAsk,
              ),
            ),
          );
        },
      ),
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({
    required this.session,
    required this.contextWindow,
    required this.title,
    required this.projectName,
    required this.diff,
    required this.status,
    required this.apiBaseUrl,
    required this.terminalVisible,
    required this.onToggleTerminal,
  });

  final RuntimeSession? session;
  final RuntimeContext? contextWindow;
  final String title;
  final String projectName;
  final RuntimeDiff? diff;
  final String status;
  final String apiBaseUrl;
  final bool terminalVisible;
  final VoidCallback onToggleTerminal;

  @override
  Widget build(BuildContext context) {
    final used = contextWindow?.used ?? 0;
    final max = contextWindow?.max ?? 0;
    final pct = max > 0 ? (used / max).clamp(0.0, 1.0).toDouble() : 0.0;
    final totals = _diffTotals(diff);
    final width = MediaQuery.sizeOf(context).width;
    final compact = width < 900;
    final narrow = width < 700;
    return Container(
      height: 50,
      padding: const EdgeInsets.symmetric(horizontal: 14),
      decoration: const BoxDecoration(
        color: _surface,
        border: Border(bottom: BorderSide(color: _line)),
      ),
      child: Row(
        children: [
          _HeaderIconButton(
            tooltip: 'Toggle sidebar',
            icon: Icons.view_sidebar_outlined,
            onPressed: () {},
          ),
          if (!narrow) ...[
            const SizedBox(width: 10),
            const Icon(Icons.arrow_back, size: 18, color: _muted),
            const SizedBox(width: 10),
            const Icon(Icons.arrow_forward, size: 18, color: Color(0xff6f7787)),
            const SizedBox(width: 16),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 6),
              decoration: BoxDecoration(
                color: _yellow,
                borderRadius: BorderRadius.circular(14),
              ),
              child: const Text(
                'Update',
                style: TextStyle(
                  color: Color(0xff171c28),
                  fontWeight: FontWeight.w800,
                  fontSize: 12,
                ),
              ),
            ),
            const SizedBox(width: 18),
          ] else
            const SizedBox(width: 10),
          Expanded(
            child: Row(
              children: [
                Flexible(
                  child: Text(
                    title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 15,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
                if (!narrow) ...[
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      projectName,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 13,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  const Icon(Icons.more_horiz, size: 18, color: _muted),
                ],
              ],
            ),
          ),
          if (!compact) ...[
            _HeaderIconButton(
              tooltip: status,
              icon: Icons.play_arrow_outlined,
              onPressed: () {},
            ),
            const SizedBox(width: 8),
            _ModelMenu(model: session?.model ?? 'model'),
            const SizedBox(width: 8),
            const _CommitButton(),
            const SizedBox(width: 8),
          ],
          _HeaderIconButton(
            tooltip: terminalVisible ? 'Hide terminal' : 'Show terminal',
            icon: terminalVisible ? Icons.keyboard_hide : Icons.terminal,
            onPressed: onToggleTerminal,
          ),
          if (!compact) ...[
            const SizedBox(width: 8),
            _HeaderIconButton(
              tooltip: apiBaseUrl,
              icon: Icons.folder_open_outlined,
              onPressed: () {},
            ),
            const SizedBox(width: 8),
            _DiffBadge(totals: totals),
            const SizedBox(width: 10),
            SizedBox(
              width: 70,
              child: ClipRRect(
                borderRadius: BorderRadius.circular(999),
                child: LinearProgressIndicator(
                  minHeight: 5,
                  value: pct,
                  backgroundColor: const Color(0xff11151f),
                  valueColor: AlwaysStoppedAnimation(
                    pct >= 0.92 ? _red : _green,
                  ),
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _HeaderIconButton extends StatelessWidget {
  const _HeaderIconButton({
    required this.tooltip,
    required this.icon,
    required this.onPressed,
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: onPressed,
        child: SizedBox(
          width: 30,
          height: 30,
          child: Icon(icon, size: 18, color: _muted),
        ),
      ),
    );
  }
}

class _ModelMenu extends StatelessWidget {
  const _ModelMenu({required this.model});

  final String model;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 30,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: _surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: _line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Icon(Icons.code, size: 15, color: _yellow),
          const SizedBox(width: 6),
          ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 84),
            child: Text(
              model,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _text, fontSize: 12),
            ),
          ),
          const SizedBox(width: 4),
          const Icon(Icons.expand_more, size: 15, color: _muted),
        ],
      ),
    );
  }
}

class _CommitButton extends StatelessWidget {
  const _CommitButton();

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 30,
      padding: const EdgeInsets.symmetric(horizontal: 12),
      decoration: BoxDecoration(
        color: _surface,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: _line),
      ),
      child: const Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.tune, size: 16, color: _text),
          SizedBox(width: 7),
          Text(
            'Commit',
            style: TextStyle(color: _text, fontWeight: FontWeight.w700),
          ),
          SizedBox(width: 4),
          Icon(Icons.expand_more, size: 15, color: _muted),
        ],
      ),
    );
  }
}

class _DiffBadge extends StatelessWidget {
  const _DiffBadge({required this.totals});

  final _DiffTotals totals;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 30,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: _softGrey,
        borderRadius: BorderRadius.circular(10),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(
            '+${totals.added}',
            style: const TextStyle(color: _green, fontWeight: FontWeight.w800),
          ),
          const SizedBox(width: 4),
          Text(
            '-${totals.removed}',
            style: const TextStyle(color: _red, fontWeight: FontWeight.w800),
          ),
          const SizedBox(width: 7),
          const Icon(Icons.vertical_split_outlined, size: 16, color: _muted),
        ],
      ),
    );
  }
}

class _MessageView extends StatelessWidget {
  const _MessageView({
    required this.message,
    required this.onAnswerAsk,
  });

  final ChatMessage message;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswerAsk;

  @override
  Widget build(BuildContext context) {
    final isUser = message.role == MessageRole.user;
    if (isUser) {
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Align(
          alignment: Alignment.centerRight,
          child: Container(
            constraints: const BoxConstraints(maxWidth: 620),
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
            decoration: BoxDecoration(
              color: _softGrey,
              borderRadius: BorderRadius.circular(14),
            ),
            child: SelectableText(
              message.text,
              style: const TextStyle(color: _text, height: 1.35),
            ),
          ),
        ),
      );
    }
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(vertical: 18),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: _line)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (message.text.trim().isNotEmpty)
            SelectableText(
              message.text,
              style: const TextStyle(color: _text, height: 1.55, fontSize: 15),
            )
          else
            const Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                SizedBox(
                  width: 14,
                  height: 14,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    valueColor: AlwaysStoppedAnimation(_blue),
                  ),
                ),
                SizedBox(width: 8),
                Text('Working...', style: TextStyle(color: _muted)),
              ],
            ),
          if (message.tools.isNotEmpty) ...[
            const SizedBox(height: 14),
            for (final tool in message.tools.values) _ToolRow(tool: tool),
          ],
          if (message.asks.isNotEmpty) ...[
            const SizedBox(height: 14),
            for (final ask in message.asks)
              _AskPromptView(ask: ask, onAnswer: onAnswerAsk),
          ],
        ],
      ),
    );
  }
}

class _ToolRow extends StatelessWidget {
  const _ToolRow({required this.tool});

  final RuntimeTool tool;

  @override
  Widget build(BuildContext context) {
    final color = tool.isError
        ? _red
        : tool.running
            ? _blue
            : _muted;
    final background = tool.isError
        ? const Color(0x22ff6b8a)
        : tool.running
            ? _softBlue
            : const Color(0x15a8b0c0);
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: background,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color.withValues(alpha: 0.18)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(tool.running ? Icons.sync : Icons.check,
                  size: 16, color: color),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  tool.displayName,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: color, fontWeight: FontWeight.w800),
                ),
              ),
              Text(
                tool.running ? 'running' : tool.shortOutput,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(color: _muted, fontSize: 12),
              ),
            ],
          ),
          if (tool.input.trim().isNotEmpty) ...[
            const SizedBox(height: 5),
            Text(
              summarizeToolInput(tool.input),
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ],
          if (tool.isError && tool.output.trim().isNotEmpty) ...[
            const SizedBox(height: 8),
            SelectableText(
              tool.output,
              style: const TextStyle(color: _red, fontSize: 12),
            ),
          ],
        ],
      ),
    );
  }
}

class _AskPromptView extends StatefulWidget {
  const _AskPromptView({
    required this.ask,
    required this.onAnswer,
  });

  final RuntimeAsk ask;
  final Future<void> Function(RuntimeAsk ask, String answer) onAnswer;

  @override
  State<_AskPromptView> createState() => _AskPromptViewState();
}

class _AskPromptViewState extends State<_AskPromptView> {
  final _controller = TextEditingController();
  final _selected = <String>{};

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ask = widget.ask;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: _softBlue,
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x667dd3fc)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            ask.answered ? 'Answered: ${ask.answer}' : ask.question,
            style: const TextStyle(
              color: _text,
              fontWeight: FontWeight.w800,
            ),
          ),
          if (ask.error != null) ...[
            const SizedBox(height: 6),
            Text(ask.error!, style: const TextStyle(color: _red)),
          ],
          if (!ask.answered) ...[
            const SizedBox(height: 10),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final option in ask.options)
                  ChoiceChip(
                    label: Text(option),
                    selected: _selected.contains(option),
                    onSelected: (_) {
                      if (ask.multiple) {
                        setState(() {
                          if (_selected.contains(option)) {
                            _selected.remove(option);
                          } else {
                            _selected.add(option);
                          }
                        });
                      } else {
                        widget.onAnswer(ask, option);
                      }
                    },
                  ),
                if (ask.multiple && _selected.isNotEmpty)
                  FilledButton.icon(
                    onPressed: () => widget.onAnswer(ask, _selected.join(', ')),
                    icon: const Icon(Icons.check),
                    label: const Text('Submit'),
                  ),
              ],
            ),
            const SizedBox(height: 10),
            Row(
              children: [
                Expanded(
                  child: TextField(
                    controller: _controller,
                    minLines: 1,
                    maxLines: 3,
                    decoration: const InputDecoration(
                      hintText: 'Type an answer',
                      isDense: true,
                      border: OutlineInputBorder(),
                    ),
                    onSubmitted: (value) => widget.onAnswer(ask, value),
                  ),
                ),
                const SizedBox(width: 8),
                IconButton.filled(
                  tooltip: 'Submit answer',
                  onPressed: () => widget.onAnswer(ask, _controller.text),
                  icon: const Icon(Icons.send),
                ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _ProjectSidebar extends StatelessWidget {
  const _ProjectSidebar({
    required this.root,
    required this.history,
    required this.onRefresh,
  });

  final FileEntry? root;
  final List<ProjectChatHistoryItem> history;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final projectName =
        root?.name.trim().isNotEmpty == true ? root!.name : 'taste-code';
    return Container(
      decoration: const BoxDecoration(
        color: _sidebarBackground,
        border: Border(right: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(12, 10, 12, 12),
              children: [
                const _SidebarAction(
                  icon: Icons.edit_square,
                  label: 'New chat',
                ),
                const _SidebarAction(
                  icon: Icons.search,
                  label: 'Search',
                ),
                const _SidebarAction(
                  icon: Icons.grid_view_rounded,
                  label: 'Plugins',
                ),
                const SizedBox(height: 24),
                _SidebarSectionHeader(
                  title: 'Projects',
                  onRefresh: onRefresh,
                ),
                _ProjectRow(name: projectName),
                const SizedBox(height: 12),
                if (history.isEmpty)
                  const Padding(
                    padding: EdgeInsets.symmetric(horizontal: 6, vertical: 4),
                    child: Text(
                      'No project chat history yet.',
                      style: TextStyle(color: _muted, fontSize: 13),
                    ),
                  )
                else
                  for (final item in history) _ProjectHistoryRow(item: item),
                const SizedBox(height: 24),
                const _SidebarSectionHeader(title: 'Chats'),
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 6, vertical: 4),
                  child: Text(
                    'No chats',
                    style: TextStyle(color: Color(0xff6f7787), fontSize: 13),
                  ),
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 14),
            child: Row(
              children: [
                const Icon(Icons.settings_outlined, size: 18, color: _text),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Settings',
                    style: TextStyle(
                      color: _text,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                  decoration: BoxDecoration(
                    color: _surface,
                    borderRadius: BorderRadius.circular(14),
                    border: Border.all(color: _line),
                  ),
                  child: const Text(
                    'Upgrade',
                    style: TextStyle(
                      color: _text,
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

class _SidebarAction extends StatelessWidget {
  const _SidebarAction({
    required this.icon,
    required this.label,
  });

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 7),
      child: Row(
        children: [
          Icon(icon, size: 18, color: _text),
          const SizedBox(width: 12),
          Text(
            label,
            style: const TextStyle(
              color: _text,
              fontSize: 14,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

class _SidebarSectionHeader extends StatelessWidget {
  const _SidebarSectionHeader({
    required this.title,
    this.onRefresh,
  });

  final String title;
  final Future<void> Function()? onRefresh;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 4, 0, 8),
      child: Row(
        children: [
          Expanded(
            child: Text(
              title,
              style: const TextStyle(
                color: _muted,
                fontSize: 13,
                fontWeight: FontWeight.w700,
              ),
            ),
          ),
          if (onRefresh != null) ...[
            IconButton(
              tooltip: 'Refresh project',
              onPressed: onRefresh,
              icon: const Icon(Icons.filter_list, size: 17, color: _muted),
            ),
            IconButton(
              tooltip: 'Refresh project',
              onPressed: onRefresh,
              icon: const Icon(Icons.create_new_folder_outlined,
                  size: 17, color: _muted),
            ),
          ],
        ],
      ),
    );
  }
}

class _ProjectRow extends StatelessWidget {
  const _ProjectRow({required this.name});

  final String name;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: Row(
        children: [
          const Icon(Icons.folder_open_outlined, size: 18, color: _muted),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(
                color: _text,
                fontWeight: FontWeight.w700,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _ProjectHistoryRow extends StatelessWidget {
  const _ProjectHistoryRow({required this.item});

  final ProjectChatHistoryItem item;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(left: 2, right: 0, bottom: 4),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 9),
      decoration: BoxDecoration(
        color: item.active ? const Color(0x24f0d35a) : Colors.transparent,
        borderRadius: BorderRadius.circular(10),
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 13,
                    fontWeight: FontWeight.w800,
                  ),
                ),
                if (item.preview.trim().isNotEmpty) ...[
                  const SizedBox(height: 3),
                  Text(
                    item.preview,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(color: _muted, fontSize: 12),
                  ),
                ],
              ],
            ),
          ),
          const SizedBox(width: 8),
          Text(
            '${item.turnCount}',
            style: const TextStyle(
              color: _muted,
              fontSize: 12,
              fontWeight: FontWeight.w700,
            ),
          ),
        ],
      ),
    );
  }
}

class _ReviewPanel extends StatelessWidget {
  const _ReviewPanel({
    required this.diff,
    required this.tools,
    required this.onRefresh,
  });

  final RuntimeDiff? diff;
  final List<RuntimeTool> tools;
  final Future<void> Function() onRefresh;

  @override
  Widget build(BuildContext context) {
    final lines = diff?.diff.split('\n') ?? const <String>[];
    final totals = _diffTotals(diff);
    return Container(
      decoration: const BoxDecoration(
        color: _sidebarBackground,
        border: Border(left: BorderSide(color: _line)),
      ),
      child: Column(
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 10, 8),
            child: Column(
              children: [
                Row(
                  children: [
                    const Icon(Icons.subject, size: 17, color: _muted),
                    const SizedBox(width: 8),
                    const Text(
                      'Summary',
                      style: TextStyle(color: _muted, fontSize: 13),
                    ),
                    const SizedBox(width: 10),
                    Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 10, vertical: 6),
                      decoration: BoxDecoration(
                        color: _softGrey,
                        borderRadius: BorderRadius.circular(9),
                      ),
                      child: const Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Icon(Icons.fact_check_outlined,
                              size: 15, color: _text),
                          SizedBox(width: 6),
                          Text(
                            'Review',
                            style: TextStyle(
                              color: _text,
                              fontWeight: FontWeight.w800,
                              fontSize: 13,
                            ),
                          ),
                        ],
                      ),
                    ),
                    const Spacer(),
                    IconButton(
                      tooltip: 'Refresh diff',
                      onPressed: onRefresh,
                      icon: const Icon(Icons.refresh, size: 18, color: _muted),
                    ),
                  ],
                ),
                const SizedBox(height: 16),
                Row(
                  children: [
                    const Text(
                      'Last turn',
                      style: TextStyle(
                        color: _text,
                        fontWeight: FontWeight.w800,
                        fontSize: 14,
                      ),
                    ),
                    const Icon(Icons.expand_more, size: 16, color: _muted),
                    const Spacer(),
                    Text(
                      '${totals.files} files',
                      style: const TextStyle(color: _muted, fontSize: 12),
                    ),
                    const SizedBox(width: 8),
                    Text(
                      '+${totals.added}',
                      style: const TextStyle(
                          color: _green, fontWeight: FontWeight.w800),
                    ),
                    const SizedBox(width: 4),
                    Text(
                      '-${totals.removed}',
                      style: const TextStyle(
                          color: _red, fontWeight: FontWeight.w800),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const Divider(height: 1, color: _line),
          Expanded(
            child: diff == null
                ? const Center(
                    child: Text('Loading diff...',
                        style: TextStyle(color: _muted)))
                : lines.where((line) => line.trim().isNotEmpty).isEmpty
                    ? const Center(
                        child: Text('No workspace diff.',
                            style: TextStyle(color: _muted)))
                    : ListView.builder(
                        padding: const EdgeInsets.symmetric(
                            horizontal: 10, vertical: 10),
                        itemCount: lines.length,
                        itemBuilder: (context, index) =>
                            _DiffLine(line: lines[index], number: index + 1),
                      ),
          ),
          if (tools.isNotEmpty) ...[
            const Divider(height: 1, color: _line),
            SizedBox(
              height: 132,
              child: ListView(
                padding: const EdgeInsets.all(12),
                children: [
                  const _PanelTitle('Tool Activity'),
                  for (final tool in tools.take(3))
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: _ToolRow(tool: tool),
                    ),
                ],
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _DiffLine extends StatelessWidget {
  const _DiffLine({required this.line, required this.number});

  final String line;
  final int number;

  @override
  Widget build(BuildContext context) {
    final added = line.startsWith('+') && !line.startsWith('+++');
    final removed = line.startsWith('-') && !line.startsWith('---');
    final header = line.startsWith('diff ') ||
        line.startsWith('@@') ||
        line.startsWith('## ');
    final bg = added
        ? const Color(0x2634d399)
        : removed
            ? const Color(0x26ff6b8a)
            : header
                ? const Color(0x1f7dd3fc)
                : Colors.transparent;
    final fg = added
        ? _green
        : removed
            ? const Color(0xffff8fa3)
            : header
                ? _blue
                : _text;
    return Container(
      color: bg,
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: 42,
            child: Text(
              '$number',
              textAlign: TextAlign.right,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                fontFamily: 'monospace',
              ),
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: SelectableText(
              line,
              style: TextStyle(
                color: fg,
                fontSize: 12,
                height: 1.35,
                fontFamily: 'monospace',
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _DiffTotals {
  const _DiffTotals({
    required this.files,
    required this.added,
    required this.removed,
  });

  final int files;
  final int added;
  final int removed;
}

_DiffTotals _diffTotals(RuntimeDiff? diff) {
  if (diff == null || diff.diff.trim().isEmpty) {
    return const _DiffTotals(files: 0, added: 0, removed: 0);
  }
  var added = 0;
  var removed = 0;
  final files = <String>{};
  for (final line in diff.diff.split('\n')) {
    if (line.startsWith('diff --git ')) {
      final marker = RegExp(r' b/(.+)$').firstMatch(line);
      files.add(marker?.group(1) ?? line);
      continue;
    }
    if (line.startsWith('+') && !line.startsWith('+++')) {
      added++;
    } else if (line.startsWith('-') && !line.startsWith('---')) {
      removed++;
    }
  }
  return _DiffTotals(files: files.length, added: added, removed: removed);
}

class _TerminalPanel extends StatelessWidget {
  const _TerminalPanel({
    required this.terminals,
    required this.activeTerminalId,
    required this.controller,
    required this.onSelectTerminal,
    required this.onCreateTerminal,
    required this.onRunCommand,
    required this.onClose,
  });

  final List<RuntimeTerminal> terminals;
  final String? activeTerminalId;
  final TextEditingController controller;
  final ValueChanged<String> onSelectTerminal;
  final VoidCallback onCreateTerminal;
  final VoidCallback onRunCommand;
  final VoidCallback onClose;

  RuntimeTerminal? get activeTerminal {
    for (final terminal in terminals) {
      if (terminal.id == activeTerminalId) {
        return terminal;
      }
    }
    return terminals.isEmpty ? null : terminals.first;
  }

  @override
  Widget build(BuildContext context) {
    final terminal = activeTerminal;
    return Material(
      color: Colors.transparent,
      elevation: 28,
      borderRadius: BorderRadius.circular(10),
      child: Column(
        children: [
          Expanded(
            child: Container(
              decoration: BoxDecoration(
                color: const Color(0xff11151f),
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: const Color(0xff3b4352)),
                boxShadow: const [
                  BoxShadow(
                    color: Color(0x66000000),
                    blurRadius: 28,
                    offset: Offset(0, 12),
                  ),
                ],
              ),
              child: Column(
                children: [
                  SizedBox(
                    height: 46,
                    child: Row(
                      children: [
                        const SizedBox(width: 10),
                        const Icon(Icons.terminal,
                            size: 18, color: Color(0xfff0d35a)),
                        const SizedBox(width: 8),
                        Expanded(
                          child: SingleChildScrollView(
                            scrollDirection: Axis.horizontal,
                            child: Row(
                              children: [
                                for (final item in terminals)
                                  Padding(
                                    padding: const EdgeInsets.only(right: 6),
                                    child: ChoiceChip(
                                      label: Text(item.name),
                                      selected: item.id == terminal?.id,
                                      onSelected: (_) =>
                                          onSelectTerminal(item.id),
                                    ),
                                  ),
                              ],
                            ),
                          ),
                        ),
                        IconButton(
                          tooltip: 'New terminal',
                          onPressed: onCreateTerminal,
                          icon: const Icon(Icons.add),
                        ),
                        IconButton(
                          tooltip: 'Close terminal',
                          onPressed: onClose,
                          icon: const Icon(Icons.close),
                        ),
                      ],
                    ),
                  ),
                  const Divider(height: 1, color: Color(0xff3b4352)),
                  Expanded(
                    child: terminal == null
                        ? const Center(
                            child: Text('No terminal active.',
                                style: TextStyle(color: Color(0xffa8b0c0))))
                        : ListView(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 14, vertical: 8),
                            children: [
                              Text(terminal.cwd,
                                  style: const TextStyle(
                                      color: Color(0xffa8b0c0), fontSize: 12)),
                              const SizedBox(height: 8),
                              if (terminal.history.isEmpty)
                                const Text('Run a command below.',
                                    style: TextStyle(color: Color(0xffa8b0c0)))
                              else
                                for (final event in terminal.history)
                                  _TerminalEventView(event: event),
                            ],
                          ),
                  ),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
                    child: Row(
                      children: [
                        const Text('>',
                            style: TextStyle(
                                color: Color(0xfff0d35a),
                                fontWeight: FontWeight.w800)),
                        const SizedBox(width: 8),
                        Expanded(
                          child: TextField(
                            controller: controller,
                            minLines: 1,
                            maxLines: 1,
                            decoration: const InputDecoration(
                              isDense: true,
                              hintText: 'Run shell command',
                              border: OutlineInputBorder(),
                            ),
                            onSubmitted: (_) => onRunCommand(),
                          ),
                        ),
                        const SizedBox(width: 8),
                        IconButton.filled(
                          tooltip: 'Run command',
                          onPressed: onRunCommand,
                          icon: const Icon(Icons.play_arrow),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _TerminalEventView extends StatelessWidget {
  const _TerminalEventView({required this.event});

  final TerminalEvent event;

  @override
  Widget build(BuildContext context) {
    final ok = event.exitCode == 0;
    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: ok ? const Color(0x0f83d982) : const Color(0x18ff6b8a),
        borderRadius: BorderRadius.circular(6),
        border: Border.all(
            color: ok ? const Color(0x3383d982) : const Color(0x55ff6b8a)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '> ${event.command}',
            style: const TextStyle(
                color: Color(0xfff0d35a), fontWeight: FontWeight.w800),
          ),
          const SizedBox(height: 6),
          if (event.output.trim().isNotEmpty)
            SelectableText(event.output,
                style: const TextStyle(color: Color(0xffd9e2f2), fontSize: 12)),
          if (event.error.trim().isNotEmpty)
            SelectableText(event.error,
                style: const TextStyle(color: Color(0xffff8fa3), fontSize: 12)),
          const SizedBox(height: 4),
          Text(
            'exit ${event.exitCode} / ${event.durationMs}ms',
            style: const TextStyle(color: Color(0xffa8b0c0), fontSize: 11),
          ),
        ],
      ),
    );
  }
}

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.busy,
    required this.session,
    required this.status,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool busy;
  final RuntimeSession? session;
  final String status;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    return Container(
      color: _surface,
      padding: const EdgeInsets.fromLTRB(28, 8, 28, 20),
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 850),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: _surface,
              borderRadius: BorderRadius.circular(18),
              border: Border.all(color: _line),
              boxShadow: const [
                BoxShadow(
                  color: Color(0x66000000),
                  blurRadius: 22,
                  offset: Offset(0, 10),
                ),
              ],
            ),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(14, 10, 12, 10),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Shortcuts(
                    shortcuts: const <ShortcutActivator, Intent>{
                      SingleActivator(LogicalKeyboardKey.enter, meta: true):
                          ActivateIntent(),
                      SingleActivator(LogicalKeyboardKey.enter, control: true):
                          ActivateIntent(),
                    },
                    child: Actions(
                      actions: <Type, Action<Intent>>{
                        ActivateIntent: CallbackAction<Intent>(
                          onInvoke: (_) {
                            onSubmit();
                            return null;
                          },
                        ),
                      },
                      child: TextField(
                        controller: controller,
                        focusNode: focusNode,
                        enabled: !busy,
                        minLines: 1,
                        maxLines: 5,
                        decoration: const InputDecoration(
                          hintText: 'Ask for follow-up changes',
                          hintStyle: TextStyle(color: _muted),
                          border: InputBorder.none,
                          isDense: true,
                        ),
                        onSubmitted: (_) => onSubmit(),
                      ),
                    ),
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      const Icon(Icons.add, color: _muted, size: 22),
                      const SizedBox(width: 16),
                      const Icon(Icons.security, color: _yellow, size: 16),
                      const SizedBox(width: 5),
                      const Text(
                        'Full access',
                        style: TextStyle(
                          color: _yellow,
                          fontWeight: FontWeight.w700,
                          fontSize: 12,
                        ),
                      ),
                      const Icon(Icons.expand_more, color: _yellow, size: 16),
                      const Spacer(),
                      if (busy)
                        const SizedBox(
                          width: 14,
                          height: 14,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      const SizedBox(width: 10),
                      ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 140),
                        child: Text(
                          session?.model ?? status,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(color: _muted, fontSize: 12),
                        ),
                      ),
                      const SizedBox(width: 4),
                      const Icon(Icons.expand_more, color: _muted, size: 16),
                      const SizedBox(width: 12),
                      Tooltip(
                        message: busy ? status : 'Send',
                        child: InkWell(
                          onTap: busy ? null : onSubmit,
                          borderRadius: BorderRadius.circular(999),
                          child: Container(
                            width: 34,
                            height: 34,
                            decoration: BoxDecoration(
                              color: busy ? const Color(0xff3b4352) : _yellow,
                              shape: BoxShape.circle,
                            ),
                            child: Icon(
                              busy ? Icons.hourglass_top : Icons.arrow_upward,
                              size: 18,
                              color: Colors.white,
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _PanelTitle extends StatelessWidget {
  const _PanelTitle(this.value);

  final String value;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Text(
        value.toUpperCase(),
        style: const TextStyle(
          color: _muted,
          fontWeight: FontWeight.w800,
          fontSize: 12,
        ),
      ),
    );
  }
}

enum MessageRole { user, assistant }

class ChatMessage {
  ChatMessage.user(this.text) : role = MessageRole.user;

  ChatMessage.assistant(this.text) : role = MessageRole.assistant;

  final MessageRole role;
  String text;
  final tools = <String, RuntimeTool>{};
  final asks = <RuntimeAsk>[];

  void appendText(String value) {
    text += value;
  }

  void upsertTool(RuntimeTool tool) {
    tools[tool.key] = tool;
  }
}

class TasteCodeApi {
  TasteCodeApi({required String baseUrl, http.Client? client})
      : baseUrl = baseUrl.replaceAll(RegExp(r'/+$'), ''),
        _client = client ?? http.Client();

  final String baseUrl;
  final http.Client _client;

  Future<RuntimeSession> fetchSession() async {
    final response = await _client.get(_uri('/api/session'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeSession.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<FileEntry> fetchFiles({int depth = 3}) async {
    final response = await _client.get(_uri('/api/files?depth=$depth'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return FileEntry.fromJson(_jsonMap(body['root']));
  }

  Future<List<ProjectChatHistoryItem>> fetchProjectChatHistory() async {
    final response = await _client.get(_uri('/api/chat-history'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['history'])
        .map((item) => ProjectChatHistoryItem.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeDiff> fetchDiff() async {
    final response = await _client.get(_uri('/api/diff'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeDiff.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<List<RuntimeTerminal>> fetchTerminals() async {
    final response = await _client.get(_uri('/api/terminals'));
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    final body = _jsonMap(jsonDecode(response.body));
    return _list(body['terminals'])
        .map((item) => RuntimeTerminal.fromJson(_jsonMap(item)))
        .toList();
  }

  Future<RuntimeTerminal> createTerminal() async {
    final response = await _client.post(
      _uri('/api/terminals'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode(<String, String>{}),
    );
    if (response.statusCode != 201) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return RuntimeTerminal.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Future<TerminalEvent> runTerminalCommand(
      String terminalId, String command) async {
    final response = await _client.post(
      _uri('/api/terminals/$terminalId/run'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'command': command}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
    return TerminalEvent.fromJson(_jsonMap(jsonDecode(response.body)));
  }

  Stream<RuntimeEvent> streamTurn(String input) async* {
    final request = http.Request('POST', _uri('/api/turn'))
      ..headers['Content-Type'] = 'application/json'
      ..body = jsonEncode({'input': input});
    final response = await _client.send(request);
    if (response.statusCode != 200) {
      final body = await response.stream.bytesToString();
      throw TasteCodeApiException(response.statusCode, body);
    }
    await for (final line in response.stream
        .transform(utf8.decoder)
        .transform(const LineSplitter())) {
      final trimmed = line.trim();
      if (trimmed.isEmpty) {
        continue;
      }
      yield RuntimeEvent.fromJson(_jsonMap(jsonDecode(trimmed)));
    }
  }

  Future<void> answerAsk(String id, String answer) async {
    final response = await _client.post(
      _uri('/api/ask/$id'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'answer': answer}),
    );
    if (response.statusCode != 200) {
      throw TasteCodeApiException(response.statusCode, response.body);
    }
  }

  Uri _uri(String path) => Uri.parse('$baseUrl$path');

  void dispose() {
    _client.close();
  }
}

class TasteCodeApiException implements Exception {
  TasteCodeApiException(this.statusCode, this.body);

  final int statusCode;
  final String body;

  @override
  String toString() => 'HTTP $statusCode: $body';
}

class RuntimeSession {
  RuntimeSession({
    required this.model,
    required this.provider,
    required this.sessionId,
    required this.autosavePath,
    required this.permissionMode,
    required this.cwd,
    required this.providerHealth,
    required this.providerError,
    required this.contextUsed,
    required this.contextMax,
  });

  factory RuntimeSession.fromJson(Map<String, dynamic> json) {
    return RuntimeSession(
      model: _string(json['model']),
      provider: _string(json['provider']),
      sessionId: _string(json['sessionId']),
      autosavePath: _string(json['autosavePath']),
      permissionMode: _string(json['permissionMode']),
      cwd: _string(json['cwd']),
      providerHealth: _string(json['providerHealth']),
      providerError: _string(json['providerError']),
      contextUsed: _int(json['contextUsed']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String model;
  final String provider;
  final String sessionId;
  final String autosavePath;
  final String permissionMode;
  final String cwd;
  final String providerHealth;
  final String providerError;
  final int contextUsed;
  final int contextMax;

  RuntimeSession copyWith({
    String? model,
    String? provider,
    int? contextMax,
  }) {
    return RuntimeSession(
      model: model ?? this.model,
      provider: provider ?? this.provider,
      sessionId: sessionId,
      autosavePath: autosavePath,
      permissionMode: permissionMode,
      cwd: cwd,
      providerHealth: providerHealth,
      providerError: providerError,
      contextUsed: contextUsed,
      contextMax: contextMax ?? this.contextMax,
    );
  }
}

class FileEntry {
  FileEntry({
    required this.name,
    required this.path,
    required this.isDir,
    required this.children,
  });

  factory FileEntry.fromJson(Map<String, dynamic> json) {
    return FileEntry(
      name: _string(json['name'], fallback: 'workspace'),
      path: _string(json['path']),
      isDir: _bool(json['isDir']),
      children: _list(json['children'])
          .map((item) => FileEntry.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String name;
  final String path;
  final bool isDir;
  final List<FileEntry> children;
}

class ProjectChatHistoryItem {
  ProjectChatHistoryItem({
    required this.title,
    required this.preview,
    required this.turnCount,
    required this.active,
  });

  factory ProjectChatHistoryItem.fromJson(Map<String, dynamic> json) {
    return ProjectChatHistoryItem(
      title: _string(json['title'], fallback: 'Untitled chat'),
      preview: _string(json['preview']),
      turnCount: _int(json['turnCount']),
      active: _bool(json['active']),
    );
  }

  final String title;
  final String preview;
  final int turnCount;
  final bool active;
}

class RuntimeDiff {
  RuntimeDiff({
    required this.diff,
    required this.hasChanges,
    required this.truncated,
    required this.error,
  });

  factory RuntimeDiff.fromJson(Map<String, dynamic> json) {
    return RuntimeDiff(
      diff: _string(json['diff']),
      hasChanges: _bool(json['hasChanges']),
      truncated: _bool(json['truncated']),
      error: _string(json['error']),
    );
  }

  final String diff;
  final bool hasChanges;
  final bool truncated;
  final String error;
}

class RuntimeEvent {
  RuntimeEvent(this.data);

  factory RuntimeEvent.fromJson(Map<String, dynamic> json) =>
      RuntimeEvent(json);

  final Map<String, dynamic> data;

  String get type => _string(data['type']);
  String get text => _string(data['text']);
  String get error => _string(data['error']);
  RuntimeTool? get tool => data['tool'] == null
      ? null
      : RuntimeTool.fromJson(_jsonMap(data['tool']));
  RuntimeAsk? get ask =>
      data['ask'] == null ? null : RuntimeAsk.fromJson(_jsonMap(data['ask']));
  RuntimeContext? get context => data['context'] == null
      ? null
      : RuntimeContext.fromJson(_jsonMap(data['context']));
  RuntimeTokenSpeed? get tokenSpeed => data['tokenSpeed'] == null
      ? null
      : RuntimeTokenSpeed.fromJson(_jsonMap(data['tokenSpeed']));
  RuntimeCompaction? get compaction => data['compaction'] == null
      ? null
      : RuntimeCompaction.fromJson(_jsonMap(data['compaction']));
  RuntimeWorkforce? get workforce => data['workforce'] == null
      ? null
      : RuntimeWorkforce.fromJson(_jsonMap(data['workforce']));
  RuntimeProvider? get provider => data['provider'] == null
      ? null
      : RuntimeProvider.fromJson(_jsonMap(data['provider']));
  RuntimeSubmitResult? get result => data['result'] == null
      ? null
      : RuntimeSubmitResult.fromJson(_jsonMap(data['result']));
}

class RuntimeTool {
  RuntimeTool({
    required this.id,
    required this.name,
    required this.input,
    required this.output,
    required this.isError,
    required this.running,
  });

  factory RuntimeTool.fromJson(Map<String, dynamic> json) {
    return RuntimeTool(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'tool'),
      input: _string(json['input']),
      output: _string(json['output']),
      isError: _bool(json['isError']),
      running: _bool(json['running']),
    );
  }

  final String id;
  final String name;
  final String input;
  final String output;
  final bool isError;
  final bool running;

  String get key => id.isEmpty ? name : id;
  String get displayName {
    final meta = summarizeToolInput(input);
    return meta.isEmpty ? name : '$name $meta';
  }

  String get shortOutput {
    final trimmed = output.trim().replaceAll(RegExp(r'\s+'), ' ');
    if (trimmed.isEmpty) {
      return '';
    }
    return trimmed.length > 42 ? '${trimmed.substring(0, 42)}...' : trimmed;
  }
}

class RuntimeTerminal {
  RuntimeTerminal({
    required this.id,
    required this.name,
    required this.cwd,
    required this.history,
  });

  factory RuntimeTerminal.fromJson(Map<String, dynamic> json) {
    return RuntimeTerminal(
      id: _string(json['id']),
      name: _string(json['name'], fallback: 'Terminal'),
      cwd: _string(json['cwd']),
      history: _list(json['history'])
          .map((item) => TerminalEvent.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String id;
  final String name;
  final String cwd;
  final List<TerminalEvent> history;

  RuntimeTerminal withEvent(TerminalEvent event) {
    return RuntimeTerminal(
      id: id,
      name: name,
      cwd: cwd,
      history: [...history, event],
    );
  }
}

class TerminalEvent {
  TerminalEvent({
    required this.command,
    required this.output,
    required this.exitCode,
    required this.durationMs,
    required this.error,
  });

  factory TerminalEvent.fromJson(Map<String, dynamic> json) {
    return TerminalEvent(
      command: _string(json['command']),
      output: _string(json['output']),
      exitCode: _int(json['exitCode']),
      durationMs: _int(json['durationMs']),
      error: _string(json['error']),
    );
  }

  final String command;
  final String output;
  final int exitCode;
  final int durationMs;
  final String error;
}

class RuntimeAsk {
  RuntimeAsk({
    required this.id,
    required this.question,
    required this.options,
    required this.multiple,
  });

  factory RuntimeAsk.fromJson(Map<String, dynamic> json) {
    return RuntimeAsk(
      id: _string(json['id']),
      question: _string(json['question']),
      options: _stringList(json['options']),
      multiple: _bool(json['multiple']),
    );
  }

  final String id;
  final String question;
  final List<String> options;
  final bool multiple;
  bool answered = false;
  String answer = '';
  String? error;
}

class RuntimeContext {
  RuntimeContext({required this.used, required this.max});

  factory RuntimeContext.fromJson(Map<String, dynamic> json) {
    return RuntimeContext(
      used: _int(json['used']),
      max: _int(json['max']),
    );
  }

  final int used;
  final int max;
}

class RuntimeTokenSpeed {
  RuntimeTokenSpeed({
    required this.outputTokens,
    required this.tokensPerSecond,
    required this.promptProcessingMs,
    required this.timeToFirstTokenMs,
    required this.decodeMs,
  });

  factory RuntimeTokenSpeed.fromJson(Map<String, dynamic> json) {
    return RuntimeTokenSpeed(
      outputTokens: _int(json['outputTokens']),
      tokensPerSecond: _double(json['tokensPerSecond']),
      promptProcessingMs: _int(json['promptProcessingMs']),
      timeToFirstTokenMs: _int(json['timeToFirstTokenMs']),
      decodeMs: _int(json['decodeMs']),
    );
  }

  final int outputTokens;
  final double tokensPerSecond;
  final int promptProcessingMs;
  final int timeToFirstTokenMs;
  final int decodeMs;
}

class RuntimeCompaction {
  RuntimeCompaction({required this.afterTokens});

  factory RuntimeCompaction.fromJson(Map<String, dynamic> json) {
    return RuntimeCompaction(afterTokens: _int(json['afterTokens']));
  }

  final int afterTokens;
}

class RuntimeProvider {
  RuntimeProvider({
    required this.model,
    required this.provider,
    required this.contextMax,
  });

  factory RuntimeProvider.fromJson(Map<String, dynamic> json) {
    return RuntimeProvider(
      model: _string(json['model']),
      provider: _string(json['provider']),
      contextMax: _int(json['contextMax']),
    );
  }

  final String model;
  final String provider;
  final int contextMax;
}

class RuntimeSubmitResult {
  RuntimeSubmitResult({
    required this.output,
    required this.tools,
    required this.context,
    required this.provider,
  });

  factory RuntimeSubmitResult.fromJson(Map<String, dynamic> json) {
    return RuntimeSubmitResult(
      output: _string(json['output']),
      tools: _list(json['tools'])
          .map((item) => RuntimeTool.fromJson(_jsonMap(item)))
          .toList(),
      context: RuntimeContext.fromJson(_jsonMap(json['context'])),
      provider: json['provider'] == null
          ? null
          : RuntimeProvider.fromJson(_jsonMap(json['provider'])),
    );
  }

  final String output;
  final List<RuntimeTool> tools;
  final RuntimeContext context;
  final RuntimeProvider? provider;
}

class RuntimeWorkforce {
  RuntimeWorkforce({
    required this.teams,
    required this.agents,
  });

  factory RuntimeWorkforce.fromJson(Map<String, dynamic> json) {
    return RuntimeWorkforce(
      teams: _list(json['teams']),
      agents: _list(json['agents']),
    );
  }

  final List<Object?> teams;
  final List<Object?> agents;
}

String summarizeToolInput(String raw) {
  final trimmed = raw.trim();
  if (trimmed.isEmpty) {
    return '';
  }
  try {
    final decoded = jsonDecode(trimmed);
    if (decoded is Map) {
      for (final key in [
        'file_path',
        'path',
        'cmd',
        'command',
        'query',
        'url',
        'pattern'
      ]) {
        final value = decoded[key];
        if (value != null && value.toString().trim().isNotEmpty) {
          return value.toString();
        }
      }
    }
  } catch (_) {}
  final compact = trimmed.replaceAll(RegExp(r'\s+'), ' ');
  return compact.length > 96 ? '${compact.substring(0, 96)}...' : compact;
}

Map<String, dynamic> _jsonMap(Object? value) {
  if (value is Map<String, dynamic>) {
    return value;
  }
  if (value is Map) {
    return value.map((key, item) => MapEntry(key.toString(), item));
  }
  return <String, dynamic>{};
}

List<Object?> _list(Object? value) {
  if (value is List) {
    return value;
  }
  return const [];
}

List<String> _stringList(Object? value) {
  return _list(value).map((item) => item.toString()).toList();
}

String _string(Object? value, {String fallback = ''}) {
  if (value == null) {
    return fallback;
  }
  final text = value.toString();
  return text.isEmpty ? fallback : text;
}

int _int(Object? value) {
  if (value is int) {
    return value;
  }
  if (value is num) {
    return value.toInt();
  }
  return int.tryParse(value?.toString() ?? '') ?? 0;
}

double _double(Object? value) {
  if (value is double) {
    return value;
  }
  if (value is num) {
    return value.toDouble();
  }
  return double.tryParse(value?.toString() ?? '') ?? 0;
}

bool _bool(Object? value) {
  if (value is bool) {
    return value;
  }
  final text = value?.toString().toLowerCase();
  return text == 'true' || text == '1' || text == 'yes';
}
