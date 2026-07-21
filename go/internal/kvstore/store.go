// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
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
	path        string
	shared      *sharedDB
}

type sharedDB struct {
	mu          sync.RWMutex
	db          *badger.DB
	expirations map[string]time.Time
	refs        int
}

var sharedRegistry = struct {
	sync.Mutex
	stores map[string]*sharedDB
}{stores: map[string]*sharedDB{}}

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
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve kvstore path: %w", err)
	}
	cleanPath = filepath.Clean(cleanPath)

	sharedRegistry.Lock()
	defer sharedRegistry.Unlock()
	if shared := sharedRegistry.stores[cleanPath]; shared != nil && shared.db != nil {
		shared.refs++
		return &Store{db: shared.db, expirations: shared.expirations, path: cleanPath, shared: shared}, nil
	}

	if err := os.MkdirAll(cleanPath, 0o755); err != nil {
		return nil, fmt.Errorf("create kvstore dir: %w", err)
	}
	opts := badger.DefaultOptions(cleanPath)
	opts.Logger = nil
	db, err := badger.Open(opts)
	if err != nil {
		return nil, fmt.Errorf("open badger kvstore: %w", err)
	}
	expirations := map[string]time.Time{}
	shared := &sharedDB{db: db, expirations: expirations, refs: 1}
	sharedRegistry.stores[cleanPath] = shared
	return &Store{db: db, expirations: expirations, path: cleanPath, shared: shared}, nil
}

// ProbeOpen verifies that a Badger store at path can be opened by a fresh
// independent opener. It intentionally bypasses the in-process shared registry
// so diagnostics can detect file locks held by another opener/process.
func ProbeOpen(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("kvstore path is required")
	}
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve kvstore path: %w", err)
	}
	cleanPath = filepath.Clean(cleanPath)
	if err := os.MkdirAll(cleanPath, 0o755); err != nil {
		return fmt.Errorf("create kvstore dir: %w", err)
	}
	opts := badger.DefaultOptions(cleanPath)
	opts.Logger = nil
	db, err := badger.Open(opts)
	if err != nil {
		return fmt.Errorf("open badger kvstore probe: %w", err)
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("close badger kvstore probe: %w", err)
	}
	return nil
}

// Close releases the underlying Badger database. It is safe to call more than once.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	if s.closed || s.db == nil {
		s.closed = true
		s.mu.Unlock()
		return nil
	}
	db := s.db
	path := s.path
	s.closed = true
	s.db = nil
	s.mu.Unlock()

	sharedRegistry.Lock()
	if path != "" {
		if shared := sharedRegistry.stores[path]; shared != nil && shared.db == db {
			shared.refs--
			if shared.refs > 0 {
				sharedRegistry.Unlock()
				return nil
			}
			delete(sharedRegistry.stores, path)
		}
	}
	sharedRegistry.Unlock()

	if err := db.Close(); err != nil {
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

// ListPrefix returns entries in namespace whose decoded key starts with keyPrefix.
func (s *Store) ListPrefix(namespace, keyPrefix string) ([]Entry, error) {
	namespace, err := validatePart("namespace", namespace)
	if err != nil {
		return nil, err
	}
	keyPrefix = strings.TrimSpace(keyPrefix)
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	encodedPrefix := []byte(namespace + keySeparator + keyPrefix)
	entries := []Entry{}
	if err := db.View(func(txn *badger.Txn) error {
		opts := badger.DefaultIteratorOptions
		opts.PrefetchValues = true
		iterator := txn.NewIterator(opts)
		defer iterator.Close()
		for iterator.Seek(encodedPrefix); iterator.ValidForPrefix(encodedPrefix); iterator.Next() {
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
		return nil, fmt.Errorf("list kvstore namespace=%q prefix=%q: %w", namespace, keyPrefix, err)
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
	if s == nil {
		return
	}
	if s.shared != nil {
		s.shared.mu.Lock()
		defer s.shared.mu.Unlock()
		if s.shared.expirations == nil {
			s.shared.expirations = map[string]time.Time{}
		}
		s.shared.expirations[string(encoded)] = expiresAt
		s.expirations = s.shared.expirations
		return
	}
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
	if s.shared != nil {
		s.shared.mu.Lock()
		defer s.shared.mu.Unlock()
		delete(s.shared.expirations, string(encoded))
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
	if s.shared != nil {
		s.shared.mu.Lock()
		defer s.shared.mu.Unlock()
		for key := range s.shared.expirations {
			if strings.HasPrefix(key, string(prefix)) {
				delete(s.shared.expirations, key)
			}
		}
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
	if s.shared != nil {
		s.shared.mu.RLock()
		expiresAt, ok := s.shared.expirations[string(encoded)]
		s.shared.mu.RUnlock()
		return ok && !time.Now().Before(expiresAt)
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
