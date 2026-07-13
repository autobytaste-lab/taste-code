// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

bool isImageAttachmentPath(String path) {
  final lower = _stripPathQueryFragment(path).toLowerCase();
  return lower.endsWith('.png') ||
      lower.endsWith('.jpg') ||
      lower.endsWith('.jpeg') ||
      lower.endsWith('.gif') ||
      lower.endsWith('.webp') ||
      lower.endsWith('.bmp') ||
      lower.endsWith('.heic') ||
      lower.endsWith('.heif') ||
      lower.endsWith('.tif') ||
      lower.endsWith('.tiff');
}

bool isVideoAttachmentPath(String path) {
  final lower = _stripPathQueryFragment(path).toLowerCase();
  return lower.endsWith('.mp4') ||
      lower.endsWith('.mov') ||
      lower.endsWith('.m4v') ||
      lower.endsWith('.webm') ||
      lower.endsWith('.avi') ||
      lower.endsWith('.mkv') ||
      lower.endsWith('.ogv') ||
      lower.endsWith('.3gp') ||
      lower.endsWith('.3g2');
}

String _stripPathQueryFragment(String path) {
  final value = path.trim();
  final queryIndex = value.indexOf('?');
  final fragmentIndex = value.indexOf('#');
  final indexes = [
    if (queryIndex >= 0) queryIndex,
    if (fragmentIndex >= 0) fragmentIndex,
  ];
  if (indexes.isEmpty) {
    return value;
  }
  indexes.sort();
  return value.substring(0, indexes.first);
}

String firstNonEmpty(Iterable<String> values) {
  for (final value in values) {
    final trimmed = value.trim();
    if (trimmed.isNotEmpty) {
      return trimmed;
    }
  }
  return '';
}

String composerGitBranchLabel(RuntimeGitStatus? status) {
  if (status == null) {
    return 'no git';
  }
  final branch = status.currentBranch.trim();
  final head = status.head.trim();
  final dirty = status.dirty ? '*' : '';
  if (branch.isNotEmpty) {
    return '$branch$dirty';
  }
  if (head.isNotEmpty) {
    return '$head$dirty';
  }
  return 'no git';
}

List<RuntimeGitBranch> composerBranchChoices(RuntimeGitStatus? status) {
  if (status == null || status.error.trim().isNotEmpty) {
    return const [];
  }
  final seen = <String>{};
  final branches = <RuntimeGitBranch>[];
  for (final branch in status.branches) {
    final name = branch.name.trim();
    if (name.isEmpty || !seen.add(name)) {
      continue;
    }
    branches.add(branch);
  }
  return branches;
}
