// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
import 'dart:async';

import 'package:flutter/foundation.dart';

import 'runtime_models.dart';

/// Polls the runtime for aggregated LLM token usage per provider and exposes
/// the latest snapshot to listeners (the provider settings panel).
///
/// Mirrors [DiagnosticsProbe]: a plain [ChangeNotifier] that callers drive via
/// [startPolling]/[stopPolling]. While the provider panel is open the probe
/// refreshes every [defaultPollInterval]; when the panel closes the owner
/// calls [stopPolling] in `dispose`. Refresh failures are swallowed (the
/// previous snapshot is retained) so a transient backend hiccup never blanks
/// the dashboard.
class ProviderUsageProbe extends ChangeNotifier {
  ProviderUsageProbe({Duration pollInterval = defaultPollInterval})
      : _pollInterval = pollInterval;

  /// Default refresh cadence for the provider usage dashboard.
  static const Duration defaultPollInterval = Duration(seconds: 5);

  final Duration _pollInterval;
  Timer? _timer;
  bool _loading = false;
  DateTime? _updatedAt;

  /// Latest usage keyed by normalized provider id (lowercased, trimmed). Lookups
  /// should also try the provider `type` as a fallback key.
  final Map<String, RuntimeProviderUsage> _byProviderId = {};

  /// Whether a refresh is currently in flight. Polled rebuilds can use this to
  /// show a subtle loading affordance without flickering the existing values.
  bool get loading => _loading;

  /// Timestamp of the most recent successful refresh, or null if never refreshed.
  DateTime? get updatedAt => _updatedAt;

  /// Returns the usage snapshot for [providerId] (or its [type] fallback), or
  /// null when no usage has been reported for this provider yet.
  RuntimeProviderUsage? usageFor(String providerId, {String type = ''}) {
    final byId = _byProviderId[_normalizeKey(providerId)];
    if (byId != null) return byId;
    if (type.trim().isNotEmpty) {
      return _byProviderId[_normalizeKey(type)];
    }
    return null;
  }

  /// Whether any provider has reported usage. Used to flip the dashboard title
  /// from "ready" to live numbers at the aggregate level.
  bool get hasAnyReportedUsage =>
      _byProviderId.values.any((usage) => usage.hasReportedUsage);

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
      final providers = await api.fetchProviders();
      final next = <String, RuntimeProviderUsage>{};
      for (final provider in providers) {
        if (!provider.usage.hasReportedUsage) continue;
        final key = _normalizeKey(provider.id);
        if (key.isEmpty) continue;
        next[key] = provider.usage;
      }
      _byProviderId
        ..clear()
        ..addAll(next);
      _updatedAt = DateTime.now();
      notifyListeners();
    } catch (_) {
      // Swallow: keep the previous snapshot. The dashboard will retry on the
      // next poll tick.
    } finally {
      _loading = false;
    }
  }

  @override
  void dispose() {
    stopPolling();
    super.dispose();
  }

  String _normalizeKey(String value) =>
      value.trim().toLowerCase();
}
