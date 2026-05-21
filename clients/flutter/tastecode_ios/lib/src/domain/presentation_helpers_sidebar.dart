// Extracted from presentation_helpers.dart to keep presentation helpers maintainable.
part of '../../main.dart';

List<SidebarProject> mergeSidebarProjects({
  required String runtimeWorkspacePath,
  required String activeWorkspacePath,
  required Iterable<SidebarProject> savedProjects,
}) {
  final runtimePath = normalizeWorkspacePath(runtimeWorkspacePath);
  final activePath = normalizeWorkspacePath(activeWorkspacePath);
  final projects = <SidebarProject>[
    SidebarProject(
      name: projectNameFromPath(runtimePath, fallback: 'taste-code'),
      path: runtimePath,
      active: sameWorkspacePath(activePath, runtimePath),
      runtime: true,
    ),
  ];
  final seen = <String>{normalizeWorkspacePath(runtimePath)};
  for (final project in savedProjects) {
    final path = normalizeWorkspacePath(project.path);
    if (path.isEmpty || sameWorkspacePath(path, runtimePath)) {
      continue;
    }
    final key = path.toLowerCase();
    if (!seen.add(key)) {
      continue;
    }
    projects.add(SidebarProject(
      name: project.name.trim().isEmpty
          ? projectNameFromPath(path, fallback: 'Project')
          : project.name.trim(),
      path: path,
      active: sameWorkspacePath(path, activePath),
      runtime: false,
    ));
  }
  return projects;
}

List<SidebarProject> sidebarProjectsFromRuntimeWorkspaces(
  Iterable<RuntimeWorkspaceEntry> workspaces,
) {
  return [
    for (final workspace in workspaces)
      if (workspace.path.trim().isNotEmpty)
        SidebarProject(
          name: workspace.name.trim().isEmpty
              ? projectNameFromPath(workspace.path, fallback: 'Project')
              : workspace.name.trim(),
          path: normalizeWorkspacePath(workspace.path),
        ),
  ];
}

ChatConversation createFreshLocalChat({
  required List<ChatConversation> chats,
  required String workspacePath,
  required String Function() nextId,
  RuntimeContext? context,
}) {
  final chat = ChatConversation(
    id: nextId(),
    title: 'New chat',
    workspacePath: normalizeWorkspacePath(workspacePath),
    context: context,
  );
  chats.insert(0, chat);
  return chat;
}
