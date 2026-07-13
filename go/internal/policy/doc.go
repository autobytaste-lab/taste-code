// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package policy implements the permission and safety enforcement engine for
// TasteCode. It classifies actions (bash, file read/write, git), evaluates them
// against configurable policies (enforce / audit / off), and provides recovery
// recipes for known failure modes.
//
// # File layout
//
//	engine.go            — Mode, Action enums; Engine: checks whether a given action is permitted under the active policy
//	recovery_recipes.go  — FailureScenario, RecoveryStep, EscalationPolicy: declarative recovery procedures for known failures
package policy
