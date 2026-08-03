// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.

/// Public surface of the TasteCode licensing feature.
///
/// Import this via `package:tastecode_ui/src/license/license.dart` (or
/// through the top-level tastecode_ui.dart barrel once re-exported there).
library tastecode_license;

export 'license_api_client.dart'
    show LicenseApiClient, LicenseApiException, LicenseActivationException;
export 'license_controller.dart' show LicenseController, LicenseControllerState;
export 'license_gate.dart' show LicenseGate, LicenseGraceBanner;
export 'license_activation_view.dart' show LicenseActivationView;
export 'license_models.dart'
    show
        LicenseState,
        LicenseStatus,
        LicenseActivationRequest,
        SubscriptionState,
        LicenseCheckoutSessionRequest,
        LicenseCheckoutSession,
        PhoneVerificationRequest,
        PhoneVerificationConfirmRequest,
        PhoneVerificationResult;
export 'license_status_panel.dart' show LicenseStatusPanel;
