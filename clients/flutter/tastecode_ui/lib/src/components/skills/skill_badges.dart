// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of '../../tastecode_ui.dart';

class SkillStackBadges extends StatelessWidget {
  const SkillStackBadges({
    super.key,
    required this.skills,
    this.onRemove,
    this.onMoveEarlier,
    this.onMoveLater,
  });

  final List<ActiveSkillRef> skills;
  final ValueChanged<ActiveSkillRef>? onRemove;
  final ValueChanged<ActiveSkillRef>? onMoveEarlier;
  final ValueChanged<ActiveSkillRef>? onMoveLater;

  @override
  Widget build(BuildContext context) {
    if (skills.isEmpty) {
      return const SizedBox.shrink();
    }
    return Wrap(
      spacing: 6,
      runSpacing: 6,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        for (var index = 0; index < skills.length; index++)
          InputChip(
            label: Text('@${skills[index].name}'),
            avatar: CircleAvatar(
              backgroundColor: context.tcPalette.text,
              child: Text(
                '${index + 1}',
                style: const TextStyle(
                  color: Colors.black,
                  fontSize: 10,
                  fontWeight: tcAppFontWeight,
                ),
              ),
            ),
            tooltip: skills[index].primary
                ? 'Primary ${skills[index].source} skill'
                : '${skills[index].source} skill',
            onDeleted: onRemove == null ? null : () => onRemove!(skills[index]),
          ),
      ],
    );
  }
}
