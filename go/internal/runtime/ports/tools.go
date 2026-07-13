// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package ports

import "context"

// ToolExecutor is the outbound port used by the turn application service.
// Concrete built-in, MCP, plugin, and test adapters implement this interface.
type ToolExecutor interface {
	Execute(ctx context.Context, toolName string, input string) (string, error)
}
