// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

import 'package:flutter_test/flutter_test.dart';
import 'package:tastecode_ui/src/license/license_models.dart';

void main() {
  group('LicenseState.fromString', () {
    test('maps known states', () {
      expect(LicenseState.fromString('licensed'), LicenseState.licensed);
      expect(LicenseState.fromString('grace'), LicenseState.grace);
      expect(LicenseState.fromString('expired'), LicenseState.expired);
      expect(LicenseState.fromString('unlicensed'), LicenseState.unlicensed);
      expect(LicenseState.fromString('disabled'), LicenseState.disabled);
    });

    test('unknown state falls back', () {
      expect(LicenseState.fromString(null), LicenseState.unknown);
      expect(LicenseState.fromString(''), LicenseState.unknown);
      expect(LicenseState.fromString('bogus'), LicenseState.unknown);
    });
  });

  group('LicenseState derived flags', () {
    test('premiumUnlocked only for licensed and grace', () {
      expect(LicenseState.licensed.premiumUnlocked, isTrue);
      expect(LicenseState.grace.premiumUnlocked, isTrue);
      expect(LicenseState.expired.premiumUnlocked, isFalse);
      expect(LicenseState.unlicensed.premiumUnlocked, isFalse);
      expect(LicenseState.disabled.premiumUnlocked, isFalse);
    });

    test('requiresActivation only for unlicensed and expired', () {
      expect(LicenseState.unlicensed.requiresActivation, isTrue);
      expect(LicenseState.expired.requiresActivation, isTrue);
      expect(LicenseState.licensed.requiresActivation, isFalse);
      expect(LicenseState.grace.requiresActivation, isFalse);
      expect(LicenseState.disabled.requiresActivation, isFalse);
    });
  });

  group('LicenseStatus.fromJson', () {
    test('parses a full licensed payload', () {
      final json = {
        'state': 'licensed',
        'hasLicense': true,
        'enforcement': true,
        'plan': 'team_5',
        'seatId': 'seat_1',
        'deviceId': 'dev_1',
        'features': ['local_runtime', 'agents'],
        'expiresAt': '2026-07-28T12:00:00Z',
        'graceUntil': '2026-08-08T12:00:00Z',
        'refreshAfter': '2026-07-26T12:00:00Z',
        'serverTime': '2026-07-25T12:00:00Z',
        'deviceThumbprint': 'tp_abc',
        'deviceFingerprintHash': 'fp_def',
        'error': '',
      };
      final s = LicenseStatus.fromJson(json);
      expect(s.state, LicenseState.licensed);
      expect(s.hasLicense, isTrue);
      expect(s.enforcement, isTrue);
      expect(s.plan, 'team_5');
      expect(s.features, ['local_runtime', 'agents']);
      expect(s.expiresAt, DateTime.utc(2026, 7, 28, 12));
      expect(s.deviceThumbprint, 'tp_abc');
    });

    test('parses a disabled payload', () {
      final s = LicenseStatus.fromJson({
        'state': 'disabled',
        'hasLicense': false,
        'enforcement': false,
      });
      expect(s.state, LicenseState.disabled);
      expect(s.enforcement, isFalse);
      expect(s.features, isEmpty);
      expect(s.expiresAt, isNull);
    });

    test('tolerates missing optional fields', () {
      final s = LicenseStatus.fromJson({});
      expect(s.state, LicenseState.unknown);
      expect(s.hasLicense, isFalse);
      expect(s.enforcement, isFalse);
      expect(s.plan, '');
      expect(s.features, isEmpty);
    });

    test('tolerates malformed timestamps', () {
      final s = LicenseStatus.fromJson({'expiresAt': 'not-a-date'});
      expect(s.expiresAt, isNull);
    });
  });

  group('LicenseActivationRequest', () {
    test('serializes to activation_key', () {
      final json = const LicenseActivationRequest('KEY-123').toJson();
      expect(json, {'activation_key': 'KEY-123'});
    });
  });
}
