// Extracted from review_panel.dart to keep review UI maintainable.
part of '../../main.dart';

class _MermaidDiagramCard extends StatelessWidget {
  const _MermaidDiagramCard({required this.source});

  final String source;

  @override
  Widget build(BuildContext context) {
    final diagram = _parseMermaidDiagram(source);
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
              const Icon(Icons.account_tree_outlined, size: 16, color: _blue),
              const SizedBox(width: 8),
              Text(
                diagram.title,
                style: const TextStyle(
                  color: _yellow,
                  fontSize: 12,
                  fontWeight: _appFontWeight,
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _MermaidDiagramView(diagram: diagram),
          const SizedBox(height: 10),
          Theme(
            data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
            child: ExpansionTile(
              tilePadding: EdgeInsets.zero,
              childrenPadding: EdgeInsets.zero,
              iconColor: _muted,
              collapsedIconColor: _muted,
              title: const Text(
                'Source',
                style: TextStyle(color: _muted, fontSize: 12),
              ),
              children: [
                Align(
                  alignment: Alignment.centerLeft,
                  child: SelectableText(
                    source,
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

class _MermaidDiagram {
  const _MermaidDiagram({
    required this.title,
    required this.nodes,
    required this.edges,
    this.sequence = false,
  });

  final String title;
  final List<_MermaidNode> nodes;
  final List<_MermaidEdge> edges;
  final bool sequence;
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
    return line.isNotEmpty && !line.startsWith('subgraph ') && line != 'end';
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
        RegExp(r'^participant\s+(\S+)\s+as\s+(.+)$').firstMatch(line);
    if (participant != null) {
      labels[participant.group(1)!] = _cleanMermaidLabel(participant.group(2)!);
      continue;
    }
    final edge = RegExp(r'^(\S+)\s*[-.]+>>\s*(\S+):\s*(.+)$').firstMatch(line);
    if (edge != null) {
      final from = edge.group(1)!;
      final to = edge.group(2)!;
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

_MermaidDiagram _parseMermaidFlowchart(List<String> lines) {
  final labels = <String, String>{};
  final edges = <_MermaidEdge>[];
  for (final line in lines
      .skip(lines.isNotEmpty && lines.first.startsWith('flowchart') ? 1 : 0)) {
    final edge =
        RegExp(r'^(.+?)\s*--(?:>|\s*\|(.+?)\|\s*)\s*(.+)$').firstMatch(line);
    if (edge == null) {
      _collectMermaidNode(line, labels);
      continue;
    }
    final fromExpr = edge.group(1)!.trim();
    final toExpr = edge.group(3)!.trim();
    final from = _collectMermaidNode(fromExpr, labels);
    final to = _collectMermaidNode(toExpr, labels);
    if (from.isNotEmpty && to.isNotEmpty) {
      edges
          .add(_MermaidEdge(from, to, _cleanMermaidLabel(edge.group(2) ?? '')));
    }
  }
  return _MermaidDiagram(
    title: 'Flowchart diagram',
    nodes: [
      for (final entry in labels.entries) _MermaidNode(entry.key, entry.value),
    ],
    edges: edges,
  );
}

String _collectMermaidNode(String expression, Map<String, String> labels) {
  final text = expression.trim();
  if (text.isEmpty) {
    return '';
  }
  final match = RegExp(r'^(\w+)\s*(?:\[(.+)\])?$').firstMatch(text);
  if (match == null) {
    final id = text.split(RegExp(r'\s+')).first;
    labels.putIfAbsent(id, () => id);
    return id;
  }
  final id = match.group(1)!;
  final label = match.group(2);
  labels.putIfAbsent(id, () => _cleanMermaidLabel(label ?? id));
  return id;
}

String _cleanMermaidLabel(String value) {
  return value
      .trim()
      .replaceAll(RegExp(r'^"|"$'), '')
      .replaceAll('\\n', ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

class _MermaidDiagramView extends StatelessWidget {
  const _MermaidDiagramView({required this.diagram});

  final _MermaidDiagram diagram;

  @override
  Widget build(BuildContext context) {
    if (diagram.nodes.isEmpty) {
      return const Text('Diagram has no parsed nodes.',
          style: TextStyle(color: _muted));
    }
    if (diagram.sequence) {
      return _SequenceDiagramView(diagram: diagram);
    }
    return _FlowchartDiagramView(diagram: diagram);
  }
}

class _FlowchartDiagramView extends StatelessWidget {
  const _FlowchartDiagramView({required this.diagram});

  final _MermaidDiagram diagram;

  @override
  Widget build(BuildContext context) {
    final outgoing = <String, List<_MermaidEdge>>{};
    for (final edge in diagram.edges) {
      outgoing.putIfAbsent(edge.from, () => <_MermaidEdge>[]).add(edge);
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final node in diagram.nodes) _MermaidNodeChip(node: node),
          ],
        ),
        const SizedBox(height: 12),
        for (final edge in diagram.edges)
          _MermaidEdgeRow(
            from: _nodeLabel(diagram, edge.from),
            to: _nodeLabel(diagram, edge.to),
            label: edge.label,
          ),
      ],
    );
  }
}

class _SequenceDiagramView extends StatelessWidget {
  const _SequenceDiagramView({required this.diagram});

  final _MermaidDiagram diagram;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final node in diagram.nodes) _MermaidNodeChip(node: node),
          ],
        ),
        const SizedBox(height: 12),
        for (final edge in diagram.edges)
          _MermaidEdgeRow(
            from: _nodeLabel(diagram, edge.from),
            to: _nodeLabel(diagram, edge.to),
            label: edge.label,
            sequence: true,
          ),
      ],
    );
  }
}

class _MermaidNodeChip extends StatelessWidget {
  const _MermaidNodeChip({required this.node});

  final _MermaidNode node;

  @override
  Widget build(BuildContext context) {
    return Container(
      constraints: const BoxConstraints(maxWidth: 210),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: const Color(0x187dd3fc),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: const Color(0x557dd3fc)),
      ),
      child: Text(
        node.label,
        style: const TextStyle(color: _text, fontSize: 12, height: 1.25),
      ),
    );
  }
}

class _MermaidEdgeRow extends StatelessWidget {
  const _MermaidEdgeRow({
    required this.from,
    required this.to,
    required this.label,
    this.sequence = false,
  });

  final String from;
  final String to;
  final String label;
  final bool sequence;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.only(bottom: 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
              child: Text(from,
                  style: const TextStyle(color: _text, fontSize: 12))),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Icon(
              sequence
                  ? Icons.keyboard_double_arrow_right
                  : Icons.arrow_forward,
              color: _yellow,
              size: 16,
            ),
          ),
          Expanded(
              child:
                  Text(to, style: const TextStyle(color: _text, fontSize: 12))),
          if (label.isNotEmpty) ...[
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                label,
                style: const TextStyle(
                    color: _muted, fontSize: 11.5, height: 1.25),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

String _nodeLabel(_MermaidDiagram diagram, String id) {
  for (final node in diagram.nodes) {
    if (node.id == id) {
      return node.label;
    }
  }
  return id;
}
