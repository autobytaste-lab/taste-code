// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class RuntimeDiff {
  RuntimeDiff({
    required this.diff,
    required this.hasChanges,
    required this.truncated,
    required this.error,
    this.baseRef = '',
    this.headRef = '',
    this.defaultBranch = '',
    this.warning = '',
  });

  factory RuntimeDiff.fromJson(Map<String, dynamic> json) {
    return RuntimeDiff(
      diff: _string(json['diff']),
      hasChanges: _bool(json['hasChanges']),
      truncated: _bool(json['truncated']),
      error: _string(json['error']),
      baseRef: _string(json['baseRef'], fallback: _string(json['base_ref'])),
      headRef: _string(json['headRef'], fallback: _string(json['head_ref'])),
      defaultBranch: _string(
        json['defaultBranch'],
        fallback: _string(json['default_branch']),
      ),
      warning: _string(json['warning']),
    );
  }

  final String diff;
  final bool hasChanges;
  final bool truncated;
  final String error;
  final String baseRef;
  final String headRef;
  final String defaultBranch;
  final String warning;
}

enum RuntimeGitAction {
  commit,
  push,
  mergeDefault,
  createTag,
}

extension RuntimeGitActionApi on RuntimeGitAction {
  String get apiValue {
    switch (this) {
      case RuntimeGitAction.commit:
        return 'commit';
      case RuntimeGitAction.push:
        return 'push';
      case RuntimeGitAction.mergeDefault:
        return 'merge_default';
      case RuntimeGitAction.createTag:
        return 'create_tag';
    }
  }

  String get label {
    switch (this) {
      case RuntimeGitAction.commit:
        return 'Auto generate commit';
      case RuntimeGitAction.push:
        return 'Push code to cloud';
      case RuntimeGitAction.mergeDefault:
        return 'Merge default branch';
      case RuntimeGitAction.createTag:
        return 'Create new tag';
    }
  }

  String get doneLabel {
    switch (this) {
      case RuntimeGitAction.commit:
        return 'Commit created';
      case RuntimeGitAction.push:
        return 'Code pushed';
      case RuntimeGitAction.mergeDefault:
        return 'Default branch merged';
      case RuntimeGitAction.createTag:
        return 'Tag created';
    }
  }
}

String runtimeGitActionLabel(RuntimeGitAction action) => action.label;

String runtimeGitActionDoneLabel(RuntimeGitAction action) => action.doneLabel;

class RuntimeGitActionResult {
  RuntimeGitActionResult({
    required this.action,
    required this.message,
    required this.output,
    required this.status,
  });

  factory RuntimeGitActionResult.fromJson(Map<String, dynamic> json) {
    return RuntimeGitActionResult(
      action: _string(json['action']),
      message: _string(json['message']),
      output: _string(json['output']),
      status: RuntimeGitStatus.fromJson(_jsonMap(json['status'])),
    );
  }

  final String action;
  final String message;
  final String output;
  final RuntimeGitStatus status;
}

class RuntimeGitStatus {
  RuntimeGitStatus({
    required this.root,
    required this.currentBranch,
    required this.head,
    required this.upstream,
    required this.ahead,
    required this.behind,
    required this.dirty,
    required this.changedFiles,
    required this.added,
    required this.removed,
    required this.branches,
    required this.reviewComments,
    required this.error,
  });

  factory RuntimeGitStatus.fromJson(Map<String, dynamic> json) {
    return RuntimeGitStatus(
      root: _string(json['root']),
      currentBranch: _string(json['currentBranch']),
      head: _string(json['head']),
      upstream: _string(json['upstream']),
      ahead: _int(json['ahead']),
      behind: _int(json['behind']),
      dirty: _bool(json['dirty']),
      changedFiles: _int(json['changedFiles']),
      added: _int(json['added']),
      removed: _int(json['removed']),
      branches: _list(json['branches'])
          .map((item) => RuntimeGitBranch.fromJson(_jsonMap(item)))
          .toList(),
      reviewComments: _list(json['reviewComments'])
          .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
          .toList(),
      error: _string(json['error']),
    );
  }

  factory RuntimeGitStatus.empty({String error = ''}) {
    return RuntimeGitStatus(
      root: '',
      currentBranch: '',
      head: '',
      upstream: '',
      ahead: 0,
      behind: 0,
      dirty: false,
      changedFiles: 0,
      added: 0,
      removed: 0,
      branches: const [],
      reviewComments: const [],
      error: error,
    );
  }

  final String root;
  final String currentBranch;
  final String head;
  final String upstream;
  final int ahead;
  final int behind;
  final bool dirty;
  final int changedFiles;
  final int added;
  final int removed;
  final List<RuntimeGitBranch> branches;
  final List<GitReviewComment> reviewComments;
  final String error;

  RuntimeGitStatus copyWith({
    List<GitReviewComment>? reviewComments,
    String? error,
  }) {
    return RuntimeGitStatus(
      root: root,
      currentBranch: currentBranch,
      head: head,
      upstream: upstream,
      ahead: ahead,
      behind: behind,
      dirty: dirty,
      changedFiles: changedFiles,
      added: added,
      removed: removed,
      branches: branches,
      reviewComments: reviewComments ?? this.reviewComments,
      error: error ?? this.error,
    );
  }
}

class RuntimeGitBranch {
  RuntimeGitBranch({
    required this.name,
    required this.current,
    required this.remote,
    required this.upstream,
    required this.commit,
    required this.subject,
    required this.ahead,
    required this.behind,
    required this.lastCommit,
  });

  factory RuntimeGitBranch.fromJson(Map<String, dynamic> json) {
    return RuntimeGitBranch(
      name: _string(json['name']),
      current: _bool(json['current']),
      remote: _bool(json['remote']),
      upstream: _string(json['upstream']),
      commit: _string(json['commit']),
      subject: _string(json['subject']),
      ahead: _int(json['ahead']),
      behind: _int(json['behind']),
      lastCommit: _string(json['lastCommit']),
    );
  }

  final String name;
  final bool current;
  final bool remote;
  final String upstream;
  final String commit;
  final String subject;
  final int ahead;
  final int behind;
  final String lastCommit;
}

class GitReviewComment {
  GitReviewComment({
    required this.id,
    required this.file,
    required this.line,
    required this.body,
    required this.author,
    required this.state,
    required this.createdAt,
  });

  factory GitReviewComment.fromJson(Map<String, dynamic> json) {
    return GitReviewComment(
      id: _string(json['id']),
      file: _string(json['file']),
      line: _int(json['line']),
      body: _string(json['body']),
      author: _string(json['author']),
      state: _string(json['state']),
      createdAt: _string(json['createdAt']),
    );
  }

  final String id;
  final String file;
  final int line;
  final String body;
  final String author;
  final String state;
  final String createdAt;
}

class GitReviewCommentDraft {
  GitReviewCommentDraft({
    required this.file,
    required this.line,
    required this.body,
  });

  final String file;
  final int line;
  final String body;

  Map<String, Object?> toJson() {
    return {
      'file': file.trim(),
      'line': line,
      'body': body.trim(),
    };
  }
}

Future<RuntimeGitStatus> loadLocalGitStatus(String cwd) async {
  return loadGitStatusWithRunner(
    cwd,
    runGit: runLocalGit,
    readComments: readLocalGitReviewComments,
  );
}

Future<RuntimeGitStatus> loadGitStatusWithRunner(
  String cwd, {
  required Future<String> Function(String cwd, List<String> args) runGit,
  required Future<List<GitReviewComment>> Function(String cwd) readComments,
}) async {
  final workspace = cwd.trim();
  if (workspace.isEmpty) {
    return RuntimeGitStatus.empty(error: 'Git workspace path is empty.');
  }
  String root;
  try {
    root = (await runGit(workspace, ['rev-parse', '--show-toplevel'])).trim();
  } catch (error) {
    return RuntimeGitStatus.empty(error: 'Git workspace unavailable: $error');
  }
  Future<String> optional(List<String> args) async {
    try {
      return await runGit(root, args);
    } catch (_) {
      return '';
    }
  }

  final currentBranch = (await optional(['branch', '--show-current'])).trim();
  final head = (await optional(['rev-parse', '--short', 'HEAD'])).trim();
  final upstream = (await optional([
    'rev-parse',
    '--abbrev-ref',
    '--symbolic-full-name',
    '@{upstream}',
  ]))
      .trim();
  final sync = await loadGitAheadBehind(root, upstream, runGit: runGit);
  final branches = await loadGitBranches(root, currentBranch, runGit: runGit);
  final stats = await _loadGitStats(root, runGit: runGit);
  final comments = await readComments(root);
  return RuntimeGitStatus(
    root: root,
    currentBranch: currentBranch,
    head: head,
    upstream: upstream,
    ahead: sync.ahead,
    behind: sync.behind,
    dirty: stats.dirty,
    changedFiles: stats.changedFiles,
    added: stats.added,
    removed: stats.removed,
    branches: branches,
    reviewComments: comments,
    error: '',
  );
}

Future<String> runLocalGit(String cwd, List<String> args) async {
  final result = await io.Process.run(
    'git',
    args,
    workingDirectory: cwd.trim().isEmpty ? null : cwd.trim(),
  );
  final stdout = result.stdout?.toString() ?? '';
  final stderr = result.stderr?.toString() ?? '';
  if (result.exitCode != 0) {
    final message = stderr.trim().isNotEmpty ? stderr.trim() : stdout.trim();
    throw Exception(message.isEmpty
        ? 'git ${args.join(' ')} failed with exit ${result.exitCode}'
        : message);
  }
  return stdout;
}

Future<String> runLocalGitOptional(String cwd, List<String> args) async {
  return gitOptionalWithRunner(cwd, args, runGit: runLocalGit);
}

Future<String> gitOptionalWithRunner(
  String cwd,
  List<String> args, {
  required GitRunner runGit,
}) async {
  try {
    return await runGit(cwd, args);
  } catch (_) {
    return '';
  }
}

typedef GitRunner = Future<String> Function(String cwd, List<String> args);

Future<void> checkoutGitBranchWithRunner(
  String cwd,
  String branch, {
  required GitRunner runGit,
}) async {
  final target = branch.trim();
  if (isUnsafeGitBranchSelection(target)) {
    throw Exception('invalid branch name');
  }
  if (await gitRefExistsWithRunner(cwd, 'refs/heads/$target', runGit: runGit)) {
    await runGit(cwd, ['switch', target]);
    return;
  }
  if (await gitRefExistsWithRunner(
    cwd,
    'refs/remotes/$target',
    runGit: runGit,
  )) {
    final local = remoteTrackingLocalName(target);
    if (local.isEmpty) {
      throw Exception('cannot derive local branch name for $target');
    }
    if (await gitRefExistsWithRunner(
      cwd,
      'refs/heads/$local',
      runGit: runGit,
    )) {
      await runGit(cwd, ['switch', local]);
      return;
    }
    await runGit(cwd, ['switch', '--track', target]);
    return;
  }
  await runGit(cwd, ['switch', target]);
}

Future<bool> gitRefExistsWithRunner(
  String cwd,
  String ref, {
  required GitRunner runGit,
}) async {
  try {
    await runGit(cwd, ['show-ref', '--verify', '--quiet', ref]);
    return true;
  } catch (_) {
    return false;
  }
}

Future<String> generateGitCommitMessageWithRunner(
  String cwd, {
  required GitRunner runGit,
}) async {
  var out = (await gitOptionalWithRunner(
    cwd,
    ['diff', '--cached', '--name-only'],
    runGit: runGit,
  ))
      .trim();
  if (out.isEmpty) {
    out = (await gitOptionalWithRunner(
      cwd,
      ['diff', '--name-only'],
      runGit: runGit,
    ))
        .trim();
  }
  if (out.isEmpty) {
    out = (await gitOptionalWithRunner(
      cwd,
      ['status', '--porcelain=v1'],
      runGit: runGit,
    ))
        .trim();
  }
  final files = out
      .split(RegExp(r'\s+'))
      .map((item) => item.trim())
      .where((item) => item.isNotEmpty)
      .toList();
  if (files.isEmpty) {
    return 'chore: update workspace';
  }
  final area = gitCommitAreaFromPath(files.first);
  if (files.length == 1) {
    return 'chore: update $area';
  }
  return 'chore: update $area and related files';
}

String gitCommitAreaFromPath(String path) {
  final trimmed =
      path.trim().replaceAll('\\', '/').replaceAll(RegExp(r'^/+|/+$'), '');
  if (trimmed.isEmpty) {
    return 'workspace';
  }
  final parts = trimmed.split('/').where((part) => part.isNotEmpty).toList();
  if (parts.length >= 2) {
    return '${parts[0]}/${parts[1]}';
  }
  return parts.first;
}

Future<String> defaultGitMergeTargetWithRunner(
  String cwd, {
  required GitRunner runGit,
}) async {
  for (final ref in const ['origin/HEAD', 'refs/remotes/origin/HEAD']) {
    final out = (await gitOptionalWithRunner(
      cwd,
      ['symbolic-ref', '--short', ref],
      runGit: runGit,
    ))
        .trim();
    if (out.isNotEmpty && !out.endsWith('/HEAD')) {
      return out;
    }
  }
  for (final candidate in const [
    'origin/main',
    'origin/master',
    'main',
    'master'
  ]) {
    if (await gitRefExistsWithRunner(
          cwd,
          'refs/remotes/$candidate',
          runGit: runGit,
        ) ||
        await gitRefExistsWithRunner(
          cwd,
          'refs/heads/$candidate',
          runGit: runGit,
        )) {
      return candidate;
    }
  }
  return '';
}

String defaultGitTagName() {
  final now = DateTime.now();
  String two(int value) => value.toString().padLeft(2, '0');
  return 'v${now.year}.${two(now.month)}.${two(now.day)}-'
      '${two(now.hour)}${two(now.minute)}${two(now.second)}';
}

bool isUnsafeGitBranchSelection(String branch) {
  return branch.trim().isEmpty ||
      branch.startsWith('-') ||
      branch.contains('\u0000') ||
      branch.contains('\n') ||
      branch.contains('\r');
}

String remoteTrackingLocalName(String branch) {
  final trimmed = branch.trim();
  final slash = trimmed.indexOf('/');
  if (slash <= 0 || slash == trimmed.length - 1) {
    return '';
  }
  final local = trimmed.substring(slash + 1).trim();
  if (local.isEmpty || local == 'HEAD' || local.endsWith('/HEAD')) {
    return '';
  }
  return local;
}

Future<({int ahead, int behind})> loadGitAheadBehind(
  String cwd,
  String upstream, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  if (upstream.trim().isEmpty) {
    return (ahead: 0, behind: 0);
  }
  var raw = '';
  try {
    raw = await runGit(
      cwd,
      ['rev-list', '--left-right', '--count', '${upstream.trim()}...HEAD'],
    );
  } catch (_) {
    raw = '';
  }
  final fields = raw.trim().split(RegExp(r'\s+'));
  if (fields.length < 2) {
    return (ahead: 0, behind: 0);
  }
  return (
    ahead: int.tryParse(fields[1]) ?? 0,
    behind: int.tryParse(fields[0]) ?? 0,
  );
}

Future<List<RuntimeGitBranch>> loadGitBranches(
  String cwd,
  String currentBranch, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  const format =
      '%(refname:short)%09%(refname)%09%(HEAD)%09%(upstream:short)%09%(objectname:short)%09%(subject)%09%(committerdate:relative)';
  var raw = '';
  try {
    raw = await runGit(cwd, [
      'for-each-ref',
      '--sort=-committerdate',
      '--format=$format',
      'refs/heads',
      'refs/remotes',
    ]);
  } catch (_) {
    raw = '';
  }
  final branches = <RuntimeGitBranch>[];
  final seen = <String>{};
  for (final line in raw.split('\n')) {
    final parts = line.split('\t');
    if (parts.isEmpty) {
      continue;
    }
    final name = parts[0].trim();
    if (name.isEmpty || name.endsWith('/HEAD') || seen.contains(name)) {
      continue;
    }
    seen.add(name);
    final refname = parts.length > 1 ? parts[1].trim() : '';
    final head = parts.length > 2 ? parts[2].trim() : '';
    branches.add(RuntimeGitBranch(
      name: name,
      current: name == currentBranch || head == '*',
      remote: refname.startsWith('refs/remotes/'),
      upstream: parts.length > 3 ? parts[3].trim() : '',
      commit: parts.length > 4 ? parts[4].trim() : '',
      subject: parts.length > 5 ? parts[5].trim() : '',
      ahead: 0,
      behind: 0,
      lastCommit: parts.length > 6 ? parts[6].trim() : '',
    ));
  }
  branches.sort((a, b) {
    if (a.current != b.current) {
      return a.current ? -1 : 1;
    }
    if (a.remote != b.remote) {
      return a.remote ? 1 : -1;
    }
    return a.name.toLowerCase().compareTo(b.name.toLowerCase());
  });
  return branches;
}

Future<_LocalGitStats> _loadGitStats(
  String cwd, {
  required Future<String> Function(String cwd, List<String> args) runGit,
}) async {
  var status = '';
  try {
    status = await runGit(cwd, ['status', '--porcelain=v1']);
  } catch (_) {
    status = '';
  }
  final changed = <String>{};
  for (final rawLine in status.split('\n')) {
    final line = rawLine.trimRight();
    if (line.length < 4) {
      continue;
    }
    var path = line.substring(3).trim();
    final renameIndex = path.indexOf(' -> ');
    if (renameIndex >= 0) {
      path = path.substring(renameIndex + 4).trim();
    }
    if (path.isNotEmpty) {
      changed.add(path);
    }
  }
  var added = 0;
  var removed = 0;
  for (final args in const [
    ['diff', '--numstat', '--'],
    ['diff', '--cached', '--numstat', '--'],
  ]) {
    var raw = '';
    try {
      raw = await runGit(cwd, args);
    } catch (_) {
      raw = '';
    }
    for (final line in raw.split('\n')) {
      final fields = line.split('\t');
      if (fields.length < 3) {
        continue;
      }
      added += int.tryParse(fields[0]) ?? 0;
      removed += int.tryParse(fields[1]) ?? 0;
      final path = fields.sublist(2).join('\t').trim();
      if (path.isNotEmpty) {
        changed.add(path);
      }
    }
  }
  return _LocalGitStats(
    dirty: status.trim().isNotEmpty,
    changedFiles: changed.length,
    added: added,
    removed: removed,
  );
}

Future<List<GitReviewComment>> readLocalGitReviewComments(String cwd) async {
  final file = io.File(localGitReviewCommentsPath(cwd));
  if (!await file.exists()) {
    return const [];
  }
  final raw = await file.readAsString();
  return parseGitReviewCommentsRaw(raw);
}

List<GitReviewComment> parseGitReviewCommentsRaw(String raw) {
  if (raw.trim().isEmpty) {
    return const [];
  }
  final decoded = jsonDecode(raw);
  final values = decoded is List
      ? decoded
      : decoded is Map
          ? _list(decoded['comments'])
          : const <Object?>[];
  final comments = values
      .map((item) => GitReviewComment.fromJson(_jsonMap(item)))
      .where((comment) => comment.body.trim().isNotEmpty)
      .toList();
  comments.sort((a, b) => b.createdAt.compareTo(a.createdAt));
  return comments;
}

Map<String, Object?> gitReviewCommentToJson(GitReviewComment comment) {
  return {
    'id': comment.id,
    'file': comment.file,
    'line': comment.line,
    'body': comment.body,
    'author': comment.author,
    'state': comment.state,
    'createdAt': comment.createdAt,
  };
}

Future<List<GitReviewComment>> appendLocalGitReviewComment(
  String cwd,
  GitReviewCommentDraft draft,
) async {
  final root =
      (await runLocalGit(cwd, ['rev-parse', '--show-toplevel'])).trim();
  final comments = await readLocalGitReviewComments(root);
  final now = DateTime.now().toUtc();
  comments.insert(
    0,
    GitReviewComment(
      id: 'comment-${now.microsecondsSinceEpoch}',
      file: draft.file.trim(),
      line: draft.line < 0 ? 0 : draft.line,
      body: draft.body.trim(),
      author: 'local',
      state: 'open',
      createdAt: now.toIso8601String(),
    ),
  );
  final file = io.File(localGitReviewCommentsPath(root));
  await file.parent.create(recursive: true);
  final encoded = const JsonEncoder.withIndent('  ').convert(
    comments.map(gitReviewCommentToJson).toList(),
  );
  await file.writeAsString('$encoded\n');
  return comments;
}

String shellQuote(String value) {
  if (value.isEmpty) {
    return "''";
  }
  return "'${value.replaceAll("'", "'\"'\"'")}'";
}

String gitPatchForApply(String rawPatch) {
  final normalized = rawPatch.replaceAll('\r\n', '\n');
  final lines = normalized.split('\n');
  final start = lines.indexWhere((line) {
    return line.startsWith('diff --git ') ||
        line.startsWith('--- ') ||
        line.startsWith('Index: ');
  });
  final patch =
      (start < 0 ? normalized : lines.sublist(start).join('\n')).trimRight();
  return patch.trim().isEmpty ? '' : '$patch\n';
}

String heredocDelimiterForPatch(String patch) {
  var delimiter = 'TASTECODE_TURN_PATCH';
  final lines = patch.split('\n').map((line) => line.trim()).toSet();
  var suffix = 0;
  while (lines.contains(delimiter)) {
    suffix++;
    delimiter = 'TASTECODE_TURN_PATCH_$suffix';
  }
  return delimiter;
}

String localGitReviewCommentsPath(String cwd) {
  final workspace = cwd.trim().isEmpty ? io.Directory.current.path : cwd.trim();
  return '${workspace.replaceAll(RegExp(r'[/\\]+$'), '')}/.tastecode/review-comments.json';
}

class _LocalGitStats {
  const _LocalGitStats({
    required this.dirty,
    required this.changedFiles,
    required this.added,
    required this.removed,
  });

  final bool dirty;
  final int changedFiles;
  final int added;
  final int removed;
}
