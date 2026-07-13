// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'presentation_helpers.dart';

String toolTitle(RuntimeTool tool) {
  final name = simplifyToolName(tool.name);
  final meta = summarizeToolInput(tool.input);
  if (meta.isEmpty) {
    return name;
  }
  if (_looksLikePath(meta)) {
    final verb = switch (name) {
      'read' => 'read',
      'edit' => 'edit',
      'write' => 'write',
      'create' => 'create',
      _ => name,
    };
    return '$verb ${basenamePath(meta)}';
  }
  return name;
}

String displayToolName(String raw) {
  final trimmed = raw.trim();
  return trimmed.isEmpty ? 'tool' : trimmed;
}

bool _isTeamCreateTool(String raw) {
  final compact = raw.trim().toLowerCase().replaceAll(RegExp(r'[\s_-]+'), '');
  return compact == 'teamcreate';
}

String _teamCreateUserReport(Map<String, dynamic> outputMap) {
  final explicit =
      _firstKnownToolString(outputMap, const ['user_report', 'userReport']);
  if (explicit.trim().isNotEmpty) {
    return explicit.trim();
  }
  final agentCount = _firstKnownToolInt(outputMap, const [
    'agent_count',
    'agentCount',
    'launched_agent_count',
    'launchedAgentCount',
    'planned_agent_count',
    'plannedAgentCount',
  ]);
  final teamName =
      _firstKnownToolString(outputMap, const ['name', 'team_name', 'teamName'])
          .trim();
  final subject = teamName.isEmpty ? 'Team' : teamName;
  if (agentCount != null && agentCount > 0) {
    return '$subject started with $agentCount agent${agentCount == 1 ? '' : 's'}. You can monitor progress in the sidebar.';
  }
  if (outputMap.isNotEmpty) {
    return '$subject started. You can monitor progress in the sidebar.';
  }
  return '';
}

int? _firstKnownToolInt(Map<String, dynamic> map, List<String> keys) {
  for (final key in keys) {
    final value = _optionalInt(map[key]);
    if (value != null) {
      return value;
    }
  }
  for (final key in keys) {
    final value = _optionalInt(_findNestedToolValue(map, key));
    if (value != null) {
      return value;
    }
  }
  return null;
}

String simplifyToolName(String raw) {
  final name = raw.trim().toLowerCase();
  if (name.contains('todo') || name.contains('plan')) {
    return 'todo';
  }
  if (name.contains('edit') || name.contains('update')) {
    return 'edit';
  }
  if (name.contains('write')) {
    return 'write';
  }
  if (name.contains('create') && name.contains('file')) {
    return 'create';
  }
  if (name.contains('read') || name.contains('open')) {
    return 'read';
  }
  if (name == 'run' ||
      name.startsWith('run_') ||
      name.contains('terminal') ||
      name.contains('bash') ||
      name.contains('shell') ||
      name.contains('exec')) {
    return 'terminal';
  }
  if (name.contains('search') || name == 'rg') {
    return 'search';
  }
  return raw.trim().isEmpty ? 'tool' : raw.trim();
}

IconData toolIcon(String name, String input) {
  final raw = name.trim().toLowerCase();
  final compactInput = input.trim().toLowerCase();
  final simple = simplifyToolName(name);
  if (raw.contains('web') ||
      raw.contains('fetch') ||
      raw.contains('browser') ||
      raw.contains('http') ||
      compactInput.contains('"url"') ||
      compactInput.startsWith('http://') ||
      compactInput.startsWith('https://')) {
    return Icons.public;
  }
  if (raw.contains('git') || raw.contains('branch') || raw.contains('commit')) {
    return Icons.account_tree_outlined;
  }
  if (raw.contains('diff') || raw.contains('review')) {
    return Icons.difference_outlined;
  }
  if (raw.contains('video') || raw.contains('movie')) {
    return Icons.movie_outlined;
  }
  if (raw.contains('audio') ||
      raw.contains('voice') ||
      raw.contains('speech')) {
    return Icons.mic_none_outlined;
  }
  if (raw.contains('image') ||
      raw.contains('vision') ||
      raw.contains('photo')) {
    return Icons.image_outlined;
  }
  return switch (simple) {
    'edit' => Icons.edit_outlined,
    'write' => Icons.note_add_outlined,
    'create' => Icons.note_add_outlined,
    'read' => Icons.description_outlined,
    'terminal' => Icons.terminal,
    'search' => Icons.search,
    'todo' => Icons.task_alt,
    _ => Icons.extension_outlined,
  };
}

enum ArtifactOpenAction {
  browserTab,
  externalBrowser,
  finder,
  terminal,
  vscode,
  copyPath
}

class ArtifactFileLink {
  const ArtifactFileLink({
    required this.displayPath,
    required this.reviewPath,
    required this.absolutePath,
  });

  factory ArtifactFileLink.fromPath(String path, String workspacePath) {
    final reviewPath = artifactReviewPath(path, workspacePath);
    final displayPath = reviewPath.trim().isEmpty ? path.trim() : reviewPath;
    return ArtifactFileLink(
      displayPath: displayPath,
      reviewPath: reviewPath,
      absolutePath: artifactAbsolutePath(path, workspacePath),
    );
  }

  final String displayPath;
  final String reviewPath;
  final String absolutePath;
}

Future<void> showArtifactLinkMenu(
  BuildContext context,
  Offset position,
  ArtifactFileLink link,
  Future<void> Function(String path, ArtifactOpenAction action) onOpenArtifact,
) async {
  final selected = await showMenu<ArtifactOpenAction>(
    context: context,
    position: RelativeRect.fromLTRB(
      position.dx,
      position.dy,
      position.dx,
      position.dy,
    ),
    color: context.tcPalette.surface,
    items: [
      if (isBrowserPreviewablePath(link.reviewPath)) ...const [
        PopupMenuItem(
          value: ArtifactOpenAction.browserTab,
          child: ArtifactMenuRow(
            icon: Icons.web_asset_outlined,
            label: 'Open in browser tab',
          ),
        ),
        PopupMenuItem(
          value: ArtifactOpenAction.externalBrowser,
          child: ArtifactMenuRow(
            icon: Icons.open_in_browser,
            label: 'Open in external browser',
          ),
        ),
        PopupMenuDivider(),
      ],
      const PopupMenuItem(
        value: ArtifactOpenAction.finder,
        child: ArtifactMenuRow(
          icon: Icons.folder_open_outlined,
          label: 'Reveal in Finder',
        ),
      ),
      const PopupMenuItem(
        value: ArtifactOpenAction.terminal,
        child: ArtifactMenuRow(
          icon: Icons.terminal,
          label: 'Open in Terminal',
        ),
      ),
      const PopupMenuItem(
        value: ArtifactOpenAction.vscode,
        child: ArtifactMenuRow(
          icon: Icons.code,
          label: 'Open in VS Code',
        ),
      ),
      const PopupMenuDivider(),
      const PopupMenuItem(
        value: ArtifactOpenAction.copyPath,
        child: ArtifactMenuRow(
          icon: Icons.copy,
          label: 'Copy path',
        ),
      ),
    ],
  );
  if (selected == null) {
    return;
  }
  await onOpenArtifact(link.reviewPath, selected);
}

class ArtifactMenuRow extends StatelessWidget {
  const ArtifactMenuRow({
    super.key,
    required this.icon,
    required this.label,
  });

  final IconData icon;
  final String label;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        Icon(icon, size: 16, color: context.tcPalette.muted),
        const SizedBox(width: 10),
        Text(
          label,
          style: TextStyle(
            color: context.tcPalette.text,
            fontSize: 13,
            fontWeight: tcAppFontWeight,
          ),
        ),
      ],
    );
  }
}
