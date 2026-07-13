// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
                  color: context.tcPalette.muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    project.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 13,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                if (active) ...[
                  const SizedBox(width: 6),
                  Icon(
                    widget.historyExpanded
                        ? Icons.keyboard_arrow_down
                        : Icons.keyboard_arrow_right,
                    color: context.tcPalette.muted,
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
                          color: context.tcPalette.muted,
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
                        icon: Icon(Icons.close,
                            size: 15, color: context.tcPalette.muted),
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

bool _isAbsoluteProjectFolderPath(String path) {
  final trimmed = path.trim();
  if (trimmed.isEmpty) {
    return false;
  }
  if (trimmed.startsWith('/')) {
    return true;
  }
  if (RegExp(r'^[A-Za-z]:[/\\]').hasMatch(trimmed)) {
    return true;
  }
  return trimmed.startsWith(r'\\') || trimmed.startsWith('//');
}

String _projectFolderPathHint() {
  if (!kIsWeb && io.Platform.isWindows) {
    return r'C:\Users\dev\workspace\my-project';
  }
  return '/Users/dev/workspace/my-project';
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
    if (!_isAbsoluteProjectFolderPath(path)) {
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
      backgroundColor: context.tcPalette.surface,
      title:
          Text('Add project', style: TextStyle(color: context.tcPalette.text)),
      content: SizedBox(
        width: 460,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            TextField(
              controller: _pathController,
              autofocus: true,
              style: TextStyle(color: context.tcPalette.text),
              decoration: InputDecoration(
                labelText: 'Folder path',
                hintText: _projectFolderPathHint(),
                labelStyle: TextStyle(color: context.tcPalette.muted),
                enabledBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: context.tcPalette.line)),
                focusedBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: context.tcPalette.text)),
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
              Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'Enter the absolute folder path on the paired Mac. The iPhone cannot browse or validate Mac folders locally.',
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 12),
                ),
              ),
            ],
            const SizedBox(height: 10),
            TextField(
              controller: _nameController,
              style: TextStyle(color: context.tcPalette.text),
              decoration: InputDecoration(
                labelText: 'Display name',
                labelStyle: TextStyle(color: context.tcPalette.muted),
                enabledBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: context.tcPalette.line)),
                focusedBorder: OutlineInputBorder(
                    borderSide: BorderSide(color: context.tcPalette.text)),
              ),
              onSubmitted: (_) => _submit(),
            ),
            if (_error != null) ...[
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(_error!, style: const TextStyle(color: tcRed)),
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
