# TasteCode Flutter UI

This is a cross-platform Flutter client for the TasteCode interactive runtime.
It talks to the Go runtime server exposed by `tastecode web`, so the Flutter UI
shares the same streaming turns, tool events, slash commands, context window
updates, provider switches, and `ask_user_question` prompts as the TUI.

The desktop layout includes a project/session sidebar, central chat, right-side
diff review panel, Superpower workflow panel, and a bottom terminal drawer with
multiple command sessions.

## Run

Start the TasteCode runtime API:

```sh
cd ../../go
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765
```

Run the Flutter app from this directory:

```sh
flutter pub get
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

For Flutter web:

```sh
flutter run -d chrome --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

For Android emulator, use the host loopback bridge:

```sh
flutter run -d android --dart-define=TASTECODE_API_BASE=http://10.0.2.2:8765
```


Switch the header mode control to **Superpower** to show project-scoped workflow
controls in the right-side panel. The panel can start the bundled brainstorming
workflow, mark the next validated milestone complete, approve user-review gates,
and refresh or receive live updates from the gateway event stream.


## iPhone TestFlight beta: public Mac runtime

The first production iPhone beta connects to a TasteCode runtime running on your Mac.
Start the runtime and Cloudflare Tunnel from the macOS Server Control panel with
**Open Public Runtime**, or run:

```sh
./server.sh --tunnel
```

Pair the iPhone with the short-lived code shown in Server Control. When a public
URL is available, the iPhone app prefers it over LAN URLs. The first beta supports
chat, approvals, read-only file/diff review, read-only terminal/tool output, and
Superpower/GSD status/actions. Direct file editing and interactive terminal input
are intentionally out of scope.

Push notifications use a TasteCode relay with privacy-minimal payloads. Full
prompt text, file content, diffs, terminal output, command output, and secrets are
not sent in push payloads.

## Platform folders

This repository stores the app source and web bootstrap. If a Flutter checkout
does not already have desktop platform folders, generate them once:

```sh
flutter create --platforms=macos,windows,linux,web .
```

Keep `lib/`, `test/`, `pubspec.yaml`, and this README when regenerating platform
folders.

## Runtime API

- `GET /api/session` returns session, model, provider, cwd, and context window.
- `POST /api/turn` streams newline-delimited JSON events for a submitted prompt.
- `POST /api/ask/{id}` answers pending runtime questions.
- `GET /api/gateway/projects/{projectID}/superpower` returns project Superpower workflow state.
- `POST /api/gateway/projects/{projectID}/superpower/start` starts the bundled brainstorming workflow.
- `GET /api/gateway/projects/{projectID}/superpower/events` streams Superpower state changes to the right-side panel.

The Go server enables local CORS on `/api/*` so Flutter web can run on its own
development port while talking to the TasteCode runtime.
