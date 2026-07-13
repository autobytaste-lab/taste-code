// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _MermaidDiagramCard extends StatefulWidget {
  const _MermaidDiagramCard({required this.source});

  final String source;

  @override
  State<_MermaidDiagramCard> createState() => _MermaidDiagramCardState();
}

class _MermaidDiagramCardState extends State<_MermaidDiagramCard> {
  var _zoom = _mermaidDefaultZoom;

  void _setZoom(double value) {
    setState(() {
      _zoom = _clampMermaidZoom(value);
    });
  }

  void _openFullscreen(
      _MermaidRenderSource renderSource, _MermaidDiagram diagram) {
    unawaited(
      showDialog<void>(
        context: context,
        builder: (context) => _MermaidDiagramFullscreen(
          renderSource: renderSource,
          diagram: diagram,
          initialZoom: _zoom,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final renderSource = _mermaidRenderSource(widget.source);
    final diagram = _parseMermaidDiagram(renderSource.source);
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 14),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: const Color(0xff11151d),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x553b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.account_tree_outlined,
                  size: 16, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Text(
                'Mermaid diagram',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 12,
                  fontWeight: tcConversationFontWeight,
                ),
              ),
              if (renderSource.normalized) ...[
                const SizedBox(width: 8),
                Container(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
                  decoration: BoxDecoration(
                    color: const Color(0x187dd3fc),
                    borderRadius: BorderRadius.circular(999),
                    border: Border.all(color: const Color(0x337dd3fc)),
                  ),
                  child: Text(
                    'normalized',
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 10,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
              ],
            ],
          ),
          const SizedBox(height: 8),
          _MermaidDiagramToolbar(
            zoom: _zoom,
            keyPrefix: 'mermaid-diagram',
            onZoomOut: () => _setZoom(_zoom - _mermaidZoomStep),
            onZoomIn: () => _setZoom(_zoom + _mermaidZoomStep),
            onResetZoom: () => _setZoom(_mermaidDefaultZoom),
            onFullscreen: () => _openFullscreen(renderSource, diagram),
          ),
          const SizedBox(height: 12),
          ClipRRect(
            borderRadius: BorderRadius.circular(8),
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 160),
              curve: Curves.easeOutCubic,
              constraints: const BoxConstraints(
                minHeight: _mermaidMinHeight,
                maxHeight: _mermaidPreviewMaxHeight,
              ),
              decoration: BoxDecoration(
                color: _mermaidDiagramBackgroundColor,
                border: Border.all(color: const Color(0x553b4352)),
              ),
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: _MermaidDiagramView(
                  diagram: diagram,
                  zoom: _zoom,
                ),
              ),
            ),
          ),
          const SizedBox(height: 10),
          Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: EdgeInsets.zero,
              iconColor: tcMuted,
              collapsedIconColor: tcMuted,
              title: Text(
                'Source',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
              ),
              children: [
                Align(
                  alignment: Alignment.centerLeft,
                  child: SelectableText(
                    widget.source,
                    style: const TextStyle(
                      color: Color(0xfff7f2d4),
                      fontFamily: 'Menlo',
                      fontSize: 11.5,
                      height: 1.35,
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

class _MermaidDiagramToolbar extends StatelessWidget {
  const _MermaidDiagramToolbar({
    required this.zoom,
    required this.keyPrefix,
    required this.onZoomOut,
    required this.onZoomIn,
    required this.onResetZoom,
    required this.onFullscreen,
    this.fullscreen = false,
  });

  final double zoom;
  final String keyPrefix;
  final VoidCallback onZoomOut;
  final VoidCallback onZoomIn;
  final VoidCallback onResetZoom;
  final VoidCallback onFullscreen;
  final bool fullscreen;

  @override
  Widget build(BuildContext context) {
    final canZoomOut = zoom > _mermaidMinZoom + 0.01;
    final canZoomIn = zoom < _mermaidMaxZoom - 0.01;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        _MermaidToolbarButton(
          buttonKey: ValueKey('$keyPrefix-zoom-out'),
          icon: Icons.zoom_out,
          tooltip: 'Zoom out',
          onPressed: canZoomOut ? onZoomOut : null,
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 2),
          child: TextButton(
            key: ValueKey('$keyPrefix-zoom-reset'),
            onPressed: onResetZoom,
            style: TextButton.styleFrom(
              minimumSize: const Size(40, 28),
              padding: const EdgeInsets.symmetric(horizontal: 8),
              foregroundColor: context.tcPalette.muted,
              textStyle: const TextStyle(
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
            child: Text('${(zoom * 100).round()}%'),
          ),
        ),
        _MermaidToolbarButton(
          buttonKey: ValueKey('$keyPrefix-zoom-in'),
          icon: Icons.zoom_in,
          tooltip: 'Zoom in',
          onPressed: canZoomIn ? onZoomIn : null,
        ),
        const SizedBox(width: 4),
        _MermaidToolbarButton(
          buttonKey: ValueKey('$keyPrefix-fullscreen'),
          icon: fullscreen ? Icons.close_fullscreen : Icons.open_in_full,
          tooltip: fullscreen ? 'Exit full screen' : 'Full screen',
          onPressed: onFullscreen,
        ),
      ],
    );
  }
}

class _MermaidToolbarButton extends StatelessWidget {
  const _MermaidToolbarButton({
    required this.buttonKey,
    required this.icon,
    required this.tooltip,
    required this.onPressed,
  });

  final Key buttonKey;
  final IconData icon;
  final String tooltip;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    return Tooltip(
      message: tooltip,
      child: GestureDetector(
        key: buttonKey,
        behavior: HitTestBehavior.opaque,
        onTap: onPressed,
        child: SizedBox(
          width: 30,
          height: 30,
          child: Icon(
            icon,
            size: 18,
            color: enabled ? tcMuted : const Color(0x664b5563),
          ),
        ),
      ),
    );
  }
}

class _MermaidDiagramFullscreen extends StatefulWidget {
  const _MermaidDiagramFullscreen({
    required this.renderSource,
    required this.diagram,
    required this.initialZoom,
  });

  final _MermaidRenderSource renderSource;
  final _MermaidDiagram diagram;
  final double initialZoom;

  @override
  State<_MermaidDiagramFullscreen> createState() =>
      _MermaidDiagramFullscreenState();
}

class _MermaidDiagramFullscreenState extends State<_MermaidDiagramFullscreen> {
  late double _zoom;

  @override
  void initState() {
    super.initState();
    _zoom = _clampMermaidZoom(widget.initialZoom);
  }

  void _setZoom(double value) {
    setState(() {
      _zoom = _clampMermaidZoom(value);
    });
  }

  @override
  Widget build(BuildContext context) {
    return Dialog.fullscreen(
      key: const ValueKey('mermaid-diagram-fullscreen-dialog'),
      backgroundColor: const Color(0xff0b1118),
      child: SafeArea(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Container(
              padding: const EdgeInsets.fromLTRB(16, 10, 12, 10),
              decoration: const BoxDecoration(
                color: Color(0xff11151d),
                border: Border(bottom: BorderSide(color: Color(0x553b4352))),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.account_tree_outlined,
                    size: 17,
                    color: context.tcPalette.text,
                  ),
                  const SizedBox(width: 8),
                  Text(
                    'Mermaid diagram',
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: tcConversationFontWeight,
                    ),
                  ),
                  if (widget.renderSource.normalized) ...[
                    const SizedBox(width: 8),
                    Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 6,
                        vertical: 2,
                      ),
                      decoration: BoxDecoration(
                        color: const Color(0x187dd3fc),
                        borderRadius: BorderRadius.circular(999),
                        border: Border.all(color: const Color(0x337dd3fc)),
                      ),
                      child: Text(
                        'normalized',
                        style: TextStyle(
                          color: context.tcPalette.muted,
                          fontSize: 10,
                          fontWeight: tcAppFontWeight,
                        ),
                      ),
                    ),
                  ],
                  const Spacer(),
                  _MermaidDiagramToolbar(
                    zoom: _zoom,
                    keyPrefix: 'mermaid-fullscreen',
                    fullscreen: true,
                    onZoomOut: () => _setZoom(_zoom - _mermaidZoomStep),
                    onZoomIn: () => _setZoom(_zoom + _mermaidZoomStep),
                    onResetZoom: () => _setZoom(_mermaidDefaultZoom),
                    onFullscreen: () => Navigator.of(context).maybePop(),
                  ),
                ],
              ),
            ),
            Expanded(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: _mermaidDiagramBackgroundColor,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: const Color(0x553b4352)),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(12),
                    child: _MermaidDiagramView(
                      diagram: widget.diagram,
                      zoom: _zoom,
                    ),
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

double _clampMermaidZoom(double value) {
  return value.clamp(_mermaidMinZoom, _mermaidMaxZoom).toDouble();
}

class _MermaidDiagram {
  const _MermaidDiagram({
    required this.title,
    required this.nodes,
    required this.edges,
    this.direction = 'TD',
    this.sequence = false,
  });

  final String title;
  final List<_MermaidNode> nodes;
  final List<_MermaidEdge> edges;
  final String direction;
  final bool sequence;

  bool get horizontal => direction == 'LR' || direction == 'RL';
  bool get reversed => direction == 'RL' || direction == 'BT';
}

class _MermaidNode {
  const _MermaidNode(this.id, this.label);

  final String id;
  final String label;
}

class _MermaidEdge {
  const _MermaidEdge(this.from, this.to, this.label);

  final String from;
  final String to;
  final String label;
}

_MermaidDiagram _parseMermaidDiagram(String source) {
  final lines = source.split('\n').map((line) => line.trim()).where((line) {
    final trimmed = line.trim();
    return trimmed.isNotEmpty &&
        !trimmed.startsWith('%%') &&
        !trimmed.startsWith('subgraph ') &&
        !trimmed.startsWith('classDef ') &&
        !trimmed.startsWith('class ') &&
        !trimmed.startsWith('style ') &&
        !trimmed.startsWith('linkStyle ') &&
        !trimmed.startsWith('click ') &&
        trimmed != 'end';
  }).toList();
  if (lines.isNotEmpty && lines.first.startsWith('sequenceDiagram')) {
    return _parseMermaidSequence(lines.skip(1));
  }
  return _parseMermaidFlowchart(lines);
}

_MermaidDiagram _parseMermaidSequence(Iterable<String> lines) {
  final labels = <String, String>{};
  final edges = <_MermaidEdge>[];
  for (final line in lines) {
    final participant =
        RegExp(r'^(?:participant|actor)\s+(\S+)(?:\s+as\s+(.+))?$')
            .firstMatch(line);
    if (participant != null) {
      final id = _cleanMermaidSequenceParticipantId(participant.group(1)!);
      labels[id] = _cleanMermaidLabel(participant.group(2) ?? id);
      continue;
    }
    final edge = RegExp(r'^(\S+)\s*[-.=]+(?:>>|>|x|\))?[+-]?\s*(\S+):\s*(.+)$')
        .firstMatch(line);
    if (edge != null) {
      final from = _cleanMermaidSequenceParticipantId(edge.group(1)!);
      final to = _cleanMermaidSequenceParticipantId(edge.group(2)!);
      labels.putIfAbsent(from, () => from);
      labels.putIfAbsent(to, () => to);
      edges.add(_MermaidEdge(from, to, _cleanMermaidLabel(edge.group(3)!)));
    }
  }
  return _MermaidDiagram(
    title: 'Sequence diagram',
    sequence: true,
    nodes: [
      for (final entry in labels.entries) _MermaidNode(entry.key, entry.value),
    ],
    edges: edges,
  );
}

String _cleanMermaidSequenceParticipantId(String value) {
  return value.trim().replaceAll(RegExp(r'^[+-]+|[+-]+$'), '');
}

_MermaidDiagram _parseMermaidFlowchart(List<String> lines) {
  final labels = <String, String>{};
  final edges = <_MermaidEdge>[];
  final direction = _mermaidFlowchartDirection(lines);
  final body = lines.skip(
    lines.isNotEmpty &&
            (lines.first.startsWith('flowchart') ||
                lines.first.startsWith('graph'))
        ? 1
        : 0,
  );
  for (final line in body) {
    final edge = RegExp(
      r'^(.+?)\s*(?:--(?:\s*\|(.+?)\|\s*)?>|--\s+(.+?)\s+-->|---|==>|-.->)\s*(.+)$',
    ).firstMatch(line);
    if (edge == null) {
      _collectMermaidNode(line, labels);
      continue;
    }
    final fromExpr = edge.group(1)!.trim();
    final toExpr = edge.group(4)!.trim();
    final from = _collectMermaidNode(fromExpr, labels);
    final to = _collectMermaidNode(toExpr, labels);
    final label = edge.group(2) ?? edge.group(3) ?? '';
    if (from.isNotEmpty && to.isNotEmpty) {
      edges.add(_MermaidEdge(from, to, _cleanMermaidLabel(label)));
    }
  }
  return _MermaidDiagram(
    title: 'Flowchart diagram',
    direction: direction,
    nodes: [
      for (final entry in labels.entries) _MermaidNode(entry.key, entry.value),
    ],
    edges: edges,
  );
}

String _mermaidFlowchartDirection(List<String> lines) {
  if (lines.isEmpty) {
    return 'TD';
  }
  final match =
      RegExp(r'^(?:flowchart|graph)\s+([A-Za-z]{2})\b').firstMatch(lines.first);
  final direction = (match?.group(1) ?? 'TD').toUpperCase();
  return switch (direction) {
    'LR' || 'RL' || 'TD' || 'TB' || 'BT' => direction,
    _ => 'TD',
  };
}

String _collectMermaidNode(String expression, Map<String, String> labels) {
  final text = expression.trim();
  if (text.isEmpty) {
    return '';
  }
  final idMatch = RegExp(r'^([A-Za-z_][\w-]*)').firstMatch(text);
  if (idMatch == null) {
    final id = text.split(RegExp(r'\s+')).first;
    labels.putIfAbsent(id, () => _cleanMermaidLabel(id));
    return id;
  }
  final id = idMatch.group(1)!;
  final rest = text.substring(id.length).trim();
  final label = _mermaidInlineNodeLabel(rest);
  labels.putIfAbsent(id, () => _cleanMermaidLabel(label ?? id));
  return id;
}

String? _mermaidInlineNodeLabel(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty) {
    return null;
  }
  final patterns = [
    RegExp(r'^\[\[(.+)\]\]$'),
    RegExp(r'^\[\((.+)\)\]$'),
    RegExp(r'^\[/(.+)/\]$'),
    RegExp(r'^\[\\(.+)\\\]$'),
    RegExp(r'^\[(.+)\]$'),
    RegExp(r'^\(\((.+)\)\)$'),
    RegExp(r'^\((.+)\)$'),
    RegExp(r'^\{\{(.+)\}\}$'),
    RegExp(r'^\{(.+)\}$'),
  ];
  for (final pattern in patterns) {
    final match = pattern.firstMatch(trimmed);
    if (match != null) {
      return match.group(1);
    }
  }
  return null;
}

String _cleanMermaidLabel(String value) {
  return value
      .trim()
      .replaceAll(RegExp(r'^["`]|["`]$'), '')
      .replaceAll(r'\n', ' ')
      .replaceAll('<br/>', ' ')
      .replaceAll('<br>', ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

class _MermaidDiagramView extends StatelessWidget {
  const _MermaidDiagramView({
    required this.diagram,
    this.zoom = _mermaidDefaultZoom,
  });

  final _MermaidDiagram diagram;
  final double zoom;

  @override
  Widget build(BuildContext context) {
    if (diagram.nodes.isEmpty) {
      return const _MermaidRenderStatus(
        error:
            'Diagram has no parsed nodes. Open Source to inspect the Mermaid text.',
      );
    }
    return _MermaidTwoAxisScrollView(
      child: diagram.sequence
          ? _SequenceDiagramView(
              diagram: diagram,
              zoom: zoom,
            )
          : _FlowchartDiagramView(
              diagram: diagram,
              zoom: zoom,
            ),
    );
  }
}

class _MermaidTwoAxisScrollView extends StatefulWidget {
  const _MermaidTwoAxisScrollView({required this.child});

  final Widget child;

  @override
  State<_MermaidTwoAxisScrollView> createState() =>
      _MermaidTwoAxisScrollViewState();
}

class _MermaidTwoAxisScrollViewState extends State<_MermaidTwoAxisScrollView> {
  final _horizontalController = ScrollController();
  final _verticalController = ScrollController();

  @override
  void dispose() {
    _horizontalController.dispose();
    _verticalController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scrollbar(
      controller: _verticalController,
      thumbVisibility: true,
      notificationPredicate: (notification) =>
          notification.metrics.axis == Axis.vertical,
      child: SingleChildScrollView(
        key: const ValueKey('mermaid-diagram-vertical-scroll'),
        controller: _verticalController,
        child: Scrollbar(
          controller: _horizontalController,
          thumbVisibility: true,
          notificationPredicate: (notification) =>
              notification.metrics.axis == Axis.horizontal,
          child: SingleChildScrollView(
            key: const ValueKey('mermaid-diagram-horizontal-scroll'),
            controller: _horizontalController,
            scrollDirection: Axis.horizontal,
            child: widget.child,
          ),
        ),
      ),
    );
  }
}

class _FlowchartDiagramView extends StatelessWidget {
  const _FlowchartDiagramView({
    required this.diagram,
    required this.zoom,
  });

  final _MermaidDiagram diagram;
  final double zoom;

  @override
  Widget build(BuildContext context) {
    final layout = _layoutMermaidFlowchart(diagram);
    return _ScaledMermaidCanvas(
      canvasKey: const ValueKey('mermaid-flowchart-graph'),
      size: layout.size,
      zoom: zoom,
      child: Stack(
        children: [
          Positioned.fill(
            child: CustomPaint(
              painter: _FlowchartEdgePainter(
                diagram: diagram,
                layout: layout,
              ),
            ),
          ),
          for (final edge in diagram.edges)
            if (edge.label.trim().isNotEmpty)
              if (_mermaidEdgeLabelCenter(layout, edge) case final center?)
                Positioned(
                  left: center.dx - 66,
                  top: center.dy - 13,
                  width: 132,
                  child: _MermaidEdgeLabelBadge(label: edge.label),
                ),
          for (final node in diagram.nodes)
            if (layout.nodeRects[node.id] case final rect?)
              Positioned.fromRect(
                rect: rect,
                child: _MermaidGraphNodeBlock(node: node),
              ),
        ],
      ),
    );
  }
}

class _ScaledMermaidCanvas extends StatelessWidget {
  const _ScaledMermaidCanvas({
    required this.canvasKey,
    required this.size,
    required this.zoom,
    required this.child,
  });

  final Key canvasKey;
  final Size size;
  final double zoom;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final scale = _clampMermaidZoom(zoom);
    return SizedBox(
      key: canvasKey,
      width: size.width * scale,
      height: size.height * scale,
      child: Transform.scale(
        scale: scale,
        alignment: Alignment.topLeft,
        child: SizedBox(
          width: size.width,
          height: size.height,
          child: child,
        ),
      ),
    );
  }
}

class _FlowchartGraphLayout {
  const _FlowchartGraphLayout({
    required this.size,
    required this.nodeRects,
    required this.horizontal,
  });

  final Size size;
  final Map<String, Rect> nodeRects;
  final bool horizontal;
}

const _mermaidNodeWidth = 176.0;
const _mermaidNodeHeight = 58.0;
const _mermaidCanvasMargin = 18.0;
const _mermaidLaneGap = 28.0;
const _mermaidLevelGap = 86.0;

_FlowchartGraphLayout _layoutMermaidFlowchart(_MermaidDiagram diagram) {
  final levels = _mermaidFlowchartLevels(diagram);
  final maxLevel = levels.values.fold<int>(0, math.max);
  final groups = List.generate(maxLevel + 1, (_) => <_MermaidNode>[]);
  for (final node in diagram.nodes) {
    final level = levels[node.id] ?? 0;
    groups[level.clamp(0, maxLevel)].add(node);
  }
  final orderedGroups = diagram.reversed ? groups.reversed.toList() : groups;
  final maxLaneCount = orderedGroups.fold<int>(
    1,
    (value, group) => math.max(value, group.length),
  );
  final levelCount = math.max(1, orderedGroups.length);
  final nodeRects = <String, Rect>{};

  if (diagram.horizontal) {
    final width = math.max(
      _mermaidNodeWidth + (_mermaidCanvasMargin * 2),
      (_mermaidCanvasMargin * 2) +
          (levelCount * _mermaidNodeWidth) +
          ((levelCount - 1) * _mermaidLevelGap),
    );
    final height = math.max(
      _mermaidMinHeight,
      (_mermaidCanvasMargin * 2) +
          (maxLaneCount * _mermaidNodeHeight) +
          ((maxLaneCount - 1) * _mermaidLaneGap),
    );
    for (var level = 0; level < orderedGroups.length; level += 1) {
      final group = orderedGroups[level];
      final groupHeight = (group.length * _mermaidNodeHeight) +
          (math.max(0, group.length - 1) * _mermaidLaneGap);
      final startY = (height - groupHeight) / 2;
      for (var index = 0; index < group.length; index += 1) {
        final x = _mermaidCanvasMargin +
            level * (_mermaidNodeWidth + _mermaidLevelGap);
        final y = startY + index * (_mermaidNodeHeight + _mermaidLaneGap);
        nodeRects[group[index].id] =
            Rect.fromLTWH(x, y, _mermaidNodeWidth, _mermaidNodeHeight);
      }
    }
    return _FlowchartGraphLayout(
      size: Size(width, height),
      nodeRects: nodeRects,
      horizontal: true,
    );
  }

  final width = math.max(
    _mermaidNodeWidth + (_mermaidCanvasMargin * 2),
    (_mermaidCanvasMargin * 2) +
        (maxLaneCount * _mermaidNodeWidth) +
        ((maxLaneCount - 1) * _mermaidLaneGap),
  );
  final height = math.max(
    _mermaidMinHeight,
    (_mermaidCanvasMargin * 2) +
        (levelCount * _mermaidNodeHeight) +
        ((levelCount - 1) * _mermaidLevelGap),
  );
  for (var level = 0; level < orderedGroups.length; level += 1) {
    final group = orderedGroups[level];
    final groupWidth = (group.length * _mermaidNodeWidth) +
        (math.max(0, group.length - 1) * _mermaidLaneGap);
    final startX = (width - groupWidth) / 2;
    for (var index = 0; index < group.length; index += 1) {
      final x = startX + index * (_mermaidNodeWidth + _mermaidLaneGap);
      final y = _mermaidCanvasMargin +
          level * (_mermaidNodeHeight + _mermaidLevelGap);
      nodeRects[group[index].id] =
          Rect.fromLTWH(x, y, _mermaidNodeWidth, _mermaidNodeHeight);
    }
  }
  return _FlowchartGraphLayout(
    size: Size(width, height),
    nodeRects: nodeRects,
    horizontal: false,
  );
}

Map<String, int> _mermaidFlowchartLevels(_MermaidDiagram diagram) {
  final nodeIds = diagram.nodes.map((node) => node.id).toList(growable: false);
  final knownIds = nodeIds.toSet();
  final incoming = {for (final id in nodeIds) id: 0};
  final outgoing = {for (final id in nodeIds) id: <String>[]};
  for (final edge in diagram.edges) {
    if (!knownIds.contains(edge.from) || !knownIds.contains(edge.to)) {
      continue;
    }
    outgoing[edge.from]!.add(edge.to);
    incoming[edge.to] = (incoming[edge.to] ?? 0) + 1;
  }
  final levels = <String, int>{};
  void visit(String id, int level, Set<String> path) {
    if (path.contains(id)) {
      return;
    }
    final current = levels[id];
    if (current != null && current >= level) {
      return;
    }
    levels[id] = level;
    final nextPath = {...path, id};
    for (final to in outgoing[id] ?? const <String>[]) {
      visit(to, level + 1, nextPath);
    }
  }

  final roots =
      nodeIds.where((id) => (incoming[id] ?? 0) == 0).toList(growable: false);
  for (final root
      in roots.isEmpty && nodeIds.isNotEmpty ? [nodeIds.first] : roots) {
    visit(root, 0, const <String>{});
  }
  for (final id in nodeIds) {
    levels.putIfAbsent(id, () => 0);
  }
  return levels;
}

Offset? _mermaidEdgeLabelCenter(
  _FlowchartGraphLayout layout,
  _MermaidEdge edge,
) {
  final from = layout.nodeRects[edge.from];
  final to = layout.nodeRects[edge.to];
  if (from == null || to == null) {
    return null;
  }
  final anchors = _mermaidEdgeAnchors(from, to, layout.horizontal);
  return Offset(
    (anchors.start.dx + anchors.end.dx) / 2,
    (anchors.start.dy + anchors.end.dy) / 2,
  );
}

class _MermaidGraphNodeBlock extends StatelessWidget {
  const _MermaidGraphNodeBlock({required this.node});

  final _MermaidNode node;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: node.label,
      child: Container(
        key: ValueKey('mermaid-flowchart-node-${node.id}'),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: const Color(0xff172033),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: const Color(0xcc7dd3fc)),
          boxShadow: const [
            BoxShadow(
              color: Color(0x33000000),
              blurRadius: 10,
              offset: Offset(0, 4),
            ),
          ],
        ),
        alignment: Alignment.center,
        child: Text(
          node.label,
          maxLines: 3,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.conversationText,
            fontSize: 12,
            height: 1.22,
            fontWeight: tcConversationFontWeight,
          ),
        ),
      ),
    );
  }
}

class _MermaidEdgeLabelBadge extends StatelessWidget {
  const _MermaidEdgeLabelBadge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
        decoration: BoxDecoration(
          color: _mermaidDiagramBackgroundColor,
          borderRadius: BorderRadius.circular(6),
          border:
              Border.all(color: context.tcPalette.line.withValues(alpha: 0.75)),
        ),
        child: Text(
          label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.muted,
            fontSize: 11,
            height: 1.1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _FlowchartEdgePainter extends CustomPainter {
  const _FlowchartEdgePainter({
    required this.diagram,
    required this.layout,
  });

  final _MermaidDiagram diagram;
  final _FlowchartGraphLayout layout;

  @override
  void paint(Canvas canvas, Size size) {
    final linePaint = Paint()
      ..color = const Color(0xff4b5563).withValues(alpha: 0.82)
      ..strokeWidth = 1.6
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round
      ..strokeJoin = StrokeJoin.round;
    for (final edge in diagram.edges) {
      final from = layout.nodeRects[edge.from];
      final to = layout.nodeRects[edge.to];
      if (from == null || to == null) {
        continue;
      }
      final anchors = _mermaidEdgeAnchors(from, to, layout.horizontal);
      final path =
          _mermaidEdgePath(anchors.start, anchors.end, anchors.horizontal);
      canvas.drawPath(path, linePaint);
      _drawMermaidArrowHead(canvas, anchors.start, anchors.end, linePaint);
    }
  }

  @override
  bool shouldRepaint(covariant _FlowchartEdgePainter oldDelegate) {
    return oldDelegate.diagram != diagram || oldDelegate.layout != layout;
  }
}

class _MermaidEdgeAnchors {
  const _MermaidEdgeAnchors({
    required this.start,
    required this.end,
    required this.horizontal,
  });

  final Offset start;
  final Offset end;
  final bool horizontal;
}

_MermaidEdgeAnchors _mermaidEdgeAnchors(
  Rect from,
  Rect to,
  bool preferHorizontal,
) {
  final sameRank = preferHorizontal
      ? (from.center.dx - to.center.dx).abs() < 1
      : (from.center.dy - to.center.dy).abs() < 1;
  final horizontal = preferHorizontal || sameRank;
  if (horizontal) {
    final forward = to.center.dx >= from.center.dx;
    return _MermaidEdgeAnchors(
      start: forward
          ? Offset(from.right, from.center.dy)
          : Offset(from.left, from.center.dy),
      end: forward
          ? Offset(to.left, to.center.dy)
          : Offset(to.right, to.center.dy),
      horizontal: true,
    );
  }
  final forward = to.center.dy >= from.center.dy;
  return _MermaidEdgeAnchors(
    start: forward
        ? Offset(from.center.dx, from.bottom)
        : Offset(from.center.dx, from.top),
    end: forward
        ? Offset(to.center.dx, to.top)
        : Offset(to.center.dx, to.bottom),
    horizontal: false,
  );
}

Path _mermaidEdgePath(Offset start, Offset end, bool horizontal) {
  final path = Path()..moveTo(start.dx, start.dy);
  if (horizontal) {
    final midX = (start.dx + end.dx) / 2;
    path.cubicTo(midX, start.dy, midX, end.dy, end.dx, end.dy);
  } else {
    final midY = (start.dy + end.dy) / 2;
    path.cubicTo(start.dx, midY, end.dx, midY, end.dx, end.dy);
  }
  return path;
}

void _drawMermaidArrowHead(
  Canvas canvas,
  Offset start,
  Offset end,
  Paint paint,
) {
  final angle = math.atan2(end.dy - start.dy, end.dx - start.dx);
  const arrowSize = 7.0;
  final path = Path()
    ..moveTo(end.dx, end.dy)
    ..lineTo(
      end.dx - arrowSize * math.cos(angle - math.pi / 6),
      end.dy - arrowSize * math.sin(angle - math.pi / 6),
    )
    ..moveTo(end.dx, end.dy)
    ..lineTo(
      end.dx - arrowSize * math.cos(angle + math.pi / 6),
      end.dy - arrowSize * math.sin(angle + math.pi / 6),
    );
  canvas.drawPath(path, paint);
}

class _SequenceDiagramView extends StatelessWidget {
  const _SequenceDiagramView({
    required this.diagram,
    required this.zoom,
  });

  final _MermaidDiagram diagram;
  final double zoom;

  @override
  Widget build(BuildContext context) {
    final layout = _layoutMermaidSequence(diagram);
    return _ScaledMermaidCanvas(
      canvasKey: const ValueKey('mermaid-sequence-diagram'),
      size: layout.size,
      zoom: zoom,
      child: Stack(
        children: [
          Positioned.fill(
            child: CustomPaint(
              painter: _SequenceDiagramPainter(
                diagram: diagram,
                layout: layout,
              ),
            ),
          ),
          for (final node in diagram.nodes)
            if (layout.participantRects[node.id] case final rect?)
              Positioned.fromRect(
                rect: rect,
                child: _MermaidSequenceParticipantBlock(node: node),
              ),
          for (var index = 0; index < diagram.edges.length; index += 1)
            if (_mermaidSequenceMessageRect(
              layout,
              diagram.edges[index],
              index,
            )
                case final rect?)
              Positioned.fromRect(
                rect: rect,
                child: _MermaidSequenceMessageBadge(
                  label: diagram.edges[index].label,
                ),
              ),
        ],
      ),
    );
  }
}

class _SequenceDiagramLayout {
  const _SequenceDiagramLayout({
    required this.size,
    required this.participantRects,
    required this.lifelineX,
  });

  final Size size;
  final Map<String, Rect> participantRects;
  final Map<String, double> lifelineX;
}

const _sequenceParticipantWidth = 154.0;
const _sequenceParticipantHeight = 48.0;
const _sequenceParticipantGap = 64.0;
const _sequenceCanvasMargin = 18.0;
const _sequenceHeaderTop = 10.0;
const _sequenceLifelineTop = 64.0;
const _sequenceMessageStartY = 96.0;
const _sequenceMessageRowGap = 58.0;
const _sequenceMessageBadgeWidth = 184.0;
const _sequenceMessageBadgeHeight = 28.0;

_SequenceDiagramLayout _layoutMermaidSequence(_MermaidDiagram diagram) {
  final participantCount = math.max(1, diagram.nodes.length);
  final width = math.max(
    _sequenceParticipantWidth + (_sequenceCanvasMargin * 2),
    (_sequenceCanvasMargin * 2) +
        (participantCount * _sequenceParticipantWidth) +
        ((participantCount - 1) * _sequenceParticipantGap),
  );
  final messageRows = math.max(1, diagram.edges.length);
  final height = math.max(
    _mermaidMinHeight,
    _sequenceMessageStartY +
        (messageRows * _sequenceMessageRowGap) +
        _sequenceCanvasMargin,
  );
  final participantRects = <String, Rect>{};
  final lifelineX = <String, double>{};
  for (var index = 0; index < diagram.nodes.length; index += 1) {
    final node = diagram.nodes[index];
    final left = _sequenceCanvasMargin +
        index * (_sequenceParticipantWidth + _sequenceParticipantGap);
    final rect = Rect.fromLTWH(
      left,
      _sequenceHeaderTop,
      _sequenceParticipantWidth,
      _sequenceParticipantHeight,
    );
    participantRects[node.id] = rect;
    lifelineX[node.id] = rect.center.dx;
  }
  return _SequenceDiagramLayout(
    size: Size(width, height),
    participantRects: participantRects,
    lifelineX: lifelineX,
  );
}

Rect? _mermaidSequenceMessageRect(
  _SequenceDiagramLayout layout,
  _MermaidEdge edge,
  int index,
) {
  final fromX = layout.lifelineX[edge.from];
  final toX = layout.lifelineX[edge.to];
  if (fromX == null || toX == null) {
    return null;
  }
  final y = _sequenceMessageStartY + index * _sequenceMessageRowGap;
  final centerX = fromX == toX ? fromX + 54 : (fromX + toX) / 2;
  final left = (centerX - (_sequenceMessageBadgeWidth / 2)).clamp(
    _sequenceCanvasMargin,
    layout.size.width - _sequenceCanvasMargin - _sequenceMessageBadgeWidth,
  );
  return Rect.fromLTWH(
    left.toDouble(),
    y - 24,
    _sequenceMessageBadgeWidth,
    _sequenceMessageBadgeHeight,
  );
}

class _MermaidSequenceParticipantBlock extends StatelessWidget {
  const _MermaidSequenceParticipantBlock({required this.node});

  final _MermaidNode node;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: node.label,
      child: Container(
        key: ValueKey('mermaid-sequence-participant-${node.id}'),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: const Color(0xff172033),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: const Color(0xcc7dd3fc)),
        ),
        alignment: Alignment.center,
        child: Text(
          node.label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.conversationText,
            fontSize: 12,
            height: 1.18,
            fontWeight: tcConversationFontWeight,
          ),
        ),
      ),
    );
  }
}

class _MermaidSequenceMessageBadge extends StatelessWidget {
  const _MermaidSequenceMessageBadge({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 4),
        decoration: BoxDecoration(
          color: _mermaidDiagramBackgroundColor,
          borderRadius: BorderRadius.circular(7),
          border: Border.all(color: const Color(0x553b4352)),
        ),
        child: Text(
          label,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
          textAlign: TextAlign.center,
          style: TextStyle(
            color: context.tcPalette.conversationText,
            fontSize: 11,
            height: 1.1,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ),
    );
  }
}

class _SequenceDiagramPainter extends CustomPainter {
  const _SequenceDiagramPainter({
    required this.diagram,
    required this.layout,
  });

  final _MermaidDiagram diagram;
  final _SequenceDiagramLayout layout;

  @override
  void paint(Canvas canvas, Size size) {
    final lifelinePaint = Paint()
      ..color = const Color(0x667dd3fc)
      ..strokeWidth = 1
      ..style = PaintingStyle.stroke;
    for (final x in layout.lifelineX.values) {
      _drawDashedVerticalLine(
        canvas,
        x,
        _sequenceLifelineTop,
        size.height - _sequenceCanvasMargin,
        lifelinePaint,
      );
    }

    final messagePaint = Paint()
      ..color = const Color(0xff4b5563).withValues(alpha: 0.86)
      ..strokeWidth = 1.6
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round;
    for (var index = 0; index < diagram.edges.length; index += 1) {
      final edge = diagram.edges[index];
      final fromX = layout.lifelineX[edge.from];
      final toX = layout.lifelineX[edge.to];
      if (fromX == null || toX == null) {
        continue;
      }
      final y = _sequenceMessageStartY + index * _sequenceMessageRowGap;
      if (fromX == toX) {
        final loopRight =
            math.min(fromX + 56, size.width - _sequenceCanvasMargin);
        final path = Path()
          ..moveTo(fromX, y)
          ..lineTo(loopRight, y)
          ..lineTo(loopRight, y + 24)
          ..lineTo(fromX, y + 24);
        canvas.drawPath(path, messagePaint);
        _drawMermaidArrowHead(
          canvas,
          Offset(loopRight, y + 24),
          Offset(fromX, y + 24),
          messagePaint,
        );
      } else {
        final start = Offset(fromX, y);
        final end = Offset(toX, y);
        canvas.drawLine(start, end, messagePaint);
        _drawMermaidArrowHead(canvas, start, end, messagePaint);
      }
    }
  }

  @override
  bool shouldRepaint(covariant _SequenceDiagramPainter oldDelegate) {
    return oldDelegate.diagram != diagram || oldDelegate.layout != layout;
  }
}

void _drawDashedVerticalLine(
  Canvas canvas,
  double x,
  double startY,
  double endY,
  Paint paint,
) {
  const dashHeight = 7.0;
  const dashGap = 6.0;
  var y = startY;
  while (y < endY) {
    final nextY = math.min(y + dashHeight, endY);
    canvas.drawLine(Offset(x, y), Offset(x, nextY), paint);
    y += dashHeight + dashGap;
  }
}

class _MermaidRenderStatus extends StatelessWidget {
  const _MermaidRenderStatus({required this.error});

  final String error;

  @override
  Widget build(BuildContext context) {
    final hasError = error.trim().isNotEmpty;
    return Padding(
      padding: const EdgeInsets.all(12),
      child: Align(
        alignment: Alignment.topLeft,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (hasError)
              const Icon(Icons.error_outline, size: 16, color: tcRed)
            else
              const SizedBox(
                width: 16,
                height: 16,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                hasError ? error : 'Rendering diagram…',
                style: TextStyle(
                  color: hasError ? tcRed : tcMuted,
                  fontSize: 12,
                  height: 1.35,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MermaidRenderSource {
  const _MermaidRenderSource({
    required this.source,
    required this.normalized,
  });

  final String source;
  final bool normalized;
}

_MermaidRenderSource _mermaidRenderSource(String source) {
  if (!_mermaidSourceLooksLikeFlowchart(source)) {
    return _MermaidRenderSource(source: source, normalized: false);
  }

  var changed = false;
  var generatedGroupIndex = 0;
  final lines = source.split('\n');
  final normalized = <String>[];
  for (final line in lines) {
    final leading = RegExp(r'^\s*').firstMatch(line)?.group(0) ?? '';
    final trimmed = line.trim();
    if (trimmed.isEmpty) {
      normalized.add(line);
      continue;
    }

    if (trimmed.startsWith('alt ')) {
      final rest = trimmed.substring(4).trim();
      if (_mermaidLooksLikeFlowchartEdge(rest)) {
        normalized.add('$leading$rest');
      } else {
        generatedGroupIndex += 1;
        final id = _mermaidGeneratedId('Alt', rest, generatedGroupIndex);
        normalized.add(
          '$leading subgraph $id["${_escapeMermaidQuotedLabel(rest)}"]',
        );
      }
      changed = true;
      continue;
    }

    final shorthandSubgraph =
        RegExp(r'^sub\s+([A-Za-z_][\w-]*)\s*$').firstMatch(trimmed);
    if (shorthandSubgraph != null) {
      final id = shorthandSubgraph.group(1)!;
      normalized
          .add('$leading subgraph $id["${_escapeMermaidQuotedLabel(id)}"]');
      changed = true;
      continue;
    }

    final generatedSubgraph =
        RegExp(r'^(Subgraph[A-Za-z0-9_-]*)\s*\[(.+)\]\s*$').firstMatch(trimmed);
    if (generatedSubgraph != null) {
      final id = generatedSubgraph.group(1)!;
      final label = generatedSubgraph.group(2)!;
      normalized.add('$leading subgraph $id[$label]');
      changed = true;
      continue;
    }

    normalized.add(line);
  }

  return _MermaidRenderSource(
    source: changed ? normalized.join('\n') : source,
    normalized: changed,
  );
}

bool _mermaidSourceLooksLikeFlowchart(String source) {
  for (final line in source.split('\n')) {
    final trimmed = line.trim();
    if (trimmed.isEmpty || trimmed.startsWith('%%')) {
      continue;
    }
    return trimmed.startsWith('flowchart') || trimmed.startsWith('graph');
  }
  return false;
}

bool _mermaidLooksLikeFlowchartEdge(String value) {
  return value.contains('-->') ||
      value.contains('---') ||
      value.contains('-.') ||
      value.contains('==>');
}

String _mermaidGeneratedId(String prefix, String label, int index) {
  final safe = label
      .replaceAll(RegExp(r'[^A-Za-z0-9_]+'), '_')
      .replaceAll(RegExp(r'^_+|_+$'), '');
  final suffix = safe.isEmpty ? index.toString() : safe;
  return '$prefix${index}_$suffix';
}

String _escapeMermaidQuotedLabel(String value) {
  return value.replaceAll('\\', r'\\').replaceAll('"', r'\"');
}
