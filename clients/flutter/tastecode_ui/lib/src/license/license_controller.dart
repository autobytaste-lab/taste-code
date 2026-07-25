// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'dart:async';

import 'package:flutter/foundation.dart';

import '../data/runtime_models.dart';
import 'license_api_client.dart';
import 'license_models.dart';

/// The shape of the license controller's observable state.
class LicenseControllerState {
  const LicenseControllerState({
    this.status,
    this.activating = false,
    this.activationError = '',
  });

  /// The latest status fetched from the runtime, or null before the first
  /// successful fetch.
  final LicenseStatus? status;

  /// True while an activation request is in flight.
  final bool activating;

  /// The most recent activation error message, or '' when none.
  final String activationError;

  /// Convenience accessor for the current state kind.
  LicenseState get state => status?.state ?? LicenseState.unknown;

  /// Whether the activation gate should currently be shown.
  bool get requiresActivation =>
      state == LicenseState.unlicensed ||
      state == LicenseState.expired;

  LicenseControllerState copyWith({
    LicenseStatus? status,
    bool? activating,
    String? activationError,
  }) {
    return LicenseControllerState(
      status: status ?? this.status,
      activating: activating ?? this.activating,
      activationError: activationError ?? this.activationError,
    );
  }
}

/// Observes and mutates the local runtime's license state.
///
/// The controller is a [ChangeNotifier]; UI widgets rebuild via
/// [AnimatedBuilder] when the state changes. It owns a [LicenseApiClient],
/// which it rebuilds whenever the underlying [TasteCodeApi] changes (e.g. when
/// the runtime auth token is refreshed) via [rebindApi].
///
/// Lifecycle:
///  - [start] fetches the initial status. Call once during app boot.
///  - [activate] / [refresh] / [deactivate] mutate state and notify.
///  - [dispose] releases the HTTP client.
class LicenseController extends ChangeNotifier {
  LicenseController({TasteCodeApi? api}) {
    if (api != null) rebindApi(api);
  }

  LicenseApiClient? _client;
  LicenseControllerState _state = const LicenseControllerState();
  bool _disposed = false;

  LicenseControllerState get state => _state;

  /// Rebuilds the inner API client against a new [TasteCodeApi] (e.g. after
  /// the runtime auth token changes). Safe to call repeatedly; the previous
  /// client is closed.
  void rebindApi(TasteCodeApi api) {
    _client?.close();
    _client = LicenseApiClient(api);
  }

  /// Fetches the initial status from the runtime. Non-fatal on network
  /// errors: the controller stays in [LicenseState.unknown] and the gate can
  /// retry. This must not crash app boot if the runtime is unreachable.
  Future<void> start() async {
    final client = _client;
    if (client == null) {
      // No API wired (shouldn't normally happen) — treat as enforcement off.
      _set(state.copyWith(
        status: LicenseStatus(
          state: LicenseState.disabled,
          hasLicense: false,
          enforcement: false,
        ),
      ));
      return;
    }
    try {
      final status = await client.fetchStatus();
      _set(state.copyWith(status: status, activationError: ''));
    } catch (_) {
      // Leave state as unknown; the gate will show a retry option. We do not
      // emit an activation error here because the user has not attempted
      // activation yet.
      _set(state.copyWith(
          status: LicenseStatus(
              state: LicenseState.unknown, hasLicense: false, enforcement: true)));
    }
  }

  /// Submits an activation key. On success the gate dismisses automatically
  /// (state becomes licensed/grace). On failure [activationError] is set.
  Future<void> activate(String activationKey) async {
    final key = activationKey.trim();
    if (key.isEmpty || state.activating) return;
    final client = _client;
    if (client == null) return;
    _set(state.copyWith(activating: true, activationError: ''));
    try {
      final status =
          await client.activate(LicenseActivationRequest(key));
      _set(state.copyWith(
          status: status, activating: false, activationError: ''));
    } on LicenseActivationException catch (e) {
      _set(state.copyWith(activating: false, activationError: e.message));
    } catch (e) {
      _set(state.copyWith(
          activating: false,
          activationError:
              'Could not contact the runtime. Make sure TasteCode is running '
              'and try again.'));
    }
  }

  /// Forces a refresh against the licensing server. Used by the status panel.
  Future<void> refresh() async {
    final client = _client;
    if (client == null) return;
    try {
      final status = await client.refresh();
      _set(state.copyWith(status: status, activationError: ''));
    } catch (e) {
      // Non-fatal: keep showing the existing (possibly stale) status.
      debugPrint('license refresh failed: $e');
    }
  }

  /// Deactivates this device. Returns the app to the activation gate.
  Future<void> deactivate() async {
    final client = _client;
    if (client == null) return;
    try {
      final status = await client.deactivate();
      _set(state.copyWith(status: status, activationError: ''));
    } catch (e) {
      debugPrint('license deactivate failed: $e');
    }
  }

  /// Reports whether the given feature flag is granted by the current
  /// license. Always false when no license is active or enforcement is off
  /// and the state is unknown.
  bool hasFeature(String feature) {
    final status = state.status;
    if (status == null) return false;
    if (!status.enforcement) return true;
    if (!status.state.premiumUnlocked) return false;
    return status.features.contains(feature);
  }

  void _set(LicenseControllerState next) {
    if (_disposed) return;
    _state = next;
    notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _client?.close();
    _client = null;
    super.dispose();
  }
}
