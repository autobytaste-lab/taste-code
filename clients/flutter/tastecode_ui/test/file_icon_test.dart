import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:tastecode_ui/src/domain/file_icon.dart';

void main() {
  group('getFileIcon — SVG brand icons', () {
    test('maps common languages to their brand SVG asset', () {
      expect(getFileIcon('main.go').svgAsset, 'assets/file_icons/go.svg');
      expect(getFileIcon('App.tsx').svgAsset, 'assets/file_icons/typescript.svg');
      expect(getFileIcon('index.js').svgAsset, 'assets/file_icons/javascript.svg');
      expect(getFileIcon('main.py').svgAsset, 'assets/file_icons/python.svg');
      expect(getFileIcon('main.dart').svgAsset, 'assets/file_icons/dart.svg');
      expect(getFileIcon('main.rs').svgAsset, 'assets/file_icons/rust.svg');
      expect(getFileIcon('Component.vue').svgAsset, 'assets/file_icons/vuedotjs.svg');
    });

    test('special files resolve before extension lookup', () {
      // Dockerfile (name-based) → docker.svg, not a generic code glyph.
      expect(getFileIcon('Dockerfile').svgAsset, 'assets/file_icons/docker.svg');
      // package.json (name-based) → npm.svg.
      expect(getFileIcon('package.json').svgAsset, 'assets/file_icons/npm.svg');
      // pubspec.yaml (name-based) → dart.svg.
      expect(getFileIcon('pubspec.yaml').svgAsset, 'assets/file_icons/dart.svg');
    });

    test('keeps a Material glyph fallback for extensions without a brand icon', () {
      final icon = getFileIcon('unknown.xyz');
      expect(icon.svgAsset, isNull);
      expect(icon.icon, isNotNull);
    });

    test('folders never resolve to an SVG asset', () {
      expect(getFileIcon('src').svgAsset, isNull);
      expect(getFileIcon('src').icon, Icons.folder_outlined);
      expect(getFileIcon('assets').svgAsset, isNull);
    });

    test('toIcon renders an SvgPicture when an asset is set', () {
      final widget = getFileIcon('main.go').toIcon();
      expect(widget.runtimeType.toString(), 'SvgPicture');
    });

    test('toIcon renders a Material Icon for fallback entries', () {
      final widget = getFileIcon('unknown.xyz').toIcon();
      expect(widget, isA<Icon>());
    });

    test('overrideColor and size are honored by toIcon', () {
      const override = Color(0xFF112233);
      final widget = getFileIcon('main.go').toIcon(
        overrideColor: override,
        size: 24,
      ) as dynamic;
      // SvgPicture exposes width/height; colorFilter carries the tint.
      expect(widget.width, 24);
      expect(widget.height, 24);
      // The colorFilter string renders the tint as normalized RGB floats.
      // Color(0xFF112233) ≈ red 0.067, green 0.133, blue 0.200.
      final filter = widget.colorFilter.toString();
      expect(filter, contains('BlendMode.srcIn'));
      expect(filter, contains('red: 0.0667'));
      expect(filter, contains('blue: 0.2000'));
    });
  });

  group('getLanguageForExtension', () {
    test('maps common extensions to language names', () {
      expect(getLanguageForExtension('main.go'), 'Go');
      expect(getLanguageForExtension('App.tsx'), 'TypeScript');
      expect(getLanguageForExtension('index.js'), 'JavaScript');
      expect(getLanguageForExtension('main.py'), 'Python');
      expect(getLanguageForExtension('main.dart'), 'Dart');
      expect(getLanguageForExtension('main.rs'), 'Rust');
      expect(getLanguageForExtension('styles.css'), 'CSS');
      expect(getLanguageForExtension('config.yml'), 'YAML');
    });

    test('returns null for unknown extensions', () {
      expect(getLanguageForExtension('readme'), isNull);
      expect(getLanguageForExtension('file.xyzunknown'), isNull);
    });

    test('returns null for names without an extension', () {
      expect(getLanguageForExtension('Makefile'), isNull);
    });
  });

  group('FileIconData', () {
    test('requires either an icon or an svgAsset', () {
      expect(
        () => FileIconData(color: Colors.red),
        throwsA(isA<AssertionError>()),
      );
    });

    test('accepts icon-only construction (folder case)', () {
      const data = FileIconData(icon: Icons.folder_outlined, color: Colors.blue);
      expect(data.icon, Icons.folder_outlined);
      expect(data.svgAsset, isNull);
      expect(data.color, Colors.blue);
    });
  });
}
