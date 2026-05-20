import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/main.dart';

void main() {
  group('skill marketplace models', () {
    test('parses catalog, bundle, and skill entries', () {
      final catalog = SkillMarketplaceCatalog.fromJson({
        'repository': 'owner/repo',
        'ref': 'main',
        'source': '/tmp/repo',
        'warnings': ['missing license'],
        'bundles': [
          {
            'name': 'starter',
            'description': 'Starter bundle',
            'source': '.claude-plugin/marketplace.json',
            'strict': true,
            'skills': ['skills/review'],
          },
        ],
        'skills': [
          {
            'id': 'owner/repo:skills/review',
            'name': 'Review Skill',
            'slug': 'review-skill',
            'description': 'Reviews code',
            'repository': 'owner/repo',
            'ref': 'main',
            'path': 'skills/review',
            'bundle': 'starter',
            'license': 'MIT',
            'has_scripts': true,
            'has_assets': false,
            'warnings': ['contains scripts'],
          },
        ],
      });

      expect(catalog.repository, 'owner/repo');
      expect(catalog.ref, 'main');
      expect(catalog.warnings, ['missing license']);
      expect(catalog.bundles.single.name, 'starter');
      expect(catalog.bundles.single.strict, isTrue);
      expect(catalog.skills.single.displayName, 'Review Skill');
      expect(catalog.skills.single.path, 'skills/review');
      expect(catalog.skills.single.hasScripts, isTrue);
      expect(catalog.skills.single.warnings, ['contains scripts']);
    });

    test('parses install result', () {
      final result = SkillMarketplaceInstallResult.fromJson({
        'installed': [
          {
            'id': 'review-skill',
            'name': 'Review Skill',
            'description': 'Reviews code',
            'source': 'project',
            'path': '.tastecode/skills/review-skill/SKILL.md',
          },
        ],
        'warnings': ['one skipped'],
      });

      expect(result.installed.single.id, 'review-skill');
      expect(result.installed.single.name, 'Review Skill');
      expect(result.warnings, ['one skipped']);
    });
  });
}
