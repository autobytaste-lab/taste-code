// Extracted from review_panel.dart to keep review UI maintainable.
part of '../../main.dart';

class _BrowserPanelHeader extends StatelessWidget {
  const _BrowserPanelHeader({
    required this.tab,
    required this.onOpenExternal,
  });

  final _BrowserPanelTab tab;
  final VoidCallback onOpenExternal;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        const Icon(Icons.web_asset_outlined, size: 16, color: _blue),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            tab.uri.toString(),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: _text,
              fontWeight: _appFontWeight,
              fontSize: 13,
            ),
          ),
        ),
        IconButton(
          tooltip: 'Open in external browser',
          onPressed: onOpenExternal,
          icon: const Icon(Icons.open_in_browser, size: 18, color: _muted),
        ),
      ],
    );
  }
}

class _BrowserPreviewToolbar extends StatelessWidget {
  const _BrowserPreviewToolbar({
    required this.tab,
    required this.inspecting,
    required this.busy,
    required this.statusText,
    required this.onToggleInspect,
    required this.onReload,
    required this.onOpenExternal,
  });

  final _BrowserPanelTab tab;
  final bool inspecting;
  final bool busy;
  final String statusText;
  final VoidCallback? onToggleInspect;
  final VoidCallback onReload;
  final VoidCallback onOpenExternal;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: const BoxDecoration(
        color: _surface,
        border: Border(bottom: BorderSide(color: _line)),
      ),
      child: Row(
        children: [
          const Icon(Icons.web_asset_outlined, size: 15, color: _blue),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              tab.uri.toString(),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(color: _muted, fontSize: 12),
            ),
          ),
          if (statusText.trim().isNotEmpty) ...[
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                statusText,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: statusText.toLowerCase().contains('failed')
                      ? _red
                      : _muted,
                  fontSize: 12,
                ),
              ),
            ),
          ],
          const SizedBox(width: 8),
          TextButton.icon(
            key: const ValueKey('browser-inspect-toggle'),
            onPressed: onToggleInspect,
            icon: Icon(
              inspecting ? Icons.ads_click : Icons.ads_click_outlined,
              size: 14,
            ),
            label: const Text('Inspect'),
          ),
          IconButton(
            tooltip: 'Reload preview',
            onPressed: busy ? null : onReload,
            icon: const Icon(Icons.refresh, size: 18, color: _muted),
          ),
          IconButton(
            tooltip: 'Open in external browser',
            onPressed: onOpenExternal,
            icon: const Icon(Icons.open_in_browser, size: 18, color: _muted),
          ),
        ],
      ),
    );
  }
}

class _BrowserElementPromptCard extends StatelessWidget {
  const _BrowserElementPromptCard({
    required this.context,
    required this.controller,
    required this.sending,
    required this.errorText,
    required this.onSend,
    required this.onCancel,
  });

  final BrowserElementContext context;
  final TextEditingController controller;
  final bool sending;
  final String errorText;
  final Future<void> Function() onSend;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext buildContext) {
    final left = context.rect.x.clamp(12.0, 360.0).toDouble();
    final top = (context.rect.y + context.rect.height + 10)
        .clamp(12.0, 420.0)
        .toDouble();
    return Positioned(
      left: left,
      top: top,
      child: Material(
        color: Colors.transparent,
        child: Container(
          width: 320,
          padding: const EdgeInsets.all(12),
          decoration: BoxDecoration(
            color: _surface,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: _yellow.withValues(alpha: 0.75)),
            boxShadow: const [
              BoxShadow(
                color: Color(0x99000000),
                blurRadius: 18,
                offset: Offset(0, 10),
              ),
            ],
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Modify ${context.elementLabel}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  color: _text,
                  fontWeight: _appFontWeight,
                  fontSize: 13,
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                key: const ValueKey('browser-element-prompt-field'),
                controller: controller,
                enabled: !sending,
                minLines: 2,
                maxLines: 4,
                autofocus: true,
                style: const TextStyle(color: _text, fontSize: 13),
                decoration: const InputDecoration(
                  hintText: 'Describe the change to make…',
                  hintStyle: TextStyle(color: _muted),
                  isDense: true,
                  border: OutlineInputBorder(),
                ),
                onSubmitted: (_) {
                  if (!sending) {
                    unawaited(onSend());
                  }
                },
              ),
              if (errorText.trim().isNotEmpty) ...[
                const SizedBox(height: 6),
                Text(
                  errorText,
                  style: const TextStyle(color: _red, fontSize: 12),
                ),
              ],
              const SizedBox(height: 10),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  TextButton(
                    onPressed: sending ? null : onCancel,
                    child: const Text('Cancel'),
                  ),
                  const SizedBox(width: 8),
                  FilledButton.icon(
                    onPressed: sending ? null : () => unawaited(onSend()),
                    icon: sending
                        ? const SizedBox(
                            width: 14,
                            height: 14,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.send, size: 14),
                    label: const Text('Send'),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

Future<void> _loadBrowserPreviewUri(
  WebViewController controller,
  Uri uri,
) {
  if (uri.scheme.toLowerCase() == 'file') {
    return controller.loadFile(uri.toFilePath());
  }
  return controller.loadRequest(uri);
}

WebViewController _createBrowserPreviewController() {
  PlatformWebViewControllerCreationParams params =
      const PlatformWebViewControllerCreationParams();
  if (WebViewPlatform.instance is WebKitWebViewPlatform) {
    params = WebKitWebViewControllerCreationParams(
      allowsInlineMediaPlayback: true,
      mediaTypesRequiringUserAction: const <PlaybackMediaTypes>{},
      javaScriptCanOpenWindowsAutomatically: true,
    );
  }
  return WebViewController.fromPlatformCreationParams(params);
}

class _BrowserPanelView extends StatefulWidget {
  const _BrowserPanelView({
    required this.tab,
    required this.onOpenExternal,
    required this.onSubmitElementPrompt,
  });

  final _BrowserPanelTab tab;
  final VoidCallback onOpenExternal;
  final Future<void> Function(String prompt, BrowserElementContext context)
      onSubmitElementPrompt;

  @override
  State<_BrowserPanelView> createState() => _BrowserPanelViewState();
}

class _BrowserPanelViewState extends State<_BrowserPanelView> {
  late final WebViewController _controller;
  bool _inspectEnabled = false;
  bool _bridgeBusy = false;
  String _statusText = '';
  BrowserElementContext? _selectedElement;
  final _elementPromptController = TextEditingController();
  bool _sendingElementPrompt = false;
  String _elementPromptError = '';

  @override
  void initState() {
    super.initState();
    _controller = _createBrowserPreviewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..addJavaScriptChannel(
        'BrowserElementSelected',
        onMessageReceived: (message) {
          final context = decodeBrowserElementContextPayload(message.message);
          if (!context.hasMinimumSendContext) {
            setState(() {
              _statusText = 'Inspection returned partial data';
            });
            return;
          }
          setState(() {
            _selectedElement = context;
            _statusText = 'Element selected';
          });
        },
      )
      ..setNavigationDelegate(
        NavigationDelegate(
          onPageFinished: (_) {
            if (_inspectEnabled) {
              unawaited(_enableInspection());
            }
          },
          onWebResourceError: (error) {
            setState(() {
              _statusText = 'Preview load failed';
            });
          },
        ),
      );
    unawaited(_loadBrowserPreviewUri(_controller, widget.tab.uri));
  }

  @override
  void dispose() {
    _elementPromptController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant _BrowserPanelView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.tab.uri != widget.tab.uri) {
      unawaited(_loadBrowserPreviewUri(_controller, widget.tab.uri));
    }
  }

  Future<void> _toggleInspection() async {
    if (_bridgeBusy) {
      return;
    }
    if (_inspectEnabled) {
      await _disableInspection();
      return;
    }
    await _enableInspection();
  }

  Future<void> _enableInspection() async {
    setState(() {
      _bridgeBusy = true;
      _statusText = 'Enabling inspect…';
    });
    try {
      await _controller.runJavaScript(browserElementInspectionScript);
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = true;
        _bridgeBusy = false;
        _statusText = 'Inspect mode on';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = false;
        _bridgeBusy = false;
        _statusText = 'Inspect failed; open externally';
      });
    }
  }

  Future<void> _disableInspection() async {
    setState(() {
      _bridgeBusy = true;
      _selectedElement = null;
    });
    try {
      await _controller.runJavaScript(
        'window.__tasteCodeInspectorSetEnabled && window.__tasteCodeInspectorSetEnabled(false);',
      );
    } catch (_) {}
    if (!mounted) {
      return;
    }
    setState(() {
      _inspectEnabled = false;
      _bridgeBusy = false;
      _statusText = '';
    });
  }

  void _cancelElementPrompt() {
    setState(() {
      _selectedElement = null;
      _elementPromptController.clear();
      _elementPromptError = '';
    });
  }

  Future<void> _sendElementPrompt() async {
    final context = _selectedElement;
    final prompt = _elementPromptController.text.trim();
    if (context == null || prompt.isEmpty || !context.hasMinimumSendContext) {
      setState(() {
        _elementPromptError = 'Select an element and enter a request.';
      });
      return;
    }
    setState(() {
      _sendingElementPrompt = true;
      _elementPromptError = '';
    });
    try {
      await widget.onSubmitElementPrompt(prompt, context);
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _selectedElement = null;
        _elementPromptController.clear();
        _statusText = 'Sent to chat';
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _elementPromptError = 'Send failed: $error';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        _BrowserPreviewToolbar(
          tab: widget.tab,
          inspecting: _inspectEnabled,
          busy: _bridgeBusy,
          statusText: _statusText,
          onToggleInspect: _toggleInspection,
          onReload: () => unawaited(
            _loadBrowserPreviewUri(_controller, widget.tab.uri),
          ),
          onOpenExternal: widget.onOpenExternal,
        ),
        Expanded(
          child: Stack(
            children: [
              Positioned.fill(child: WebViewWidget(controller: _controller)),
              if (_selectedElement != null)
                _BrowserElementPromptCard(
                  context: _selectedElement!,
                  controller: _elementPromptController,
                  sending: _sendingElementPrompt,
                  errorText: _elementPromptError,
                  onSend: _sendElementPrompt,
                  onCancel: _cancelElementPrompt,
                ),
            ],
          ),
        ),
      ],
    );
  }
}
