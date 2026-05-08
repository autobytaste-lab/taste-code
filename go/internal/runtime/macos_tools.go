package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"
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

func handleMacOSSystemProfilerBuiltin(input string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return handleMacOSSystemProfiler(ctx, input)
}

func handleMacOSSpotlightSearchBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return handleMacOSSpotlightSearch(ctx, input, cwd)
}

func handleMacOSAppListBuiltin(input string) (string, error) {
	return handleMacOSAppList(input)
}

func handleMacOSOpenBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return handleMacOSOpen(ctx, input, cwd)
}

func handleMacOSScreenRecordBuiltin(input string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return handleMacOSScreenRecord(ctx, input, cwd)
}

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

func requireDarwinTool(name string) error {
	if goruntime.GOOS != "darwin" {
		return fmt.Errorf("%s is only available on macOS", name)
	}
	return nil
}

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

func commandError(name string, stderr string, err error) error {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return fmt.Errorf("%s failed: %w: %s", name, err, stderr)
}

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
