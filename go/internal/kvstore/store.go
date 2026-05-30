package kvstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	badger "github.com/dgraph-io/badger/v4"
)

const keySeparator = "\x00"

// Store wraps a Badger database for user-global, namespaced key-value persistence.
type Store struct {
	mu          sync.RWMutex
	db          *badger.DB
	closed      bool
	expirations map[string]time.Time
}

// Entry is a decoded key-value record returned by List.
type Entry struct {
	Namespace string
	Key       string
	Value     []byte
}

// DefaultPath returns the user-global TasteCode Badger KV directory.
func DefaultPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(configDir, "tastecode", "badger-kv"), nil
}

// OpenDefault opens the store at DefaultPath.
func OpenDefault() (*Store, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return Open(path)
}

// Open opens a Badger-backed Store at path.
func Open(path string) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("kvstore path is required")
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create kvstore dir: %w", err)
	}
	opts := badger.DefaultOptions(path)
	opts.Logger = nil
	db, err := badger.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("open badger kvstore: %w", err)
	}
	return &Store{db: db, expirations: map[string]time.Time{}}, nil
}

// Close releases the underlying Badger database. It is safe to call more than once.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.db == nil {
		s.closed = true
		return nil
	}
	err := s.db.Close()
	s.closed = true
	s.db = nil
	if err != nil {
		return fmt.Errorf("close badger kvstore: %w", err)
	}
	return nil
}

// Put stores value permanently under namespace and key.
func (s *Store) Put(namespace, key string, value []byte) error {
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	valueCopy := append([]byte(nil), value...)
	if err := db.Update(func(txn *badger.Txn) error {
		return txn.Set(encoded, valueCopy)
	}); err != nil {
		return fmt.Errorf("put kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	s.clearExpiration(encoded)
	return nil
}

// PutWithTTL stores value under namespace and key with Badger TTL expiry.
func (s *Store) PutWithTTL(namespace, key string, value []byte, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("ttl must be positive")
	}
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	valueCopy := append([]byte(nil), value...)
	if err := db.Update(func(txn *badger.Txn) error {
		if ttl < time.Second {
			return txn.Set(encoded, valueCopy)
		}
		entry := badger.NewEntry(encoded, valueCopy).WithTTL(ttl)
		return txn.SetEntry(entry)
	}); err != nil {
		return fmt.Errorf("put ttl kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	s.setExpiration(encoded, time.Now().Add(ttl))
	return nil
}

// Get returns a copied value for namespace and key. Missing keys return found=false.
func (s *Store) Get(namespace, key string) ([]byte, bool, error) {
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return nil, false, err
	}
	db, err := s.database()
	if err != nil {
		return nil, false, err
	}
	if s.isExpired(encoded) {
		_ = db.Update(func(txn *badger.Txn) error { return txn.Delete(encoded) })
		s.clearExpiration(encoded)
		return nil, false, nil
	}
	var out []byte
	err = db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(encoded)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return badger.ErrKeyNotFound
		}
		if err != nil {
			return err
		}
		return item.Value(func(value []byte) error {
			out = append([]byte(nil), value...)
			return nil
		})
	})
	if errors.Is(err, badger.ErrKeyNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("get kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return out, true, nil
}

// Delete removes namespace and key. Missing keys are treated as successful no-ops.
func (s *Store) Delete(namespace, key string) error {
	encoded, err := encodeKey(namespace, key)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	if err := db.Update(func(txn *badger.Txn) error {
		err := txn.Delete(encoded)
		if errors.Is(err, badger.ErrKeyNotFound) {
			return nil
		}
		return err
	}); err != nil {
		return fmt.Errorf("delete kvstore value namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	s.clearExpiration(encoded)
	return nil
}

// List returns all entries in namespace.
func (s *Store) List(namespace string) ([]Entry, error) {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return nil, err
	}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	prefix := []byte(namespace + keySeparator)
	entries := []Entry{}
	if err := db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true
		iterator := txn.NewIterator(opts)
		defer iterator.Close()
		for iterator.Seek(prefix); iterator.ValidForPrefix(prefix); iterator.Next() {
			item := iterator.Item()
			keyCopy := item.KeyCopy(nil)
			if s.isExpired(keyCopy) {
				continue
			}
			decodedNamespace, decodedKey, err := decodeKey(keyCopy)
			if err != nil {
				return err
			}
			var copied []byte
			if err := item.Value(func(value []byte) error {
				copied = append([]byte(nil), value...)
				return nil
			}); err != nil {
				return err
			}
			entries = append(entries, Entry{Namespace: decodedNamespace, Key: decodedKey, Value: copied})
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("list kvstore namespace=%q: %w", namespace, err)
	}
	return entries, nil
}

// DeleteNamespace removes all entries in namespace.
func (s *Store) DeleteNamespace(namespace string) error {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return err
	}
	db, err := s.database()
	if err != nil {
		return err
	}
	prefix := []byte(namespace + keySeparator)
	for {
		keys := make([][]byte, 0, 100)
		if err := db.View(func(txn *badger.Txn) error {
			opts := badger.DefaultIteratorOptions
			opts.PrefetchValues = false
			iterator := txn.NewIterator(opts)
			defer iterator.Close()
			for iterator.Seek(prefix); iterator.ValidForPrefix(prefix) && len(keys) < cap(keys); iterator.Next() {
				keys = append(keys, iterator.Item().KeyCopy(nil))
			}
			return nil
		}); err != nil {
			return fmt.Errorf("scan kvstore namespace=%q for delete: %w", namespace, err)
		}
		if len(keys) == 0 {
			return nil
		}
		if err := db.Update(func(txn *badger.Txn) error {
			for _, key := range keys {
				if err := txn.Delete(key); err != nil && !errors.Is(err, badger.ErrKeyNotFound) {
					return err
				}
			}
			return nil
		}); err != nil {
			return fmt.Errorf("delete kvstore namespace=%q: %w", namespace, err)
		}
		s.clearExpirationsWithPrefix(prefix)
	}
}

// PutString stores a string value permanently.
func (s *Store) PutString(namespace, key, value string) error {
	return s.Put(namespace, key, []byte(value))
}

// PutStringWithTTL stores a string value with Badger TTL expiry.
func (s *Store) PutStringWithTTL(namespace, key, value string, ttl time.Duration) error {
	return s.PutWithTTL(namespace, key, []byte(value), ttl)
}

// GetString returns a string value for namespace and key.
func (s *Store) GetString(namespace, key string) (string, bool, error) {
	value, found, err := s.Get(namespace, key)
	if err != nil || !found {
		return "", found, err
	}
	return string(value), true, nil
}

// PutJSON marshals and stores value permanently.
func (s *Store) PutJSON(namespace, key string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal kvstore json namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return s.Put(namespace, key, encoded)
}

// PutJSONWithTTL marshals and stores value with Badger TTL expiry.
func (s *Store) PutJSONWithTTL(namespace, key string, value any, ttl time.Duration) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal ttl kvstore json namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return s.PutWithTTL(namespace, key, encoded, ttl)
}

// GetJSON unmarshals a JSON value into target. Missing keys return found=false.
func (s *Store) GetJSON(namespace, key string, target any) (bool, error) {
	value, found, err := s.Get(namespace, key)
	if err != nil || !found {
		return found, err
	}
	if err := json.Unmarshal(value, target); err != nil {
		return true, fmt.Errorf("unmarshal kvstore json namespace=%q key=%q: %w", strings.TrimSpace(namespace), strings.TrimSpace(key), err)
	}
	return true, nil
}

func (s *Store) database() (*badger.DB, error) {
	if s == nil {
		return nil, fmt.Errorf("kvstore is nil")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed || s.db == nil {
		return nil, fmt.Errorf("kvstore is closed")
	}
	return s.db, nil
}

func (s *Store) setExpiration(encoded []byte, expiresAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.expirations == nil {
		s.expirations = map[string]time.Time{}
	}
	s.expirations[string(encoded)] = expiresAt
}

func (s *Store) clearExpiration(encoded []byte) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.expirations, string(encoded))
}

func (s *Store) clearExpirationsWithPrefix(prefix []byte) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.expirations {
		if strings.HasPrefix(key, string(prefix)) {
			delete(s.expirations, key)
		}
	}
}

func (s *Store) isExpired(encoded []byte) bool {
	if s == nil {
		return false
	}
	s.mu.RLock()
	expiresAt, ok := s.expirations[string(encoded)]
	s.mu.RUnlock()
	return ok && !time.Now().Before(expiresAt)
}

func encodeKey(namespace, key string) ([]byte, error) {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return nil, err
	}
	key, err = validatePart("key", key)
	if err != nil {
		return nil, err
	}
	return []byte(namespace + keySeparator + key), nil
}

func decodeKey(encoded []byte) (string, string, error) {
	parts := strings.SplitN(string(encoded), keySeparator, 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("decode kvstore key %q: missing separator", string(encoded))
	}
	return parts[0], parts[1], nil
}

func validatePart(name, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	if strings.Contains(value, keySeparator) {
		return "", fmt.Errorf("%s contains reserved separator", name)
	}
	return value, nil
}
