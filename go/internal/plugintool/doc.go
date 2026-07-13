// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package plugintool provides the small JSON-in/JSON-out command framework used
// by plugin direct-tool binaries.
//
// A plugin manifest's tools entry points at an executable. That executable can
// use Runner to decode stdin JSON, dispatch an action, locate its plugin root,
// redact errors, and emit a stable JSON response. This package is intentionally
// not the plugin manager and not the MCP coordinator; it is helper code for the
// process that a manifest-declared direct tool runs.
package plugintool
