# Review

Run: improve-1777913279412

## Code review checklist

### Correctness

- `isBinaryFile` now opens the file and reads at most `binaryProbeSize` bytes.
- EOF and short-read conditions are handled as successful partial probes.
- Binary detection still checks for null bytes only within the first 8192 bytes, matching previous semantics.
- Existing `ReadFile` size limit, second full content read, line splitting, offset, and limit behavior are unchanged.

Status: **satisfied**.

### Performance

- Previous behavior: read the whole file into memory, then inspect at most 8192 bytes.
- New behavior: read only one 8192-byte buffer for binary detection.
- This reduces read amplification for non-binary files because `ReadFile` no longer performs a whole-file read during the probe before reading content.

Status: **satisfied**.

### Maintainability

- Added a named `binaryProbeSize` constant instead of repeating a magic number.
- Kept the existing unexported function boundary and call sites unchanged.
- Tests are package-local and focused on observable semantics.

Status: **satisfied**.

### Risk review

- File descriptor is closed with `defer f.Close()`.
- `io.ReadFull` error handling avoids treating normal short files as errors.
- The implementation allocates a fixed 8KiB buffer per probe, acceptable for current synchronous call pattern.

Status: **satisfied**.

## Review findings

No blocking findings.

## Follow-up recommendations

- Add benchmarks for `ReadFile` with large synthetic files to quantify the reduction.
- Consider the next roadmap item: single-pass/parallel `CodebaseScanner.Scan`.
- Consider deterministic parallel grep only after tests pin current output ordering and limit behavior.
