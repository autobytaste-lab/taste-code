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
      color: const Color(0xff0b0b0c),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(24, 20, 24, 12),
            child: Row(
              children: [
                const Icon(Icons.psychology_alt_outlined, color: tcBlue),
                const SizedBox(width: 10),
                const Expanded(
                  child: Text(
                    'Skills',
                    style: TextStyle(
                      color: tcText,
                      fontSize: 24,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                ),
                if (widget.loading)
                  const SizedBox(
                    height: 18,
                    width: 18,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  ),
                const SizedBox(width: 12),
                OutlinedButton.icon(
                  onPressed: widget.loading || widget.saving
                      ? null
                      : () => unawaited(widget.onRefresh()),
                  icon: const Icon(Icons.refresh, size: 16),
                  label: const Text('Refresh'),
                ),
                const SizedBox(width: 8),
                FilledButton.icon(
                  onPressed: widget.saving
                      ? null
                      : () => unawaited(_showCreateDialog()),
                  icon: const Icon(Icons.add, size: 16),
                  label: const Text('New Skill'),
                ),
              ],
            ),
          ),
          if (widget.error.trim().isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 0, 24, 12),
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
                  width: 320,
                  child: _buildSkillList(),
                ),
                Container(width: 1, color: tcLine),
                Expanded(
                  child: selected == null || !selectedVisible
                      ? const Center(
                          child: Text(
                            'Select a skill to view or edit its instructions.',
                            style: TextStyle(color: tcMuted),
                          ),
                        )
                      : _buildSkillDetail(selected),
                ),
              ],
            ),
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
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
          child: TextField(
            controller: _searchController,
            onChanged: (value) => setState(() => _query = value),
            style: const TextStyle(color: tcText),
            decoration: InputDecoration(
              hintText: 'Search skills',
              hintStyle: const TextStyle(color: tcMuted),
              prefixIcon: const Icon(Icons.search, size: 18),
              filled: true,
              fillColor: tcSurface,
              border: OutlineInputBorder(
                borderRadius: BorderRadius.circular(12),
                borderSide: const BorderSide(color: tcLine),
              ),
            ),
          ),
        ),
        Expanded(
          child: ListView.builder(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
            itemCount: filtered.length,
            itemBuilder: (context, index) {
              final skill = filtered[index];
              final selected = skill.id == widget.selectedSkill?.id;
              return Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: InkWell(
                  borderRadius: BorderRadius.circular(12),
                  onTap: () => unawaited(widget.onSelectSkill(skill)),
                  child: Container(
                    decoration: BoxDecoration(
                      color: selected ? tcSoftBlue : tcSurface,
                      borderRadius: BorderRadius.circular(12),
                      border: Border.all(
                        color: selected ? tcBlue : tcLine,
                      ),
                    ),
                    padding: const EdgeInsets.all(12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          skill.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(
                            color: tcText,
                            fontWeight: tcAppFontWeight,
                          ),
                        ),
                        if (skill.description.trim().isNotEmpty) ...[
                          const SizedBox(height: 4),
                          Text(
                            skill.description,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: tcMuted,
                              fontSize: 12,
                            ),
                          ),
                        ],
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 6,
                          runSpacing: 6,
                          children: [
                            _SkillChip(label: skill.sourceLabel),
                            if (skill.editable)
                              const _SkillChip(label: 'Editable')
                            else
                              const _SkillChip(label: 'Read only'),
                          ],
                        ),
                      ],
                    ),
                  ),
                ),
              );
            },
          ),
        ),
      ],
    );
  }

  Widget _buildSkillDetail(SkillDetail skill) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 0, 24, 20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      skill.name,
                      style: const TextStyle(
                        color: tcText,
                        fontSize: 20,
                        fontWeight: tcAppFontWeight,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Wrap(
                      spacing: 8,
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
              FilledButton.icon(
                onPressed: widget.saving
                    ? null
                    : () => unawaited(widget.onRunSkill(skill)),
                icon: const Icon(Icons.play_arrow, size: 16),
                label: const Text('Run'),
              ),
              const SizedBox(width: 8),
              OutlinedButton.icon(
                onPressed: widget.saving
                    ? null
                    : () => unawaited(widget.onAddSkillToChat(skill)),
                icon: const Icon(Icons.add_comment_outlined, size: 16),
                label: const Text('Add to chat'),
              ),
            ],
          ),
          const SizedBox(height: 16),
          Expanded(
            child: TextField(
              controller: _markdownController,
              readOnly: !skill.editable || widget.saving,
              expands: true,
              maxLines: null,
              minLines: null,
              keyboardType: TextInputType.multiline,
              style: const TextStyle(
                color: tcText,
                fontFamily: 'monospace',
                fontSize: 13,
              ),
              decoration: InputDecoration(
                alignLabelWithHint: true,
                labelText: 'SKILL.md',
                labelStyle: const TextStyle(color: tcMuted),
                filled: true,
                fillColor: tcSurface,
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(12),
                  borderSide: const BorderSide(color: tcLine),
                ),
              ),
            ),
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              if (widget.saving)
                const SizedBox(
                  height: 18,
                  width: 18,
                  child: CircularProgressIndicator(strokeWidth: 2),
                ),
              const Spacer(),
              OutlinedButton.icon(
                onPressed: widget.saving
                    ? null
                    : () => unawaited(_showCopyDialog(skill)),
                icon: const Icon(Icons.copy, size: 16),
                label: Text(skill.readOnly ? 'Copy to project' : 'Copy'),
              ),
              const SizedBox(width: 8),
              OutlinedButton.icon(
                onPressed: !skill.editable || widget.saving
                    ? null
                    : () => unawaited(_confirmDelete(skill)),
                icon: const Icon(Icons.delete_outline, size: 16),
                label: const Text('Delete'),
              ),
              const SizedBox(width: 8),
              FilledButton.icon(
                onPressed: !skill.editable || widget.saving
                    ? null
                    : () => unawaited(
                          widget.onSaveSkill(
                            skill.id,
                            _markdownController.text,
                          ),
                        ),
                icon: const Icon(Icons.save_outlined, size: 16),
                label: const Text('Save'),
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
          title: const Text('New Skill'),
          content: SizedBox(
            width: 520,
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                TextField(
                  controller: nameController,
                  decoration: const InputDecoration(labelText: 'Name'),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: markdownController,
                  maxLines: 8,
                  decoration: const InputDecoration(labelText: 'Markdown'),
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
          title: const Text('Copy to Project'),
          content: TextField(
            controller: controller,
            decoration: const InputDecoration(labelText: 'Project skill name'),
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
          title: Text('Delete ${skill.name}?'),
          content: const Text('This removes the managed project skill.'),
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

class _SkillChip extends StatelessWidget {
  const _SkillChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
      decoration: BoxDecoration(
        color: tcSoftGrey,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: tcLine),
      ),
      child: Text(
        label,
        maxLines: 1,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: tcMuted, fontSize: 11),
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
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color.withValues(alpha: 0.35)),
      ),
      child: Row(
        children: [
          Icon(icon, color: color, size: 16),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: TextStyle(color: color, fontSize: 12),
            ),
          ),
        ],
      ),
    );
  }
}
