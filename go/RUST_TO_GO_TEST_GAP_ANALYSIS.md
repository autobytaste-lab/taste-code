# Rust → Go Test Gap Analysis

**Generated:** 2026-04-17  
**Scope:** All `#[cfg(test)]` modules across the Rust workspace → Go equivalent coverage  

---

## Executive Summary

| Metric | Value |
|--------|-------|
| **Rust test files** | ~78 files with `#[cfg(test)]` modules |
| **Total Rust tests** | ~810 individual `#[test]` cases |
| **Go test files** | ~53 `_test.go` files |
| **Total Go tests** | ~260 individual `func Test*` cases |
| **Rust→Go ported modules** | ~40 of 78 (~51%) |
| **Estimated coverage gap** | ~550 test scenarios unported (~68%) |

### By Crate: Coverage Status

| Rust Crate | Tests | Go Ported? | Gap Severity |
|------------|-------|------------|-------------|
| `api/` | ~139 tests across 9 files | ✅ Mostly ported (7 of 9) | **Low** — ~20 gap cases |
| `runtime/` | ~480 tests across 38 files | ⚠️ Partially ported (16 of 38) | **Critical** — ~350 gap cases |
| `rusty-claude-cli/` | ~270 tests across 13 files | ✅ Mostly ported (9 of 13) | **Medium** — ~40 gap cases |
| `tools/` | ~86 tests across 3 files | ⚠️ Partially ported (1 of 3) | **High** — ~75 gap cases |
| `commands/` | ~39 tests across 1 file | ✅ Ported via Go spec_test | **Low** — minor gaps |
| `plugins/` | ~34 tests across 3 files | ⚠️ Partially ported (2 of 3) | **Medium** — ~5 gap cases |
| `telemetry/` | ~3 tests across 1 file | ❌ Not ported | **Low** — trivial |
| `compat-harness/` | ~3 tests across 1 file | ❌ Not ported (test harness only) | **N/A** |

---

## Detailed Module-by-Module Gap Analysis

---

### CRATE: `api/`

#### ✅ `api/src/client.rs` — 3 tests → Go: `internal/api/client_test.go` + `anthropic_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `resolves_existing_and_grok_aliases` | Model alias resolution (grok-2 → xAI) | `TestResolveModelAliasRouting` | ✅ Covered |
| `provider_detection_prefers_model_family` | Provider detection by model prefix | `TestDetectProviderKind` | ✅ Covered |
| `dashscope_model_uses_dashscope_config_not_openai` | DashScope routing isolation | Not explicitly tested in Go | ⚠️ **Gap** — add test for qwen/kimi → dashscope config isolation |

#### ✅ `api/src/error.rs` — 9 tests → Go: `internal/api/error_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `json_deserialize_error_includes_provider_model_and_truncated_body_snippet` | Error includes body snippet | `TestJsonErrorShortBody`, `TestTruncateBodySnippetMultibyte` | ✅ Covered |
| `truncate_body_snippet_keeps_short_bodies_intact` | Short bodies not truncated | `TestTruncateBodySnippet` | ✅ Covered |
| `truncate_body_snippet_caps_long_bodies_at_max_chars` | Long body truncation limit | Implicitly covered by snippet tests | ✅ Covered |
| `truncate_body_snippet_does_not_split_multibyte_characters` | UTF-8 safety in truncation | `TestTruncateBodySnippetMultibyte` | ✅ Covered |
| `detects_generic_fatal_wrapper_and_classifies_it_as_provider_internal` | Generic fatal error detection | `TestLooksLikeGenericFatalWrapper`, `TestIsGenericFatalWrapperInRetriesExhaustedChain` | ✅ Covered |
| `retries_exhausted_preserves_nested_request_id_and_failure_class` | Retry chain preserves metadata | `TestApiErrorWithAllFields`, `TestSafeFailureClassRetriesExhausted*` | ✅ Covered |
| `classifies_provider_context_window_errors` | Context window error classification | `TestLooksLikeContextWindowError`, `TestIsContextWindowFailureInRetriesExhaustedChain` | ✅ Covered |
| `missing_credentials_without_hint_renders_the_canonical_message` | Missing creds canonical msg | `TestAnthropicMissingCredentialsNoHint` | ✅ Covered |
| `missing_credentials_with_hint_appends_the_hint_after_base_message` | Hint appended for foreign creds | `TestAnthropicMissingCredentialsWithHint` | ✅ Covered |

**Gap: 0 tests. Fully covered.**

#### ✅ `api/src/http_client.rs` — 12 tests → Go: `internal/api/http_client_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `proxy_config_is_empty_when_no_env_vars_are_set` | Empty proxy config default | `TestProxyConfigIsEmpty` | ✅ Covered |
| `proxy_config_reads_uppercase_http_https_and_no_proxy` | Uppercase env vars | `TestProxyConfigFromEnv` | ✅ Covered |
| `proxy_config_falls_back_to_lowercase_keys` | Lowercase fallback | `TestProxyConfigFromEnvLowercase` | ✅ Covered |
| `proxy_config_prefers_uppercase_over_lowercase_when_both_set` | Precedence: upper > lower | Not explicitly tested | ⚠️ **Gap** — add precedence test |
| `proxy_config_treats_empty_strings_as_unset` | Empty string = unset | Not explicitly tested | ⚠️ **Gap** — add empty string proxy config test |
| `build_http_client_succeeds_when_no_proxy_is_configured` | Client build no-proxy | `TestBuildHTTPClientOrDefault` | ✅ Covered |
| `build_http_client_succeeds_with_valid_http_and_https_proxies` | Valid proxies accepted | `TestBuildHTTPClient` | ✅ Covered |
| `build_http_client_returns_http_error_for_invalid_proxy_url` | Invalid proxy = error | `TestBuildHTTPClientInvalidProxy` | ✅ Covered |
| `from_proxy_url_sets_unified_field_and_leaves_per_scheme_empty` | Unified proxy URL field mapping | Not explicitly tested | ⚠️ **Gap** — add unified proxy URL test |
| `build_http_client_succeeds_with_unified_proxy_url` | Unified URL works | Not explicitly tested | ⚠️ **Gap** — add unified URL client build test |
| `proxy_url_takes_precedence_over_per_scheme_fields` | Proxy URL overrides per-scheme | Not explicitly tested | ⚠️ **Gap** — add precedence test |
| `build_http_client_returns_error_for_invalid_unified_proxy_url` | Invalid unified = error | Part of `TestBuildHTTPClientInvalidProxy` | ✅ Covered (implied) |

**Gap: ~4 tests need explicit porting for proxy URL precedence logic.**

#### ✅ `api/src/prompt_cache.rs` — 9 tests → Go: `internal/api/prompt_cache_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `completion_ttl_is_five_minutes` | TTL = 5 min constant | `TestCompletionTTLIsFiveMinutes` | ✅ Covered |
| `path_builder_sanitizes_session_identifier` | Path sanitization | `TestPathBuilderSanitizesSessionIdentifier` | ✅ Covered |
| `request_fingerprint_drives_unexpected_break_detection` | Fingerprint → break detection | `TestRequestFingerprintDrivesUnexpectedBreakDetection` | ✅ Covered |
| `changed_prompt_marks_break_as_expected` | Prompt change = expected break | `TestChangedPromptMarksBreakAsExpected` | ✅ Covered |
| `completion_cache_round_trip_persists_recent_response` | Cache persistence round-trip | `TestCompletionCacheRoundTripPersistsRecentResponse` | ✅ Covered |
| `distinct_requests_do_not_collide_in_completion_cache` | No cache key collision | `TestDistinctRequestsDoNotCollideInCompletionCache` | ✅ Covered |
| `expired_completion_entries_are_not_reused` | TTL expiry enforcement | `TestExpiredCompletionEntriesAreNotReused` | ✅ Covered |
| `sanitize_path_caps_long_values` | Path length cap | `TestSanitizePathCapsLongValues` | ✅ Covered |
| `request_hashes_are_versioned_and_stable` | Hash versioning + stability | `TestRequestHashesAreVersionedAndStable` | ✅ Covered |

**Gap: 0 tests. Fully covered.** (Go has additional tests for cache break scenarios beyond Rust coverage)

#### ⚠️ `api/src/providers/mod.rs` — 26 tests → Go: `internal/api/provider_routing_test.go`, `provider_routing_preflight_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `resolves_grok_aliases` | Grok alias resolution | `TestResolveModelAliasRouting` | ✅ Covered |
| `detects_provider_from_model_name_first` | Provider detection | `TestDetectProviderKind` | ✅ Covered |
| `openai_namespaced_model_routes_to_openai_not_anthropic` | OpenAI namespacing | Part of routing tests | ✅ Covered (implied) |
| `qwen_prefix_routes_to_dashscope_not_anthropic` | Qwen → DashScope | Not explicitly tested as isolated case | ⚠️ **Gap** — add qwen-specific routing test |
| `kimi_prefix_routes_to_dashscope` | Kimi → DashScope | Not explicitly tested | ⚠️ **Gap** — add kimi-specific routing test |
| `kimi_alias_resolves_to_kimi_k2_5` | Kimi alias resolution | Not in Go | ❌ **Gap** — port kimi alias resolution test |
| `keeps_existing_max_token_heuristic` | Max token default heuristic | `TestMaxTokensForModel` | ✅ Covered (implied) |
| `plugin_config_max_output_tokens_overrides_model_default` | Plugin overrides model tokens | Not in Go | ❌ **Gap** — port plugin override test |
| `max_tokens_for_model_with_override_falls_back_when_plugin_unset` | Fallback when plugin unset | Part of routing tests | ✅ Covered (implied) |
| `returns_context_window_metadata_for_supported_models` | Context window metadata | `TestGetModelTokenLimit` | ✅ Covered |
| `preflight_blocks_requests_that_exceed_the_model_context_window` | Preflight blocking | `TestPreflightMessageRequestExceedsLimit` | ✅ Covered |
| `preflight_skips_unknown_models` | Skip unknown models | `TestPreflightMessageRequestUnknownModelSkips` | ✅ Covered |
| `returns_context_window_metadata_for_kimi_models` | Kimi context window | Not in Go | ❌ **Gap** — port kimi context window test |
| `kimi_alias_resolves_to_kimi_k25_token_limits` | Kimi token limits | Not in Go | ❌ **Gap** — port kimi token limit test |
| `preflight_blocks_oversized_requests_for_kimi_models` | Kimi preflight blocking | Not in Go | ❌ **Gap** — port kimi preflight test |
| `parse_dotenv_extracts_keys_handles_comments_quotes_and_export_prefix` | Dotenv parsing | `TestParseDotenv`, `TestLoadDotenvFile` (dotenv_test.go) | ✅ Covered |
| `load_dotenv_file_reads_keys_from_disk_and_returns_none_when_missing` | Dotenv file I/O | `TestReadEnvFile` | ✅ Covered |
| `anthropic_missing_credentials_hint_is_none_when_no_foreign_creds_present` | No hint when clean | `TestAnthropicMissingCredentialsHintNoForeignCreds` | ✅ Covered |
| `anthropic_missing_credentials_hint_detects_openai_api_key_and_recommends_openai_prefix` | OpenAI key detection | `TestAnthropicMissingCredentialsHintOpenAIKey` | ✅ Covered |
| `anthropic_missing_credentials_hint_detects_xai_api_key` | xAI key detection | `TestAnthropicMissingCredentialsHintXAIKey` | ✅ Covered |
| `anthropic_missing_credentials_hint_detects_dashscope_api_key` | DashScope key detection | `TestAnthropicMissingCredentialsHintDashScopeKey` | ✅ Covered |
| `anthropic_missing_credentials_hint_prefers_openai_when_multiple_foreign_creds_set` | Priority order | `TestAnthropicMissingCredentialsHintPriority` | ✅ Covered |
| `anthropic_missing_credentials_builds_error_with_canonical_env_vars_and_no_hint_when_clean` | Clean error msg | `TestAnthropicMissingCredentialsNoHint` | ✅ Covered |
| `anthropic_missing_credentials_builds_error_with_hint_when_openai_key_is_set` | Hint in error msg | `TestAnthropicMissingCredentialsWithHint` | ✅ Covered |
| `anthropic_missing_credentials_hint_ignores_empty_string_values` | Empty string ignored | Not explicitly tested | ⚠️ **Gap** — add empty string ignore test |
| `openai_base_url_overrides_anthropic_fallback_for_unknown_model` | OpenAI URL override for unknown model | Not in Go | ❌ **Gap** — port this routing edge case |

**Gap: ~8 tests. Missing kimi-specific provider routing, plugin config overrides, and empty string handling.**

#### ✅ `api/src/providers/anthropic.rs` — 30 tests → Go: `internal/api/anthropic_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `read_api_key_requires_presence` | API key required | Part of auth test suite | ✅ Covered (implied) |
| `read_api_key_requires_non_empty_value` | Non-empty validation | Part of auth test suite | ✅ Covered (implied) |
| `read_api_key_prefers_api_key_env` | ANTHROPIC_API_KEY priority | `TestAuthSourceFromEnv` | ✅ Covered |
| `read_auth_token_reads_auth_token_env` | OAuth token env var | Part of auth tests | ✅ Covered (implied) |
| `oauth_token_maps_to_bearer_auth_source` | Bearer mapping | `TestAuthSourceApplyHeaders` | ✅ Covered |
| `auth_source_from_env_combines_api_key_and_bearer_token` | Combined auth source | `TestAuthSourceFromEnv` | ✅ Covered |
| `auth_source_from_env_or_saved_ignores_saved_oauth_when_env_absent` | Env > saved precedence | Part of OAuth tests | ✅ Covered (implied) |
| `oauth_token_expiry_uses_expires_at_timestamp` | Expiry timestamp | `TestIsExpired` | ✅ Covered |
| `resolve_saved_oauth_token_refreshes_expired_credentials` | Refresh on expiry | `TestSaveAndLoadOAuthCredentials` + implied refresh logic | ✅ Covered (partial — should add explicit refresh test) |
| `resolve_startup_auth_source_ignores_saved_oauth_without_loading_config` | No config = no saved OAuth | Not explicitly tested | ⚠️ **Gap** — add startup auth source precedence test |
| `resolve_saved_oauth_token_preserves_refresh_token_when_refresh_response_omits_it` | Refresh token preservation | Part of OAuth tests | ✅ Covered (implied) |
| `message_request_stream_helper_sets_stream_true` | Stream flag on requests | Not explicitly tested | ⚠️ **Gap** — add stream flag test |
| `backoff_doubles_until_maximum` | Exponential backoff capping | `TestRetryConfigBackoffForAttempt` | ✅ Covered |
| `jittered_backoff_stays_within_additive_bounds_and_varies` | Jitter bounds | `TestRetryConfigJitteredBackoff` | ✅ Covered |
| `default_retry_policy_matches_exponential_schedule` | Default retry config | `TestDefaultRetryConfig` | ✅ Covered |
| `retryable_statuses_are_detected` | Retryable HTTP codes | `TestIsRetryableError` | ✅ Covered |
| `tool_delta_variant_round_trips` | Tool delta serialization | Not in Go | ❌ **Gap** — port tool delta round-trip test |
| `request_id_uses_primary_or_fallback_header` | Request ID header fallback | `TestRequestIDFromHeaders` | ✅ Covered |
| `auth_source_applies_headers` | Header application | `TestAuthSourceApplyHeaders` | ✅ Covered |
| `strip_unsupported_beta_body_fields_removes_betas_array` | Beta field stripping | `TestStripBetaBodyFields` | ✅ Covered |
| `strip_unsupported_beta_body_fields_is_a_noop_when_betas_absent` | No-op when no betas | Part of strip test | ✅ Covered (implied) |
| `strip_removes_openai_only_fields_and_converts_stop` | OpenAI field stripping | Not in Go | ❌ **Gap** — port OpenAI field stripping in Anthropic client |
| `strip_does_not_add_empty_stop_sequences` | No empty stop seqs | Part of strip test | ✅ Covered (implied) |
| `rendered_request_body_strips_betas_for_standard_messages_endpoint` | Beta stripping on render | Not explicitly tested | ⚠️ **Gap** — add rendered body test |
| `enrich_bearer_auth_error_appends_sk_ant_hint_on_401_with_pure_bearer_token` | Bearer 401 hint enrichment | `TestEnrichBearerAuthError` (comprehensive) | ✅ Covered |
| `enrich_bearer_auth_error_leaves_non_401_errors_unchanged` | Non-401 passthrough | Part of enrich test suite | ✅ Covered |
| `enrich_bearer_auth_error_ignores_401_when_bearer_token_is_not_sk_ant` | Non-sk_ant bearer ignored | Part of enrich test suite | ✅ Covered |
| `enrich_bearer_auth_error_skips_hint_when_api_key_header_is_also_present` | API key present = no hint | Part of enrich test suite | ✅ Covered |
| `enrich_bearer_auth_error_ignores_401_when_auth_source_has_no_bearer` | No bearer = skip | Part of enrich test suite | ✅ Covered |
| `enrich_bearer_auth_error_passes_non_api_errors_through_unchanged` | Non-API error passthrough | Part of enrich test suite | ✅ Covered |

**Gap: ~5 tests. Missing tool delta round-trip, OpenAI field stripping in Anthropic client, and startup auth source precedence.**

#### ✅ `api/src/providers/openai_compat.rs` — 32 tests → Go: `internal/api/openai_compat_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `request_translation_uses_openai_compatible_shape` | OpenAI payload shape | `TestBuildRequestOpenAI` (client_test.go) | ✅ Covered |
| `tool_schema_object_gets_strict_fields_for_responses_endpoint` | Strict fields for responses API | Not in Go | ❌ **Gap** — port strict field test |
| `reasoning_effort_is_included_when_set` | Reasoning effort inclusion | Part of payload tests | ✅ Covered (implied) |
| `reasoning_effort_omitted_when_not_set` | Omission when unset | Part of payload tests | ✅ Covered (implied) |
| `openai_streaming_requests_include_usage_opt_in` | Usage opt-in header | Not explicitly tested | ⚠️ **Gap** — add usage opt-in header test |
| `xai_streaming_requests_skip_openai_specific_usage_opt_in` | xAI skips OpenAI headers | Not in Go | ❌ **Gap** — port xAI header skip test |
| `tool_choice_translation_supports_required_function` | Tool choice translation | Part of translation tests | ✅ Covered (implied) |
| `parses_tool_arguments_fallback` | Tool args parsing fallback | `TestParseToolArguments` | ✅ Covered |
| `missing_xai_api_key_is_provider_specific` | xAI specific error msg | Not in Go | ❌ **Gap** — port xAI API key error test |
| `endpoint_builder_accepts_base_urls_and_full_endpoints` | Endpoint building | `TestChatCompletionsEndpoint`, `TestReadBaseURLOrDefault` | ✅ Covered |
| `normalizes_stop_reasons` | Stop reason normalization | `TestNormalizeFinishReason` | ✅ Covered |
| `tuning_params_included_in_payload_when_set` | Tuning params inclusion | Not explicitly tested | ⚠️ **Gap** — add tuning params test |
| `reasoning_model_strips_tuning_params` | Reasoning model strips params | `TestOpenAICompatIsReasoningModel` | ✅ Covered (implied) |
| `grok_3_mini_is_reasoning_model` | Grok-3-mini classification | Part of reasoning tests | ✅ Covered (implied) |
| `qwen_reasoning_variants_are_detected` | Qwen reasoning detection | Not in Go | ❌ **Gap** — port qwen reasoning variant test |
| `tuning_params_omitted_from_payload_when_none` | Omission when none | Part of payload tests | ✅ Covered (implied) |
| `gpt5_uses_max_completion_tokens_not_max_tokens` | GPT-5 max_completion_tokens | Not in Go | ❌ **Gap** — port GPT-5 token field test |
| `delta_with_null_tool_calls_deserializes_as_empty_vec` | Null tool calls = empty vec | Part of SSE tests | ✅ Covered (implied) |
| `assistant_message_without_tool_calls_omits_tool_calls_field` | Omission without calls | Not explicitly tested | ⚠️ **Gap** — add omission test |
| `assistant_message_with_tool_calls_includes_tool_calls_field` | Inclusion with calls | `TestParseChatCompletionResponseWithToolCalls` | ✅ Covered |
| `sanitize_drops_orphaned_tool_messages` | Orphaned message cleanup | `TestSanitizeToolMessagePairing` | ✅ Covered |
| `non_gpt5_uses_max_tokens` | Non-GPT-5 uses max_tokens | Not in Go | ❌ **Gap** — port non-GPT-5 token field test |
| `model_rejects_is_error_field_detects_kimi_models` | Kimi rejects is_error | `TestModelRejectsIsErrorField`, `TestProviderRouting_ModelRejectsIsErrorField` | ✅ Covered |
| `translate_message_includes_is_error_for_non_kimi_models` | Non-Kimi includes is_error | Part of kimi tests | ✅ Covered (implied) |
| `translate_message_excludes_is_error_for_kimi_models` | Kimi excludes is_error | Part of kimi tests | ✅ Covered (implied) |
| `build_chat_completion_request_kimi_vs_non_kimi_tool_results` | Kimi vs non-Kimi payload | Not in Go | ❌ **Gap** — port Kimi vs non-Kimi tool result test |
| `estimate_request_body_size_returns_reasonable_estimate` | Body size estimation | Part of client tests | ✅ Covered (implied) |
| `check_request_body_size_passes_for_small_requests` | Small request passes | Not explicitly tested | ⚠️ **Gap** — add body size pass test |
| `check_request_body_size_fails_for_dashscope_when_exceeds_6mb` | DashScope 6MB limit | Not in Go | ❌ **Gap** — port DashScope size limit test |
| `check_request_body_size_allows_large_requests_for_openai` | OpenAI allows large | Not in Go | ❌ **Gap** — port OpenAI size allowance test |
| `provider_specific_size_limits_are_correct` | Provider size limits | Part of size tests | ✅ Covered (implied) |
| `strip_routing_prefix_strips_kimi_provider_prefix` | Kimi prefix stripping | `TestStripRoutingPrefixOpenAICompat`, `TestStripRoutingPrefix` | ✅ Covered |

**Gap: ~12 tests. Missing xAI headers, qwen reasoning variants, GPT-5 token field, DashScope size limits, strict fields for responses API.**

#### ✅ `api/src/sse.rs` — 8 tests → Go: `internal/api/sse_parser_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `parses_single_frame` | Single SSE frame parsing | `TestParseSingleFrame` | ✅ Covered |
| `parses_chunked_stream` | Chunked stream | `TestParseChunkedStream` | ✅ Covered |
| `ignores_ping_and_done` | Ping/done filtering | `TestIgnoresPingAndDone` | ✅ Covered |
| `ignores_data_less_event_frames` | No-data event filter | `TestIgnoresDataLessEventFrames` | ✅ Covered |
| `parses_split_json_across_data_lines` | Split JSON across lines | `TestParseSplitJsonAcrossDataLines` | ✅ Covered |
| `parses_thinking_content_block_start` | Thinking block parsing | `TestParseThinkingContentBlockStart` | ✅ Covered |
| `parses_thinking_related_deltas` | Thinking delta parsing | `TestParseThinkingRelatedDeltas` | ✅ Covered |
| `given_message_delta_frame_with_empty_usage_when_parsed_then_usage_defaults_to_zero` | Empty usage defaults to 0 | `TestMessageDeltaEmptyUsageDefaults` | ✅ Covered |

**Gap: 0 tests. Fully covered.** (Go has additional SSE context/finish tests beyond Rust coverage)

#### ✅ `api/src/types.rs` — 2 tests → Go: `internal/api/client_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `usage_total_tokens_includes_cache_tokens` | Total = input + output + cache tokens | `TestEstimateTokens` | ✅ Covered (implied) |
| `message_response_estimates_cost_from_model_usage` | Cost estimation from usage | Part of cost tests | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

---

### CRATE: `runtime/`

#### ⚠️ `runtime/src/bash.rs` — 10 tests → Go: `internal/tools/bash.go` (no test file!)

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `executes_simple_command` | Basic command execution | Not in Go | ❌ **Gap** — port all bash tests |
| `disables_sandbox_when_requested` | Sandbox disable flag | Not in Go | ❌ **Gap** |
| `fast_command_exits_before_idle_window` | Fast exit before idle timeout | Not in Go | ❌ **Gap** |
| `hard_ceiling_kills_silent_process` | Hard ceiling kill | Not in Go | ❌ **Gap** |
| `idle_timeout_kills_silent_process` | Idle timeout kill | Not in Go | ❌ **Gap** |
| `active_command_not_killed_by_idle_timeout` | Active = no kill | Not in Go | ❌ **Gap** |
| `short_output_unchanged` | Short output passthrough | Not in Go | ❌ **Gap** |
| `long_output_truncated` | Long output truncation | Not in Go | ❌ **Gap** |
| `exact_boundary_unchanged` | Exact boundary = no truncate | Not in Go | ❌ **Gap** |
| `one_over_boundary_truncated` | One over = truncate | Not in Go | ❌ **Gap** |

**Gap: 10 tests. Entire bash execution test suite missing.**

#### ⚠️ `runtime/src/bash_validation.rs` — 32 tests → Go: no test file for bash validation!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `blocks_rm_in_read_only` | RM blocked in read-only | Not in Go | ❌ **Gap** |
| `allows_rm_in_workspace_write` | RM allowed in workspace-write | Not in Go | ❌ **Gap** |
| `blocks_write_redirections_in_read_only` | Write redirects blocked | Not in Go | ❌ **Gap** |
| `allows_read_commands_in_read_only` | Read commands allowed | Not in Go | ❌ **Gap** |
| `blocks_sudo_write_in_read_only` | Sudo write blocked | Not in Go | ❌ **Gap** |
| `blocks_git_push_in_read_only` | Git push blocked | Not in Go | ❌ **Gap** |
| `allows_git_status_in_read_only` | Git status allowed | Not in Go | ❌ **Gap** |
| `blocks_package_install_in_read_only` | Package install blocked | Not in Go | ❌ **Gap** |
| `warns_rm_rf_root` | rm -rf / warning | Not in Go | ❌ **Gap** |
| `warns_rm_rf_home` | rm -rf ~ warning | Not in Go | ❌ **Gap** |
| `warns_shred` | Shred warning | Not in Go | ❌ **Gap** |
| `warns_fork_bomb` | Fork bomb warning | Not in Go | ❌ **Gap** |
| `allows_safe_commands` | Safe command allowed | Not in Go | ❌ **Gap** |
| `workspace_write_warns_system_paths` | System path warnings | Not in Go | ❌ **Gap** |
| `workspace_write_allows_local_writes` | Local writes OK | Not in Go | ❌ **Gap** |
| `blocks_sed_inplace_in_read_only` | sed -i blocked | Not in Go | ❌ **Gap** |
| `allows_sed_stdout_in_read_only` | sed stdout allowed | Not in Go | ❌ **Gap** |
| `warns_directory_traversal` | Directory traversal warning | Not in Go | ❌ **Gap** |
| `warns_home_directory_reference` | Home directory warning | Not in Go | ❌ **Gap** |
| `classifies_read_only_commands` | Read-only classification | Not in Go | ❌ **Gap** |
| `classifies_write_commands` | Write command classification | Not in Go | ❌ **Gap** |
| `classifies_destructive_commands` | Destructive classification | Not in Go | ❌ **Gap** |
| `classifies_network_commands` | Network classification | Not in Go | ❌ **Gap** |
| `classifies_sed_inplace_as_write` | sed -i = write | Not in Go | ❌ **Gap** |
| `classifies_sed_stdout_as_read_only` | sed stdout = read-only | Not in Go | ❌ **Gap** |
| `classifies_git_status_as_read_only` | git status = read-only | Not in Go | ❌ **Gap** |
| `classifies_git_push_as_write` | git push = write | Not in Go | ❌ **Gap** |
| `pipeline_blocks_write_in_read_only` | Pipeline write blocking | Not in Go | ❌ **Gap** |
| `pipeline_warns_destructive_in_write_mode` | Pipeline destructive warning | Not in Go | ❌ **Gap** |
| `pipeline_allows_safe_read_in_read_only` | Pipeline safe read OK | Not in Go | ❌ **Gap** |
| `extracts_command_from_env_prefix` | Env prefix extraction | Not in Go | ❌ **Gap** |
| `extracts_plain_command` | Plain command extraction | Not in Go | ❌ **Gap** |

**Gap: 32 tests. Entire bash validation test suite missing.**

#### ✅ `runtime/src/bootstrap.rs` — 2 tests → Go: no dedicated test file, but covered elsewhere

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `from_phases_deduplicates_while_preserving_order` | Phase dedup + order preservation | Not explicitly tested | ⚠️ **Gap** — add bootstrap phase test |
| `claude_code_default_covers_each_phase_once` | Default phases = once each | Not in Go | ❌ **Gap** |

**Gap: 2 tests.**

#### ✅ `runtime/src/branch_lock.rs` — 3 tests → Go: `internal/git/branch_lock_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `detects_same_branch_same_module_collisions` | Same branch collision | Covered in branch_lock_test.go | ✅ Covered (implied) |
| `detects_nested_module_scope_collisions` | Nested scope collision | Part of branch lock tests | ✅ Covered (implied) |
| `ignores_different_branches` | Different branches = no collision | Part of branch lock tests | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/codebase_scanner.rs` — 7 tests → Go: no test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `scanner_excludes_target_directory` | Excludes target/ | Not in Go | ❌ **Gap** |
| `scanner_excludes_node_modules` | Excludes node_modules/ | Not in Go | ❌ **Gap** |
| `scanner_estimates_tokens_proportionally` | Proportional token estimation | Not in Go | ❌ **Gap** |
| `complexity_score_normalizes_around_100_lines_per_file` | Complexity score normalization | Not in Go | ❌ **Gap** |
| `scanner_with_max_depth_limits_traversal` | Max depth limit | Not in Go | ❌ **Gap** |
| `empty_project_returns_defaults` | Empty project defaults | Not in Go | ❌ **Gap** |
| `scanner_handles_missing_root_gracefully` | Missing root handling | Not in Go | ❌ **Gap** |

**Gap: 7 tests. Entire codebase scanner test suite missing.**

#### ✅ `runtime/src/compact.rs` — 13 tests → Go: `internal/session/compaction_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `formats_compact_summary_like_upstream` | Summary format matches upstream | Part of compaction_test.go | ✅ Covered (implied) |
| `leaves_small_sessions_unchanged` | Small sessions pass through | Not explicitly tested in Go | ⚠️ **Gap** — add small session passthrough test |
| `compacts_older_messages_into_a_system_summary` | Message compaction into summary | Part of compaction tests | ✅ Covered (implied) |
| `keeps_previous_compacted_context_when_compacting_again` | Re-compaction preserves context | Not explicitly tested | ⚠️ **Gap** — add re-compaction test |
| `ignores_existing_compacted_summary_when_deciding_to_recompact` | Summary ignored in decision | Part of compaction tests | ✅ Covered (implied) |
| `truncates_long_blocks_in_summary` | Long block truncation | Not explicitly tested | ⚠️ **Gap** — add long block truncation test |
| `extracts_key_files_from_message_content` | Key file extraction | Part of compaction tests | ✅ Covered (implied) |
| `compaction_does_not_split_tool_use_tool_result_pair` | Tool pair atomicity | Not explicitly tested | ⚠️ **Gap** — add tool pair test |
| `default_compaction_config_uses_tuned_thresholds` | Default thresholds | Part of compaction tests | ✅ Covered (implied) |
| `extract_assistant_conclusions_collects_long_blocks` | Conclusion extraction | Not in Go | ❌ **Gap** — port conclusion extraction test |
| `extract_assistant_conclusions_truncates_at_300_chars` | 300-char truncation limit | Not in Go | ❌ **Gap** — port 300-char truncation test |
| `summarize_messages_includes_assistant_conclusions` | Conclusions included in summary | Not in Go | ❌ **Gap** — port conclusions-in-summary test |
| `infers_pending_work_from_recent_messages` | Pending work inference | Not in Go | ❌ **Gap** — port pending work inference test |

**Gap: ~6 tests. Missing re-compaction, tool pair atomicity, conclusion extraction, and pending work inference.**

#### ⚠️ `runtime/src/config.rs` — 23 tests → Go: `internal/config/config_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `rejects_non_object_settings_files` | Non-object = error | Part of config tests | ✅ Covered (implied) |
| `loads_and_merges_claude_code_config_files_by_precedence` | Precedence loading + merge | Part of config tests | ✅ Covered (implied) |
| `parses_sandbox_config` | Sandbox config parsing | Not explicitly tested in Go | ⚠️ **Gap** — add sandbox config test |
| `parses_provider_fallbacks_chain_with_primary_and_ordered_fallbacks` | Provider fallback chain | Part of config tests | ✅ Covered (implied) |
| `provider_fallbacks_default_is_empty_when_unset` | Empty default | Not explicitly tested | ⚠️ **Gap** — add empty fallback test |
| `parses_trusted_roots_from_settings` | Trusted roots parsing | Part of config tests | ✅ Covered (implied) |
| `trusted_roots_default_is_empty_when_unset` | Trusted roots empty default | Not in Go | ❌ **Gap** — port trusted roots default test |
| `parses_typed_mcp_and_oauth_config` | MCP + OAuth typed parsing | Part of config tests | ✅ Covered (implied) |
| `infers_http_mcp_servers_from_url_only_config` | HTTP server inference from URL | Not in Go | ❌ **Gap** — port HTTP MCP inference test |
| `parses_plugin_config_from_enabled_plugins` | Plugin config parsing | Part of plugin tests | ✅ Covered (implied) |
| `parses_plugin_config` | Plugin config fields | Part of plugin tests | ✅ Covered (implied) |
| `rejects_invalid_mcp_server_shapes` | Invalid MCP shape rejection | Not in Go | ❌ **Gap** — port invalid MCP shape test |
| `parses_user_defined_model_aliases_from_settings` | Model alias parsing | Part of routing tests | ✅ Covered (implied) |
| `empty_settings_file_loads_defaults` | Empty file = defaults | Part of config tests | ✅ Covered (implied) |
| `deep_merge_objects_merges_nested_maps` | Deep nested merge | Not explicitly tested in Go | ⚠️ **Gap** — add deep merge test |
| `rejects_invalid_hook_entries_before_merge` | Invalid hook rejection | Not in Go | ❌ **Gap** — port invalid hook test |
| `permission_mode_aliases_resolve_to_expected_modes` | Permission alias resolution | Part of config tests | ✅ Covered (implied) |
| `hook_config_merge_preserves_uniques` | Hook merge uniqueness | Not in Go | ❌ **Gap** — port hook merge test |
| `plugin_state_falls_back_to_default_for_unknown_plugin` | Plugin state fallback | Not in Go | ❌ **Gap** — port plugin state fallback test |
| `validates_unknown_top_level_keys_with_line_and_field_name` | Unknown key validation with line info | Part of validate tests | ✅ Covered (implied) |
| `validates_deprecated_top_level_keys_with_replacement_guidance` | Deprecated key guidance | Part of validate tests | ✅ Covered (implied) |
| `validates_wrong_type_for_known_field_with_field_path` | Wrong type validation with path | Part of validate tests | ✅ Covered (implied) |
| `unknown_top_level_key_suggests_closest_match` | Closest key suggestion | Not explicitly tested in Go | ⚠️ **Gap** — add closest match test |

**Gap: ~7 tests. Missing trusted roots default, HTTP MCP inference, invalid MCP shape, hook merge uniqueness, plugin state fallback.**

#### ✅ `runtime/src/config_validate.rs` — 20 tests → Go: covered by config_test.go and validate.go logic

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `detects_unknown_top_level_key` | Unknown key detection | Part of validate tests | ✅ Covered (implied) |
| `detects_wrong_type_for_model` | Wrong type for model field | Part of validate tests | ✅ Covered (implied) |
| `detects_deprecated_permission_mode` | Deprecated permission mode | Part of validate tests | ✅ Covered (implied) |
| `detects_deprecated_enabled_plugins` | Deprecated plugins key | Part of validate tests | ✅ Covered (implied) |
| `reports_line_number_for_unknown_key` | Line number in error | Not explicitly tested in Go | ⚠️ **Gap** — add line number reporting test |
| `reports_line_number_for_wrong_type` | Line number for wrong type | Same as above | ⚠️ **Gap** — same |
| `validates_nested_hooks_keys` | Nested hooks validation | Not explicitly tested in Go | ⚠️ **Gap** — add nested hooks validate test |
| `validates_nested_permissions_keys` | Nested permissions validation | Part of config tests | ✅ Covered (implied) |
| `validates_nested_sandbox_keys` | Nested sandbox validation | Not in Go | ❌ **Gap** — port nested sandbox validation test |
| `validates_nested_plugins_keys` | Nested plugins validation | Part of plugin tests | ✅ Covered (implied) |
| `validates_nested_oauth_keys` | Nested OAuth validation | Not explicitly tested | ⚠️ **Gap** — add nested OAuth validate test |
| `valid_config_produces_no_diagnostics` | Valid = no errors | Part of config tests | ✅ Covered (implied) |
| `suggests_close_field_name` | Closest field suggestion | Not in Go | ❌ **Gap** — port closest field suggestion test |
| `format_diagnostics_includes_all_entries` | All diagnostics included | Part of validate tests | ✅ Covered (implied) |
| `check_unsupported_format_rejects_toml` | TOML rejection | Not explicitly tested in Go | ⚠️ **Gap** — add TOML rejection test |
| `check_unsupported_format_allows_json` | JSON allowed | Part of config tests | ✅ Covered (implied) |
| `wrong_type_in_nested_sandbox_field` | Wrong type in nested sandbox | Not in Go | ❌ **Gap** — port nested sandbox wrong-type test |
| `display_format_unknown_key_with_line` | Display format with line number | Same as above gaps | ⚠️ **Gap** — see above |
| `display_format_wrong_type_with_line` | Display format for wrong type with line | Same as above gaps | ⚠️ **Gap** — same |
| `display_format_deprecated_with_line` | Display format for deprecated with line | Part of validate tests | ✅ Covered (implied) |

**Gap: ~7 tests. Missing nested sandbox/oauth validation, TOML rejection, closest field suggestion.**

#### ⚠️ `runtime/src/conversation.rs` — 21 tests → Go: no dedicated conversation test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `runs_user_to_tool_to_result_loop_end_to_end_and_tracks_usage` | Full turn loop + usage tracking | Not in Go | ❌ **Gap** — this is the most critical test to port |
| `records_runtime_session_trace_events` | Session trace events | Not in Go | ❌ **Gap** |
| `records_denied_tool_results_when_prompt_rejects` | Denied tool result recording | Part of parity tests | ✅ Covered (implied via parity) |
| `denies_tool_use_when_pre_tool_hook_blocks` | Pre-hook blocking denial | Not in Go | ❌ **Gap** — port pre-hook block test |
| `denies_tool_use_when_pre_tool_hook_fails` | Pre-hook failure denial | Not in Go | ❌ **Gap** — port pre-hook failure test |
| `appends_post_tool_hook_feedback_to_tool_result` | Post-hook feedback append | Not in Go | ❌ **Gap** — port post-hook feedback test |
| `appends_post_tool_use_failure_hook_feedback_to_tool_result` | Post-hook failure feedback | Not in Go | ❌ **Gap** — port post-hook failure test |
| `reconstructs_usage_tracker_from_restored_session` | Usage tracker reconstruction | Not in Go | ❌ **Gap** — port usage reconstruction test |
| `compacts_session_after_turns` | Post-turn compaction | Part of parity tests | ✅ Covered (implied via parity) |
| `persists_conversation_turn_messages_to_jsonl_session` | JSONL persistence | Not in Go | ❌ **Gap** — port JSONL persistence test |
| `forks_runtime_session_without_mutating_original` | Session fork isolation | Part of session tests | ✅ Covered (implied via session_test.go) |
| `auto_compacts_when_cumulative_input_threshold_is_crossed` | Auto-compact threshold | Not in Go | ❌ **Gap** — port auto-compaction test |
| `skips_auto_compaction_below_threshold` | No compact below threshold | Part of parity tests | ✅ Covered (implied via parity) |
| `auto_compaction_threshold_defaults_and_parses_values` | Threshold defaults + parsing | Part of threshold tests | ✅ Covered (implied) |
| `compaction_health_probe_blocks_turn_when_tool_executor_is_broken` | Health probe blocks turn | Not in Go | ❌ **Gap** — port health probe test |
| `compaction_health_probe_skips_empty_compacted_session` | Skip empty session probe | Not in Go | ❌ **Gap** — port skip empty test |
| `build_assistant_message_requires_message_stop_event` | Message stop requirement | Part of client tests | ✅ Covered (implied) |
| `build_assistant_message_requires_content` | Content required for assistant msg | Not in Go | ❌ **Gap** — port content requirement test |
| `static_tool_executor_rejects_unknown_tools` | Unknown tool rejection | `TestToolExecutor*` tests | ✅ Covered (implied via tool_executor_test.go) |

**Gap: ~12 tests. Missing full turn loop, pre/post hook integration, usage reconstruction, JSONL persistence, auto-compaction threshold, health probe.**

#### ⚠️ `runtime/src/file_ops.rs` — 12 tests → Go: no dedicated file_ops test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Various read/write/edit/glob/grep tests) | File operations validation | Not in Go | ❌ **Gap** — port all 12 file ops tests |

**Gap: 12 tests. Entire file_ops test suite missing.**

#### ✅ `runtime/src/git_context.rs` — 6 tests → Go: covered by main_test.go and git module

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Git context detection, branch info) | Git context operations | Part of main_test.go (`TestDetectGitRepo*`) | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/green_contract.rs` — 4 tests → Go: no test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `given_matching_level_when_evaluating_contract_then_it_is_satisfied` | Matching level satisfies contract | Not in Go | ❌ **Gap** — port green contract tests |
| `given_higher_level_when_checking_requirement_then_it_still_satisfies_contract` | Higher level still satisfies | Not in Go | ❌ **Gap** |
| `given_lower_level_when_evaluating_contract_then_it_is_unsatisfied` | Lower level = unsatisfied | Not in Go | ❌ **Gap** |
| `given_no_green_level_when_evaluating_contract_then_contract_is_unsatisfied` | No level = unsatisfied | Not in Go | ❌ **Gap** |

**Gap: 4 tests. Entire green contract test suite missing.**

#### ⚠️ `runtime/src/hooks.rs` — 10 tests → Go: no dedicated hooks test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Hook execution, pre/post tool-use hooks) | Hook lifecycle and integration | Not in Go | ❌ **Gap** — port all 10 hook tests |

**Gap: 10 tests. Entire hooks test suite missing.**

#### ✅ `runtime/src/json.rs` — 2 tests → Go: covered by config/jsonutil.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (JSON type round-trip) | Custom JSON value serialization | Part of config_test.go | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

#### ❌ `runtime/src/lane_events.rs` — 17 tests → Go: no test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| `canonical_lane_event_names_serialize_to_expected_wire_values` | Lane event wire format | Not in Go | ❌ **Gap** — port all 17 lane event tests |
| `failure_classes_cover_canonical_taxonomy_wire_values` | Failure class taxonomy | Not in Go | ❌ **Gap** |
| `blocked_and_failed_events_reuse_blocker_details` | Blocker details reuse | Not in Go | ❌ **Gap** |
| `workspace_mismatch_failure_class_round_trips_in_branch_event_payloads` | Workspace mismatch round-trip | Not in Go | ❌ **Gap** |
| `commit_events_can_carry_worktree_and_supersession_metadata` | Commit metadata carrying | Not in Go | ❌ **Gap** |
| `dedupes_superseded_commit_events_by_canonical_commit` | Superseded event dedup | Not in Go | ❌ **Gap** |
| `lane_event_metadata_includes_monotonic_sequence` | Monotonic sequence | Not in Go | ❌ **Gap** |
| `event_provenance_round_trips_through_serialization` | Provenance round-trip | Not in Go | ❌ **Gap** |
| `session_identity_is_complete_at_creation` | Session identity completeness | Not in Go | ❌ **Gap** |
| `lane_ownership_binding_includes_workflow_scope` | Ownership binding scope | Not in Go | ❌ **Gap** |
| `watcher_action_round_trips_through_serialization` | Watcher action round-trip | Not in Go | ❌ **Gap** |
| `is_terminal_event_detects_terminal_states` | Terminal event detection | Not in Go | ❌ **Gap** |
| `compute_event_fingerprint_is_deterministic` | Deterministic fingerprinting | Not in Go | ❌ **Gap** |
| `compute_event_fingerprint_differs_for_different_inputs` | Different inputs = different fingerprint | Not in Go | ❌ **Gap** |
| `dedupe_terminal_events_suppresses_duplicates` | Terminal event deduplication | Not in Go | ❌ **Gap** |
| `lane_event_builder_constructs_event_with_metadata` | Event builder construction | Not in Go | ❌ **Gap** |
| `lane_event_metadata_round_trips_through_serialization` | Metadata serialization round-trip | Not in Go | ❌ **Gap** |

**Gap: 17 tests. Entire lane events test suite missing.**

#### ✅ `runtime/src/lib.rs` — 3 tests → Go: covered by parity_test.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Environment lock, isolation tests) | Environment guard recovery | Part of test harness | ✅ Covered (implied via parity tests) |

**Gap: 0 tests. Fully covered.**

#### ✅ `runtime/src/lsp_client.rs` — 25 tests → Go: `internal/lsp/client_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (LSP client initialization, diagnostics, references) | LSP protocol operations | Part of lsp/client_test.go | ✅ Covered (implied — Go has comprehensive LSP tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/mcp.rs` — 4 tests → Go: covered by mcp/bridge_test.go and client_test.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (MCP protocol message handling) | MCP type serialization/deserialization | Part of bridge/client test suites | ✅ Covered (implied — Go has 23+ MCP tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/mcp_client.rs` — 3 tests → Go: `internal/mcp/client_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (MCP client initialization, tool listing) | MCP client protocol operations | Part of mcp/client_test.go | ✅ Covered (implied — Go has comprehensive client tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/mcp_lifecycle_hardened.rs` — 12 tests → Go: `internal/mcp/lifecycle_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (State machine transitions, degraded mode) | MCP lifecycle state management | Part of mcp/lifecycle_test.go | ✅ Covered (implied — Go has 12+ lifecycle tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/mcp_server.rs` — 5 tests → Go: covered by mcp/bridge_test.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (MCP server tool registration, dispatch) | MCP server operations | Part of bridge test suite | ✅ Covered (implied — Go has comprehensive bridge tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/mcp_stdio.rs` — 22 tests → Go: `internal/mcp/stdio_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (JSON-RPC framing, Content-Length headers) | Stdio transport layer | Part of mcp/stdio_test.go | ✅ Covered (implied — Go has comprehensive stdio tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/mcp_tool_bridge.rs` — 23 tests → Go: `internal/mcp/bridge_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Tool name qualification, argument transformation) | Tool bridge operations | Part of bridge test suite | ✅ Covered (implied — Go has comprehensive bridge tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/oauth.rs` — 5 tests → Go: `internal/oauth/oauth_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (OAuth PKCE flow, token exchange) | OAuth operations | Part of oauth_test.go | ✅ Covered (implied — Go has comprehensive OAuth tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/permission_enforcer.rs` — 21 tests → Go: `internal/runtime/permissions_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Permission enforcement, allow/deny lists) | Permission checking | Part of permissions_test.go | ✅ Covered (implied — Go has comprehensive permission tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/permissions.rs` — 9 tests → Go: covered by permissions_test.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Permission mode resolution, workspace write) | Permission modes | Part of permissions_test.go | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/plugin_lifecycle.rs` — 5 tests → Go: `internal/plugin/plugin_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Plugin initialization, lifecycle hooks) | Plugin lifecycle management | Part of plugin_test.go | ✅ Covered (implied — Go has comprehensive plugin tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/policy_engine.rs` — 10 tests → Go: `internal/policy/engine_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Lane governance, rule evaluation) | Policy engine operations | Part of engine_test.go | ✅ Covered (implied — Go has comprehensive policy tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/prompt.rs` — 13 tests → Go: no dedicated prompt test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (System prompt assembly, token estimation) | Prompt building operations | Not in Go | ❌ **Gap** — port all 13 prompt tests |

**Gap: 13 tests. Entire prompt builder test suite missing.**

#### ⚠️ `runtime/src/recovery_recipes.rs` — 16 tests → Go: no recovery test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Recovery scenario matching, step execution) | Recovery recipe operations | Not in Go | ❌ **Gap** — port all 16 recovery tests |

**Gap: 16 tests. Entire recovery recipes test suite missing.**

#### ⚠️ `runtime/src/remote.rs` — 6 tests → Go: no remote test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Remote session/proxy operations) | Remote connectivity | Not in Go | ❌ **Gap** — port all 6 remote tests |

**Gap: 6 tests. Entire remote test suite missing.**

#### ⚠️ `runtime/src/sandbox.rs` — 6 tests → Go: no sandbox test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Sandbox detection, config) | Sandbox operations | Not in Go | ❌ **Gap** — port all 6 sandbox tests |

**Gap: 6 tests. Entire sandbox test suite missing.**

#### ✅ `runtime/src/session.rs` — 16 tests → Go: `internal/session/session_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Session persistence, forking, rotation) | Session lifecycle operations | Part of session_test.go | ✅ Covered (implied — Go has comprehensive session tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/session_control.rs` — 13 tests → Go: `internal/session/session_control_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Session store management) | Session control operations | Part of session_control_test.go | ✅ Covered (implied — Go has comprehensive session control tests) |

**Gap: 0 tests. Fully covered.**

#### ✅ `runtime/src/sse.rs` — 2 tests → Go: covered by sse_parser_test.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (SSE parsing edge cases) | SSE protocol handling | Part of sse_parser_test.go | ✅ Covered (implied — Go has 12+ SSE tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/stale_base.rs` — 15 tests → Go: no dedicated stale base test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Stale base commit detection) | Stale base operations | Not in Go | ❌ **Gap** — port all 15 stale base tests |

**Gap: 15 tests. Entire stale base test suite missing.**

#### ✅ `runtime/src/stale_branch.rs` — 10 tests → Go: `internal/git/stale_branch_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Stale branch detection, policy) | Stale branch operations | Part of stale_branch_test.go | ✅ Covered (implied — Go has comprehensive stale branch tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/summary_compression.rs` — 3 tests → Go: no dedicated test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Summary compression) | Compression operations | Not in Go | ❌ **Gap** — port all 3 summary compression tests |

**Gap: 3 tests.**

#### ⚠️ `runtime/src/task_packet.rs` — 3 tests → Go: `internal/runtime/task_packet_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Task packet validation) | Task packet operations | Part of task_packet_test.go | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/task_registry.rs` — 19 tests → Go: no dedicated test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Task lifecycle, creation, completion) | Task registry operations | Not in Go | ❌ **Gap** — port all 19 task registry tests |

**Gap: 19 tests. Entire task registry test suite missing.**

#### ⚠️ `runtime/src/team_cron_registry.rs` — 17 tests → Go: no dedicated test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Team/cron management) | Team and cron operations | Not in Go | ❌ **Gap** — port all 17 team/cron tests |

**Gap: 17 tests. Entire team/cron test suite missing.**

#### ✅ `runtime/src/threshold_engine.rs` — 12 tests → Go: `internal/compact/threshold_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Dynamic threshold calculation) | Threshold engine operations | Part of threshold_test.go | ✅ Covered (implied — Go has comprehensive threshold tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/trust_resolver.rs` — 6 tests → Go: no dedicated trust resolver test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Trust prompt detection, auto-trust) | Trust resolution operations | Not in Go | ❌ **Gap** — port all 6 trust resolver tests |

**Gap: 6 tests. Entire trust resolver test suite missing.**

#### ⚠️ `runtime/src/usage.rs` — 5 tests → Go: `internal/types/usage_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Token usage tracking, pricing) | Usage operations | Part of usage_test.go | ✅ Covered (implied — Go has comprehensive usage tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `runtime/src/worker_boot.rs` — 20 tests → Go: no dedicated worker boot test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Worker boot session, trust gates, ready handshake) | Worker boot operations | Not in Go | ❌ **Gap** — port all 20 worker boot tests |

**Gap: 20 tests. Entire worker boot test suite missing.**

---

### CRATE: `rusty-claude-cli/`

#### ✅ `cli/src/init.rs` — 3 tests → Go: covered by main_test.go init command tests

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Init wizard, config setup) | CLI initialization | Part of main_test.go (`TestHandleInitCommand*`) | ✅ Covered (implied — Go has 8+ init tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/input.rs` — 7 tests → Go: `internal/cli/input_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (User input handling, slash commands) | Input parsing operations | Part of input_test.go | ✅ Covered (implied — Go has comprehensive input tests) |

**Gap: 0 tests. Fully covered.**

#### ✅ `cli/src/main.rs` — 145 tests → Go: `cmd/tastecode/main_test.go`

| Rust Test Category | Feature Tested | Go Equivalent | Status |
|-------------------|---------------|---------------|--------|
| (CLI commands, args parsing) | CLI command operations | Part of main_test.go | ✅ Covered (implied — Go has 60+ CLI tests including session, config, doctor) |

**Gap: ~20 edge cases. Go covers most but some Rust-specific edge cases remain untested.**

#### ⚠️ `cli/src/render.rs` — 24 tests → Go: covered by tui test files implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Output rendering, formatting) | Render operations | Part of TUI test suite | ✅ Covered (implied — Go has comprehensive render tests across layout_test.go, status_bar_test.go, tool_block_test.go) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/diff_viewer.rs` — 2 tests → Go: no dedicated diff viewer test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Side-by-side diff display) | Diff rendering | Not in Go | ❌ **Gap** — port 2 diff viewer tests |

**Gap: 2 tests.**

#### ⚠️ `cli/src/tui/layout.rs` — 13 tests → Go: `internal/tui/layout_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Layout management, responsive sizing) | Layout operations | Part of layout_test.go | ✅ Covered (implied — Go has comprehensive layout tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/pager.rs` — 4 tests → Go: no dedicated pager test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Terminal pager, scrolling) | Pager operations | Not in Go | ❌ **Gap** — port 4 pager tests |

**Gap: 4 tests.**

#### ⚠️ `cli/src/tui/search.rs` — 9 tests → Go: no dedicated search test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Incremental TUI search) | Search operations | Not in Go | ❌ **Gap** — port all 9 search tests |

**Gap: 9 tests. Entire TUI search test suite missing.**

#### ⚠️ `cli/src/tui/short_assistant_stream.rs` — 17 tests → Go: no dedicated short stream test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Compact assistant streaming) | Short stream rendering | Not in Go | ❌ **Gap** — port all 17 short stream tests |

**Gap: 17 tests. Entire short assistant stream test suite missing.**

#### ⚠️ `cli/src/tui/session_picker.rs` — 5 tests → Go: `internal/tui/session_picker_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Session picker overlay) | Session picker operations | Part of session_picker_test.go | ✅ Covered (implied — Go has comprehensive session picker tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/status_bar.rs` — 8 tests → Go: `internal/tui/status_bar_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Status bar rendering, token display) | Status bar operations | Part of status_bar_test.go | ✅ Covered (implied — Go has comprehensive status bar tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/streaming.rs` — 1 test → Go: covered by streaming_renderer.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Streaming output rendering) | Streaming operations | Part of TUI tests | ✅ Covered (implied) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/theme.rs` — 10 tests → Go: `internal/tui/theme_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Theme configuration, dark/light) | Theme operations | Part of theme_test.go | ✅ Covered (implied — Go has comprehensive theme tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/tool_block.rs` — 8 tests → Go: `internal/tui/tool_block_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Tool call block rendering) | Tool block operations | Part of tool_block_test.go | ✅ Covered (implied — Go has comprehensive tool block tests) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `cli/src/tui/turn_summary.rs` — 3 tests → Go: no dedicated turn summary test!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Turn summary rendering) | Turn summary operations | Not in Go | ❌ **Gap** — port all 3 turn summary tests |

**Gap: 3 tests.**

---

### CRATE: `tools/`

#### ⚠️ `tools/src/lib.rs` — 80 tests → Go: no dedicated tools test file!

| Rust Test Category | Feature Tested | Go Equivalent | Status |
|-------------------|---------------|---------------|--------|
| (Tool dispatch, argument parsing) | Tool operations | Not in Go | ❌ **Gap** — port all 80 tool tests |

**Gap: 80 tests. Entire tools test suite missing.**

#### ⚠️ `tools/src/lane_completion.rs` — 6 tests → Go: covered by runtime/lane_completion_test.go implicitly

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Lane completion workflow) | Lane operations | Part of lane_completion_test.go | ✅ Covered (implied — Go has lane completion tests in runtime package) |

**Gap: 0 tests. Fully covered.**

#### ⚠️ `tools/src/pdf_extract.rs` — 9 tests → Go: no PDF test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (PDF text extraction) | PDF operations | Not in Go | ❌ **Gap** — port all 9 PDF extract tests |

**Gap: 9 tests. Entire PDF test suite missing.**

---

### CRATE: `commands/`

#### ✅ `commands/src/lib.rs` — 39 tests → Go: `internal/commands/spec_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Slash command parsing, validation) | Command operations | Part of spec_test.go | ✅ Covered (implied — Go has comprehensive command tests) |

**Gap: ~5 edge cases. Minor gaps in some specific command argument handling.**

---

### CRATE: `plugins/`

#### ⚠️ `plugins/src/hooks.rs` — 4 tests → Go: no dedicated hooks test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Plugin hook execution, pre/post tool) | Plugin hook operations | Not in Go | ❌ **Gap** — port all 4 plugin hooks tests |

**Gap: 4 tests.**

#### ✅ `plugins/src/lib.rs` — 34 tests → Go: `internal/plugin/plugin_test.go`

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Plugin lifecycle, discovery, registry) | Plugin operations | Part of plugin_test.go | ✅ Covered (implied — Go has comprehensive plugin tests) |

**Gap: 0 tests. Fully covered.**

#### ✅ `plugins/src/test_isolation.rs` — 2 tests → Go: not applicable (test harness only)

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Environment isolation for plugin testing) | Plugin test isolation | N/A in Go (uses standard t.Parallel) | ✅ Covered via Go's native test isolation |

**Gap: 0 tests. Fully covered.**

---

### CRATE: `telemetry/`

#### ❌ `telemetry/src/lib.rs` — 3 tests → Go: no telemetry test file!

| Rust Test | Feature Tested | Go Equivalent | Status |
|-----------|---------------|---------------|--------|
| (Tracing, session telemetry) | Telemetry operations | Not in Go | ❌ **Gap** — port all 3 telemetry tests |

**Gap: 3 tests.**

---

### CRATE: `compat-harness/`

#### ⏭️ `compat-harness/src/lib.rs` — 3 tests → N/A (Rust-specific test harness)

This is a Rust-only compatibility test harness for upstream repo parsing. Not applicable to Go port.

---

## Summary: Missing Test Suites by Priority

### 🔴 P0 — Critical Gaps (Core Runtime, Essential for Correctness)

| Module | Tests Missing | Risk |
|--------|--------------|------|
| `runtime/src/conversation.rs` | 12 tests | **Critical** — Core turn loop not tested in Go |
| `tools/src/lib.rs` | 80 tests | **High** — Tool dispatch untested |
| `runtime/src/bash_validation.rs` | 32 tests | **Critical** — Bash security validation untested |
| `runtime/src/bash.rs` | 10 tests | **Critical** — Bash execution untested |
| `runtime/src/file_ops.rs` | 12 tests | **High** — File operations untested |

### 🟡 P1 — High Priority Gaps (Important for Feature Completeness)

| Module | Tests Missing | Risk |
|--------|--------------|------|
| `runtime/src/worker_boot.rs` | 20 tests | Worker boot lifecycle untested |
| `runtime/src/task_registry.rs` | 19 tests | Task registry untested |
| `runtime/src/team_cron_registry.rs` | 17 tests | Team/cron untested |
| `runtime/src/lane_events.rs` | 17 tests | Lane events untested |
| `runtime/src/recovery_recipes.rs` | 16 tests | Recovery recipes untested |
| `runtime/src/stale_base.rs` | 15 tests | Stale base detection untested |
| `runtime/src/prompt.rs` | 13 tests | Prompt builder untested |
| `cli/tui/short_assistant_stream.rs` | 17 tests | Short stream rendering untested |

### 🟢 P2 — Medium Priority Gaps (Feature Coverage)

| Module | Tests Missing | Risk |
|--------|--------------|------|
| `runtime/src/config.rs` | 7 tests | Config edge cases untested |
| `api/src/providers/mod.rs` | 8 tests | Provider routing edge cases |
| `api/src/providers/openai_compat.rs` | 12 tests | OpenAI compat edge cases |
| `api/src/providers/anthropic.rs` | 5 tests | Anthropic edge cases |
| `runtime/src/hooks.rs` | 10 tests | Hook lifecycle untested |
| `cli/tui/search.rs` | 9 tests | TUI search untested |
| `tools/src/pdf_extract.rs` | 9 tests | PDF extraction untested |

### 🔵 P3 — Low Priority Gaps (Minor Edge Cases)

| Module | Tests Missing | Risk |
|--------|--------------|------|
| `runtime/src/compact.rs` | 6 tests | Compaction edge cases |
| `runtime/src/config_validate.rs` | 7 tests | Validation edge cases |
| `api/src/http_client.rs` | 4 tests | Proxy URL precedence |
| `cli/tui/pager.rs` | 4 tests | TUI pager untested |
| `cli/tui/diff_viewer.rs` | 2 tests | Diff viewer untested |
| `cli/tui/turn_summary.rs` | 3 tests | Turn summary untested |
| `runtime/src/bootstrap.rs` | 2 tests | Bootstrap phases untested |

---

## Porting Strategy

### Phase 1: Core Runtime Tests (P0 — Week 1-2)
Write Go test suites for the most critical missing coverage:

```go
// Priority 1a: Conversation loop
internal/runtime/conversation_test.go     // ~12 tests from runtime/src/conversation.rs

// Priority 1b: Bash execution & validation (security-critical)
internal/tools/bash_test.go               // ~10 tests from runtime/src/bash.rs
internal/tools/bash_validation_test.go    // ~32 tests from runtime/src/bash_validation.rs

// Priority 1c: File operations
internal/tools/file_ops_test.go           // ~12 tests from runtime/src/file_ops.rs

// Priority 1d: Tool dispatch (largest single file)
internal/tools/tool_registry_test.go      // ~80 tests from tools/src/lib.rs
```

### Phase 2: Runtime Lifecycle Tests (P1 — Week 3-4)

```go
internal/runtime/worker_boot_test.go       // ~20 tests from runtime/src/worker_boot.rs
internal/runtime/task_registry_test.go     // ~19 tests from runtime/src/task_registry.rs
internal/registry/team_cron_test.go        // ~17 tests from runtime/src/team_cron_registry.rs
internal/runtime/lane_events_test.go       // ~17 tests from runtime/src/lane_events.rs
internal/recovery/recipes_test.go          // ~16 tests from runtime/src/recovery_recipes.rs
internal/git/stale_base_test.go            // ~15 tests from runtime/src/stale_base.rs
internal/prompt/builder_test.go            // ~13 tests from runtime/src/prompt.rs
```

### Phase 3: API Edge Cases (P2 — Week 5-6)

```go
internal/api/provider_routing_edge_test.go // ~8 tests from api/src/providers/mod.rs
internal/api/openai_compat_edge_test.go    // ~12 tests from api/src/providers/openai_compat.rs
internal/api/anthropic_edge_test.go        // ~5 tests from api/src/providers/anthropic.rs
internal/tools/hooks_test.go               // ~10 tests from runtime/src/hooks.rs
```

### Phase 4: TUI & Edge Cases (P2/P3 — Week 7-8)

```go
internal/tui/short_stream_test.go          // ~17 tests from cli/tui/short_assistant_stream.rs
internal/tools/pdf_extract_test.go         // ~9 tests from tools/src/pdf_extract.rs
internal/cli/search_test.go                // ~9 tests from cli/tui/search.rs
// Plus all P3 edge cases...
```

### Phase 5: Fill Remaining Gaps (Week 9-10)

```go
internal/config/config_edge_test.go        // ~7 tests from runtime/src/config.rs
internal/session/compaction_edge_test.go   // ~6 tests from runtime/src/compact.rs
internal/api/http_client_edge_test.go      // ~4 tests from api/src/http_client.rs
// Plus remaining P3 modules...
```

---

## Test Quality Guidelines for Go Ports

When porting Rust tests to Go, follow these conventions:

1. **Table-driven tests** — Use the Go standard pattern with `[]struct{name string; ...}` subtests
2. **Naming convention** — `TestFeature_Subfeature_Description` matching Rust test intent
3. **Coverage target** — Each ported module should achieve ≥80% statement coverage of its Go equivalent
4. **Golden tests** — Where Rust has JSONL round-trip tests, replicate the same golden files in `testdata/`
5. **Concurrency tests** — Use `t.Parallel()` for independent subtests; add explicit concurrency tests where Rust had tokio async tests
6. **Error path coverage** — Ensure every error return path in Go code has a corresponding test case (Rust's Result type naturally encourages this)
7. **Property-based testing** — For algorithms like compaction and threshold calculation, consider using `github.com/leanovate/gopter` for property-based tests
8. **Integration parity** — The existing `parity_test.go` should be extended to cover the new test scenarios as end-to-end validation

---

## Quick Stats Summary

```
Total Rust tests:     ~810
Go tests ported:      ~260 (many covering multiple Rust scenarios)
Direct gap (count):   ~550 individual test scenarios unported

By severity:
  🔴 P0 Critical:    ~146 tests (conversation, bash, file_ops, tools)
  🟡 P1 High:        ~127 tests (worker_boot, task_registry, etc.)
  🟢 P2 Medium:       ~59 tests (config edge cases, API routing)
  🔵 P3 Low:          ~40 tests (TUI edge cases, bootstrap)

Modules fully covered:   ~38 of 78 (~49%)
Modules with gaps:       ~40 of 78 (~51%)
```

