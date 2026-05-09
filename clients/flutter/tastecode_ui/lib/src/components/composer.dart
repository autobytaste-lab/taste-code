// Extracted from main.dart to keep UI components and runtime models maintainable.
part of '../../main.dart';

class _ComposerQuickActions extends StatelessWidget {
  const _ComposerQuickActions({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = [
      ('plan', 'Make a short implementation plan for the current task.'),
      ('review', 'Review current changes and list risks before commit.'),
      ('test', 'Run the most relevant tests for the current change.'),
      ('gsd', '/gsd next'),
    ];
    return Align(
      alignment: Alignment.centerLeft,
      child: Wrap(
        spacing: 10,
        runSpacing: 4,
        children: [
          for (final action in actions)
            InkWell(
              borderRadius: BorderRadius.circular(6),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
                child: Text(
                  action.$1,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 11,
                    fontWeight: FontWeight.w400,
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

class _ComposerContextProgress extends StatelessWidget {
  const _ComposerContextProgress({required this.contextWindow});

  final RuntimeContext? contextWindow;

  @override
  Widget build(BuildContext context) {
    final used = contextWindow?.used ?? 0;
    final max = contextWindow?.max ?? 0;
    final overLimit = contextWindow?.overLimit ?? false;
    if (max <= 0) {
      return const SizedBox.shrink();
    }
    final pct = contextProgressPercent(used: used, max: max);
    final percent = (pct * 100).round();
    final color = pct >= 0.92
        ? _red
        : pct >= 0.75
            ? _yellow
            : _green;
    return Tooltip(
      message:
          'Context window: ${formatContextUsage(used: used, max: max, overLimit: overLimit)} used of ${formatContextTokens(max)}',
      child: SizedBox(
        width: 28,
        height: 28,
        child: Stack(
          alignment: Alignment.center,
          children: [
            SizedBox(
              width: 28,
              height: 28,
              child: CircularProgressIndicator(
                value: pct,
                strokeWidth: 3,
                backgroundColor: const Color(0x303b4352),
                valueColor: AlwaysStoppedAnimation(color),
              ),
            ),
            Text(
              '$percent',
              style: TextStyle(
                color: color,
                fontSize: 8,
                fontWeight: FontWeight.w400,
                height: 1,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _GSDProductBuilderLanding extends StatefulWidget {
  const _GSDProductBuilderLanding({
    required this.projectName,
    required this.workspacePath,
    required this.projectRoot,
    required this.onInsertPrompt,
    required this.onRunPrompt,
  });

  final String projectName;
  final String workspacePath;
  final FileEntry? projectRoot;
  final ValueChanged<String> onInsertPrompt;
  final Future<void> Function(String) onRunPrompt;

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
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(24),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(24),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0x222f3548), Color(0x16151923)],
        ),
        border: Border.all(color: const Color(0x333b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _GSDProductBuilderHeader(projectName: widget.projectName),
          const SizedBox(height: 22),
          const _GSDWorkflowRail(),
          const SizedBox(height: 18),
          _GSDPlanningStatusStrip(
            files: planningFiles,
            onReviewRoadmap: () => _run(gsdProductBuilderPrompt('roadmap')),
            onCheckProgress: () => _run(gsdProductBuilderPrompt('progress')),
          ),
          const SizedBox(height: 22),
          _GSDModeTabs(
            mode: _mode,
            onChanged: _setMode,
          ),
          const SizedBox(height: 18),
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
        const Text(
          'What are you building?',
          style: TextStyle(color: _text, fontSize: 13),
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
        const Text(
          'How should TasteCode plan this?',
          style: TextStyle(color: _text, fontSize: 13),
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

class _SuperpowerWorkflowLanding extends StatefulWidget {
  const _SuperpowerWorkflowLanding({
    required this.projectName,
    required this.bootstrapped,
    required this.onRunPrompt,
  });

  final String projectName;
  final bool bootstrapped;
  final Future<void> Function(String prompt, {String? displayText}) onRunPrompt;

  @override
  State<_SuperpowerWorkflowLanding> createState() =>
      _SuperpowerWorkflowLandingState();
}

class _SuperpowerWorkflowLandingState
    extends State<_SuperpowerWorkflowLanding> {
  final _taskController = TextEditingController();

  @override
  void dispose() {
    _taskController.dispose();
    super.dispose();
  }

  String get _taskContext => _taskController.text.trim();

  void _run(String command, String displayText) {
    unawaited(widget.onRunPrompt(command, displayText: displayText));
  }

  @override
  Widget build(BuildContext context) {
    final project =
        widget.projectName.trim().isEmpty ? 'this project' : widget.projectName;
    final workflows = [
      (
        Icons.lightbulb_outline,
        'Brainstorm',
        'Clarify intent, options, constraints, and design before edits.',
        'brainstorming',
      ),
      (
        Icons.checklist_outlined,
        'Plan',
        'Turn an approved design into small implementation tasks.',
        'writing-plans',
      ),
      (
        Icons.science_outlined,
        'TDD',
        'Write the failing test first, then implement the smallest fix.',
        'test-driven-development',
      ),
      (
        Icons.bug_report_outlined,
        'Debug',
        'Reproduce, trace, and prove root cause before changing code.',
        'systematic-debugging',
      ),
      (
        Icons.rate_review_outlined,
        'Review',
        'Request focused code review before work rolls forward.',
        'requesting-code-review',
      ),
      (
        Icons.done_all_outlined,
        'Finish',
        'Verify, choose merge/PR/keep/discard, and close the branch cleanly.',
        'finishing-a-development-branch',
      ),
    ];
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(24),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(24),
        gradient: const LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [Color(0x241f2f46), Color(0x16151923)],
        ),
        border: Border.all(color: const Color(0x333b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _SuperpowerHeader(projectName: project),
          const SizedBox(height: 18),
          _SuperpowerBootstrapStrip(
            bootstrapped: widget.bootstrapped,
          ),
          const SizedBox(height: 18),
          _GSDTextField(
            controller: _taskController,
            label: 'Task context',
            hint:
                'Example: Add OAuth login, debug failing checkout tests, or plan a dashboard refactor',
            minLines: 2,
            maxLines: 4,
            onChanged: (_) => setState(() {}),
          ),
          const SizedBox(height: 18),
          Wrap(
            spacing: 12,
            runSpacing: 12,
            children: [
              for (final workflow in workflows)
                _SuperpowerWorkflowCard(
                  icon: workflow.$1,
                  title: workflow.$2,
                  description: workflow.$3,
                  command: superpowerRunPrompt(workflow.$4, _taskContext),
                  displayText: _superpowerWorkflowDisplay(
                    workflow.$2,
                    _taskContext,
                  ),
                  onRun: _run,
                ),
            ],
          ),
          const SizedBox(height: 18),
          const _SuperpowerProcessRail(),
        ],
      ),
    );
  }
}

class _SuperpowerHeader extends StatelessWidget {
  const _SuperpowerHeader({required this.projectName});

  final String projectName;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: const Color(0x1ff0d35a),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: const Color(0x44f0d35a)),
          ),
          child: const Icon(Icons.bolt_outlined, color: _yellow),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Superpower Mode',
                style: TextStyle(
                  color: _text,
                  fontSize: 24,
                  fontWeight: FontWeight.w400,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Run Superpowers workflows for $projectName with automatic bootstrap.',
                style: const TextStyle(color: _muted, fontSize: 13),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

class _SuperpowerBootstrapStrip extends StatelessWidget {
  const _SuperpowerBootstrapStrip({
    required this.bootstrapped,
  });

  final bool bootstrapped;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Row(
        children: [
          Icon(
            bootstrapped ? Icons.check_circle_outline : Icons.bolt_outlined,
            color: bootstrapped ? _green : _yellow,
            size: 18,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  bootstrapped
                      ? 'Superpowers bootstrap loaded for this chat'
                      : 'Send any task and Superpower guidance starts automatically',
                  style: const TextStyle(color: _text, fontSize: 12),
                ),
                const SizedBox(height: 3),
                const Text(
                  'The assistant will choose brainstorming, planning, TDD, debugging, review, or finish workflows before acting.',
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: _muted, fontSize: 11, height: 1.3),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

String _superpowerWorkflowDisplay(String title, String context) {
  final trimmed = context.trim();
  if (trimmed.isEmpty) {
    return 'Start $title workflow';
  }
  return '$title: $trimmed';
}

class _SuperpowerWorkflowCard extends StatelessWidget {
  const _SuperpowerWorkflowCard({
    required this.icon,
    required this.title,
    required this.description,
    required this.command,
    required this.displayText,
    required this.onRun,
  });

  final IconData icon;
  final String title;
  final String description;
  final String command;
  final String displayText;
  final void Function(String command, String displayText) onRun;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 260,
      padding: const EdgeInsets.all(15),
      decoration: BoxDecoration(
        color: const Color(0x11242b3a),
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: const Color(0x263b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(icon, size: 20, color: _yellow),
              const SizedBox(width: 9),
              Expanded(
                child: Text(
                  title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _text, fontSize: 13),
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Text(
            description,
            maxLines: 3,
            overflow: TextOverflow.ellipsis,
            style: const TextStyle(color: _muted, fontSize: 12, height: 1.35),
          ),
          const SizedBox(height: 12),
          Align(
            alignment: Alignment.centerLeft,
            child: _GSDInlineButton(
              label: 'Start',
              icon: Icons.arrow_forward,
              primary: true,
              onTap: () => onRun(command, displayText),
            ),
          ),
        ],
      ),
    );
  }
}

class _SuperpowerProcessRail extends StatelessWidget {
  const _SuperpowerProcessRail();

  @override
  Widget build(BuildContext context) {
    const steps = [
      ('1', 'Bootstrap', 'Select the right skill'),
      ('2', 'Gate', 'Ask or plan before edits'),
      ('3', 'Execute', 'Use TDD or debugging discipline'),
      ('4', 'Verify', 'Review and prove completion'),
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
              color: const Color(0x0f0b0e14),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: const Color(0x223b4352)),
            ),
            child: Row(
              children: [
                Container(
                  width: 24,
                  height: 24,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: const Color(0x1ff0d35a),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Text(
                    step.$1,
                    style: const TextStyle(
                      color: _yellow,
                      fontSize: 11,
                      fontWeight: FontWeight.w600,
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
                        style: const TextStyle(color: _text, fontSize: 12),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        step.$3,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 10),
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

class _SuperpowerTurnGuide extends StatelessWidget {
  const _SuperpowerTurnGuide({
    required this.assistantText,
    required this.onRunPrompt,
  });

  final String assistantText;
  final Future<void> Function(String prompt, {String? displayText}) onRunPrompt;

  @override
  Widget build(BuildContext context) {
    final actions = superpowerTurnGuideActions(assistantText);
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(bottom: 18),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: const Color(0x10191923),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0x2f3b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              const Icon(Icons.bolt_outlined, size: 17, color: _yellow),
              const SizedBox(width: 9),
              const Expanded(
                child: Text(
                  'Superpower guide',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: _text, fontSize: 13),
                ),
              ),
              Text(
                'next step',
                style: TextStyle(
                  color: _yellow.withValues(alpha: 0.82),
                  fontSize: 11,
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          const Text(
            'Choose what happens next. TasteCode will send the right Superpower workflow for you.',
            style: TextStyle(color: _muted, fontSize: 11, height: 1.35),
          ),
          const SizedBox(height: 12),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final action in actions)
                _SuperpowerGuideButton(
                  action: action,
                  onRunPrompt: onRunPrompt,
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class _SuperpowerGuideButton extends StatelessWidget {
  const _SuperpowerGuideButton({
    required this.action,
    required this.onRunPrompt,
  });

  final SuperpowerGuideAction action;
  final Future<void> Function(String prompt, {String? displayText}) onRunPrompt;

  @override
  Widget build(BuildContext context) {
    final primary = action.id == 'continue';
    return Tooltip(
      message: action.description,
      child: InkWell(
        borderRadius: BorderRadius.circular(10),
        onTap: () => unawaited(
          onRunPrompt(action.prompt, displayText: action.displayText),
        ),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 160),
          constraints: const BoxConstraints(maxWidth: 230),
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
          decoration: BoxDecoration(
            color: primary ? const Color(0x22f0d35a) : const Color(0x11242b3a),
            borderRadius: BorderRadius.circular(10),
            border: Border.all(
              color:
                  primary ? const Color(0x55f0d35a) : const Color(0x263b4352),
            ),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                _superpowerGuideIcon(action.id),
                size: 16,
                color: primary ? _yellow : _muted,
              ),
              const SizedBox(width: 7),
              Flexible(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      action.title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        color: primary ? _text : _terminalText,
                        fontSize: 12,
                      ),
                    ),
                    Text(
                      action.description,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        color: _muted,
                        fontSize: 10,
                        height: 1.2,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

IconData _superpowerGuideIcon(String id) {
  switch (id) {
    case 'plan':
      return Icons.checklist_outlined;
    case 'tdd':
      return Icons.science_outlined;
    case 'debug':
      return Icons.bug_report_outlined;
    case 'review':
      return Icons.rate_review_outlined;
    case 'finish':
      return Icons.done_all_outlined;
    case 'brainstorm':
      return Icons.lightbulb_outline;
    default:
      return Icons.arrow_forward;
  }
}

class _GSDProductBuilderHeader extends StatelessWidget {
  const _GSDProductBuilderHeader({required this.projectName});

  final String projectName;

  @override
  Widget build(BuildContext context) {
    final project =
        projectName.trim().isEmpty ? 'current workspace' : projectName.trim();
    return Row(
      children: [
        Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: const Color(0x1ff0d35a),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: const Color(0x44f0d35a)),
          ),
          child: const Icon(Icons.route_outlined, color: _yellow),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Product Builder',
                style: TextStyle(
                  color: _text,
                  fontSize: 24,
                  fontWeight: FontWeight.w400,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Plan, build, and review $project with GSD.',
                style: const TextStyle(color: _muted, fontSize: 13),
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
  });

  final GsdProductBuilderMode mode;
  final ValueChanged<GsdProductBuilderMode> onChanged;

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
        duration: const Duration(milliseconds: 160),
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        decoration: BoxDecoration(
          color: selected ? const Color(0x1ff0d35a) : Colors.transparent,
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected ? const Color(0x55f0d35a) : const Color(0x223b4352),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _yellow : _muted),
            const SizedBox(width: 7),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontSize: 12,
                fontWeight: FontWeight.w400,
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
  });

  final String workspacePath;
  final ValueChanged<GsdProductBuilderMode> onSelect;
  final ValueChanged<String> onRunPrompt;
  final ValueChanged<String> onInsertPrompt;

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
        Wrap(
          spacing: 12,
          runSpacing: 12,
          children: [
            for (final action in actions)
              _GSDActionCard(
                icon: action.$1,
                title: action.$2,
                description: action.$3,
                onTap: () => onSelect(action.$4),
              ),
          ],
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
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Row(
            children: [
              Icon(Icons.route_outlined, size: 18, color: _yellow),
              SizedBox(width: 8),
              Text(
                'Product roadmap preview',
                style: TextStyle(color: _text, fontSize: 13),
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
              color: ready ? const Color(0x1ff0d35a) : const Color(0x143b4352),
              borderRadius: BorderRadius.circular(8),
            ),
            child: Text(
              '${step.number}',
              style: TextStyle(
                color: ready ? _yellow : _muted,
                fontSize: 11,
                fontWeight: FontWeight.w400,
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
                        style: const TextStyle(color: _text, fontSize: 12),
                      ),
                    ),
                    Text(
                      gsdStepStatusLabel(step.status),
                      style: TextStyle(
                        color: ready ? _yellow : _muted,
                        fontSize: 11,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 2),
                Text(
                  step.description,
                  style: const TextStyle(
                    color: _muted,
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
  });

  final List<GsdPlanningFileStatus> files;
  final VoidCallback onReviewRoadmap;
  final VoidCallback onCheckProgress;

  @override
  Widget build(BuildContext context) {
    final found = files.where((file) => file.exists).length;
    final hasRoadmap =
        files.any((file) => file.name == 'ROADMAP.md' && file.exists);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Row(
        children: [
          Icon(
            found > 0
                ? Icons.folder_copy_outlined
                : Icons.create_new_folder_outlined,
            color: found > 0 ? _green : _muted,
            size: 18,
          ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  found > 0
                      ? '$found/${files.length} planning files found'
                      : 'No product roadmap found in this workspace yet.',
                  style: const TextStyle(color: _text, fontSize: 12),
                ),
                const SizedBox(height: 3),
                Text(
                  found > 0
                      ? files
                          .where((file) => file.exists)
                          .map((file) => file.path)
                          .join(' · ')
                      : 'Create a plan or explore the project to initialize .planning.',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
          ),
          const SizedBox(width: 12),
          if (hasRoadmap)
            _GSDInlineButton(
              label: 'Review',
              icon: Icons.fact_check_outlined,
              onTap: onReviewRoadmap,
            ),
          const SizedBox(width: 8),
          _GSDInlineButton(
            label: 'Progress',
            icon: Icons.timeline_outlined,
            onTap: onCheckProgress,
          ),
        ],
      ),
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
                onInsertPrompt: onRunPrompt,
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
                onInsertPrompt: onRunPrompt,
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
        Icon(icon, color: _yellow, size: 20),
        const SizedBox(width: 10),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: const TextStyle(
                  color: _text,
                  fontSize: 16,
                  fontWeight: FontWeight.w400,
                ),
              ),
              const SizedBox(height: 5),
              Text(
                description,
                style: const TextStyle(
                  color: _muted,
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
          color: selected ? const Color(0x1ff0d35a) : const Color(0x0f0b0e14),
          borderRadius: BorderRadius.circular(999),
          border: Border.all(
            color: selected ? const Color(0x55f0d35a) : const Color(0x263b4352),
          ),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 15, color: selected ? _yellow : _muted),
            const SizedBox(width: 7),
            Text(
              label,
              style: TextStyle(
                color: selected ? _text : _muted,
                fontSize: 12,
                fontWeight: FontWeight.w400,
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
      style: const TextStyle(color: _text, fontSize: 13, height: 1.35),
      decoration: InputDecoration(
        labelText: label,
        labelStyle: const TextStyle(color: _muted, fontSize: 12),
        hintText: hint,
        hintStyle: const TextStyle(color: Color(0xff6f7787), fontSize: 12),
        filled: true,
        fillColor: const Color(0x140b0e14),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0x263b4352)),
        ),
        enabledBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0x263b4352)),
        ),
        focusedBorder: OutlineInputBorder(
          borderRadius: BorderRadius.circular(14),
          borderSide: const BorderSide(color: Color(0x66f0d35a)),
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
          color: selected ? const Color(0x1af0d35a) : const Color(0x0f0b0e14),
          borderRadius: BorderRadius.circular(14),
          border: Border.all(
            color: selected ? const Color(0x66f0d35a) : const Color(0x263b4352),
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
                  color: selected ? _yellow : _muted,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    gsdBuildDepthLabel(depth),
                    style: const TextStyle(color: _text, fontSize: 13),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              gsdBuildDepthDescription(depth),
              style: const TextStyle(
                color: _muted,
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
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'Creating your product plan will run these steps',
            style: TextStyle(color: _text, fontSize: 13),
          ),
          const SizedBox(height: 12),
          for (final row in rows)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Row(
                children: [
                  Icon(row.$1, size: 16, color: _green),
                  const SizedBox(width: 9),
                  Expanded(
                    child: Text(
                      row.$2,
                      style: const TextStyle(color: _muted, fontSize: 12),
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
        foregroundColor: primary ? _appBackground : _text,
        backgroundColor: primary ? _yellow : const Color(0x11242b3a),
        side: BorderSide(
          color: primary ? const Color(0x88f0d35a) : const Color(0x263b4352),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 10),
        textStyle: const TextStyle(fontSize: 12, fontWeight: FontWeight.w400),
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
            color: _muted,
          ),
          label: const Text('Advanced details'),
          style: TextButton.styleFrom(
            foregroundColor: _muted,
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
              color: const Color(0x0f0b0e14),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: const Color(0x223b4352)),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text(
                  'Command',
                  style: TextStyle(color: _muted, fontSize: 11),
                ),
                const SizedBox(height: 5),
                SelectableText(
                  command,
                  style: const TextStyle(
                    color: _text,
                    fontSize: 11,
                    fontFamily: 'monospace',
                  ),
                ),
                const SizedBox(height: 12),
                const Text(
                  'Planning files',
                  style: TextStyle(color: _muted, fontSize: 11),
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
              color: const Color(0x0f0b0e14),
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: const Color(0x223b4352)),
            ),
            child: Row(
              children: [
                Container(
                  width: 24,
                  height: 24,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    color: const Color(0x1ff0d35a),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Text(
                    step.$1,
                    style: const TextStyle(
                      color: _yellow,
                      fontSize: 11,
                      fontWeight: FontWeight.w600,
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
                        style: const TextStyle(color: _text, fontSize: 12),
                      ),
                      const SizedBox(height: 2),
                      Text(
                        step.$3,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(color: _muted, fontSize: 10),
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
        color: const Color(0x0f0b0e14),
        borderRadius: BorderRadius.circular(18),
        border: Border.all(color: const Color(0x223b4352)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Row(
            children: [
              Icon(Icons.edit_note_outlined, size: 18, color: _yellow),
              SizedBox(width: 8),
              Text(
                'Start with a stronger product brief',
                style: TextStyle(color: _text, fontSize: 13),
              ),
            ],
          ),
          const SizedBox(height: 6),
          const Text(
            'Pick a preset, then edit the inserted command in the composer with your product idea, users, must-have features, and constraints.',
            style: TextStyle(color: _muted, fontSize: 12, height: 1.35),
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
      avatar: const Icon(Icons.auto_awesome_outlined, size: 15, color: _yellow),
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
      backgroundColor: const Color(0x11242b3a),
      side: const BorderSide(color: Color(0x263b4352)),
      labelStyle: const TextStyle(color: _text, fontSize: 11, height: 1.25),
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
  });

  final IconData icon;
  final String title;
  final String description;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(16),
      onTap: onTap,
      child: Container(
        width: 392,
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: const Color(0x11242b3a),
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: const Color(0x263b4352)),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Icon(icon, size: 20, color: _yellow),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: const TextStyle(color: _text, fontSize: 13),
                  ),
                  const SizedBox(height: 5),
                  Text(
                    description,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 12,
                      height: 1.35,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(width: 10),
            const Icon(Icons.arrow_forward, size: 16, color: _muted),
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
    required this.onInsertPrompt,
  });

  final String label;
  final String command;
  final ValueChanged<String> onInsertPrompt;

  @override
  Widget build(BuildContext context) {
    return ActionChip(
      avatar: const Icon(Icons.terminal, size: 15, color: _yellow),
      label: Text(label),
      tooltip: command,
      backgroundColor: const Color(0x11242b3a),
      side: const BorderSide(color: Color(0x263b4352)),
      labelStyle: const TextStyle(color: _text, fontSize: 12),
      onPressed: () => onInsertPrompt(command),
    );
  }
}

class _NewChatWelcomeBanner extends StatefulWidget {
  const _NewChatWelcomeBanner({required this.projectName});

  final String projectName;

  @override
  State<_NewChatWelcomeBanner> createState() => _NewChatWelcomeBannerState();
}

class _NewChatWelcomeBannerState extends State<_NewChatWelcomeBanner>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final int _questionIndex;

  @override
  void initState() {
    super.initState();
    _questionIndex = math.Random().nextInt(3);
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2200),
    )..repeat(reverse: true);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final question = newChatWelcomeQuestion(
      projectName: widget.projectName,
      index: _questionIndex,
    );
    return LayoutBuilder(
      builder: (context, constraints) {
        final availableWidth = constraints.maxWidth.isFinite
            ? constraints.maxWidth
            : MediaQuery.sizeOf(context).width;
        final textWidth = math.min(620.0, availableWidth);
        final fontSize = newChatWelcomeFontSize(
          width: textWidth,
          text: question,
        );
        return AnimatedBuilder(
          animation: _controller,
          builder: (context, _) {
            final t = _controller.value;
            final gradientBegin = Alignment(-1.0 + t * 0.7, -0.25);
            final gradientEnd = Alignment(0.45 + t * 0.7, 0.28);
            return Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text(
                  'New chat',
                  style: TextStyle(
                    color: _muted,
                    fontSize: 12,
                    fontWeight: FontWeight.w400,
                  ),
                ),
                const SizedBox(height: 8),
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 620),
                  child: ShaderMask(
                    blendMode: BlendMode.srcIn,
                    shaderCallback: (bounds) {
                      return LinearGradient(
                        begin: gradientBegin,
                        end: gradientEnd,
                        colors: const [
                          Color(0xffd8dee9),
                          Colors.white,
                          Color(0xfff7f9fc),
                          Color(0xffcfd7e6),
                        ],
                        stops: const [0, 0.36, 0.68, 1],
                      ).createShader(bounds);
                    },
                    child: Text(
                      question,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      textAlign: TextAlign.center,
                      style: TextStyle(
                        color: Colors.white,
                        fontSize: fontSize,
                        fontWeight: FontWeight.w600,
                        letterSpacing: 0,
                        height: 1.12,
                      ),
                    ),
                  ),
                ),
              ],
            );
          },
        );
      },
    );
  }
}

String newChatWelcomeQuestion({
  required String projectName,
  required int index,
}) {
  final project =
      projectName.trim().isEmpty ? 'this project' : projectName.trim();
  final questions = [
    'How can I help you today?',
    'How are you today?',
    'What should I build with $project?',
  ];
  return questions[index.abs() % questions.length];
}

double newChatWelcomeFontSize({
  required double width,
  required String text,
}) {
  var size = 26.0;
  if (width < 560) {
    size = 24.0;
  }
  if (width < 420 || text.length > 48) {
    size = 22.0;
  }
  if (width < 340 || text.length > 64) {
    size = 20.0;
  }
  return size;
}

class _NewChatGuide extends StatelessWidget {
  const _NewChatGuide({required this.onInsertPrompt});

  final ValueChanged<String> onInsertPrompt;

  static const _actions = [
    _NewChatGuideAction(
      icon: Icons.travel_explore,
      title: 'Explore codebase',
      description: 'Map structure and entry points',
      prompt: '/gsd explore',
    ),
    _NewChatGuideAction(
      icon: Icons.route_outlined,
      title: 'Plan next work',
      description: 'Load the current roadmap step',
      prompt: '/gsd next',
    ),
    _NewChatGuideAction(
      icon: Icons.fact_check_outlined,
      title: 'Review changes',
      description: 'Check risks and changed files',
      prompt: 'Review current changes and list risks before commit.',
    ),
    _NewChatGuideAction(
      icon: Icons.bug_report_outlined,
      title: 'Debug issue',
      description: 'Investigate a bug from symptoms',
      prompt: '/gsd debug ',
    ),
  ];

  @override
  Widget build(BuildContext context) {
    return Wrap(
      alignment: WrapAlignment.center,
      spacing: 10,
      runSpacing: 10,
      children: [
        for (final action in _actions)
          _NewChatGuideChip(
            action: action,
            onTap: () => onInsertPrompt(action.prompt),
          ),
      ],
    );
  }
}

class _NewChatGuideChip extends StatelessWidget {
  const _NewChatGuideChip({
    required this.action,
    required this.onTap,
  });

  final _NewChatGuideAction action;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onTap,
      child: Container(
        width: 198,
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 10),
        decoration: BoxDecoration(
          color: const Color(0x10ffffff),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: const Color(0x223b4352)),
        ),
        child: Row(
          children: [
            Icon(action.icon, color: _yellow, size: 18),
            const SizedBox(width: 9),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  Text(
                    action.title,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 12,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    action.description,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _muted,
                      fontSize: 11,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _NewChatGuideAction {
  const _NewChatGuideAction({
    required this.icon,
    required this.title,
    required this.description,
    required this.prompt,
  });

  final IconData icon;
  final String title;
  final String description;
  final String prompt;
}

class _Composer extends StatelessWidget {
  const _Composer({
    required this.controller,
    required this.focusNode,
    required this.busy,
    required this.session,
    required this.gitStatus,
    required this.permissionMode,
    required this.contextWindow,
    required this.status,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.todos,
    required this.attachments,
    required this.queuedInputs,
    required this.dropActive,
    required this.mobileLayout,
    this.padding = const EdgeInsets.fromLTRB(28, 8, 28, 20),
    required this.onInsertQuickPrompt,
    required this.onPickAttachments,
    required this.onFilesDropped,
    required this.onRemoveAttachment,
    required this.onRemoveQueuedInput,
    required this.onDropActiveChanged,
    required this.onSelectPermissionMode,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool busy;
  final RuntimeSession? session;
  final RuntimeGitStatus? gitStatus;
  final String permissionMode;
  final RuntimeContext? contextWindow;
  final String status;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final List<TodoListItem> todos;
  final List<ChatAttachment> attachments;
  final List<QueuedChatInput> queuedInputs;
  final bool dropActive;
  final bool mobileLayout;
  final EdgeInsetsGeometry padding;
  final ValueChanged<String> onInsertQuickPrompt;
  final VoidCallback onPickAttachments;
  final ValueChanged<List<XFile>> onFilesDropped;
  final ValueChanged<ChatAttachment> onRemoveAttachment;
  final ValueChanged<QueuedChatInput> onRemoveQueuedInput;
  final ValueChanged<bool> onDropActiveChanged;
  final ValueChanged<String> onSelectPermissionMode;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final composerBorder = dropActive ? _yellow : _line;
    if (mobileLayout) {
      return _buildMobileComposer(context, composerBorder);
    }
    final composer = Container(
      color: _surface,
      padding: padding,
      child: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 850),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (queuedInputs.isNotEmpty) ...[
                _QueuedInputPopup(
                  queuedInputs: queuedInputs,
                  onRemove: onRemoveQueuedInput,
                ),
                const SizedBox(height: 8),
              ],
              if (todos.isNotEmpty) ...[
                _TodoPopup(todos: todos),
                const SizedBox(height: 8),
              ],
              DecoratedBox(
                decoration: BoxDecoration(
                  color: _surface,
                  borderRadius: BorderRadius.circular(18),
                  border: Border.all(
                    color: composerBorder,
                    width: dropActive ? 1.6 : 1,
                  ),
                  boxShadow: const [
                    BoxShadow(
                      color: Color(0x66000000),
                      blurRadius: 22,
                      offset: Offset(0, 10),
                    ),
                  ],
                ),
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(14, 10, 12, 10),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      if (attachments.isNotEmpty) ...[
                        _AttachmentStrip(
                          attachments: attachments,
                          onRemove: onRemoveAttachment,
                        ),
                        const SizedBox(height: 8),
                      ] else if (dropActive) ...[
                        const _DropHint(),
                        const SizedBox(height: 8),
                      ],
                      _ComposerTextInput(
                        controller: controller,
                        focusNode: focusNode,
                        mobileLayout: false,
                        onSubmit: onSubmit,
                      ),
                      const SizedBox(height: 10),
                      _ComposerQuickActions(
                        onInsertQuickPrompt: onInsertQuickPrompt,
                      ),
                      const SizedBox(height: 8),
                      _ComposerFooter(
                        busy: busy,
                        attachments: attachments,
                        permissionMode: permissionMode,
                        contextWindow: contextWindow,
                        onPickAttachments: onPickAttachments,
                        onSelectPermissionMode: onSelectPermissionMode,
                        onStopTurn: onStopTurn,
                        onSubmit: onSubmit,
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 5),
              _ComposerMetaLine(
                session: session,
                gitStatus: gitStatus,
                providerChoices: providerChoices,
                modelChoices: modelChoices,
                providerLoading: providerLoading,
                modelLoading: modelLoading,
                providerError: providerError,
                modelError: modelError,
                status: status,
                onSelectProvider: onSelectProvider,
                onSelectModel: onSelectModel,
                onCheckoutBranch: onCheckoutBranch,
              ),
            ],
          ),
        ),
      ),
    );
    return DropTarget(
      onDragEntered: (_) => onDropActiveChanged(true),
      onDragExited: (_) => onDropActiveChanged(false),
      onDragDone: (details) {
        onDropActiveChanged(false);
        onFilesDropped(details.files);
      },
      child: composer,
    );
  }

  Widget _buildMobileComposer(BuildContext context, Color composerBorder) {
    final bottomInset = MediaQuery.viewInsetsOf(context).bottom;
    final hasContextProgress = (contextWindow?.max ?? 0) > 0;
    return Container(
      color: _surface,
      padding: padding,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (queuedInputs.isNotEmpty) ...[
            _QueuedInputPopup(
              queuedInputs: queuedInputs,
              onRemove: onRemoveQueuedInput,
            ),
            const SizedBox(height: 6),
          ],
          if (todos.isNotEmpty && bottomInset == 0) ...[
            _TodoPopup(todos: todos),
            const SizedBox(height: 6),
          ],
          DecoratedBox(
            decoration: BoxDecoration(
              color: _surface,
              borderRadius: BorderRadius.circular(20),
              border: Border.all(color: composerBorder),
              boxShadow: const [
                BoxShadow(
                  color: Color(0x66000000),
                  blurRadius: 18,
                  offset: Offset(0, 8),
                ),
              ],
            ),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(8, 8, 8, 8),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (attachments.isNotEmpty) ...[
                    _AttachmentStrip(
                      attachments: attachments,
                      onRemove: onRemoveAttachment,
                    ),
                    const SizedBox(height: 6),
                  ],
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      _MobileComposerIconButton(
                        tooltip: busy
                            ? 'Attach to next queued message'
                            : 'Attach image or file',
                        icon: Icons.add,
                        selected: attachments.isNotEmpty,
                        onTap: onPickAttachments,
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: DecoratedBox(
                          decoration: BoxDecoration(
                            color: const Color(0x1a0b0e14),
                            borderRadius: BorderRadius.circular(16),
                            border: Border.all(color: const Color(0x223b4352)),
                          ),
                          child: Padding(
                            padding: const EdgeInsets.symmetric(
                              horizontal: 12,
                              vertical: 2,
                            ),
                            child: _ComposerTextInput(
                              controller: controller,
                              focusNode: focusNode,
                              mobileLayout: true,
                              onSubmit: onSubmit,
                            ),
                          ),
                        ),
                      ),
                      const SizedBox(width: 6),
                      if (busy)
                        _MobileComposerIconButton(
                          tooltip: 'Stop current turn',
                          icon: Icons.stop_rounded,
                          selected: true,
                          selectedColor: _red,
                          selectedBackground: const Color(0x22ff6b8a),
                          onTap: onStopTurn,
                        )
                      else if (hasContextProgress)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 6),
                          child: _ComposerContextProgress(
                            contextWindow: contextWindow,
                          ),
                        ),
                      const SizedBox(width: 6),
                      _MobileComposerSendButton(
                        busy: busy,
                        onSubmit: onSubmit,
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      Expanded(
                        child: _MobileQuickActionScroller(
                          onInsertQuickPrompt: onInsertQuickPrompt,
                        ),
                      ),
                      const SizedBox(width: 8),
                      _PermissionModeMenu(
                        value: permissionMode,
                        onSelected: onSelectPermissionMode,
                        compact: true,
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          if (bottomInset == 0) ...[
            const SizedBox(height: 4),
            _ComposerMetaLine(
              session: session,
              gitStatus: gitStatus,
              providerChoices: providerChoices,
              modelChoices: modelChoices,
              providerLoading: providerLoading,
              modelLoading: modelLoading,
              providerError: providerError,
              modelError: modelError,
              status: status,
              onSelectProvider: onSelectProvider,
              onSelectModel: onSelectModel,
              onCheckoutBranch: onCheckoutBranch,
            ),
          ],
        ],
      ),
    );
  }
}

class _ComposerTextInput extends StatelessWidget {
  const _ComposerTextInput({
    required this.controller,
    required this.focusNode,
    required this.mobileLayout,
    required this.onSubmit,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final bool mobileLayout;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    return Shortcuts(
      shortcuts: const <ShortcutActivator, Intent>{
        SingleActivator(LogicalKeyboardKey.enter, meta: true): ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, control: true):
            ActivateIntent(),
        SingleActivator(LogicalKeyboardKey.enter, shift: true):
            ActivateIntent(),
      },
      child: Actions(
        actions: <Type, Action<Intent>>{
          ActivateIntent: CallbackAction<Intent>(
            onInvoke: (_) {
              onSubmit();
              return null;
            },
          ),
        },
        child: TextField(
          controller: controller,
          focusNode: focusNode,
          minLines: 1,
          maxLines: mobileLayout ? 4 : 5,
          keyboardType: TextInputType.multiline,
          textInputAction:
              mobileLayout ? TextInputAction.send : TextInputAction.newline,
          decoration: InputDecoration(
            hintText: mobileLayout
                ? 'Ask TasteCode'
                : 'Ask for follow-up changes or drop files',
            hintStyle: const TextStyle(color: _muted),
            border: InputBorder.none,
            isDense: true,
            contentPadding: EdgeInsets.symmetric(
              vertical: mobileLayout ? 9 : 0,
            ),
          ),
          onSubmitted: (_) => onSubmit(),
          onChanged: (value) {
            if (!mobileLayout || !value.endsWith('\n')) {
              return;
            }
            final next = value.replaceFirst(RegExp(r'\n+$'), '');
            controller.value = TextEditingValue(
              text: next,
              selection: TextSelection.collapsed(offset: next.length),
            );
            onSubmit();
          },
        ),
      ),
    );
  }
}

class _MobileQuickActionScroller extends StatelessWidget {
  const _MobileQuickActionScroller({required this.onInsertQuickPrompt});

  final ValueChanged<String> onInsertQuickPrompt;

  @override
  Widget build(BuildContext context) {
    const actions = [
      ('Plan', 'Make a short implementation plan for the current task.'),
      ('Review', 'Review current changes and list risks before commit.'),
      ('Test', 'Run the most relevant tests for the current change.'),
      ('GSD', '/gsd next'),
    ];
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(
        children: [
          for (final action in actions) ...[
            InkWell(
              borderRadius: BorderRadius.circular(999),
              onTap: () => onInsertQuickPrompt(action.$2),
              child: Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
                decoration: BoxDecoration(
                  color: const Color(0x14000000),
                  borderRadius: BorderRadius.circular(999),
                  border: Border.all(color: const Color(0x223b4352)),
                ),
                child: Text(
                  action.$1,
                  style: const TextStyle(
                    color: _muted,
                    fontSize: 11,
                    fontWeight: FontWeight.w400,
                  ),
                ),
              ),
            ),
            const SizedBox(width: 6),
          ],
        ],
      ),
    );
  }
}

class _MobileComposerIconButton extends StatelessWidget {
  const _MobileComposerIconButton({
    required this.tooltip,
    required this.icon,
    required this.onTap,
    this.selected = false,
    this.selectedColor = _yellow,
    this.selectedBackground = const Color(0x22f0d35a),
  });

  final String tooltip;
  final IconData icon;
  final VoidCallback onTap;
  final bool selected;
  final Color selectedColor;
  final Color selectedBackground;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tooltip,
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onTap,
        child: Container(
          width: 42,
          height: 42,
          decoration: BoxDecoration(
            color: selected ? selectedBackground : const Color(0x10ffffff),
            shape: BoxShape.circle,
            border: Border.all(
              color: selected ? selectedColor.withValues(alpha: 0.45) : _line,
            ),
          ),
          child: Icon(
            icon,
            color: selected ? selectedColor : _muted,
            size: 20,
          ),
        ),
      ),
    );
  }
}

class _MobileComposerSendButton extends StatelessWidget {
  const _MobileComposerSendButton({
    required this.busy,
    required this.onSubmit,
  });

  final bool busy;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: onSubmit,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 44,
          height: 44,
          decoration: BoxDecoration(
            color: busy ? _blue : _yellow,
            shape: BoxShape.circle,
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 21,
            color: const Color(0xff171c28),
          ),
        ),
      ),
    );
  }
}

class _ComposerFooter extends StatelessWidget {
  const _ComposerFooter({
    required this.busy,
    required this.attachments,
    required this.permissionMode,
    required this.contextWindow,
    required this.onPickAttachments,
    required this.onSelectPermissionMode,
    required this.onStopTurn,
    required this.onSubmit,
  });

  final bool busy;
  final List<ChatAttachment> attachments;
  final String permissionMode;
  final RuntimeContext? contextWindow;
  final VoidCallback onPickAttachments;
  final ValueChanged<String> onSelectPermissionMode;
  final VoidCallback onStopTurn;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) {
    final leftGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.start,
      children: [
        _attachButton(),
        _PermissionModeMenu(
          value: permissionMode,
          onSelected: onSelectPermissionMode,
        ),
      ],
    );
    final rightGroup = _ComposerFooterGroup(
      alignment: WrapAlignment.end,
      children: [
        if (attachments.isNotEmpty) _attachmentCount(),
        if ((contextWindow?.max ?? 0) > 0)
          _ComposerContextProgress(contextWindow: contextWindow),
        if (busy) _stopButton(),
        _sendButton(),
      ],
    );

    return LayoutBuilder(
      builder: (context, constraints) {
        if (constraints.maxWidth < 620) {
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Align(alignment: Alignment.centerLeft, child: leftGroup),
              const SizedBox(height: 8),
              Align(alignment: Alignment.centerRight, child: rightGroup),
            ],
          );
        }
        return Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: leftGroup,
              ),
            ),
            const SizedBox(width: 24),
            Flexible(
              fit: FlexFit.loose,
              child: Align(
                alignment: Alignment.centerRight,
                child: rightGroup,
              ),
            ),
          ],
        );
      },
    );
  }

  Widget _attachButton() {
    return Tooltip(
      message: busy
          ? 'Attach image or file to the next queued message'
          : 'Attach image or file',
      child: InkWell(
        borderRadius: BorderRadius.circular(999),
        onTap: onPickAttachments,
        child: Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: attachments.isNotEmpty
                ? const Color(0x22f0d35a)
                : const Color(0x10ffffff),
            shape: BoxShape.circle,
            border: Border.all(
              color: attachments.isNotEmpty
                  ? const Color(0x77f0d35a)
                  : const Color(0x223b4352),
            ),
          ),
          child: const Icon(
            Icons.attach_file,
            color: _muted,
            size: 18,
          ),
        ),
      ),
    );
  }

  Widget _attachmentCount() {
    return Text(
      '${attachments.length} files',
      style: const TextStyle(
        color: _muted,
        fontSize: 12,
        fontWeight: FontWeight.w400,
      ),
    );
  }

  Widget _stopButton() {
    return Tooltip(
      message: 'Stop current turn',
      child: InkWell(
        onTap: onStopTurn,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            color: const Color(0x22ff6b8a),
            shape: BoxShape.circle,
            border: Border.all(
              color: const Color(0x66ff6b8a),
            ),
          ),
          child: const Icon(
            Icons.stop_rounded,
            size: 18,
            color: _red,
          ),
        ),
      ),
    );
  }

  Widget _sendButton() {
    return Tooltip(
      message: busy ? 'Queue message' : 'Send',
      child: InkWell(
        onTap: onSubmit,
        borderRadius: BorderRadius.circular(999),
        child: Container(
          width: 34,
          height: 34,
          decoration: BoxDecoration(
            color: busy ? const Color(0xff7dd3fc) : _yellow,
            shape: BoxShape.circle,
          ),
          child: Icon(
            busy ? Icons.playlist_add : Icons.arrow_upward,
            size: 18,
            color: const Color(0xff171c28),
          ),
        ),
      ),
    );
  }
}

class _ComposerMetaLine extends StatelessWidget {
  const _ComposerMetaLine({
    required this.session,
    required this.gitStatus,
    required this.providerChoices,
    required this.modelChoices,
    required this.providerLoading,
    required this.modelLoading,
    required this.providerError,
    required this.modelError,
    required this.status,
    required this.onSelectProvider,
    required this.onSelectModel,
    required this.onCheckoutBranch,
  });

  final RuntimeSession? session;
  final RuntimeGitStatus? gitStatus;
  final List<RuntimeProviderChoice> providerChoices;
  final List<String> modelChoices;
  final bool providerLoading;
  final bool modelLoading;
  final String providerError;
  final String modelError;
  final String status;
  final ValueChanged<RuntimeProviderChoice> onSelectProvider;
  final ValueChanged<String> onSelectModel;
  final ValueChanged<String> onCheckoutBranch;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: Padding(
        padding: const EdgeInsets.only(left: 2),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            children: [
              _ComposerGitBranch(
                status: gitStatus,
                onSelected: onCheckoutBranch,
              ),
              const SizedBox(width: 6),
              _ComposerProviderMenu(
                session: session,
                choices: providerChoices,
                loading: providerLoading,
                error: providerError,
                fallback: status,
                onSelected: onSelectProvider,
              ),
              const SizedBox(width: 6),
              _ComposerModelMenu(
                session: session,
                choices: providerChoices,
                modelChoices: modelChoices,
                loading: providerLoading || modelLoading,
                error: modelError,
                onSelected: onSelectModel,
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _ComposerFooterGroup extends StatelessWidget {
  const _ComposerFooterGroup({
    required this.children,
    required this.alignment,
  });

  final List<Widget> children;
  final WrapAlignment alignment;

  @override
  Widget build(BuildContext context) {
    return Wrap(
      alignment: alignment,
      crossAxisAlignment: WrapCrossAlignment.center,
      spacing: 12,
      runSpacing: 8,
      children: children,
    );
  }
}

class _PermissionModeMenu extends StatelessWidget {
  const _PermissionModeMenu({
    required this.value,
    required this.onSelected,
    this.compact = false,
  });

  final String value;
  final ValueChanged<String> onSelected;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final normalized = normalizePermissionMode(value);
    final color = permissionModeColor(normalized);
    return PopupMenuButton<String>(
      tooltip: 'Permission mode',
      color: _surface,
      onSelected: onSelected,
      itemBuilder: (context) => permissionModeOptions.map((mode) {
        final selected = normalized == mode;
        final optionColor = permissionModeColor(mode);
        return PopupMenuItem<String>(
          value: mode,
          child: Row(
            children: [
              Icon(permissionModeIcon(mode), color: optionColor, size: 18),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(
                      permissionModeLabel(mode),
                      style: const TextStyle(
                        color: _text,
                        fontSize: 13,
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                    Text(
                      permissionModeDescription(mode),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(color: _muted, fontSize: 11),
                    ),
                  ],
                ),
              ),
              if (selected) Icon(Icons.check, color: optionColor, size: 16),
            ],
          ),
        );
      }).toList(),
      child: compact
          ? Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(
                color:
                    Color.alphaBlend(color.withValues(alpha: 0.10), _surface),
                shape: BoxShape.circle,
                border: Border.all(color: color.withValues(alpha: 0.35)),
              ),
              child:
                  Icon(permissionModeIcon(normalized), color: color, size: 17),
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(permissionModeIcon(normalized), color: color, size: 16),
                const SizedBox(width: 5),
                Text(
                  permissionModeLabel(normalized),
                  style: TextStyle(
                    color: color,
                    fontWeight: FontWeight.w400,
                    fontSize: 12,
                  ),
                ),
                Icon(Icons.expand_more, color: color, size: 16),
              ],
            ),
    );
  }
}

class _ComposerGitBranch extends StatelessWidget {
  const _ComposerGitBranch({
    required this.status,
    required this.onSelected,
  });

  final RuntimeGitStatus? status;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerGitBranchLabel(status);
    final available = label != 'no git';
    final branches = composerBranchChoices(status);
    final child = _ComposerMetaPill(
      label: 'Branch',
      value: label,
      icon: Icons.call_split,
      color: available ? _yellow : _toolRunningText,
      valueColor: available ? _text : _toolRunningText,
      chevron: branches.isNotEmpty,
    );
    if (branches.isEmpty) {
      return Tooltip(
        message: available ? 'GitHub branch' : 'Git workspace unavailable',
        child: child,
      );
    }
    return Tooltip(
      message: 'Switch Git branch',
      child: PopupMenuButton<String>(
        tooltip: 'Switch Git branch',
        color: _surface,
        onSelected: onSelected,
        itemBuilder: (context) => [
          for (final branch in branches)
            PopupMenuItem<String>(
              value: branch.name,
              enabled: !branch.current,
              child: Row(
                children: [
                  Icon(
                    branch.current ? Icons.radio_button_checked : Icons.circle,
                    size: branch.current ? 17 : 8,
                    color: branch.current
                        ? _yellow
                        : (branch.remote ? _muted : _text),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          branch.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: branch.current
                                ? _yellow
                                : (branch.remote ? _muted : _text),
                            fontSize: 13,
                            fontWeight: FontWeight.w400,
                          ),
                        ),
                        if (branch.subject.trim().isNotEmpty ||
                            branch.upstream.trim().isNotEmpty)
                          Text(
                            [
                              if (branch.remote) 'remote',
                              if (branch.upstream.trim().isNotEmpty)
                                branch.upstream.trim(),
                              if (branch.subject.trim().isNotEmpty)
                                branch.subject.trim(),
                            ].join(' · '),
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: _muted,
                              fontSize: 11,
                            ),
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
        ],
        child: child,
      ),
    );
  }
}

class _ComposerMetaPill extends StatelessWidget {
  const _ComposerMetaPill({
    required this.label,
    required this.value,
    required this.icon,
    required this.color,
    this.valueColor = _text,
    this.loading = false,
    this.error = false,
    this.chevron = false,
  });

  final String label;
  final String value;
  final IconData icon;
  final Color color;
  final Color valueColor;
  final bool loading;
  final bool error;
  final bool chevron;

  @override
  Widget build(BuildContext context) {
    final borderColor = error
        ? const Color(0x44ff6b8a)
        : color == _toolRunningText
            ? const Color(0x183b4352)
            : color.withValues(alpha: 0.18);
    final backgroundColor = error
        ? const Color(0x0cff6b8a)
        : color == _toolRunningText
            ? Colors.transparent
            : color.withValues(alpha: 0.035);
    return Container(
      height: 24,
      constraints: const BoxConstraints(maxWidth: 210),
      padding: const EdgeInsets.symmetric(horizontal: 7),
      decoration: BoxDecoration(
        color: backgroundColor,
        borderRadius: BorderRadius.circular(7),
        border: Border.all(color: borderColor),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            loading ? Icons.sync : icon,
            size: 12,
            color: error
                ? _red
                : loading
                    ? _yellow
                    : color,
          ),
          const SizedBox(width: 5),
          Text(
            label,
            style: const TextStyle(
              color: _muted,
              fontSize: 9,
              fontWeight: FontWeight.w400,
            ),
          ),
          const SizedBox(width: 5),
          Flexible(
            child: Text(
              value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                color: error ? _red : valueColor,
                fontSize: 11,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
          if (chevron) ...[
            const SizedBox(width: 2),
            Icon(
              Icons.expand_more,
              color: error ? _red : _muted,
              size: 13,
            ),
          ],
        ],
      ),
    );
  }
}

class _ComposerProviderMenu extends StatelessWidget {
  const _ComposerProviderMenu({
    required this.session,
    required this.choices,
    required this.loading,
    required this.error,
    required this.fallback,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final List<RuntimeProviderChoice> choices;
  final bool loading;
  final String error;
  final String fallback;
  final ValueChanged<RuntimeProviderChoice> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerProviderLabel(session, fallback);
    final menuChoices = choices
        .where((choice) => choice.id.trim().isNotEmpty)
        .toList(growable: false);
    final tooltip = error.trim().isEmpty
        ? 'Switch LLM provider'
        : 'Provider list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Provider',
      value: label,
      icon: Icons.hub_outlined,
      color: _blue,
      valueColor: _text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: menuChoices.isNotEmpty,
    );
    if (menuChoices.isEmpty) {
      return Tooltip(message: tooltip, child: child);
    }
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _surface,
      enabled: !loading,
      onSelected: (id) {
        final choice = menuChoices.firstWhere(
          (choice) => choice.id == id,
          orElse: () => menuChoices.first,
        );
        onSelected(choice);
      },
      itemBuilder: (context) => [
        for (final choice in menuChoices)
          PopupMenuItem<String>(
            value: choice.id,
            enabled: choice.available || choice.canReauthorizeOAuth,
            child: Row(
              children: [
                Icon(
                  choice.active ? Icons.radio_button_checked : Icons.circle,
                  size: choice.active ? 17 : 8,
                  color: choice.active
                      ? _yellow
                      : (choice.available || choice.canReauthorizeOAuth
                          ? _muted
                          : _toolRunningText),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        choice.displayName,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available || choice.canReauthorizeOAuth
                              ? _text
                              : _toolRunningText,
                          fontSize: 13,
                          fontWeight: FontWeight.w400,
                        ),
                      ),
                      Text(
                        choice.canReauthorizeOAuth
                            ? 'reauthorize ChatGPT OAuth'
                            : choice.summary,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          color: choice.available || choice.canReauthorizeOAuth
                              ? _muted
                              : _toolRunningText,
                          fontSize: 11,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
      child: child,
    );
  }
}

class _ComposerModelMenu extends StatelessWidget {
  const _ComposerModelMenu({
    required this.session,
    required this.choices,
    required this.modelChoices,
    required this.loading,
    required this.error,
    required this.onSelected,
  });

  final RuntimeSession? session;
  final List<RuntimeProviderChoice> choices;
  final List<String> modelChoices;
  final bool loading;
  final String error;
  final ValueChanged<String> onSelected;

  @override
  Widget build(BuildContext context) {
    final label = composerModelLabel(session);
    final models = composerModelChoices(session, choices, modelChoices);
    final tooltip =
        error.trim().isEmpty ? 'Switch model' : 'Model list failed: $error';
    final child = _ComposerMetaPill(
      label: 'Model',
      value: label,
      icon: Icons.memory_outlined,
      color: _green,
      valueColor: _text,
      loading: loading,
      error: error.trim().isNotEmpty,
      chevron: true,
    );
    return PopupMenuButton<String>(
      tooltip: tooltip,
      color: _surface,
      enabled: !loading,
      onSelected: (value) async {
        if (value == '__custom_model__') {
          final custom = await _askForModel(context, label);
          if (custom == null || custom.trim().isEmpty) {
            return;
          }
          onSelected(custom.trim());
          return;
        }
        onSelected(value);
      },
      itemBuilder: (context) => [
        for (final model in models)
          PopupMenuItem<String>(
            value: model,
            child: Row(
              children: [
                Icon(
                  model.trim() == (session?.model.trim() ?? '')
                      ? Icons.radio_button_checked
                      : Icons.circle,
                  size: model.trim() == (session?.model.trim() ?? '') ? 17 : 8,
                  color: model.trim() == (session?.model.trim() ?? '')
                      ? _yellow
                      : _muted,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    model,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      color: _text,
                      fontSize: 13,
                      fontWeight: FontWeight.w400,
                    ),
                  ),
                ),
              ],
            ),
          ),
        if (models.isNotEmpty) const PopupMenuDivider(),
        const PopupMenuItem<String>(
          value: '__custom_model__',
          child: Row(
            children: [
              Icon(Icons.edit_outlined, color: _muted, size: 17),
              SizedBox(width: 10),
              Text(
                'Custom model...',
                style: TextStyle(
                  color: _text,
                  fontSize: 13,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ],
          ),
        ),
      ],
      child: child,
    );
  }

  Future<String?> _askForModel(BuildContext context, String current) async {
    final controller = TextEditingController(
      text: current == 'model' ? '' : current,
    );
    try {
      return await showDialog<String>(
        context: context,
        builder: (context) {
          return AlertDialog(
            backgroundColor: _surface,
            title: const Text(
              'Model',
              style: TextStyle(color: _text),
            ),
            content: TextField(
              controller: controller,
              autofocus: true,
              decoration: const InputDecoration(
                hintText: 'model name',
                hintStyle: TextStyle(color: _muted),
              ),
              style: const TextStyle(color: _text),
              onSubmitted: (value) => Navigator.of(context).pop(value),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(context).pop(),
                child: const Text('Cancel'),
              ),
              FilledButton(
                onPressed: () =>
                    Navigator.of(context).pop(controller.text.trim()),
                child: const Text('Use'),
              ),
            ],
          );
        },
      );
    } finally {
      controller.dispose();
    }
  }
}

class _AttachmentStrip extends StatelessWidget {
  const _AttachmentStrip({
    required this.attachments,
    required this.onRemove,
  });

  final List<ChatAttachment> attachments;
  final ValueChanged<ChatAttachment> onRemove;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: [
            for (final attachment in attachments)
              _AttachmentChip(
                attachment: attachment,
                onRemove: () => onRemove(attachment),
              ),
          ],
        ),
      ),
    );
  }
}

class _AttachmentChip extends StatelessWidget {
  const _AttachmentChip({
    required this.attachment,
    required this.onRemove,
  });

  final ChatAttachment attachment;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final color = attachment.isImage ? _blue : _yellow;
    return Container(
      width: 190,
      margin: const EdgeInsets.only(right: 8),
      padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 7),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.11),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: color.withValues(alpha: 0.28)),
      ),
      child: Row(
        children: [
          Icon(
            attachment.isImage ? Icons.image_outlined : Icons.attach_file,
            color: color,
            size: 17,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  attachment.name,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: color,
                    fontSize: 12,
                    fontWeight: FontWeight.w400,
                  ),
                ),
                Text(
                  attachment.kind,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(color: _muted, fontSize: 10),
                ),
              ],
            ),
          ),
          IconButton(
            visualDensity: VisualDensity.compact,
            tooltip: 'Remove attachment',
            onPressed: onRemove,
            icon: const Icon(Icons.close, color: _muted, size: 15),
          ),
        ],
      ),
    );
  }
}

class _DropHint extends StatelessWidget {
  const _DropHint();

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: const Color(0x16f0d35a),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0x55f0d35a)),
      ),
      child: const Row(
        children: [
          Icon(Icons.upload_file, color: _yellow, size: 17),
          SizedBox(width: 8),
          Expanded(
            child: Text(
              'Drop images or files here',
              style: TextStyle(
                color: _yellow,
                fontSize: 12,
                fontWeight: FontWeight.w400,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _QueuedInputPopup extends StatelessWidget {
  const _QueuedInputPopup({
    required this.queuedInputs,
    required this.onRemove,
  });

  final List<QueuedChatInput> queuedInputs;
  final ValueChanged<QueuedChatInput> onRemove;

  @override
  Widget build(BuildContext context) {
    final visible = queuedInputs.take(5).toList();
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 210),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.playlist_add, size: 16, color: _muted),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Queued messages',
                    style: TextStyle(
                      color: _text,
                      fontWeight: FontWeight.w400,
                      fontSize: 12,
                    ),
                  ),
                ),
                Text(
                  '${queuedInputs.length}',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Flexible(
              child: ListView.builder(
                shrinkWrap: true,
                itemCount: visible.length,
                itemBuilder: (context, index) {
                  final item = visible[index];
                  return Padding(
                    padding: const EdgeInsets.only(bottom: 6),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        SizedBox(
                          width: 19,
                          height: 19,
                          child: Center(
                            child: Text(
                              '${index + 1}',
                              style: const TextStyle(
                                color: _muted,
                                fontSize: 10,
                                fontWeight: FontWeight.w400,
                              ),
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            item.preview,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              color: _text,
                              fontSize: 12,
                              height: 1.25,
                              fontWeight: FontWeight.w400,
                            ),
                          ),
                        ),
                        const SizedBox(width: 8),
                        if (item.attachments.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(top: 2, right: 4),
                            child: Text(
                              '${item.attachments.length} files',
                              style: const TextStyle(
                                color: _muted,
                                fontSize: 10,
                                fontWeight: FontWeight.w400,
                              ),
                            ),
                          ),
                        InkWell(
                          borderRadius: BorderRadius.circular(999),
                          onTap: () => onRemove(item),
                          child: const Padding(
                            padding: EdgeInsets.all(3),
                            child: Icon(Icons.close, color: _muted, size: 15),
                          ),
                        ),
                      ],
                    ),
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _TodoPopup extends StatefulWidget {
  const _TodoPopup({required this.todos});

  final List<TodoListItem> todos;

  @override
  State<_TodoPopup> createState() => _TodoPopupState();
}

class _TodoPopupState extends State<_TodoPopup> {
  late final ScrollController _scrollController;

  @override
  void initState() {
    super.initState();
    _scrollController = ScrollController();
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final progress = buildTodoProgress(widget.todos);
    final percent = (progress.percent * 100).round();
    final progressColor =
        progress.completed >= progress.total ? _green : _yellow;
    return ConstrainedBox(
      constraints: const BoxConstraints(maxHeight: 220),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 2, vertical: 4),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.task_alt, size: 16, color: _muted),
                const SizedBox(width: 8),
                const Expanded(
                  child: Text(
                    'Todos',
                    style: TextStyle(
                      color: _text,
                      fontWeight: FontWeight.w400,
                      fontSize: 12,
                    ),
                  ),
                ),
                Text(
                  '${progress.completed}/${progress.total} $percent%',
                  style: const TextStyle(color: _muted, fontSize: 11),
                ),
              ],
            ),
            const SizedBox(height: 8),
            ClipRRect(
              borderRadius: BorderRadius.circular(999),
              child: LinearProgressIndicator(
                minHeight: 5,
                value: progress.percent,
                backgroundColor: const Color(0x303b4352),
                valueColor: AlwaysStoppedAnimation(progressColor),
              ),
            ),
            const SizedBox(height: 8),
            Flexible(
              child: Scrollbar(
                controller: _scrollController,
                thumbVisibility: widget.todos.length > 6,
                child: ListView.builder(
                  controller: _scrollController,
                  primary: false,
                  shrinkWrap: true,
                  itemCount: widget.todos.length,
                  itemBuilder: (context, index) {
                    final todo = widget.todos[index];
                    final done = todo.status == TodoStatus.completed;
                    final active = todo.status == TodoStatus.inProgress;
                    final color = done
                        ? _green
                        : active
                            ? _yellow
                            : _muted;
                    final textColor = done ? _muted : _text;
                    return Padding(
                      padding: const EdgeInsets.only(bottom: 6),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Icon(
                            done
                                ? Icons.check_circle
                                : active
                                    ? Icons.radio_button_checked
                                    : Icons.radio_button_unchecked,
                            size: 15,
                            color: color,
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              todo.content,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                color: textColor,
                                fontSize: 12,
                                fontWeight:
                                    active ? FontWeight.w400 : FontWeight.w400,
                                decoration: done
                                    ? TextDecoration.lineThrough
                                    : TextDecoration.none,
                              ),
                            ),
                          ),
                        ],
                      ),
                    );
                  },
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
