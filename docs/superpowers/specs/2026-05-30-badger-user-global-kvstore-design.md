# Badger User-Global Key-Value Store Design

Date: 2026-05-30
Status: Approved for implementation planning

## Summary

Add a new focused Go package, `go/internal/kvstore`, that provides a generic user-global key-value store backed by Badger (`github.com/dgraph-io/badger/v4`). The store is an internal persistence primitive for future TasteCode features. It does not replace existing SQLite, session, todo, chat-history, or workspace `.tastecode/` storage in this first version.

The first version provides a byte-oriented core API, string and JSON helpers, required namespaces, TTL support, namespace cleanup, focused tests, and no runtime or web API wiring.

## Goals

- Provide a reusable internal key-value persistence package.
- Store data in a user-global TasteCode location shared across workspaces.
- Require namespaces for every key operation to avoid collisions between future callers.
- Support raw bytes as the core value type.
- Provide convenience helpers for strings and JSON values.
- Support native Badger TTL entries.
- Support deleting every key in a namespace.
- Keep implementation isolated from existing runtime, config, session, and web UI packages.

## Non-goals

- No runtime or web API endpoints.
- No migration of existing SQLite or file-backed stores.
- No replacement for `RuntimeSQLiteStore`.
- No user-facing CLI commands.
- No encryption-at-rest layer.
- No cross-process coordination beyond Badger's built-in locking and safety behavior.
- No abstract multi-backend interface until a real second backend or caller boundary requires one.

## Architecture

Create a new package:

```text
go/internal/kvstore
```

The package owns all Badger-specific behavior and exposes a small `Store` type that wraps `*badger.DB`. Other packages should not interact with Badger directly.

The package should include path helpers:

- `DefaultPath() (string, error)` returns a user-global TasteCode Badger directory.
- `Open(path string) (*Store, error)` opens a store at an explicit path.
- `OpenDefault() (*Store, error)` opens the store at `DefaultPath()`.

`DefaultPath` uses `os.UserConfigDir()` and returns:

```text
<UserConfigDir>/tastecode/badger-kv
```

If `os.UserConfigDir()` fails, the helper returns a clear error rather than silently falling back to a workspace-local path. This keeps the store user-global by design.

Opening the store creates the parent directory if needed, configures Badger with default options for that directory, and sets `Options.Logger` to nil so the package does not emit noisy runtime output in v1.

## Key model

Every public key operation requires:

- `namespace string`
- `key string`

The package privately encodes the namespace and key into a Badger key. A separator-based encoding such as `<namespace>\x00<key>` is acceptable if validation rejects separator characters in namespace and key. The encoded format is an implementation detail and must not be exposed to callers.

Validation rules:

- namespace is required after trimming whitespace
- key is required after trimming whitespace
- namespace and key must not contain the private separator if separator encoding is used
- empty values are allowed

Namespaces isolate future callers. The same key in two namespaces stores two independent values.

## API shape

Core byte API:

```go
type Store struct { /* wraps *badger.DB */ }

type Entry struct {
    Namespace string
    Key       string
    Value     []byte
}

func DefaultPath() (string, error)
func Open(path string) (*Store, error)
func OpenDefault() (*Store, error)

func (s *Store) Put(namespace, key string, value []byte) error
func (s *Store) PutWithTTL(namespace, key string, value []byte, ttl time.Duration) error
func (s *Store) Get(namespace, key string) ([]byte, bool, error)
func (s *Store) Delete(namespace, key string) error
func (s *Store) List(namespace string) ([]Entry, error)
func (s *Store) DeleteNamespace(namespace string) error
func (s *Store) Close() error
```

String helpers:

```go
func (s *Store) PutString(namespace, key, value string) error
func (s *Store) PutStringWithTTL(namespace, key, value string, ttl time.Duration) error
func (s *Store) GetString(namespace, key string) (string, bool, error)
```

JSON helpers:

```go
func (s *Store) PutJSON(namespace, key string, value any) error
func (s *Store) PutJSONWithTTL(namespace, key string, value any, ttl time.Duration) error
func (s *Store) GetJSON(namespace, key string, target any) (bool, error)
```

`Get` returns `found=false, nil` for missing keys. It copies returned value bytes before leaving the Badger transaction so callers never hold Badger-managed memory.

`GetJSON` returns `found=false, nil` when the key is missing and does not mutate `target` in that case. When a key exists, it unmarshals into `target` and returns decode errors with operation context.

## Data flow

Writes run in Badger update transactions. Reads run in Badger view transactions. List scans by the namespace prefix only and returns decoded keys with copied values.

TTL writes use Badger's native `Entry.WithTTL(ttl)` behavior. `PutWithTTL`, `PutStringWithTTL`, and `PutJSONWithTTL` reject non-positive TTL values with a validation error. Callers use non-TTL `Put` methods for permanent values.

`DeleteNamespace` scans the namespace prefix and deletes all matching keys. The implementation should avoid a single unbounded transaction for large namespaces. A chunked delete loop or Badger write batch is acceptable, as long as it deletes only the requested namespace and handles empty namespaces as a successful no-op after validation.

## Error handling

The package should return clear, wrapped errors:

- empty open path: validation error
- missing or invalid namespace/key: validation error
- nil or closed store operation: clear store state error
- missing key: `found=false, nil`
- JSON marshal/unmarshal failure: wrapped with operation context
- Badger failures: wrapped with operation context

`Close` should be idempotent enough for normal cleanup: calling it on a nil receiver or already-closed store should not panic. Operations after close should return a clear error.

## Testing

Add focused package tests under `go/internal/kvstore`.

Required coverage:

- `DefaultPath` is user-global and does not point under the current workspace.
- `Open` creates the store directory.
- byte put/get/delete round trips.
- missing keys return `found=false` without error.
- string helper round trips.
- JSON helper round trips.
- JSON decode errors are returned.
- namespace and key validation rejects invalid inputs.
- namespace isolation stores the same key independently in different namespaces.
- `List` returns only entries for the requested namespace.
- `DeleteNamespace` removes only that namespace.
- TTL entries expire.
- `Close` releases resources cleanly.

Targeted verification:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/kvstore
```

Broader verification after dependency updates are stable:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./...
```

## Implementation notes

- Add `github.com/dgraph-io/badger/v4` to `go/go.mod`.
- Keep the package small and isolated.
- Do not introduce callers in runtime, web UI, config, session, or gateway packages in v1.
- Prefer explicit validation helpers so errors stay consistent across core and helper methods.
- Keep the encoded key format private so it can change later without breaking callers.
