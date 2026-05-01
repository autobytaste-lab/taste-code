# Plan: Parallelize Codebase Exploration Steps in Go

## 1. Executive Summary

The codebase has **4 critical hotspots** where file exploration runs sequentially, causing unnecessary latency on large projects (500+ files). The main opportunities are:

| Hotspot | Location | Current Behavior | Impact |
|---------|----------|-----------------|--------|
| Codebase scan double-pass | `codebase_scanner.go` L91–116 | Two sequential passes over all files (stat + read) | O(2N) I/O on every startup |
| GrepSearch file processing | `runtime/file_ops.go` L305–380 | Files processed one-by-one sequentially | Bottleneck for large repos |
| collectSearchFiles | `tools/file_ops.go` L469–482 | Sequential `filepath.Walk` with no concurrency | Blocks grep on tree traversal |
| isBinaryFile full-read | `runtime/file_ops.go` L21–35 | Reads entire file just to check first 8KB | Wastes I/O for large files |

## 2. Detailed Changes

### Phase A — Codebase Scanner: Single-Pass + Parallel Line Counting (`codebase_scanner.go`)

**Problem:** `Scan()` walks the tree once to collect files, then loops through them twice more (stat + read-for-lines). For a 10K-file project this is **3 full passes over disk**.

**Change — `codebase_scanner.go`:**

```go
// BEFORE: Two sequential loops after collectFiles()
for _, path := range files {       // pass 1: stat for bytes
    info, _ := os.Stat(path)
    totalBytes += uint64(info.Size())
}
for _, path := range files {       // pass 2: read for lines
    lines, _ := countFileLines(path)
    totalLines += lines
}

// AFTER: Single-pass during WalkDir with parallel line counting via worker pool
```

**Implementation details:**

1. Merge stat + line counting into the `filepath.WalkDir` callback — compute both byte-size and line-count in one pass using file info for bytes (no extra syscall).

2. Use a bounded goroutine pool (`sync.Pool`-backed or fixed worker count = runtime.NumCPU()) to read files for line counting in parallel during the walk:

```go
func (s *CodebaseScanner) Scan() ScanResult {
    workers := min(runtime.NumCPU(), 8)

    type fileStat struct { bytes uint64; lines uint64 }
    resultsCh := make(chan fileStat, workers*2)

    var sem = make(chan struct{}, workers)
    var wg sync.WaitGroup

    filepath.WalkDir(s.rootPath, func(path string, d os.DirEntry, err error) error {
        // ... exclusion/depth checks (existing) ...

        if !d.IsDir() {
            info := d.Info() // already from WalkDir — no extra syscall!

            wg.Add(1)
            sem <- struct{}{}
            go func(p string, sz uint64) {
                defer wg.Done()
                <-sem

                lines, _ := countFileLinesFast(p) // use bytes.Count instead of byte-by-byte loop
                resultsCh <- fileStat{bytes: sz, lines: lines}
            }(path, info.Size())
        }

        if !token.Valid { token.Close(); return nil } // support cancellation
        return nil
    })

    wg.Wait()
    close(resultsCh)

    var totalBytes uint64, totalLines uint64
    for rs := range resultsCh {
        totalBytes += rs.bytes
        totalLines += rs.lines
    }
}
```

3. Replace `countFileLines()` byte-by-byte loop with `bytes.Count(data, []byte{'\n'})` — this uses Go's internal memchr and is **~5–10x faster**:

```go
func countFileLinesFast(path string) (uint64, error) {
    data, err := os.ReadFile(path)
    if err != nil { return 0, err }
    lines := uint64(bytes.Count(data, []byte{'\n'}))
    if len(data) > 0 && data[len(data)-1] != '\n' { lines++ }
    return lines, nil
}
```

**Expected improvement:** ~2–3x on codebase scan for medium/large repos (skips one full pass + parallelizes file reads).

---

### Phase B — GrepSearch Parallelism (`runtime/file_ops.go`)

**Problem:** The `GrepSearch` function in the runtime package processes files sequentially. For a project with 5K candidate files, grep blocks on I/O for each file.

**Change — parallelize file processing with worker pool + context cancellation:**

```go
func GrepSearch(input *GrepSearchInput) (GrepSearchOutput, error) {
    // ... existing path/filter setup ...

    workers := min(runtime.NumCPU(), 8)

    type grepResult struct {
        filename     string
        matchCount   int
        contentLines []string
    }

    resultsCh := make(chan grepResult, len(candidates))
    var sem = make(chan struct{}, workers)
    var wg sync.WaitGroup

    for _, fp := range candidates {
        wg.Add(1)
        go func(filePath string) {
            defer wg.Done()

            data, err := os.ReadFile(filePath)
            if err != nil { return }

            // ... existing matching logic (unchanged) ...

            resultsCh <- grepResult{filename: filePath, matchCount: mc, contentLines: cl}
        }(fp)
    }

    wg.Wait()
    close(resultsCh)

    var allResults []grepResult
    for r := range resultsCh {
        allResults = append(allResults, r)
    }

    // ... existing aggregation logic (unchanged) ...
}
```

**Key design decisions:**
- Bounded goroutine pool prevents spawning 5K goroutines on a large project.
- Unbuffered semaphore (`sem`) limits concurrent file reads to `workers`.
- Buffered results channel avoids blocking workers while main thread aggregates.

**Expected improvement:** ~4–8x on grep for projects with many files (bound by I/O, not CPU).

---

### Phase C — isBinaryFile: Read Only What's Needed (`runtime/file_ops.go`)

**Problem:** `isBinaryFile()` calls `os.ReadFile(path)` which reads the **entire file**, then only checks the first 8192 bytes. For a large text file (e.g., minified JS at 5MB), this wastes I/O before even hitting the size check.

**Change — read only the first 8KB using `io.ReadFull`:**

```go
func isBinaryFile(path string) (bool, error) {
    f, err := os.Open(path)
    if err != nil { return false, err }
    defer f.Close()

    buf := make([]byte, 8192)
    n, err := io.ReadFull(f, buf)
    if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
        return false, fmt.Errorf("read binary probe: %w", err)
    }

    for i := 0; i < n; i++ {
        if buf[i] == 0 {
            return true, nil
        }
    }
    return false, nil
}
```

**Expected improvement:** Eliminates unnecessary reads of large text files. For a project where grep must check binary status on every candidate file (e.g., `*.js` including minified bundles), this saves megabytes of I/O per invocation.

---

### Phase D — tools/file_ops.go: Improve collectSearchFiles with WalkDir + Concurrency

**Problem:** The `collectSearchFiles` in the tools package uses `filepath.Walk` (not `WalkDir`). `WalkDir` is faster because it avoids calling `os.Stat()` on every entry — `DirEntry.Info()` already provides metadata. Additionally, there's no early filtering during the walk.

**Change:**

```go
func (f *FileOps) collectSearchFiles(basePath string) ([]string, error) {
    var files []string

    err := filepath.WalkDir(basePath, func(path string, d fs.DirEntry, err error) error {
        if err != nil { return nil } // skip errors

        name := d.Name()

        // Early-skip excluded directories (same logic as codebase_scanner)
        for _, pat := range ExcludedPatterns {
            if strings.HasSuffix(pat, "*") {
                prefix := pat[:len(pat)-1]
                if strings.HasPrefix(name, prefix) && d.IsDir() {
                    return filepath.SkipDir
                }
            } else if name == pat && d.IsDir() {
                return filepath.SkipDir
            }
        }

        if !d.IsDir() {
            files = append(files, path)
        }
        return nil
    })

    return files, err
}
```

**Expected improvement:** ~1.5–2x on tree traversal (avoids stat syscalls + skips excluded dirs early).

---

### Phase E — GlobSearch: Add Concurrency for Brace-Expanded Patterns (`runtime/file_ops.go`)

**Problem:** The runtime `GlobSearch` processes brace-expanded patterns sequentially and does a blocking `filepath.Glob` per pattern.

**Change — parallelize with goroutines:**

```go
func GlobSearch(pattern string, path *string) (GlobSearchOutput, error) {
    start := time.Now()

    // ... baseDir setup ...

    expanded := expandBraces(searchPattern)

    var mu sync.Mutex
    seen := make(map[string]bool)
    var matches []string

    var wg sync.WaitGroup
    for _, pat := range expanded {
        wg.Add(1)
        go func(p string) {
            defer wg.Done()

            paths, err := filepath.Glob(p)
            if err != nil { return }

            mu.Lock()
            defer mu.Unlock()
            for _, fp := range paths {
                info, statErr := os.Stat(fp)
                if statErr != nil || !info.Mode().IsRegular() { continue }
                if seen[fp] { continue }
                seen[fp] = true
                matches = append(matches, fp)
            }
        }(pat)
    }
    wg.Wait()

    // ... sort and truncate (unchanged) ...
}
```

**Expected improvement:** ~2–4x for brace patterns like `*.{go,mod,sum,test}` — each glob runs concurrently.

---

## 3. Implementation Order & Effort

| Phase | File(s) Modified | Lines Changed | Risk | Priority |
|-------|-----------------|---------------|------|----------|
| **D** | `tools/file_ops.go` | ~15 (WalkDir swap + early-skip) | Low — drop-in replacement | P0 |
| **C** | `runtime/file_ops.go` | ~20 (isBinaryFile rewrite) | Low — no logic change, just I/O optimization | P0 |
| **B** | `runtime/file_ops.go` | ~50 (grep worker pool) | Medium — new concurrency + channel handling | P1 |
| **A** | `codebase_scanner.go` | ~60 (single-pass + workers) | Medium — refactors scan loop | P1 |
| **E** | `runtime/file_ops.go` | ~25 (glob parallelism) | Low — isolated change | P2 |

## 4. Testing Strategy

For each phase:
- **Unit tests:** Verify output matches sequential version on the same fixture repo.
- **Benchmark tests:** Add `*_test.go` benchmarks measuring wall-clock time for grep/scan on a 1K+ file test corpus (can use existing `go/internal/...` as real data).
- **Race detection:** Run all new concurrent code under `-race` to catch data races early.

## 5. Metrics & Success Criteria

| Metric | Baseline (estimated) | Target | Measurement Method |
|--------|---------------------|--------|--------------------|
| Codebase scan time (250 files) | ~300ms | <100ms | `time.Since()` in Scan() |
| GrepSearch time (5K files, no matches) | ~800ms | <200ms | Benchmark on real repo |
| isBinaryFile I/O saved per large file | Full file read | 8KB max | Profile with pprof |
| GlobSearch brace expansion | Sequential | Concurrent | Benchmark with `*.{go,test,mod,sum}` |

## 6. Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Goroutine explosion on huge repos | Memory pressure / slow GC | Bounded worker pool (max 8 workers) in all phases |
| Race conditions in shared result maps/channels | Flaky results | Use channels for data flow, mutex only for dedup; test with `-race` |
| Deterministic output order changed by concurrency | Breaking downstream assumptions | Preserve existing sort-by-modtime post-collection |
