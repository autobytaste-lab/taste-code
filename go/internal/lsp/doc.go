// Package lsp provides a minimal Language Server Protocol client for requesting
// diagnostics, hover info, definitions, and references from an LSP server via stdio.
// It is used by the runtime to enrich tool responses with IDE-level code intelligence.
//
// # File layout
//
//   client.go  — LspAction enum, Client: launches a language-server subprocess and sends JSON-RPC requests
package lsp
