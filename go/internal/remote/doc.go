// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package remote provides a proxy layer that forwards TasteCode API requests to
// a remote server (e.g., CCR upstream). It handles session token retrieval,
// proxy routing, and private-host bypass rules.
//
// # File layout
//
//	proxy.go             — RemoteProxy: HTTP forwarding with error tracking and status reporting
//	session_context.go   — DefaultRemoteBaseURL, NoProxyHosts, UpstreamProxyEnvKeys: remote config constants and proxy helpers
package remote
