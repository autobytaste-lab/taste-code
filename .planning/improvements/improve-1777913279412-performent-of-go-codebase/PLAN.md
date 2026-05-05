# Plan

## Implementation plan

1. Replace full `os.ReadFile` binary probe in `go/internal/runtime/file_ops.go` with an 8192-byte bounded read from an opened file.
2. Handle normal short-file EOF conditions (`io.EOF`, `io.ErrUnexpectedEOF`) as successful partial reads.
3. Add tests in `go/internal/runtime/file_ops_test.go` because the package tests can directly exercise the unexported `isBinaryFile` function.
4. Run `gofmt` on changed Go files.
5. Verify with focused tests and record results.

## Risk controls

- Keep public function signatures unchanged.
- Keep binary detection semantics unchanged: only null bytes inside the first 8192 bytes make the file binary.
- Do not alter max file-size behavior or `ReadFile` output formatting.
- Avoid touching broader grep/scanner code in this session.

## Follow-up roadmap candidates

- Implement single-pass/parallel `CodebaseScanner.Scan` if startup scan latency remains a concern.
- Add benchmark tests for `ReadFile`, `isBinaryFile`, `CodebaseScanner.Scan`, and grep over synthetic file sets.
- Parallelize grep only after defining deterministic ordering and limit behavior.
