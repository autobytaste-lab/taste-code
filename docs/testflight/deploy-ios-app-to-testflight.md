# Deploy the TasteCode iOS App to TestFlight

This tutorial walks through preparing, archiving, uploading, and validating the
TasteCode Flutter iOS app for TestFlight. It is written for the current
production beta path where the iPhone app pairs with a TasteCode runtime running
on a developer Mac and, when needed, reaches it through a Cloudflare Tunnel.

Use this together with the beta acceptance checklist in
[`iphone-public-runtime-beta-checklist.md`](./iphone-public-runtime-beta-checklist.md).

## What you will ship

- App display name: `TasteCode`.
- iOS bundle identifier: `com.autobytaste.tastecode` unless you intentionally
  change the App Store Connect app record.
- Flutter app location: `clients/flutter/tastecode_ios`.
- iOS workspace: `clients/flutter/tastecode_ios/ios/Runner.xcworkspace`.
- Runtime model: the app is a thin mobile client that pairs with `tastecode web`
  on a Mac; it does not embed the Go runtime.

## Prerequisites

Install and sign in to the Apple tooling before starting:

1. macOS with the current App Store or developer download version of Xcode.
2. Flutter installed and available on `PATH`.
3. CocoaPods available to Flutter/Xcode.
4. An Apple Developer Program account with access to the TasteCode App Store
   Connect team.
5. An App Store Connect app record for bundle ID `com.autobytaste.tastecode`.
6. A real iPhone for smoke testing pairing, streaming, approvals, and push
   notifications.
7. Optional but recommended: `cloudflared` for public runtime pairing tests.

Confirm the local toolchain from the repository root:

```sh
flutter doctor -v
cd clients/flutter/tastecode_ios
flutter pub get
flutter analyze
flutter test
```

If CocoaPods state is stale, refresh it:

```sh
cd clients/flutter/tastecode_ios/ios
pod install
```

## 1. Prepare the App Store Connect app

In Apple Developer and App Store Connect, verify:

1. The bundle ID exists and matches Xcode: `com.autobytaste.tastecode`.
2. The app record exists for iOS.
3. Signing certificates and provisioning profiles are valid, or automatic
   signing is enabled for the team in Xcode.
4. The Runner target has the required capabilities for the beta:
   - Push Notifications.
   - Any background modes or notification capabilities required by the current
     APNs relay implementation.
5. App privacy answers match the mobile beta behavior:
   - The mobile app stores a paired runtime URL and bearer token locally.
   - Push payloads must stay privacy-minimal and must not include prompts,
     assistant text, file content, diffs, terminal output, command output,
     secrets, or environment values.

## 2. Confirm iOS project settings

Open the Flutter iOS workspace, not the project file:

```sh
open clients/flutter/tastecode_ios/ios/Runner.xcworkspace
```

In Xcode, select **Runner** → **Runner target** → **Signing & Capabilities** and
confirm:

- Team is the TasteCode Apple Developer team.
- Bundle Identifier is `com.autobytaste.tastecode`.
- Signing is automatic unless release engineering requires a manual profile.
- Push Notifications capability is present.

Then select **Runner target** → **General** and confirm:

- Display Name: `TasteCode`.
- Version is the marketing version you want testers to see.
- Build is higher than every previously uploaded build for the same version.
- Supported destinations include iPhone.

The checked-in iOS project currently uses Flutter build variables for the main
app version/build:

- `CFBundleShortVersionString = $(FLUTTER_BUILD_NAME)`.
- `CFBundleVersion = $(FLUTTER_BUILD_NUMBER)`.

That means the safest repeatable release flow is to pass `--build-name` and
`--build-number` when building the iOS archive.

## 3. Pick a version and build number

Choose a semantic marketing version and an integer build number. For example:

```sh
export TASTECODE_IOS_VERSION=0.1.1
export TASTECODE_IOS_BUILD=2
```

Rules of thumb:

- Increment the build number for every upload, even if the marketing version is
  unchanged.
- Increment the marketing version when the beta release has user-visible scope
  changes.
- Keep App Store Connect release notes aligned with the runtime capability set
  you expect testers to validate.

You can optionally update `clients/flutter/tastecode_ios/pubspec.yaml` to include
the same version. Flutter also accepts command-line values during build, which is
useful for release automation.

## 4. Run pre-archive verification

From the Flutter app directory:

```sh
cd clients/flutter/tastecode_ios
flutter clean
flutter pub get
flutter analyze
flutter test
flutter build ios --release \
  --build-name "$TASTECODE_IOS_VERSION" \
  --build-number "$TASTECODE_IOS_BUILD" \
  --no-codesign
```

`--no-codesign` is intentional here: this step proves the Flutter iOS release
build compiles without consuming signing credentials. Xcode will perform the
signed archive in the next step.

If the build fails, fix it before opening Xcode Organizer. Common causes:

- Missing or stale pods: run `pod install` in `ios/`.
- Xcode command-line tools pointing at the wrong Xcode: run
  `sudo xcode-select -s /Applications/Xcode.app`.
- Flutter cache issues: run `flutter clean`, then `flutter pub get` again.

## 5. Archive the iOS app

You can archive through Xcode or from the command line. Use Xcode for the first
few beta uploads because it makes signing and App Store Connect feedback easier
to inspect.

### Option A: Archive with Xcode

1. Open `clients/flutter/tastecode_ios/ios/Runner.xcworkspace`.
2. Select the **Runner** scheme.
3. Select **Any iOS Device (arm64)** or a connected physical iPhone as the
   destination. Do not archive for a simulator.
4. In **Runner target** → **General**, set Version and Build to the values you
   picked above if Xcode is not already receiving them from Flutter.
5. Choose **Product** → **Archive**.
6. Wait for Organizer to open with the new archive.

### Option B: Archive from the command line

From the Flutter app directory:

```sh
cd clients/flutter/tastecode_ios
flutter build ipa --release \
  --build-name "$TASTECODE_IOS_VERSION" \
  --build-number "$TASTECODE_IOS_BUILD"
```

The IPA is written under:

```text
clients/flutter/tastecode_ios/build/ios/ipa/
```

If your signing setup requires an export options plist, create one for the
TasteCode team and pass it with `--export-options-plist`.

## 6. Upload to App Store Connect

### Upload from Xcode Organizer

1. In Organizer, select the archive.
2. Click **Distribute App**.
3. Choose **App Store Connect**.
4. Choose **Upload**.
5. Keep automatic signing selected unless release engineering requires manual
   signing.
6. Let Xcode validate and upload the archive.

### Upload from Transporter

If you built an IPA with `flutter build ipa`, open Apple Transporter and upload
the generated `.ipa` from `build/ios/ipa/`.

After upload, wait for App Store Connect processing to complete. Processing can
take several minutes. If the build disappears or fails processing, inspect the
email from Apple and the App Store Connect build status for missing icons,
privacy manifests, entitlement mismatches, or signing problems.

## 7. Configure TestFlight metadata

In App Store Connect:

1. Open the TasteCode app.
2. Go to **TestFlight**.
3. Select the uploaded build after processing completes.
4. Add beta notes that describe the expected runtime setup. Example:

   ```text
   This beta connects to a TasteCode runtime running on your Mac. Start the Mac
   runtime with ./server.sh --tunnel, then pair the iPhone with the short-lived
   code shown in Server Control. The beta supports chat, approvals, read-only
   files/diffs/terminal output, and AutoByTaste/GSD workflow status/actions.
   ```

5. Attach the build to an internal tester group first.
6. Complete export compliance and encryption prompts. If the app only uses
   standard Apple networking/TLS and no custom cryptography, answer accordingly
   based on the current implementation and Apple guidance.
7. When internal smoke tests pass, submit the build for external TestFlight
   review if external testers are needed.

## 8. Smoke test the TestFlight build

Install the build from TestFlight on a real iPhone, then run the public runtime
on a Mac from the repository root:

```sh
./server.sh --tunnel
```

In the macOS app Server Control panel, confirm:

- Runtime is online.
- A public URL is available.
- A fresh pairing code is visible and not expired.

On iPhone:

1. Open the TestFlight build.
2. Enter the pairing code.
3. Confirm the app pairs and stores the runtime token.
4. Send a chat prompt and receive streamed assistant text.
5. Trigger an approval or `ask_user_question` prompt and answer it from iPhone.
6. Review files and diffs read-only.
7. Check terminal/tool output is visible but not interactive.
8. Open AutoByTaste/GSD status and run only safe workflow actions.
9. Stop the runtime and confirm the app reports an offline/reconnect state.
10. Stop the tunnel and confirm the app gives public runtime recovery guidance.
11. Use **Forget runtime and pair again** and confirm a fresh pairing succeeds.

For a fuller pass, complete every item in
[`iphone-public-runtime-beta-checklist.md`](./iphone-public-runtime-beta-checklist.md).

## 9. Validate push notifications

Before broadening the TestFlight audience, verify APNs behavior on a physical
phone:

1. Confirm the app prompts for notification permission when appropriate.
2. Confirm the device registers for APNs and the TasteCode relay receives the
   registration expected by the current backend.
3. Trigger notification types for:
   - Approval needed.
   - Turn or task completed.
   - Failure.
   - Deployment live, if deployment integration is configured.
   - Runtime disconnected.
   - Tunnel unavailable.
4. Tap a notification and confirm the app fetches details from the paired
   runtime instead of relying on sensitive push payload content.
5. Inspect payload logging, if available, and confirm push payloads include only
   event type, identifiers, timestamp, generic message, and target ID.

Do not ship a build if notification payloads contain prompt text, file content,
diff content, terminal output, command output, secrets, or environment values.

## 10. Promote to more testers

After internal smoke tests pass:

1. Add the build to the desired internal or external TestFlight group.
2. Update tester instructions with:
   - How to start the Mac runtime: `./server.sh --tunnel`.
   - Where to find Server Control.
   - How to pair with the short-lived code.
   - How to recover by forgetting the runtime and pairing again.
   - Known scope limits: read-only files/diffs/terminal output, no direct file
     editing, and no interactive terminal input from iPhone.
3. Monitor App Store Connect crash reports and tester feedback.
4. Record any runtime/API compatibility issues before cutting the next build.

## Troubleshooting

### Xcode says the bundle identifier is unavailable

Confirm you are on the correct Apple Developer team and that the bundle ID in
Xcode matches the App Store Connect record. If you need a separate staging app,
create a separate bundle ID and app record intentionally instead of changing the
production beta ID ad hoc.

### App Store Connect rejects the build number

The build number must be higher than previous uploads for the same marketing
version. Increase `TASTECODE_IOS_BUILD` and rebuild/rearchive.

### Archive uses Debug or simulator settings

Select **Any iOS Device (arm64)** and the **Runner** scheme before archiving.
Archives intended for TestFlight must be device release archives, not simulator
builds.

### Pairing works on LAN but not through the public URL

Start the runtime with tunnel mode:

```sh
./server.sh --tunnel
```

Then confirm Server Control shows a public URL. The runtime advertises that URL
through `/api/pairing.publicUrl`, and the mobile app should prefer it over LAN
URLs when available.

### Public runtime returns unauthorized errors

Use **Forget runtime and pair again** in the iPhone app. Pairing tokens can be
rejected after runtime resets, auth policy changes, or stale stored state.

### Local network pairing prompt does not appear

The iOS app includes `NSLocalNetworkUsageDescription` and allows local
networking. Make sure the phone and Mac are on the same network, iOS local
network permission is enabled for TasteCode in Settings, and no firewall is
blocking the runtime port.

## Release checklist

Before marking the TestFlight deploy complete, confirm:

- [ ] `flutter analyze` passes.
- [ ] `flutter test` passes.
- [ ] Release iOS build compiles.
- [ ] Xcode archive uploads successfully.
- [ ] App Store Connect processing completes.
- [ ] Internal TestFlight install succeeds on a real iPhone.
- [ ] Pairing succeeds with `./server.sh --tunnel`.
- [ ] Chat streaming, approvals, files, diffs, terminal output, and
      AutoByTaste/GSD status pass smoke testing.
- [ ] Push notification payloads are privacy-minimal.
- [ ] TestFlight notes tell testers how to start the Mac runtime and pair.
