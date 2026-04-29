// Package oauth implements the OAuth 2.0 Authorization Code Flow with PKCE
// for authenticating LLM provider API access (e.g., Anthropic). It handles code
// verification, token exchange, and callback server lifecycle.
//
// # File layout
//
//   oauth.go  — Provider, Token structs; Initiate / ExchangeToken / VerifyCode: full PKCE flow
package oauth
