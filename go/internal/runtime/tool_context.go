// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import "context"

type toolContextKey string

const dangerouslyDisableSandboxContextKey toolContextKey = "dangerously_disable_sandbox"

// ContextWithDangerouslyDisableSandbox implements the context with dangerously disable sandbox
// operation.
func ContextWithDangerouslyDisableSandbox(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, dangerouslyDisableSandboxContextKey, true)
}

// DangerouslyDisableSandboxFromContext implements the dangerously disable sandbox from context
// operation.
func DangerouslyDisableSandboxFromContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	value, _ := ctx.Value(dangerouslyDisableSandboxContextKey).(bool)
	return value
}
