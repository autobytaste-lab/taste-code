// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _BrowserLauncherHeader extends StatelessWidget {
  const _BrowserLauncherHeader();

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(Icons.web_asset_outlined, size: 14, color: context.tcPalette.text),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            'Browser',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
        ),
        const SizedBox(width: 6),
        Flexible(
          child: Text(
            'open a URL',
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            textAlign: TextAlign.end,
            style: TextStyle(
              color: context.tcPalette.muted,
              fontSize: tcRightPanelSmallFontSize,
            ),
          ),
        ),
      ],
    );
  }
}

class _BrowserLauncherView extends StatefulWidget {
  const _BrowserLauncherView({required this.onOpen});

  final ValueChanged<String> onOpen;

  @override
  State<_BrowserLauncherView> createState() => _BrowserLauncherViewState();
}

class _BrowserLauncherViewState extends State<_BrowserLauncherView> {
  late final TextEditingController _controller;
  String _errorText = '';

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: 'http://localhost:3000');
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _open(String value) {
    final result = normalizeBrowserAddressInput(value);
    if (!result.isValid) {
      setState(() {
        _errorText = result.error;
      });
      return;
    }
    setState(() {
      _errorText = '';
      _controller.text = result.uri.toString();
      _controller.selection = TextSelection.collapsed(
        offset: _controller.text.length,
      );
    });
    widget.onOpen(result.uri.toString());
  }

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Icon(Icons.web_asset_outlined,
              size: 30, color: context.tcPalette.text),
          const SizedBox(height: 10),
          Text(
            'Open Browser',
            textAlign: TextAlign.center,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: 16,
              fontWeight: tcAppFontWeight,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            'Preview a local app or web page in this right-panel tab.',
            textAlign: TextAlign.center,
            style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
          ),
          const SizedBox(height: 14),
          TextField(
            key: const ValueKey('browser-launcher-address-field'),
            controller: _controller,
            autofocus: true,
            keyboardType: TextInputType.url,
            textInputAction: TextInputAction.go,
            maxLines: 1,
            style: TextStyle(
              color: context.tcPalette.text,
              fontSize: tcRightPanelBaseFontSize,
            ),
            onChanged: (_) {
              if (_errorText.isNotEmpty) {
                setState(() => _errorText = '');
              }
            },
            onSubmitted: _open,
            decoration: InputDecoration(
              labelText: 'URL',
              hintText: 'localhost:3000 or https://example.com',
              errorText: _errorText.isEmpty ? null : _errorText,
              prefixIcon:
                  Icon(Icons.link, size: 16, color: context.tcPalette.muted),
              filled: true,
              fillColor: context.tcPalette.surface,
              border: OutlineInputBorder(
                borderRadius: BorderRadius.circular(12),
              ),
            ),
          ),
          const SizedBox(height: 12),
          FilledButton.icon(
            key: const ValueKey('browser-launcher-open-button'),
            onPressed: () => _open(_controller.text),
            icon: const Icon(Icons.open_in_browser),
            label: const Text('Open in right panel'),
          ),
        ],
      ),
    );
  }
}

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
        Icon(Icons.web_asset_outlined, size: 14, color: context.tcPalette.text),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            tab.uri.toString(),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: TextStyle(
              color: context.tcPalette.text,
              fontWeight: tcAppFontWeight,
              fontSize: tcRightPanelBaseFontSize,
            ),
          ),
        ),
        IconButton(
          tooltip: 'Open in external browser',
          onPressed: onOpenExternal,
          visualDensity: VisualDensity.compact,
          padding: EdgeInsets.zero,
          constraints: const BoxConstraints.tightFor(
            width: tcRightPanelControlSize,
            height: tcRightPanelControlSize,
          ),
          icon: Icon(
            Icons.open_in_browser,
            size: tcRightPanelIconSize,
            color: context.tcPalette.muted,
          ),
        ),
      ],
    );
  }
}

class _BrowserPreviewToolbar extends StatelessWidget {
  const _BrowserPreviewToolbar({
    required this.tab,
    required this.addressController,
    required this.addressErrorText,
    required this.addressLoading,
    required this.inspecting,
    required this.busy,
    required this.statusText,
    required this.selectedSourceTrace,
    required this.onAddressChanged,
    required this.onSubmitAddress,
    required this.onToggleInspect,
    required this.onReload,
    required this.onOpenExternal,
  });

  final _BrowserPanelTab tab;
  final TextEditingController addressController;
  final String addressErrorText;
  final bool addressLoading;
  final bool inspecting;
  final bool busy;
  final String statusText;
  final BrowserSourceTraceContext? selectedSourceTrace;
  final ValueChanged<String> onAddressChanged;
  final ValueChanged<String> onSubmitAddress;
  final VoidCallback? onToggleInspect;
  final VoidCallback onReload;
  final VoidCallback onOpenExternal;

  @override
  Widget build(BuildContext context) {
    final addressHasError = addressErrorText.trim().isNotEmpty;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 5),
      decoration: BoxDecoration(
        color: context.tcPalette.surface,
        border: Border(bottom: BorderSide(color: context.tcPalette.line)),
      ),
      child: Row(
        children: [
          Icon(Icons.web_asset_outlined,
              size: 13, color: context.tcPalette.text),
          const SizedBox(width: 6),
          Expanded(
            child: TextField(
              key: const ValueKey('browser-address-field'),
              controller: addressController,
              enabled: true,
              onChanged: onAddressChanged,
              onSubmitted: onSubmitAddress,
              textInputAction: TextInputAction.done,
              keyboardType: TextInputType.url,
              maxLines: 1,
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: tcRightPanelSmallFontSize,
              ),
              decoration: InputDecoration(
                isDense: true,
                prefixIcon: addressLoading
                    ? const Padding(
                        padding: EdgeInsets.all(10),
                        child: SizedBox(
                          width: 10,
                          height: 10,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        ),
                      )
                    : Icon(Icons.link,
                        size: 13, color: context.tcPalette.muted),
                prefixIconConstraints:
                    const BoxConstraints(minWidth: 26, minHeight: 26),
                hintText: 'Enter URL',
                hintStyle: TextStyle(color: context.tcPalette.muted),
                errorText: addressHasError ? addressErrorText : null,
                errorMaxLines: 1,
                filled: true,
                fillColor: context.tcPalette.sidebarBackground,
                contentPadding:
                    const EdgeInsets.symmetric(horizontal: 8, vertical: 6),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: context.tcPalette.line),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: context.tcPalette.line),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: context.tcPalette.text),
                ),
              ),
            ),
          ),
          if (statusText.trim().isNotEmpty) ...[
            const SizedBox(width: 6),
            Flexible(
              child: Text(
                statusText,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  color: statusText.toLowerCase().contains('failed')
                      ? tcRed
                      : tcMuted,
                  fontSize: tcRightPanelSmallFontSize,
                ),
              ),
            ),
          ],
          if (selectedSourceTrace != null) ...[
            const SizedBox(width: 6),
            Tooltip(
              message: selectedSourceTrace!.statusMessage.isEmpty
                  ? selectedSourceTrace!.method.label
                  : selectedSourceTrace!.statusMessage,
              child: Chip(
                visualDensity: VisualDensity.compact,
                backgroundColor: context.tcPalette.sidebarBackground,
                side: BorderSide(color: context.tcPalette.line),
                label: Text(
                  selectedSourceTrace!.confidence ==
                          BrowserSourceTraceConfidence.unavailable
                      ? 'DOM only'
                      : selectedSourceTrace!.confidence.name,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: tcRightPanelTinyFontSize,
                  ),
                ),
              ),
            ),
          ],
          const SizedBox(width: 6),
          TextButton.icon(
            key: const ValueKey('browser-inspect-toggle'),
            onPressed: onToggleInspect,
            icon: Icon(
              inspecting ? Icons.ads_click : Icons.ads_click_outlined,
              size: 13,
            ),
            label: const Text('Inspect'),
          ),
          IconButton(
            tooltip: 'Reload preview',
            onPressed: busy ? null : onReload,
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints.tightFor(
              width: tcRightPanelControlSize,
              height: tcRightPanelControlSize,
            ),
            icon: Icon(
              Icons.refresh,
              size: tcRightPanelIconSize,
              color: context.tcPalette.muted,
            ),
          ),
          IconButton(
            tooltip: 'Open in external browser',
            onPressed: onOpenExternal,
            visualDensity: VisualDensity.compact,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints.tightFor(
              width: tcRightPanelControlSize,
              height: tcRightPanelControlSize,
            ),
            icon: Icon(
              Icons.open_in_browser,
              size: tcRightPanelIconSize,
              color: context.tcPalette.muted,
            ),
          ),
        ],
      ),
    );
  }
}

class _BrowserInspectorDetailsCard extends StatelessWidget {
  const _BrowserInspectorDetailsCard({required this.elementContext});

  final BrowserElementContext elementContext;

  @override
  Widget build(BuildContext context) {
    final summary = browserInspectorDiagnosticsSummary(elementContext);
    if (summary.trim().isEmpty) {
      return const SizedBox.shrink();
    }
    final lines = summary
        .split('\n')
        .map((line) => line.replaceFirst(RegExp(r'^-\s*'), '').trim())
        .where((line) => line.isNotEmpty)
        .toList();
    return Positioned(
      left: 12,
      right: 12,
      bottom: 12,
      child: IgnorePointer(
        ignoring: true,
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: context.tcPalette.surface.withValues(alpha: 0.94),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: context.tcPalette.selectedBorder),
            boxShadow: const [
              BoxShadow(
                color: Color(0x88000000),
                blurRadius: 16,
                offset: Offset(0, 8),
              ),
            ],
          ),
          child: Padding(
            padding: const EdgeInsets.all(10),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Icon(Icons.account_tree_outlined,
                        size: 14, color: context.tcPalette.text),
                    const SizedBox(width: 6),
                    Text(
                      'Inspector',
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontWeight: tcAppFontWeight,
                        fontSize: tcRightPanelSmallFontSize,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Text(
                      elementContext.flutterContext.hasContext
                          ? 'Flutter semantics'
                          : 'DOM diagnostics',
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: tcRightPanelTinyFontSize,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                for (final line in lines.take(5))
                  Padding(
                    padding: const EdgeInsets.only(top: 3),
                    child: Text(
                      line,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.muted,
                        fontSize: tcRightPanelTinyFontSize,
                        height: 1.2,
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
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
    required this.targetLanguage,
    required this.onTargetLanguageChanged,
    required this.onSend,
    required this.onCancel,
  });

  final BrowserElementContext context;
  final TextEditingController controller;
  final bool sending;
  final String errorText;
  final BrowserInspectTargetLanguage targetLanguage;
  final ValueChanged<BrowserInspectTargetLanguage> onTargetLanguageChanged;
  final Future<void> Function() onSend;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext buildContext) {
    return Positioned.fill(
      child: CustomSingleChildLayout(
        delegate: _BrowserElementPromptLayoutDelegate(
          elementRect: Rect.fromLTWH(
            context.rect.x,
            context.rect.y,
            context.rect.width,
            context.rect.height,
          ),
        ),
        child: Material(
          color: Colors.transparent,
          child: Container(
            width: 320,
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: buildContext.tcPalette.surface,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: buildContext.tcPalette.selectedBorder),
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
                  style: TextStyle(
                    color: buildContext.tcPalette.text,
                    fontWeight: tcAppFontWeight,
                    fontSize: 13,
                  ),
                ),
                const SizedBox(height: 8),
                DropdownButtonFormField<String>(
                  key: const ValueKey('browser-inspect-language-field'),
                  initialValue: targetLanguage.id,
                  isDense: true,
                  decoration: InputDecoration(
                    labelText: 'Target language',
                    labelStyle: TextStyle(color: buildContext.tcPalette.muted),
                    isDense: true,
                    border: const OutlineInputBorder(),
                    contentPadding:
                        const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
                  ),
                  dropdownColor: buildContext.tcPalette.surface,
                  style: TextStyle(
                    color: buildContext.tcPalette.text,
                    fontSize: 12,
                  ),
                  items: [
                    for (final language in browserInspectTargetLanguages)
                      DropdownMenuItem<String>(
                        value: language.id,
                        child: Text(language.label),
                      ),
                  ],
                  onChanged: sending
                      ? null
                      : (value) => onTargetLanguageChanged(
                            browserInspectTargetLanguageById(value ?? ''),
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
                  style: TextStyle(
                      color: buildContext.tcPalette.text, fontSize: 13),
                  decoration: InputDecoration(
                    hintText: 'Describe the change to make…',
                    hintStyle: TextStyle(color: buildContext.tcPalette.muted),
                    isDense: true,
                    border: const OutlineInputBorder(),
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
                    style: const TextStyle(color: tcRed, fontSize: 12),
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
      ),
    );
  }
}

class _BrowserElementPromptLayoutDelegate extends SingleChildLayoutDelegate {
  _BrowserElementPromptLayoutDelegate({required this.elementRect});

  static const double _margin = 12;
  static const double _targetGap = 10;
  static const double _preferredWidth = 320;

  final Rect elementRect;

  @override
  BoxConstraints getConstraintsForChild(BoxConstraints constraints) {
    final maxWidth = math.max(0.0, constraints.maxWidth - (_margin * 2));
    final maxHeight = math.max(0.0, constraints.maxHeight - (_margin * 2));
    return BoxConstraints(
      minWidth: math.min(_preferredWidth, maxWidth),
      maxWidth: math.min(_preferredWidth, maxWidth),
      maxHeight: maxHeight,
    );
  }

  @override
  Offset getPositionForChild(Size size, Size childSize) {
    final maxLeft = math.max(_margin, size.width - childSize.width - _margin);
    final preferredLeft = elementRect.left;
    final left = preferredLeft.clamp(_margin, maxLeft).toDouble();

    final belowTop = elementRect.bottom + _targetGap;
    final aboveTop = elementRect.top - childSize.height - _targetGap;
    final maxTop = math.max(_margin, size.height - childSize.height - _margin);
    final preferredTop = belowTop + childSize.height + _margin <= size.height
        ? belowTop
        : aboveTop >= _margin
            ? aboveTop
            : belowTop;
    final top = preferredTop.clamp(_margin, maxTop).toDouble();

    return Offset(left, top);
  }

  @override
  bool shouldRelayout(_BrowserElementPromptLayoutDelegate oldDelegate) {
    return oldDelegate.elementRect != elementRect;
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
    required this.onOpenExternalUri,
    required this.onSubmitElementPrompt,
  });

  final _BrowserPanelTab tab;
  final ValueChanged<Uri> onOpenExternalUri;
  final Future<void> Function(
    String prompt,
    BrowserElementContext context,
    BrowserSourceTraceContext sourceTrace,
    BrowserInspectTargetLanguage targetLanguage,
  ) onSubmitElementPrompt;

  @override
  State<_BrowserPanelView> createState() => _BrowserPanelViewState();
}

class _BrowserPanelViewState extends State<_BrowserPanelView> {
  late final WebViewController _controller;
  late final TextEditingController _addressController;
  late BrowserNavigationState _navigation;
  bool _inspectEnabled = false;
  bool _bridgeBusy = false;
  String _statusText = '';
  BrowserElementContext? _selectedElement;
  final _elementPromptController = TextEditingController();
  final _previewKey = GlobalKey();
  BrowserSourceTraceContext? _selectedSourceTrace;
  bool _sendingElementPrompt = false;
  String _elementPromptError = '';
  BrowserInspectTargetLanguage _targetLanguage =
      browserInspectTargetLanguageAuto;

  @override
  void initState() {
    super.initState();
    _navigation = BrowserNavigationState.initial(widget.tab.uri);
    _addressController = TextEditingController(text: _navigation.addressText);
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
            _selectedSourceTrace = BrowserSourceTraceContext.unavailable(
              'Source tracing is pending.',
            );
            _statusText = 'Tracing selected element…';
          });
          unawaited(_traceSelectedElement(context));
        },
      )
      ..setNavigationDelegate(
        NavigationDelegate(
          onPageStarted: (url) {
            final uri = Uri.tryParse(url);
            if (uri == null || !mounted) {
              return;
            }
            setState(() {
              _navigation = _navigation.startNavigation(uri);
              _syncAddressController(_navigation.addressText);
            });
          },
          onPageFinished: (url) {
            final uri = Uri.tryParse(url);
            if (mounted && uri != null) {
              setState(() {
                _navigation = _navigation.finishNavigation(uri);
                _syncAddressController(_navigation.addressText);
              });
            }
            if (_inspectEnabled) {
              unawaited(_enableInspection());
            }
          },
          onWebResourceError: (error) {
            setState(() {
              _navigation = _navigation.withLoadError('Preview load failed');
              _statusText = 'Preview load failed';
            });
          },
        ),
      );
    unawaited(_navigateBrowserPreview(widget.tab.uri));
  }

  @override
  void dispose() {
    _addressController.dispose();
    _elementPromptController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant _BrowserPanelView oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.tab.uri != widget.tab.uri) {
      _navigation = BrowserNavigationState.initial(widget.tab.uri);
      _syncAddressController(_navigation.addressText);
      unawaited(_navigateBrowserPreview(widget.tab.uri));
    }
  }

  void _syncAddressController(String value) {
    if (_addressController.text == value) {
      return;
    }
    _addressController.value = TextEditingValue(
      text: value,
      selection: TextSelection.collapsed(offset: value.length),
    );
  }

  void _handleAddressChanged(String value) {
    setState(() {
      _navigation = _navigation.withAddressText(value);
    });
  }

  Future<void> _submitAddress(String value) async {
    final result = normalizeBrowserAddressInput(value);
    if (!result.isValid) {
      setState(() {
        _navigation = _navigation.withAddressError(result.error);
      });
      return;
    }
    await _navigateBrowserPreview(result.uri);
  }

  Future<void> _navigateBrowserPreview(Uri uri) async {
    setState(() {
      _navigation = _navigation.startNavigation(uri);
      _statusText = '';
      _selectedElement = null;
      _selectedSourceTrace = null;
      _syncAddressController(_navigation.addressText);
    });
    try {
      await _loadBrowserPreviewUri(_controller, uri);
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _navigation = _navigation.withLoadError('Preview load failed');
        _statusText = 'Preview load failed';
      });
    }
  }

  Future<void> _reloadBrowserPreview() async {
    await _navigateBrowserPreview(_navigation.currentUri);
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
    if (kIsWeb) {
      if (!mounted) {
        return;
      }
      setState(() {
        _inspectEnabled = true;
        _bridgeBusy = false;
        _statusText = 'Inspect mode on — click the preview';
      });
      return;
    }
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
      _selectedSourceTrace = null;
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
      _selectedSourceTrace = null;
      _elementPromptController.clear();
      _elementPromptError = '';
    });
  }

  Future<void> _traceSelectedElement(BrowserElementContext context) async {
    final trace = await traceBrowserElementSource(context);
    if (!mounted || _selectedElement != context) {
      return;
    }
    setState(() {
      _selectedSourceTrace = trace;
      _statusText = trace.status == 'unavailable'
          ? 'DOM context selected'
          : 'Source context selected';
    });
  }

  void _handleWebInspectTap(TapDownDetails details) {
    if (!kIsWeb || !_inspectEnabled || _bridgeBusy) {
      return;
    }
    final renderObject =
        _previewKey.currentContext?.findRenderObject() as RenderBox?;
    final size = renderObject?.size ?? Size.zero;
    if (size.width <= 0 || size.height <= 0) {
      return;
    }
    final local = details.localPosition;
    final hitSize = math.max(44.0, math.min(size.shortestSide, 96.0));
    final rectLeft = (local.dx - hitSize / 2).clamp(0.0, size.width);
    final rectTop = (local.dy - hitSize / 2).clamp(0.0, size.height);
    final rectWidth = math.min(hitSize, size.width - rectLeft);
    final rectHeight = math.min(hitSize, size.height - rectTop);
    final elementContext = BrowserElementContext(
      url: _navigation.currentUri.toString(),
      selector: 'browser-preview-viewport',
      text: 'Browser preview point at ${local.dx.round()},${local.dy.round()}',
      tagName: 'web-preview',
      id: '',
      classes: const [],
      attributes: const {
        'data-tastecode-inspect': 'overlay',
        'data-framework': 'client-web',
      },
      domSnippet:
          '<web-preview><!-- Browser preview point selected; DOM injection unavailable in this build --></web-preview>',
      rect: BrowserElementRect(
        x: rectLeft.toDouble(),
        y: rectTop.toDouble(),
        width: rectWidth.toDouble(),
        height: rectHeight.toDouble(),
      ),
      viewport: BrowserViewportContext(
        width: size.width,
        height: size.height,
        devicePixelRatio: MediaQuery.devicePixelRatioOf(context),
      ),
      computedStyles: const {'surface': 'browser-preview'},
      selectionPoint: BrowserSelectionPoint(
        available: true,
        viewportX: local.dx,
        viewportY: local.dy,
        pageX: local.dx,
        pageY: local.dy,
        elementX: local.dx - rectLeft,
        elementY: local.dy - rectTop,
        eventType: 'tap',
      ),
      hitTargetPath: const ['Browser preview', 'right sidebar browser'],
      sourceMapConfidence: 'manual-point',
    );
    setState(() {
      _selectedElement = elementContext;
      _selectedSourceTrace = const BrowserSourceTraceContext(
        status: 'available',
        method: BrowserSourceTraceMethod.manualTarget,
        confidence: BrowserSourceTraceConfidence.low,
        statusMessage:
            'Browser preview point selected by overlay; DOM injection is unavailable in web builds.',
      );
      _statusText = 'Browser preview point selected';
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
      final trace = _selectedSourceTrace ??
          BrowserSourceTraceContext.unavailable(
            'Source tracing was unavailable.',
          );
      await widget.onSubmitElementPrompt(
        prompt,
        context,
        trace,
        _targetLanguage,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _sendingElementPrompt = false;
        _selectedElement = null;
        _selectedSourceTrace = null;
        _elementPromptController.clear();
        _targetLanguage = browserInspectTargetLanguageAuto;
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
          addressController: _addressController,
          addressErrorText: _navigation.errorText,
          addressLoading: _navigation.loading,
          inspecting: _inspectEnabled,
          busy: _bridgeBusy,
          statusText: _statusText,
          selectedSourceTrace: _selectedSourceTrace,
          onAddressChanged: _handleAddressChanged,
          onSubmitAddress: (value) => unawaited(_submitAddress(value)),
          onToggleInspect: _toggleInspection,
          onReload: () => unawaited(_reloadBrowserPreview()),
          onOpenExternal: () =>
              widget.onOpenExternalUri(_navigation.currentUri),
        ),
        Expanded(
          child: Stack(
            key: _previewKey,
            children: [
              Positioned.fill(child: WebViewWidget(controller: _controller)),
              if (kIsWeb && _inspectEnabled)
                Positioned.fill(
                  child: GestureDetector(
                    behavior: HitTestBehavior.opaque,
                    onTapDown: _handleWebInspectTap,
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: context.tcPalette.selectedFill,
                        border:
                            Border.all(color: context.tcPalette.selectedBorder),
                      ),
                      child: Align(
                        alignment: Alignment.topCenter,
                        child: Container(
                          margin: const EdgeInsets.only(top: 10),
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 6,
                          ),
                          decoration: BoxDecoration(
                            color: context.tcPalette.surface
                                .withValues(alpha: 0.92),
                            borderRadius: BorderRadius.circular(999),
                            border: Border.all(color: context.tcPalette.line),
                          ),
                          child: Text(
                            'Click a point in the browser preview to inspect',
                            style: TextStyle(
                              color: context.tcPalette.text,
                              fontSize: 11,
                              fontWeight: tcAppFontWeight,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              if (_selectedElement != null)
                _BrowserInspectorDetailsCard(elementContext: _selectedElement!),
              if (_selectedElement != null)
                _BrowserElementPromptCard(
                  context: _selectedElement!,
                  controller: _elementPromptController,
                  sending: _sendingElementPrompt,
                  errorText: _elementPromptError,
                  targetLanguage: _targetLanguage,
                  onTargetLanguageChanged: (language) {
                    setState(() => _targetLanguage = language);
                  },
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
