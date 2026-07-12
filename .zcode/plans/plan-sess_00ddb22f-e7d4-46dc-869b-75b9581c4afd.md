## Goal
Replace the Material-glyph file-icon map (`lib/src/domain/file_icon.dart`, where ~95% of languages collapse to `Icons.code` with different colors) with real brand SVGs from [simple-icons](https://github.com/simple-icons/simple-icons), and refresh the 18 MCP-marketplace SVGs from the same source. Source SVGs via a curated, idempotent download script (no new runtime dependency).

## Scope (per your answers)
- ✅ File icons → SVG brand icons via `flutter_svg` (already a dep).
- ✅ MCP marketplace icons → refresh in place from simple-icons.
- ❌ App/web/native catalog icons — untouched.
- ❌ Attribution file — skipped.

## Step 1 — Add `scripts/fetch_simple_icons.sh`
A curated, idempotent downloader. Two slug sets:
- `FILE_ICON_SLUGS` — ~45–60 well-known brands/languages (go, typescript, javascript, python, rust, dart, flutter, docker, github, gitlab, kotlin, swift, ruby, php, html5, css3, sass, vuedotjs, react, svelte, postgresql, sqlite, figma, notion, vercel, netlify, cloudflare, terraform,gnuhealth…). Written to `clients/flutter/tastecode_ui/assets/file_icons/<slug>.svg`.
- `MARKETPLACE_SLUGS` — the 18 existing names (github, gitlab, vercel, netlify, railway, supabase, notion, googledrive, googlechrome, atlassian, jira, confluence, figma, postgresql, sqlite, cloudflare, docker, stripe). Written to `clients/flutter/tastecode_ui/assets/mcp_marketplace_icons/<slug>.svg` (overwrites current files in place — filenames preserved so the matcher map needs no changes).

Fetches from `https://raw.githubusercontent.com/simple-icons/simple-icons/master/icons/<slug>.svg`. **Fails loudly (non-zero exit) on any 404** so renamed slugs surface immediately. Uses `curl` + `set -euo pipefail`. Re-runnable; skips re-download if the file already exists unless `--force`.

## Step 2 — Run the script to populate `assets/file_icons/` and refresh `assets/mcp_marketplace_icons/`
Fix any renamed slugs in the script's list if a 404 occurs (e.g. a slug renamed between the existing copy and current simple-icons `master`).

## Step 3 — Refactor `lib/src/domain/file_icon.dart`
- `FileIconData`:
  - Make `icon` optional: `final IconData? icon;` (constructor `this.icon`).
  - Add `final String? svgAsset;`.
  - `toIcon({Color? overrideColor, double? size})`:
    - If `svgAsset != null` → return `SvgPicture.asset(svgAsset, width: s, height: s, colorFilter: ColorFilter.mode(overrideColor ?? color, BlendMode.srcIn))`. Using `srcIn` makes `overrideColor` work and ignores the SVG's baked-in fill (predictable, theme-safe).
    - Else → existing `Icon(icon!, size: s, color: overrideColor ?? color)`.
  - `toIconWithLanguage(...)` unchanged (it just calls `toIcon`).
- Public API **unchanged in signature**: `getFileIcon`, `getLanguageForExtension`, `_isFolderIcon`, `_getFolderIcon`, `_getSpecialFileIcon`, `_getExtensionIcon`. The `_languageMap` is untouched.
- Rewrite the `_getExtensionIcon` + `_getSpecialFileIcon` map **values**: for every brand that has a downloaded SVG, replace `icon: Icons.code, color: 0xFF…` with `svgAsset: 'assets/file_icons/<slug>.svg', color: 0xFF…` (keep the brand `color` so `overrideColor ?? color` and the language-label color still resolve correctly). Extensions without a brand SVG (e.g. `.lua`, `.nim`, `.vhd`) keep their Material glyph — no behavior change.
- Folders (`_getFolderIcon`) and the default file icon stay Material glyphs.
- Add `import 'package:flutter_svg/flutter_svg.dart';`.

## Step 4 — `pubspec.yaml`
Add `- assets/file_icons/` to the `flutter.assets` list (line 39–40 area). `assets/mcp_marketplace_icons/` is already declared.

## Step 5 — No consumer changes required
Verified all 4 call sites:
- `review_panel_workspace.dart:208` constructs `FileIconData(icon:…, color:…)` — still valid (`icon` is now optional, not removed).
- The 4 `.toIconWithLanguage(...)` calls work unchanged.
- `getLanguageForExtension(...)` unchanged.

## Step 6 — Light test
Add `test/domain/file_icon_test.dart`: assert a few representative SVG mappings (`getFileIcon('main.go').svgAsset == 'assets/file_icons/go.svg'`, `main.tsx` → `typescript.svg`, `Dockerfile` → `docker.svg`), a Material fallback (`main.lua`.svgAsset == null), and that `getLanguageForExtension` returns the same values as today. Run existing icon-adjacent tests to confirm no regression.

## Step 7 — Verify
- `cd clients/flutter/tastecode_ui && flutter pub get`
- `flutter analyze` (no new warnings)
- `flutter test test/domain/file_icon_test.dart` + a broad `flutter test` smoke pass.

## Out of scope
- Native app-icon / web-icon / favicon regeneration.
- Attribution/NOTICE file (per your choice).
- Expanding the MCP matcher map (`beginnerMcpIconAssetMatchers`) beyond refreshing the 18 existing SVGs. (Easy follow-up if you want more — just add slug + matcher entry.)