#!/usr/bin/env python3
"""Enforce maintainable Flutter source boundaries and architecture budgets."""

from __future__ import annotations

import argparse
import re
import sys
from collections.abc import Iterable, Mapping
from pathlib import Path, PurePosixPath


REPO_ROOT = Path(__file__).resolve().parents[1]
FLUTTER_APP_REL = Path('clients/flutter/tastecode_ui')
FLUTTER_SOURCE_REL = FLUTTER_APP_REL / 'lib/src'
DEFAULT_MAX_LOC = 800

# These caps freeze the current debt. New handwritten files use DEFAULT_MAX_LOC.
# Lower a cap whenever its file shrinks. Once a file reaches DEFAULT_MAX_LOC,
# remove its allowance; keeping a stale allowance is an error.
LEGACY_FILE_BUDGETS: dict[str, int] = {
    'app/taste_code_home_chat_history.dart': 1196,
    'app/taste_code_home_projects_attachments.dart': 913,
    'app/taste_code_home_settings.dart': 908,
    'app/taste_code_home_turn_events.dart': 1082,
    'components/composer/composer.dart': 864,
    'components/composer/composer_actions.dart': 879,
    'components/composer/composer_gsd.dart': 1663,
    'components/composer/composer_menus.dart': 1176,
    'components/conversation/conversation_activity.dart': 1095,
    'components/conversation/conversation_markdown.dart': 2606,
    'components/conversation/conversation_message.dart': 1461,
    'components/plugin/mcp_marketplace_beginner_view.dart': 824,
    'components/plugin/mcp_provider_widgets.dart': 1270,
    'components/plugin/plugin_marketplace_page.dart': 2244,
    'components/plugin/plugin_sidebar_panel.dart': 820,
    'components/review_panel/review_panel.dart': 1073,
    'components/review_panel/review_panel_browser.dart': 1068,
    'components/review_panel/review_panel_diff.dart': 1105,
    'components/review_panel/review_panel_mermaid.dart': 1509,
    'components/right_sidebar/right_sidebar.dart': 852,
    'components/runtime/server_control.dart': 1136,
    'components/skills/skills_manager_page.dart': 1462,
    'components/terminal/terminal_panel.dart': 966,
    'data/chat_performance_diagnostics.dart': 1050,
    'data/runtime_api_client.dart': 855,
    'data/runtime_models_api.dart': 2825,
    'data/runtime_models_git.dart': 821,
    'data/runtime_models_runtime.dart': 1078,
    'data/runtime_models_settings.dart': 1308,
    'data/runtime_models_workforce.dart': 1979,
    'domain/browser_preview.dart': 1535,
    'domain/file_icon.dart': 1230,
}

EXPECTED_FILES = (
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel_workspace.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel_tabs.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel_browser.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel_artifacts.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel_mermaid.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel_diff.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_actions.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_gsd.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_welcome.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_input.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_footer.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_menus.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer_attachments.dart',
)

MOVED_DECLARATIONS = {
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart': (
        'class ChatConversation',
        'class TasteCodeApi',
        'class WorkspaceSettingsEnvelope',
        'class RuntimeProviderChoice',
        'class RuntimeDiff',
        'class RuntimeEvent',
        'class RuntimeWorkforce',
    ),
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart': (
        'class _WorkspaceFilesPanel',
        'enum ReviewPanelMode',
        'class _BrowserLauncherView',
        'class _MarkdownArtifactView',
        'class _MermaidDiagramCard',
        'class _ReviewDiffView',
    ),
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer.dart': (
        'class _SlashCommandGuideEntry',
        'class _GSDProductBuilderLanding',
        'class _NewChatWelcomeBanner',
        'class _ComposerTextInput',
        'class _ComposerFooter',
        'class _WorkflowModeMenu',
        'class _AttachmentStrip',
    ),
}

ENTRY_DECLARATIONS = {
    'clients/flutter/tastecode_ui/lib/src/components/review_panel/review_panel.dart': (
        'class _ReviewPanel',
    ),
    'clients/flutter/tastecode_ui/lib/src/components/composer/composer.dart': (
        'class _Composer',
    ),
}

# Same-layer imports are always allowed. The root tastecode_ui.dart library is
# the composition root and may depend on every layer. All other dependencies
# must point to one of the layers listed here.
ALLOWED_LAYER_IMPORTS: dict[str, frozenset[str]] = {
    'generated': frozenset(),
    'design': frozenset(),
    'domain': frozenset({'design'}),
    'data': frozenset({'design', 'domain', 'generated'}),
    'auth': frozenset({'data', 'design', 'domain'}),
    'audio': frozenset({'data', 'design', 'domain'}),
    'features': frozenset({'audio', 'auth', 'data', 'design', 'domain'}),
    'components': frozenset(
        {'audio', 'auth', 'data', 'design', 'domain', 'features'}
    ),
    'app': frozenset(
        {
            'audio',
            'auth',
            'components',
            'data',
            'design',
            'domain',
            'features',
            'generated',
        }
    ),
}

# Exact source/target pairs keep the current dependency debt visible without
# permitting another import in the same forbidden direction. Remove an entry
# as soon as the corresponding import is removed.
LAYER_IMPORT_EXCEPTIONS: frozenset[tuple[str, str]] = frozenset(
    {
        ('domain/presentation_helpers.dart', 'app/toast.dart'),
        ('domain/presentation_helpers.dart', 'data/diff_models.dart'),
        ('domain/presentation_helpers.dart', 'data/runtime_models.dart'),
        ('domain/presentation_helpers.dart', 'data/sidebar_project.dart'),
        ('domain/presentation_helpers.dart', 'data/todo_models.dart'),
        ('domain/presentation_helpers.dart', 'data/turn_summary.dart'),
        ('domain/workflow_modes.dart', 'data/file_entry.dart'),
    }
)

_DEPENDENCY_URI_RE = re.compile(r"['\"]([^'\"]+)['\"]")
_PART_DIRECTIVE_RE = re.compile(
    r"^\s*part\s+(?!of\b)['\"]([^'\"]+)['\"]\s*;",
    re.MULTILINE,
)
_PART_OF_DIRECTIVE_RE = re.compile(
    r"^\s*part\s+of\s+['\"]([^'\"]+)['\"]\s*;",
    re.MULTILINE,
)
_BACKUP_SCAN_IGNORED_DIRS = frozenset(
    {'.dart_tool', '.symlinks', 'Pods', 'build', 'ephemeral'}
)


def default_repo_root() -> Path:
    """Return the repository root independently of the caller's cwd."""

    return REPO_ROOT


def _read(repo_root: Path, relative_path: str) -> str:
    return (repo_root / relative_path).read_text(encoding='utf-8')


def _expected_part_header(relative_path: str) -> str:
    if '/data/runtime_models_' in relative_path:
        return "part of 'runtime_models.dart';"
    # Every other expected part is owned by `lib/src/tastecode_ui.dart`. Parts
    # now live in domain subfolders (e.g. components/composer/), so the relative
    # climb back to the owner depends on the path depth beneath `lib/src`.
    src_marker = 'lib/src/'
    src_index = relative_path.find(src_marker)
    tail = (
        relative_path[src_index + len(src_marker) :]
        if src_index != -1
        else relative_path
    )
    depth = tail.count('/')
    return f"part of '{'../' * depth}tastecode_ui.dart';"


def check_declaration_boundaries(repo_root: Path) -> list[str]:
    """Retain the original mechanical split declaration checks."""

    violations: list[str] = []
    for relative_path in EXPECTED_FILES:
        path = repo_root / relative_path
        if not path.is_file():
            violations.append(f'[boundary] missing expected file: {relative_path}')
            continue
        expected = _expected_part_header(relative_path)
        first_lines = _read(repo_root, relative_path).splitlines()[:3]
        if expected not in first_lines:
            violations.append(
                f'[boundary] {relative_path} must start with {expected!r}'
            )

    for relative_path, declarations in MOVED_DECLARATIONS.items():
        path = repo_root / relative_path
        if not path.is_file():
            violations.append(f'[boundary] missing source file: {relative_path}')
            continue
        text = _read(repo_root, relative_path)
        for declaration in declarations:
            if declaration in text:
                violations.append(
                    f'[boundary] {declaration} still appears in {relative_path}'
                )

    for relative_path, declarations in ENTRY_DECLARATIONS.items():
        path = repo_root / relative_path
        if not path.is_file():
            if not any(relative_path in item for item in violations):
                violations.append(f'[boundary] missing entry file: {relative_path}')
            continue
        text = _read(repo_root, relative_path)
        for declaration in declarations:
            if declaration not in text:
                violations.append(
                    f'[boundary] {declaration} is missing from {relative_path}'
                )
    return violations


def _handwritten_dart_files(source_root: Path) -> Iterable[tuple[str, Path]]:
    for path in sorted(source_root.rglob('*.dart')):
        relative_path = path.relative_to(source_root)
        if relative_path.parts and relative_path.parts[0] == 'generated':
            continue
        yield relative_path.as_posix(), path


def _physical_line_count(path: Path) -> int:
    return len(path.read_text(encoding='utf-8').splitlines())


def check_file_size_policy(
    source_root: Path,
    *,
    budgets: Mapping[str, int] = LEGACY_FILE_BUDGETS,
    max_loc: int = DEFAULT_MAX_LOC,
) -> list[str]:
    """Enforce the default limit and explicit, removable legacy caps."""

    violations: list[str] = []
    seen: set[str] = set()
    for relative_path, path in _handwritten_dart_files(source_root):
        line_count = _physical_line_count(path)
        allowance = budgets.get(relative_path)
        if allowance is None:
            if line_count > max_loc:
                violations.append(
                    f'[size] {relative_path} has {line_count} lines; '
                    f'new handwritten files are limited to {max_loc}'
                )
            continue

        seen.add(relative_path)
        if allowance <= max_loc:
            violations.append(
                f'[size] invalid legacy allowance for {relative_path}: '
                f'{allowance} must be greater than {max_loc}'
            )
        if line_count <= max_loc:
            violations.append(
                f'[size] {relative_path} is now {line_count} lines; remove its '
                f'legacy allowance because the default limit is {max_loc}'
            )
        elif line_count > allowance:
            violations.append(
                f'[size] {relative_path} has {line_count} lines, above its '
                f'ratcheting legacy cap of {allowance}'
            )

    for stale_path in sorted(set(budgets) - seen):
        violations.append(
            f'[size] legacy allowance references missing file: {stale_path}; '
            'remove the allowance'
        )
    return violations


def check_backup_files(app_root: Path) -> list[str]:
    """Reject backup artifacts in repository-owned Flutter source areas."""

    violations: list[str] = []
    for path in sorted(app_root.rglob('*.bak')):
        relative_path = path.relative_to(app_root)
        if _BACKUP_SCAN_IGNORED_DIRS.intersection(relative_path.parts):
            continue
        if path.is_file():
            violations.append(
                '[backup] remove backup source file: '
                f'{relative_path.as_posix()}'
            )
    return violations


def _path_within(path: Path, root: Path) -> bool:
    try:
        path.resolve().relative_to(root.resolve())
    except ValueError:
        return False
    return True


def check_part_registration(source_root: Path) -> list[str]:
    """Ensure every URI-based part is owned exactly once and points back."""

    violations: list[str] = []
    source_files = dict(_handwritten_dart_files(source_root))
    source_text = {
        relative_path: path.read_text(encoding='utf-8')
        for relative_path, path in source_files.items()
    }

    for part_relative, part_path in source_files.items():
        part_of_match = _PART_OF_DIRECTIVE_RE.search(source_text[part_relative])
        if part_of_match is None:
            continue
        owner_uri = part_of_match.group(1)
        owner_path = (part_path.parent / owner_uri).resolve()
        if not _path_within(owner_path, source_root) or not owner_path.is_file():
            violations.append(
                f'[part] {part_relative} points to missing or invalid owner '
                f'{owner_uri}'
            )
            continue
        owner_relative = owner_path.relative_to(source_root.resolve()).as_posix()
        registered_uri = part_path.resolve().relative_to(owner_path.parent).as_posix()
        registrations = _PART_DIRECTIVE_RE.findall(
            source_text.get(owner_relative, owner_path.read_text(encoding='utf-8'))
        )
        count = registrations.count(registered_uri)
        if count != 1:
            violations.append(
                f'[part] {part_relative} must be registered exactly once by '
                f'{owner_relative}; found {count}'
            )

    for owner_relative, owner_path in source_files.items():
        for part_uri in _PART_DIRECTIVE_RE.findall(source_text[owner_relative]):
            part_path = (owner_path.parent / part_uri).resolve()
            if not _path_within(part_path, source_root) or not part_path.is_file():
                violations.append(
                    f'[part] {owner_relative} registers missing or invalid part '
                    f'{part_uri}'
                )
                continue
            part_text = part_path.read_text(encoding='utf-8')
            part_of_match = _PART_OF_DIRECTIVE_RE.search(part_text)
            if part_of_match is None:
                violations.append(
                    f'[part] {part_uri} registered by {owner_relative} has no '
                    'URI-based part-of directive'
                )
                continue
            declared_owner = (part_path.parent / part_of_match.group(1)).resolve()
            if declared_owner != owner_path.resolve():
                violations.append(
                    f'[part] {part_uri} is registered by {owner_relative} but '
                    f'points to {part_of_match.group(1)}'
                )
    return violations


def _dependency_directives(text: str) -> Iterable[tuple[int, str]]:
    """Yield import/export URIs, including URIs in conditional directives."""

    directive_lines: list[str] = []
    start_line = 0
    for line_number, line in enumerate(text.splitlines(), 1):
        stripped = line.strip()
        if not directive_lines:
            if not (stripped.startswith('import ') or stripped.startswith('export ')):
                continue
            start_line = line_number
        directive_lines.append(stripped)
        if ';' not in stripped:
            continue
        directive = ' '.join(directive_lines)
        for uri in _DEPENDENCY_URI_RE.findall(directive):
            yield start_line, uri
        directive_lines.clear()


def _resolve_local_dependency(
    source_root: Path,
    source_path: Path,
    uri: str,
) -> tuple[str | None, str | None]:
    if uri.startswith('dart:'):
        return None, None
    if uri.startswith('package:'):
        prefix = 'package:tastecode_ui/src/'
        if uri.startswith(prefix):
            target = (source_root / uri.removeprefix(prefix)).resolve()
            try:
                relative_path = target.relative_to(source_root.resolve())
            except ValueError:
                return None, f'local dependency escapes lib/src: {uri}'
            return relative_path.as_posix(), None
        if uri.startswith('package:tastecode_ui/'):
            return None, f'local dependency escapes lib/src: {uri}'
        return None, None
    if ':' in uri:
        return None, None

    target = (source_path.parent / uri).resolve()
    try:
        relative_path = target.relative_to(source_root.resolve())
    except ValueError:
        return None, f'local dependency escapes lib/src: {uri}'
    return relative_path.as_posix(), None


def _layer_for(relative_path: str) -> str | None:
    path = PurePosixPath(relative_path)
    if len(path.parts) == 1:
        return 'root' if path.name == 'tastecode_ui.dart' else None
    layer = path.parts[0]
    return layer if layer in ALLOWED_LAYER_IMPORTS else None


def check_layer_dependencies(
    source_root: Path,
    *,
    exceptions: frozenset[tuple[str, str]] = LAYER_IMPORT_EXCEPTIONS,
) -> list[str]:
    """Reject new upward/cyclic layer imports while ratcheting exceptions."""

    violations: list[str] = []
    seen_exceptions: set[tuple[str, str]] = set()
    for source_relative, source_path in _handwritten_dart_files(source_root):
        source_layer = _layer_for(source_relative)
        if source_layer is None:
            violations.append(
                f'[layer] {source_relative} is outside the documented source layers'
            )
            continue

        text = source_path.read_text(encoding='utf-8')
        for line_number, uri in _dependency_directives(text):
            target_relative, resolution_error = _resolve_local_dependency(
                source_root, source_path, uri
            )
            if resolution_error is not None:
                violations.append(
                    f'[layer] {source_relative}:{line_number} {resolution_error}'
                )
                continue
            if target_relative is None:
                continue

            target_layer = _layer_for(target_relative)
            if target_layer is None:
                violations.append(
                    f'[layer] {source_relative}:{line_number} imports {target_relative}, '
                    'which is outside the documented source layers'
                )
                continue
            if source_layer == 'root' or source_layer == target_layer:
                continue
            if target_layer in ALLOWED_LAYER_IMPORTS[source_layer]:
                continue

            dependency = (source_relative, target_relative)
            if dependency in exceptions:
                seen_exceptions.add(dependency)
                continue
            violations.append(
                f'[layer] forbidden dependency {source_relative}:{line_number} '
                f'({source_layer}) -> {target_relative} ({target_layer})'
            )

    for source_relative, target_relative in sorted(exceptions - seen_exceptions):
        violations.append(
            f'[layer] stale dependency exception {source_relative} -> '
            f'{target_relative}; remove the exception'
        )
    return violations


def run_checks(repo_root: Path) -> list[str]:
    repo_root = repo_root.resolve()
    app_root = repo_root / FLUTTER_APP_REL
    source_root = repo_root / FLUTTER_SOURCE_REL
    if not source_root.is_dir():
        return [f'[setup] Flutter source directory not found: {source_root}']
    return [
        *check_declaration_boundaries(repo_root),
        *check_backup_files(app_root),
        *check_part_registration(source_root),
        *check_file_size_policy(source_root),
        *check_layer_dependencies(source_root),
    ]


def parse_args(argv: list[str] | None = None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description='Check TasteCode Flutter architecture and file-size budgets.'
    )
    parser.add_argument(
        '--root',
        type=Path,
        default=default_repo_root(),
        help='repository root (defaults to the repository containing this script)',
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(argv)
    violations = run_checks(args.root)
    if violations:
        print('Flutter architecture guard failed:', file=sys.stderr)
        for violation in violations:
            print(f'  - {violation}', file=sys.stderr)
        return 1
    print(
        'Flutter architecture guard passed '
        f'(new-file limit: {DEFAULT_MAX_LOC} lines).'
    )
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
