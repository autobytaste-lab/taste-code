// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package ports

// OperationalLogger is the outbound observability port used by the runtime.
// Adapters may write to files, structured logging systems, or test spies.
type OperationalLogger interface {
	Info(msg string, args ...any)
	Debug(msg string, args ...any)
	Error(msg string, err error, args ...any)
}
