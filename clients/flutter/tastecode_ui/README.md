# TasteCode macOS Flutter UI

This is the macOS Flutter desktop client for the TasteCode interactive runtime.
It talks to the Go runtime server exposed by `tastecode web`, so the Flutter UI
shares the same streaming turns, tool events, slash commands, context window
updates, provider switches, and `ask_user_question` prompts as the TUI.

The desktop layout includes a project/session sidebar, central chat, right-side
diff review panel, AutoByTaste workflow panel, and a bottom terminal drawer with
multiple command sessions.

## Architecture

See [ARCHITECTURE.md](ARCHITECTURE.md) for layer direction, feature-file
boundaries, the 800-line policy, and the refactor verification workflow.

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

Switch the header mode control to **AutoByTaste** to show project-scoped workflow
controls in the right-side panel. The panel can start the bundled brainstorming
workflow, mark the next validated milestone complete, approve user-review gates,
and refresh or receive live updates from the gateway event stream.

## iOS client

The standalone iOS Flutter client lives in `../tastecode_ios`. It owns the
`ios/` native runner, APNs push bridge, mobile pairing flow, and iPhone/iPad
build commands.

## Platform folders

This package stores the macOS app source and native runner. If a Flutter
checkout does not already have desktop platform folders, generate them once:

```sh
flutter create --platforms=macos .
```

Keep `lib/`, `test/`, `pubspec.yaml`, and this README when regenerating platform
folders.

## Runtime API

- `GET /api/session` returns session, model, provider, cwd, and context window.
- `POST /api/turn` streams newline-delimited JSON events for a submitted prompt.
- `POST /api/ask/{id}` answers pending runtime questions.
- `GET /api/gateway/projects/{projectID}/AutoByTaste` returns project AutoByTaste workflow state.
- `POST /api/gateway/projects/{projectID}/AutoByTaste/start` starts the bundled brainstorming workflow.
- `GET /api/gateway/projects/{projectID}/AutoByTaste/events` streams AutoByTaste state changes to the right-side panel.

The Go server enables local CORS on `/api/*` so Flutter web can run on its own
development port while talking to the TasteCode runtime.
