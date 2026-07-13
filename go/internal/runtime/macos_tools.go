// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type macOSSystemProfilerInput struct {
	DataTypes      []string `json:"data_types,omitempty"`
	DetailLevel    string   `json:"detail_level,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
}

type macOSSpotlightSearchInput struct {
	Query          string `json:"query"`
	Path           string `json:"path,omitempty"`
	MaxResults     int    `json:"max_results,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

type macOSAppListInput struct {
	MaxResults int `json:"max_results,omitempty"`
}

type macOSOpenInput struct {
	Target         string `json:"target"`
	App            string `json:"app,omitempty"`
	Reveal         bool   `json:"reveal,omitempty"`
	Background     bool   `json:"background,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

type macOSScreenRecordInput struct {
	OutputPath     string `json:"output_path,omitempty"`
	Duration       int    `json:"duration,omitempty"`
	DisplayID      int    `json:"display_id,omitempty"`
	Region         string `json:"region,omitempty"`
	CaptureCursor  *bool  `json:"capture_cursor,omitempty"`
	OpenAfter      bool   `json:"open_after,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

type macOSVMServiceScreenshotInput struct {
	VMServiceURI   string `json:"vm_service_uri,omitempty"`
	OutputPath     string `json:"output_path,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	OpenAfter      bool   `json:"open_after,omitempty"`
}

// handleMacOSSystemProfilerBuiltin implements the handle mac os system profiler builtin operation.
func handleMacOSSystemProfilerBuiltin(input string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return handleMacOSSystemProfiler(ctx, input)
}

// handleMacOSSpotlightSearchBuiltin implements the handle mac os spotlight search builtin operation.
func handleMacOSSpotlightSearchBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return handleMacOSSpotlightSearch(ctx, input, cwd)
}

// handleMacOSAppListBuiltin implements the handle mac os app list builtin operation.
func handleMacOSAppListBuiltin(input string) (string, error) {
	return handleMacOSAppList(input)
}

// handleMacOSOpenBuiltin implements the handle mac os open builtin operation.
func handleMacOSOpenBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return handleMacOSOpen(ctx, input, cwd)
}

// handleMacOSScreenRecordBuiltin implements the handle mac os screen record builtin operation.
func handleMacOSScreenRecordBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return handleMacOSScreenRecord(ctx, input, cwd)
}

// handleMacOSVMServiceScreenshotBuiltin implements the handle mac osvm service screenshot
// builtin operation.
func handleMacOSVMServiceScreenshotBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return handleMacOSVMServiceScreenshot(ctx, input, cwd)
}

// handleMacOSSystemProfiler implements the handle mac os system profiler operation.
func handleMacOSSystemProfiler(ctx context.Context, input string) (string, error) {
	if err := requireDarwinTool("macos_system_profiler"); err != nil {
		return "", err
	}
	var params macOSSystemProfilerInput
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			params.DataTypes = []string{strings.TrimSpace(input)}
		}
	}
	dataTypes := params.DataTypes
	if len(dataTypes) == 0 {
		dataTypes = []string{"SPSoftwareDataType", "SPHardwareDataType"}
	}
	if len(dataTypes) > 8 {
		return "", fmt.Errorf("macos_system_profiler supports at most 8 data_types")
	}
	for _, dataType := range dataTypes {
		if !isSafeSystemProfilerDataType(dataType) {
			return "", fmt.Errorf("invalid system_profiler data type %q", dataType)
		}
	}
	detail := strings.TrimSpace(params.DetailLevel)
	if detail == "" {
		detail = "mini"
	}
	switch detail {
	case "mini", "basic", "full":
	default:
		return "", fmt.Errorf("invalid detail_level %q", detail)
	}
	timeout := boundedTimeout(params.TimeoutSeconds, 1, 120, 30)
	args := []string{"-json", "-detailLevel", detail}
	args = append(args, dataTypes...)
	stdout, stderr, err := runMacOSCommand(ctx, timeout, "system_profiler", args...)
	if err != nil {
		return "", commandError("system_profiler", stderr, err)
	}
	var parsed interface{}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		return toJSON(map[string]interface{}{
			"data_types": dataTypes,
			"detail":     detail,
			"stdout":     stdout,
			"stderr":     stderr,
		})
	}
	return toJSON(map[string]interface{}{
		"data_types": dataTypes,
		"detail":     detail,
		"data":       parsed,
		"stderr":     stderr,
	})
}

// handleMacOSSpotlightSearch implements the handle mac os spotlight search operation.
func handleMacOSSpotlightSearch(ctx context.Context, input string, baseDir string) (string, error) {
	if err := requireDarwinTool("macos_spotlight_search"); err != nil {
		return "", err
	}
	var params macOSSpotlightSearchInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Query = strings.TrimSpace(input)
	}
	params.Query = strings.TrimSpace(params.Query)
	if params.Query == "" {
		return "", fmt.Errorf("macos_spotlight_search requires query")
	}
	searchPath, err := resolveMacOSPath(baseDir, params.Path)
	if err != nil {
		return "", err
	}
	maxResults := params.MaxResults
	if maxResults <= 0 {
		maxResults = 50
	}
	if maxResults > 500 {
		maxResults = 500
	}
	timeout := boundedTimeout(params.TimeoutSeconds, 1, 60, 15)
	args := []string{"-onlyin", searchPath, params.Query}
	stdout, stderr, err := runMacOSCommand(ctx, timeout, "mdfind", args...)
	if err != nil {
		return "", commandError("mdfind", stderr, err)
	}
	results := splitNonEmptyLines(stdout)
	if len(results) > maxResults {
		results = results[:maxResults]
	}
	return toJSON(map[string]interface{}{
		"query":       params.Query,
		"path":        searchPath,
		"results":     results,
		"count":       len(results),
		"max_results": maxResults,
		"stderr":      stderr,
	})
}

// handleMacOSAppList implements the handle mac os app list operation.
func handleMacOSAppList(input string) (string, error) {
	if err := requireDarwinTool("macos_app_list"); err != nil {
		return "", err
	}
	var params macOSAppListInput
	_ = json.Unmarshal([]byte(input), &params)
	maxResults := params.MaxResults
	if maxResults <= 0 {
		maxResults = 200
	}
	if maxResults > 1000 {
		maxResults = 1000
	}
	dirs := []string{"/Applications", "/System/Applications"}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Applications"))
	}
	type appInfo struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	apps := make([]appInfo, 0)
	seen := make(map[string]struct{})
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if len(apps) >= maxResults {
				break
			}
			name := entry.Name()
			if !entry.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".app") {
				continue
			}
			path := filepath.Join(dir, name)
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
			apps = append(apps, appInfo{
				Name: strings.TrimSuffix(name, ".app"),
				Path: path,
			})
		}
	}
	return toJSON(map[string]interface{}{
		"apps":        apps,
		"count":       len(apps),
		"max_results": maxResults,
	})
}

// handleMacOSOpen implements the handle mac os open operation.
func handleMacOSOpen(ctx context.Context, input string, baseDir string) (string, error) {
	if err := requireDarwinTool("macos_open"); err != nil {
		return "", err
	}
	var params macOSOpenInput
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		params.Target = strings.TrimSpace(input)
	}
	params.Target = strings.TrimSpace(params.Target)
	if params.Target == "" {
		return "", fmt.Errorf("macos_open requires target")
	}
	target := params.Target
	if !looksLikeURL(target) {
		var err error
		target, err = resolveMacOSPath(baseDir, target)
		if err != nil {
			return "", err
		}
	}
	args := make([]string, 0, 5)
	if params.Reveal {
		args = append(args, "-R")
	}
	if params.Background {
		args = append(args, "-g")
	}
	if strings.TrimSpace(params.App) != "" {
		args = append(args, "-a", strings.TrimSpace(params.App))
	}
	args = append(args, target)
	timeout := boundedTimeout(params.TimeoutSeconds, 1, 60, 15)
	stdout, stderr, err := runMacOSCommand(ctx, timeout, "open", args...)
	if err != nil {
		return "", commandError("open", stderr, err)
	}
	return toJSON(map[string]interface{}{
		"target":  target,
		"args":    append([]string{"open"}, args...),
		"stdout":  stdout,
		"stderr":  stderr,
		"success": true,
	})
}

// handleMacOSScreenRecord implements the handle mac os screen record operation.
func handleMacOSScreenRecord(ctx context.Context, input string, baseDir string) (string, error) {
	if err := requireDarwinTool("macos_screen_record"); err != nil {
		return "", err
	}
	var params macOSScreenRecordInput
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			params.OutputPath = strings.TrimSpace(input)
		}
	}
	outputPath, err := resolveMacOSRecordingOutputPath(baseDir, params.OutputPath)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	duration := params.Duration
	if duration < 0 {
		return "", fmt.Errorf("duration must be non-negative")
	}
	if duration > 3600 {
		duration = 3600
	}
	timeoutSeconds := params.TimeoutSeconds
	if timeoutSeconds <= 0 {
		if duration > 0 {
			timeoutSeconds = duration + 30
		} else {
			timeoutSeconds = 300
		}
	}
	timeout := boundedTimeout(timeoutSeconds, 1, 3660, 300)

	args := []string{"-v"}
	if duration > 0 {
		args = append(args, "-V", strconv.Itoa(duration))
	}
	if params.DisplayID > 0 {
		args = append(args, "-D", strconv.Itoa(params.DisplayID))
	}
	if strings.TrimSpace(params.Region) != "" {
		if !isSafeScreenCaptureRegion(params.Region) {
			return "", fmt.Errorf("region must be x,y,width,height")
		}
		args = append(args, "-R", strings.TrimSpace(params.Region))
	}
	if params.CaptureCursor != nil && !*params.CaptureCursor {
		args = append(args, "-C")
	}
	args = append(args, outputPath)
	stdout, stderr, err := runMacOSCommand(ctx, timeout, "screencapture", args...)
	if err != nil {
		return "", commandError("screencapture", stderr, err)
	}
	opened := false
	openStderr := ""
	if params.OpenAfter {
		_, openErrText, openErr := runMacOSCommand(ctx, 15*time.Second, "open", outputPath)
		openStderr = openErrText
		if openErr != nil {
			return "", commandError("open", openErrText, openErr)
		}
		opened = true
	}
	return toJSON(map[string]interface{}{
		"output_path": outputPath,
		"duration":    duration,
		"args":        append([]string{"screencapture"}, args...),
		"stdout":      stdout,
		"stderr":      stderr,
		"open_stderr": openStderr,
		"opened":      opened,
		"success":     true,
	})
}

// handleMacOSVMServiceScreenshot implements the handle mac osvm service screenshot operation.
func handleMacOSVMServiceScreenshot(ctx context.Context, input string, baseDir string) (string, error) {
	if err := requireDarwinTool("macos_vm_service_screenshot"); err != nil {
		return "", err
	}
	var params macOSVMServiceScreenshotInput
	if strings.TrimSpace(input) != "" {
		if err := json.Unmarshal([]byte(input), &params); err != nil {
			params.VMServiceURI = strings.TrimSpace(input)
		}
	}
	params.VMServiceURI = strings.TrimSpace(params.VMServiceURI)
	if params.VMServiceURI == "" {
		return "", fmt.Errorf("macos_vm_service_screenshot requires vm_service_uri")
	}
	wsURI, err := normalizeVMServiceWebSocketURI(params.VMServiceURI)
	if err != nil {
		return "", err
	}
	outputPath, err := resolveMacOSVMScreenshotOutputPath(baseDir, params.OutputPath)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return "", err
	}
	timeout := boundedTimeout(params.TimeoutSeconds, 1, 120, 30)
	rpcCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client, err := newVMServiceRPCClient(rpcCtx, wsURI)
	if err != nil {
		return "", err
	}
	defer client.close()
	vm, err := client.call(rpcCtx, "getVM", nil)
	if err != nil {
		return "", err
	}
	isolateID, err := firstVMServiceIsolateID(vm)
	if err != nil {
		return "", err
	}
	shot, err := client.call(rpcCtx, "ext.flutter.screenshot", map[string]interface{}{"isolateId": isolateID})
	if err != nil {
		return "", fmt.Errorf("Flutter VM service extension ext.flutter.screenshot is not available or failed: %w", err)
	}
	raw64, err := extractVMServiceScreenshotBase64(shot)
	if err != nil {
		return "", err
	}
	if idx := strings.Index(raw64, ","); strings.HasPrefix(strings.ToLower(strings.TrimSpace(raw64)), "data:image/") && idx >= 0 {
		raw64 = raw64[idx+1:]
	}
	pngBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw64))
	if err != nil {
		return "", fmt.Errorf("invalid VM Service screenshot base64 data: %w", err)
	}
	if len(pngBytes) == 0 {
		return "", fmt.Errorf("VM Service screenshot data was empty")
	}
	if err := os.WriteFile(outputPath, pngBytes, 0o644); err != nil {
		return "", err
	}
	opened := false
	openStderr := ""
	if params.OpenAfter {
		_, openErrText, openErr := runMacOSCommand(ctx, 15*time.Second, "open", outputPath)
		openStderr = openErrText
		if openErr != nil {
			return "", commandError("open", openErrText, openErr)
		}
		opened = true
	}
	return toJSON(map[string]interface{}{
		"vm_service_uri": params.VMServiceURI,
		"websocket_uri":  wsURI,
		"output_path":    outputPath,
		"bytes":          len(pngBytes),
		"isolate_id":     isolateID,
		"extension":      "ext.flutter.screenshot",
		"open_stderr":    openStderr,
		"opened":         opened,
		"success":        true,
	})
}

// ImagePathsForToolResult returns local image assets produced by tools whose outputs include displayable screenshots.
func ImagePathsForToolResult(toolName string, output string) []string {
	switch canonicalExecutorToolName(toolName) {
	case "macos_vm_service_screenshot":
		return imagePathsFromToolOutput(output, "output_path")
	case "browser_screenshot":
		return imagePathsFromToolOutput(output, "screenshot_path", "output_path")
	default:
		return nil
	}
}

// imagePathsFromToolOutput implements the image paths from tool output operation.
func imagePathsFromToolOutput(output string, keys ...string) []string {
	output = strings.TrimSpace(output)
	if output == "" {
		return nil
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		return nil
	}
	if okValue, ok := parsed["success"].(bool); ok && !okValue {
		return nil
	}
	var paths []string
	seen := make(map[string]bool)
	for _, key := range keys {
		path, _ := parsed[key].(string)
		path = strings.TrimSpace(path)
		if path == "" || seen[path] || strings.ToLower(filepath.Ext(path)) != ".png" {
			continue
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	return paths
}

// macOSVMServiceScreenshotImagePaths implements the mac osvm service screenshot image paths operation.
func macOSVMServiceScreenshotImagePaths(output string) []string {
	return imagePathsFromToolOutput(output, "output_path")
}

type vmServiceRPCClient struct {
	conn   *websocket.Conn
	nextID int64
}

// newVMServiceRPCClient implements the new vm service rpc client operation.
func newVMServiceRPCClient(ctx context.Context, wsURI string) (*vmServiceRPCClient, error) {
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURI, nil)
	if err != nil {
		return nil, fmt.Errorf("connect VM Service websocket: %w", err)
	}
	return &vmServiceRPCClient{conn: conn}, nil
}

// vmServiceRPCClient.close implements the close operation for the vmServiceRPCClient receiver.
func (c *vmServiceRPCClient) close() {
	if c != nil && c.conn != nil {
		_ = c.conn.Close()
	}
}

// vmServiceRPCClient.call implements the call operation for the vmServiceRPCClient receiver.
func (c *vmServiceRPCClient) call(ctx context.Context, method string, params map[string]interface{}) (map[string]interface{}, error) {
	if c == nil || c.conn == nil {
		return nil, fmt.Errorf("VM Service client is not connected")
	}
	c.nextID++
	id := c.nextID
	req := map[string]interface{}{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	deadline, ok := ctx.Deadline()
	if ok {
		_ = c.conn.SetWriteDeadline(deadline)
		_ = c.conn.SetReadDeadline(deadline)
	}
	if err := c.conn.WriteJSON(req); err != nil {
		return nil, err
	}
	for {
		var resp map[string]interface{}
		if err := c.conn.ReadJSON(&resp); err != nil {
			return nil, err
		}
		if respID, ok := jsonNumberInt64(resp["id"]); ok && respID != id {
			continue
		}
		if errValue, ok := resp["error"]; ok && errValue != nil {
			return nil, fmt.Errorf("VM Service %s error: %v", method, errValue)
		}
		result, ok := resp["result"].(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("VM Service %s response missing result", method)
		}
		return result, nil
	}
}

// jsonNumberInt64 implements the json number int 64 operation.
func jsonNumberInt64(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	default:
		return 0, false
	}
}

// firstVMServiceIsolateID implements the first vm service isolate id operation.
func firstVMServiceIsolateID(vm map[string]interface{}) (string, error) {
	is, ok := vm["isolates"].([]interface{})
	if !ok || len(is) == 0 {
		return "", fmt.Errorf("VM Service getVM returned no isolates")
	}
	for _, item := range is {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		for _, key := range []string{"id", "number"} {
			if value, ok := m[key].(string); ok && strings.TrimSpace(value) != "" {
				return value, nil
			}
		}
	}
	return "", fmt.Errorf("VM Service getVM returned isolates without ids")
}

// extractVMServiceScreenshotBase64 implements the extract vm service screenshot base 64 operation.
func extractVMServiceScreenshotBase64(result map[string]interface{}) (string, error) {
	for _, key := range []string{"screenshot", "data", "image"} {
		if value, ok := result[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value), nil
		}
	}
	if nested, ok := result["result"].(map[string]interface{}); ok {
		return extractVMServiceScreenshotBase64(nested)
	}
	return "", fmt.Errorf("VM Service screenshot response did not contain screenshot data")
}

// normalizeVMServiceWebSocketURI implements the normalize vm service web socket uri operation.
func normalizeVMServiceWebSocketURI(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("vm_service_uri is required")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid vm_service_uri %q", raw)
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("vm_service_uri scheme must be http, https, ws, or wss")
	}
	host := u.Hostname()
	if !isLoopbackHost(host) {
		return "", fmt.Errorf("vm_service_uri host must be localhost or loopback")
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if path == "" {
		path = "/"
	}
	if !strings.HasSuffix(path, "/ws") {
		path = strings.TrimRight(path, "/") + "/ws"
	}
	u.Path = path
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// isLoopbackHost implements the is loopback host operation.
func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// resolveMacOSVMScreenshotOutputPath implements the resolve mac osvm screenshot output path operation.
func resolveMacOSVMScreenshotOutputPath(baseDir string, outputPath string) (string, error) {
	outputPath = strings.TrimSpace(outputPath)
	if outputPath == "" {
		outputPath = filepath.Join(".tastecode", "screenshots", fmt.Sprintf("vm-service-%s.png", time.Now().Format("20060102-150405")))
	}
	resolved, err := resolveMacOSPath(baseDir, outputPath)
	if err != nil {
		return "", err
	}
	ext := strings.TrimSpace(filepath.Ext(resolved))
	if ext == "" {
		resolved += ".png"
	} else if strings.ToLower(ext) != ".png" {
		return "", fmt.Errorf("VM Service screenshots must be saved as .png files")
	}
	return resolved, nil
}

// resolveMacOSRecordingOutputPath implements the resolve mac os recording output path operation.
func resolveMacOSRecordingOutputPath(baseDir string, outputPath string) (string, error) {
	outputPath = strings.TrimSpace(outputPath)
	if outputPath == "" {
		outputPath = filepath.Join(".tastecode", "recordings", fmt.Sprintf("screen-%s.mov", time.Now().Format("20060102-150405")))
	}
	resolved, err := resolveMacOSPath(baseDir, outputPath)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(filepath.Ext(resolved)) == "" {
		resolved += ".mov"
	}
	return resolved, nil
}

// isSafeScreenCaptureRegion implements the is safe screen capture region operation.
func isSafeScreenCaptureRegion(value string) bool {
	parts := strings.Split(strings.TrimSpace(value), ",")
	if len(parts) != 4 {
		return false
	}
	for _, part := range parts {
		if _, err := strconv.Atoi(strings.TrimSpace(part)); err != nil {
			return false
		}
	}
	return true
}

// requireDarwinTool implements the require darwin tool operation.
func requireDarwinTool(name string) error {
	if goruntime.GOOS != "darwin" {
		return fmt.Errorf("%s is only available on macOS", name)
	}
	return nil
}

// runMacOSCommand implements the run mac os command operation.
func runMacOSCommand(parent context.Context, timeout time.Duration, name string, args ...string) (string, string, error) {
	ctx := parent
	cancel := func() {}
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, timeout)
	}
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return stdout.String(), stderr.String(), ctx.Err()
	}
	return stdout.String(), stderr.String(), err
}

// resolveMacOSPath implements the resolve mac os path operation.
func resolveMacOSPath(baseDir string, path string) (string, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = "."
	}
	path = strings.TrimSpace(path)
	if path == "" {
		path = baseDir
	}
	if strings.HasPrefix(path, "~") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if path == "~" {
				path = home
			} else if strings.HasPrefix(path, "~/") {
				path = filepath.Join(home, strings.TrimPrefix(path, "~/"))
			}
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	return filepath.Abs(path)
}

// boundedTimeout implements the bounded timeout operation.
func boundedTimeout(seconds int, minSeconds int, maxSeconds int, defaultSeconds int) time.Duration {
	if seconds <= 0 {
		seconds = defaultSeconds
	}
	if seconds < minSeconds {
		seconds = minSeconds
	}
	if seconds > maxSeconds {
		seconds = maxSeconds
	}
	return time.Duration(seconds) * time.Second
}

// isSafeSystemProfilerDataType implements the is safe system profiler data type operation.
func isSafeSystemProfilerDataType(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' {
			continue
		}
		return false
	}
	return true
}

// commandError implements the command error operation.
func commandError(name string, stderr string, err error) error {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return fmt.Errorf("%s failed: %w: %s", name, err, stderr)
}

// splitNonEmptyLines implements the split non empty lines operation.
func splitNonEmptyLines(value string) []string {
	lines := strings.Split(value, "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			result = append(result, line)
		}
	}
	return result
}

// looksLikeURL implements the looks like url operation.
func looksLikeURL(value string) bool {
	idx := strings.Index(value, "://")
	if idx <= 0 {
		return strings.HasPrefix(value, "mailto:")
	}
	scheme := value[:idx]
	for _, ch := range scheme {
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '+' || ch == '-' || ch == '.' {
			continue
		}
		return false
	}
	return true
}
