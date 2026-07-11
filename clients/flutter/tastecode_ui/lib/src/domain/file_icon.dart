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
    this.language,
    this.size = 16.0,
  });

  final IconData icon;
  final Color color;
  final String? language;
  final double size;

  Widget toIcon({Color? overrideColor, double? size}) {
    return Icon(
      icon,
      size: size ?? this.size,
      color: overrideColor ?? color,
    );
  }

  /// Returns a row widget with the icon and an optional language prefix label.
  Widget toIconWithLanguage({
    Color? overrideColor,
    double? size,
    String? language,
    Color? languageColor,
    double fontSize = 10.0,
  }) {
    final displayLanguage = language ?? this.language;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        toIcon(overrideColor: overrideColor, size: size),
        if (displayLanguage != null) ...[
          const SizedBox(width: 6),
          Text(
            '$displayLanguage:',
            style: TextStyle(
              color: languageColor ?? color,
              fontSize: fontSize,
              fontWeight: FontWeight.w500,
              fontFamily: 'monospace',
            ),
          ),
        ],
      ],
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

/// Returns the programming language name for a given file extension.
String? getLanguageForExtension(String fileName) {
  final dotIndex = fileName.lastIndexOf('.');
  if (dotIndex > 0) {
    final ext = fileName.substring(dotIndex + 1).toLowerCase();
    return _languageMap[ext];
  }
  return null;
}

/// Maps file extensions to human-readable language names.
const Map<String, String> _languageMap = {
  // JavaScript
  'js': 'JavaScript',
  'jsx': 'JavaScript',
  'mjs': 'JavaScript',
  'cjs': 'JavaScript',
  
  // TypeScript
  'ts': 'TypeScript',
  'tsx': 'TypeScript',
  'd.ts': 'TypeScript',
  
  // Python
  'py': 'Python',
  'pyi': 'Python',
  'pyw': 'Python',
  'pyx': 'Python',
  
  // Go
  'go': 'Go',
  
  // Rust
  'rs': 'Rust',
  
  // Java
  'java': 'Java',
  
  // Kotlin
  'kt': 'Kotlin',
  'kts': 'Kotlin',
  
  // Swift
  'swift': 'Swift',
  
  // C/C++
  'c': 'C',
  'h': 'C',
  'cpp': 'C++',
  'cxx': 'C++',
  'cc': 'C++',
  'hpp': 'C++',
  'hxx': 'C++',
  
  // C#
  'cs': 'C#',
  
  // Ruby
  'rb': 'Ruby',
  'rbw': 'Ruby',
  'erb': 'Ruby',
  
  // PHP
  'php': 'PHP',
  
  // Scala
  'scala': 'Scala',
  'sbt': 'Scala',
  
  // Dart
  'dart': 'Dart',
  
  // Elixir
  'ex': 'Elixir',
  'exs': 'Elixir',
  
  // Elixir
  'heex': 'HTML+HEEx',
  
  // Clojure
  'clj': 'Clojure',
  'cljs': 'Clojure',
  'cljc': 'Clojure',
  
  // Haskell
  'hs': 'Haskell',
  
  // OCaml
  'ml': 'OCaml',
  'mli': 'OCaml',
  
  // F#
  'fs': 'F#',
  'fsx': 'F#',
  
  // Lua
  'lua': 'Lua',
  
  // Perl
  'pl': 'Perl',
  'pm': 'Perl',
  'perl': 'Perl',
  
  // R
  'r': 'R',
  'rdata': 'R',
  'rds': 'R',
  
  // Matlab
  'm': 'MATLAB',
  
  // Julia
  'jl': 'Julia',
  
  // Zig
  'zig': 'Zig',
  
  // Nim
  'nim': 'Nim',
  
  // Crystal
  'cr': 'Crystal',
  
  // Racket
  'rkt': 'Racket',
  
  // Scheme
  'scm': 'Scheme',
  'ss': 'Scheme',
  
  // VHDL
  'vhd': 'VHDL',
  'vhdl': 'VHDL',
  
  // Verilog
  'v': 'Verilog',
  'sv': 'SystemVerilog',
  
  // Shell scripts
  'sh': 'Shell',
  'bash': 'Bash',
  'zsh': 'Zsh',
  'fish': 'Fish',
  'csh': 'Csh',
  'ksh': 'Ksh',
  'ps1': 'PowerShell',
  'psm1': 'PowerShell',
  'psd1': 'PowerShell',
  'pwsh': 'PowerShell',
  
  // Web technologies
  'vue': 'Vue',
  'svelte': 'Svelte',
  
  // SQL
  'sql': 'SQL',
  
  // YAML/YML
  'yml': 'YAML',
  'yaml': 'YAML',
  
  // TOML
  'toml': 'TOML',
  
  // JSON
  'json': 'JSON',
  'jsonc': 'JSON',
  'json5': 'JSON',
  
  // XML
  'xml': 'XML',
  
  // HTML
  'html': 'HTML',
  'htm': 'HTML',
  'xhtml': 'HTML',
  
  // CSS
  'css': 'CSS',
  'scss': 'SCSS',
  'sass': 'Sass',
  'less': 'Less',
  
  // GraphQL
  'graphql': 'GraphQL',
  'gql': 'GraphQL',
  
  // Markdown
  'md': 'Markdown',
  'mdx': 'Markdown',
  'mdwn': 'Markdown',
  'markdown': 'Markdown',
  
  // Plain text
  'txt': 'Text',
  'text': 'Text',
  'log': 'Log',
  
  // Shell scripts (continued)
  'cmd': 'Batch',
  'bat': 'Batch',
  'vbs': 'VBScript',
  'vbscript': 'VBScript',
  
  // Config files
  'ini': 'INI',
  'cfg': 'INI',
  'conf': 'Config',
  'config': 'Config',
  'properties': 'Properties',
  
  // Protobuf
  'proto': 'Protobuf',
  
  // Docker
  'dockerfile': 'Dockerfile',
  
  // Terraform
  'tf': 'Terraform',
  
  // Make
  'makefile': 'Makefile',
  
  // Helm
  'helm': 'Helm',
  
  // Pulumi
  'pulumi': 'Pulumi',
};

/// Returns true if the name is a known folder.
bool _isFolderIcon(String name) {
  // Extract the basename (last component of the path) to avoid matching
  // files inside directories like lib/main.dart, src/file.go, etc.
  final basename = name.split('/').last.split('\\').last;

  // Check against a set of known folder names using exact matching
  const folderNames = {
    'lib', 'src', 'app', 'source', 'test', 'tests', 'spec', 'specs',
    'docs', 'doc', 'examples', 'example', 'dist', 'build', 'out',
    'public', 'static', 'styles', 'style', 'css', 'scss', 'less',
    'config', 'configs', 'configuration', 'settings', 'assets',
    'media', 'images', 'img', 'icons', 'fonts', 'resources',
    'data', 'models', 'controllers', 'views', 'templates',
    'components', 'modules', 'services', 'utils', 'helpers',
    'tools', 'scripts', 'bin', 'vendor', 'node_modules',
    'plugins', 'extensions', 'hooks', 'providers', 'routes',
    'api', 'apis', 'graphql', 'resolver', 'resolvers',
    'store', 'stores', 'state', 'redux', 'mobx', 'vuex', 'pinia',
    'angular', 'react', 'vue', 'svelte', 'next', 'pages',
    'layout', 'layouts', 'theme', 'themes', 'design', 'ui', 'ux',
    '.github', '.gitlab', '.vscode', '.idea', '.env', '.git',
    '.circleci', '.travis', 'ci', 'cd', 'infra', 'infrastructure',
    'cloud', 'server', 'client', 'web', 'mobile', 'android',
    'ios', 'desktop', 'shared', 'common', 'core', 'internal',
    'platform', 'packages', 'monorepo', 'workspaces', 'projects',
    'migrations', 'seeders', 'fixtures', 'mocks', 'stubs',
    'skeleton', '__tests__', '__snapshots__', '__mocks__',
    '__fixtures__', 'storage', 'cache', 'logs', 'tmp', 'temp',
    'backup', 'archive', 'charts', 'graphs', 'diagrams',
    'documentation', 'readme', 'changelog', 'license', 'authors',
    'contributors', 'teams', 'performance', 'benchmark',
    'testing', 'qa', 'acceptance', 'auth', 'login', 'security',
    'permissions', 'acl', 'oauth', 'jwt', 'chat', 'messaging',
    'notifications', 'email', 'push', 'sms', 'db', 'database',
    'sql', 'nosql', 'mongo', 'redis', 'elasticsearch', 'ml',
    'ai', 'model', 'training', 'inference', 'prediction',
    'deployment', 'docker', 'kubernetes', 'helm', 'terraform',
    'ansible', 'nginx', 'apache', 'haproxy', 'loadbalancer',
    'proxy', 'memcached', 'varnish', 'logging', 'monitoring',
    'metrics', 'tracing', 'zipkin', 'jaeger', 'rest', 'grpc',
    'websocket', 'frontend', 'backend', 'fullstack', 'mono',
    'multi',
  };

  return folderNames.contains(basename);
}

/// Returns the folder icon for a given folder name.
FileIconData _getFolderIcon(String name) {
  // Exact folder matches with specific colors
  if (name == 'lib' || name == 'src' || name == 'app' || name == 'source') {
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
  if (name == 'docs' || name == 'doc' || name == 'documentations') {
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
  if (name == 'assets' || name == 'media' || name == 'images' || name == 'img') {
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

    // Swift Package Manager
    'package.resolved':
        const FileIconData(icon: Icons.extension, color: Color(0xFFF05138)),

    // Scala
    'build.sbt': const FileIconData(icon: Icons.code, color: Color(0xFFE77E00)),
    'build.sc': const FileIconData(icon: Icons.code, color: Color(0xFFE77E00)),

    // Lua
    'luarc.json':
        const FileIconData(icon: Icons.code, color: Color(0xFF000080)),

    // GraphQL
    'schema.graphql':
        const FileIconData(icon: Icons.graphic_eq, color: Color(0xFFE10098)),

    // Vue
    'nuxt.config.js':
        const FileIconData(icon: Icons.web, color: Color(0xFF41B883)),
    'nuxt.config.ts':
        const FileIconData(icon: Icons.web, color: Color(0xFF41B883)),

    // Angular
    '.angular-cli.json':
        const FileIconData(icon: Icons.code, color: Color(0xFF1898DF)),

    // Elm
    'elm.json': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),

    // Clojure
    'project.clj': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),

    // Crystal
    'shard.yml': const FileIconData(icon: Icons.code, color: Color(0xFF7F2C2A)),

    // Perl
    'cpanfile': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),

    // Raku (Perl 6)
    'raku': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),

    // Nim
    'nimble': const FileIconData(icon: Icons.code, color: Color(0xFFFFE953)),

    // Julia
    'project.jl':
        const FileIconData(icon: Icons.code, color: Color(0xFF9558B2)),

    // Dart
    'pubspec.yaml':
        const FileIconData(icon: Icons.code, color: Color(0xFF0175C2)),

    // Elixir
    'mix.exs': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A82)),
    'mix.lock': const FileIconData(icon: Icons.lock, color: Color(0xFF6E3A82)),

    // PHP
    'composer.json':
        const FileIconData(icon: Icons.code, color: Color(0xFF889BBA)),
    'composer.lock':
        const FileIconData(icon: Icons.lock, color: Color(0xFF889BBA)),

    // Ruby
    'rails': const FileIconData(icon: Icons.code, color: Color(0xFFCC0000)),

    // Laravel
    'artisan': const FileIconData(icon: Icons.code, color: Color(0xFFCC0000)),

    // CakePHP
    'cakefile':
        const FileIconData(icon: Icons.code, color: Color(0xFFCA422C)),

    // Symfony
    '.symfony':
        const FileIconData(icon: Icons.code, color: Color(0xFF1A1C1E)),

    // Django
    'manage.py': const FileIconData(icon: Icons.code, color: Color(0xFF0C4B33)),

    // Flask
    'flask': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),

    // Spring
    'application.properties':
        const FileIconData(icon: Icons.code, color: Color(0xFF6DB33F)),
    'application.yml':
        const FileIconData(icon: Icons.code, color: Color(0xFF6DB33F)),
    'application.yaml':
        const FileIconData(icon: Icons.code, color: Color(0xFF6DB33F)),

    // Spring Boot
    'pom.xml': const FileIconData(icon: Icons.code, color: Color(0xFF6DB33F)),
    'build.gradle':
        const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),
    'build.gradle.kts':
        const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),

    // Gradle
    'gradle-wrapper.properties':
        const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),
    'settings.gradle':
        const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),

    // Maven
    'mvnw': const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),
    'maven-wrapper.properties':
        const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),

    // .NET
    'global.json': const FileIconData(icon: Icons.code, color: Color(0xFF512BD4)),
    'web.config':
        const FileIconData(icon: Icons.code, color: Color(0xFF512BD4)),

    // Webpack
    'webpack.config.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF8DD6F9)),
    'webpack.config.ts':
        const FileIconData(icon: Icons.code, color: Color(0xFF8DD6F9)),
    'webpack.dev.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF8DD6F9)),
    'webpack.prod.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF8DD6F9)),

    // Vite
    'vite.config.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF646CFF)),
    'vite.config.ts':
        const FileIconData(icon: Icons.code, color: Color(0xFF646CFF)),

    // Rollup
    'rollup.config.js':
        const FileIconData(icon: Icons.code, color: Color(0xFFEF3335)),

    // Babel
    '.babelrc':
        const FileIconData(icon: Icons.code, color: Color(0xFFDE0123)),
    'babel.config.js':
        const FileIconData(icon: Icons.code, color: Color(0xFFDE0123)),

    // Jest
    'jest.config.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF99425B)),
    'jest.config.ts':
        const FileIconData(icon: Icons.code, color: Color(0xFF99425B)),

    // Caddyfile
    'caddyfile': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),

    // Plop
    'plopfile.js': const FileIconData(icon: Icons.code, color: Color(0xFF1CBEFF)),

    // PostCSS
    'postcss.config.js':
        const FileIconData(icon: Icons.code, color: Color(0xFFDD3A0A)),

    // Stylelint
    '.stylelintrc':
        const FileIconData(icon: Icons.code, color: Color(0xFF263238)),

    // Flow
    '.flowconfig': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),

    // Yarn
    '.yarnrc.yml': const FileIconData(icon: Icons.code, color: Color(0xFF2C8EBB)),

    // Codeowners
    'codeowners':
        const FileIconData(icon: Icons.account_tree, color: Color(0xFFF1502F)),

    // Procfile
    'procfile': const FileIconData(icon: Icons.code, color: Color(0xFF3C2E97)),

    // Nodemon
    '.nodemonignore':
        const FileIconData(icon: Icons.code, color: Color(0xFF4D6184)),

    // Commitlint
    '.commitlintrc':
        const FileIconData(icon: Icons.code, color: Color(0xFF3352A5)),

    // Renovate
    '.renovaterc':
        const FileIconData(icon: Icons.code, color: Color(0xFF1389B3)),

    // Snyk
    '.snyk': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),

    // TSLint
    '.tslint.json':
        const FileIconData(icon: Icons.code, color: Color(0xFF9C183A)),

    // ESLint
    '.eslintrc.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF4B32C3)),
    '.eslintrc.json':
        const FileIconData(icon: Icons.code, color: Color(0xFF4B32C3)),
    '.eslintrc.cjs':
        const FileIconData(icon: Icons.code, color: Color(0xFF4B32C3)),

    // Prettier
    '.prettierrc.yaml':
        const FileIconData(icon: Icons.format_paint, color: Color(0xFF4285F4)),
    '.prettierrc.toml':
        const FileIconData(icon: Icons.format_paint, color: Color(0xFF4285F4)),

    // Husky
    '.huskyrc': const FileIconData(icon: Icons.code, color: Color(0xFF42A5F5)),
    '.huskyrc.js':
        const FileIconData(icon: Icons.code, color: Color(0xFF42A5F5)),
    '.huskyrc.json':
        const FileIconData(icon: Icons.code, color: Color(0xFF42A5F5)),
    '.huskyrc.cjs':
        const FileIconData(icon: Icons.code, color: Color(0xFF42A5F5)),

    // Lint-staged
    '.lintstagedrc':
        const FileIconData(icon: Icons.code, color: Color(0xFF4D6184)),

    // Commitizen
    '.commitizen':
        const FileIconData(icon: Icons.code, color: Color(0xFFF6E0FF)),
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
    'pug': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFFA86454)),
    'hbs': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFFE04B34)),

    // JavaScript
    'js': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'jsx': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'mjs': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'cjs': const FileIconData(icon: Icons.javascript, color: Color(0xFFF7DF1E)),
    'ejs': const FileIconData(icon: Icons.code, color: Color(0xFFF7DF1E)),

    // TypeScript
    'ts': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),
    'tsx': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),
    'd.ts': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),

    // CoffeeScript
    'coffee': const FileIconData(icon: Icons.code, color: Color(0xFF2F363D)),
    'cson': const FileIconData(icon: Icons.code, color: Color(0xFF2F363D)),
    'litcoffee': const FileIconData(icon: Icons.code, color: Color(0xFF2F363D)),

    // Dart
    'dart': const FileIconData(icon: Icons.code, color: Color(0xFF0175C2)),

    // Python
    'py': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyc': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyw': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyi': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),
    'pyt': const FileIconData(icon: Icons.code, color: Color(0xFF3572A5)),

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
    'cs': const FileIconData(icon: Icons.code, color: Color(0xFF68217A)),
    'csx': const FileIconData(icon: Icons.code, color: Color(0xFF68217A)),

    // VB.NET
    'vb': const FileIconData(icon: Icons.code, color: Color(0xFF9C64B2)),

    // PHP
    'php': const FileIconData(icon: Icons.code, color: Color(0xFF889BBA)),
    'phtml': const FileIconData(icon: Icons.code, color: Color(0xFF889BBA)),
    'php3': const FileIconData(icon: Icons.code, color: Color(0xFF889BBA)),
    'php4': const FileIconData(icon: Icons.code, color: Color(0xFF889BBA)),
    'php5': const FileIconData(icon: Icons.code, color: Color(0xFF889BBA)),

    // Ruby
    'rb': const FileIconData(icon: Icons.code, color: Color(0xFFCC0000)),
    'erb': const FileIconData(icon: Icons.code, color: Color(0xFFCC0000)),
    'gemspec': const FileIconData(icon: Icons.code, color: Color(0xFFCC0000)),

    // Perl
    'pl': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    'pm': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    't': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),
    'pod': const FileIconData(icon: Icons.code, color: Color(0xFF0298C3)),

    // Lua
    'lua': const FileIconData(icon: Icons.code, color: Color(0xFF000080)),
    'luac': const FileIconData(icon: Icons.code, color: Color(0xFF000080)),

    // Elixir
    'ex': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A82)),
    'exs': const FileIconData(icon: Icons.code, color: Color(0xFF6E3A82)),

    // Erlang
    'erl': const FileIconData(icon: Icons.code, color: Color(0xFFB83998)),
    'hrl': const FileIconData(icon: Icons.code, color: Color(0xFFB83998)),

    // Scala
    'scala': const FileIconData(icon: Icons.code, color: Color(0xFFE77E00)),
    'sc': const FileIconData(icon: Icons.code, color: Color(0xFFE77E00)),

    // Clojure
    'clj': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),
    'cljs': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),
    'cljc': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),

    // Haskell
    'hs': const FileIconData(icon: Icons.code, color: Color(0xFF5D508A)),
    'lhs': const FileIconData(icon: Icons.code, color: Color(0xFF5D508A)),

    // OCaml
    'ml': const FileIconData(icon: Icons.code, color: Color(0xFF3BE5BE)),
    'mli': const FileIconData(icon: Icons.code, color: Color(0xFF3BE5BE)),

    // F#
    'fs': const FileIconData(icon: Icons.code, color: Color(0xFFF4C400)),
    'fsi': const FileIconData(icon: Icons.code, color: Color(0xFFF4C400)),
    'fsx': const FileIconData(icon: Icons.code, color: Color(0xFFF4C400)),

    // Crystal
    'cr': const FileIconData(icon: Icons.code, color: Color(0xFF7F2C2A)),

    // Nim
    'nim': const FileIconData(icon: Icons.code, color: Color(0xFFFFE953)),
    'nims': const FileIconData(icon: Icons.code, color: Color(0xFFFFE953)),
    'nimble': const FileIconData(icon: Icons.code, color: Color(0xFFFFE953)),

    // Julia
    'jl': const FileIconData(icon: Icons.code, color: Color(0xFF9558B2)),

    // R
    'r': const FileIconData(icon: Icons.code, color: Color(0xFF2C6EB9)),
    'rmd': const FileIconData(icon: Icons.code, color: Color(0xFF2C6EB9)),
    'rproj': const FileIconData(icon: Icons.code, color: Color(0xFF2C6EB9)),

    // VHDL
    'vhd': const FileIconData(icon: Icons.code, color: Color(0xFFED8E2F)),
    'vhdl': const FileIconData(icon: Icons.code, color: Color(0xFFED8E2F)),

    // Verilog
    'v': const FileIconData(icon: Icons.code, color: Color(0xFFDDBA73)),
    'sv': const FileIconData(icon: Icons.code, color: Color(0xFFDDBA73)),
    'svh': const FileIconData(icon: Icons.code, color: Color(0xFFDDBA73)),

    // Zig
    'zig': const FileIconData(icon: Icons.code, color: Color(0xFFEC915C)),

    // Nix
    'nix': const FileIconData(icon: Icons.code, color: Color(0xFF7EBAE4)),

    // Elm
    'elm': const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),

    // LiveScript
    'ls': const FileIconData(icon: Icons.code, color: Color(0xFF499886)),

    // Pascal
    'pas': const FileIconData(icon: Icons.code, color: Color(0xFFE3D46C)),
    'p': const FileIconData(icon: Icons.code, color: Color(0xFFE3D46C)),

    // Fortran
    'f90': const FileIconData(icon: Icons.code, color: Color(0xFF734F96)),
    'f': const FileIconData(icon: Icons.code, color: Color(0xFF734F96)),

    // D
    'd': const FileIconData(icon: Icons.code, color: Color(0xFFB03936)),
    'di': const FileIconData(icon: Icons.code, color: Color(0xFFB03936)),

    // Groovy
    'groovy': const FileIconData(icon: Icons.code, color: Color(0xFF4298B8)),
    'gvy': const FileIconData(icon: Icons.code, color: Color(0xFF4298B8)),

    // CMake
    'cmake': const FileIconData(icon: Icons.code, color: Color(0xFF0064CD)),
    'cmake.in': const FileIconData(icon: Icons.code, color: Color(0xFF0064CD)),

    // PostCSS
    'pcss': const FileIconData(icon: Icons.style, color: Color(0xFFDD3A0A)),

    // Svelte
    'svelte': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFFFF3E00)),

    // Vue
    'vue': const FileIconData(icon: Icons.code, color: Color(0xFF41B883)),

    // Angular
    'ng': const FileIconData(icon: Icons.code, color: Color(0xFF1898DF)),
    'ng-template': const FileIconData(icon: Icons.code, color: Color(0xFF1898DF)),

    // Astro
    'astro': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFFB6242C)),

    // Qwik
    'qwik': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFF17B4FF)),

    // Ember
    'gjs': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),
    'gts': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),

    // Solid
    'solid': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFF4B4B51)),

    // Deno
    'deno': const FileIconData(icon: Icons.code, color: Color(0xFF3178C6)),

    // Bun
    'bun': const FileIconData(icon: Icons.code, color: Color(0xFFEA5900)),

    // HCL
    'hcl': const FileIconData(icon: Icons.code, color: Color(0xFF5C6DC2)),
    'tf': const FileIconData(icon: Icons.code, color: Color(0xFF5C6DC2)),

    // Puppet
    'pp': const FileIconData(icon: Icons.code, color: Color(0xFFFBBD02)),

    // Ansible
    'ansible': const FileIconData(icon: Icons.code, color: Color(0xFFEE0000)),

    // SaltStack
    'sls': const FileIconData(icon: Icons.code, color: Color(0xFF98BDBF)),

    // Terraform
    'tfvars': const FileIconData(icon: Icons.tune, color: Color(0xFF9575CD)),

    // YAML
    'yml': const FileIconData(icon: Icons.code, color: Color(0xFFCB171E)),
    'yaml': const FileIconData(icon: Icons.code, color: Color(0xFFCB171E)),

    // JSON
    'json': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'jsonc': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'json5': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'jsonl': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'topojson': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),

    // TOML
    'toml': const FileIconData(icon: Icons.code, color: Color(0xFF9C4F32)),

    // INI
    'ini': const FileIconData(icon: Icons.code, color: Color(0xFFA9C1CD)),
    'cfg': const FileIconData(icon: Icons.code, color: Color(0xFFA9C1CD)),

    // CSV
    'csv': const FileIconData(icon: Icons.table_chart, color: Color(0xFF217346)),

    // XML
    'xml': const FileIconData(icon: Icons.code, color: Color(0xFFEF6D3E)),
    'xsd': const FileIconData(icon: Icons.code, color: Color(0xFFEF6D3E)),
    'xsl': const FileIconData(icon: Icons.code, color: Color(0xFFEF6D3E)),
    'xslt': const FileIconData(icon: Icons.code, color: Color(0xFFEF6D3E)),

    // Properties
    'properties': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),

    // Gradle
    'gradle': const FileIconData(icon: Icons.code, color: Color(0xFF02303A)),

    // SQL
    'sql': const FileIconData(icon: Icons.storage, color: Color(0xFF00758F)),
    'psql': const FileIconData(icon: Icons.storage, color: Color(0xFF00758F)),
    'sqlite': const FileIconData(icon: Icons.storage, color: Color(0xFF00758F)),
    'sqlite3': const FileIconData(icon: Icons.storage, color: Color(0xFF00758F)),

    // GraphQL
    'graphql': const FileIconData(icon: Icons.graphic_eq, color: Color(0xFFE10098)),
    'gql': const FileIconData(icon: Icons.graphic_eq, color: Color(0xFFE10098)),

    // --- MEDIA FILES ---

    // Images
    'png': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'jpeg': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'jpg': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'gif': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'svg': const FileIconData(icon: Icons.image, color: Color(0xFFFFB13B)),
    'ico': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'webp': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'tiff': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'bmp': const FileIconData(icon: Icons.image, color: Color(0xFFA8D8FF)),
    'psd': const FileIconData(icon: Icons.image, color: Color(0xFF330066)),
    'ai': const FileIconData(icon: Icons.image, color: Color(0xFF330066)),
    'eps': const FileIconData(icon: Icons.image, color: Color(0xFF330066)),

    // Audio
    'mp3': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),
    'wav': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),
    'flac': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),
    'aac': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),
    'ogg': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),
    'oga': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),
    'm4a': const FileIconData(icon: Icons.music_note, color: Color(0xFFE54C4A)),

    // Video
    'mp4': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),
    'webm': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),
    'avi': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),
    'mkv': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),
    'mov': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),
    'wmv': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),
    'flv': const FileIconData(icon: Icons.play_circle, color: Color(0xFFE54C4A)),

    // Fonts
    'ttf': const FileIconData(icon: Icons.font_download, color: Color(0xFFA074C4)),
    'otf': const FileIconData(icon: Icons.font_download, color: Color(0xFFA074C4)),
    'woff': const FileIconData(icon: Icons.font_download, color: Color(0xFFA074C4)),
    'woff2': const FileIconData(icon: Icons.font_download, color: Color(0xFFA074C4)),
    'eot': const FileIconData(icon: Icons.font_download, color: Color(0xFFA074C4)),

    // --- ARCHIVE FILES ---
    'zip': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),
    'rar': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),
    '7z': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),
    'tar': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),
    'gz': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),
    'bz2': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),
    'xz': const FileIconData(icon: Icons.folder_zip, color: Color(0xFFFF8F60)),

    // --- DATABASE FILES ---
    'db': const FileIconData(icon: Icons.storage, color: Color(0xFF00758F)),
    'db-journal': const FileIconData(icon: Icons.storage, color: Color(0xFF00758F)),

    // --- CERTIFICATE FILES ---
    'pem': const FileIconData(icon: Icons.security, color: Color(0xFF388E3C)),
    'key': const FileIconData(icon: Icons.security, color: Color(0xFF388E3C)),
    'crt': const FileIconData(icon: Icons.security, color: Color(0xFF388E3C)),
    'cer': const FileIconData(icon: Icons.security, color: Color(0xFF388E3C)),

    // --- LICENSE FILES ---
    'license': const FileIconData(icon: Icons.description, color: Color(0xFF90A4AE)),
    'licence': const FileIconData(icon: Icons.description, color: Color(0xFF90A4AE)),

    // --- BINARY FILES ---
    'bin': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'exe': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'dll': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'so': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'dylib': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'o': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'a': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),
    'lib': const FileIconData(icon: Icons.memory, color: Color(0xFF607D8B)),

    // --- LOG FILES ---
    'log': const FileIconData(icon: Icons.subject, color: Color(0xFF607D8B)),

    // --- TEMP FILES ---
    'tmp': const FileIconData(icon: Icons.delete_sweep, color: Color(0xFF9E9E9E)),
    'temp': const FileIconData(icon: Icons.delete_sweep, color: Color(0xFF9E9E9E)),

    // --- BACKUP FILES ---
    'bak': const FileIconData(icon: Icons.save, color: Color(0xFF9E9E9E)),

    // --- CACHE FILES ---
    'cache': const FileIconData(icon: Icons.cached, color: Color(0xFF9E9E9E)),

    // --- SWAP FILES ---
    'swp': const FileIconData(icon: Icons.delete_sweep, color: Color(0xFF9E9E9E)),

    // --- MAKE FILES ---
    'makefile': const FileIconData(icon: Icons.build, color: Color(0xFF326CE5)),

    // --- SHELL SCRIPTS ---
    'sh': const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    'bash': const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    'zsh': const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    'fish': const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    'csh': const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),
    'ksh': const FileIconData(icon: Icons.terminal, color: Color(0xFF4CAF50)),

    // --- POWER SHELL ---
    'ps1': const FileIconData(icon: Icons.terminal, color: Color(0xFF539FC0)),
    'psm1': const FileIconData(icon: Icons.terminal, color: Color(0xFF539FC0)),
    'psd1': const FileIconData(icon: Icons.terminal, color: Color(0xFF539FC0)),
    'pwsh': const FileIconData(icon: Icons.terminal, color: Color(0xFF539FC0)),

    // --- COMMAND SCRIPTS ---
    'cmd': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
    'bat': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
    'com': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
    'vbs': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
    'vbscript': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
    'wsf': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
    'wsh': const FileIconData(icon: Icons.terminal, color: Color(0xFF607D8B)),
  };

  return langMap[ext];
}
