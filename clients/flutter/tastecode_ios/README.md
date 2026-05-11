# TasteCode iOS

This is the standalone Flutter iOS client for the TasteCode runtime.

It connects to a TasteCode runtime running on a Mac through the mobile pairing
flow. When a public runtime URL is available, the app prefers it over LAN URLs.

## Run

Start the TasteCode runtime API from the repository root:

```sh
./server.sh --tunnel
```

Then run the iOS app from this directory:

```sh
flutter pub get
flutter run -d ios --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

For CI or unsigned local verification:

```sh
flutter build ios --no-codesign
```

## Scope

The iOS app owns the `ios/` native runner, APNs push bridge, mobile runtime
pairing, and mobile conversation cache policy. The macOS desktop runner remains
in `../tastecode_ui`.
