part of '../../main.dart';

class _SidebarResizeHandle extends StatefulWidget {
  const _SidebarResizeHandle({
    required this.onDragDelta,
    required this.onReset,
    this.showInactiveLine = true,
  });

  final ValueChanged<double> onDragDelta;
  final VoidCallback onReset;
  final bool showInactiveLine;

  @override
  State<_SidebarResizeHandle> createState() => _SidebarResizeHandleState();
}

class _SidebarResizeHandleState extends State<_SidebarResizeHandle> {
  bool _hovered = false;
  bool _dragging = false;

  @override
  Widget build(BuildContext context) {
    final active = _hovered || _dragging;
    return MouseRegion(
      cursor: SystemMouseCursors.resizeColumn,
      onEnter: (_) {
        setState(() {
          _hovered = true;
        });
      },
      onExit: (_) {
        setState(() {
          _hovered = false;
        });
      },
      child: GestureDetector(
        behavior: HitTestBehavior.translucent,
        onHorizontalDragStart: (_) {
          setState(() {
            _dragging = true;
          });
        },
        onHorizontalDragUpdate: (details) {
          widget.onDragDelta(details.delta.dx);
        },
        onHorizontalDragEnd: (_) {
          setState(() {
            _dragging = false;
          });
        },
        onHorizontalDragCancel: () {
          setState(() {
            _dragging = false;
          });
        },
        onDoubleTap: widget.onReset,
        child: SizedBox(
          width: 8,
          child: Center(
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 100),
              width: active ? 3 : 1,
              height: double.infinity,
              margin: const EdgeInsets.symmetric(vertical: 8),
              decoration: BoxDecoration(
                color: active
                    ? _yellow
                    : widget.showInactiveLine
                        ? _line
                        : Colors.transparent,
                borderRadius: BorderRadius.circular(999),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _SidebarAction extends StatelessWidget {
  const _SidebarAction({
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(6),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
        child: Row(
          children: [
            Icon(icon, size: 16, color: _muted),
            const SizedBox(width: 10),
            Text(
              label,
              style: const TextStyle(
                color: _text,
                fontSize: 13,
                fontWeight: _appFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _SidebarSearchField extends StatelessWidget {
  const _SidebarSearchField({
    required this.controller,
    required this.focusNode,
    required this.onChanged,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      focusNode: focusNode,
      minLines: 1,
      maxLines: 1,
      style: const TextStyle(color: _text, fontSize: 13),
      decoration: InputDecoration(
        isDense: true,
        hintText: 'Search project chats',
        hintStyle: const TextStyle(color: _muted, fontSize: 12),
        prefixIcon: const Icon(Icons.search, color: _muted, size: 17),
        prefixIconConstraints: const BoxConstraints(minWidth: 34),
        filled: true,
        fillColor: const Color(0xff11151f),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(10),
          borderSide: const BorderSide(color: _yellow),
        ),
      ),
      onChanged: onChanged,
    );
  }
}

class _SidebarSectionHeader extends StatelessWidget {
  const _SidebarSectionHeader({
    required this.title,
    this.onRefresh,
    this.onAdd,
  });

  final String title;
  final Future<void> Function()? onRefresh;
  final VoidCallback? onAdd;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(4, 4, 0, 6),
      child: Row(
        children: [
          Expanded(
            child: Text(
              title,
              style: const TextStyle(
                color: _muted,
                fontSize: 12,
                fontWeight: _appFontWeight,
              ),
            ),
          ),
          if (onRefresh != null) ...[
            IconButton(
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              padding: EdgeInsets.zero,
              tooltip: 'Refresh project',
              onPressed: onRefresh,
              icon: const Icon(Icons.filter_list, size: 16, color: _muted),
            ),
          ],
          if (onAdd != null) ...[
            IconButton(
              visualDensity: VisualDensity.compact,
              constraints: const BoxConstraints.tightFor(width: 28, height: 28),
              padding: EdgeInsets.zero,
              tooltip: 'Add',
              onPressed: onAdd,
              icon: const Icon(Icons.create_new_folder_outlined,
                  size: 16, color: _muted),
            ),
          ],
        ],
      ),
    );
  }
}

class _HoverReveal extends StatelessWidget {
  const _HoverReveal({
    required this.visible,
    required this.child,
  });

  final bool visible;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      ignoring: !visible,
      child: AnimatedOpacity(
        opacity: visible ? 1 : 0,
        duration: const Duration(milliseconds: 120),
        curve: Curves.easeOut,
        child: child,
      ),
    );
  }
}

class _ProjectRow extends StatefulWidget {
  const _ProjectRow({
    required this.project,
    required this.historyExpanded,
    required this.onTap,
    required this.onRevealInFinder,
    required this.onCloseProject,
  });

  final SidebarProject project;
  final bool historyExpanded;
  final VoidCallback onTap;
  final VoidCallback onRevealInFinder;
  final VoidCallback onCloseProject;

  @override
  State<_ProjectRow> createState() => _ProjectRowState();
}

class _ProjectRowState extends State<_ProjectRow> {
  bool _hovered = false;

  void _setHovered(bool value) {
    if (_hovered == value) {
      return;
    }
    setState(() {
      _hovered = value;
    });
  }

  @override
  Widget build(BuildContext context) {
    final project = widget.project;
    final active = project.active;
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) => _setHovered(false),
      child: Tooltip(
        message: active
            ? 'Click to ${widget.historyExpanded ? 'hide' : 'show'} chat history'
            : 'Click to open project and show chat history',
        child: InkWell(
          borderRadius: BorderRadius.circular(6),
          onTap: widget.onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 6),
            child: Row(
              children: [
                Icon(
                  active ? Icons.folder_open_outlined : Icons.folder_outlined,
                  size: 16,
                  color: _muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    project.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 13,
                      fontWeight: _appFontWeight,
                    ),
                  ),
                ),
                if (active) ...[
                  const SizedBox(width: 6),
                  Icon(
                    widget.historyExpanded
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    color: _muted,
                    size: 18,
                  ),
                ],
                if (project.path.trim().isNotEmpty) ...[
                  const SizedBox(width: 2),
                  _HoverReveal(
                    visible: _hovered,
                    child: Tooltip(
                      message: !kIsWeb && io.Platform.isMacOS
                          ? 'Open in Finder'
                          : 'Open folder',
                      child: IconButton(
                        visualDensity: VisualDensity.compact,
                        constraints: const BoxConstraints.tightFor(
                            width: 26, height: 26),
                        padding: EdgeInsets.zero,
                        onPressed: widget.onRevealInFinder,
                        icon: Icon(
                          !kIsWeb && io.Platform.isMacOS
                              ? Icons.folder_open_outlined
                              : Icons.open_in_new,
                          size: 15,
                          color: _muted,
                        ),
                      ),
                    ),
                  ),
                  _HoverReveal(
                    visible: _hovered,
                    child: Tooltip(
                      message: 'Close project',
                      child: IconButton(
                        visualDensity: VisualDensity.compact,
                        constraints: const BoxConstraints.tightFor(
                            width: 26, height: 26),
                        padding: EdgeInsets.zero,
                        onPressed: widget.onCloseProject,
                        icon: const Icon(Icons.close, size: 15, color: _muted),
                      ),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _ProjectHistoryTree extends StatefulWidget {
  const _ProjectHistoryTree({
    required this.history,
    required this.filteredHistory,
    required this.loading,
    required this.onOpenHistory,
    required this.onArchiveHistory,
    required this.onArchiveAllHistory,
  });

  final List<ProjectChatHistoryItem> history;
  final List<ProjectChatHistoryItem> filteredHistory;
  final bool loading;
  final ValueChanged<ProjectChatHistoryItem> onOpenHistory;
  final ValueChanged<ProjectChatHistoryItem> onArchiveHistory;
  final VoidCallback onArchiveAllHistory;

  @override
  State<_ProjectHistoryTree> createState() => _ProjectHistoryTreeState();
}

class _ProjectHistoryTreeState extends State<_ProjectHistoryTree> {
  static const int _collapsedHistoryLimit = 5;

  bool _hovered = false;
  bool _showAllHistory = false;

  void _setHovered(bool value) {
    if (_hovered == value) {
      return;
    }
    setState(() {
      _hovered = value;
    });
  }

  void _toggleShowAllHistory() {
    setState(() {
      _showAllHistory = !_showAllHistory;
    });
  }

  @override
  Widget build(BuildContext context) {
    final history = widget.history;
    final filteredHistory = widget.filteredHistory;
    final loading = widget.loading;
    final canToggleHistory = filteredHistory.length > _collapsedHistoryLimit;
    final visibleHistory = canToggleHistory && !_showAllHistory
        ? filteredHistory.take(_collapsedHistoryLimit).toList()
        : filteredHistory;
    final hiddenHistoryCount = filteredHistory.length - visibleHistory.length;
    return MouseRegion(
      onEnter: (_) => _setHovered(true),
      onExit: (_) => _setHovered(false),
      child: Padding(
        padding: const EdgeInsets.only(left: 22, bottom: 8),
        child: DecoratedBox(
          decoration: const BoxDecoration(
            border: Border(left: BorderSide(color: _line)),
          ),
          child: Padding(
            padding: const EdgeInsets.only(left: 10, top: 2),
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(0, 0, 2, 2),
                  child: Row(
                    children: [
                      const Expanded(
                        child: Text(
                          'Chat history',
                          style: TextStyle(color: _muted, fontSize: 12),
                        ),
                      ),
                      if (history.isNotEmpty)
                        Tooltip(
                          message: 'Archive project chat history',
                          child: _HoverReveal(
                            visible: _hovered,
                            child: IconButton(
                              visualDensity: VisualDensity.compact,
                              constraints: const BoxConstraints.tightFor(
                                  width: 28, height: 28),
                              padding: EdgeInsets.zero,
                              onPressed: widget.onArchiveAllHistory,
                              icon: const Icon(Icons.archive_outlined,
                                  size: 16, color: _muted),
                            ),
                          ),
                        ),
                    ],
                  ),
                ),
                if (loading && history.isEmpty)
                  const Align(
                    alignment: Alignment.centerLeft,
                    child: Padding(
                      padding: EdgeInsets.symmetric(horizontal: 0, vertical: 4),
                      child: Text(
                        'Loading chat history...',
                        style: TextStyle(color: _muted, fontSize: 13),
                      ),
                    ),
                  )
                else if (history.isEmpty || filteredHistory.isEmpty)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 0, vertical: 4),
                      child: Text(
                        history.isEmpty
                            ? 'No project chat history yet.'
                            : 'No matching project chats.',
                        style: const TextStyle(color: _muted, fontSize: 13),
                      ),
                    ),
                  )
                else ...[
                  for (final item in visibleHistory)
                    _ProjectHistoryRow(
                      item: item,
                      onTap: widget.onOpenHistory,
                      onArchive: widget.onArchiveHistory,
                    ),
                  if (canToggleHistory)
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton.icon(
                        style: TextButton.styleFrom(
                          foregroundColor: _muted,
                          visualDensity: VisualDensity.compact,
                          padding: const EdgeInsets.fromLTRB(4, 2, 8, 2),
                          minimumSize: const Size(0, 30),
                          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                          textStyle: const TextStyle(
                            fontSize: 12,
                            fontWeight: _appFontWeight,
                          ),
                        ),
                        onPressed: _toggleShowAllHistory,
                        icon: Icon(
                          _showAllHistory
                              ? Icons.expand_less
                              : Icons.expand_more,
                          size: 16,
                        ),
                        label: Text(
                          _showAllHistory
                              ? 'Show less'
                              : 'Show more ($hiddenHistoryCount)',
                        ),
                      ),
                    ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _AddProjectDialog extends StatefulWidget {
  const _AddProjectDialog({this.validateLocalPath = true});

  final bool validateLocalPath;

  @override
  State<_AddProjectDialog> createState() => _AddProjectDialogState();
}

class _AddProjectDialogState extends State<_AddProjectDialog> {
  final _nameController = TextEditingController();
  final _pathController = TextEditingController();
  bool _choosingFolder = false;
  String? _error;

  @override
  void dispose() {
    _nameController.dispose();
    _pathController.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final path = _pathController.text.trim();
    var name = _nameController.text.trim();
    if (path.isEmpty || !path.startsWith('/')) {
      setState(() {
        _error = 'Enter an absolute project folder path.';
      });
      return;
    }
    if (!kIsWeb &&
        widget.validateLocalPath &&
        !await io.Directory(path).exists()) {
      if (!mounted) {
        return;
      }
      setState(() {
        _error = 'Project folder does not exist';
      });
      return;
    }
    if (name.isEmpty) {
      name = projectNameFromPath(path);
    }
    if (!mounted) {
      return;
    }
    Navigator.of(context).pop(SidebarProject(name: name, path: path));
  }

  Future<void> _chooseFolder() async {
    setState(() {
      _choosingFolder = true;
      _error = null;
    });
    try {
      final path = await getDirectoryPath(confirmButtonText: 'Open Project');
      if (!mounted) {
        return;
      }
      if (path == null || path.trim().isEmpty) {
        setState(() {
          _choosingFolder = false;
        });
        return;
      }
      if (!kIsWeb &&
          widget.validateLocalPath &&
          !await io.Directory(path).exists()) {
        if (!mounted) {
          return;
        }
        setState(() {
          _choosingFolder = false;
          _error = 'Project folder does not exist';
        });
        return;
      }
      _pathController.text = path;
      if (_nameController.text.trim().isEmpty) {
        _nameController.text = projectNameFromPath(path);
      }
      setState(() {
        _choosingFolder = false;
      });
    } catch (error) {
      if (!mounted) {
        return;
      }
      setState(() {
        _choosingFolder = false;
        _error = 'Unable to open folder picker: $error';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: _surface,
      title: const Text('Add project', style: TextStyle(color: _text)),
      content: SizedBox(
        width: 460,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              controller: _pathController,
              autofocus: true,
              style: const TextStyle(color: _text),
              decoration: const InputDecoration(
                labelText: 'Folder path',
                hintText: '/Users/dev/workspace/my-project',
                labelStyle: TextStyle(color: _muted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _line)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _yellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (widget.validateLocalPath) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: OutlinedButton.icon(
                  onPressed: _choosingFolder ? null : _chooseFolder,
                  icon: Icon(
                    !kIsWeb && io.Platform.isMacOS
                        ? Icons.folder_open_outlined
                        : Icons.folder_outlined,
                    size: 16,
                  ),
                  label: Text(_choosingFolder
                      ? 'Opening...'
                      : !kIsWeb && io.Platform.isMacOS
                          ? 'Choose in Finder'
                          : 'Choose folder'),
                ),
              ),
            ] else ...[
              const SizedBox(height: 8),
              const Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'Enter the absolute folder path on the paired Mac. The iPhone cannot browse or validate Mac folders locally.',
                  style: TextStyle(color: _muted, fontSize: 12),
                ),
              ),
            ],
            const SizedBox(height: 10),
            TextField(
              controller: _nameController,
              style: const TextStyle(color: _text),
              decoration: const InputDecoration(
                labelText: 'Display name',
                labelStyle: TextStyle(color: _muted),
                enabledBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _line)),
                focusedBorder:
                    OutlineInputBorder(borderSide: BorderSide(color: _yellow)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(_error!, style: const TextStyle(color: _red)),
              ),
            ],
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: _submit,
          child: const Text('Add'),
        ),
      ],
    );
  }
}

class SidebarProject {
  const SidebarProject({
    required this.name,
    required this.path,
    this.active = false,
    this.runtime = false,
  });

  final String name;
  final String path;
  final bool active;
  final bool runtime;
}
