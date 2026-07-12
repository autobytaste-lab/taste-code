part of '../../tastecode_ui.dart';

class _WorkspaceFilesPanel extends StatefulWidget {
  const _WorkspaceFilesPanel({
    required this.root,
    required this.workspacePath,
    required this.onRefresh,
    required this.onOpenFile,
  });

  final FileEntry? root;
  final String workspacePath;
  final Future<FileEntry> Function() onRefresh;
  final Future<void> Function(String path, String app) onOpenFile;

  @override
  State<_WorkspaceFilesPanel> createState() => _WorkspaceFilesPanelState();
}

class _WorkspaceFilesPanelState extends State<_WorkspaceFilesPanel> {
  FileEntry? _root;
  bool _loading = false;
  String _error = '';
  final Set<String> _expanded = <String>{''};

  @override
  void initState() {
    super.initState();
    _root = widget.root;
    if (_root == null) {
      unawaited(_refresh());
    }
  }

  @override
  void didUpdateWidget(_WorkspaceFilesPanel oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (widget.workspacePath != oldWidget.workspacePath) {
      _root = widget.root;
      _expanded
        ..clear()
        ..add('');
      if (_root == null) {
        unawaited(_refresh());
      }
    } else if (widget.root != null && _root == null) {
      _root = widget.root;
    }
  }

  Future<void> _refresh() async {
    if (_loading) {
      return;
    }
    setState(() {
      _loading = true;
      _error = '';
    });
    try {
      final root = await widget.onRefresh();
      if (!mounted) {
        return;
      }
      setState(() {
        _root = root;
        _loading = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = error.toString();
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final root = _root;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 6),
          child: Row(
            children: [
              Icon(Icons.folder_open_outlined, size: 15, color: palette.muted),
              const SizedBox(width: 6),
              Expanded(
                child: Text(
                  widget.workspacePath.isEmpty
                      ? 'Workspace'
                      : widget.workspacePath,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: tcRightPanelSmallFontSize,
                  ),
                ),
              ),
              _RightPanelIconButton(
                tooltip: 'Refresh files',
                onPressed: _loading ? null : _refresh,
                icon: Icons.refresh,
              ),
            ],
          ),
        ),
        if (_loading) const LinearProgressIndicator(minHeight: 1),
        if (_error.trim().isNotEmpty)
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 6, 12, 0),
            child: Text(
              _error,
              style: const TextStyle(
                color: tcRed,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ),
        Expanded(
          child: root == null
              ? Center(
                  child: Text(
                    _loading
                        ? 'Loading workspace files…'
                        : 'No workspace files loaded.',
                    style: TextStyle(color: palette.muted),
                    textAlign: TextAlign.center,
                  ),
                )
              : ListView(
                  padding: const EdgeInsets.fromLTRB(6, 4, 6, 12),
                  children: [
                    _WorkspaceFileNode(
                      entry: root,
                      depth: 0,
                      expanded: _expanded,
                      onToggle: _toggleExpanded,
                      onOpenFile: widget.onOpenFile,
                    ),
                  ],
                ),
        ),
      ],
    );
  }

  void _toggleExpanded(FileEntry entry) {
    setState(() {
      if (_expanded.contains(entry.path)) {
        _expanded.remove(entry.path);
      } else {
        _expanded.add(entry.path);
      }
    });
  }
}

class _WorkspaceFileNode extends StatelessWidget {
  const _WorkspaceFileNode({
    required this.entry,
    required this.depth,
    required this.expanded,
    required this.onToggle,
    required this.onOpenFile,
  });

  final FileEntry entry;
  final int depth;
  final Set<String> expanded;
  final ValueChanged<FileEntry> onToggle;
  final Future<void> Function(String path, String app) onOpenFile;

  @override
  Widget build(BuildContext context) {
    final palette = context.tcPalette;
    final isExpanded = expanded.contains(entry.path);
    final children = entry.children;
    final isRoot = depth == 0;
    final row = InkWell(
      borderRadius: BorderRadius.circular(7),
      onTap: entry.isDir
          ? () => onToggle(entry)
          : () => onOpenFile(_workspaceEntryOpenPath(entry), 'default'),
      child: Padding(
        padding: EdgeInsets.only(left: math.min(depth * 12.0, 72.0)),
        child: SizedBox(
          height: 30,
          child: Row(
            children: [
              SizedBox(
                width: 18,
                child: entry.isDir
                    ? Icon(
                        isExpanded
                            ? Icons.expand_more_rounded
                            : Icons.chevron_right_rounded,
                        size: 17,
                        color: palette.muted,
                      )
                    : const SizedBox.shrink(),
              ),
              (entry.isDir
                      ? FileIconData(
                          icon: isExpanded
                              ? Icons.folder_open_outlined
                              : Icons.folder_outlined,
                          color: palette.text,
                        )
                      : getFileIcon(entry.name))
                  .toIconWithLanguage(
                overrideColor: entry.isDir ? palette.text : null,
                size: 16,
                language: entry.isDir ? null : getLanguageForExtension(entry.name),
                languageColor: entry.isDir ? palette.muted : null,
                fontSize: 9,
              ),
              const SizedBox(width: 7),
              Expanded(
                child: Text(
                  isRoot && entry.name.isEmpty ? 'workspace' : entry.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.text,
                    fontSize: tcRightPanelBaseFontSize,
                    fontWeight: entry.isDir ? tcAppFontWeight : FontWeight.w500,
                  ),
                ),
              ),
              if (!entry.isDir && entry.size > 0)
                Text(
                  _formatWorkspaceFileSize(entry.size),
                  style: TextStyle(
                    color: palette.muted,
                    fontSize: 10,
                  ),
                ),
              const SizedBox(width: 4),
              _WorkspaceFileActions(entry: entry, onOpenFile: onOpenFile),
            ],
          ),
        ),
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        row,
        if (entry.isDir && isExpanded)
          for (final child in children)
            _WorkspaceFileNode(
              entry: child,
              depth: depth + 1,
              expanded: expanded,
              onToggle: onToggle,
              onOpenFile: onOpenFile,
            ),
        if (entry.isDir && isExpanded && children.isEmpty)
          Padding(
            padding:
                EdgeInsets.only(left: math.min((depth + 1) * 12.0, 84.0) + 25),
            child: Text(
              'No files loaded',
              style: TextStyle(
                color: palette.muted,
                fontSize: tcRightPanelSmallFontSize,
              ),
            ),
          ),
      ],
    );
  }
}

class _WorkspaceFileActions extends StatelessWidget {
  const _WorkspaceFileActions({required this.entry, required this.onOpenFile});

  final FileEntry entry;
  final Future<void> Function(String path, String app) onOpenFile;

  @override
  Widget build(BuildContext context) {
    return PopupMenuButton<String>(
      tooltip: 'Open file options',
      color: context.tcPalette.surface,
      padding: EdgeInsets.zero,
      icon: Icon(Icons.more_horiz, size: 16, color: context.tcPalette.muted),
      onSelected: (app) => onOpenFile(_workspaceEntryOpenPath(entry), app),
      itemBuilder: (context) => [
        const PopupMenuItem(
            value: 'default', child: Text('Open with default app')),
        const PopupMenuItem(value: 'vscode', child: Text('Open in VS Code')),
        PopupMenuItem(
          value: 'finder',
          child: Text(entry.isDir ? 'Open folder' : 'Reveal in file manager'),
        ),
        const PopupMenuItem(
            value: 'terminal', child: Text('Open terminal here')),
      ],
    );
  }
}

String _workspaceEntryOpenPath(FileEntry entry) {
  final path = entry.path.trim();
  return path.isEmpty ? '.' : path;
}

IconData _workspaceFileIcon(String name) {
  final lower = name.toLowerCase();
  if (lower.endsWith('.md') || lower.endsWith('.txt')) {
    return Icons.description_outlined;
  }
  if (lower.endsWith('.png') ||
      lower.endsWith('.jpg') ||
      lower.endsWith('.jpeg') ||
      lower.endsWith('.gif') ||
      lower.endsWith('.webp')) {
    return Icons.image_outlined;
  }
  if (lower.endsWith('.json') ||
      lower.endsWith('.yaml') ||
      lower.endsWith('.yml')) {
    return Icons.data_object;
  }
  if (lower.endsWith('.dart') ||
      lower.endsWith('.go') ||
      lower.endsWith('.js') ||
      lower.endsWith('.ts') ||
      lower.endsWith('.py')) {
    return Icons.code;
  }
  return Icons.insert_drive_file_outlined;
}

String _formatWorkspaceFileSize(int bytes) {
  if (bytes < 1024) {
    return '${bytes}B';
  }
  final kb = bytes / 1024;
  if (kb < 1024) {
    return '${kb.toStringAsFixed(kb >= 10 ? 0 : 1)}KB';
  }
  final mb = kb / 1024;
  return '${mb.toStringAsFixed(mb >= 10 ? 0 : 1)}MB';
}
