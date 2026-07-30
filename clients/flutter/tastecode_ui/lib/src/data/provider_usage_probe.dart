// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'runtime_models.dart';

/// Polls the runtime for aggregated LLM token usage per provider and exposes
/// the latest snapshot plus locally persisted lifetime totals to listeners (the
/// provider settings panel).
///
/// Mirrors [DiagnosticsProbe]: a plain [ChangeNotifier] that callers drive via
/// [startPolling]/[stopPolling]. While the provider panel is open the probe
/// refreshes every [defaultPollInterval]; when the panel closes the owner
/// calls [stopPolling] in `dispose`. Refresh failures are swallowed (the
/// previous snapshot is retained) so a transient backend hiccup never blanks
/// the dashboard.
class ProviderUsageProbe extends ChangeNotifier {
  ProviderUsageProbe({Duration pollInterval = defaultPollInterval})
      : _pollInterval = pollInterval {
    unawaited(_loadLifetimeUsage());
  }

  /// Default refresh cadence for the provider usage dashboard.
  static const Duration defaultPollInterval = Duration(seconds: 5);
  static const String _historyStorageKey = 'tastecode.providerUsageHistory.v1';

  final Duration _pollInterval;
  Timer? _timer;
  bool _loading = false;
  bool _historyLoaded = false;
  Future<void>? _saveLifetimeUsageFuture;
  DateTime? _updatedAt;

  /// Latest usage keyed by normalized provider id (lowercased, trimmed). Lookups
  /// should also try the provider `type` as a fallback key.
  final Map<String, RuntimeProviderUsage> _byProviderId = {};

  /// Last runtime snapshot seen for each provider. Used to add only positive
  /// deltas to [_lifetimeByProviderId], avoiding double-counting polling repeats
  /// while still handling provider counters that reset after runtime restarts.
  final Map<String, RuntimeProviderUsage> _lastSnapshotByProviderId = {};

  /// Locally persisted all-time usage keyed by normalized provider id. This is
  /// app-local history for monitoring user usage across runtime restarts and
  /// provider panel sessions.
  final Map<String, RuntimeProviderUsage> _lifetimeByProviderId = {};

  /// Lifetime entries created only to make provider cards resolve alternate ids
  /// (for example vLLM usage reported under `local-vllm` but displayed on the
  /// built-in local/vMLX-compatible cards). These are lookup aliases, not
  /// canonical provider histories, and are intentionally omitted from persisted
  /// storage.
  final Set<String> _lifetimeAliasKeys = {};

  /// Whether a refresh is currently in flight. Polled rebuilds can use this to
  /// show a subtle loading affordance without flickering the existing values.
  bool get loading => _loading;

  /// Timestamp of the most recent successful refresh, or null if never refreshed.
  DateTime? get updatedAt => _updatedAt;

  /// Returns the usage snapshot for [providerId] (or its [type] fallback), or
  /// null when no usage has been reported for this provider yet.
  RuntimeProviderUsage? usageFor(String providerId, {String type = ''}) {
    for (final key in _usageLookupKeys(providerId, type: type)) {
      final usage = _byProviderId[key];
      if (usage != null) return usage;
    }
    return null;
  }

  /// Returns locally stored all-time usage for [providerId] (or its [type]
  /// fallback), or null when no cumulative history has been recorded yet.
  RuntimeProviderUsage? lifetimeUsageFor(String providerId,
      {String type = ''}) {
    for (final key in _usageLookupKeys(providerId, type: type)) {
      final usage = _lifetimeByProviderId[key];
      if (usage != null) return usage;
    }
    return null;
  }

  /// Whether any provider has reported usage. Used to flip the dashboard title
  /// from "ready" to live numbers at the aggregate level.
  bool get hasAnyReportedUsage =>
      _byProviderId.values.any((usage) => usage.hasReportedUsage) ||
      _lifetimeByProviderId.values.any((usage) => usage.hasReportedUsage);

  /// Read-only latest runtime usage snapshots keyed by provider id.
  Map<String, RuntimeProviderUsage> get latestUsageByProviderId =>
      Map.unmodifiable(_byProviderId);

  /// Read-only locally persisted all-time token history keyed by provider id.
  Map<String, RuntimeProviderUsage> get lifetimeUsageByProviderId =>
      Map.unmodifiable(_lifetimeByProviderId);

  /// Aggregate of the latest runtime counters currently reported by providers.
  RuntimeProviderUsage get latestTotalUsage =>
      _sumUsage(_distinctUsage(_byProviderId.values));

  /// Aggregate of the locally persisted token history across providers.
  RuntimeProviderUsage get lifetimeTotalUsage => _sumUsage(
        _lifetimeByProviderId.entries
            .where((entry) => !_lifetimeAliasKeys.contains(entry.key))
            .map((entry) => entry.value),
      );

  /// Starts polling [api] every [pollInterval]. Also fires one refresh
  /// immediately so the dashboard populates without waiting for the first tick.
  /// Safe to call repeatedly — calling again while already polling is a no-op.
  void startPolling(RuntimeApiClient api) {
    if (_timer != null) return;
    unawaited(refresh(api));
    _timer = Timer.periodic(_pollInterval, (_) {
      unawaited(refresh(api));
    });
  }

  /// Stops the periodic poll. The last snapshot is retained so a brief close
  /// and reopen doesn't blank the dashboard.
  void stopPolling() {
    _timer?.cancel();
    _timer = null;
  }

  /// Fetches the latest providers and rebuilds the usage snapshot. Overlapping
  /// calls are skipped (guarded by [_loading]) so a slow response can't pile up
  /// concurrent requests. Errors are swallowed and the previous snapshot kept.
  Future<void> refresh(RuntimeApiClient api) async {
    if (_loading) return;
    _loading = true;
    try {
      await _loadLifetimeUsage();
      final providers = await api.fetchProviders();
      final next = <String, RuntimeProviderUsage>{};
      var lifetimeChanged = false;
      for (final provider in providers) {
        if (!provider.usage.hasReportedUsage) continue;
        final keys = _usageKeysFor(provider);
        if (keys.isEmpty) continue;
        for (final key in keys) {
          next[key] = provider.usage;
        }
        final canonicalKey = keys.first;
        lifetimeChanged = _mergeLifetimeUsage(canonicalKey, provider.usage) ||
            lifetimeChanged;
        for (final aliasKey in keys.skip(1)) {
          _lifetimeByProviderId[aliasKey] =
              _lifetimeByProviderId[canonicalKey] ?? provider.usage;
          _lastSnapshotByProviderId[aliasKey] = provider.usage;
          _lifetimeAliasKeys.add(aliasKey);
        }
      }
      _byProviderId
        ..clear()
        ..addAll(next);
      _updatedAt = DateTime.now();
      if (lifetimeChanged) {
        unawaited(_saveLifetimeUsage());
      }
      notifyListeners();
    } catch (_) {
      // Swallow: keep the previous snapshot. The dashboard will retry on the
      // next poll tick.
    } finally {
      _loading = false;
    }
  }

  /// Testing hook for exercising the local cumulative history logic without
  /// standing up a runtime API client.
  @visibleForTesting
  Future<void> recordSnapshotForTesting(
    String providerId,
    RuntimeProviderUsage usage,
  ) async {
    await _loadLifetimeUsage();
    final key = _normalizeKey(providerId);
    if (key.isEmpty || !usage.hasReportedUsage) return;
    if (_mergeLifetimeUsage(key, usage)) {
      await _saveLifetimeUsage();
    }
    notifyListeners();
  }

  /// Testing hook for exercising the provider-choice alias indexing used by
  /// [refresh] without standing up a complete runtime API client.
  @visibleForTesting
  Future<void> recordProviderChoiceSnapshotForTesting(
    RuntimeProviderChoice provider,
  ) async {
    await _loadLifetimeUsage();
    if (!provider.usage.hasReportedUsage) return;
    final keys = _usageKeysFor(provider).toList();
    if (keys.isEmpty) return;
    for (final key in keys) {
      _byProviderId[key] = provider.usage;
    }
    final canonicalKey = keys.first;
    if (_mergeLifetimeUsage(canonicalKey, provider.usage)) {
      for (final aliasKey in keys.skip(1)) {
        _lifetimeByProviderId[aliasKey] =
            _lifetimeByProviderId[canonicalKey] ?? provider.usage;
        _lastSnapshotByProviderId[aliasKey] = provider.usage;
        _lifetimeAliasKeys.add(aliasKey);
      }
      await _saveLifetimeUsage();
    }
    notifyListeners();
  }

  bool _mergeLifetimeUsage(String key, RuntimeProviderUsage snapshot) {
    final previous =
        _lastSnapshotByProviderId[key] ?? RuntimeProviderUsage.empty;
    final existing = _lifetimeByProviderId[key] ?? RuntimeProviderUsage.empty;
    final deltaInput =
        _positiveDelta(snapshot.inputTokens, previous.inputTokens);
    final deltaOutput =
        _positiveDelta(snapshot.outputTokens, previous.outputTokens);
    final deltaTotal = _positiveDelta(
      snapshot.displayTotalTokens,
      previous.displayTotalTokens,
    );
    final deltaRequests = _positiveDelta(snapshot.requests, previous.requests);
    final deltaCost = _positiveDelta(snapshot.costMicros, previous.costMicros);
    final changed = deltaInput > 0 ||
        deltaOutput > 0 ||
        deltaTotal > 0 ||
        deltaRequests > 0 ||
        deltaCost > 0;
    if (changed) {
      _lifetimeByProviderId[key] = RuntimeProviderUsage(
        inputTokens: existing.inputTokens + deltaInput,
        outputTokens: existing.outputTokens + deltaOutput,
        totalTokens: existing.displayTotalTokens + deltaTotal,
        requests: existing.requests + deltaRequests,
        costMicros: existing.costMicros + deltaCost,
        models: mathMax(existing.models, snapshot.models),
        updatedAt: snapshot.updatedAt,
      );
    }
    _lastSnapshotByProviderId[key] = snapshot;
    return changed;
  }

  RuntimeProviderUsage _sumUsage(Iterable<RuntimeProviderUsage> values) {
    var input = 0;
    var output = 0;
    var total = 0;
    var requests = 0;
    var cost = 0;
    var models = 0;
    var updatedAt = '';
    for (final usage in values) {
      input += usage.inputTokens;
      output += usage.outputTokens;
      total += usage.displayTotalTokens;
      requests += usage.requests;
      cost += usage.costMicros;
      models += usage.models;
      if (usage.updatedAt.trim().isNotEmpty) {
        updatedAt = usage.updatedAt;
      }
    }
    return RuntimeProviderUsage(
      inputTokens: input,
      outputTokens: output,
      totalTokens: total,
      requests: requests,
      costMicros: cost,
      models: models,
      updatedAt: updatedAt,
    );
  }

  Iterable<RuntimeProviderUsage> _distinctUsage(
    Iterable<RuntimeProviderUsage> values,
  ) sync* {
    final seen = <RuntimeProviderUsage>{};
    for (final usage in values) {
      if (seen.add(usage)) {
        yield usage;
      }
    }
  }

  int _positiveDelta(int current, int previous) {
    if (current <= 0) return 0;
    if (previous <= 0) return current;
    if (current < previous) return current;
    return current > previous ? current - previous : 0;
  }

  Future<void> _loadLifetimeUsage() async {
    if (_historyLoaded) return;
    try {
      final preferences = await SharedPreferences.getInstance()
          .timeout(const Duration(seconds: 2));
      final raw = preferences.getString(_historyStorageKey);
      if (raw != null && raw.trim().isNotEmpty) {
        final decoded = jsonDecode(raw);
        if (decoded is Map<String, dynamic>) {
          final providers = decoded['providers'];
          if (providers is Map) {
            for (final entry in providers.entries) {
              final key = _normalizeKey(entry.key.toString());
              if (key.isEmpty) continue;
              final usage = RuntimeProviderUsage.fromJson(entry.value);
              if (usage.hasReportedUsage) {
                _lifetimeByProviderId[key] = usage;
              }
            }
          }
        }
      }
    } catch (_) {
      // Corrupt or unavailable preferences should not break the live dashboard.
    } finally {
      _historyLoaded = true;
      notifyListeners();
    }
  }

  Future<void> _saveLifetimeUsage() {
    final existingSave = _saveLifetimeUsageFuture;
    if (existingSave != null) return existingSave;
    final future = () async {
      try {
        final preferences = await SharedPreferences.getInstance()
            .timeout(const Duration(seconds: 2));
        final payload = jsonEncode({
          'version': 1,
          'providers': {
            for (final entry in _lifetimeByProviderId.entries)
              if (entry.value.hasReportedUsage &&
                  !_lifetimeAliasKeys.contains(entry.key))
                entry.key: entry.value.toJson(),
          },
        });
        await preferences.setString(_historyStorageKey, payload);
      } catch (_) {
        // Best effort: a future refresh will try to persist again.
      }
    }();
    _saveLifetimeUsageFuture = future.whenComplete(() {
      _saveLifetimeUsageFuture = null;
    });
    return _saveLifetimeUsageFuture!;
  }

  @override
  void dispose() {
    stopPolling();
    super.dispose();
  }

  Iterable<String> _usageKeysFor(RuntimeProviderChoice provider) sync* {
    yield* _usageLookupKeys(
      provider.id,
      type: provider.type,
      provider: provider.provider,
      label: provider.label,
    );
  }

  List<String> _usageLookupKeys(
    String providerId, {
    String type = '',
    String provider = '',
    String label = '',
  }) {
    final keys = <String>[];
    void add(String value) {
      final key = _normalizeKey(value);
      if (key.isNotEmpty && !keys.contains(key)) {
        keys.add(key);
      }
    }

    add(providerId);
    add(type);
    add(provider);
    add(label);

    final normalizedValues = keys.toList();
    final isLocalCompatible = normalizedValues.any((value) =>
        value == 'local' ||
        value == 'openai-compatible' ||
        value == 'openai_compatible' ||
        value == 'lmstudio' ||
        value == 'lm-studio' ||
        value == 'vllm' ||
        value == 'vmlx' ||
        value == 'mlxstudio' ||
        value == 'mlx-studio');
    if (isLocalCompatible) {
      add('local');
      add('openai-compatible');
      add('openai_compatible');
      add('lmstudio');
      add('vllm');
      add('vmlx');
    }

    if (normalizedValues.any((value) => value == 'codex')) {
      add('openai');
    }

    return keys;
  }

  String _normalizeKey(String value) =>
      value.trim().toLowerCase().replaceAll('_', '-');
}

int mathMax(int a, int b) => a > b ? a : b;
