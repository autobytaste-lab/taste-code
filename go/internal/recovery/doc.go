// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package recovery defines the data model for structured recovery procedures.
// Recipes describe trigger conditions (error patterns, retry limits) and step-by-
// step remediation actions that the runtime can execute automatically when failures occur.
//
// # File layout
//
//	recipes.go  — Recipe, TriggerCondition, RecoveryStep: declarative recovery definitions with JSON persistence
package recovery
