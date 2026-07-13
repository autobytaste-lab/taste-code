// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class _GSDProductBuilderLanding extends StatefulWidget {
  const _GSDProductBuilderLanding({
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.onInsertPrompt,
    required this.onRunPrompt,
    this.compact = false,
  });

  final String projectName;
  final String workspacePath;
  final FileEntry? projectRoot;
  final ValueChanged<String> onInsertPrompt;
  final Future<void> Function(String) onRunPrompt;
  final bool compact;

  @override
  State<_GSDProductBuilderLanding> createState() =>
      _GSDProductBuilderLandingState();
}

class _GSDProductBuilderLandingState extends State<_GSDProductBuilderLanding> {
  final _ideaController = TextEditingController();
  final _copyUrlController = TextEditingController(text: 'https://');
  final _copyFeatureController = TextEditingController(text: 'homepage flow');
  GsdProductBuilderMode _mode = GsdProductBuilderMode.home;
  GsdProductType _productType = GsdProductType.appWebsite;
  GsdBuildDepth _buildDepth = GsdBuildDepth.mvp;
  GsdCopyFidelity _copyFidelity = GsdCopyFidelity.asSimilarAsPossible;
  bool _advancedOpen = false;

  @override
  void dispose() {
    _ideaController.dispose();
    _copyUrlController.dispose();
    _copyFeatureController.dispose();
    super.dispose();
  }

  String get _newProductCommand => gsdNewProductCommand(
        idea: _ideaController.text,
        productType: _productType,
        depth: _buildDepth,
        workspacePath: widget.workspacePath,
      );

  String get _copyWebsiteCommand => gsdCopyWebsitePrompt(
        url: _copyUrlController.text,
        feature: _copyFeatureController.text,
        fidelity: _copyFidelity,
      );

  void _setMode(GsdProductBuilderMode mode) {
    setState(() {
      _mode = mode;
      _advancedOpen = false;
    });
  }

  void _insert(String command) {
    widget.onInsertPrompt(command);
  }

  void _run(String command) {
    unawaited(widget.onRunPrompt(command));
  }

  @override
  Widget build(BuildContext context) {
    final planningFiles = gsdPlanningFileStatuses(widget.projectRoot);
    final compact = widget.compact;
    return Container(
      width: double.infinity,
      padding: EdgeInsets.all(compact ? 14 : 24),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(compact ? 18 : 24),
        color: context.tcPalette.subtleFill,
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.75)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _GSDProductBuilderHeader(
            projectName: widget.projectName,
            compact: widget.compact,
          ),
          SizedBox(height: widget.compact ? 16 : 22),
          if (!widget.compact) ...[
            const _GSDWorkflowRail(),
            const SizedBox(height: 18),
          ],
          _GSDPlanningStatusStrip(
            files: planningFiles,
            compact: compact,
            onReviewRoadmap: () => _run(gsdProductBuilderPrompt('roadmap')),
            onCheckProgress: () => _run(gsdProductBuilderPrompt('progress')),
          ),
          SizedBox(height: compact ? 16 : 22),
          _GSDModeTabs(
            mode: _mode,
            compact: compact,
            onChanged: _setMode,
          ),
          SizedBox(height: compact ? 14 : 18),
          AnimatedSwitcher(
            duration: const Duration(milliseconds: 180),
            child: KeyedSubtree(
              key: ValueKey(_mode),
              child: _buildModeBody(),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildModeBody() {
    switch (_mode) {
      case GsdProductBuilderMode.home:
        return _GSDHomePanel(
          workspacePath: widget.workspacePath,
          compact: widget.compact,
          onSelect: _setMode,
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
      case GsdProductBuilderMode.newProduct:
        return _buildNewProductFlow();
      case GsdProductBuilderMode.improveProject:
        return _GSDCommandPanel(
          icon: Icons.travel_explore_outlined,
          title: 'Improve this project',
          description:
              'Map the current repository, infer use cases, and initialize or update the product roadmap.',
          primaryLabel: 'Explore project',
          primaryCommand: gsdProductBuilderPrompt('improve'),
          secondaryCommands: [
            ('Review roadmap', gsdProductBuilderPrompt('roadmap')),
            ('Continue build', gsdProductBuilderPrompt('continue')),
          ],
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
      case GsdProductBuilderMode.copyWebsite:
        return _buildCopyWebsiteFlow();
      case GsdProductBuilderMode.progress:
        return _GSDProgressPanel(
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
      case GsdProductBuilderMode.advanced:
        return _GSDAdvancedCommandPanel(
          onRunPrompt: _run,
          onInsertPrompt: _insert,
        );
    }
  }

  Widget _buildNewProductFlow() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.add_task_outlined,
          title: 'Build a new product from an idea',
          description:
              'TasteCode will create the product plan, requirements, use cases, roadmap, and first build step.',
        ),
        const SizedBox(height: 16),
        Text(
          'What are you building?',
          style: TextStyle(color: context.tcPalette.text, fontSize: 13),
        ),
        const SizedBox(height: 10),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final type in GsdProductType.values)
              _GSDChoiceChip(
                selected: _productType == type,
                icon: gsdProductTypeIcon(type),
                label: gsdProductTypeLabel(type),
                onTap: () => setState(() => _productType = type),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDTextField(
          controller: _ideaController,
          label: 'Describe your idea',
          hint: 'Example: A desktop app for managing local AI coding projects',
          minLines: 3,
          maxLines: 5,
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 18),
        Text(
          'How should TasteCode plan this?',
          style: TextStyle(color: context.tcPalette.text, fontSize: 13),
        ),
        const SizedBox(height: 10),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final depth in GsdBuildDepth.values)
              _GSDDepthCard(
                depth: depth,
                selected: _buildDepth == depth,
                onTap: () => setState(() => _buildDepth = depth),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDPlanningChecklist(command: _newProductCommand),
        const SizedBox(height: 18),
        _GSDActionRow(
          primaryLabel: 'Create product plan',
          onPrimary: () => _run(_newProductCommand),
          secondaryLabel: 'Insert command',
          onSecondary: () => _insert(_newProductCommand),
        ),
        _GSDAdvancedDetails(
          open: _advancedOpen,
          command: _newProductCommand,
          paths: const [
            '.planning/PROJECT.md',
            '.planning/REQUIREMENTS.md',
            '.planning/USE_CASES.md',
            '.planning/ROADMAP.md',
            '.planning/STATE.md',
          ],
          onToggle: () => setState(() => _advancedOpen = !_advancedOpen),
        ),
      ],
    );
  }

  Widget _buildCopyWebsiteFlow() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.language_outlined,
          title: 'Copy a website style or flow',
          description:
              'Create a GSD plan from a URL reference, page type, feature, and target fidelity.',
        ),
        const SizedBox(height: 16),
        _GSDTextField(
          controller: _copyUrlController,
          label: 'Website URL',
          hint: 'https://example.com',
          minLines: 1,
          maxLines: 1,
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 12),
        _GSDTextField(
          controller: _copyFeatureController,
          label: 'Page or feature',
          hint: 'pricing page, onboarding flow, dashboard layout',
          minLines: 1,
          maxLines: 2,
          onChanged: (_) => setState(() {}),
        ),
        const SizedBox(height: 14),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final fidelity in GsdCopyFidelity.values)
              _GSDChoiceChip(
                selected: _copyFidelity == fidelity,
                icon: Icons.tune_outlined,
                label: gsdCopyFidelityLabel(fidelity),
                onTap: () => setState(() => _copyFidelity = fidelity),
              ),
          ],
        ),
        const SizedBox(height: 18),
        _GSDActionRow(
          primaryLabel: 'Create reference plan',
          onPrimary: () => _run(_copyWebsiteCommand),
          secondaryLabel: 'Insert command',
          onSecondary: () => _insert(_copyWebsiteCommand),
        ),
        _GSDAdvancedDetails(
          open: _advancedOpen,
          command: _copyWebsiteCommand,
          paths: const ['.planning/ROADMAP.md', '.planning/REFERENCE.md'],
          onToggle: () => setState(() => _advancedOpen = !_advancedOpen),
        ),
      ],
    );
  }
}

class _GSDProductBuilderHeader extends StatelessWidget {
  const _GSDProductBuilderHeader({
    required this.projectName,
    this.compact = false,
  });

  final String projectName;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final project =
        projectName.trim().isEmpty ? 'current workspace' : projectName.trim();
    return Row(
      children: [
        Container(
          width: 38,
          height: 38,
          decoration: BoxDecoration(
            color: context.tcPalette.selectedFill,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: context.tcPalette.selectedBorder),
          ),
          child: Icon(Icons.route_outlined, color: context.tcPalette.text),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Product Builder',
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 24,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Plan, build, and review $project with GSD.',
                style: TextStyle(color: context.tcPalette.muted, fontSize: 13),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _GSDModeTabs extends StatelessWidget {
  const _GSDModeTabs({
    required this.mode,
    required this.onChanged,
    this.compact = false,
  });

  final GsdProductBuilderMode mode;
  final ValueChanged<GsdProductBuilderMode> onChanged;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    const tabs = [
      (GsdProductBuilderMode.home, Icons.home_outlined, 'Home'),
      (GsdProductBuilderMode.newProduct, Icons.add_task_outlined, 'New'),
      (GsdProductBuilderMode.improveProject, Icons.travel_explore, 'Improve'),
      (GsdProductBuilderMode.copyWebsite, Icons.language_outlined, 'Copy'),
      (GsdProductBuilderMode.progress, Icons.fact_check_outlined, 'Progress'),
      (GsdProductBuilderMode.advanced, Icons.terminal, 'Advanced'),
    ];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final tab in tabs) ...[
            _GSDModeTab(
              selected: mode == tab.$1,
              icon: tab.$2,
              label: tab.$3,
              compact: compact,
              onTap: () => onChanged(tab.$1),
            ),
            const SizedBox(width: 8),
          ],
        ],
      ),
    );
  }
}

class _GSDModeTab extends StatelessWidget {
  const _GSDModeTab({
    required this.selected,
    required this.icon,
    required this.label,
    required this.onTap,
    this.compact = false,
  });

  final bool selected;
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(999),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 160),
        padding: EdgeInsets.symmetric(
          horizontal: compact ? 10 : 12,
          vertical: compact ? 7 : 8,
        ),
        decoration: BoxDecoration(
          color: selected ? context.tcPalette.selectedFill : Colors.transparent,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected
                ? context.tcPalette.selectedBorder
                : context.tcPalette.line.withValues(alpha: 0.55),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon,
                size: 15,
                color: selected
                    ? context.tcPalette.text
                    : context.tcPalette.muted),
            const SizedBox(width: 7),
            Text(
              label,
              style: TextStyle(
                color:
                    selected ? context.tcPalette.text : context.tcPalette.muted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDHomePanel extends StatelessWidget {
  const _GSDHomePanel({
    required this.workspacePath,
    required this.onSelect,
    required this.onRunPrompt,
    required this.onInsertPrompt,
    this.compact = false,
  });

  final String workspacePath;
  final ValueChanged<GsdProductBuilderMode> onSelect;
  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final actions = [
      (
        Icons.add_task_outlined,
        'Build from an idea',
        'Describe a product and generate planning docs, requirements, and roadmap.',
        GsdProductBuilderMode.newProduct,
      ),
      (
        Icons.travel_explore_outlined,
        'Improve this project',
        'Explore this workspace and initialize a product roadmap from the codebase.',
        GsdProductBuilderMode.improveProject,
      ),
      (
        Icons.language_outlined,
        'Copy website style',
        'Use a reference URL for layout, flow, and interaction planning.',
        GsdProductBuilderMode.copyWebsite,
      ),
      (
        Icons.fact_check_outlined,
        'Check progress',
        'Review current GSD state and get the next recommended action.',
        GsdProductBuilderMode.progress,
      ),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.auto_awesome_outlined,
          title: 'What should TasteCode build?',
          description:
              'Start from an idea, an existing project, or a website reference.',
        ),
        const SizedBox(height: 16),
        LayoutBuilder(
          builder: (context, constraints) {
            final fullWidthCards = compact || constraints.maxWidth < 430;
            final cardWidth = fullWidthCards ? constraints.maxWidth : 392.0;
            return Wrap(
              spacing: 12,
              runSpacing: 12,
              children: [
                for (final action in actions)
                  _GSDActionCard(
                    icon: action.$1,
                    title: action.$2,
                    description: action.$3,
                    width: cardWidth,
                    dense: compact,
                    onTap: () => onSelect(action.$4),
                  ),
              ],
            );
          },
        ),
        const SizedBox(height: 18),
        _GSDRoadmapPreview(
          steps: defaultGsdRoadmapPreviewSteps(),
          onStartBuild: () => onRunPrompt(gsdProductBuilderPrompt('build')),
          onReviewRoadmap: () =>
              onRunPrompt(gsdProductBuilderPrompt('roadmap')),
        ),
        const SizedBox(height: 18),
        _GSDPlanPromptPanel(
          workspacePath: workspacePath,
          onInsertPrompt: onInsertPrompt,
        ),
      ],
    );
  }
}

class _GSDRoadmapPreview extends StatelessWidget {
  const _GSDRoadmapPreview({
    required this.steps,
    required this.onStartBuild,
    required this.onReviewRoadmap,
  });

  final List<GsdRoadmapStep> steps;
  final VoidCallback onStartBuild;
  final VoidCallback onReviewRoadmap;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: context.tcPalette.subtleFill,
        borderRadius: BorderRadius.circular(18),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.65)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.route_outlined,
                  size: 18, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  'Product roadmap preview',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: context.tcPalette.text, fontSize: 13),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          for (final step in steps) _GSDRoadmapPreviewRow(step: step),
          const SizedBox(height: 14),
          Wrap(
            spacing: 10,
            runSpacing: 10,
            children: [
              _GSDInlineButton(
                label: 'Review roadmap',
                icon: Icons.fact_check_outlined,
                onTap: onReviewRoadmap,
              ),
              _GSDInlineButton(
                label: 'Start build session',
                icon: Icons.play_arrow_outlined,
                primary: true,
                onTap: onStartBuild,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _GSDRoadmapPreviewRow extends StatelessWidget {
  const _GSDRoadmapPreviewRow({required this.step});

  final GsdRoadmapStep step;

  @override
  Widget build(BuildContext context) {
    final ready = step.status == GsdStepStatus.ready;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            width: 24,
            height: 24,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: ready
                  ? context.tcPalette.selectedFill
                  : context.tcPalette.subtleFill,
              borderRadius: BorderRadius.circular(8),
            ),
            child: Text(
              '${step.number}',
              style: TextStyle(
                color: ready ? context.tcPalette.text : context.tcPalette.muted,
                fontSize: 11,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        step.title,
                        style: TextStyle(
                            color: context.tcPalette.text, fontSize: 12),
                      ),
                    ),
                    Text(
                      gsdStepStatusLabel(step.status),
                      style: TextStyle(
                        color: ready
                            ? context.tcPalette.text
                            : context.tcPalette.muted,
                        fontSize: 11,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 2),
                Text(
                  step.description,
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 11,
                    height: 1.35,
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

class _GSDPlanningStatusStrip extends StatelessWidget {
  const _GSDPlanningStatusStrip({
    required this.files,
    required this.onReviewRoadmap,
    required this.onCheckProgress,
    this.compact = false,
  });

  final List<GsdPlanningFileStatus> files;
  final VoidCallback onReviewRoadmap;
  final VoidCallback onCheckProgress;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final found = files.where((file) => file.exists).length;
    final hasRoadmap =
        files.any((file) => file.name == 'ROADMAP.md' && file.exists);
    return LayoutBuilder(
      builder: (context, constraints) {
        final stackActions = compact || constraints.maxWidth < 380;
        final summary = Row(
          children: [
            Icon(
              found > 0
                  ? Icons.folder_copy_outlined
                  : Icons.create_new_folder_outlined,
              color:
                  found > 0 ? context.tcPalette.green : context.tcPalette.muted,
              size: 16,
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    found > 0
                        ? '$found/${files.length} planning files found'
                        : 'No product roadmap found yet',
                    style:
                        TextStyle(color: context.tcPalette.text, fontSize: 12),
                  ),
                  const SizedBox(height: 3),
                  Text(
                    found > 0
                        ? files
                            .where((file) => file.exists)
                            .map((file) => file.path)
                            .join(' · ')
                        : 'Create a plan or explore this workspace.',
                    maxLines: stackActions ? 2 : 1,
                    overflow: TextOverflow.ellipsis,
                    style:
                        TextStyle(color: context.tcPalette.muted, fontSize: 11),
                  ),
                ],
              ),
            ),
          ],
        );
        final actions = Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            if (hasRoadmap)
              _GSDInlineButton(
                label: 'Review',
                icon: Icons.fact_check_outlined,
                onTap: onReviewRoadmap,
              ),
            _GSDInlineButton(
              label: 'Progress',
              icon: Icons.timeline_outlined,
              onTap: onCheckProgress,
            ),
          ],
        );
        return Container(
          width: double.infinity,
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
          decoration: BoxDecoration(
            color: context.tcPalette.subtleFill,
            borderRadius: BorderRadius.circular(14),
            border: Border.all(
                color: context.tcPalette.line.withValues(alpha: 0.65)),
          ),
          child: stackActions
              ? Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    summary,
                    const SizedBox(height: 10),
                    actions,
                  ],
                )
              : Row(
                  children: [
                    Expanded(child: summary),
                    const SizedBox(width: 12),
                    actions,
                  ],
                ),
        );
      },
    );
  }
}

class _GSDCommandPanel extends StatelessWidget {
  const _GSDCommandPanel({
    required this.icon,
    required this.title,
    required this.description,
    required this.primaryLabel,
    required this.primaryCommand,
    required this.secondaryCommands,
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final IconData icon;
  final String title;
  final String description;
  final String primaryLabel;
  final String primaryCommand;
  final List<(String, String)> secondaryCommands;
  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _GSDSectionHeader(
          icon: icon,
          title: title,
          description: description,
        ),
        const SizedBox(height: 16),
        _GSDActionRow(
          primaryLabel: primaryLabel,
          onPrimary: () => onRunPrompt(primaryCommand),
          secondaryLabel: 'Insert command',
          onSecondary: () => onInsertPrompt(primaryCommand),
        ),
        const SizedBox(height: 14),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final command in secondaryCommands)
              _GSDCommandChip(
                label: command.$1,
                command: command.$2,
                onRunPrompt: onRunPrompt,
              ),
          ],
        ),
      ],
    );
  }
}

class _GSDProgressPanel extends StatelessWidget {
  const _GSDProgressPanel({
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    return _GSDCommandPanel(
      icon: Icons.fact_check_outlined,
      title: 'Continue building this product',
      description:
          'Check the current GSD state, review the roadmap, and continue the active build session.',
      primaryLabel: 'Check progress',
      primaryCommand: gsdProductBuilderPrompt('progress'),
      secondaryCommands: [
        ('Review roadmap', gsdProductBuilderPrompt('roadmap')),
        ('Start build', gsdProductBuilderPrompt('build')),
        ('Continue build', gsdProductBuilderPrompt('continue')),
        ('Complete phase', gsdProductBuilderPrompt('complete')),
      ],
      onRunPrompt: onRunPrompt,
      onInsertPrompt: onInsertPrompt,
    );
  }
}

class _GSDAdvancedCommandPanel extends StatelessWidget {
  const _GSDAdvancedCommandPanel({
    required this.onRunPrompt,
    required this.onInsertPrompt,
  });

  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final commands = [
      ('Advanced /gsd', gsdProductBuilderPrompt('advanced')),
      ('Review roadmap', gsdProductBuilderPrompt('roadmap')),
      ('Begin phase 1', gsdProductBuilderPrompt('phase')),
      ('Start autonomous build', gsdProductBuilderPrompt('build')),
      ('Continue build', gsdProductBuilderPrompt('continue')),
      ('Complete phase', gsdProductBuilderPrompt('complete')),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _GSDSectionHeader(
          icon: Icons.terminal,
          title: 'Advanced commands',
          description:
              'Use raw workflow commands when you want direct control. Click a command to run it, or insert it from the command tooltip chips elsewhere.',
        ),
        const SizedBox(height: 16),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final command in commands)
              _GSDCommandChip(
                label: command.$1,
                command: command.$2,
                onRunPrompt: onRunPrompt,
              ),
          ],
        ),
        const SizedBox(height: 12),
        _GSDInlineButton(
          label: 'Insert blank /gsd',
          icon: Icons.edit_note_outlined,
          onTap: () => onInsertPrompt(gsdProductBuilderPrompt('advanced')),
        ),
      ],
    );
  }
}

class _GSDSectionHeader extends StatelessWidget {
  const _GSDSectionHeader({
    required this.icon,
    required this.title,
    required this.description,
  });

  final IconData icon;
  final String title;
  final String description;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(icon, color: context.tcPalette.text, size: 20),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  color: context.tcPalette.text,
                  fontSize: 16,
                  fontWeight: tcAppFontWeight,
                ),
              ),
              const SizedBox(height: 5),
              Text(
                description,
                style: TextStyle(
                  color: context.tcPalette.muted,
                  fontSize: 12,
                  height: 1.35,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _GSDChoiceChip extends StatelessWidget {
  const _GSDChoiceChip({
    required this.selected,
    required this.icon,
    required this.label,
    required this.onTap,
  });

  final bool selected;
  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(999),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        decoration: BoxDecoration(
          color: selected
              ? context.tcPalette.selectedFill
              : context.tcPalette.subtleFill,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected
                ? context.tcPalette.selectedBorder
                : context.tcPalette.line.withValues(alpha: 0.55),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon,
                size: 15,
                color: selected
                    ? context.tcPalette.text
                    : context.tcPalette.muted),
            const SizedBox(width: 7),
            Text(
              label,
              style: TextStyle(
                color:
                    selected ? context.tcPalette.text : context.tcPalette.muted,
                fontSize: 12,
                fontWeight: tcAppFontWeight,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDTextField extends StatelessWidget {
  const _GSDTextField({
    required this.controller,
    required this.label,
    required this.hint,
    required this.minLines,
    required this.maxLines,
    required this.onChanged,
  });

  final TextEditingController controller;
  final String label;
  final String hint;
  final int minLines;
  final int maxLines;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context) {
    return TextField(
      controller: controller,
      minLines: minLines,
      maxLines: maxLines,
      style:
          TextStyle(color: context.tcPalette.text, fontSize: 13, height: 1.35),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: TextStyle(color: context.tcPalette.muted, fontSize: 12),
        hintText: hint,
        hintStyle:
            TextStyle(color: context.tcPalette.toolRunningText, fontSize: 12),
        filled: true,
        fillColor: context.tcPalette.subtleFill,
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide:
              BorderSide(color: context.tcPalette.line.withValues(alpha: 0.55)),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide:
              BorderSide(color: context.tcPalette.line.withValues(alpha: 0.55)),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: BorderSide(color: context.tcPalette.selectedBorder),
        ),
      ),
      onChanged: onChanged,
    );
  }
}

class _GSDDepthCard extends StatelessWidget {
  const _GSDDepthCard({
    required this.depth,
    required this.selected,
    required this.onTap,
  });

  final GsdBuildDepth depth;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        width: 250,
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: selected
              ? context.tcPalette.selectedFill
              : context.tcPalette.subtleFill,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(
            color: selected
                ? context.tcPalette.selectedBorder
                : context.tcPalette.line.withValues(alpha: 0.55),
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  selected ? Icons.radio_button_checked : Icons.circle_outlined,
                  size: 16,
                  color: selected
                      ? context.tcPalette.text
                      : context.tcPalette.muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    gsdBuildDepthLabel(depth),
                    style:
                        TextStyle(color: context.tcPalette.text, fontSize: 13),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              gsdBuildDepthDescription(depth),
              style: TextStyle(
                color: context.tcPalette.muted,
                fontSize: 11,
                height: 1.35,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDPlanningChecklist extends StatelessWidget {
  const _GSDPlanningChecklist({required this.command});

  final String command;

  @override
  Widget build(BuildContext context) {
    const rows = [
      (Icons.psychology_outlined, 'Understanding your idea'),
      (Icons.description_outlined, 'Writing product summary'),
      (Icons.checklist_outlined, 'Creating requirements and use cases'),
      (Icons.route_outlined, 'Designing roadmap'),
      (Icons.playlist_add_check_outlined, 'Preparing first build step'),
    ];
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: context.tcPalette.subtleFill,
        borderRadius: BorderRadius.circular(18),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.65)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Creating your product plan will run these steps',
            style: TextStyle(color: context.tcPalette.text, fontSize: 13),
          ),
          const SizedBox(height: 12),
          for (final row in rows)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Row(
                children: [
                  Icon(row.$1, size: 16, color: tcGreen),
                  const SizedBox(width: 9),
                  Expanded(
                    child: Text(
                      row.$2,
                      style: TextStyle(
                          color: context.tcPalette.muted, fontSize: 12),
                    ),
                  ),
                ],
              ),
            ),
          const SizedBox(height: 6),
          Text(
            command,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(
              color: Color(0xff6f7787),
              fontSize: 11,
              fontFamily: 'monospace',
            ),
          ),
        ],
      ),
    );
  }
}

class _GSDActionRow extends StatelessWidget {
  const _GSDActionRow({
    required this.primaryLabel,
    required this.onPrimary,
    required this.secondaryLabel,
    required this.onSecondary,
  });

  final String primaryLabel;
  final VoidCallback onPrimary;
  final String secondaryLabel;
  final VoidCallback onSecondary;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      spacing: 10,
      runSpacing: 10,
      children: [
        _GSDInlineButton(
          label: primaryLabel,
          icon: Icons.arrow_forward,
          primary: true,
          onTap: onPrimary,
        ),
        _GSDInlineButton(
          label: secondaryLabel,
          icon: Icons.edit_note_outlined,
          onTap: onSecondary,
        ),
      ],
    );
  }
}

class _GSDInlineButton extends StatelessWidget {
  const _GSDInlineButton({
    required this.label,
    required this.icon,
    required this.onTap,
    this.primary = false,
  });

  final String label;
  final IconData icon;
  final VoidCallback onTap;
  final bool primary;

  @override
  Widget build(BuildContext context) {
    return TextButton.icon(
      onPressed: onTap,
      icon: Icon(icon, size: 16),
      label: Text(label),
      style: TextButton.styleFrom(
        foregroundColor:
            primary ? context.tcPalette.inverseText : context.tcPalette.text,
        backgroundColor: primary
            ? context.tcPalette.neutralActive
            : context.tcPalette.subtleFill,
        side: BorderSide(
          color: primary
              ? context.tcPalette.neutralSelectedBorder
              : context.tcPalette.line.withValues(alpha: 0.65),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 10),
        textStyle: const TextStyle(fontSize: 12, fontWeight: tcAppFontWeight),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
      ),
    );
  }
}

class _GSDAdvancedDetails extends StatelessWidget {
  const _GSDAdvancedDetails({
    required this.open,
    required this.command,
    required this.paths,
    required this.onToggle,
  });

  final bool open;
  final String command;
  final List<String> paths;
  final VoidCallback onToggle;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const SizedBox(height: 10),
        TextButton.icon(
          onPressed: onToggle,
          icon: Icon(
            open ? Icons.expand_less : Icons.expand_more,
            size: 16,
            color: context.tcPalette.muted,
          ),
          label: const Text('Advanced details'),
          style: TextButton.styleFrom(
            foregroundColor: context.tcPalette.muted,
            textStyle: const TextStyle(fontSize: 12),
            padding: EdgeInsets.zero,
          ),
        ),
        AnimatedCrossFade(
          firstChild: const SizedBox.shrink(),
          secondChild: Container(
            width: double.infinity,
            margin: const EdgeInsets.only(top: 8),
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: context.tcPalette.subtleFill,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(
                  color: context.tcPalette.line.withValues(alpha: 0.65)),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'Command',
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
                const SizedBox(height: 5),
                SelectableText(
                  command,
                  style: TextStyle(
                    color: context.tcPalette.text,
                    fontSize: 11,
                    fontFamily: 'monospace',
                  ),
                ),
                const SizedBox(height: 12),
                Text(
                  'Planning files',
                  style:
                      TextStyle(color: context.tcPalette.muted, fontSize: 11),
                ),
                const SizedBox(height: 5),
                for (final path in paths)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 3),
                    child: SelectableText(
                      path,
                      style: const TextStyle(
                        color: Color(0xffd8dee9),
                        fontSize: 11,
                        fontFamily: 'monospace',
                      ),
                    ),
                  ),
              ],
            ),
          ),
          crossFadeState:
              open ? CrossFadeState.showSecond : CrossFadeState.showFirst,
          duration: const Duration(milliseconds: 160),
        ),
      ],
    );
  }
}

class _GSDWorkflowRail extends StatelessWidget {
  const _GSDWorkflowRail();

  @override
  Widget build(BuildContext context) {
    const steps = [
      ('1', 'Plan', 'Capture idea and constraints'),
      ('2', 'Roadmap', 'Turn docs into phases'),
      ('3', 'Build', 'Run the next phase'),
      ('4', 'Ship', 'Review and complete'),
    ];
    return Wrap(
      spacing: 10,
      runSpacing: 10,
      children: [
        for (final step in steps)
          Container(
            width: 186,
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
            decoration: BoxDecoration(
              color: context.tcPalette.subtleFill,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(
                  color: context.tcPalette.line.withValues(alpha: 0.65)),
            ),
            child: Row(
              children: [
                Container(
                  width: 24,
                  height: 24,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: context.tcPalette.selectedFill,
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Text(
                    step.$1,
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 11,
                      fontWeight: tcAppStrongFontWeight,
                    ),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        step.$2,
                        style: TextStyle(
                            color: context.tcPalette.text, fontSize: 12),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        step.$3,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                            color: context.tcPalette.muted, fontSize: 10),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class _GSDPlanPromptPanel extends StatelessWidget {
  const _GSDPlanPromptPanel({
    required this.workspacePath,
    required this.onInsertPrompt,
  });

  final String workspacePath;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    final presets = gsdProductBuilderPresetBriefs();
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: context.tcPalette.subtleFill,
        borderRadius: BorderRadius.circular(18),
        border:
            Border.all(color: context.tcPalette.line.withValues(alpha: 0.65)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(Icons.edit_note_outlined,
                  size: 18, color: context.tcPalette.text),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  'Start with a stronger product brief',
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: context.tcPalette.text, fontSize: 13),
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            'Pick a preset, then edit the inserted command in the composer with your product idea, users, must-have features, and constraints.',
            style: TextStyle(
                color: context.tcPalette.muted, fontSize: 12, height: 1.35),
          ),
          const SizedBox(height: 14),
          Wrap(
            spacing: 10,
            runSpacing: 10,
            children: [
              for (final brief in presets)
                _GSDPresetBriefChip(
                  brief: brief,
                  workspacePath: workspacePath,
                  onTap: () => onInsertPrompt(gsdNewProductCommand(
                    idea: brief,
                    productType: GsdProductType.notSure,
                    depth: GsdBuildDepth.mvp,
                    workspacePath: workspacePath,
                  )),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _GSDPresetBriefChip extends StatelessWidget {
  const _GSDPresetBriefChip({
    required this.brief,
    required this.workspacePath,
    required this.onTap,
  });

  final String brief;
  final String workspacePath;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return ActionChip(
      avatar: Icon(Icons.auto_awesome_outlined,
          size: 15, color: context.tcPalette.text),
      label: SizedBox(
        width: 240,
        child: Text(
          brief,
          maxLines: 2,
          overflow: TextOverflow.ellipsis,
        ),
      ),
      tooltip: gsdNewProductCommand(
        idea: brief,
        productType: GsdProductType.notSure,
        depth: GsdBuildDepth.mvp,
        workspacePath: workspacePath,
      ),
      backgroundColor: context.tcPalette.subtleFill,
      side: BorderSide(color: context.tcPalette.line.withValues(alpha: 0.55)),
      labelStyle:
          TextStyle(color: context.tcPalette.text, fontSize: 11, height: 1.25),
      onPressed: onTap,
    );
  }
}

class _GSDActionCard extends StatelessWidget {
  const _GSDActionCard({
    required this.icon,
    required this.title,
    required this.description,
    required this.onTap,
    this.width = 392,
    this.dense = false,
  });

  final IconData icon;
  final String title;
  final String description;
  final VoidCallback onTap;
  final double width;
  final bool dense;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(16),
      onTap: onTap,
      child: Container(
        width: width,
        padding: EdgeInsets.all(dense ? 13 : 16),
        decoration: BoxDecoration(
          color: context.tcPalette.subtleFill,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(
            color: context.tcPalette.line.withValues(alpha: 0.55),
          ),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, size: dense ? 18 : 20, color: context.tcPalette.text),
            SizedBox(width: dense ? 10 : 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style:
                        TextStyle(color: context.tcPalette.text, fontSize: 13),
                  ),
                  const SizedBox(height: 5),
                  Text(
                    description,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 12,
                      height: 1.35,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 10),
            Icon(Icons.arrow_forward, size: 16, color: context.tcPalette.muted),
          ],
        ),
      ),
    );
  }
}

class _GSDCommandChip extends StatelessWidget {
  const _GSDCommandChip({
    required this.label,
    required this.command,
    required this.onRunPrompt,
  });

  final String label;
  final String command;
  final ValueChanged<String> onRunPrompt;

  @override
  Widget build(BuildContext context) {
    return ActionChip(
      avatar: Icon(Icons.terminal, size: 15, color: context.tcPalette.text),
      label: Text(label),
      tooltip: 'Run $command',
      backgroundColor: context.tcPalette.subtleFill,
      side: BorderSide(color: context.tcPalette.line.withValues(alpha: 0.55)),
      labelStyle: TextStyle(color: context.tcPalette.text, fontSize: 12),
      onPressed: () => onRunPrompt(command),
    );
  }
}
