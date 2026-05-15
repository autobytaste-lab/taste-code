#!/usr/bin/env python3
"""Compatibility wrapper for the renamed bundled Office Skills plugin.

Older running TasteCode sessions can still have a tool descriptor whose root is
`go/plugins/codexskills` but whose command is `./tools/office_skill.py`.  The
actual bundled Office Skills plugin now lives at `go/plugins/officeskills`; this
wrapper forwards execution there so stale in-memory tool descriptors do not fail
with `chdir .../go/plugins/codexskills: no such file or directory`.
"""

from __future__ import annotations

import os
from pathlib import Path
import runpy
import sys


def main() -> None:
    wrapper = Path(__file__).resolve()
    repo_root = wrapper.parents[4]
    office_root = repo_root / "go" / "plugins" / "officeskills"
    office_tool = office_root / "tools" / "office_skill.py"
    if not office_tool.is_file():
        sys.stderr.write(f"bundled Office Skills tool not found: {office_tool}\n")
        sys.exit(1)
    # Preserve an explicitly supplied root, but repair stale codexskills roots.
    plugin_root = os.environ.get("TASTECODE_PLUGIN_ROOT", "")
    if not plugin_root or Path(plugin_root).resolve() == wrapper.parents[1]:
        os.environ["TASTECODE_PLUGIN_ROOT"] = str(office_root)
    clawd_root = os.environ.get("CLAWD_PLUGIN_ROOT", "")
    if not clawd_root or Path(clawd_root).resolve() == wrapper.parents[1]:
        os.environ["CLAWD_PLUGIN_ROOT"] = str(office_root)
    runpy.run_path(str(office_tool), run_name="__main__")


if __name__ == "__main__":
    main()
