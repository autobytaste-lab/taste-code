// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// OAuthConfig and login flow helpers used at runtime bootstrap to initiate OAuth PKCE authentication with configured providers when API keys are not set via environment variables.
package runtime

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OAuthConfig holds the configuration needed for an OAuth flow.
type OAuthConfig struct {
	ClientID          string   `json:"clientId"`
	AuthorizeURL      string   `json:"authorizeUrl"`
	TokenURL          string   `json:"tokenUrl"`
	CallbackPort      *uint16  `json:"callbackPort,omitempty"`
	ManualRedirectURL *string  `json:"manualRedirectUrl,omitempty"`
	Scopes            []string `json:"scopes"`
}

// OAuthTokenSet is a persisted OAuth access token bundle.
type OAuthTokenSet struct {
	AccessToken  string   `json:"accessToken"`
	RefreshToken *string  `json:"refreshToken,omitempty"`
	ExpiresAt    *uint64  `json:"expiresAt,omitempty"`
	Scopes       []string `json:"scopes"`
}

// PkceChallengeMethod is the challenge algorithm used in PKCE.
type PkceChallengeMethod int

const (
	PkceS256 PkceChallengeMethod = iota
)

// PkceChallengeMethod.String returns the string representation used for display and logging.
func (m PkceChallengeMethod) String() string {
	switch m {
	case PkceS256:
		return "S256"
	default:
		return "S256"
	}
}

// PkceCodePair holds a PKCE verifier/challenge pair.
type PkceCodePair struct {
	Verifier        string              `json:"verifier"`
	Challenge       string              `json:"challenge"`
	ChallengeMethod PkceChallengeMethod `json:"challengeMethod"`
}

// OAuthAuthorizationRequest holds parameters for building an authorization URL.
type OAuthAuthorizationRequest struct {
	AuthorizeURL        string              `json:"authorizeUrl"`
	ClientID            string              `json:"clientId"`
	RedirectURI         string              `json:"redirectUri"`
	Scopes              []string            `json:"scopes"`
	State               string              `json:"state"`
	CodeChallenge       string              `json:"codeChallenge"`
	CodeChallengeMethod PkceChallengeMethod `json:"codeChallengeMethod"`
	ExtraParams         map[string]string   `json:"extraParams,omitempty"`
}

// OAuthTokenExchangeRequest holds the body for exchanging an authorization code.
type OAuthTokenExchangeRequest struct {
	GrantType    string `json:"grantType"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirectUri"`
	ClientID     string `json:"clientId"`
	CodeVerifier string `json:"codeVerifier"`
	State        string `json:"state"`
}

// OAuthRefreshRequest holds the body for refreshing an existing token.
type OAuthRefreshRequest struct {
	GrantType    string   `json:"grantType"`
	RefreshToken string   `json:"refreshToken"`
	ClientID     string   `json:"clientId"`
	Scopes       []string `json:"scopes"`
}

// OAuthCallbackParams are parsed query parameters from the callback endpoint.
type OAuthCallbackParams struct {
	Code             *string `json:"code,omitempty"`
	State            *string `json:"state,omitempty"`
	Error            *string `json:"error,omitempty"`
	ErrorDescription *string `json:"errorDescription,omitempty"`
}

// FromConfig builds an OAuthAuthorizationRequest from config.
func (r *OAuthAuthorizationRequest) FromConfig(
	config *OAuthConfig,
	redirectURI, state string,
	pkce *PkceCodePair,
) {
	r.AuthorizeURL = config.AuthorizeURL
	r.ClientID = config.ClientID
	r.RedirectURI = redirectURI
	r.Scopes = append([]string{}, config.Scopes...)
	r.State = state
	r.CodeChallenge = pkce.Challenge
	r.CodeChallengeMethod = pkce.ChallengeMethod
	if r.ExtraParams == nil {
		r.ExtraParams = make(map[string]string)
	}
}

// WithExtraParam adds an extra query parameter.
func (r *OAuthAuthorizationRequest) WithExtraParam(key, value string) *OAuthAuthorizationRequest {
	r.ExtraParams[key] = value
	return r
}

// BuildURL builds the full authorization URL with all parameters.
func (r *OAuthAuthorizationRequest) BuildURL() string {
	params := []struct{ key, value string }{
		{"response_type", "code"},
		{"client_id", r.ClientID},
		{"redirect_uri", r.RedirectURI},
		{"scope", strings.Join(r.Scopes, " ")},
		{"state", r.State},
		{"code_challenge", r.CodeChallenge},
		{"code_challenge_method", r.CodeChallengeMethod.String()},
	}

	for k, v := range r.ExtraParams {
		params = append(params, struct{ key, value string }{k, v})
	}

	pairs := make([]string, 0, len(params))
	for _, p := range params {
		pairs = append(pairs, fmt.Sprintf("%s=%s", percentEncode(p.key), percentEncode(p.value)))
	}

	sep := "?"
	if strings.Contains(r.AuthorizeURL, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%s%s", r.AuthorizeURL, sep, strings.Join(pairs, "&"))
}

// FromConfig builds an OAuthTokenExchangeRequest from config.
func (r *OAuthTokenExchangeRequest) FromConfig(
	config *OAuthConfig,
	code, state, verifier, redirectURI string,
) {
	r.GrantType = "authorization_code"
	r.Code = code
	r.RedirectURI = redirectURI
	r.ClientID = config.ClientID
	r.CodeVerifier = verifier
	r.State = state
}

// FormParams returns the form parameters for the token exchange.
func (r *OAuthTokenExchangeRequest) FormParams() map[string]string {
	return map[string]string{
		"grant_type":    r.GrantType,
		"code":          r.Code,
		"redirect_uri":  r.RedirectURI,
		"client_id":     r.ClientID,
		"code_verifier": r.CodeVerifier,
		"state":         r.State,
	}
}

// FromConfig builds an OAuthRefreshRequest from config.
func (r *OAuthRefreshRequest) FromConfig(
	config *OAuthConfig,
	refreshToken string,
	scopes []string,
) {
	r.GrantType = "refresh_token"
	r.RefreshToken = refreshToken
	r.ClientID = config.ClientID
	if scopes != nil {
		r.Scopes = append([]string{}, scopes...)
	} else {
		r.Scopes = append([]string{}, config.Scopes...)
	}
}

// FormParams returns the form parameters for the token refresh.
func (r *OAuthRefreshRequest) FormParams() map[string]string {
	return map[string]string{
		"grant_type":    r.GrantType,
		"refresh_token": r.RefreshToken,
		"client_id":     r.ClientID,
		"scope":         strings.Join(r.Scopes, " "),
	}
}

// GeneratePkcePair generates a PKCE verifier/challenge pair.
func generatePkcePair() (*PkceCodePair, error) {
	verifier, err := generateRandomToken(32)
	if err != nil {
		return nil, err
	}
	challenge := codeChallengeS256(verifier)
	return &PkceCodePair{
		Verifier:        verifier,
		Challenge:       challenge,
		ChallengeMethod: PkceS256,
	}, nil
}

// GenerateState generates a random OAuth state token.
func generateState() (string, error) {
	return generateRandomToken(32)
}

// codeChallengeS256 computes the S256 code challenge from a verifier.
func codeChallengeS256(verifier string) string {
	hash := sha256.Sum256([]byte(verifier))
	return base64URLEncode(hash[:])
}

// loopbackRedirectURI returns the redirect URI for a local callback.
func loopbackRedirectURI(port uint16) string {
	return fmt.Sprintf("http://localhost:%d/callback", port)
}

// credentialsPath returns the path to the credentials file.
func credentialsPath() (string, error) {
	home, err := credentialsHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "credentials.json"), nil
}

// loadOAuthCredentials loads persisted OAuth credentials.
func loadOAuthCredentials() (*OAuthTokenSet, error) {
	path, err := credentialsPath()
	if err != nil {
		return nil, err
	}
	root, err := readCredentialsRoot(path)
	if err != nil {
		return nil, err
	}
	oauthRaw, ok := root["oauth"]
	if !ok || oauthRaw == nil {
		return nil, nil
	}

	// Decode.
	data, err := json.Marshal(oauthRaw)
	if err != nil {
		return nil, fmt.Errorf("invalid oauth data: %w", err)
	}
	var stored storedOAuthCredentials
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("invalid oauth data: %w", err)
	}
	return stored.toTokenSet(), nil
}

// saveOAuthCredentials persists OAuth credentials.
func saveOAuthCredentials(tokenSet *OAuthTokenSet) error {
	path, err := credentialsPath()
	if err != nil {
		return err
	}
	root, err := readCredentialsRoot(path)
	if err != nil {
		return err
	}
	stored := storedOAuthCredentials{
		AccessToken:  tokenSet.AccessToken,
		RefreshToken: tokenSet.RefreshToken,
		ExpiresAt:    tokenSet.ExpiresAt,
		Scopes:       append([]string{}, tokenSet.Scopes...),
	}
	root["oauth"] = stored
	return writeCredentialsRoot(path, root)
}

// clearOAuthCredentials removes OAuth credentials.
func clearOAuthCredentials() error {
	path, err := credentialsPath()
	if err != nil {
		return err
	}
	root, err := readCredentialsRoot(path)
	if err != nil {
		return err
	}
	delete(root, "oauth")
	return writeCredentialsRoot(path, root)
}

// parseOAuthCallbackRequestTarget parses the full request target.
func parseOAuthCallbackRequestTarget(target string) (*OAuthCallbackParams, error) {
	path := target
	query := ""
	if idx := strings.Index(target, "?"); idx != -1 {
		path = target[:idx]
		query = target[idx+1:]
	}
	if path != "/callback" {
		return nil, fmt.Errorf("unexpected callback path: %s", path)
	}
	return parseOAuthCallbackQuery(query)
}

// parseOAuthCallbackQuery parses query parameters from the callback.
func parseOAuthCallbackQuery(query string) (*OAuthCallbackParams, error) {
	params := make(map[string]string)
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		key := pair
		value := ""
		if idx := strings.Index(pair, "="); idx != -1 {
			key = pair[:idx]
			value = pair[idx+1:]
		}
		dk, err := percentDecode(key)
		if err != nil {
			return nil, err
		}
		dv, err := percentDecode(value)
		if err != nil {
			return nil, err
		}
		params[dk] = dv
	}

	result := &OAuthCallbackParams{}
	if code, ok := params["code"]; ok {
		result.Code = &code
	}
	if state, ok := params["state"]; ok {
		result.State = &state
	}
	if errVal, ok := params["error"]; ok {
		result.Error = &errVal
	}
	if desc, ok := params["error_description"]; ok {
		result.ErrorDescription = &desc
	}
	return result, nil
}

// --- Internal types ---

type storedOAuthCredentials struct {
	AccessToken  string   `json:"accessToken"`
	RefreshToken *string  `json:"refreshToken,omitempty"`
	ExpiresAt    *uint64  `json:"expiresAt,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
}

// storedOAuthCredentials.toTokenSet implements the to token set operation for the
// storedOAuthCredentials receiver.
func (s *storedOAuthCredentials) toTokenSet() *OAuthTokenSet {
	return &OAuthTokenSet{
		AccessToken:  s.AccessToken,
		RefreshToken: s.RefreshToken,
		ExpiresAt:    s.ExpiresAt,
		Scopes:       append([]string{}, s.Scopes...),
	}
}

// generateRandomToken implements the generate random token operation.
func generateRandomToken(bytes int) (string, error) {
	urandom, err := os.Open("/dev/urandom")
	if err != nil {
		return "", err
	}
	defer urandom.Close()

	buffer := make([]byte, bytes)
	_, err = urandom.Read(buffer)
	if err != nil {
		return "", err
	}
	return base64URLEncode(buffer), nil
}

// credentialsHomeDir implements the credentials home dir operation.
func credentialsHomeDir() (string, error) {
	if path := os.Getenv("CLAW_CONFIG_HOME"); path != "" {
		return path, nil
	}
	home := os.Getenv("HOME")
	if home == "" {
		home = os.Getenv("USERPROFILE")
	}
	if home == "" {
		return "", errors.New("HOME is not set (on Windows, set USERPROFILE or HOME, or use CLAW_CONFIG_HOME)")
	}
	return filepath.Join(home, ".tastecode"), nil
}

// readCredentialsRoot implements the read credentials root operation.
func readCredentialsRoot(path string) (map[string]interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return make(map[string]interface{}), nil
		}
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return make(map[string]interface{}), nil
	}
	var root map[string]interface{}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("credentials file must contain a JSON object: %w", err)
	}
	return root, nil
}

// writeCredentialsRoot implements the write credentials root operation.
func writeCredentialsRoot(path string, root map[string]interface{}) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return fmt.Errorf("invalid credentials data: %w", err)
	}

	tempPath := path + ".tmp"
	if err := os.WriteFile(tempPath, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

// base64URLEncode implements the base 64 url encode operation.
func base64URLEncode(bytes []byte) string {
	const table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	var output strings.Builder
	for i := 0; i+3 <= len(bytes); i += 3 {
		block := uint32(bytes[i])<<16 | uint32(bytes[i+1])<<8 | uint32(bytes[i+2])
		output.WriteByte(table[(block>>18)&0x3F])
		output.WriteByte(table[(block>>12)&0x3F])
		output.WriteByte(table[(block>>6)&0x3F])
		output.WriteByte(table[block&0x3F])
	}
	remaining := len(bytes) % 3
	switch remaining {
	case 1:
		block := uint32(bytes[len(bytes)-1]) << 16
		output.WriteByte(table[(block>>18)&0x3F])
		output.WriteByte(table[(block>>12)&0x3F])
	case 2:
		last := len(bytes) - 2
		block := uint32(bytes[last])<<16 | uint32(bytes[last+1])<<8
		output.WriteByte(table[(block>>18)&0x3F])
		output.WriteByte(table[(block>>12)&0x3F])
		output.WriteByte(table[(block>>6)&0x3F])
	}
	return output.String()
}

// percentEncode implements the percent encode operation.
func percentEncode(value string) string {
	var encoded strings.Builder
	for i := 0; i < len(value); i++ {
		b := value[i]
		switch {
		case b >= 'A' && b <= 'Z',
			b >= 'a' && b <= 'z',
			b >= '0' && b <= '9',
			b == '-', b == '_', b == '.', b == '~':
			encoded.WriteByte(b)
		default:
			fmt.Fprintf(&encoded, "%02X", b)
		}
	}
	return encoded.String()
}

// percentDecode implements the percent decode operation.
func percentDecode(value string) (string, error) {
	decoded := make([]byte, 0, len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '%' && i+2 < len(value) {
			hi := decodeHexByte(value[i+1])
			lo := decodeHexByte(value[i+2])
			if hi == -1 || lo == -1 {
				return "", fmt.Errorf("invalid percent byte: %c%c", value[i+1], value[i+2])
			}
			decoded = append(decoded, byte((hi<<4)|lo))
			i += 2
		} else if value[i] == '+' {
			decoded = append(decoded, ' ')
		} else {
			decoded = append(decoded, value[i])
		}
	}
	return string(decoded), nil
}

// decodeHexByte implements the decode hex byte operation.
func decodeHexByte(b byte) int8 {
	switch {
	case b >= '0' && b <= '9':
		return int8(b - '0')
	case b >= 'a' && b <= 'f':
		return int8(b - 'a' + 10)
	case b >= 'A' && b <= 'F':
		return int8(b - 'A' + 10)
	default:
		return -1
	}
}
