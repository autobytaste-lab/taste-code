# Cross-Platform Desktop Release Script Design

## Summary

Design a script-first release build system for TasteCode desktop artifacts on Windows, macOS, and Ubuntu. The public entry point is a universal bash script, `scripts/build_release.sh`, used by both local users and GitHub Actions. It reads a required `.env.release` file, validates the release build spec, enforces strict platform/package/architecture/host compatibility, dispatches to a platform helper script, and writes normalized artifacts plus release metadata into the configured output directory.

The v1 system is intentionally strict and unsigned. It supports desktop releases only, accepts SemVer versions in `MAJOR.MINOR.PATCH` format, supports `x64` and `arm64` on all target platforms, requires matching host runners, and does not upload, publish, sign, or notarize artifacts.

## Goals

- Provide one universal bash entry point for local users and GitHub Actions: `scripts/build_release.sh`.
- Drive release builds from a required `.env.release` file.
- Support desktop release targets for Windows, macOS, and Ubuntu.
- Support `x64` and `arm64` architectures for every platform.
- Strictly validate platform/package combinations:
  - Windows uses `installer`.
  - macOS uses `app`.
  - Ubuntu uses `deb`.
- Require matching host runners for v1 builds.
- Produce normalized artifact names that include app, version, platform, architecture, and package.
- Generate SHA-256 checksum files and a `release.json` metadata file next to artifacts.
- Keep CI upload and publishing outside the build scripts.

## Non-goals

- Add a new slash command or Go CLI release command in v1.
- Support cross-compilation from non-matching hosts.
- Support release kinds other than `desktop`.
- Support packages beyond `installer`, `app`, and `deb`.
- Support version formats other than strict SemVer `MAJOR.MINOR.PATCH`.
- Sign, notarize, upload, publish, or otherwise distribute artifacts.
- Implement advanced package overrides or warnings for invalid combinations.

## Architecture

The release build system is script-first. The public entry point is:

```bash
scripts/build_release.sh
```

Both local users and GitHub Actions call this script. It owns shared release policy and validation. After validation succeeds, it dispatches to exactly one platform helper script:

```bash
scripts/build_windows_desktop_release.sh
scripts/build_macos_desktop_release.sh
scripts/build_ubuntu_desktop_release.sh
```

The universal script owns these responsibilities:

- Resolve the repository root.
- Locate and load `.env.release` from the repository root.
- Validate all required release variables.
- Enforce platform, architecture, package, version, and host compatibility rules.
- Create `TASTECODE_RELEASE_OUTPUT_DIR` when needed.
- Dispatch to the matching platform helper.
- Confirm the expected normalized artifact exists.
- Generate SHA-256 checksum files.
- Generate `release.json`.
- Exit without uploading or publishing artifacts.

The platform helper scripts own only platform-specific build mechanics. They do not reinterpret release policy. Each helper builds the requested desktop artifact, places the final normalized artifact in `TASTECODE_RELEASE_OUTPUT_DIR`, and exits non-zero if the native platform build fails.

## `.env.release` build spec

The build spec is file-based and required for both local and CI builds. `scripts/build_release.sh` reads `.env.release` from the repository root and fails fast if it is missing or invalid.

Required v1 fields:

```env
TASTECODE_RELEASE_KIND=desktop
TASTECODE_RELEASE_PLATFORM=windows
TASTECODE_RELEASE_ARCH=x64
TASTECODE_RELEASE_PACKAGE=installer
TASTECODE_RELEASE_VERSION=1.2.3
TASTECODE_RELEASE_OUTPUT_DIR=dist/releases
```

Allowed values:

```text
TASTECODE_RELEASE_KIND:
  desktop

TASTECODE_RELEASE_PLATFORM:
  windows
  macos
  ubuntu

TASTECODE_RELEASE_ARCH:
  x64
  arm64

TASTECODE_RELEASE_PACKAGE:
  installer  # windows only
  app        # macos only
  deb        # ubuntu only

TASTECODE_RELEASE_VERSION:
  strict SemVer only: MAJOR.MINOR.PATCH
```

The validator rejects:

- Missing `.env.release`.
- Missing required variables.
- Empty required values.
- Unknown release kinds.
- Unknown platforms.
- Unknown architectures.
- Unknown packages.
- Invalid platform/package combinations.
- Non-SemVer versions such as `v1.2.3`, `1.2`, `1.2.3-beta.1`, or arbitrary strings.
- Target platforms that do not match the current host OS.

For GitHub Actions, each matrix job writes `.env.release` from matrix values before invoking `scripts/build_release.sh`. Real release build `.env.release` files are not committed. A separate example template may exist if useful, but the runtime source of truth is the generated or local `.env.release` file.

## Host compatibility

V1 builds require matching host runners. The universal script detects the current host OS and fails before helper dispatch if the target platform does not match.

Required host mapping:

```text
TASTECODE_RELEASE_PLATFORM=windows -> Windows host
TASTECODE_RELEASE_PLATFORM=macos   -> macOS host
TASTECODE_RELEASE_PLATFORM=ubuntu  -> Ubuntu/Linux host
```

This design treats Ubuntu as the supported Linux release target. The v1 host check should be strict enough to prevent accidental macOS or Windows builds for Ubuntu, while allowing Ubuntu GitHub-hosted runners and normal Ubuntu local environments.

## Build flow

The universal script follows this flow:

1. Resolve repository root.
2. Load `.env.release`.
3. Validate required variables and compatibility rules.
4. Create `TASTECODE_RELEASE_OUTPUT_DIR`.
5. Compute the expected normalized artifact name.
6. Dispatch to the matching platform helper script.
7. Confirm the expected artifact exists in `TASTECODE_RELEASE_OUTPUT_DIR`.
8. Generate checksum file(s).
9. Generate `release.json`.
10. Exit successfully without uploading or publishing.

If any step fails, the script exits non-zero. Checksum and metadata generation happen only after the expected artifact exists.

## Artifact naming

Artifact names are normalized and include app, version, platform, architecture, and package.

Examples:

```text
tastecode-1.2.3-windows-x64-installer.exe
tastecode-1.2.3-windows-arm64-installer.exe
tastecode-1.2.3-macos-x64-app.zip
tastecode-1.2.3-macos-arm64-app.zip
tastecode-1.2.3-ubuntu-x64-deb.deb
tastecode-1.2.3-ubuntu-arm64-deb.deb
```

Expected extensions by platform/package:

```text
windows installer -> .exe
macos app         -> .zip
ubuntu deb        -> .deb
```

The helper script for a platform is responsible for producing or moving the final artifact to the exact normalized path in `TASTECODE_RELEASE_OUTPUT_DIR`.

## Checksums and metadata

Each successful build writes a SHA-256 checksum file next to the artifact:

```text
tastecode-1.2.3-windows-x64-installer.exe.sha256
```

The checksum file records the artifact checksum in a standard, parseable format. The universal script also writes `release.json` to `TASTECODE_RELEASE_OUTPUT_DIR`.

Minimum `release.json` shape:

```json
{
  "kind": "desktop",
  "platform": "windows",
  "arch": "x64",
  "package": "installer",
  "version": "1.2.3",
  "artifacts": [
    {
      "path": "tastecode-1.2.3-windows-x64-installer.exe",
      "sha256": "..."
    }
  ]
}
```

Artifact paths in `release.json` are relative to `TASTECODE_RELEASE_OUTPUT_DIR` so CI upload and downstream release steps can move the directory without rewriting metadata.

## GitHub Actions integration

GitHub Actions uses the same universal entry point as local builds. Each matrix job writes `.env.release` from matrix values, then runs:

```bash
scripts/build_release.sh
```

The workflow, not the script, uploads files from `TASTECODE_RELEASE_OUTPUT_DIR` after the script exits successfully.

The release matrix should cover platform and architecture combinations:

```text
windows x64
windows arm64
macos x64
macos arm64
ubuntu x64
ubuntu arm64
```

Because v1 requires matching host runners, each job runs on the matching runner family:

```text
windows-* for windows
macos-*   for macos
ubuntu-*  for ubuntu
```

If a runner cannot actually produce a requested architecture artifact, the corresponding helper script should fail clearly. Cross-host fallback is out of scope for v1.

## Error handling

The build should fail fast with clear, actionable messages. `scripts/build_release.sh` reports policy errors before any platform build begins.

Example errors:

```text
error: .env.release not found at repo root
error: TASTECODE_RELEASE_VERSION is required
error: invalid TASTECODE_RELEASE_VERSION "v1.2.3"; expected MAJOR.MINOR.PATCH
error: invalid package "deb" for platform "windows"; expected "installer"
error: target platform "macos" must be built on macOS host
error: unsupported architecture "riscv64"; expected one of: x64, arm64
```

Native build failures are reported by the helper script. The universal script preserves the failing exit code and makes it clear which helper failed.

The script avoids partial success. If the native build fails, checksum and `release.json` generation do not run. If checksum or metadata generation fails, the overall build fails even when the artifact exists.

Signing and notarization are explicitly unsupported in v1. Missing signing variables are ignored. If users set signing-related variables, the scripts do not use them unless future versions add that support.

## Testing

Testing should focus on strict validation, predictable script behavior, and CI/local parity.

Recommended coverage:

- `.env.release` missing fails before build.
- Required field missing fails before build.
- Unsupported release kind fails.
- Unsupported platform fails.
- Unsupported architecture fails.
- Invalid platform/package combination fails.
- Invalid SemVer fails.
- Host platform mismatch fails before helper dispatch.
- Valid Windows, macOS, and Ubuntu specs dispatch to the correct helper.
- Artifact naming matches the normalized convention.
- Checksum files are created only after the artifact exists.
- `release.json` contains the expected kind, platform, architecture, package, version, artifact path, and checksum.
- Helper failure prevents checksum and metadata generation.

Where possible, validation tests should avoid requiring full native builds by using temporary `.env.release` files and stub helper scripts. Full native artifact tests can run in CI on matching platform runners.

## Open extension points

The v1 design is strict, but it leaves clear future extension points:

- Additional package types such as Windows zip, macOS dmg, or Ubuntu tar.gz.
- Optional signing and notarization support.
- Go CLI or slash command wrappers that call the same release rules.
- Cross-compilation support where feasible.
- Additional release metadata fields such as build time, git commit, or CI run ID.

These are not part of v1 and should not weaken v1 validation behavior.
