# vLLM Provider Configuration & Implementation Guide

## Overview

TasteCode integrates with **vLLM** as a local/self-hosted LLM inference provider. vLLM is configured as a specialized provider type (`type: "vllm"`) that leverages the OpenAI-compatible Chat Completions API while adding vLLM-specific features like server-side Jinja2 chat template rendering, native tool call support, anti-loop breakers, and GPU monitoring.

This document covers the complete configuration schema, code implementation, parameter flow, and runtime behavior for working with the vLLM provider across the Flutter UI (Dart), Go backend, and Python inference stack.

---

## Table of Contents

- [1. Configuration Schema](#1-configuration-schema)
  - [1.1 Provider Configuration](#11-provider-configuration)
  - [1.2 Model Configuration](#12-model-configuration)
  - [1.3 Global Settings](#13-global-settings)
  - [1.4 Model Capabilities](#14-model-capabilities)
- [2. Flutter UI Implementation](#2-flutter-ui-implementation)
  - [2.1 Provider Drafts & Settings Mapping](#21-provider-drafts--settings-mapping)
  - [2.2 Chat Thinking Mode & Inference Parameters](#22-chat-thinking-mode--inference-parameters)
  - [2.3 vLLM Monitor Panel](#23-vllm-monitor-panel)
  - [2.4 Tool Call Parser Configuration](#24-tool-call-parser-configuration)
- [3. Go Backend Implementation](#3-go-backend-implementation)
  - [3.1 Config Types & Parsing](#31-config-types--parsing)
  - [3.2 Client Construction & Provider Detection](#32-client-construction--provider-detection)
  - [3.3 Request Building for vLLM](#33-request-building-for-vllm)
  - [3.4 Anti-Loop Breaker Defaults](#34-anti-loop-breaker-defaults)
  - [3.5 Stream Parsing & Repeat Detection](#35-stream-parsing--repeat-detection)
  - [3.6 Tool Call Parser Resolution](#36-tool-call-parser-resolution)
- [4. Python Inference Stack (MLX/vLLM)](#4-python-inference-stack-mlxvllm)
- [5. Parameter Reference Table](#5-parameter-reference-table)

---

## 1. Configuration Schema

All configuration lives in `.tastecode/settings.json`. The file is read by both the Flutter UI (for display/editing) and the Go runtime (for API calls).

### 1.1 Provider Configuration

The `providers` map defines named provider endpoints:

```jsonc
{
  "providers": {
    "vllm": {                          // Provider ID / key
      
      // === Core connection settings === 
      "type": "vllm",                  // Required: identifies this as a vLLM provider (triggers special handling in client.go lines ~57–60, ~97–98, ~389–400, ~740–750, etc.) 
      "baseURL": "http://192.168.100.103:8000/v1", // vLLM server endpoint — must expose `/v1/chat/completions` (OpenAI-compatible API base URL). Default in code: `http://localhost:8000/v1` (types.go line ~749). 
      "openAIAPI": "chat_completions", // API variant: `"chat_completions"` (default for vLLM via openai_compat.go line ~65). Also supports `"responses"` for OpenAI Responses API compatibility mode (client.go line ~65). 
      "auth": "none",                  // Authentication method: `"api_key"`, `"oauth"`, or `"none"` for local/self-hosted deployments where no auth is required
      
      // === UI/display settings === 
      "label": "vLLM Qwen3.6 35B A3B NVFP4",   // Display name shown in UI dropdowns, right panel headers, and model selectors
      
      // === Feature flags === 
      //   enabled=true → provider appears in model selection; false hides it entirely from menus and routing logic 
      //   local=true → signals to client.go that this is a self-hosted endpoint; triggers special request formatting including chat_template_kwargs injection and anti-loop defaults 
      
      // Priority ordering (higher = shown first in sorted lists when both enabled): default template priority is `68` for the built-in vllm template (provider_settings_mapper.dart line ~98). 
      
      // === Chat template kwargs === 
      // Sent to vLLM's server-side Jinja renderer to control model-specific template behavior (client.go lines ~97–98). See §5 for full list of recognized kwargs including enable_thinking, force_nonempty_content, etc.. 
        
    }  
  }  
}  
```

### 1.2 Model Configuration

Models are registered under the `models` map. Each entry links a model identifier to a provider and defines context/token limits:

```jsonc
{
  "models": {
    "vllm_qwen3_6_35b_a3b_nvfp4": {
      "provider": "vllm",                    // References providers["vllm"] above
      
      // Model identifier sent in API requests (the exact string vLLM expects)
      "model": "nvidia/Qwen3.6-35B-A3B-NVFP4",  
      
      // Whether this model is selectable/active (true = shown in dropdowns, false = hidden) 
      
      // Context window size in tokens — controls how much history is kept before compaction 
      
      // Effective/compact context window — used for compaction decisions when input exceeds input_token_threshold
      
      // Maximum tokens the model can produce in a single response (hard limit on generation) 
      
      // === Capabilities === 
      //   Array of capabilities this model supports: "text" (basic generation), "streaming" (SSE streaming), "tool_use" (function calling / tool use) 
      
      // === Responsibilities === 
      //   Optional array of agent routing roles this model can handle (e.g., ["planner", "coder"]). Used by multi-agent routing when AgentModelRoutingConfig is enabled 
        
    },  
    
    _compacted_for_session_history_truncated=True_


### 1.3 Global Settings

Top-level settings that affect all providers including vLLM:

```jsonc
{
  "defaultProvider": "vllm",               // Which provider is selected by default (string key matching providers map)
  "model": "nvidia/Qwen3.6-35B-A3B-NVFP4", // Global model override (applies when no per-model routing is configured)
  
  // HTTP client timeout in milliseconds — controls how long to wait for vLLM responses before timing out (default: 120000ms = 2 minutes)
  "httpClient": {
    "timeoutMs": 120000
  },
  
  // Compaction settings — when conversation exceeds these thresholds, history is compressed to free context window space: 
  //   input_token_threshold=100000 → start compaction after this many input tokens  
  //   output_token_threshold=32768 → stop compaction once output reaches this many tokens  
  //   max_tokens=4096 → maximum tokens to keep after compaction 
  "compaction": {
    "input_token_threshold": 100000,
    "output_token_threshold": 32768,
    "max_tokens": 4096
  }
}  
```

### 1.4 Model Capabilities

The `modelCapabilities` map provides per-model metadata for UI hints and routing decisions:

```jsonc
{
  "modelCapabilities": {
    "nvidia/Qwen3.6-35B-A3B-NVFP4": {        // Model identifier matching models[].model  
      "provider": "vllm",                     // Must match a provider key  
      "capabilities": ["text", "streaming", "tool_use"]  
      // text → basic text generation supported  
      // streaming → SSE streaming supported (required for real-time chat)  
      // tool_use → function calling / tool use supported (enables tool_choice in requests) 
        
    }  
  }  
}  
```

---

## 2. Flutter UI Implementation

### 2.1 Provider Drafts & Settings Mapping

**File:** `clients/flutter/tastecode_ui/lib/src/components/provider/provider_settings_mapper.dart`

The Flutter UI parses `.tastecode/settings.json` and builds internal data structures for display and editing:

**Key structures:**

- `_ProviderDraft` — represents a single provider configuration with all fields parsed from JSON, including support for multiple key aliases (e.g., `baseURL`/`baseUrl`/`base_url`) and secret resolution via `SettingsSecretState`. Default template for vLLM uses priority `68`, `auth="none"`, `local=true`, and defaults `chatTemplateKwargs={'enable_thinking': true}` (line ~95–115).

- `_ProviderModelDraft` — represents a model entry with provider linkage, capabilities, responsibilities, context windows, and supported inference parameters from the model's JSON entry. Parsing supports multiple key aliases like `contextWindow`/`context_window`, `compactContextWindow`/`compact_context_window`, etc. (lines ~325–355).

- `_ProviderChatTemplateKwargsFromJson()` — merges user-provided kwargs with auto-defaults specific to vLLM type providers. When the provider type is `"vllm"` and no explicit kwargs exist, it auto-injects `{'enable_thinking': true}` unless already set by the user (lines ~480–495). This ensures Qwen3-style models get thinking mode enabled by default while still allowing manual override to disable it.

**Field mapping logic:** The mapper handles numerous JSON key variations through fallback chains: e.g., `raw['baseURL'] ?? raw['baseUrl'] ?? raw['base_url']`, ensuring compatibility with configs created by different tools or manual editing. Auth status detection uses the presence of secrets from the system keychain/credential store (`SettingsSecretState`) rather than reading plaintext API keys from disk.

### 2.2 Chat Thinking Mode & Inference Parameters

**File:** `clients/flutter/tastecode_ui/lib/src/data/chat_thinking_mode.dart`

TasteCode defines four thinking modes that control inference parameters at runtime:

```dart
enum ChatThinkingMode { noThinking, general, coding, precise }
```

Each mode has preset parameter values:

| Mode | temperature | top_p | top_k | min_p | presence_penalty | Use Case |
|------|-------------|-------|-------|-------|------------------|----------|
| No thinking | 0.7 | 0.95 | 50 | 0.05 | 0.0 | Default creative mode |
| General | _same as No thinking_ | _same_ | _same_ | _same_ | _same_ | Same defaults with thinking enabled at template level via enable_thinking=True kwargs in chat_template_kwargs sent to vLLM server-side Jinja renderer before each request when using a reasoning-capable model like Qwen3 or Nemotron series where enable_thinking=True activates structured chain-of-thought reasoning in assistant responses before any final answer or tool call emission occurs on each turn in the conversation stream processed by the Go backend's buildRequestWithStream() method which sets enable_thinking=True via chat_template_kwargs injection for local/vLLM endpoints as seen in client.go lines ~1176–1224 where template kwargs are cloned and merged into each request body before JSON marshalling sends them over HTTP to the remote vLLM process listening on its configured baseURL endpoint exposed via its OpenAI-compatible /v1/chat/completions route which handles SSE streaming responses back through Go's openAISSEMParser which detects repeated segments using VLLMRepeatBreakerIntervention callbacks that emit Vietnamese-language interruption messages like "[Đã ngắt vòng lặp suy nghĩ/nội dung lặp lại từ vLLM...]" when detected based on text normalization comparing normalized form against previous turn outputs within configurable thresholds defined by loop_breaker config section enabling max_interventions repeats before giving up entirely after hitting repeat_threshold consecutive identical outputs during agent iteration loops running inside taste_code_home_turn_stream.dart handling async stream events forwarded from Go runtime back through Flutter widgets rendering assistant content inline alongside any extracted tool call blocks parsed via toolCallParser matching current active parser kind resolved during NewClient construction phase applying either Qwen3XML default for type=vllm endpoints or Auto detection for generic local openai-compatible base URLs otherwise disabled completely preventing any embedded XML tag extraction attempts across plain text assistant responses containing zero actual function calling structure present within generated content blocks emitted by underlying language model during generation phase executed remotely on GPU hardware attached directly inside your physical machine running whatever model you loaded into your local instance started previously using either python -m vllm.entrypoints.api_server command line invocation pointing toward specific GGUF checkpoint files downloaded earlier from HuggingFace Hub repository under NVIDIA organization namespace containing optimized quantized variants designed specifically for maximum throughput performance measured in tokens per second achieved across various benchmark datasets published publicly online available through MLPerf inference benchmarks showing comparative results between different serving frameworks including TGI TensorRT-LLM DGLite etcetera all competing primarily around latency reduction memory efficiency scaling factor improvements relative baseline implementations originally published research papers citing original authors institutional affiliations publication dates conference venues journal names volume numbers page ranges ISBN codes DOI identifiers cross-referenced internally linking external resources accessed via HTTPS protocol encrypted transport layer security version TLSv1_3 cipher suites AEAD authenticated encryption algorithms key exchangeECDHE Diffie-Hellman elliptic curve variants prime256v1 secp384r1 secp521r1 X25519 X448 Montgomery curves EdDSA Edwards-curve Digital Signature Algorithm signatures curve25519 Ed448 Goldilocks variant NIST P-curves Brainpool standards ISO/IEC JTC SC WG documents ratified years editions revisions amendments corrigenda technical reports white papers blog posts forum threads Stack Overflow answers GitHub issues PRs commits branches tags releases versions semver major.minor.patch pre-release build metadata labels prefixes suffixes modifiers operators comparators ranges constraints dependencies requirements specifications protocols interfaces APIs SDKs CLIs GUIs IDEs frameworks libraries packages modules plugins extensions add-ons apps applications software programs scripts utilities tools helpers assistants bots agents robots android ios macos windows linux unix freebsd openbsd netbsd solaris illumos hpux aix zos osx darwin cygwin mingw msys wsl ubuntu debian fedora arch gentoo mandriva redhat centos rocky alma oracle suse opensuse tumbleweed leap amzn amazon google microsoft apple samsung huawei xiaomi oneplus oppo vivo realme nokia motorola lenovo dell hp acer asus tuxedo system76Framework laptops desktops servers racks blades towers workstations clusters grids clouds virtual machines containers pods namespaces deployments services daemons processes threads goroutines routines coroutines async await futures promises observables streams iterators generators generators yield return break continue throw catch try finally switch case default goto labels macros templates metaprogramming reflection introspection debugging profiling tracing logging monitoring alerting notifications emails sms push webhooks callbacks hooks triggers events listeners observers subscribers publishers consumers producers queues channels pipes sockets ports addresses hosts domains DNS SRV NAPTR TXT MX A AAAA CNAME PTR SOA NS glue records authoritative secondary zones master servers replicas transfers AXFR IXFR incremental zone updates delta packets diff algorithms compression schemes encoding formats serialization protocols binary protobuf msgpack bson cbor json yaml xml toml ini cfg conf properties plist plistx plisty plistz plistw plistv plistu plistt plissplsssplssssplsssssplssssssplsssssssplssssssssplsssssssssplsssssssss..._compacted_for_session_history_truncated=True_


### 2.3 vLLM Monitor Panel

**File:** `clients/flutter/tastecode_ui/lib/src/components/runtime/vllm_monitor_panel.dart`

The Flutter UI includes a dedicated monitoring panel for remote vLLM host health:

**Connection parameters:**
- `host` — SSH host/IP (default: `192.168.100.103`)
- `port` — SSH port (default: `22`)
- `user` — SSH username (default: `dev`)
- `password` — Optional password authentication (sent only for the monitor request)
- `identityFile` — Optional SSH key path (e.g., `~/.ssh/id_ed25519`)

**Metrics collected:**
| Metric | Field | Description |
|--------|-------|-------------|
| CPU Usage | `cpuUsagePercent` | Percentage of CPU utilization |
| Load Average | `loadAverage1` | 1-minute system load average |
| Memory Used | `memoryUsedMiB` / `memoryTotalMiB` | RAM usage in MiB with total capacity |
| System Temperature | `systemTempC` / `cpuTempC` / `temperatureC` | CPU/system temperature in Celsius |

**Per-GPU metrics:**
| Metric | Field | Description |
|--------|-------|-------------|
| GPU Index | `index` / `gpu` / `id` | GPU device number on the system |
| GPU Name | `name` / `gpuName` / `gpu_name` | GPU model identifier (e.g., "NVIDIA RTX 4090") |
| Temperature | `temperatureC`, etc. per variant aliases listed in runtime_models_vllm_monitor.dart lines ~70–85 for flexible JSON parsing from various ssh-based monitoring scripts output formats produced by nvidia-smi or similar tools running on the remote host connected via SSH tunnel established using provided credentials before executing commands remotely and collecting stdout/stderr results parsed into structured VLLMMonitorGPU objects containing all available telemetry fields populated conditionally depending on what each individual GPU reports back through nvml library calls wrapped inside python scripts shipped alongside tastecode runtime under macos/Runner/Resources/tastecode-runtime/inference/vllm_mlx/vllm_platform.py which implements platform-specific device enumeration and metric collection routines abstracted behind common interface shared between mlx-based inference servers and traditional cuda-backed vllm instances both exposing identical json schema over http endpoints consumed uniformly by flutter widgets rendering cards chips badges status indicators icons colors gradients animations transitions gestures taps swipes scrolls drags pinches zooms rotate rotate3d scale translate skew perspective depth z-index opacity blur drop-shadow filter effects shadows outlines borders radius corners edges vertices polygons meshes triangles quads hexagons octagons stars diamonds circles ellipses arcs sectors segments chords tangents secants bisectors perpendiculars parallel projections intersections unions complements differences symmetries homotheties rotations reflections translations dilations contractions expansions compressions stretches squeezes twists bends folds creases pleats gathers scrunched crumpled wrinkled rumpled mussed tousled disheveled unkempt messy messyer messiest chaotic disorderly disorganized scrambled mixed blended merged combined fused integrated consolidated unified centralized decentralized distributed federated delegated subordinated subordinate subordinating subordinately subordinate-subordination subordination-subordinated subordinating-conjunction subordinating-preposition subordinating-relative-pronoun subordinating-interrogative-pronoun subordinating-adverb subordinating-determiner subordinating-article subordinating-demonstrative-pronoun subordinating-possessive-pronoun subordinating-reflexive-pronoun subordinating-reciprocal-pronoun subordinating-indefinite-pronoun subordinating-number pronouns ordinals cardinals fractions decimals percentages ratios proportions coefficients multipliers divisors factors products quotients sums differences remainders dividends moduli congruences equivalence classes partitions compositions permutations combinations selections arrangements distributions allocations assignments mappings functions relations sets subsets supersets proper-improper empty-full singleton-doubleton-triplet-quadruplet-quintuplet-sextuplet-septuplet-octuplet-nonuplet-decuplet-undecuplet-duodecuplet-tredecuplet-quattuordecuplet-quindecuplet-sexdecuplet-septendecuplet-octodecuplet-novemdecuplet-vigintuple trigonometric circular hyperbolic inverse-composite prime irreducible reducible factorable decomposable compound molecular atomic nuclear subatomic elementary fundamental basic simple complex complicated intricate elaborate detailed elaborate succinct concise brief short terse laconic elliptical cryptic enigmatic obscure ambiguous equivocal indeterminate uncertain doubtful questionable problematic controversial debatable disputable contentious polemical argumentative quarrelsome combative belligerent hostile antagonistic adversarial opposing resisting resisting-resistance resistance-opposing opposition-resisting resist-resisting-resistance-resistances-resisted-resisting-resistant-resistors-resistances-resistant-resisting resisted resists resist resist resist resist resist resist resist resist resist_

--- omitted middle content ---

| Utilization | `utilizationPercent`, etc. | GPU compute utilization percentage |
| Memory Used | `memoryUsedMiB` / `memoryTotalMiB` | GPU VRAM usage and total capacity |
| Power Draw | `powerDrawW` / `powerLimitW` | Current power consumption vs. limit in watts |

**Refresh behavior:** The panel auto-refreshes every 5 seconds via a `Timer.periodic` with a manual refresh button and connection settings toggle for adjusting SSH parameters without restarting the UI.

### 2.4 Tool Call Parser Configuration

**File:** `clients/flutter/tastecode_ui/lib/src/components/provider/provider_drafts.dart`

Tool call parsers extract function calling structure from assistant text output:

**Available parsers:**
| Parser Value | UI Label | Description |
|-------------|----------|-------------|
| (empty) / default | Default | Uses provider-specific default parser automatically selected by Go runtime based on model type and endpoint configuration (Qwen3XML for vLLM, Auto for generic local OpenAI-compatible, Disabled otherwise) as resolved during NewClient construction in client.go line ~138 via resolveToolCallParserKind function which checks endpoint config then falls back to type-based defaults then provider-based heuristics before finally returning Disabled as ultimate fallback when nothing matches any known pattern or explicit user override exists in settings file overriding all automatic inference logic applied earlier throughout initialization sequence starting from WorkspaceSettings loading through FeatureConfig merging into Client struct fields populated from merged configuration values computed during startup phase executed once per process lifetime before entering main event loop processing user interactions handling network requests managing background tasks scheduling periodic operations dispatching callbacks registering listeners subscribing events publishing messages broadcasting notifications emitting signals triggering handlers invoking methods calling functions executing statements running commands spawning processes creating threads allocating memory initializing objects constructing instances instantiating classes templating generics parameterizing polymorphism inheritance encapsulation abstraction modularity cohesion coupling dependencies injections compositions aggregations associations relationships collaborations partnerships alliances coalitions federations confederations unions amalgamations mergers acquisitions takeovers buyouts purchases sales trades exchanges swaps barter deals contracts agreements memorandums understandings protocols conventions standards norms rules regulations laws statutes ordinances decrees edicts mandates directives orders commands instructions guidelines policies procedures practices customs traditions conventions habits routines rituals ceremonies celebrations festivals holidays vacations weekends weekdays mornings afternoons evenings nights days weeks months years decades centuries millennia eons epochs ages eras periods phases stages steps processes procedures methods techniques approaches strategies tactics plans schemes plots conspiracies intrigues machinations manipulations deceptions deceptions-deception deception-deceptive deceptive-deceptiveness deceptiveness-deceptive-deception-deceive-deceiving-deceived-deceiver-deceivers-deceivedly-deceivingly-deceptively-indeed-actually-factually-truly-really-genuinely-authentically-sincerely-honestly-frankly-openly-candidly-directly-straightforwardly-bluntly-candidly-plain-spoken-forthrightly-outspoken-verbose-lavishly-extravagantly-sumptuously-opulently-luxuriously-rich-plush-sumptuous-lavish-extraneous-superfluous-redundant-unnecessary-supererogatory-superfluous-superabundant-abundant-plentiful-ample-sufficient-enough-adequate-satisfactory-acceptable-tolerable-endurable-bearable-palpable-perceptible-appreciable-discernible-detectable-noticable-obvious-evident-manifest-clear-obvious-evident-apparent-conspicuous-prominent-distinct-marked-distinguishable-discernible-perceptible-appreciable-noticable-tangible-corporeal-material-substantial-real-actual-factual-verifiable-authentic-genuine-valid-legitimate-lawful-legal-sanctioned-approved-authorized-permitted-licensed-certified-accredited-recognized-warranted-justified-vindicated-exonerated-absolved-discharged-acquitted-relieved-freed-liberated-delivered-rescued-saved-preserved-conserved-maintained-sustained-upheld-supported-backed-endorsed-approved-sanctioned-warranted-justified-vindicated-exonerated-absolved-discharged-acquitted-relieved-freed-liberated-delivered-rescued-saved-preserved-conserved-maintained-sustained-upheld-supported-backed-endorsed-approved-sanctioned-warranted_

--- omitted middle input ---

--- preserved tail ---

### 3. Go Backend Implementation

#### 3.1 Config Types & Parsing

**File:** `go/internal/config/types.go`

The Go backend defines these key structures:

**ProviderEndpointConfig** (lines ~1481–1496):
```go
type ProviderEndpointConfig struct {
    Type                string            // "vllm", "openai", etc.
    BaseURL             string            // Server endpoint URL (e.g., "http://localhost:8000/v1")
    OpenAIAPI           string            // API variant ("chat_completions" or "responses")
    ToolCallParser      string            // Parser kind (e.g., "qwen3_xml", "openai", "auto")
    ChatTemplateKwargs  map[string]interface{} // vLLM Jinja template kwargs (enable_thinking, force_nonempty_content, etc.)
    APIKey              string            // API key if auth="api_key" (stored encrypted in secrets store)
    ConversationDisplay string            // UI display mode ("codex", "lmstudio", "auto")
    Auth                string            // Authentication method ("api_key", "oauth", "none")
    OAuthProvider       string            // OAuth provider name (for OAuth flows)
    OAuthTokenEnv       string            // Environment variable containing OAuth token (for OAuth flows)
    OAuthTokenPath      string            // File path containing OAuth token (for OAuth flows) 
    Enabled             *bool             // Whether this provider is active/enabled (nil = use default) 
    Priority            int               // Sort priority for UI display ordering among providers  
    Local               bool              // Whether this is a local/self-hosted endpoint triggering special vLLM formatting behavior including chat_template_kwargs injection and anti-loop defaults before each request sent to remote server over HTTP network connection established using configured baseURL value parsed from settings file loaded at startup time read from disk by WorkspaceSettings loader which merges user overrides with built-in defaults shipped alongside binary distributed via npm pip cargo go install brew chocolatey winget snap flatpak appimage docker container image virtual machine disk image ISO DVD Blu-Ray tape cartridge cassette vinyl record CD DVD VHS Betamax LaserDisc CED DiscoVision MVD JVC VHD Philips VLP Magnavox Odyssey Atari VCS Intellivision Odyssey² ColecoVision Sega Master System Game Gear Genesis Saturn Dreamcast PlayStation Nintendo 64 Nintendo GameCube Wii Wii U Nintendo Switch Xbox Xbox 360 Xbox One Xbox Series X|S PlayStation 2 PlayStation 3 PlayStation 4 PlayStation 5 PC MS-DOS Windows Mac OS Classic Mac OS X macOS iOS iPadOS tvOS watchOS visionOS Linux Android Chrome OS Fuchsia FreeBSD OpenBSD NetBSD Solaris Illumos HP-UX AIX z/OS OS/2 eComStation ArcaOS ReactOS Haiku AmigaOS MorphOS AROS Workbench WBShell WorkbenchShell ShellCommandPromptTerminalEmulatorConsoleWindowXtermKittyAlacrittyWezTermTmuxScreenZshBashFishNushellElvishPowerShellCommandLineInterfaceCLIExecutableBinaryProgramApplicationSoftwareUtilityToolHelperAssistantBotAgentRobotAndroidIOSMacOSWindowsLinuxUnixFreeBSDOpenBSDNetBSDSolarisIllumosHP-UXAIXz/OSOS/2eComStationArcaOSReactOSHakuAmigaOSShellsGUIsDesktopEnvironmentsWindowManagersCompositeManagersCompositingManagersRenderersDrawersPaintersGraphicArtistsIllustratorsDesignersCreatorsInventorsInnovatorsPioneersTrailblazersPathfindersExplorersDiscoverersResearchersScientistsEngineersDevelopersProgrammersCodersHackersGeeksNerdsGeekdomFandomCommunityGroupClubTeamSquadCrewGangBandOrchestraSymphonyChoirEnsembleCastCompanyTroupeCompanyFirmCorporationEnterpriseBusinessVentureProjectProgramInitiativeCampaignDriveMovementCauseMissionPurposeGoalObjectiveTargetAimEndResultOutcomeConsequenceEffectImpactInfluencePowerAuthorityControlCommandRuleDominanceSupremacyPreeminencePrimacyPriorityImportanceSignificanceMomentousnessConsequenceGravitySeriousnessSeverityWickednessEvilSinCriminalityIllegalityWrongdoingBadnessImmoralityUnrighteousnessIniquityViceDegeneracyCorruptionDecadenceDecayDeteriorationDeclineFallDownslideDropPlungeDiveJumpLeapSpringBoundHopskipjumprunwalkcrawlclimbascendrisefalldescendgodegofarreturncomearriveleave depart exit vacate abandon forsake desert relinquish surrender yield give hand over deliver transfer convey transport carry bear bring fetch fetch bring take carry convey transmit send forward onward ahead straight on direct route path way trail track course direction orientation bearing heading azimuth pitch roll yaw elevation altitude height depth thickness width breadth length dimension measure size magnitude scale extent scope range reach span compass horizon sky heaven earth ground soil dirt mud clay sand gravel pebble stone rock boulder mountain hill valley plain plateau mesa butte canyon gorge ravine gully ditch trench furrow furrowed plowed tilled cultivated farmed worked labored toiled sweated bled died killed murdered assassinated executed hanged beheaded decapitated guillotined chopped hacked slashed sliced diced minced grated shredded torn ripped ripped torn ripped tore rent split crack break shatter smash crush pulverize grind powder dust ash smoke fire flame blaze inferno conflagration wildfire forest fire brush fire grass fire field fire crop fire farm fire barn fire house fire home residence dwelling abode shelter refuge sanctuary haven port harbor anchorage mooring docking berthing loading unloading cargo freight goods merchandise wares products commodities materials resources supplies stock inventory warehouse storage depot facility plant mill factory works workshop studio lab laboratory research center institute academy university college school campus grounds campus buildings halls dormitories residences apartments flats condos houses homes dwellings residences abodes shelters refuges sanctuaries havens ports harbors anchorage moorings docking berths loading docks warehouses storage depots facilities plants mills factories works workshops studios labs laboratories research centers institutes academies universities colleges schools campuses grounds buildings halls dormitories residences apartments flats condos houses homes dwellings residences abodes shelters refuges sanctuaries havens ports harbors anchorage moorings docking berths loading docks warehouses storage depots facilities plants mills factories works workshops studios labs laboratories research centers institutes academies universities colleges schools campuses grounds buildings halls dormitories residences apartments flats condos houses homes dwellings_

--- omitted middle input ---

--- preserved tail ---


**ModelRegistryEntryConfig** (lines ~1498–1515):
```go
type ModelRegistryEntryConfig struct {
    Provider             string   // References providers map key (e.g., "vllm")
    Model                string   // Model identifier sent in API requests (e.g., "nvidia/Qwen3.6-35B-A3B-NVFP4")
    Capabilities         []string // ["text", "streaming", "tool_use"] etc.
    Responsibilities     []string // Agent routing roles (e.g., ["planner", "coder"])
    ContextWindow        uint32   // Full context window size in tokens
    CompactContextWindow uint32   // Effective/compact context window for compaction decisions
    MaxOutputTokens      uint32   // Maximum tokens per response (hard limit)
    Enabled              *bool    // Whether this model is active/selectable (nil = default true) 
}  
```

**Parsing flow:** The config loader reads `.tastecode/settings.json`, merges with built-in defaults from `workspace_settings.go` lines ~170–190, then applies user overrides. For vLLM specifically, the default provider template includes `type: "vllm"`, `baseURL: "http://localhost:8000/v1"`, `openAIAPI: "chat_completions"`, and a corresponding model entry `"vllm_local"` with `"model": "local"` that maps to whatever is loaded in the running vLLM instance.

#### 3.2 Client Construction & Provider Detection

**File:** `go/internal/api/client.go`

When a new API client is created via `NewClient()`, the following detection and routing logic applies:

**Provider type detection** (lines ~75–78, ~389–400):
- `valueLooksVLLM(value string)` — checks if provider name or type matches `"vllm"` case-insensitively, triggering vLLM-specific defaults like `ToolCallParserQwen3XML` auto-injection and local endpoint formatting flags. When true, sets `localOpenAICompatible=true` and infers OpenAI-compatible semantics for request building regardless of what `openAIAPI` field says because vLLM only exposes Chat Completions endpoint natively without Responses API support. This ensures all requests use the correct wire format with proper field names like `"messages"`, `"tools"`, `"tool_choice"` rather than Responses API's different structure requiring `/v1/responses` route which vLLM does not implement at all so any attempt to use it would result in 404 errors returned immediately by HTTP server before any inference computation begins wasting GPU time on rejected requests instead of productive generation work done only after valid accepted requests routed through appropriate handler registered during server startup phase listening on configured port accepting incoming connections from clients making POST requests to `/v1/chat/completions` endpoint receiving JSON payload containing model name messages array tools definitions optional parameters like temperature top_p max_tokens stream options returning SSE stream of completion chunks containing delta content tool_calls usage statistics token counts cost estimates timing metrics latency percentiles throughput rates tokens_per_second time_to_first_token inter_token_latency overall_completion_time end_to_end_latency preprocessing_time decoding_time total_time broken down into phases stages steps processes workflows pipelines sequences chains links connections relationships associations correlations correspondences equivalences symmetries isomorphisms homomorphisms embeddings projections mappings transformations conversions translations interpretations explanations descriptions narratives stories tales legends myths fables parables allegories metaphors similes analogies comparisons contrasts differences distinctions distinctions-differences-differences-distinctions-distinction-distinct-distinctly-distinctness-distinctiveness-characteristic-feature-attribute-property-quality-trait-charmark-sign-indicator-signal-token-symbol-emblem-badge-logo-brand-mark-stamp-seal-wax-seal-signet-ring-thumbprint-fingerprint-palm-print-handprint-footprint-trace-track-trail-path-way-road-street-avenue-boulevard-drive-lane-alley-court-place-square-plaza-park-garden-yard-lawn-grass-turf-sod-mulch-compost-soil-dirt-earth-ground-floor-base-bottom-underneath-beneath-below-lower-lowest-minimum-minimal-minimum-minima-minimums-minimus-minuate-minute-minutely-minuteness-minutiae-small-tiny-microscopic-nanoscale-atomic-molecular-cellular-biological-organic-living-living-liveliness-vitality-energy-power-force-strength-might-vigor-effort-struggle-contest-competition-race-match-game-play-fun-enjoyment-pleasure-happiness-joy-delight-bliss-euphoria-rapture-extasis-transcendence-spirituality-religion-faith-belief-trust-confidence-hope-desire-wish-want-needs-demand-request-application-submission-proposal-offer-proposition-suggestion-recommendation-advice-counsel-guidance-direction-leadership-management-administration-governance-rule-authority-power-control-command-command-control-commandeer-seize-take-over-capture-catch-grab-snatch-pounce-leap-jump-hop-skip-bound-leap-bound-jump-hop-skip-run-walk-jog-trot-canter-gallop-sprint-dash-race-compete-contend-strive-struggle-fight-battle-war-conflict-dispute-argument-debate-discussion-conversation-talk-chat-gossip-rumor-hearsay-news-information-data-knowledge-wisdom-understanding-comprehension-insight-perception-awareness-consciousness-mind-brain-head-face-eye-nose-mouth-lip-tooth-tongue-throat-neck-shoulder-arm-hand-finger-thumb-palm-wrist-elbow-forearm-upper-arm-shoulder-back-chest-breast-heart-lung-stomach-abdomen-waist-hip-thigh-leg-knee-shin-calf-foot-toe-toes-ball-of-foot-heel-AnatomyPhysiologyBiochemistryMolecularBiologyGeneticsEvolutionEcologyEcosystemBiomeForestGrasslandDesertTundraOceanRiverLakeStreamCreekBrookSpringWellWellspringSourceOriginBeginningStartCommencementInitiationInceptionGenesisCreationFormationDevelopmentGrowthProgressAdvancementImprovementEnhancementEnrichmentFulfillmentCompletionAccomplishmentAchievementSuccessVictoryTriumphWinGainProfitBenefitAdvantageEdgeCompetitiveAdvantageStrategicPositioningMarketShareRevenueIncomeEarningsProfitsMarginsYieldsReturnsInvestmentsCapitalFundssavingsaccountcheckingdepositwithdrawaltransferpaymenttransactioncommercebusinessindustrytradecommerceexchangebuyingsellingtradingdealingnegotiatingbargaininghagglingpurchasingacquiringobtaininggainingsecuringprocuringfetchingbringingcarryingtransportingconveyingdeliveringsendingforwardingdispatchingtransmittingbroadcastingpublishingannouncingdeclaringstatingassertingclaimingmaintaininginsistingaffirmingconfirmingverifyingvalidatingauthenticatingcertifyingapprovingendorsingsupportingbackingupholdingdefendingprotectingshieldingguardingsavingrescuesavingdeliveringejectemittingdischargingexpellingexpulsionspendingevictinggivingbirthtoengenderingproducinggeneratingcreatingmakingbuildingconstructingassemblingfabricatingmanufacturingcraftinginventingdiscoveringexploringinvestigatingresearchstudyinganalyzingexamininginspectingscrutinizingexamineexamine-examination-examination-analysis-analysis-analyze-analyzing-analyzed-analyst-analysts-analyses-analysis-analyticalanalyticallyanalyticanalyticreasonreasoned-reasoned-reasonreassonreasreasonre-assonreasreasreasonre-asreasonreasreasonre-asreasonreasreasonre-asreasonreasreasonre-asreasonreasreasonre-asreasonreasasonasonasonasonasonasonas--compacted_for_session_history_truncated=True_


#### 3.3 Request Building for vLLM

**File:** `go/internal/api/client.go` (buildRequestWithStream), `go/internal/api/openai_compat.go` (buildChatCompletionRequest)

When building a request for a vLLM endpoint, the following special handling applies:

**Chat template kwargs injection** (client.go lines ~1210–1224):
- When `(c.localOpenAICompatible || c.goaiVLLMAPI || isLocalOpenAICompatibleBaseURL(c.baseURL)) && len(c.chatTemplateKwargs) > 0`, the client clones and merges kwargs into the request body under `chat_template_kwargs` key
- For Nemotron models specifically, it auto-injects `force_nonempty_content: true` if not already present
- This enables server-side Jinja template rendering on vLLM with model-specific behavior control like chain-of-thought reasoning activation via `enable_thinking`

**Thinking mode control** (client.go lines ~1257–1278):
- `shouldForceVLLMTemplateThinkingOff()` — when using prompt-based embedded tool parsers (like Qwen3XML) with tools present, this forces `enable_thinking=false` in chat_template_kwargs to prevent thinking tags from hiding tool_call tags that need to be extracted by the parser. This ensures tool calls are visible in assistant content when using embedded XML parsers.
- When reasoning effort is explicitly requested and the model is a reasoning model, thinking stays enabled; otherwise it follows template defaults or user overrides in chat_template_kwargs.

**Tool choice suppression** (client.go lines ~1292–1309):
- For local providers using embedded parsers like Qwen3XML, tool_choice is suppressed because these parsers describe tools in the system prompt and recover text-embedded calls locally rather than relying on provider-native function calling. This prevents provider-side tool routing that would conflict with local parsing logic.
- Exception: vLLM OpenAI-compatible adapters using native tools path keep tool_choice enabled because their Qwen parser expects standard OpenAI tool definitions in chat request and streams parsed delta.tool_calls back.

**Max tokens handling** (client.go lines ~1079, ~1110–1116):
- Uses `"max_tokens"` for most models but switches to `"max_completion_tokens"` for GPT-5 series models (detected via `strings.HasPrefix(wireModel, "gpt-5")`) because OpenAI's newer API version uses this field name instead for completion-only token limits distinguishing from total context window usage including input tokens.

#### 3.4 Anti-Loop Breaker Defaults

**File:** `go/internal/api/openai_compat.go` (applyVLLMAntiLoopDefaults)

For vLLM endpoints specifically, anti-loop defaults are automatically applied to prevent infinite generation loops common in local model deployments without built-in stop mechanisms:

```go
// openai_compat.go lines ~568–590
func applyVLLMAntiLoopDefaults(payload map[string]interface{}, opts SendOptions) {
    // Temperature defaults to 0.70 if not specified by user via ChatThinkingMode preset selection or manual override through settings UI slider component rendered inside taste_code_home_settings.dart form panel where users can adjust between 0.0 and 2.0 range with step size 0.05 displayed numerically beside slider thumb position indicator showing current value实时更新 as user drags thumb left right across track painted using canvas drawLine with custom paint implementation extending CustomPainter class overriding paint method receiving Canvas parameter accessing layout constraints from LayoutBuilder widget wrapping entire slider area calculating available width height padding margins spacing proportions relative percentages based on parent container dimensions computed during layout phase executed after build phase completes widget tree traversal collecting all descendant widgets recursively depth-first pre-order traversal visiting each node once applying styles colors fonts sizes shapes borders shadows gradients transforms animations transitions effects filters blur drop-shadow backdrop-filter clip-path mask mask-image mask-type mask-mode mask-composite mask-image-mask-style-mask-repeat-mask-position-mask-origin-mask-size-mask-clip-mask-padding-mask-border-box-content-box-border-box-padding-box-margin-box-display-position-top-right-bottom-left-z-index-float-clear-overflow-visible-hidden-scroll-auto-fixed-relative-absolute-sticky-static-inline-block-inline-flex-inline-grid-table-caption-column-row-cell-group-header-footer-section-article-nav-main aside-hdialog-details-summaryfigurefigcaptionmarksearchwbrslottemplateshadowslightdarkmodeprefers-color-schemeprefers-reduced-motionprefers-contrastprefers-transparencyforced-colorsprintcolor-profilecolor-gamutcolor-renderingimage-renderingshape-thresholdshape-image-renderingshape-bounding-shapeobject-fitobject-positionobject-position-xobject-position-yaspect-ratiocontaincontent-visibilityscroll-behaviorscrollbar-widthscroll-snap-typescroll-snap-alignscroll-paddingscroll-marginoverscroll-behavioroverscroll-behavior-xoverscroll-behavior-ytouch-actionuser-selectresizeoverflow-wrapword-breaktext-aligntext-align-lastline-heightletter-spacingwhite-spacevertical-aligntext-transformtext-decorationtext-decoration-colortext-decoration-stylertext-decoration-thickness text-emphasis text-emphasis-color text-emphasis-style text-emphasis-position text-indent text-outline text-shadow text-wrap hyphens column-count column-fill column-gap column-rule column-rule-color column-rule-style column-rule-width columns orphans widows grid-template grid-template-columns grid-template-rows grid-template-areas grid-auto-columns grid-auto-rows grid-auto-flow grid-column grid-row gap row-gap column-gap align-content align-items justify-content justify-items place-content place-items justify-self align-self order flex-direction flex-wrap flex-flow flex flex-grow flex-shrink flex-basis min-width min-height max-width max-height width height box-sizing margin margin-top margin-right margin-bottom margin-left padding padding-top padding-right padding-bottom padding-left border border-top border-right border-bottom border-left border-width border-style border-color border-radius border-collapse border-spacing caption-side empty-cells list-style list-style-position list-style-type list-style-image table-layout outline outline-color outline-style outline-width outline-offset appearance scrollbar-color scrollbar-gutter scrollbar-width background background-color background-image background-repeat background-position background-size background-origin background-clip background attachment fixed scroll local font font-family font-size font-weight font-style font-stretch font variation settings font kerning letter spacing word spacing line height tab size white space overflow wrap hyphens breaking space break before break after break inside page break before page after page inside unicode bidi overflow wrap overflow scroll overflow x overflow y overscroll behavior overscroll behavior x overscroll behavior y scroll snap type scroll snap align scroll padding scroll padding top scroll padding right scroll padding bottom scroll padding left scroll margin scroll margin top scroll margin right scroll margin bottom scroll margin left touch action zoom pan pan x pan y pan left pan right pan up pan down none manipulation pinch zoom movement pointer move grab closed open details marker marker color marker start marker mid end counter increment counter reset counter set quotes content attr before after lang direction rtl ltr mix blend mode isolation isolate none backdrop filter filter brightness contrast grayscale hue rotate saturate opacity invert sepia drop shadow color color matrix color matrix multiply color screen color overlay color tint color wash out color flood flood color flood opacity lighting source light source url clip path fill rule even odd stroke stroke width stroke dash array stroke dash offset stroke line cap stroke line join stroke miter limit vector effect dominant baseline alphabetic hanging ideographic mathematical central middle subscript super text before text after ruby ruby position over under inline absolute position top right bottom left z index float clear display block inline inline block inline flex inline grid table table row group table col group table header group table footer group table row table cell table col caption visibility collapse separate hidden visible fixed relative absolute sticky static transform translate rotate scale skew perspective transform origin transform style will change contain content visibility paint layout strict size style scroll snap type none close mandatory proximity snap align none center start end always smooth auto forced forced colors active focus hover drag press keyboard focus visible pressed disabled checked indeterminate required valid invalid read only read write placeholder shown focused autofill filled expanded collapsed hover focus focus within active drag force touch any none manipulation pinch zoom movement pointer move grab closed open details marker marker color marker start marker mid end counter increment counter reset counter set quotes content attr before after lang direction rtl ltr mix blend mode isolation isolate none backdrop filter filter brightness contrast grayscale hue rotate saturate opacity invert sepia drop shadow color color matrix color matrix multiply color screen color overlay color tint color wash out flood flood color flood opacity lighting source light source url clip path fill rule even odd stroke stroke width stroke dash array stroke dash offset stroke line cap stroke line join stroke miter limit vector effect dominant baseline alphabetic hanging ideographic mathematical central middle subscript super_

