// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package license

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPActivationClient is an ActivationClient that talks to a hosted licensing
// server over HTTPS. It is the production client; the local runtime constructs
// one when TASTECODE_LICENSE_SERVER_URL is set and falls back to
// NoopActivationClient otherwise.
//
// All requests carry the device's public-key thumbprint so the server can bind
// the issued license to this device. The device PRIVATE key never leaves the
// process — it is used only to verify the returned token locally.
type HTTPActivationClient struct {
	baseURL string
	http    *http.Client
	// userAgent identifies the client to the server for diagnostics.
	userAgent string
	// timeout caps each request. Defaults to 15s.
	timeout time.Duration
}

// HTTPActivationClientOption configures NewHTTPActivationClient.
type HTTPActivationClientOption func(*HTTPActivationClient)

// WithHTTPClient overrides the default http.Client (e.g. to add TLS pinning).
func WithHTTPClient(c *http.Client) HTTPActivationClientOption {
	return func(h *HTTPActivationClient) { h.http = c }
}

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) HTTPActivationClientOption {
	return func(h *HTTPActivationClient) { h.userAgent = ua }
}

// WithTimeout sets the per-request timeout.
func WithTimeout(d time.Duration) HTTPActivationClientOption {
	return func(h *HTTPActivationClient) { h.timeout = d }
}

// NewHTTPActivationClient returns a client targeting baseURL (e.g.
// "https://license.tastecode.com"). baseURL is normalized to have no trailing
// slash. Returns an error if baseURL is not an absolute https (or http for
// local dev) URL.
func NewHTTPActivationClient(baseURL string, opts ...HTTPActivationClientOption) (*HTTPActivationClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, errors.New("license: empty base URL")
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("license: parse base URL: %w", err)
	}
	if !u.IsAbs() {
		return nil, errors.New("license: base URL must be absolute")
	}
	// http (non-TLS) is permitted only for loopback dev/test targets. Use
	// Hostname() so a port suffix (e.g. 127.0.0.1:8790) does not defeat the
	// check — comparing u.Host directly would reject "127.0.0.1:8790".
	if u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
		return nil, fmt.Errorf("license: base URL must be https (got %q); http is only allowed for loopback dev", u.Scheme)
	}
	c := &HTTPActivationClient{
		baseURL:   baseURL,
		http:      &http.Client{Timeout: 15 * time.Second},
		userAgent: "TasteCode-License-Client/1.0",
		timeout:   15 * time.Second,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// Activate implements ActivationClient.
func (c *HTTPActivationClient) Activate(ctx context.Context, req ActivationRequest) (ActivationResponse, error) {
	var resp ActivationResponse
	if err := c.do(ctx, http.MethodPost, "/v1/licenses/activate", req, &resp); err != nil {
		return ActivationResponse{}, err
	}
	return resp, nil
}

// Refresh implements ActivationClient.
func (c *HTTPActivationClient) Refresh(ctx context.Context, req RefreshRequest) (ActivationResponse, error) {
	var resp ActivationResponse
	if err := c.do(ctx, http.MethodPost, "/v1/licenses/refresh", req, &resp); err != nil {
		return ActivationResponse{}, err
	}
	return resp, nil
}

// Deactivate implements ActivationClient.
func (c *HTTPActivationClient) Deactivate(ctx context.Context, req DeactivateRequest) error {
	return c.do(ctx, http.MethodPost, "/v1/licenses/deactivate", req, nil)
}

// do performs a JSON request and decodes the JSON response (if any) into out.
// A non-2xx response is returned as a serverError with the server's message.
func (c *HTTPActivationClient) do(ctx context.Context, method, path string, body any, out any) error {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	var bodyReader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("license: marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(buf)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("license: build request: %w", err)
	}
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	httpReq.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		httpReq.Header.Set("User-Agent", c.userAgent)
	}

	resp, err := c.http.Do(httpReq)
	if err != nil {
		// Wrap network errors so the manager can surface "server unreachable"
		// distinctly from "server rejected the request".
		return fmt.Errorf("%w: %v", errLicenseServerUnreachableClient, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var serr struct {
			Error  string `json:"error"`
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&serr)
		msg := strings.TrimSpace(serr.Error)
		if msg == "" {
			msg = fmt.Sprintf("licensing server returned %d", resp.StatusCode)
		}
		return &serverError{status: resp.StatusCode, message: msg, reason: serr.Reason}
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("license: decode response: %w", err)
		}
	}
	return nil
}

// errLicenseServerUnreachableClient marks transport-layer failures. It is the
// client-side counterpart to webui.errLicenseServerUnreachable; both signal
// "the server could not be reached" as opposed to "the server rejected us".
var errLicenseServerUnreachableClient = errors.New("license: licensing server unreachable")

// isLoopbackHost reports whether host is a loopback address (127.0.0.1,
// localhost, ::1, or an IPv6 loopback). Used to permit http (non-TLS) only
// for local dev/test servers.
func isLoopbackHost(host string) bool {
	switch strings.TrimSpace(host) {
	case "", "127.0.0.1", "localhost", "::1", "[::1]":
		return strings.TrimSpace(host) != ""
	}
	return false
}

// IsServerUnreachable reports whether err is a transport-layer failure to
// reach the licensing server.
func IsServerUnreachable(err error) bool {
	return errors.Is(err, errLicenseServerUnreachableClient)
}

// serverError carries a non-2xx response from the licensing server.
type serverError struct {
	status  int
	message string
	reason  string
}

func (e *serverError) Error() string {
	if e.reason != "" {
		return fmt.Sprintf("license: server %d: %s (%s)", e.status, e.message, e.reason)
	}
	return fmt.Sprintf("license: server %d: %s", e.status, e.message)
}

// Status returns the HTTP status code from the server response.
func (e *serverError) Status() int { return e.status }

// Compile-time check.
var _ ActivationClient = (*HTTPActivationClient)(nil)
