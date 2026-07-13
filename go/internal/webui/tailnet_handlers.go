// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	tailnetpkg "github.com/autobytaste-lab/tastecode-go/internal/tailnet"
)

// Server.handleTailnetStatus implements the handle tailnet status operation for the Server receiver.
func (s *Server) handleTailnetStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	status := tailnetpkg.DisabledStatus()
	if s.cfg.TailnetStatus != nil {
		status = s.cfg.TailnetStatus()
	}
	writeJSON(w, http.StatusOK, status)
}

// Server.handleTailnetDevices implements the handle tailnet devices operation for the Server receiver.
func (s *Server) handleTailnetDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	devices, err := admin.ListDeviceViews(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

// Server.handleTailnetDevice implements the handle tailnet device operation for the Server receiver.
func (s *Server) handleTailnetDevice(w http.ResponseWriter, r *http.Request) {
	parts := splitTailnetPath(strings.TrimPrefix(r.URL.Path, "/api/tailscale/devices/"))
	if len(parts) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "device ID is required"})
		return
	}
	deviceID := parts[0]
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			admin, ok := s.tailnetAdminOrUnavailable(w)
			if !ok {
				return
			}
			device, err := admin.GetDeviceView(r.Context(), deviceID)
			if err != nil {
				writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
				return
			}
			writeJSON(w, http.StatusOK, device)
		case http.MethodDelete:
			s.handleTailnetDeleteDevice(w, r, deviceID)
		default:
			methodNotAllowed(w, http.MethodGet+", "+http.MethodDelete)
		}
		return
	}
	if len(parts) != 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tailscale device action not found"})
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		methodNotAllowed(w, http.MethodPost+", "+http.MethodPut)
		return
	}
	switch parts[1] {
	case "authorized":
		s.handleTailnetSetDeviceAuthorized(w, r, deviceID)
	case "name":
		s.handleTailnetRenameDevice(w, r, deviceID)
	case "tags":
		s.handleTailnetSetDeviceTags(w, r, deviceID)
	case "key":
		s.handleTailnetSetDeviceKey(w, r, deviceID)
	case "routes":
		s.handleTailnetSetDeviceRoutes(w, r, deviceID)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tailscale device action not found"})
	}
}

// Server.handleTailnetSetDeviceAuthorized implements the handle tailnet set device authorized
// operation for the Server receiver.
func (s *Server) handleTailnetSetDeviceAuthorized(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetDeviceAuthorizedRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.Authorized == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "authorized is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-authorized") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceAuthorized(r.Context(), deviceID, *req.Authorized); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetDeleteDevice implements the handle tailnet delete device operation for
// the Server receiver.
func (s *Server) handleTailnetDeleteDevice(w http.ResponseWriter, r *http.Request, deviceID string) {
	req := tailnetConfirmationRequest{}
	if !decodeOptionalTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:delete-device") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.DeleteDevice(r.Context(), deviceID); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetRenameDevice implements the handle tailnet rename device operation for
// the Server receiver.
func (s *Server) handleTailnetRenameDevice(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetRenameDeviceRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:rename-device") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.RenameDevice(r.Context(), deviceID, req.Name); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetSetDeviceTags implements the handle tailnet set device tags operation
// for the Server receiver.
func (s *Server) handleTailnetSetDeviceTags(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetSetDeviceTagsRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.Tags == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tags is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-tags") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceTags(r.Context(), deviceID, *req.Tags); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetSetDeviceKey implements the handle tailnet set device key operation for
// the Server receiver.
func (s *Server) handleTailnetSetDeviceKey(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetSetDeviceKeyRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.KeyExpiryDisabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "keyExpiryDisabled is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-key") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceKeyExpiryDisabled(r.Context(), deviceID, *req.KeyExpiryDisabled); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetSetDeviceRoutes implements the handle tailnet set device routes
// operation for the Server receiver.
func (s *Server) handleTailnetSetDeviceRoutes(w http.ResponseWriter, r *http.Request, deviceID string) {
	var req tailnetSetDeviceRoutesRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if req.Routes == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "routes is required"})
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-device-routes") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetDeviceSubnetRoutes(r.Context(), deviceID, *req.Routes); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetUsers implements the handle tailnet users operation for the Server receiver.
func (s *Server) handleTailnetUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	users, err := admin.ListUserViews(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

// Server.handleTailnetUser implements the handle tailnet user operation for the Server receiver.
func (s *Server) handleTailnetUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	userID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tailscale/users/"), "/")
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user ID is required"})
		return
	}
	user, err := admin.GetUserView(r.Context(), userID)
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// Server.handleTailnetKeys implements the handle tailnet keys operation for the Server receiver.
func (s *Server) handleTailnetKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		admin, ok := s.tailnetAdminOrUnavailable(w)
		if !ok {
			return
		}
		all := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("all")), "true") || r.URL.Query().Get("all") == "1"
		keys, err := admin.ListKeyViews(r.Context(), all)
		if err != nil {
			writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
	case http.MethodPost:
		s.handleTailnetCreateAuthKey(w, r)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPost)
		return
	}
}

// Server.handleTailnetKey implements the handle tailnet key operation for the Server receiver.
func (s *Server) handleTailnetKey(w http.ResponseWriter, r *http.Request) {
	keyID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/tailscale/keys/"), "/")
	if keyID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key ID is required"})
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w, http.MethodDelete)
		return
	}
	req := tailnetConfirmationRequest{}
	if !decodeOptionalTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:delete-auth-key") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.DeleteKey(r.Context(), keyID); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetCreateAuthKey implements the handle tailnet create auth key operation
// for the Server receiver.
func (s *Server) handleTailnetCreateAuthKey(w http.ResponseWriter, r *http.Request) {
	var req tailnetCreateAuthKeyRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:create-auth-key") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	key, err := writer.CreateAuthKeyView(r.Context(), tailnetpkg.AuthKeyCreateRequest{
		Description:   req.Description,
		ExpirySeconds: req.ExpirySeconds,
		Reusable:      req.Reusable,
		Ephemeral:     req.Ephemeral,
		Preauthorized: req.Preauthorized,
		Tags:          req.Tags,
	})
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, key)
}

// Server.handleTailnetPolicy implements the handle tailnet policy operation for the Server receiver.
func (s *Server) handleTailnetPolicy(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		admin, ok := s.tailnetAdminOrUnavailable(w)
		if !ok {
			return
		}
		policy, err := admin.GetRawPolicy(r.Context())
		if err != nil {
			writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
			return
		}
		writeJSON(w, http.StatusOK, policy)
	case http.MethodPut:
		s.handleTailnetSetPolicy(w, r)
	default:
		methodNotAllowed(w, http.MethodGet+", "+http.MethodPut)
		return
	}
}

// Server.handleTailnetSetPolicy implements the handle tailnet set policy operation for the
// Server receiver.
func (s *Server) handleTailnetSetPolicy(w http.ResponseWriter, r *http.Request) {
	var req tailnetSetPolicyRequest
	if !decodeTailnetJSON(w, r, &req) {
		return
	}
	if !requireTailnetConfirmation(w, r, req.confirmation(), "tailscale:set-policy") {
		return
	}
	writer, ok := s.tailnetAdminWriterOrUnavailable(w)
	if !ok {
		return
	}
	if err := writer.SetRawPolicy(r.Context(), req.HuJSON, req.ETag); err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Server.handleTailnetPolicyPreview implements the handle tailnet policy preview operation for
// the Server receiver.
func (s *Server) handleTailnetPolicyPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	policy, err := admin.GetRawPolicy(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	devices, err := admin.ListDeviceViews(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	options := s.cfg.TailnetPolicyPreview
	if len(options.RequiredTags) == 0 {
		options.RequiredTags = s.cfg.TailnetPolicyTags
	}
	preview := tailnetpkg.PreviewPolicyWithOptions(policy, devices, options)
	writeJSON(w, http.StatusOK, preview)
}

// Server.handleTailnetSettings implements the handle tailnet settings operation for the Server
// receiver.
func (s *Server) handleTailnetSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	admin, ok := s.tailnetAdminOrUnavailable(w)
	if !ok {
		return
	}
	settings, err := admin.GetTailnetSettings(r.Context())
	if err != nil {
		writeJSON(w, tailnetErrorHTTPStatus(err), map[string]string{"error": safeTailnetError(err)})
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

// Server.tailnetAdminOrUnavailable implements the tailnet admin or unavailable operation for
// the Server receiver.
func (s *Server) tailnetAdminOrUnavailable(w http.ResponseWriter) (tailnetpkg.AdminReader, bool) {
	if s.cfg.TailnetAdmin == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tailscale admin API is not configured"})
		return nil, false
	}
	return s.cfg.TailnetAdmin, true
}

// Server.tailnetAdminWriterOrUnavailable implements the tailnet admin writer or unavailable
// operation for the Server receiver.
func (s *Server) tailnetAdminWriterOrUnavailable(w http.ResponseWriter) (tailnetpkg.AdminWriter, bool) {
	if s.cfg.TailnetAdmin == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tailscale admin API is not configured"})
		return nil, false
	}
	writer, ok := s.cfg.TailnetAdmin.(tailnetpkg.AdminWriter)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tailscale admin API write mode is not configured"})
		return nil, false
	}
	return writer, true
}

// safeTailnetError implements the safe tailnet error operation.
func safeTailnetError(err error) string {
	if err == nil {
		return ""
	}
	return tailnetpkg.SafeAdminErrorMessage(err)
}

// tailnetErrorHTTPStatus implements the tailnet error http status operation.
func tailnetErrorHTTPStatus(err error) int {
	status := tailnetpkg.AdminErrorHTTPStatus(err)
	if status == http.StatusOK {
		return http.StatusOK
	}
	if status >= http.StatusBadRequest && status < http.StatusInternalServerError {
		return status
	}
	return http.StatusBadGateway
}

const tailnetConfirmationHeader = "X-TasteCode-Confirm"

type tailnetConfirmationRequest struct {
	Confirm      string `json:"confirm,omitempty"`
	Confirmation string `json:"confirmation,omitempty"`
}

// tailnetConfirmationRequest.confirmation implements the confirmation operation for the
// tailnetConfirmationRequest receiver.
func (r tailnetConfirmationRequest) confirmation() string {
	if strings.TrimSpace(r.Confirm) != "" {
		return r.Confirm
	}
	return r.Confirmation
}

type tailnetDeviceAuthorizedRequest struct {
	tailnetConfirmationRequest
	Authorized *bool `json:"authorized"`
}

type tailnetRenameDeviceRequest struct {
	tailnetConfirmationRequest
	Name string `json:"name"`
}

type tailnetSetDeviceTagsRequest struct {
	tailnetConfirmationRequest
	Tags *[]string `json:"tags"`
}

type tailnetSetDeviceKeyRequest struct {
	tailnetConfirmationRequest
	KeyExpiryDisabled *bool `json:"keyExpiryDisabled"`
}

type tailnetSetDeviceRoutesRequest struct {
	tailnetConfirmationRequest
	Routes *[]string `json:"routes"`
}

type tailnetCreateAuthKeyRequest struct {
	tailnetConfirmationRequest
	Description   string   `json:"description"`
	ExpirySeconds int64    `json:"expirySeconds"`
	Reusable      bool     `json:"reusable"`
	Ephemeral     bool     `json:"ephemeral"`
	Preauthorized bool     `json:"preauthorized"`
	Tags          []string `json:"tags"`
}

type tailnetSetPolicyRequest struct {
	tailnetConfirmationRequest
	HuJSON string `json:"hujson"`
	ETag   string `json:"etag"`
}

// decodeTailnetJSON implements the decode tailnet json operation.
func decodeTailnetJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if err := json.NewDecoder(r.Body).Decode(out); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
		return false
	}
	return true
}

// decodeOptionalTailnetJSON implements the decode optional tailnet json operation.
func decodeOptionalTailnetJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if r.Body == nil {
		return true
	}
	err := json.NewDecoder(r.Body).Decode(out)
	if err == nil || err == io.EOF {
		return true
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("invalid JSON: %v", err)})
	return false
}

// requireTailnetConfirmation implements the require tailnet confirmation operation.
func requireTailnetConfirmation(w http.ResponseWriter, r *http.Request, bodyConfirmation string, expected string) bool {
	confirmation := strings.TrimSpace(r.Header.Get(tailnetConfirmationHeader))
	if confirmation == "" {
		confirmation = strings.TrimSpace(bodyConfirmation)
	}
	if confirmation == expected {
		return true
	}
	writeJSON(w, http.StatusPreconditionRequired, map[string]string{
		"error":        "explicit tailscale mutation confirmation is required",
		"confirmation": expected,
	})
	return false
}

// splitTailnetPath implements the split tailnet path operation.
func splitTailnetPath(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")
	parts := make([]string, 0, len(raw))
	for _, part := range raw {
		part = strings.TrimSpace(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}
