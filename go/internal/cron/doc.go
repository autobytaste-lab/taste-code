// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package cron defines the data model and registry for scheduled recurring tasks.
// Each schedule carries a cron expression, prompt text, and next-run tracking so
// that the runtime can fire timed prompts without user interaction.
//
// # File layout
//
//	registry.go  — Schedule struct, CronRegistry with ticker-driven scheduling and handler dispatch
package cron
