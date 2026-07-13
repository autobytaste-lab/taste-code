// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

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
        final textWidth = math.min(520.0, availableWidth);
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
            final welcomeGradientColors = context.tcPalette.darkPanels
                ? const [
                    Color(0xffd8dee9),
                    Colors.white,
                    Color(0xfff7f9fc),
                    Color(0xffcfd7e6),
                  ]
                : const [
                    Color(0xff374151),
                    Color(0xff111827),
                    Color(0xff4b5563),
                    Color(0xff374151),
                  ];
            return Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  'New chat',
                  style: TextStyle(
                    color: context.tcPalette.muted,
                    fontSize: 12,
                    fontWeight: tcAppFontWeight,
                  ),
                ),
                const SizedBox(height: 8),
                ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 520),
                  child: ShaderMask(
                    blendMode: BlendMode.srcIn,
                    shaderCallback: (bounds) {
                      return LinearGradient(
                        begin: gradientBegin,
                        end: gradientEnd,
                        colors: welcomeGradientColors,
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
                        fontWeight: tcAppStrongFontWeight,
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
    size = 22.0;
  }
  if (width < 420 || text.length > 48) {
    size = 20.0;
  }
  if (width < 300 || text.length > 64) {
    size = 18.0;
  }
  return size;
}

class _NewChatGuide extends StatelessWidget {
  const _NewChatGuide({required this.onInsertPrompt});

  final ValueChanged<String> onInsertPrompt;

  static const _actions = [
    _NewChatGuideAction(
      icon: Icons.fact_check_outlined,
      title: 'Review changes',
      description: 'Check risks and changed files',
      prompt: 'Review current changes and list risks before commit.',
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
          border:
              Border.all(color: context.tcPalette.line.withValues(alpha: 0.65)),
        ),
        child: Row(
          children: [
            Icon(action.icon, color: context.tcPalette.text, size: 18),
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
                    style: TextStyle(
                      color: context.tcPalette.text,
                      fontSize: 12,
                      fontWeight: tcAppFontWeight,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    action.description,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(
                      color: context.tcPalette.muted,
                      fontSize: 11,
                      fontWeight: tcAppFontWeight,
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
