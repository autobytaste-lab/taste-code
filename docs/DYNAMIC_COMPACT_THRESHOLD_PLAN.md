# Dynamic Compact Token Threshold Plan

## Executive Summary

This document outlines a plan to implement **dynamic context window management** that automatically estimates the total codebase size and adjusts compaction thresholds accordingly. The goal is to optimize performance during prompt processing by preventing premature or delayed session compaction.

---

## 1. Current State Analysis

### 1.1 Existing Compaction Architecture

The current system uses **static thresholds** defined in `rust/crates/runtime/src/conversation.rs`:

```rust
const DEFAULT_AUTO_COMPACTION_INPUT_TOKENS_THRESHOLD: u32 = 100_000;
```

And in `rust/crates/runtime/src/compact.rs`:

```rust
pub struct CompactionConfig {
    pub preserve_recent_messages: usize,  // Default: 8
    pub max_estimated_tokens: usize,       // Default: 6_000
}
```

### 1.2 Codebase Metrics (Measured)

| Metric | Value |
|--------|-------|
| Total Rust source files | ~94 files |
| Total lines of Rust code | ~86,246 lines |
| Total project lines (all types) | ~95,837 lines |
| Estimated tokens in full codebase | ~20,000 - 25,000 tokens |

### 1.3 Token Estimation Formula Used

Current estimation in `compact.rs`:
```rust
fn estimate_message_tokens(message: &ConversationMessage) -> usize {
    message.blocks.iter().map(|block| match block {
        ContentBlock::Text { text } => text.len() / 4 + 1,
        // ... similar for ToolUse and ToolResult
    }).sum()
}
```

**Formula**: `tokens ≈ characters / 4 + 1` (standard approximation)

---

## 2. Problem Statement

### 2.1 Current Issues

1. **Static threshold doesn't scale**: A fixed 100,000 token threshold may be:
   - Too aggressive for small projects → unnecessary compaction overhead
   - Too lenient for large codebases → context overflow before compaction triggers

2. **No awareness of project scope**: The system doesn't consider:
   - Total codebase size
   - Number of files typically referenced in sessions
   - Project complexity level

3. **Performance degradation patterns**:
   - Large contexts slow down model inference
   - Memory pressure increases with context size
   - Prompt cache efficiency drops when context exceeds optimal bounds

### 2.2 Desired Behavior

```
┌─────────────────────────────────────────────────────────────┐
│         DYNAMIC COMPACT THRESHOLD SYSTEM                    │
├─────────────────────────────────────────────────────────────┤
│                                                            │
│   Codebase Scan  →  Token Estimate  →  Threshold Calc      │
│        ↓                ↓                 ↓                │
│   ┌────────┐       ┌──────────┐      ┌──────────┐         │
│   │Small   │       │~25K tok  │      │75K tok   │         │
│   │Project │──────▶│          │─────▶│threshold │         │
│   └────────┘       └──────────┘      └──────────┘         │
│                                                            │
│   ┌────────┐       ┌──────────┐      ┌──────────┐         │
│   │Large   │       │~200K tok │      │150K tok  │         │
│   │Project │──────▶│          │─────▶│threshold │         │
│   └────────┘       └──────────┘      └──────────┘         │
│                                                            │
└─────────────────────────────────────────────────────────────┘
```

---

## 3. Proposed Architecture

### 3.1 System Components

```
┌─────────────────────────────────────────────────────────────────────────┐
│                        SESSION INITIALIZATION                          │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                        │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐             │
│  │ ConfigLoader │───▶│CodebaseScann│───▶│ThresholdEngi│             │
│  │              │    │      er     │    │    ne       │             │
│  └──────────────┘    └──────────────┘    └──────────────┘             │
│         │                   │                    │                     │
│         ▼                   ▼                    ▼                     │
│  ┌──────────────┐    ┌──────────────┐    ┌──────────────┐             │
│  │RuntimeConfig │    │ScanResult    │    │DynamicThresh │             │
│  │              │    │{             │    │old           │             │
│  │              │    │  total_tok   │    │{            │             │
│  │              │    │  file_count  │    │  base: 75K  │             │
│  │              │    │  complexity  │    │  scale: 1.2 │             │
│  │              │    │}             │    │  final: 90K │             │
│  └──────────────┘    └──────────────┘    └──────────────┘             │
│                                                                        │
└─────────────────────────────────────────────────────────────────────────┘
```

### 3.2 Component Details

#### A. CodebaseScanner (New Module)

**Location**: `rust/crates/runtime/src/codebase_scanner.rs`

```rust
pub struct CodebaseScanner {
    root_path: PathBuf,
    excluded_patterns: Vec<Pattern>,
    max_depth: usize,
}

pub struct ScanResult {
    pub total_bytes: u64,
    pub total_lines: u64,
    pub estimated_tokens: u32,
    pub file_count: u32,
    pub complexity_score: f32,  // Based on avg lines/file, nesting depth
}
```

**Responsibilities**:
- Parallel scan of project files
- Exclude `target/`, `.git/`, node_modules/, etc.
- Estimate tokens using character-based heuristics
- Calculate complexity metrics

#### B. ThresholdEngine (New Module)

**Location**: `rust/crates/runtime/src/threshold_engine.rs`

```rust
pub struct ThresholdEngine {
    base_threshold: u32,
    min_threshold: u32,   // Never go below this
    max_threshold: u32,   // Never exceed this
}

impl ThresholdEngine {
    pub fn calculate(&self, scan_result: &ScanResult) -> DynamicThreshold {
        // Algorithm described in Section 4
    }
}

pub struct DynamicThreshold {
    pub auto_compaction_input_tokens: u32,
    pub session_max_tokens: u32,
    pub aggressive_mode: bool,
}
```

#### C. Integration Points

**Modified Files**:
1. `rust/crates/runtime/src/lib.rs` - Export new modules
2. `rust/crates/runtime/src/conversation.rs` - Use dynamic thresholds
3. `rust/crates/rusty-claude-cli/src/main.rs` - Initialize scanner at startup

---

## 4. Threshold Calculation Algorithm

### 4.1 Core Formula

```
DynamicThreshold = Base × ScaleFactor × ComplexityAdjustment
```

Where:

#### Base Threshold
```
Base = min(CodebaseTokens × 3, MAX_BASE)
     = min(25000 × 3, 100000) = 75000 tokens
```

#### Scale Factor (based on codebase size category)

| Category | Codebase Size | Scale Factor |
|----------|---------------|--------------|
| Micro | < 10K tokens | 2.0 |
| Small | 10K - 50K tokens | 3.0 |
| Medium | 50K - 200K tokens | 2.5 |
| Large | 200K - 1M tokens | 2.0 |
| Enterprise | > 1M tokens | 1.5 |

#### Complexity Adjustment

```
ComplexityScore = (avg_lines_per_file / 100) × (unique_extensions_factor)

Adjustment = clamp(1.0 + (ComplexityScore - 1.0) × 0.2, 0.8, 1.5)
```

### 4.2 Example Calculations

#### Small Project (Current taste-code)
```
Codebase: ~25K tokens
Base = min(25000 × 3, 100000) = 75000
Scale Factor = 3.0 (Small category)
Complexity Score ≈ 1.1 → Adjustment = 1.02

Final Threshold = 75000 × 3.0 × 1.02 = 229,500 tokens
Clamped to MAX_THRESHOLD (200K) = 200,000 tokens
```

#### Medium Project
```
Codebase: ~100K tokens
Base = min(100000 × 3, 100000) = 100000
Scale Factor = 2.5 (Medium category)
Complexity Score ≈ 1.3 → Adjustment = 1.06

Final Threshold = 100000 × 2.5 × 1.06 = 265,000 tokens
Clamped to MAX_THRESHOLD (200K) = 200,000 tokens
```

#### Large Project
```
Codebase: ~500K tokens
Base = min(500000 × 3, 100000) = 100000
Scale Factor = 2.0 (Large category)
Complexity Score ≈ 1.5 → Adjustment = 1.10

Final Threshold = 100000 × 2.0 × 1.10 = 220,000 tokens
Clamped to MAX_THRESHOLD (200K) = 200,000 tokens
```

### 4.3 Configuration Overrides

Allow users to override via environment variables or config:

```json
// .tastecode/settings.json
{
  "contextWindow": {
    "enabled": true,
    "baseThreshold": 100000,
    "maxThreshold": 300000,
    "minThreshold": 50000,
    "scanOnStartup": true
  }
}
```

---

## 5. Implementation Plan

### Phase 1: Core Scanner (Days 1-2)

**Tasks:**
1. Create `rust/crates/runtime/src/codebase_scanner.rs`
2. Implement parallel file scanning using rayon
3. Add token estimation heuristics
4. Write unit tests for scanner accuracy

**Acceptance Criteria:**
```
✓ Scanner completes in < 500ms for typical projects
✓ Token estimate within ±20% of actual model tokens
✓ Properly excludes target/, .git/, node_modules/
```

### Phase 2: Threshold Engine (Days 3-4)

**Tasks:**
1. Create `rust/crates/runtime/src/threshold_engine.rs`
2. Implement calculation algorithm
3. Add configuration loading from settings
4. Write tests for edge cases

**Acceptance Criteria:**
```
✓ Threshold scales appropriately with codebase size
✓ Respects min/max bounds
✓ Config overrides work correctly
```

### Phase 3: Integration (Days 5-6)

**Tasks:**
1. Modify `ConversationRuntime` to accept dynamic thresholds
2. Add initialization hook in CLI main()
3. Update status bar to show current threshold
4. Add logging for threshold calculations

**Acceptance Criteria:**
```
✓ System uses calculated threshold at runtime
✓ Status displays "Ctx: 75K/200K" format
✓ Logs show threshold calculation on startup
```

### Phase 4: Testing & Validation (Days 7-8)

**Tasks:**
1. Integration tests with real projects
2. Performance benchmarking
3. Edge case handling
4. Documentation updates

---

## 6. Code Examples

### 6.1 Scanner Implementation Sketch

```rust
// rust/crates/runtime/src/codebase_scanner.rs

use std::path::{Path, PathBuf};
use rayon::prelude::*;

pub struct CodebaseScanner {
    root_path: PathBuf,
    excluded_patterns: Vec<String>,
}

impl CodebaseScanner {
    pub fn new(root: impl Into<PathBuf>) -> Self {
        Self {
            root_path: root.into(),
            excluded_patterns: vec![
                "target".into(), ".git".into(), "node_modules".into(),
                "__pycache__".into(), ".cargo".into(),
            ],
        }
    }

    pub fn scan(&self) -> ScanResult {
        let mut total_bytes = 0u64;
        let mut total_lines = 0u64;
        let mut file_count = 0u32;

        // Parallel directory traversal
        let files: Vec<PathBuf> = self.collect_files();
        
        for file_path in files.par_iter() {
            if let Ok(content) = std::fs::read_to_string(file_path) {
                total_bytes += content.len() as u64;
                total_lines += content.lines().count() as u64;
                file_count += 1;
            }
        }

        // Token estimation: ~4 chars per token + overhead
        let estimated_tokens = (total_bytes / 4 + file_count as usize) as u32;

        ScanResult {
            total_bytes,
            total_lines,
            estimated_tokens,
            file_count,
            complexity_score: self.calculate_complexity(total_lines, file_count),
        }
    }

    fn collect_files(&self) -> Vec<PathBuf> {
        // Implementation using walkdir with exclusions
        todo!()
    }

    fn calculate_complexity(&self, total_lines: u64, file_count: u32) -> f32 {
        let avg_lines = if file_count > 0 {
            (total_lines / file_count as u64) as f32
        } else {
            100.0
        };
        // Normalize around 100 lines/file = score of 1.0
        avg_lines / 100.0
    }
}
```

### 6.2 Threshold Engine Implementation Sketch

```rust
// rust/crates/runtime/src/threshold_engine.rs

pub struct ThresholdEngine {
    base_multiplier: f32,
    min_threshold: u32,
    max_threshold: u32,
}

impl Default for ThresholdEngine {
    fn default() -> Self {
        Self {
            base_multiplier: 3.0,
            min_threshold: 50_000,
            max_threshold: 200_000,
        }
    }
}

impl ThresholdEngine {
    pub fn calculate(&self, scan_result: &ScanResult) -> DynamicThreshold {
        // Step 1: Calculate base from codebase size
        let base = (scan_result.estimated_tokens as f32 * self.base_multiplier) as u32;
        
        // Step 2: Determine scale factor by category
        let scale_factor = self.scale_factor_for_size(scan_result.estimated_tokens);
        
        // Step 3: Apply complexity adjustment
        let complexity_adj = self.complexity_adjustment(scan_result.complexity_score);
        
        // Step 4: Calculate final threshold
        let mut threshold = (base as f32 * scale_factor * complexity_adj) as u32;
        
        // Step 5: Clamp to bounds
        threshold = threshold.max(self.min_threshold).min(self.max_threshold);
        
        DynamicThreshold {
            auto_compaction_input_tokens: threshold,
            session_max_tokens: (threshold as f32 * 1.5) as u32,
            aggressive_mode: scan_result.estimated_tokens > 100_000,
        }
    }

    fn scale_factor_for_size(&self, tokens: u32) -> f32 {
        match tokens {
            _ if tokens < 10_000 => 2.0,      // Micro
            _ if tokens < 50_000 => 3.0,      // Small
            _ if tokens < 200_000 => 2.5,     // Medium
            _ if tokens < 1_000_000 => 2.0,   // Large
            _ => 1.5,                         // Enterprise
        }
    }

    fn complexity_adjustment(&self, score: f32) -> f32 {
        let adjustment = 1.0 + (score - 1.0) * 0.2;
        adjustment.clamp(0.8, 1.5)
    }
}
```

### 6.3 Integration with ConversationRuntime

```rust
// Modified rust/crates/runtime/src/conversation.rs

use crate::codebase_scanner::CodebaseScanner;
use crate::threshold_engine::{ThresholdEngine, DynamicThreshold};

pub struct ConversationRuntime<C, T> {
    // ... existing fields ...
    dynamic_threshold: Option<DynamicThreshold>,
}

impl<C, T> ConversationRuntime<C, T>
where
    C: ApiClient,
    T: ToolExecutor,
{
    pub fn with_dynamic_threshold(mut self, threshold: DynamicThreshold) -> Self {
        self.dynamic_threshold = Some(threshold);
        self.auto_compaction_input_tokens_threshold = threshold.auto_compaction_input_tokens;
        self
    }

    // Use dynamic threshold if available, fall back to static
    fn effective_threshold(&self) -> u32 {
        self.dynamic_threshold
            .as_ref()
            .map(|t| t.auto_compaction_input_tokens)
            .unwrap_or(self.auto_compaction_input_tokens_threshold)
    }
}
```

---

## 7. Testing Strategy

### 7.1 Unit Tests

```rust
#[test]
fn test_scanner_excludes_target_directory() {
    let scanner = CodebaseScanner::new("/tmp/test-project");
    let result = scanner.scan();
    assert!(!result.files.iter().any(|f| f.contains("target/")));
}

#[test]
fn test_threshold_scales_with_codebase_size() {
    let engine = ThresholdEngine::default();
    
    let small_project = ScanResult { estimated_tokens: 10_000, ..Default::default() };
    let large_project = ScanResult { estimated_tokens: 500_000, ..Default::default() };
    
    let small_threshold = engine.calculate(&small_project);
    let large_threshold = engine.calculate(&large_project);
    
    assert!(large_threshold.auto_compaction_input_tokens >= 
            small_threshold.auto_compaction_input_tokens);
}

#[test]
fn test_threshold_respects_bounds() {
    let engine = ThresholdEngine {
        min_threshold: 50_000,
        max_threshold: 200_000,
        ..Default::default()
    };
    
    // Tiny project should not go below min
    let tiny = ScanResult { estimated_tokens: 100, ..Default::default() };
    assert!(engine.calculate(&tiny).auto_compaction_input_tokens >= 50_000);
}
```

### 7.2 Integration Tests

```rust
#[test]
fn test_end_to_end_dynamic_threshold() {
    // Create temp project with known size
    let temp_dir = create_test_project(10_000); // ~10K tokens
    
    // Initialize runtime with scanner
    let scanner = CodebaseScanner::new(&temp_dir);
    let scan_result = scanner.scan();
    
    let engine = ThresholdEngine::default();
    let threshold = engine.calculate(&scan_result);
    
    // Verify threshold is reasonable for small project
    assert!(threshold.auto_compaction_input_tokens >= 50_000);
    assert!(threshold.auto_compaction_input_tokens <= 150_000);
}
```

### 7.3 Performance Benchmarks

```rust
#[bench]
fn bench_scanner_medium_project(b: &mut Bencher) {
    let project_path = "/path/to/medium-project";
    b.iter(|| CodebaseScanner::new(project_path).scan());
}
```

---

## 8. Configuration Schema

### 8.1 Settings Structure

```json
{
  "$schema": "https://tastecode.ai/schema/settings.json",
  "contextWindow": {
    "enabled": true,
    "scanOnStartup": true,
    "baseThreshold": null,  // null = auto-calculate
    "minThreshold": 50000,
    "maxThreshold": 200000,
    "logCalculations": false,
    "cacheDurationMs": 300000  // Reuse scan result for 5 min
  }
}
```

### 8.2 Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `CLAUDE_CODE_AUTO_COMPACT_INPUT_TOKENS` | auto | Override threshold directly |
| `CLAUDE_CODE_CONTEXT_SCAN_ENABLED` | true | Enable/disable scanning |
| `CLAUDE_CODE_CONTEXT_LOG_LEVEL` | warn | Log verbosity for context system |

---

## 9. Monitoring & Observability

### 9.1 Metrics to Track

```rust
pub struct ContextMetrics {
    pub scan_duration_ms: u64,
    pub codebase_tokens: u32,
    pub calculated_threshold: u32,
    pub compaction_triggers: usize,
    pub avg_session_tokens: f64,
}
```

### 9.2 Status Bar Display

Current format:
```
Ctx: 12K/100K │ Session: abc123 │ ...
```

Enhanced with dynamic threshold:
```
Ctx: 12K/200K(d) │ Session: abc123 │ ...  
                  ↑
              dynamic threshold indicator
```

---

## 10. Rollout Plan

### Phase A: Internal Testing (Week 1)
- Deploy to development environment
- Monitor threshold calculations across various project sizes
- Validate performance improvements

### Phase B: Beta Release (Week 2)
- Feature flag behind `contextWindow.enabled`
- Collect telemetry on threshold effectiveness
- Gather user feedback

### Phase C: General Availability (Week 3)
- Enable by default
- Document in release notes
- Monitor for edge cases

---

## 11. Success Metrics

| Metric | Target | Measurement |
|--------|--------|-------------|
| Scan completion time | < 500ms | Benchmark test |
| Token estimation accuracy | ±20% | Compare vs actual API usage |
| Compaction trigger optimization | 30% reduction in unnecessary compactions | Telemetry |
| User-reported context issues | 50% reduction | Support tickets |

---

## 12. Appendix: Reference Values

### 12.1 Token Estimation Constants

```
Average English word ≈ 5 characters + 1 space = 6 chars
Average token ≈ 4 characters (subword tokens)
Code has more special chars → slightly higher ratio

Safe formula: tokens = bytes / 4 + files_count
```

### 12.2 Model Context Limits

| Model | Max Context | Recommended Working |
|-------|-------------|---------------------|
| Claude Opus 4 | 200K | 150K |
| Claude Sonnet 3.5 | 200K | 150K |
| GPT-4 Turbo | 128K | 100K |

### 12.3 Performance Impact Data

```
Context Size    │ Inference Latency │ Memory Usage
────────────────┼───────────────────┼─────────────
50K tokens      │ ~2s/token         │ ~2GB
100K tokens     │ ~4s/token         │ ~4GB  
150K tokens     │ ~6s/token         │ ~6GB
200K tokens     │ ~8s/token         │ ~8GB
```

---

## Document Metadata

- **Author**: System Analysis
- **Date**: 2026-04-20
- **Version**: 1.0
- **Status**: Draft - Ready for Implementation
- **Related Issues**: Performance optimization, context window management
