// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
class SidebarProject {
  const SidebarProject({
    required this.name,
    required this.path,
    this.active = false,
    this.runtime = false,
  });

  final String name;
  final String path;
  final bool active;
  final bool runtime;
}
