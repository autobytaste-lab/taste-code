# TasteCode UI gRPC Contracts

This directory defines the gRPC boundary between the Flutter UI and the Go
runtime backend.

The migration starts with Chat History and Brain Config because those screens
previously held too much Flutter-side business logic. HTTP remains the default
transport until generated Go and Dart stubs are added to the repo.

Generated outputs:

- Go protobuf/gRPC stubs: `go/internal/grpcui/uiv1`.
- Dart protobuf/gRPC stubs:
  `clients/flutter/tastecode_ui/lib/src/generated/proto/tastecode/ui/v1`.

Run:

```bash
make proto-generate
```

The script installs `buf`, `protoc-gen-go`, `protoc-gen-go-grpc`, and
`protoc-gen-dart` into local/user tool paths when they are missing.
