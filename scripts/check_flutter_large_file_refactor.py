#!/usr/bin/env python3
"""Check mechanical Flutter large-file refactor boundaries."""

from __future__ import annotations

from pathlib import Path

ROOT = Path('/Users/dev/autobytaste/taste-code')

EXPECTED_FILES = [
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_api.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_settings.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_plugins.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_git.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_runtime.dart',
    'clients/flutter/tastecode_ui/lib/src/data/runtime_models_workforce.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_workspace.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_tabs.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_browser.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_artifacts.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_mermaid.dart',
    'clients/flutter/tastecode_ui/lib/src/components/review_panel_diff.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_actions.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_gsd.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_welcome.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_input.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_footer.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_menus.dart',
    'clients/flutter/tastecode_ui/lib/src/components/composer_attachments.dart',
]

MOVED_DECLARATIONS = {
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart': [
        'class ChatConversation',
        'class TasteCodeApi',
        'class WorkspaceSettingsEnvelope',
        'class RuntimeProviderChoice',
        'class RuntimeDiff',
        'class RuntimeEvent',
        'class RuntimeWorkforce',
    ],
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart': [
        'class _WorkspaceFilesPanel',
        'enum ReviewPanelMode',
        'class _BrowserLauncherView',
        'class _MarkdownArtifactView',
        'class _MermaidDiagramCard',
        'class _ReviewDiffView',
    ],
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart': [
        'class _SlashCommandGuideEntry',
        'class _GSDProductBuilderLanding',
        'class _NewChatWelcomeBanner',
        'class _ComposerTextInput',
        'class _ComposerFooter',
        'class _WorkflowModeMenu',
        'class _AttachmentStrip',
    ],
}

ENTRY_DECLARATIONS = {
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/review_panel.dart': ['class _ReviewPanel'],
    '/Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui/lib/src/components/composer.dart': ['class _Composer'],
}


def read(rel: str) -> str:
    return (ROOT / rel).read_text()


def main() -> None:
    missing = [rel for rel in EXPECTED_FILES if not (ROOT / rel).exists()]
    if missing:
        raise SystemExit('Missing expected files:\n' + '\n'.join(missing))

    for rel in EXPECTED_FILES:
        text = read(rel)
        if rel.endswith('.dart') and 'runtime_models_' in rel:
            expected = "part of 'runtime_models.dart';"
        else:
            expected = "part of '../tastecode_ui.dart';"
        if expected not in text.splitlines()[:3]:
            raise SystemExit(f'{rel} does not start with {expected!r}')

    for rel, declarations in MOVED_DECLARATIONS.items():
        text = read(rel)
        for declaration in declarations:
            if declaration in text:
                raise SystemExit(f'{declaration} still appears in {rel}')

    for rel, declarations in ENTRY_DECLARATIONS.items():
        text = read(rel)
        for declaration in declarations:
            if declaration not in text:
                raise SystemExit(f'{declaration} missing from {rel}')

    print('Flutter large-file refactor boundary check passed.')


if __name__ == '__main__':
    main()
