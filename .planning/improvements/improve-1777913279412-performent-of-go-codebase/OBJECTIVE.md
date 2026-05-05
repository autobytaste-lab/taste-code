# Objective

Run: improve-1777913279412

## Selected improvement

Optimize Go runtime binary-file detection so `read_file` only reads the first 8KiB needed for binary probing instead of reading the entire file and then truncating the in-memory slice.

## Why this objective

- The seed asks for performance improvement in the Go codebase.
- `go/internal/runtime/file_ops.go::isBinaryFile` is a small, direct I/O hot path used by runtime file reads.
- Existing performance planning explicitly identifies this as wasted I/O.
- The behavior contract is stable: detect null bytes in the probe window and preserve errors for unreadable files.

## Scope

In scope:

- Change `go/internal/runtime/file_ops.go` binary probe implementation to read at most 8192 bytes.
- Add targeted tests in `go/internal/runtime` for text files larger than 8KiB and null bytes beyond the probe window.
- Run focused Go tests.

Out of scope for this session:

- Parallel grep execution.
- Codebase scanner worker-pool refactor.
- Full repo-wide performance benchmark suite.

## Success criteria

- `isBinaryFile` returns false for text files larger than 8192 bytes without reading whole-file content.
- `isBinaryFile` returns false when a null byte exists after the 8192-byte probe window, preserving current semantics.
- `ReadFile` can still read such text content after the lightweight binary probe.
- Focused tests pass: `cd go && go test ./internal/runtime`.
