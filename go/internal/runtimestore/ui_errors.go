// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtimestore

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// UIErrorRecord is a persisted UI error captured by the runtime bridge.
type UIErrorRecord struct {
	ID        string
	Kind      string
	Message   string
	Stack     string
	Library   string
	Context   string
	ChatID    string
	Route     string
	UserAgent string
	Timestamp string
}

// InsertUIError persists one UI error.
func (s *Store) InsertUIError(record UIErrorRecord) (UIErrorRecord, error) {
	if s == nil || s.db == nil {
		return UIErrorRecord{}, fmt.Errorf("runtime sqlite store is nil")
	}
	if strings.TrimSpace(record.Message) == "" {
		return UIErrorRecord{}, fmt.Errorf("message is required")
	}
	if strings.TrimSpace(record.Timestamp) == "" {
		record.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	result, err := s.db.Exec(`INSERT INTO ui_errors(kind, message, stack, library, context, chat_id, route, user_agent, timestamp)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.Kind,
		record.Message,
		record.Stack,
		record.Library,
		record.Context,
		record.ChatID,
		record.Route,
		record.UserAgent,
		record.Timestamp,
	)
	if err != nil {
		return UIErrorRecord{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return UIErrorRecord{}, err
	}
	record.ID = fmt.Sprintf("ui-error-%d", id)
	return record, nil
}

// ListUIErrors lists the most recent UI errors in insertion order.
func (s *Store) ListUIErrors(limit int) ([]UIErrorRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("runtime sqlite store is nil")
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, kind, message, stack, library, context, chat_id, route, user_agent, timestamp
FROM ui_errors ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := []UIErrorRecord{}
	for rows.Next() {
		var rowID int64
		var record UIErrorRecord
		if err := rows.Scan(&rowID, &record.Kind, &record.Message, &record.Stack, &record.Library, &record.Context, &record.ChatID, &record.Route, &record.UserAgent, &record.Timestamp); err != nil {
			return nil, err
		}
		record.ID = fmt.Sprintf("ui-error-%d", rowID)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for left, right := 0, len(records)-1; left < right; left, right = left+1, right-1 {
		records[left], records[right] = records[right], records[left]
	}
	return records, nil
}

// DrainUIErrors atomically returns and deletes the oldest UI errors.
func (s *Store) DrainUIErrors(limit int) ([]UIErrorRecord, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("runtime sqlite store is nil")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	records, ids, err := selectUIErrorsForDrain(tx, limit)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`DELETE FROM ui_errors WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return records, nil
}

func selectUIErrorsForDrain(tx *sql.Tx, limit int) ([]UIErrorRecord, []int64, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := tx.Query(`SELECT id, kind, message, stack, library, context, chat_id, route, user_agent, timestamp
FROM ui_errors ORDER BY id ASC LIMIT ?`, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	records := []UIErrorRecord{}
	ids := []int64{}
	for rows.Next() {
		var rowID int64
		var record UIErrorRecord
		if err := rows.Scan(&rowID, &record.Kind, &record.Message, &record.Stack, &record.Library, &record.Context, &record.ChatID, &record.Route, &record.UserAgent, &record.Timestamp); err != nil {
			return nil, nil, err
		}
		record.ID = fmt.Sprintf("ui-error-%d", rowID)
		records = append(records, record)
		ids = append(ids, rowID)
	}
	return records, ids, rows.Err()
}
