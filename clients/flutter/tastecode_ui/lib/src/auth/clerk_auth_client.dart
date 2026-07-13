// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
class ClerkAccount {
  const ClerkAccount({
    required this.id,
    this.email = '',
    this.displayName = '',
    this.avatarUrl = '',
  });

  final String id;
  final String email;
  final String displayName;
  final String avatarUrl;
}

abstract class ClerkAuthClient {
  Future<bool> hasActiveSession();
  Future<String?> currentSessionToken();
  Future<ClerkAccount?> currentAccount();
  Future<void> signInWithProvider(String provider);
  Future<void> signOut();
}

class UnconfiguredClerkAuthClient implements ClerkAuthClient {
  const UnconfiguredClerkAuthClient();

  @override
  Future<bool> hasActiveSession() async => false;

  @override
  Future<String?> currentSessionToken() async => null;

  @override
  Future<ClerkAccount?> currentAccount() async => null;

  @override
  Future<void> signInWithProvider(String provider) async {
    throw UnsupportedError(
      'Clerk native sign-in is not configured for this Flutter build.',
    );
  }

  @override
  Future<void> signOut() async {}
}
