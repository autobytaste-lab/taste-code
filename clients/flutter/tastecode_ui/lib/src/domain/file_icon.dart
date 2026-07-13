// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
/// File icon mapping backed by brand SVGs from simple-icons.
///
/// Brand icons are sourced from https://github.com/simple-icons/simple-icons
/// (CC0) via `scripts/fetch_simple_icons.sh` and bundled under
/// `assets/file_icons/`. Each entry pairs an SVG asset with a semantic color
/// drawn from the official brand palette. Extensions without a brand icon fall
/// back to a Material [IconData] glyph.
library;

import 'package:flutter/material.dart';
import 'package:flutter_svg/flutter_svg.dart';

/// A structured representation of a file or folder icon.
class FileIconData {
  const FileIconData({
    this.icon,
    this.svgAsset,
    required this.color,
    this.language,
    this.size = 16.0,
  }) : assert(
          icon != null || svgAsset != null,
          'FileIconData requires either an IconData or an svgAsset.',
        );

  /// Optional Material glyph used when no brand SVG is available.
  final IconData? icon;

  /// Optional bundled simple-icons SVG asset path (e.g.
  /// `assets/file_icons/go.svg`). When set, [toIcon] renders the SVG and
  /// ignores [icon].
  final String? svgAsset;

  final Color color;
  final String? language;
  final double size;

  Widget toIcon({Color? overrideColor, double? size}) {
    final s = size ?? this.size;
    final tint = overrideColor ?? color;
    if (svgAsset != null) {
      return SvgPicture.asset(
        svgAsset!,
        width: s,
        height: s,
        // srcIn lets us tint the single-path brand glyph with our brand color
        // (and respect overrideColor), ignoring any fill baked into the SVG.
        colorFilter: ColorFilter.mode(tint, BlendMode.srcIn),
      );
    }
    return Icon(icon, size: s, color: tint);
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

/// Builds a brand [FileIconData] backed by a simple-icons SVG asset.
///
/// [slug] is the filename (without extension) under `assets/file_icons/`.
/// [color] is the official brand color used for tinting and language labels.
FileIconData _brandSvg(String slug, Color color) {
  return FileIconData(svgAsset: 'assets/file_icons/$slug.svg', color: color);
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
    '.gitignore': _brandSvg('git', const Color(0xFFF05032)),
    '.gitkeep': _brandSvg('git', const Color(0xFFF05032)),
    '.gitattributes': _brandSvg('git', const Color(0xFFF05032)),
    '.gitmodules': _brandSvg('git', const Color(0xFFF05032)),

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
    'dockerfile': _brandSvg('docker', const Color(0xFF2496ED)),
    'docker-compose.yml': _brandSvg('docker', const Color(0xFF2496ED)),
    'docker-compose.dev.yml': _brandSvg('docker', const Color(0xFF2496ED)),
    'docker-compose.prod.yml': _brandSvg('docker', const Color(0xFF2496ED)),

    // NPM/Node
    'package.json': _brandSvg('npm', const Color(0xFFCB3837)),
    'package-lock.json': _brandSvg('npm', const Color(0xFFCB3837)),
    'yarn.lock': _brandSvg('yarn', const Color(0xFF2C8EBB)),
    'pnpm-lock.yaml': _brandSvg('pnpm', const Color(0xFFF69220)),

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
    'main.tf': _brandSvg('terraform', const Color(0xFF7B42BC)),
    'terraform.tf': _brandSvg('terraform', const Color(0xFF7B42BC)),
    'variables.tf': _brandSvg('terraform', const Color(0xFF7B42BC)),
    'outputs.tf': _brandSvg('terraform', const Color(0xFF7B42BC)),

    // Kubernetes
    'deployment.yaml': _brandSvg('kubernetes', const Color(0xFF326CE5)),
    'service.yaml': _brandSvg('kubernetes', const Color(0xFF326CE5)),
    'namespace.yaml': _brandSvg('kubernetes', const Color(0xFF326CE5)),

    // Makefile
    'makefile': const FileIconData(icon: Icons.build, color: Color(0xFF326CE5)),
    'gemfile': _brandSvg('ruby', const Color(0xFFCC0000)),
    'gemfile.lock': _brandSvg('ruby', const Color(0xFFCC0000)),

    // ESLint/Prettier
    '.eslintrc': _brandSvg('eslint', const Color(0xFF4B32C3)),
    '.prettierrc': _brandSvg('prettier', const Color(0xFFF7B93E)),
    '.prettierrc.json': _brandSvg('prettier', const Color(0xFFF7B93E)),
    '.prettierrc.js': _brandSvg('prettier', const Color(0xFFF7B93E)),
    '.eslintignore': _brandSvg('eslint', const Color(0xFF4B32C3)),

    // EditorConfig
    '.editorconfig': const FileIconData(
        icon: Icons.format_indent_increase, color: Color(0xFF9E9E9E)),

    // Shell scripts
    '.bashrc': _brandSvg('gnubash', const Color(0xFF4EAA25)),
    '.bash_profile': _brandSvg('gnubash', const Color(0xFF4EAA25)),
    '.zshrc': _brandSvg('gnubash', const Color(0xFF4EAA25)),
    '.zprofile': _brandSvg('gnubash', const Color(0xFF4EAA25)),
    '.profile': _brandSvg('gnubash', const Color(0xFF4EAA25)),

    // Crontab
    'crontab':
        const FileIconData(icon: Icons.schedule, color: Color(0xFF607D8B)),

    // Vagrant
    'vagrantfile': _brandSvg('vagrant', const Color(0xFF1868F2)),

    // CI/CD
    '.travis.yml': _brandSvg('travisci', const Color(0xFF3EAAAF)),
    '.circleci/config.yml': _brandSvg('circleci', const Color(0xFF343434)),
    'jenkinsfile': _brandSvg('jenkins', const Color(0xFFD24939)),

    // Helm
    'chart.yaml': _brandSvg('helm', const Color(0xFF0F1689)),

    // Terraform variables
    'terraform.tfvars': _brandSvg('terraform', const Color(0xFF7B42BC)),
    'auto.tfvars': _brandSvg('terraform', const Color(0xFF7B42BC)),

    // Pulumi
    'Pulumi.yaml': _brandSvg('pulumi', const Color(0xFF8A3391)),
    'Pulumi.dev.yaml': _brandSvg('pulumi', const Color(0xFF8A3391)),

    // Swift Package Manager
    'package.resolved':
        const FileIconData(icon: Icons.extension, color: Color(0xFFF05138)),

    // Scala
    'build.sbt': _brandSvg('scala', const Color(0xFFDC322F)),
    'build.sc': _brandSvg('scala', const Color(0xFFDC322F)),

    // Lua
    'luarc.json': _brandSvg('lua', const Color(0xFF2C2D72)),

    // GraphQL
    'schema.graphql': _brandSvg('graphql', const Color(0xFFE10098)),

    // Vue
    'nuxt.config.js': _brandSvg('nuxt', const Color(0xFF00DC82)),
    'nuxt.config.ts': _brandSvg('nuxt', const Color(0xFF00DC82)),

    // Angular
    '.angular-cli.json': _brandSvg('angular', const Color(0xFFDD0031)),

    // Elm
    'elm.json': _brandSvg('elm', const Color(0xFF60B5CC)),

    // Clojure
    'project.clj': _brandSvg('clojure', const Color(0xFF5881D8)),

    // Crystal
    'shard.yml': _brandSvg('crystal', const Color(0xFF000000)),

    // Perl
    'cpanfile': _brandSvg('perl', const Color(0xFF39457E)),

    // Raku (Perl 6)
    'raku': _brandSvg('perl', const Color(0xFF39457E)),

    // Nim
    'nimble': _brandSvg('nim', const Color(0xFFFFE953)),

    // Julia
    'project.jl': _brandSvg('julia', const Color(0xFF9558B2)),

    // Dart
    'pubspec.yaml': _brandSvg('dart', const Color(0xFF0175C2)),

    // Elixir
    'mix.exs': _brandSvg('elixir', const Color(0xFF4B275F)),
    'mix.lock': _brandSvg('elixir', const Color(0xFF4B275F)),

    // PHP
    'composer.json': _brandSvg('composer', const Color(0xFF885630)),
    'composer.lock': _brandSvg('composer', const Color(0xFF885630)),

    // Ruby
    'rails': _brandSvg('rubyonrails', const Color(0xFFCC0000)),

    // Laravel
    'artisan': _brandSvg('php', const Color(0xFF777BB4)),

    // CakePHP
    'cakefile': _brandSvg('php', const Color(0xFF777BB4)),

    // Symfony
    '.symfony': _brandSvg('php', const Color(0xFF777BB4)),

    // Django
    'manage.py': _brandSvg('python', const Color(0xFF3776AB)),

    // Flask
    'flask': _brandSvg('python', const Color(0xFF3776AB)),

    // Spring
    'application.properties':
        _brandSvg('spring', const Color(0xFF6DB33F)),
    'application.yml': _brandSvg('spring', const Color(0xFF6DB33F)),
    'application.yaml': _brandSvg('spring', const Color(0xFF6DB33F)),

    // Spring Boot
    'pom.xml': _brandSvg('apachemaven', const Color(0xFFC71A36)),
    'build.gradle': _brandSvg('gradle', const Color(0xFF02303A)),
    'build.gradle.kts': _brandSvg('gradle', const Color(0xFF02303A)),

    // Gradle
    'gradle-wrapper.properties': _brandSvg('gradle', const Color(0xFF02303A)),
    'settings.gradle': _brandSvg('gradle', const Color(0xFF02303A)),

    // Maven
    'mvnw': _brandSvg('apachemaven', const Color(0xFFC71A36)),
    'maven-wrapper.properties':
        _brandSvg('apachemaven', const Color(0xFFC71A36)),

    // .NET
    'global.json': _brandSvg('dotnet', const Color(0xFF512BD4)),
    'web.config': _brandSvg('dotnet', const Color(0xFF512BD4)),

    // Webpack
    'webpack.config.js': _brandSvg('webpack', const Color(0xFF1C78C0)),
    'webpack.config.ts': _brandSvg('webpack', const Color(0xFF1C78C0)),
    'webpack.dev.js': _brandSvg('webpack', const Color(0xFF1C78C0)),
    'webpack.prod.js': _brandSvg('webpack', const Color(0xFF1C78C0)),

    // Vite
    'vite.config.js': _brandSvg('vite', const Color(0xFF646CFF)),
    'vite.config.ts': _brandSvg('vite', const Color(0xFF646CFF)),

    // Rollup
    'rollup.config.js': _brandSvg('rollupdotjs', const Color(0xFFEC4A3F)),

    // Babel
    '.babelrc': _brandSvg('babel', const Color(0xFFF9DC3E)),
    'babel.config.js': _brandSvg('babel', const Color(0xFFF9DC3E)),

    // Jest
    'jest.config.js': _brandSvg('jest', const Color(0xFFC21325)),
    'jest.config.ts': _brandSvg('jest', const Color(0xFFC21325)),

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
    '.flowconfig':
        const FileIconData(icon: Icons.code, color: Color(0xFF8C6821)),

    // Yarn
    '.yarnrc.yml': _brandSvg('yarn', const Color(0xFF2C8EBB)),

    // Codeowners
    'codeowners': _brandSvg('git', const Color(0xFFF05032)),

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
    '.eslintrc.js': _brandSvg('eslint', const Color(0xFF4B32C3)),
    '.eslintrc.json': _brandSvg('eslint', const Color(0xFF4B32C3)),
    '.eslintrc.cjs': _brandSvg('eslint', const Color(0xFF4B32C3)),

    // Prettier
    '.prettierrc.yaml': _brandSvg('prettier', const Color(0xFFF7B93E)),
    '.prettierrc.toml': _brandSvg('prettier', const Color(0xFFF7B93E)),

    // Husky
    '.huskyrc':
        const FileIconData(icon: Icons.code, color: Color(0xFF42A5F5)),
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
    'html': _brandSvg('html5', const Color(0xFFE34F26)),
    'htm': _brandSvg('html5', const Color(0xFFE34F26)),
    'xhtml': _brandSvg('html5', const Color(0xFFE34F26)),
    'css': _brandSvg('css', const Color(0xFF1572B6)),
    'scss': _brandSvg('sass', const Color(0xFFCC6699)),
    'sass': _brandSvg('sass', const Color(0xFFCC6699)),
    'less': _brandSvg('less', const Color(0xFF1D365D)),
    'styl': _brandSvg('stylus', const Color(0xFF333333)),
    'pug': _brandSvg('pug', const Color(0xFFA86454)),
    'hbs': _brandSvg('handlebarsdotjs', const Color(0xFF000000)),

    // JavaScript
    'js': _brandSvg('javascript', const Color(0xFFF7DF1E)),
    'jsx': _brandSvg('javascript', const Color(0xFFF7DF1E)),
    'mjs': _brandSvg('javascript', const Color(0xFFF7DF1E)),
    'cjs': _brandSvg('javascript', const Color(0xFFF7DF1E)),
    'ejs': _brandSvg('javascript', const Color(0xFFF7DF1E)),

    // TypeScript
    'ts': _brandSvg('typescript', const Color(0xFF3178C6)),
    'tsx': _brandSvg('typescript', const Color(0xFF3178C6)),
    'd.ts': _brandSvg('typescript', const Color(0xFF3178C6)),

    // CoffeeScript
    'coffee': _brandSvg('coffeescript', const Color(0xFF2F2625)),
    'cson': _brandSvg('coffeescript', const Color(0xFF2F2625)),
    'litcoffee': _brandSvg('coffeescript', const Color(0xFF2F2625)),

    // Dart
    'dart': _brandSvg('dart', const Color(0xFF0175C2)),

    // Python
    'py': _brandSvg('python', const Color(0xFF3776AB)),
    'pyc': _brandSvg('python', const Color(0xFF3776AB)),
    'pyw': _brandSvg('python', const Color(0xFF3776AB)),
    'pyi': _brandSvg('python', const Color(0xFF3776AB)),
    'pyt': _brandSvg('python', const Color(0xFF3776AB)),

    // Java
    'java': _brandSvg('openjdk', const Color(0xFF437291)),
    'jsp': _brandSvg('openjdk', const Color(0xFF437291)),

    // Kotlin
    'kt': _brandSvg('kotlin', const Color(0xFF7F52FF)),
    'kts': _brandSvg('kotlin', const Color(0xFF7F52FF)),

    // Swift
    'swift': _brandSvg('swift', const Color(0xFFF05138)),

    // Objective-C
    'm': const FileIconData(icon: Icons.code, color: Color(0xFF005AB5)),
    'mm': const FileIconData(icon: Icons.code, color: Color(0xFF005AB5)),

    // Go
    'go': _brandSvg('go', const Color(0xFF00ADD8)),

    // Rust
    'rs': _brandSvg('rust', const Color(0xFFDEA584)),

    // C/C++
    'c': _brandSvg('c', const Color(0xFFA8B9CC)),
    'h': _brandSvg('c', const Color(0xFFA8B9CC)),
    'cpp': _brandSvg('cplusplus', const Color(0xFF00599C)),
    'cxx': _brandSvg('cplusplus', const Color(0xFF00599C)),
    'cc': _brandSvg('cplusplus', const Color(0xFF00599C)),
    'hpp': _brandSvg('cplusplus', const Color(0xFF00599C)),
    'hxx': _brandSvg('cplusplus', const Color(0xFF00599C)),
    'h++': _brandSvg('cplusplus', const Color(0xFF00599C)),

    // C#
    'cs': _brandSvg('dotnet', const Color(0xFF512BD4)),
    'csx': _brandSvg('dotnet', const Color(0xFF512BD4)),

    // VB.NET
    'vb': _brandSvg('dotnet', const Color(0xFF512BD4)),

    // PHP
    'php': _brandSvg('php', const Color(0xFF777BB4)),
    'phtml': _brandSvg('php', const Color(0xFF777BB4)),
    'php3': _brandSvg('php', const Color(0xFF777BB4)),
    'php4': _brandSvg('php', const Color(0xFF777BB4)),
    'php5': _brandSvg('php', const Color(0xFF777BB4)),

    // Ruby
    'rb': _brandSvg('ruby', const Color(0xFFCC342D)),
    'erb': _brandSvg('ruby', const Color(0xFFCC342D)),
    'gemspec': _brandSvg('ruby', const Color(0xFFCC342D)),

    // Perl
    'pl': _brandSvg('perl', const Color(0xFF39457E)),
    'pm': _brandSvg('perl', const Color(0xFF39457E)),
    't': _brandSvg('perl', const Color(0xFF39457E)),
    'pod': _brandSvg('perl', const Color(0xFF39457E)),

    // Lua
    'lua': _brandSvg('lua', const Color(0xFF2C2D72)),
    'luac': _brandSvg('lua', const Color(0xFF2C2D72)),

    // Elixir
    'ex': _brandSvg('elixir', const Color(0xFF4B275F)),
    'exs': _brandSvg('elixir', const Color(0xFF4B275F)),

    // Erlang
    'erl': _brandSvg('erlang', const Color(0xFFA90533)),
    'hrl': _brandSvg('erlang', const Color(0xFFA90533)),

    // Scala
    'scala': _brandSvg('scala', const Color(0xFFDC322F)),
    'sc': _brandSvg('scala', const Color(0xFFDC322F)),

    // Clojure
    'clj': _brandSvg('clojure', const Color(0xFF5881D8)),
    'cljs': _brandSvg('clojure', const Color(0xFF5881D8)),
    'cljc': _brandSvg('clojure', const Color(0xFF5881D8)),

    // Haskell
    'hs': _brandSvg('haskell', const Color(0xFF5D4F85)),
    'lhs': _brandSvg('haskell', const Color(0xFF5D4F85)),

    // OCaml
    'ml': _brandSvg('ocaml', const Color(0xFFEC6A0E)),
    'mli': _brandSvg('ocaml', const Color(0xFFEC6A0E)),

    // F#
    'fs': _brandSvg('fsharp', const Color(0xFFB845FC)),
    'fsi': _brandSvg('fsharp', const Color(0xFFB845FC)),
    'fsx': _brandSvg('fsharp', const Color(0xFFB845FC)),

    // Crystal
    'cr': _brandSvg('crystal', const Color(0xFF000000)),

    // Nim
    'nim': _brandSvg('nim', const Color(0xFFFFE953)),
    'nims': _brandSvg('nim', const Color(0xFFFFE953)),
    'nimble': _brandSvg('nim', const Color(0xFFFFE953)),

    // Julia
    'jl': _brandSvg('julia', const Color(0xFF9558B2)),

    // R
    'r': _brandSvg('rdotio', const Color(0xFF276DC3)),
    'rmd': _brandSvg('rdotio', const Color(0xFF276DC3)),
    'rproj': _brandSvg('rdotio', const Color(0xFF276DC3)),

    // VHDL
    'vhd': const FileIconData(icon: Icons.code, color: Color(0xFFED8E2F)),
    'vhdl': const FileIconData(icon: Icons.code, color: Color(0xFFED8E2F)),

    // Verilog
    'v': const FileIconData(icon: Icons.code, color: Color(0xFFDDBA73)),
    'sv': const FileIconData(icon: Icons.code, color: Color(0xFFDDBA73)),
    'svh': const FileIconData(icon: Icons.code, color: Color(0xFFDDBA73)),

    // Zig
    'zig': _brandSvg('zig', const Color(0xFFF7A41D)),

    // Nix
    'nix': const FileIconData(icon: Icons.code, color: Color(0xFF7EBAE4)),

    // Elm
    'elm': _brandSvg('elm', const Color(0xFF60B5CC)),

    // LiveScript
    'ls': const FileIconData(icon: Icons.code, color: Color(0xFF499886)),

    // Pascal
    'pas': const FileIconData(icon: Icons.code, color: Color(0xFFE3D46C)),
    'p': const FileIconData(icon: Icons.code, color: Color(0xFFE3D46C)),

    // Fortran
    'f90': _brandSvg('fortran', const Color(0xFF734F96)),
    'f': _brandSvg('fortran', const Color(0xFF734F96)),

    // D
    'd': const FileIconData(icon: Icons.code, color: Color(0xFFB03936)),
    'di': const FileIconData(icon: Icons.code, color: Color(0xFFB03936)),

    // Groovy
    'groovy': _brandSvg('apachegroovy', const Color(0xFF42944C)),
    'gvy': _brandSvg('apachegroovy', const Color(0xFF42944C)),

    // CMake
    'cmake': const FileIconData(icon: Icons.code, color: Color(0xFF0064CD)),
    'cmake.in': const FileIconData(icon: Icons.code, color: Color(0xFF0064CD)),

    // PostCSS
    'pcss': const FileIconData(icon: Icons.style, color: Color(0xFFDD3A0A)),

    // Svelte
    'svelte': _brandSvg('svelte', const Color(0xFFFF3E00)),

    // Vue
    'vue': _brandSvg('vuedotjs', const Color(0xFF41B883)),

    // Angular
    'ng': _brandSvg('angular', const Color(0xFFDD0031)),
    'ng-template': _brandSvg('angular', const Color(0xFFDD0031)),

    // Astro
    'astro': _brandSvg('astro', const Color(0xFFFF5D01)),

    // Qwik
    'qwik': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFF17B4FF)),

    // Ember
    'gjs': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),
    'gts': const FileIconData(icon: Icons.code, color: Color(0xFF000000)),

    // Solid
    'solid': const FileIconData(icon: Icons.auto_awesome, color: Color(0xFF4B4B51)),

    // Deno
    'deno': _brandSvg('deno', const Color(0xFF000000)),

    // Bun
    'bun': _brandSvg('bun', const Color(0xFF000000)),

    // HCL
    'hcl': _brandSvg('terraform', const Color(0xFF7B42BC)),
    'tf': _brandSvg('terraform', const Color(0xFF7B42BC)),

    // Puppet
    'pp': _brandSvg('puppet', const Color(0xFFFFAE1A)),

    // Ansible
    'ansible': _brandSvg('ansible', const Color(0xFFEE0000)),

    // SaltStack
    'sls': const FileIconData(icon: Icons.code, color: Color(0xFF98BDBF)),

    // Terraform
    'tfvars': _brandSvg('terraform', const Color(0xFF7B42BC)),

    // YAML
    'yml': _brandSvg('yaml', const Color(0xFFCB171E)),
    'yaml': _brandSvg('yaml', const Color(0xFFCB171E)),

    // JSON
    'json': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'jsonc': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'json5': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'jsonl': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),
    'topojson': const FileIconData(icon: Icons.code, color: Color(0xFFF0563C)),

    // TOML
    'toml': _brandSvg('toml', const Color(0xFF9C4F32)),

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
    'gradle': _brandSvg('gradle', const Color(0xFF02303A)),

    // SQL
    'sql': _brandSvg('postgresql', const Color(0xFF4169E1)),
    'psql': _brandSvg('postgresql', const Color(0xFF4169E1)),
    'sqlite': _brandSvg('sqlite', const Color(0xFF003B57)),
    'sqlite3': _brandSvg('sqlite', const Color(0xFF003B57)),

    // GraphQL
    'graphql': _brandSvg('graphql', const Color(0xFFE10098)),
    'gql': _brandSvg('graphql', const Color(0xFFE10098)),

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
    'sh': _brandSvg('gnubash', const Color(0xFF4EAA25)),
    'bash': _brandSvg('gnubash', const Color(0xFF4EAA25)),
    'zsh': _brandSvg('gnubash', const Color(0xFF4EAA25)),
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
