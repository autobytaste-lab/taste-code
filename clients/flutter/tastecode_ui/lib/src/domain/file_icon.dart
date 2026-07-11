/// Material Icon Theme-inspired file icon mapping.
///
/// Based on the VS Code Material Icon Theme by Philipp Kief:
/// https://github.com/material-extensions/vscode-material-icon-theme
///
/// Each file extension maps to a specific IconData with a semantic color
/// that matches the official Material Icon Theme palette.
library;

import 'package:flutter/material.dart';

/// A structured representation of a file or folder icon.
class FileIconData {
  const FileIconData({
    required this.icon,
    required this.color,
    this.size = 16.0,
  });

  final IconData icon;
  final Color color;
  final double size;

  Widget toIcon({Color? overrideColor, double? size}) {
    return Icon(
      icon,
      size: size ?? this.size,
      color: overrideColor ?? color,
    );
  }
}

/// Returns the appropriate file icon data for a given file name.
///
/// Supports folder names, special dotfiles, and extension-based matching.
/// Colors follow the Material Icon Theme palette.
FileIconData getFileIcon(String fileName) {
  final name = fileName.toLowerCase();

  // --- FOLDER ICONS ---
  // Order matters: check specific folder names before generic extensions
  if (_isFolderIcon(name)) {
    return _getFolderIcon(name);
  }

  // --- SPECIAL FILES (by name) ---
  final specialIcon = _getSpecialFileIcon(name);
  if (specialIcon != null) {
    return specialIcon;
  }

  // --- EXTENSION-BASED ICONS ---
  // Check if the name contains a dot for extension lookup
  final dotIndex = fileName.lastIndexOf('.');
  if (dotIndex > 0) {
    final ext = fileName.substring(dotIndex + 1).toLowerCase();
    final icon = _getExtensionIcon(ext);
    if (icon != null) {
      return icon;
    }
  }

  // --- DEFAULT FILE ICON ---
  return const FileIconData(
    icon: Icons.insert_drive_file_outlined,
    color: Colors.grey,
  );
}

/// Returns true if the name is a known folder.
bool _isFolderIcon(String name) {
  // Check if it's a directory (no extension-like pattern at the end)
  // Most folder names don't end with a common extension pattern
  return name.contains(RegExp(
    r'^(lib|src|app|test|tests|spec|specs|docs|doc|examples|example|'
    r'dist|build|out|public|static|styles|style|css|scss|less|'
    r'config|configs|configuration|settings|assets|media|images|img|'
    r'icons|fonts|resources|data|models|controllers|views|templates|'
    r'components|modules|services|utils|helpers|tools|scripts|bin|'
    r'vendor|node_modules|plugins|extensions|hooks|providers|'
    r'routes|api|apis|graphql|resolver|resolvers|store|stores|'
    r'state|redux|mobx|vuex|pinia|angular|react|vue|svelte|next|'
    r'pages|layout|layouts|theme|themes|design|ui|ux|'
    r'.github|.gitlab|.vscode|.idea|.env|.git|.circleci|.travis|'
    r'ci|cd|infra|infrastructure|cloud|server|client|web|mobile|'
    r'android|ios|desktop|shared|common|core|shared|internal|'
    r'platform|packages|monorepo|workspaces|projects|'
    r'migrations|seeders|fixtures|mocks|stubs|skeleton|'
    r'__tests__|__snapshots__|__mocks__|__fixtures__|'
    r'storage|cache|logs|tmp|temp|backup|archive|'
    r'charts|graphs|diagrams|docs|documentation|readme|'
    r'changelog|license|authors|contributors|teams|'
    r'performance|benchmark|testing|qa|acceptance|'
    r'auth|login|security|permissions|acl|oauth|jwt|'
    r'chat|messaging|notifications|email|push|sms|'
    r'db|database|sql|nosql|mongo|redis|elasticsearch|'
    r'ml|ai|model|training|inference|prediction|'
    r'deployment|docker|kubernetes|helm|terraform|ansible|'
    r'nginx|apache|haproxy|loadbalancer|proxy|'
    r'cache|redis|memcached|varnish|'
    r'logging|monitoring|metrics|tracing|zipkin|jaeger|'
    r'api|rest|grpc|graphql|websocket|'
    r'frontend|backend|fullstack|mono|multi|',
  ));
}

/// Returns the folder icon for a given folder name.
FileIconData _getFolderIcon(String name) {
  // Exact folder matches with specific colors
  if (name == 'lib' || name == 'src' || name == 'app') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFF90B8E0), // Blue
    );
  }
  if (name == 'test' || name == 'tests' || name == 'spec' || name == 'specs') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFF3AA8E5), // Light Blue
    );
  }
  if (name == 'docs' || name == 'doc') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFFE49E73), // Peach/Orange
    );
  }
  if (name == 'public' || name == 'static') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFFFFF5BA), // Yellow
    );
  }
  if (name == 'assets' || name == 'media' || name == 'images') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFFFFCC80), // Amber
    );
  }
  if (name == 'styles' || name == 'style' || name == 'css' || name == 'scss') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFFC75BBA), // Purple
    );
  }
  if (name == 'config' || name == 'configs' || name == 'configuration') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFFA9B6C6), // Grey
    );
  }
  if (name == 'node_modules') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFFFF6E40), // Red/Orange
    );
  }
  if (name == '.github' || name == '.gitlab' || name == '.circleci') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFF3A3A3A), // Dark
    );
  }
  if (name == '.vscode' || name == '.idea') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFF9E9E9E), // Light Grey
    );
  }
  if (name == '.env' || name == '.git') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFF787878), // Medium Grey
    );
  }
  if (name == 'vendor' || name == 'plugins' || name == 'extensions') {
    return const FileIconData(
      icon: Icons.folder_outlined,
      color: Color(0xFF66BB6A), // Green
    );
  }

  // Default folder
  return const FileIconData(
    icon: Icons.folder_outlined,
    color: Color(0xFF90B8E0), // Material Icon Theme folder color
  );
}

/// Returns a special file icon based on the file name.
/// These are files that have unique icons regardless of extension.
FileIconData? _getSpecialFileIcon(String name) {
  final map = <String, FileIconData>{
    // Git
    '.gitignore':
        const FileIconData(icon: Icons.account_tree, color: Color(0xFFF1502F)),
    '.gitkeep':
        const FileIconData(icon: Icons.account_tree, color: Color(0xFFF1502F)),
    '.gitattributes':
        const FileIconData(icon: Icons.account_tree, color: Color(0xFFF1502F)),
    '.gitmodules':
        const FileIconData(icon: Icons.account_tree, color: Color(0xFFF1502F)),

    // Environment
    '.env': const FileIconData(icon: Icons.settings, color: Color(0xFFFDB515)),
    '.env.local':
        const FileIconData(icon: Icons.settings, color: Color(0xFFFDB515)),
    '.env.development':
        const FileIconData(icon: Icons.settings, color: Color(0xFFFDB515)),
    '.env.production':
        const FileIconData(icon: Icons.settings, color: Color(0xFFFDB515)),
    '.env.test':
        const FileIconData(icon: Icons.settings, color: Color(0xFFFDB515)),

    // Docker
    'dockerfile':
        const FileIconData(icon: Icons.view_in_ar, color: Color(0xFF2496ED)),
    'docker-compose.yml':
        const FileIconData(icon: Icons.view_in_ar, color: Color(0xFF2496ED)),
    'docker-compose.dev.yml':
        const FileIconData(icon: Icons.view_in_ar, color: Color(0xFF2496ED)),
    'docker-compose.prod.yml':
        const FileIconData(icon: Icons.view_in_ar, color: Color(0xFF2496ED)),

    // NPM/Node
    'package.json':
        const FileIconData(icon: Icons.code, color: Color(0xFFFF6F3F)),
    'package-lock.json':
        const FileIconData(icon: Icons.code, color: Color(0xFFFF6F3F)),
    'yarn.lock': const FileIconData(icon: Icons.lock, color: Color(0xFF42A5F5)),
    'pnpm-lock.yaml':
        const FileIconData(icon: Icons.lock, color: Color(0xFF8BC34A)),

    // IDE/Editor
    '.vscode/settings.json':
        const FileIconData(icon: Icons.settings, color: Color(0xFF519ABA)),
    '.vscode/extensions.json':
        const FileIconData(icon: Icons.extension, color: Color(0xFF519ABA)),
    '.vscode/launch.json':
        const FileIconData(icon: Icons.play_arrow, color: Color(0xFF519ABA)),

    // README/Documentation
    'readme.md':
        const FileIconData(icon: Icons.article, color: Color(0xFF9E9E9E)),
    'readme': const FileIconData(icon: Icons.article, color: Color(0xFF9E9E9E)),
    'changelog.md':
        const FileIconData(icon: Icons.subject, color: Color(0xFF90A4AE)),
    'license':
        const FileIconData(icon: Icons.description, color: Color(0xFF90A4AE)),

    // Terraform
    'main.tf': const FileIconData(icon: Icons.cloud, color: Color(0xFF9575CD)),
    'terraform.tf':
        const FileIconData(icon: Icons.cloud, color: Color(0xFF9575CD)),
    'variables.tf':
        const FileIconData(icon: Icons.tune, color: Color(0xFF9575CD)),
    'outputs.tf':
        const FileIconData(icon: Icons.output, color: Color(0xFF9575CD)),

    // Kubernetes
    'deployment.yaml':
        const FileIconData(icon: Icons.cloud, color: Color(0xFF326CE5)),
    'service.yaml':
        const FileIconData(icon: Icons.settings, color: Color(0xFF326CE5)),
    'namespace.yaml':
        const FileIconData(icon: Icons.category, color: Color(0xFF326CE5)),

    // Makefile
    'makefile': const FileIconData(icon: Icons.build, color: Color(0xFF326CE5)),
    'gemfile': const FileIconData(icon: Icons.cake, color: Color(0xFF7034A2)),
    'gemfile.lock':
        const FileIconData(icon: Icons.cake, color: Color(0xFF7034A2)),

    // ESLint/Prettier
    '.eslintrc':
        const FileIconData(icon: Icons.warning, color: Color(0xFF4B32C3)),
    '.prettierrc':
        const FileIconData(icon: Icons.format_paint, color: Color(0xFF4285F4)),
    '.prettierrc.json':
        const FileIconData(icon: Icons.format_paint, color: Color(0xFF4285F4)),
    '.prettierrc.js':
        const FileIconData(icon: Icons.format_paint, color: Color(0xFF4285F4)),
    '.eslintignore':
        const FileIconData(icon: Icons.warning_amber, color: Color(0xFF4B32C3)),

    // EditorConfig
    '.editorconfig': const FileIconData(
        icon: Icons.format_indent_increase, color: Color(0xFF9E9E9E)),

    // Shell scripts
    '.bashrc':
        const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    '.bash_profile':
        const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    '.zshrc':
        const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    '.zprofile':
        const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    '.profile':
        const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),

    // Crontab
    'crontab':
        const FileIconData(icon: Icons.schedule, color: Color(0xFF607D8B)),

    // Vagrant
    'vagrantfile':
        const FileIconData(icon: Icons.storage, color: Color(0xFF00A1E5)),

    // CI/CD
    '.travis.yml':
        const FileIconData(icon: Icons.cached, color: Color(0xFFFCD73D)),
    '.circleci/config.yml':
        const FileIconData(icon: Icons.cached, color: Color(0xFF335A9C)),
    'jenkinsfile':
        const FileIconData(icon: Icons.build, color: Color(0xFFFF5A33)),

    // Helm
    'chart.yaml': const FileIconData(icon: Icons.hub, color: Color(0xFF0F162C)),

    // Terraform variables
    'terraform.tfvars':
        const FileIconData(icon: Icons.tune, color: Color(0xFF9575CD)),
    'auto.tfvars':
        const FileIconData(icon: Icons.tune, color: Color(0xFF9575CD)),

    // Pulumi
    'Pulumi.yaml':
        const FileIconData(icon: Icons.cloud, color: Color(0xFF326CE5)),
    'Pulumi.dev.yaml':
        const FileIconData(icon: Icons.cloud, color: Color(0xFF326CE5)),
  };

  return map[name];
}

/// Returns the file icon based on the file extension.
FileIconData? _getExtensionIcon(String ext) {
  // --- PROGRAMMING LANGUAGES ---
  final langMap = <String, FileIconData>{
    // Web
    'html': const FileIconData(icon: Icons.language, color: Color(0xFFE34F26)),
    'htm': const FileIconData(icon: Icons.language, color: Color(0xFFE34F26)),
    'xhtml': const FileIconData(icon: Icons.language, color: Color(0xFFE34F26)),
    'css': const FileIconData(icon: Icons.style, color: Color(0xFF563D7C)),
    'scss': const FileIconData(icon: Icons.style, color: Color(0xFFCF649A)),
    'sass': const FileIconData(icon: Icons.style, color: Color(0xFFCF649A)),
    'less': const FileIconData(icon: Icons.style, color: Color(0xFF1D365D)),
    'styl': const FileIconData(icon: Icons.style, color: Color(0xFF9AC255)),
    'pug':
        const FileIconData(icon: Icons.auto_awesome, color: Color(0xFFA86454)),

    // JavaScript
    'js': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'jsx': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'mjs': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'cjs': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),

    // TypeScript
    'ts': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),
    'tsx': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),
    'd.ts': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),

    // Python
    'py': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyc': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyw': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyi': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),

    // Java
    'java': const FileIconData(icon: Icons.code, color: Color(0xFFB07219)),
    'jsp': const FileIconData(icon: Icons.code, color: Color(0xFFB07219)),

    // Kotlin
    'kt': const FileIconData(icon: Icons.code, color: Color(0xFF7F52FF)),
    'kts': const FileIconData(icon: Icons.code, color: Color(0xFF7F52FF)),

    // Swift
    'swift': const FileIconData(icon: Icons.code, color: Color(0xFFF05138)),

    // Objective-C
    'm': const FileIconData(icon: Icons.code, color: Color(0xFF005AB5)),
    'mm': const FileIconData(icon: Icons.code, color: Color(0xFF005AB5)),

    // Go
    'go': const FileIconData(icon: Icons.code, color: Color(0xFF00ADD8)),

    // Rust
    'rs': const FileIconData(icon: Icons.code, color: Color(0xFFDEA520)),

    // C/C++
    'c': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'h': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'cpp': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'cxx': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'cc': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'hpp': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'hxx': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),
    'h++': const FileIconData(icon: Icons.code, color: Color(0xFF00599C)),

    // C#
    'cs': const FileIconData(icon: Icons.code, color: Color(0xFF178600)),

    // F#
    'fs': const FileIconData(icon: Icons.code, color: Color(0xFF373ECF)),
    'fsx': const FileIconData(icon: Icons.code, color: Color(0xFF373ECF)),
    'fsi': const FileIconData(icon: Icons.code, color: Color(0xFF373ECF)),

    // Scala
    'scala': const FileIconData(icon: Icons.code, color: Color(0xFFC22D40)),

    // PHP
    'php': const FileIconData(icon: Icons.code, color: Color(0xFF4F5D95)),
    'phtml': const FileIconData(icon: Icons.code, color: Color(0xFF4F5D95)),

    // Ruby
    'rb': const FileIconData(icon: Icons.code, color: Color(0xFF701516)),
    'rbw': const FileIconData(icon: Icons.code, color: Color(0xFF701516)),
    'erb': const FileIconData(icon: Icons.code, color: Color(0xFF701516)),

    // Perl
    'pl': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    'pm': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    'p6': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    'pod': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    't': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    'cgi': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),

    // Lua
    'lua': const FileIconData(icon: Icons.code, color: Color(0xFF000080)),

    // Shell
    'sh': const FileIconData(icon: Icons.terminal, color: Color(0xFF89E051)),
    'bash': const FileIconData(icon: Icons.terminal, color: Color(0xFF4EAA25)),
    'zsh': const FileIconData(icon: Icons.terminal, color: Color(0xFF4EAA25)),
    'fish': const FileIconData(icon: Icons.terminal, color: Color(0xFF4EAA25)),
    'bat': const FileIconData(icon: Icons.terminal, color: Color(0xFFC1F12E)),
    'cmd': const FileIconData(icon: Icons.terminal, color: Color(0xFFC1F12E)),
    'ps1': const FileIconData(icon: Icons.terminal, color: Color(0xFF012456)),
    'psm1': const FileIconData(icon: Icons.terminal, color: Color(0xFF012456)),
    'psd1': const FileIconData(icon: Icons.terminal, color: Color(0xFF012456)),

    // Dart
    'dart': const FileIconData(icon: Icons.code, color: Color(0xFF00B4AB)),

    // Elixir
    'ex': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A75)),
    'exs': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A75)),
    'eex': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A75)),
    'leex': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A75)),

    // Erlang
    'erl': const FileIconData(icon: Icons.code, color: Color(0xFFB83998)),
    'hrl': const FileIconData(icon: Icons.code, color: Color(0xFFB83998)),

    // Haskell
    'hs': const FileIconData(icon: Icons.code, color: Color(0xFF5E5086)),
    'lhs': const FileIconData(icon: Icons.code, color: Color(0xFF5E5086)),

    // Elm
    'elm': const FileIconData(icon: Icons.code, color: Color(0xFF60B5CC)),

    // Clojure
    'clj': const FileIconData(icon: Icons.code, color: Color(0xFFDB5855)),
    'cljs': const FileIconData(icon: Icons.code, color: Color(0xFFDB5855)),
    'cljc': const FileIconData(icon: Icons.code, color: Color(0xFFDB5855)),
    'cljx': const FileIconData(icon: Icons.code, color: Color(0xFFDB5855)),

    // R
    'r': const FileIconData(icon: Icons.code, color: Color(0xFF2C6EAD)),
    'R': const FileIconData(icon: Icons.code, color: Color(0xFF2C6EAD)),

    // MATLAB
    'm': const FileIconData(icon: Icons.code, color: Color(0xFF5C81D0)),

    // Julia
    'jl': const FileIconData(icon: Icons.code, color: Color(0xFFA270BA)),

    // Zig
    'zig': const FileIconData(icon: Icons.code, color: Color(0xFFEC7131)),

    // V
    'v': const FileIconData(icon: Icons.code, color: Color(0xFF4F91EB)),

    // Nim
    'nim': const FileIconData(icon: Icons.code, color: Color(0xFFFFE974)),

    // OCaml
    'ml': const FileIconData(icon: Icons.code, color: Color(0xFF3BE0B5)),
    'mli': const FileIconData(icon: Icons.code, color: Color(0xFF3BE0B5)),

    // Reason
    're': const FileIconData(icon: Icons.code, color: Color(0xFFFF5A5F)),
    'rei': const FileIconData(icon: Icons.code, color: Color(0xFFFF5A5F)),

    // Vue
    'vue': const FileIconData(icon: Icons.web_asset, color: Color(0xFF42B883)),

    // Svelte
    'svelte': const FileIconData(icon: Icons.speaker, color: Color(0xFFFF3E00)),

    // Angular
    'component.ts':
        const FileIconData(icon: Icons.code, color: Color(0xFFDD0031)),

    // React
    'component.jsx':
        const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),

    // Flutter/Dart widget
    'widget.dart':
        const FileIconData(icon: Icons.code, color: Color(0xFF00B4AB)),
  };

  if (langMap.containsKey(ext)) {
    return langMap[ext];
  }

  // --- CONFIGURATION FILES ---
  final configMap = <String, FileIconData>{
    'json':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFFDE857)),
    'jsonc':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFFDE857)),
    'json5':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFFDE857)),
    'yaml':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFCB171E)),
    'yml':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFCB171E)),
    'toml':
        const FileIconData(icon: Icons.data_object, color: Color(0xFF9C4138)),
    'ini':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFA5C261)),
    'xml':
        const FileIconData(icon: Icons.data_object, color: Color(0xFF75E6DA)),
    'plist':
        const FileIconData(icon: Icons.data_object, color: Color(0xFF75E6DA)),
    'properties':
        const FileIconData(icon: Icons.data_object, color: Color(0xFF75E6DA)),
    'proto':
        const FileIconData(icon: Icons.data_object, color: Color(0xFF2A6259)),
    'env':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFFDE857)),
    'conf':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFA5C261)),
    'cfg':
        const FileIconData(icon: Icons.data_object, color: Color(0xFFA5C261)),
  };

  if (configMap.containsKey(ext)) {
    return configMap[ext];
  }

  // --- DATA & DATABASE ---
  final dataMap = <String, FileIconData>{
    'csv':
        const FileIconData(icon: Icons.table_chart, color: Color(0xFF217346)),
    'tsv':
        const FileIconData(icon: Icons.table_chart, color: Color(0xFF217346)),
    'sql': const FileIconData(icon: Icons.storage, color: Color(0xFF3C599C)),
    'sqlite': const FileIconData(icon: Icons.storage, color: Color(0xFF3C599C)),
    'sqlite3':
        const FileIconData(icon: Icons.storage, color: Color(0xFF3C599C)),
    'db': const FileIconData(icon: Icons.storage, color: Color(0xFF3C599C)),
    'rdb': const FileIconData(icon: Icons.storage, color: Color(0xFF3C599C)),
    'redis': const FileIconData(icon: Icons.storage, color: Color(0xFFDC382D)),
    'rds': const FileIconData(icon: Icons.storage, color: Color(0xFFDC382D)),
  };

  return dataMap[ext];
}
