// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
part of 'runtime_models.dart';

class SkillCatalogEntry {
  const SkillCatalogEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.source,
    required this.format,
    required this.editable,
    required this.readOnly,
    this.description = '',
    this.origin = '',
    this.path = '',
    this.warning = '',
  });

  factory SkillCatalogEntry.fromJson(Map<String, dynamic> json) {
    return SkillCatalogEntry(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['slug'])),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly'] ?? json['read_only']),
      warning: _string(json['warning']),
    );
  }

  final String id;
  final String name;
  final String slug;
  final String description;
  final String source;
  final String origin;
  final String format;
  final String path;
  final bool editable;
  final bool readOnly;
  final String warning;

  String get sourceLabel {
    switch (source.trim().toLowerCase()) {
      case 'project':
        return 'Project';
      case 'user':
        return 'User';
      case 'bundled':
        return 'Bundled';
      case 'plugin':
        return 'Plugin';
      case 'compatibility':
        return 'Compatibility';
      default:
        return source.trim().isEmpty ? 'Skill' : source.trim();
    }
  }

  ActiveSkillRef toActiveRef({bool primary = false}) {
    return ActiveSkillRef(
      id: id,
      name: name,
      source: source,
      path: path,
      primary: primary,
    );
  }
}

class SkillDetail extends SkillCatalogEntry {
  const SkillDetail({
    required super.id,
    required super.name,
    required super.slug,
    required super.source,
    required super.format,
    required super.editable,
    required super.readOnly,
    required this.markdown,
    super.description,
    super.origin,
    super.path,
    super.warning,
  });

  factory SkillDetail.fromJson(Map<String, dynamic> json) {
    return SkillDetail(
      id: _string(json['id']),
      name: _string(json['name'], fallback: _string(json['slug'])),
      slug: _string(json['slug']),
      description: _string(json['description']),
      source: _string(json['source']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      path: _string(json['path']),
      editable: _bool(json['editable']),
      readOnly: _bool(json['readOnly'] ?? json['read_only']),
      warning: _string(json['warning']),
      markdown: _string(json['markdown']),
    );
  }

  final String markdown;
}

class ActiveSkillRef {
  const ActiveSkillRef({
    required this.id,
    required this.name,
    required this.source,
    this.path = '',
    this.primary = false,
  });

  factory ActiveSkillRef.fromJson(Map<String, dynamic> json) {
    return ActiveSkillRef(
      id: _string(json['id']),
      name: _string(json['name']),
      source: _string(json['source']),
      path: _string(json['path']),
      primary: _bool(json['primary']),
    );
  }

  final String id;
  final String name;
  final String source;
  final String path;
  final bool primary;

  Map<String, dynamic> toJson() => {
        'id': id,
        'name': name,
        'source': source,
        if (path.trim().isNotEmpty) 'path': path,
        'primary': primary,
      };
}

class SkillDoctorResult {
  const SkillDoctorResult({
    required this.cwd,
    required this.installRoot,
    required this.skillCount,
    this.roots = const [],
    this.checks = const [],
  });

  factory SkillDoctorResult.fromJson(Map<String, dynamic> json) {
    return SkillDoctorResult(
      cwd: _string(json['cwd']),
      installRoot: _string(json['installRoot'] ?? json['install_root']),
      skillCount: _int(json['skillCount'] ?? json['skill_count']),
      roots: _list(json['roots'])
          .map((item) => SkillDoctorRoot.fromJson(_jsonMap(item)))
          .toList(),
      checks: _list(json['checks'])
          .map((item) => SkillDoctorCheck.fromJson(_jsonMap(item)))
          .toList(),
    );
  }

  final String cwd;
  final String installRoot;
  final int skillCount;
  final List<SkillDoctorRoot> roots;
  final List<SkillDoctorCheck> checks;
}

class SkillDoctorRoot {
  const SkillDoctorRoot({
    required this.path,
    required this.origin,
    required this.format,
    required this.project,
  });

  factory SkillDoctorRoot.fromJson(Map<String, dynamic> json) {
    return SkillDoctorRoot(
      path: _string(json['path']),
      origin: _string(json['origin']),
      format: _string(json['format']),
      project: _bool(json['project']),
    );
  }

  final String path;
  final String origin;
  final String format;
  final bool project;
}

class SkillDoctorCheck {
  const SkillDoctorCheck({
    required this.name,
    required this.status,
    required this.message,
    this.detail = '',
  });

  factory SkillDoctorCheck.fromJson(Map<String, dynamic> json) {
    return SkillDoctorCheck(
      name: _string(json['name']),
      status: _string(json['status']),
      message: _string(json['message']),
      detail: _string(json['detail']),
    );
  }

  final String name;
  final String status;
  final String message;
  final String detail;
}

class SkillMarketplaceCatalog {
  const SkillMarketplaceCatalog({
    required this.repository,
    required this.ref,
    required this.source,
    this.bundles = const [],
    this.skills = const [],
    this.warnings = const [],
  });

  factory SkillMarketplaceCatalog.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceCatalog(
      repository: _string(json['repository']),
      ref: _string(json['ref']),
      source: _string(json['source']),
      bundles: _list(json['bundles'])
          .map((item) => SkillMarketplaceBundle.fromJson(_jsonMap(item)))
          .toList(),
      skills: _list(json['skills'])
          .map((item) => SkillMarketplaceEntry.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _stringList(json['warnings']),
    );
  }

  final String repository;
  final String ref;
  final String source;
  final List<SkillMarketplaceBundle> bundles;
  final List<SkillMarketplaceEntry> skills;
  final List<String> warnings;
}

class SkillMarketplaceBundle {
  const SkillMarketplaceBundle({
    required this.name,
    this.description = '',
    this.source = '',
    this.strict = false,
    this.skills = const [],
  });

  factory SkillMarketplaceBundle.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceBundle(
      name: _string(json['name']),
      description: _string(json['description']),
      source: _string(json['source']),
      strict: _bool(json['strict']),
      skills: _stringList(json['skills']),
    );
  }

  final String name;
  final String description;
  final String source;
  final bool strict;
  final List<String> skills;
}

class SkillMarketplaceEntry {
  const SkillMarketplaceEntry({
    required this.id,
    required this.name,
    required this.slug,
    required this.repository,
    required this.ref,
    required this.path,
    this.description = '',
    this.bundle = '',
    this.license = '',
    this.hasScripts = false,
    this.hasAssets = false,
    this.warnings = const [],
  });

  factory SkillMarketplaceEntry.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceEntry(
      id: _string(json['id']),
      name: _string(json['name']),
      slug: _string(json['slug']),
      description: _string(json['description']),
      repository: _string(json['repository']),
      ref: _string(json['ref']),
      path: _string(json['path']),
      bundle: _string(json['bundle']),
      license: _string(json['license']),
      hasScripts: _bool(json['hasScripts'] ?? json['has_scripts']),
      hasAssets: _bool(json['hasAssets'] ?? json['has_assets']),
      warnings: _stringList(json['warnings']),
    );
  }

  final String id;
  final String name;
  final String slug;
  final String description;
  final String repository;
  final String ref;
  final String path;
  final String bundle;
  final String license;
  final bool hasScripts;
  final bool hasAssets;
  final List<String> warnings;

  String get displayName => name.trim().isEmpty ? slug : name;
}

class SkillMarketplaceInstallResult {
  const SkillMarketplaceInstallResult({
    this.installed = const [],
    this.warnings = const [],
  });

  factory SkillMarketplaceInstallResult.fromJson(Map<String, dynamic> json) {
    return SkillMarketplaceInstallResult(
      installed: _list(json['installed'])
          .map((item) => SkillCatalogEntry.fromJson(_jsonMap(item)))
          .toList(),
      warnings: _stringList(json['warnings']),
    );
  }

  final List<SkillCatalogEntry> installed;
  final List<String> warnings;
}
