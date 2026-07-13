// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtimestore

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
)

// PutValue creates or replaces a scoped runtime value.
func (s *Store) PutValue(scope, key, value string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("runtime sqlite store is nil")
	}
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" {
		return fmt.Errorf("scope and key are required")
	}
	if s.kv != nil {
		if err := s.kv.PutString(s.kvNamespace, RuntimeValueKey(scope, key), value); err != nil {
			return fmt.Errorf("put runtime value in badger: %w", err)
		}
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(`INSERT INTO runtime_values(scope, key, value, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(scope, key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, scope, key, value, now)
	return err
}

// GetValue returns a scoped runtime value when it exists.
func (s *Store) GetValue(scope, key string) (string, bool, error) {
	if s == nil || s.db == nil {
		return "", false, fmt.Errorf("runtime sqlite store is nil")
	}
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" {
		return "", false, fmt.Errorf("scope and key are required")
	}
	if s.kv != nil {
		value, found, err := s.kv.GetString(s.kvNamespace, RuntimeValueKey(scope, key))
		if err != nil {
			return "", false, fmt.Errorf("get runtime value from badger: %w", err)
		}
		if found {
			return value, true, nil
		}
		markerFound, err := s.RuntimeValuesMigrationMarked()
		if err != nil {
			return "", false, err
		}
		if !markerFound {
			if _, err := s.MigrateRuntimeValuesToBadger(); err != nil {
				return "", false, err
			}
			value, found, err = s.kv.GetString(s.kvNamespace, RuntimeValueKey(scope, key))
			if err != nil {
				return "", false, fmt.Errorf("get migrated runtime value from badger: %w", err)
			}
			return value, found, nil
		}
		return "", false, nil
	}
	return s.getSQLiteValue(scope, key)
}

// DeleteValue removes a scoped runtime value.
func (s *Store) DeleteValue(scope, key string) error {
	if s == nil || s.db == nil {
		return fmt.Errorf("runtime sqlite store is nil")
	}
	scope = strings.TrimSpace(scope)
	key = strings.TrimSpace(key)
	if scope == "" || key == "" {
		return fmt.Errorf("scope and key are required")
	}
	if s.kv != nil {
		if err := s.kv.Delete(s.kvNamespace, RuntimeValueKey(scope, key)); err != nil {
			return fmt.Errorf("delete runtime value from badger: %w", err)
		}
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM runtime_values WHERE scope = ? AND key = ?`, scope, key)
	return err
}

// CountLegacyRuntimeValues returns the number of legacy SQLite runtime_values rows.
func (s *Store) CountLegacyRuntimeValues() (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("runtime sqlite store is nil")
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM runtime_values`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// CountBadgerRuntimeValues returns the number of runtime values stored in Badger.
func (s *Store) CountBadgerRuntimeValues() (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("runtime sqlite store is nil")
	}
	return s.CountBadgerEntries(s.kvNamespace, "")
}

// MigrateRuntimeValuesToBadger copies all legacy SQLite runtime_values rows
// into the configured Badger namespace. The SQLite table remains intact.
func (s *Store) MigrateRuntimeValuesToBadger() (int, error) {
	if s == nil || s.db == nil {
		return 0, fmt.Errorf("runtime sqlite store is nil")
	}
	if s.kv == nil {
		return 0, fmt.Errorf("runtime badger kv store is unavailable")
	}
	rows, err := s.db.Query(`SELECT scope, key, value FROM runtime_values ORDER BY scope, key`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	migrated := 0
	for rows.Next() {
		var scope, key, value string
		if err := rows.Scan(&scope, &key, &value); err != nil {
			return migrated, err
		}
		runtimeKey, err := kvstore.EncodeCompositeKey(scope, key)
		if err != nil {
			return migrated, fmt.Errorf("encode runtime value key scope=%q key=%q: %w", scope, key, err)
		}
		if err := s.kv.PutString(s.kvNamespace, runtimeKey, value); err != nil {
			return migrated, fmt.Errorf("migrate runtime value scope=%q key=%q: %w", scope, key, err)
		}
		migrated++
	}
	if err := rows.Err(); err != nil {
		return migrated, err
	}
	if err := s.writeRuntimeValuesMigrationMarker(migrated); err != nil {
		return migrated, err
	}
	return migrated, nil
}

func (s *Store) getSQLiteValue(scope, key string) (string, bool, error) {
	var value string
	err := s.db.QueryRow(`SELECT value FROM runtime_values WHERE scope = ? AND key = ?`, scope, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}
