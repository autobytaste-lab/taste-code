# TasteCode UI architecture guardrails

The desktop Flutter client is being split into focused files without changing
behavior. The architecture guard keeps that work moving in one direction: new
files stay small, existing large files cannot grow, and new dependencies cannot
point upward through the source layers.

Run the focused guard from the repository root:

```sh
make check-flutter-architecture
```

The Python entry point resolves the repository from its own location, so it can
also be invoked from any working directory:

```sh
python3 /path/to/taste-code/scripts/check_flutter_large_file_refactor.py
```

Use `--root /path/to/taste-code` only when intentionally checking another
checkout.

## File-size policy

Every handwritten Dart file under `lib/src` has a default maximum of 800
physical lines. Generated protobuf files under `lib/src/generated` are excluded.

Files that were already over the limit when the guard was introduced have an
explicit cap in `LEGACY_FILE_BUDGETS` in the guard script. Those entries are
ratchets, not targets:

- A legacy file may not grow beyond its recorded cap.
- Lower the recorded cap when a legacy file becomes smaller but remains over
  800 lines.
- Once a file reaches 800 lines or fewer, remove its allowance. The check fails
  while an allowance remains for a compliant or deleted file.
- Do not add an allowance for a new file. Split the new file instead.

Repository-owned `.bak` files anywhere in the Flutter package are rejected;
generated build and dependency-cache directories are excluded. Git history is
the backup mechanism.

## Dependency direction

Imports and exports may reference the same layer or a layer listed in the
"May depend on" column. External `dart:` and package dependencies are outside
this local-layer rule.

| Layer | Responsibility | May depend on |
|---|---|---|
| `generated` | Generated protocol bindings | No local layer |
| `design` | Tokens, themes, and responsive primitives | No local layer |
| `domain` | UI-independent policy and presentation decisions | `design` |
| `data` | Runtime models, persistence, and transport adapters | `domain`, `design`, `generated` |
| `auth` | Authentication controllers and clients | `data`, `domain`, `design` |
| `audio` | Audio adapters | `data`, `domain`, `design` |
| `features` | Feature-specific composition | `audio`, `auth`, `data`, `domain`, `design` |
| `components` | Reusable UI and feature views | `features`, `audio`, `auth`, `data`, `domain`, `design` |
| `app` | Application lifecycle and screen composition | All lower layers |

`lib/src/tastecode_ui.dart` is the composition root and may import every layer.
New handwritten source directories or additional Dart files directly under
`lib/src` are rejected until their architectural role is documented and added
to the policy.

### Domain subfolders within a layer

The layer is the first path segment under `lib/src`. Subfolders beneath a
layer are an organizational convenience only and carry no dependency-rule
meaning: a file in `components/conversation/` is still in the `components`
layer and follows the `components` row of the table above.

`components/` is grouped by feature domain:

`composer/`, `conversation/`, `plugin/`, `provider/`, `review_panel/`,
`right_sidebar/`, `runtime/`, `settings/`, `sidebar/`, `skills/`,
`superpower/`, `terminal/`, `workforce/`.

No `components/*.dart` file sits directly at the layer root; every file
belongs to one of these subfolders.

### Ratcheted dependency exceptions

The following existing upward edges are allowed only as exact source/target
pairs. They are migration debt, not permission to add another dependency in the
same direction:

- `domain/presentation_helpers.dart` to `app/toast.dart`
- `domain/presentation_helpers.dart` to each of:
  `data/diff_models.dart`, `data/runtime_models.dart`,
  `data/sidebar_project.dart`, `data/todo_models.dart`, and
  `data/turn_summary.dart`
- `domain/workflow_modes.dart` to `data/file_entry.dart`

The guard rejects new upward imports and rejects an exception after its import
has been removed, forcing the exception list to shrink with the code.

## Current `part`-library constraint

Many app and component files are still parts of the single
`tastecode_ui.dart` library, and runtime model files are parts of
`runtime_models.dart`. A `part` shares its owner's imports and private namespace,
so moving a declaration into another part reduces file size but does not create
a module boundary.

The guard resolves every URI-based `part of` directive and requires the owner
to register that file exactly once. It also rejects missing parts and parts that
point back to a different owner, so an extracted feature file cannot become
orphaned while source-contract tests still find it on disk.

The dependency rule therefore checks explicit Dart `import` and `export`
directives. As code is migrated from parts to standalone libraries, dependencies
must follow the layer table and cross-layer APIs should be intentionally public
and narrow.

## Refactor workflow

For a mechanical split:

1. Move a cohesive declaration and its private helpers together.
2. Keep the compatibility entry file thin and preserve its required `part`
   header.
3. Add the new part or import to the owning library.
4. Keep every new handwritten file at or below 800 lines.
5. Lower or remove the old file's legacy cap in the same change.
6. Run `make check-flutter-architecture`, focused Flutter tests, then the full
   Flutter test/analyze and platform build checks.

The guard retains the earlier declaration-boundary checks for the runtime model,
review panel, and composer splits. These ensure their expected files and part
headers remain present, selected declarations do not drift back into entry
files, and `_ReviewPanel` and `_Composer` remain in their compatibility entry
files.
