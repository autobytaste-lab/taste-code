#!/usr/bin/env python3
"""Focused tests for the Flutter architecture guard."""

from __future__ import annotations

import os
import sys
import tempfile
import unittest
from pathlib import Path


SCRIPT_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPT_DIR))

import check_flutter_large_file_refactor as guard  # noqa: E402


class FlutterArchitectureGuardTest(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary_directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary_directory.cleanup)
        self.repo_root = Path(self.temporary_directory.name)
        self.app_root = self.repo_root / guard.FLUTTER_APP_REL
        self.source_root = self.repo_root / guard.FLUTTER_SOURCE_REL

    def write_repo_file(self, relative_path: str, text: str) -> Path:
        path = self.repo_root / relative_path
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding='utf-8')
        return path

    def write_source_file(self, relative_path: str, text: str) -> Path:
        return self.write_repo_file(
            (guard.FLUTTER_SOURCE_REL / relative_path).as_posix(), text
        )

    def seed_boundary_fixture(self) -> None:
        for relative_path in guard.EXPECTED_FILES:
            header = guard._expected_part_header(relative_path)
            self.write_repo_file(relative_path, f'{header}\n')

        boundary_sources = set(guard.MOVED_DECLARATIONS) | set(
            guard.ENTRY_DECLARATIONS
        )
        for relative_path in boundary_sources:
            declarations = guard.ENTRY_DECLARATIONS.get(relative_path, ())
            text = '// boundary fixture\n'
            text += ''.join(f'{declaration} {{}}\n' for declaration in declarations)
            self.write_repo_file(relative_path, text)

    def test_default_root_does_not_depend_on_current_working_directory(self) -> None:
        original_cwd = Path.cwd()
        self.addCleanup(os.chdir, original_cwd)
        os.chdir(self.repo_root)

        self.assertEqual(
            guard.default_repo_root(),
            SCRIPT_DIR.parent,
        )

    def test_original_declaration_boundaries_are_retained(self) -> None:
        self.seed_boundary_fixture()
        self.assertEqual(guard.check_declaration_boundaries(self.repo_root), [])

        source = next(iter(guard.MOVED_DECLARATIONS))
        with (self.repo_root / source).open('a', encoding='utf-8') as handle:
            handle.write('class ChatConversation {}\n')

        violations = guard.check_declaration_boundaries(self.repo_root)
        self.assertTrue(
            any('class ChatConversation still appears' in item for item in violations)
        )

    def test_new_handwritten_file_cannot_exceed_default_limit(self) -> None:
        self.write_source_file('data/new_model.dart', '// line\n' * 800)
        self.assertEqual(
            guard.check_file_size_policy(self.source_root, budgets={}), []
        )

        self.write_source_file('data/new_model.dart', '// line\n' * 801)
        violations = guard.check_file_size_policy(self.source_root, budgets={})
        self.assertTrue(any('limited to 800' in item for item in violations))

    def test_generated_source_is_excluded_from_line_limit(self) -> None:
        self.write_source_file('generated/proto/large.pb.dart', '// line\n' * 1200)
        self.assertEqual(
            guard.check_file_size_policy(self.source_root, budgets={}), []
        )

    def test_legacy_budget_is_a_cap(self) -> None:
        self.write_source_file('data/legacy.dart', '// line\n' * 851)
        self.assertEqual(
            guard.check_file_size_policy(
                self.source_root, budgets={'data/legacy.dart': 900}
            ),
            [],
        )

        self.write_source_file('data/legacy.dart', '// line\n' * 901)
        violations = guard.check_file_size_policy(
            self.source_root, budgets={'data/legacy.dart': 900}
        )
        self.assertTrue(any('ratcheting legacy cap of 900' in item for item in violations))

    def test_legacy_allowance_must_be_removed_at_default_limit(self) -> None:
        self.write_source_file('data/legacy.dart', '// line\n' * 800)
        violations = guard.check_file_size_policy(
            self.source_root, budgets={'data/legacy.dart': 900}
        )
        self.assertTrue(any('remove its legacy allowance' in item for item in violations))

    def test_missing_legacy_file_is_a_stale_allowance(self) -> None:
        self.source_root.mkdir(parents=True)
        violations = guard.check_file_size_policy(
            self.source_root, budgets={'data/deleted.dart': 900}
        )
        self.assertTrue(any('references missing file' in item for item in violations))

    def test_backup_source_file_is_rejected(self) -> None:
        self.write_source_file('components/widget.dart.bak', 'backup\n')
        violations = guard.check_backup_files(self.app_root)
        self.assertEqual(len(violations), 1)
        self.assertIn('components/widget.dart.bak', violations[0])

    def test_backup_outside_lib_is_also_rejected(self) -> None:
        self.write_repo_file(
            (guard.FLUTTER_APP_REL / 'macos/Runner/config.bak').as_posix(),
            'backup\n',
        )
        violations = guard.check_backup_files(self.app_root)
        self.assertEqual(len(violations), 1)
        self.assertIn('macos/Runner/config.bak', violations[0])

    def test_part_file_must_be_registered_by_its_owner(self) -> None:
        self.write_source_file('tastecode_ui.dart', '// composition root\n')
        self.write_source_file(
            'components/provider/view.dart',
            "part of '../../tastecode_ui.dart';\n",
        )

        violations = guard.check_part_registration(self.source_root)
        self.assertEqual(len(violations), 1)
        self.assertIn('must be registered exactly once', violations[0])

    def test_registered_part_must_point_back_to_its_owner(self) -> None:
        self.write_source_file(
            'tastecode_ui.dart',
            "part 'components/provider/view.dart';\n",
        )
        self.write_source_file(
            'components/provider/view.dart',
            "part of '../../other.dart';\n",
        )
        self.write_source_file('other.dart', '// another root\n')

        violations = guard.check_part_registration(self.source_root)
        self.assertTrue(any('points to' in item for item in violations))

    def test_part_registration_passes_when_owner_and_part_agree(self) -> None:
        self.write_source_file(
            'tastecode_ui.dart',
            "part 'components/provider/view.dart';\n",
        )
        self.write_source_file(
            'components/provider/view.dart',
            "part of '../../tastecode_ui.dart';\n",
        )

        self.assertEqual(guard.check_part_registration(self.source_root), [])

    def test_downward_layer_dependency_is_allowed(self) -> None:
        self.write_source_file('domain/model.dart', 'class Model {}\n')
        self.write_source_file(
            'data/repository.dart', "import '../domain/model.dart';\n"
        )

        self.assertEqual(
            guard.check_layer_dependencies(
                self.source_root, exceptions=frozenset()
            ),
            [],
        )

    def test_exception_allows_only_its_exact_dependency(self) -> None:
        self.write_source_file('data/value.dart', 'class Value {}\n')
        self.write_source_file(
            'domain/legacy.dart', "import '../data/value.dart';\n"
        )
        self.write_source_file(
            'domain/new_violation.dart', "import '../data/value.dart';\n"
        )
        exception = frozenset({('domain/legacy.dart', 'data/value.dart')})

        violations = guard.check_layer_dependencies(
            self.source_root, exceptions=exception
        )
        self.assertEqual(len(violations), 1)
        self.assertIn('domain/new_violation.dart', violations[0])
        self.assertNotIn('domain/legacy.dart', violations[0])

    def test_removed_dependency_makes_exception_stale(self) -> None:
        self.write_source_file('data/value.dart', 'class Value {}\n')
        self.write_source_file('domain/legacy.dart', 'class Legacy {}\n')
        exception = frozenset({('domain/legacy.dart', 'data/value.dart')})

        violations = guard.check_layer_dependencies(
            self.source_root, exceptions=exception
        )
        self.assertTrue(any('stale dependency exception' in item for item in violations))

    def test_new_source_directory_is_rejected(self) -> None:
        self.write_source_file('misc/helper.dart', 'class Helper {}\n')
        violations = guard.check_layer_dependencies(
            self.source_root, exceptions=frozenset()
        )
        self.assertTrue(any('outside the documented source layers' in item for item in violations))

    def test_same_package_import_cannot_escape_source_layers(self) -> None:
        self.write_source_file(
            'data/repository.dart', "import 'package:tastecode_ui/main.dart';\n"
        )
        violations = guard.check_layer_dependencies(
            self.source_root, exceptions=frozenset()
        )
        self.assertTrue(any('escapes lib/src' in item for item in violations))

    def test_same_package_parent_segments_cannot_bypass_layers(self) -> None:
        self.write_source_file('app/shell.dart', 'class Shell {}\n')
        self.write_source_file(
            'domain/policy.dart',
            "import 'package:tastecode_ui/src/domain/../app/shell.dart';\n",
        )
        violations = guard.check_layer_dependencies(
            self.source_root, exceptions=frozenset()
        )
        self.assertTrue(any('(domain) -> app/shell.dart (app)' in item for item in violations))


if __name__ == '__main__':
    unittest.main()
