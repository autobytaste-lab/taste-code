// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tailnet

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	tailscale "tailscale.com/client/tailscale/v2"
)

type AdminError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status,omitempty"`
	Err     error  `json:"-"`
}

// AdminError.Error returns the error message for this error value.
func (e *AdminError) Error() string {
	if e == nil {
		return ""
	}
	if e.Status > 0 {
		return fmt.Sprintf("%s (%d)", e.Message, e.Status)
	}
	return e.Message
}

// AdminError.Unwrap exposes the wrapped error for standard errors.Unwrap handling.
func (e *AdminError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// SafeAdminErrorMessage implements the safe admin error message operation.
func SafeAdminErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return adminErrorFrom(err).Message
}

// AdminErrorHTTPStatus implements the admin error http status operation.
func AdminErrorHTTPStatus(err error) int {
	if err == nil {
		return http.StatusOK
	}
	status := adminErrorFrom(err).Status
	if status == 0 {
		return http.StatusBadGateway
	}
	return status
}

// normalizeAdminError implements the normalize admin error operation.
func normalizeAdminError(err error) error {
	if err == nil {
		return nil
	}
	return adminErrorFrom(err)
}

// adminUnavailableError implements the admin unavailable error operation.
func adminUnavailableError(message string) error {
	return &AdminError{Code: "admin_unavailable", Message: message, Status: http.StatusServiceUnavailable}
}

// adminValidationError implements the admin validation error operation.
func adminValidationError(message string) error {
	return &AdminError{Code: "validation_error", Message: message, Status: http.StatusBadRequest}
}

// adminPreconditionError implements the admin precondition error operation.
func adminPreconditionError(code string, message string) error {
	return &AdminError{Code: code, Message: message, Status: http.StatusPreconditionRequired}
}

// adminErrorFrom implements the admin error from operation.
func adminErrorFrom(err error) *AdminError {
	if err == nil {
		return nil
	}
	var adminErr *AdminError
	if errors.As(err, &adminErr) {
		out := *adminErr
		out.Message = redactTailnetSecrets(out.Message)
		out.Err = nil
		return &out
	}
	if errors.Is(err, context.Canceled) {
		return &AdminError{Code: "request_canceled", Message: "tailscale admin request was canceled", Status: 499}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &AdminError{Code: "request_timeout", Message: "tailscale admin request timed out", Status: http.StatusGatewayTimeout}
	}
	var apiErr tailscale.APIError
	if errors.As(err, &apiErr) {
		message := strings.TrimSpace(apiErr.Message)
		if message == "" {
			message = "tailscale API request failed"
		}
		return &AdminError{
			Code:    adminErrorCodeForStatus(apiErr.Status),
			Message: redactTailnetSecrets(message),
			Status:  apiErr.Status,
			Err:     err,
		}
	}
	message := strings.TrimSpace(err.Error())
	if message == "" {
		message = "tailscale admin request failed"
	}
	return &AdminError{
		Code:    "admin_error",
		Message: redactTailnetSecrets(message),
		Status:  http.StatusBadGateway,
		Err:     err,
	}
}

// adminErrorCodeForStatus implements the admin error code for status operation.
func adminErrorCodeForStatus(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "auth_failed"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusPreconditionFailed:
		return "stale_policy_etag"
	case http.StatusTooManyRequests:
		return "rate_limited"
	default:
		if status >= http.StatusInternalServerError {
			return "tailscale_unavailable"
		}
		return "api_error"
	}
}

var tailnetSecretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`tskey-[A-Za-z0-9_-]+`),
	regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._~+/=-]+`),
	regexp.MustCompile(`(?i)Basic\s+[A-Za-z0-9._~+/=-]+`),
}

// redactTailnetSecrets implements the redact tailnet secrets operation.
func redactTailnetSecrets(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return text
	}
	replacements := []string{
		"tskey-[redacted]",
		"Bearer [redacted]",
		"Basic [redacted]",
	}
	for i, pattern := range tailnetSecretPatterns {
		text = pattern.ReplaceAllString(text, replacements[i])
	}
	return text
}
