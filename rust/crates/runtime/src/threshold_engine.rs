//! Dynamic compaction threshold calculation based on codebase size and complexity.
//!
//! Uses the [`ScanResult`] from [`CodebaseScanner`](crate::codebase_scanner::ScanResult) to compute
//! an appropriate auto-compaction token threshold that scales with project scope.

use crate::codebase_scanner::ScanResult;

/// Configuration for dynamic threshold calculation.
#[derive(Debug, Clone)]
pub struct ThresholdConfig {
    /// Base multiplier applied to codebase size (e.g., `3.0` means threshold = 3 × `codebase_tokens`).
    pub base_multiplier: f32,
    /// Minimum threshold in tokens — never go below this value.
    pub min_threshold: u32,
    /// Maximum threshold in tokens — never exceed this value.
    pub max_threshold: u32,
}

impl Default for ThresholdConfig {
    fn default() -> Self {
        Self {
            base_multiplier: 3.0,
            min_threshold: 50_000,
            max_threshold: 200_000,
        }
    }
}

/// Result of the dynamic threshold calculation.
#[derive(Debug, Clone)]
pub struct DynamicThreshold {
    /// The computed auto-compaction input token threshold.
    pub auto_compaction_input_tokens: u32,
    /// Estimated session max tokens (1.5× the compaction threshold).
    pub session_max_tokens: u32,
    /// Whether to use aggressive mode for large codebases (> 100K tokens).
    pub aggressive_mode: bool,
}

impl DynamicThreshold {
    /// Returns the auto-compaction input token threshold value.
    #[must_use]
    pub fn threshold(&self) -> u32 {
        self.auto_compaction_input_tokens
    }
}

/// Engine that calculates dynamic compaction thresholds based on codebase metrics.
pub struct ThresholdEngine {
    config: ThresholdConfig,
    /// The most recently computed threshold (set via `apply_scan_result`).
    current_threshold: Option<DynamicThreshold>,
}

impl Default for ThresholdEngine {
    fn default() -> Self {
        Self::new(ThresholdConfig::default())
    }
}

impl ThresholdEngine {
    /// Create a new engine with the given configuration.
    #[must_use]
    pub fn new(config: ThresholdConfig) -> Self {
        Self {
            config,
            current_threshold: None,
        }
    }

    /// Compute and store a dynamic threshold from a codebase scan result.
    #[must_use]
    pub fn apply_scan_result(mut self, scan_result: &ScanResult) -> Self {
        self.current_threshold = Some(self.calculate(scan_result));
        self
    }

    /// Return the currently stored dynamic threshold, if one has been computed.
    #[must_use]
    pub fn get_dynamic_threshold(&self) -> Option<&DynamicThreshold> {
        self.current_threshold.as_ref()
    }

    /// Calculate dynamic thresholds from a codebase scan result.
    #[allow(clippy::cast_possible_truncation)]
    #[allow(clippy::cast_sign_loss)]
    #[allow(clippy::cast_precision_loss)]
    #[must_use]
    pub fn calculate(&self, scan_result: &ScanResult) -> DynamicThreshold {
        // Step 1: Calculate base from codebase size
        let base = (scan_result.estimated_tokens as f32 * self.config.base_multiplier) as u32;

        // Step 2: Determine scale factor by category
        let scale_factor = self.scale_factor_for_size(scan_result.estimated_tokens);

        // Step 3: Apply complexity adjustment
        let complexity_adj = self.complexity_adjustment(scan_result.complexity_score);

        // Step 4: Calculate final threshold
        let mut threshold = (base as f32 * scale_factor * complexity_adj) as u32;

        // Step 5: Clamp to bounds
        threshold = threshold.max(self.config.min_threshold).min(self.config.max_threshold);

        DynamicThreshold {
            auto_compaction_input_tokens: threshold,
            session_max_tokens: (threshold as f32 * 1.5) as u32,
            aggressive_mode: scan_result.estimated_tokens > 100_000,
        }
    }

    /// Get the scale factor for a given codebase size category.
    #[allow(clippy::unused_self)]
    fn scale_factor_for_size(&self, tokens: u32) -> f32 {
        match tokens {
            _ if tokens < 10_000 => 2.0,      // Micro
            _ if tokens < 50_000 => 3.0,      // Small
            _ if tokens < 200_000 => 2.5,     // Medium
            _ if tokens < 1_000_000 => 2.0,   // Large
            _ => 1.5,                         // Enterprise
        }
    }

    /// Apply complexity adjustment to the threshold calculation.
    #[allow(clippy::unused_self)]
    fn complexity_adjustment(&self, score: f32) -> f32 {
        let adjustment = 1.0 + (score - 1.0) * 0.2;
        adjustment.clamp(0.8, 1.5)
    }

    /// Get the current configuration.
    #[must_use]
    pub fn config(&self) -> &ThresholdConfig {
        &self.config
    }

    /// Update the threshold configuration.
    #[must_use]
    pub fn with_config(mut self, config: ThresholdConfig) -> Self {
        self.config = config;
        self
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::codebase_scanner::ScanResult;

    #[test]
    fn default_engine_has_expected_bounds() {
        let engine = ThresholdEngine::default();
        assert_eq!(engine.config.min_threshold, 50_000);
        assert_eq!(engine.config.max_threshold, 200_000);
        assert!((engine.config.base_multiplier - 3.0).abs() < f32::EPSILON);
    }

    #[test]
    fn threshold_scales_with_codebase_size() {
        let engine = ThresholdEngine::default();

        let small_project = ScanResult {
            estimated_tokens: 10_000,
            complexity_score: 1.0,
            ..Default::default()
        };
        let large_project = ScanResult {
            estimated_tokens: 500_000,
            complexity_score: 1.0,
            ..Default::default()
        };

        let small_threshold = engine.calculate(&small_project);
        let large_threshold = engine.calculate(&large_project);

        assert!(
            large_threshold.auto_compaction_input_tokens >= small_threshold.auto_compaction_input_tokens,
            "larger codebase should have equal or higher threshold"
        );
    }

    #[test]
    fn threshold_respects_min_bound() {
        let engine = ThresholdEngine::new(ThresholdConfig {
            min_threshold: 50_000,
            max_threshold: 200_000,
            base_multiplier: 3.0,
        });

        // Tiny project should not go below min
        let tiny = ScanResult {
            estimated_tokens: 100,
            complexity_score: 1.0,
            ..Default::default()
        };
        let result = engine.calculate(&tiny);
        assert!(
            result.auto_compaction_input_tokens >= 50_000,
            "threshold should respect min bound (got {})",
            result.auto_compaction_input_tokens
        );
    }

    #[test]
    fn threshold_respects_max_bound() {
        let engine = ThresholdEngine::new(ThresholdConfig {
            min_threshold: 50_000,
            max_threshold: 200_000,
            base_multiplier: 3.0,
        });

        // Very large project should not exceed max
        let huge = ScanResult {
            estimated_tokens: 10_000_000,
            complexity_score: 1.0,
            ..Default::default()
        };
        let result = engine.calculate(&huge);
        assert!(
            result.auto_compaction_input_tokens <= 200_000,
            "threshold should respect max bound (got {})",
            result.auto_compaction_input_tokens
        );
    }

    #[test]
    fn small_project_gets_higher_scale_factor() {
        let engine = ThresholdEngine::default();

        // Small project: 25K tokens → scale factor 3.0
        let small = ScanResult {
            estimated_tokens: 25_000,
            complexity_score: 1.0,
            ..Default::default()
        };
        let result = engine.calculate(&small);

        // Expected: base = 75K, scale = 3.0, adj ≈ 1.0 → 225K clamped to 200K
        assert!(result.auto_compaction_input_tokens > 100_000, "small project should get high threshold");
    }

    #[test]
    fn aggressive_mode_enabled_for_large_codebases() {
        let engine = ThresholdEngine::default();

        let large = ScanResult {
            estimated_tokens: 200_000,
            complexity_score: 1.5,
            ..Default::default()
        };
        let result = engine.calculate(&large);
        assert!(result.aggressive_mode, "should enable aggressive mode for >100K token codebases");

        let small = ScanResult {
            estimated_tokens: 25_000,
            complexity_score: 1.0,
            ..Default::default()
        };
        let result_small = engine.calculate(&small);
        assert!(
            !result_small.aggressive_mode,
            "should not enable aggressive mode for small codebases"
        );
    }

    #[test]
    fn complexity_adjustment_clamps_between_0_8_and_1_5() {
        let engine = ThresholdEngine::default();

        // Very complex project (score 3.0) → adjustment should be clamped to 1.5
        let very_complex = ScanResult {
            estimated_tokens: 50_000,
            complexity_score: 3.0,
            ..Default::default()
        };
        // With score 3.0: adj = 1.0 + (3.0 - 1.0) * 0.2 = 1.4 → within bounds

        // Very simple project (score 0.5) → adjustment should be clamped to 0.8
        let very_simple = ScanResult {
            estimated_tokens: 50_000,
            complexity_score: 0.5,
            ..Default::default()
        };
        // With score 0.5: adj = 1.0 + (0.5 - 1.0) * 0.2 = 0.9 → within bounds

        let result_complex = engine.calculate(&very_complex);
        let result_simple = engine.calculate(&very_simple);

        assert!(
            result_complex.auto_compaction_input_tokens >= result_simple.auto_compaction_input_tokens,
            "more complex project should have equal or higher threshold"
        );
    }

    #[test]
    fn session_max_tokens_is_1_5x_compaction_threshold() {
        let engine = ThresholdEngine::default();

        let project = ScanResult {
            estimated_tokens: 25_000,
            complexity_score: 1.0,
            ..Default::default()
        };
        let result = engine.calculate(&project);

        #[allow(clippy::cast_precision_loss)]
        let ratio = f64::from(result.session_max_tokens) / f64::from(result.auto_compaction_input_tokens);
        assert!(
            (ratio - 1.5).abs() < 0.01,
            "session max should be ~1.5x compaction threshold"
        );
    }

    #[test]
    fn custom_config_overrides_defaults() {
        let engine = ThresholdEngine::new(ThresholdConfig {
            min_threshold: 30_000,
            max_threshold: 150_000,
            base_multiplier: 2.0,
        });

        // With a small project and lower multiplier, threshold should be within custom bounds
        let small = ScanResult {
            estimated_tokens: 5_000,
            complexity_score: 1.0,
            ..Default::default()
        };
        let result = engine.calculate(&small);

        assert!(result.auto_compaction_input_tokens >= 30_000);
        assert!(result.auto_compaction_input_tokens <= 150_000);
    }

    #[test]
    fn empty_project_returns_min_threshold() {
        let engine = ThresholdEngine::default();

        let empty = ScanResult::default();
        let result = engine.calculate(&empty);

        assert_eq!(result.auto_compaction_input_tokens, 50_000);
        assert!(!result.aggressive_mode);
    }

    #[test]
    fn scale_factor_categories_are_correct() {
        let engine = ThresholdEngine::default();

        // Test each category boundary using approximate equality for floats
        assert!((engine.scale_factor_for_size(1) - 2.0).abs() < f32::EPSILON, "micro (<10K)");
        assert!((engine.scale_factor_for_size(9_999) - 2.0).abs() < f32::EPSILON, "micro edge");
        assert!((engine.scale_factor_for_size(10_000) - 3.0).abs() < f32::EPSILON, "small (10K-50K)");
        assert!((engine.scale_factor_for_size(49_999) - 3.0).abs() < f32::EPSILON, "small edge");
        assert!((engine.scale_factor_for_size(50_000) - 2.5).abs() < f32::EPSILON, "medium (50K-200K)");
        assert!((engine.scale_factor_for_size(199_999) - 2.5).abs() < f32::EPSILON, "medium edge");
        assert!((engine.scale_factor_for_size(200_000) - 2.0).abs() < f32::EPSILON, "large (200K-1M)");
        assert!((engine.scale_factor_for_size(999_999) - 2.0).abs() < f32::EPSILON, "large edge");
        assert!((engine.scale_factor_for_size(1_000_000) - 1.5).abs() < f32::EPSILON, "enterprise (>=1M)");
    }

    #[test]
    fn complexity_adjustment_formula_is_correct() {
        let engine = ThresholdEngine::default();

        // Score of 1.0 → adjustment = 1.0
        assert!((engine.complexity_adjustment(1.0) - 1.0).abs() < f32::EPSILON);

        // Score of 2.0 → adjustment = 1.0 + (2.0 - 1.0) * 0.2 = 1.2
        assert!((engine.complexity_adjustment(2.0) - 1.2).abs() < f32::EPSILON);

        // Score of 0.5 → adjustment = 1.0 + (0.5 - 1.0) * 0.2 = 0.9
        assert!((engine.complexity_adjustment(0.5) - 0.9).abs() < f32::EPSILON);

        // Score of 4.0 → adjustment clamped to 1.5
        assert!((engine.complexity_adjustment(4.0) - 1.5).abs() < f32::EPSILON);

        // Score of 0.0 → adjustment clamped to 0.8
        assert!((engine.complexity_adjustment(0.0) - 0.8).abs() < f32::EPSILON);
    }
}
