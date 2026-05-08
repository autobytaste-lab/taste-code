# Improvement Ideas

Run: improve-1777913279412  
Seed: `performent of go codebase`  
Generated: 2026-05-04

## Role-perspective evidence

### Researcher: project/codebase facts

- TasteCode is a Go/Rust CLI agent harness; the Go implementation is active and documented as v0.1.0 in `README.md`.
- Knowledge graph preflight was run and refreshed from stale to fresh. Graph hubs identify `go/internal/runtime`, `go/internal/api`, `go/internal/tui`, `go/internal/tools`, `go/internal/mcp`, and `go/internal/knowledgegraph` as high-leverage areas.
- Existing planning docs flag performance risks around broad scans timing out and specifically point to file/codebase exploration as a practical bottleneck.
- `go/docs/performance-parallel-codebase-exploration.md` identifies `go/internal/runtime/file_ops.go::isBinaryFile` as an avoidable full-file read on every text read.

### Business analyst: user value

- Faster file reads improve perceived latency in core assistant workflows because `read_file` is frequently used during codebase exploration, review, and autonomous implementation.
- The change is invisible to end users but reduces wasted I/O and lowers risk of sluggishness on large repositories.
- A small, well-tested performance fix fits the improvement seed without taking on broad architectural risk.

### System engineer: runtime/operational constraints

- The runtime already enforces a 10MB max read size, but the binary probe currently reads the whole file, then `ReadFile` reads it again.
- A bounded 8KiB probe preserves safety while reducing read amplification, file descriptor usage is scoped to one file, and behavior remains deterministic.
- Network/external services are not required for verification.

### Software architect: design/fit

- The change keeps the existing `isBinaryFile(path) (bool, error)` contract and isolates implementation details to `go/internal/runtime/file_ops.go`.
- It aligns with the existing performance plan and avoids parallelism/cancellation complexity in this session.
- Targeted tests can exercise binary detection beyond the first 8KiB and text files larger than the probe window.

## Candidate improvements

### 1. Optimize runtime binary-file detection to read only the probe window

- Evidence: `go/internal/runtime/file_ops.go` reads the entire file in `isBinaryFile`, then truncates to 8192 bytes. Existing performance plan calls this out as wasted I/O.
- Value: Medium/high for frequent file reads in large repositories.
- Effort: Low; one function plus tests.
- Risk: Low if EOF handling is correct and tests cover binary/text cases.
- Fit: Excellent; directly improves Go runtime performance with bounded scope.

### 2. Single-pass codebase scanner line counting

- Evidence: `go/internal/runtime/codebase_scanner.go` collects files, stats them, then reads them in another pass; performance plan calls this O(2N+) I/O after walk.
- Value: High for startup/context scan speed.
- Effort: Medium; requires refactor and careful max-depth/exclusion preservation.
- Risk: Medium due traversal behavior and printed scan metrics.
- Fit: Good but larger than ideal for one tight verified loop.

### 3. Add benchmarks around file scanning/read hot paths

- Evidence: Existing knowledgegraph package has benchmarks, but runtime file ops/codebase scanner performance has limited focused benchmark coverage.
- Value: Medium; creates guardrails and future performance evidence.
- Effort: Low/medium.
- Risk: Low, but benchmark-only does not directly improve performance.
- Fit: Good as follow-up or paired with candidate 1.

### 4. Parallelize grep file processing

- Evidence: Existing performance plan flags sequential grep processing in file ops.
- Value: High for large repos and agent search workflows.
- Effort: Medium/high due output ordering, limits, offsets, cancellation, and regex behavior.
- Risk: Medium; deterministic output ordering and head limits must be preserved.
- Fit: Good roadmap phase, too broad for this session.

### 5. Refresh stale planning concern after TUI build baseline changed

- Evidence: `.planning/codebase/CONCERNS.md` records an old TUI compile failure, while a focused `go test ./internal/tui ./cmd/tastecode` now passed before timeout interruption.
- Value: Low/medium for planning accuracy.
- Effort: Low.
- Risk: Low.
- Fit: Documentation support, not a code performance improvement.

## Selected objective

**Choose candidate 1: optimize runtime binary-file detection to read only the first 8KiB probe window, with targeted tests.**

Decision rationale:

- Value: Improves a common file-read path used by agents and users.
- Evidence: Direct code read plus existing performance plan.
- Risk: Low and easy to test.
- Effort: Small enough for this live GSD loop.
- Fit: Strong match to “performance of Go codebase” without unbounded refactoring.
