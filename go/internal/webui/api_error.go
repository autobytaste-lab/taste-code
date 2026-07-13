// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"errors"
	"net/http"
	"strings"

	mcpproviderpkg "github.com/autobytaste-lab/tastecode-go/internal/mcpprovider"
)

type APIErrorResponse struct {
	Error   APIError          `json:"error"`
	Message string            `json:"message,omitempty"`
	Missing []string          `json:"missingFields,omitempty"`
	Meta    map[string]string `json:"meta,omitempty"`
}

type APIError struct {
	Code       string            `json:"code"`
	Message    string            `json:"message"`
	Detail     string            `json:"detail,omitempty"`
	Retryable  bool              `json:"retryable,omitempty"`
	Field      string            `json:"field,omitempty"`
	Stage      string            `json:"stage,omitempty"`
	Suggestion string            `json:"suggestion,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
}

// writeAPIError implements the write api error operation.
func writeAPIError(w http.ResponseWriter, status int, apiErr APIError) {
	apiErr = normalizeAPIError(apiErr)
	writeJSON(w, status, APIErrorResponse{Error: apiErr, Message: apiErr.Message})
}

// writeAPIErrorWithMissing implements the write api error with missing operation.
func writeAPIErrorWithMissing(w http.ResponseWriter, status int, apiErr APIError, response mcpProviderInstallTemplateResponse) {
	apiErr = normalizeAPIError(apiErr)
	response.Error = &apiErr
	response.Message = apiErr.Message
	writeJSON(w, status, response)
}

// normalizeAPIError implements the normalize api error operation.
func normalizeAPIError(apiErr APIError) APIError {
	apiErr.Code = strings.TrimSpace(apiErr.Code)
	apiErr.Message = strings.TrimSpace(apiErr.Message)
	apiErr.Detail = strings.TrimSpace(apiErr.Detail)
	apiErr.Field = strings.TrimSpace(apiErr.Field)
	apiErr.Stage = strings.TrimSpace(apiErr.Stage)
	apiErr.Suggestion = strings.TrimSpace(apiErr.Suggestion)
	if apiErr.Code == "" {
		apiErr.Code = "internal_error"
	}
	if apiErr.Message == "" {
		apiErr.Message = "Something went wrong."
	}
	return apiErr
}

// apiErrorFrom implements the api error from operation.
func apiErrorFrom(err error, fallbackCode, fallbackMessage string) APIError {
	if err == nil {
		return normalizeAPIError(APIError{Code: fallbackCode, Message: fallbackMessage})
	}
	var marketErr mcpproviderpkg.MarketplaceError
	if errors.As(err, &marketErr) {
		return normalizeAPIError(APIError{
			Code:       marketErr.Code,
			Message:    marketErr.Message,
			Detail:     marketErr.Detail,
			Retryable:  marketErr.Retryable,
			Field:      marketErr.Field,
			Stage:      marketErr.Stage,
			Suggestion: marketErr.Suggestion,
			Metadata:   marketErr.Metadata,
		})
	}
	var catalogErr mcpproviderpkg.CatalogError
	if errors.As(err, &catalogErr) {
		return normalizeAPIError(APIError{
			Code:       catalogErr.Code,
			Message:    catalogErr.Message,
			Detail:     catalogErr.Detail,
			Retryable:  catalogErr.Retryable,
			Field:      catalogErr.Field,
			Stage:      catalogErr.Stage,
			Suggestion: catalogErr.Suggestion,
			Metadata:   catalogErr.Metadata,
		})
	}
	return normalizeAPIError(APIError{Code: fallbackCode, Message: fallbackMessage, Detail: err.Error()})
}
