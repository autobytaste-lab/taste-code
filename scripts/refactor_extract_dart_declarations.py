#!/usr/bin/env python3
"""Move contiguous top-level Dart declarations between files.

The helper is intentionally simple: it finds the line containing the start
anchor declaration and moves through the line before the end anchor declaration.
It preserves the moved text byte-for-byte except for surrounding blank lines.
"""

from __future__ import annotations

import argparse
from pathlib import Path


def find_anchor(lines: list[str], anchor: str) -> int:
    prefixes = (
        f'class {anchor}',
        f'enum {anchor}',
        f'extension {anchor}',
        f'typedef {anchor}',
        f'mixin {anchor}',
        f'abstract class {anchor}',
    )
    for index, line in enumerate(lines):
        stripped = line.strip()
        if any(stripped.startswith(prefix) for prefix in prefixes):
            return index
    raise SystemExit(f'Anchor not found: {anchor}')


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument('--source', required=True)
    parser.add_argument('--dest', required=True)
    parser.add_argument('--part-header', required=True)
    parser.add_argument('--start', required=True)
    parser.add_argument('--end-before', required=True)
    parser.add_argument('--append', action='store_true')
    args = parser.parse_args()

    source = Path(args.source)
    dest = Path(args.dest)
    source_lines = source.read_text().splitlines(keepends=True)
    start_index = find_anchor(source_lines, args.start)
    end_index = find_anchor(source_lines, args.end_before)
    if end_index <= start_index:
        raise SystemExit(f'end-before anchor {args.end_before} occurs before start anchor {args.start}')

    moved = source_lines[start_index:end_index]
    remaining = source_lines[:start_index] + source_lines[end_index:]
    source.write_text(''.join(remaining).replace('\n\n\n\n', '\n\n'))

    header = args.part_header.rstrip() + '\n\n'
    if args.append and dest.exists():
        existing = dest.read_text().rstrip() + '\n\n'
        if not existing.startswith(args.part_header.rstrip()):
            raise SystemExit(f'{dest} does not start with expected part header')
        dest.write_text(existing + ''.join(moved).strip() + '\n')
    else:
        dest.write_text(header + ''.join(moved).strip() + '\n')


if __name__ == '__main__':
    main()
