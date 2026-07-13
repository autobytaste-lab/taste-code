// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package oauth implements the OAuth 2.0 Authorization Code Flow with PKCE
// for authenticating LLM provider API access (e.g., Anthropic). It handles code
// verification, token exchange, and callback server lifecycle.
//
// # File layout
//
//	oauth.go  — Provider, Token structs; Initiate / ExchangeToken / VerifyCode: full PKCE flow
package oauth
