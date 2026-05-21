part of '../tastecode_ui.dart';

class SkillsManagerPage extends StatefulWidget {
  const SkillsManagerPage({
    super.key,
    required this.skills,
    required this.selectedSkill,
    required this.loading,
    required this.saving,
    required this.error,
    required this.onRefresh,
    required this.onSelectSkill,
    required this.onCreateSkill,
    required this.onSaveSkill,
    required this.onDeleteSkill,
    required this.onCopySkill,
    required this.onRunSkill,
    required this.onAddSkillToChat,
  });

  final List<SkillCatalogEntry> skills;
  final SkillDetail? selectedSkill;
  final bool loading;
  final bool saving;
  final String error;
  final Future<void> Function() onRefresh;
  final Future<void> Function(SkillCatalogEntry skill) onSelectSkill;
  final Future<void> Function(String name, String markdown) onCreateSkill;
  final Future<void> Function(String id, String markdown) onSaveSkill;
  final Future<void> Function(String id) onDeleteSkill;
  final Future<void> Function(String id, String name) onCopySkill;
  final Future<void> Function(SkillCatalogEntry skill) onRunSkill;
  final Future<void> Function(SkillCatalogEntry skill) onAddSkillToChat;

  @override
  State<SkillsManagerPage> createState() => _SkillsManagerPageState();
}

class _SkillsManagerPageState extends State<SkillsManagerPage> {
  final _searchController = TextEditingController();
  final _markdownController = TextEditingController();
  String _query = '';
  String _loadedSkillId = '';

  @override
  void initState() {
    super.initState();
    _syncSelectedSkill(force: true);
  }

  @override
  void didUpdateWidget(covariant SkillsManagerPage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.selectedSkill?.id != widget.selectedSkill?.id ||
        oldWidget.selectedSkill?.markdown != widget.selectedSkill?.markdown) {
      _syncSelectedSkill(force: false);
    }
  }

  @override
  void dispose() {
    _searchController.dispose();
    _markdownController.dispose();
    super.dispose();
  }

  void _syncSelectedSkill({required bool force}) {
    final selected = widget.selectedSkill;
    if (selected == null) {
      if (force || _loadedSkillId.isNotEmpty) {
        _loadedSkillId = '';
        _markdownController.clear();
      }
      return;
    }
    if (force || selected.id != _loadedSkillId) {
      _loadedSkillId = selected.id;
      _markdownController.text = selected.markdown;
    }
  }

  List<SkillCatalogEntry> get _filteredSkills {
    final q = _query.trim().toLowerCase();
    if (q.isEmpty) {
      return widget.skills;
    }
    return widget.skills.where((skill) {
      return skill.name.toLowerCase().contains(q) ||
          skill.slug.toLowerCase().contains(q) ||
          skill.description.toLowerCase().contains(q) ||
          skill.sourceLabel.toLowerCase().contains(q);
    }).toList();
  }

  @override
  Widget build(BuildContext context) {
    final selected = widget.selectedSkill;
    final selectedVisible = selected == null ||
        _query.trim().isEmpty ||
        _filteredSkills.any((skill) => skill.id == selected.id);
    return Material(
      color: context.tcPalette.conversationBackground,
      child: Container(
        decoration: BoxDecoration(
          color: context.tcPalette.conversationBackground,
          borderRadius: BorderRadius.circular(8),
          border: Border.all(color: const Color(0x403b4352)),
        ),
        clipBehavior: Clip.antiAlias,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _buildHeader(),
            if (widget.error.trim().isNotEmpty)
              Padding(
                padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
                child: _SkillInlineMessage(
                  icon: Icons.error_outline,
                  text: widget.error,
                  color: tcRed,
                ),
              ),
            Expanded(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  SizedBox(
                    width: 300,
                    child: _buildSkillList(),
                  ),
                  Container(width: 1, color: const Color(0x403b4352)),
                  Expanded(
                    child: selected == null || !selectedVisible
                        ? const _SkillEmptyDetailState()
                        : _buildSkillDetail(selected),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildHeader() {
    return Container(
      height: 52,
      padding: const EdgeInsets.symmetric(horizontal: 14),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0x403b4352))),
      ),
      child: Row(
        children: [
          const _SkillLogoMark(size: 30),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              'Skills',
              style: TextStyle(
                color: context.tcPalette.text,
                fontSize: 16,
                height: 1.15,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          _SkillTopButton(
            label: 'Refresh',
            icon: widget.loading ? null : Icons.refresh,
            busy: widget.loading,
            onTap: widget.loading || widget.saving
                ? null
                : () => unawaited(widget.onRefresh()),
          ),
          const SizedBox(width: 8),
          _SkillTopButton(
            label: 'New Skill',
            icon: Icons.add,
            onTap: widget.saving ? null : () => unawaited(_showCreateDialog()),
          ),
        ],
      ),
    );
  }

  Widget _buildSkillList() {
    final filtered = _filteredSkills;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 12, 12, 10),
          child: SizedBox(
            height: 34,
            child: TextField(
              controller: _searchController,
              onChanged: (value) => setState(() => _query = value),
              style: TextStyle(color: context.tcPalette.text, fontSize: 13),
              cursorColor: context.tcPalette.text,
              decoration: InputDecoration(
                hintText: 'Search skills',
                hintStyle: const TextStyle(color: Color(0xff8f8f8f)),
                prefixIcon: const Icon(
                  Icons.search,
                  color: Color(0xff9a9a9a),
                  size: 17,
                ),
                filled: true,
                fillColor: context.tcPalette.surface,
                contentPadding: const EdgeInsets.symmetric(vertical: 0),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: BorderSide(color: context.tcPalette.line),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: BorderSide(color: context.tcPalette.line),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: BorderSide(color: context.tcPalette.muted),
                ),
              ),
            ),
          ),
        ),
        if (filtered.isEmpty)
          const Expanded(child: _SkillEmptyListState())
        else
          Expanded(
            child: ListView.builder(
              padding: const EdgeInsets.fromLTRB(6, 0, 8, 12),
              itemCount: filtered.length,
              itemBuilder: (context, index) {
                final skill = filtered[index];
                final selected = skill.id == widget.selectedSkill?.id;
                return _SkillListRow(
                  skill: skill,
                  selected: selected,
                  onTap: () => unawaited(widget.onSelectSkill(skill)),
                );
              },
            ),
          ),
      ],
    );
  }

  Widget _buildSkillDetail(SkillDetail skill) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _SkillDetailHeader(
            skill: skill,
            saving: widget.saving,
            onRun: () => unawaited(widget.onRunSkill(skill)),
            onAddToChat: () => unawaited(widget.onAddSkillToChat(skill)),
          ),
          const SizedBox(height: 14),
          Expanded(
            child: TextField(
              controller: _markdownController,
              readOnly: !skill.editable || widget.saving,
              expands: true,
              maxLines: null,
              minLines: null,
              keyboardType: TextInputType.multiline,
              style: TextStyle(
                color: context.tcPalette.text,
                fontFamily: 'monospace',
                fontSize: 12,
                height: 1.35,
              ),
              decoration: InputDecoration(
                alignLabelWithHint: true,
                labelText: 'SKILL.md',
                labelStyle:
                    TextStyle(color: context.tcPalette.muted, fontSize: 12),
                filled: true,
                fillColor: context.tcPalette.surface,
                contentPadding: const EdgeInsets.all(12),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: Color(0x663b4352)),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: const BorderSide(color: Color(0x663b4352)),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(8),
                  borderSide: BorderSide(color: context.tcPalette.muted),
                ),
              ),
            ),
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              if (widget.saving) ...[
                const SizedBox(
                  height: 16,
                  width: 16,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
                const SizedBox(width: 8),
                Text(
                  'Saving…',
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
              ],
              const Spacer(),
              _SkillTopButton(
                label: skill.readOnly ? 'Copy to project' : 'Copy',
                icon: Icons.copy,
                onTap: widget.saving
                    ? null
                    : () => unawaited(_showCopyDialog(skill)),
              ),
              const SizedBox(width: 8),
              _SkillTopButton(
                label: 'Delete',
                icon: Icons.delete_outline,
                onTap: !skill.editable || widget.saving
                    ? null
                    : () => unawaited(_confirmDelete(skill)),
              ),
              const SizedBox(width: 8),
              _SkillTopButton(
                label: 'Save',
                icon: Icons.save_outlined,
                onTap: !skill.editable || widget.saving
                    ? null
                    : () => unawaited(
                          widget.onSaveSkill(
                            skill.id,
                            _markdownController.text,
                          ),
                        ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  Future<void> _showCreateDialog() async {
    final nameController = TextEditingController();
    final markdownController = TextEditingController(
      text: '# New Skill\n\nDescribe when and how to use this skill.',
    );
    final result = await showDialog<({String name, String markdown})>(
      context: context,
      builder: (context) {
        return AlertDialog(
          backgroundColor: context.tcPalette.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(10),
            side: const BorderSide(color: Color(0xff393939)),
          ),
          title: Text('New Skill',
              style: TextStyle(color: context.tcPalette.text)),
          content: SizedBox(
            width: 520,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                _SkillDialogTextField(
                  controller: nameController,
                  label: 'Name',
                ),
                const SizedBox(height: 12),
                _SkillDialogTextField(
                  controller: markdownController,
                  label: 'Markdown',
                  maxLines: 8,
                ),
              ],
            ),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: const Text('Cancel'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(
                context,
                (name: nameController.text, markdown: markdownController.text),
              ),
              child: const Text('Create'),
            ),
          ],
        );
      },
    );
    nameController.dispose();
    markdownController.dispose();
    if (result == null || result.name.trim().isEmpty) {
      return;
    }
    await widget.onCreateSkill(result.name, result.markdown);
  }

  Future<void> _showCopyDialog(SkillCatalogEntry skill) async {
    final controller = TextEditingController(text: '${skill.name} Copy');
    final name = await showDialog<String>(
      context: context,
      builder: (context) {
        return AlertDialog(
          backgroundColor: context.tcPalette.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(10),
            side: const BorderSide(color: Color(0xff393939)),
          ),
          title: Text('Copy to Project',
              style: TextStyle(color: context.tcPalette.text)),
          content: _SkillDialogTextField(
            controller: controller,
            label: 'Project skill name',
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: const Text('Cancel'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, controller.text),
              child: const Text('Copy'),
            ),
          ],
        );
      },
    );
    controller.dispose();
    if (name == null || name.trim().isEmpty) {
      return;
    }
    await widget.onCopySkill(skill.id, name);
  }

  Future<void> _confirmDelete(SkillCatalogEntry skill) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) {
        return AlertDialog(
          backgroundColor: context.tcPalette.surface,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(10),
            side: const BorderSide(color: Color(0xff393939)),
          ),
          title: Text(
            'Delete ${skill.name}?',
            style: TextStyle(color: context.tcPalette.text),
          ),
          content: Text(
            'This removes the managed project skill.',
            style: TextStyle(color: context.tcPalette.muted, fontSize: 12),
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context, false),
              child: const Text('Cancel'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(context, true),
              child: const Text('Delete'),
            ),
          ],
        );
      },
    );
    if (confirmed == true) {
      await widget.onDeleteSkill(skill.id);
    }
  }
}

class _SkillListRow extends StatelessWidget {
  const _SkillListRow({
    required this.skill,
    required this.selected,
    required this.onTap,
  });

  final SkillCatalogEntry skill;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final description = skill.description.trim();
    return Material(
      color: selected ? tcSoftGrey.withValues(alpha: 0.62) : Colors.transparent,
      borderRadius: BorderRadius.circular(8),
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: Container(
          constraints: const BoxConstraints(minHeight: 60),
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 8),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(8),
            border: Border.all(
              color: selected ? const Color(0x663b4352) : Colors.transparent,
            ),
          ),
          child: Row(
            children: [
              _SkillLogoMark(size: 34, skill: skill),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      skill.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: context.tcPalette.text,
                        fontSize: 13,
                        height: 1.1,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      description.isEmpty ? skill.sourceLabel : description,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: Color(0xffababab),
                        fontSize: 12,
                        height: 1.16,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              Icon(
                skill.editable ? Icons.edit_outlined : Icons.lock_outline,
                color: context.tcPalette.muted,
                size: 15,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SkillDetailHeader extends StatelessWidget {
  const _SkillDetailHeader({
    required this.skill,
    required this.saving,
    required this.onRun,
    required this.onAddToChat,
  });

  final SkillDetail skill;
  final bool saving;
  final VoidCallback onRun;
  final VoidCallback onAddToChat;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(4, 0, 4, 14),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0x403b4352))),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _SkillLogoMark(size: 46, skill: skill),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  skill.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 16,
                    height: 1.15,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 5),
                Text(
                  skill.description.trim().isEmpty
                      ? 'Reusable instructions for TasteCode'
                      : skill.description.trim(),
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    height: 1.3,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 9),
                Wrap(
                  spacing: 7,
                  runSpacing: 7,
                  children: [
                    _SkillChip(label: skill.sourceLabel),
                    _SkillChip(
                        label: skill.editable ? 'Can edit' : 'Read only'),
                    if (skill.path.trim().isNotEmpty)
                      _SkillChip(label: skill.path),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            alignment: WrapAlignment.end,
            children: [
              _SkillTopButton(
                label: 'Run',
                icon: Icons.play_arrow,
                onTap: saving ? null : onRun,
              ),
              _SkillTopButton(
                label: 'Add to chat',
                icon: Icons.add_comment_outlined,
                onTap: saving ? null : onAddToChat,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SkillTopButton extends StatelessWidget {
  const _SkillTopButton({
    required this.label,
    this.icon,
    this.onTap,
    this.busy = false,
  });

  final String label;
  final IconData? icon;
  final VoidCallback? onTap;
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final disabled = onTap == null;
    final child = Container(
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(
        color: disabled
            ? context.tcPalette.surface.withValues(alpha: 0.52)
            : tcSurface,
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: context.tcPalette.line),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (busy) ...[
            const SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 8),
          ] else if (icon != null) ...[
            Icon(icon, size: 15, color: disabled ? tcMuted : tcText),
            const SizedBox(width: 6),
          ],
          Text(
            label,
            style: TextStyle(
              color: disabled ? tcMuted : tcText,
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
    if (disabled) {
      return Opacity(opacity: 0.72, child: child);
    }
    return Material(
      color: Colors.transparent,
      child: InkWell(
        borderRadius: BorderRadius.circular(8),
        onTap: onTap,
        child: child,
      ),
    );
  }
}

class _SkillLogoMark extends StatelessWidget {
  const _SkillLogoMark({required this.size, this.skill});

  final double size;
  final SkillCatalogEntry? skill;

  @override
  Widget build(BuildContext context) {
    final editable = skill?.editable ?? false;
    return Container(
      width: size,
      height: size,
      decoration: BoxDecoration(
        color: editable ? const Color(0xff191d26) : const Color(0xff242424),
        borderRadius: BorderRadius.circular(size <= 30 ? 7 : 9),
        border: Border.all(color: const Color(0x663b4352)),
      ),
      child: Center(
        child: Icon(
          editable
              ? Icons.psychology_alt_outlined
              : Icons.auto_awesome_outlined,
          color: editable ? context.tcPalette.text : context.tcPalette.muted,
          size: size * 0.56,
        ),
      ),
    );
  }
}

class _SkillChip extends StatelessWidget {
  const _SkillChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 3),
      decoration: BoxDecoration(
        color: context.tcPalette.muted.withValues(alpha: 0.1),
        borderRadius: BorderRadius.circular(999),
        border:
            Border.all(color: context.tcPalette.muted.withValues(alpha: 0.24)),
      ),
      child: Text(
        label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: TextStyle(
          color: context.tcPalette.muted,
          fontSize: 10,
          height: 1.1,
          fontWeight: tcAppFontWeight,
        ),
      ),
    );
  }
}

class _SkillInlineMessage extends StatelessWidget {
  const _SkillInlineMessage({
    required this.icon,
    required this.text,
    required this.color,
  });

  final IconData icon;
  final String text;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(8),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Row(
        children: [
          Icon(icon, color: color, size: 16),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              maxLines: 3,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: color, fontSize: 12),
            ),
          ),
        ],
      ),
    );
  }
}

class _SkillDialogTextField extends StatelessWidget {
  const _SkillDialogTextField({
    required this.controller,
    required this.label,
    this.maxLines = 1,
  });

  final TextEditingController controller;
  final String label;
  final int maxLines;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      maxLines: maxLines,
      style: TextStyle(color: context.tcPalette.text, fontSize: 13),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: TextStyle(color: context.tcPalette.muted),
        isDense: true,
        filled: true,
        fillColor: context.tcPalette.sidebarBackground,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.line),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.line),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(8),
          borderSide: BorderSide(color: context.tcPalette.text),
        ),
      ),
    );
  }
}

class _SkillEmptyDetailState extends StatelessWidget {
  const _SkillEmptyDetailState();

  @override
  Widget build(BuildContext context) {
    return const Center(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.psychology_alt_outlined, color: Color(0xff777777)),
          SizedBox(height: 10),
          Text(
            'Select a skill to view or edit its instructions.',
            style: TextStyle(
              color: Color(0xff9a9a9a),
              fontSize: 13,
              fontWeight: tcAppFontWeight,
            ),
          ),
        ],
      ),
    );
  }
}

class _SkillEmptyListState extends StatelessWidget {
  const _SkillEmptyListState();

  @override
  Widget build(BuildContext context) {
    return const Center(
      child: Padding(
        padding: EdgeInsets.symmetric(vertical: 30),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.search_off_outlined, color: Color(0xff777777)),
            SizedBox(height: 10),
            Text(
              'No skills found.',
              style: TextStyle(
                color: Color(0xff9a9a9a),
                fontSize: 13,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
