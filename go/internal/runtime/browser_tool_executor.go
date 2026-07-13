// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"

	browsertools "github.com/autobytaste-lab/tastecode-go/internal/tools/browser"
)

// toolExecutor.browser implements the browser operation for the toolExecutor receiver.
func (t *toolExecutor) browser() *browsertools.Manager {
	if t.browserManager == nil {
		t.browserManager = browsertools.NewManager(t.baseDir)
	}
	return t.browserManager
}

// toolExecutor.handleBrowser implements the handle browser operation for the toolExecutor receiver.
func (t *toolExecutor) handleBrowser(ctx context.Context, toolName, input string) (string, error) {
	mgr := t.browser()
	switch toolName {
	case "browser_start":
		var in browsertools.StartInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_start input: %w", err)
		}
		out, err := mgr.Start(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_navigate":
		var in browsertools.NavigateInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_navigate input: %w", err)
		}
		out, err := mgr.Navigate(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_snapshot":
		var in browsertools.SnapshotInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_snapshot input: %w", err)
		}
		out, err := mgr.Snapshot(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_screenshot":
		var in browsertools.ScreenshotInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_screenshot input: %w", err)
		}
		out, err := mgr.Screenshot(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_click":
		var in browsertools.ClickInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_click input: %w", err)
		}
		out, err := mgr.Click(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_type":
		var in browsertools.TypeInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_type input: %w", err)
		}
		out, err := mgr.Type(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_press":
		var in browsertools.PressInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_press input: %w", err)
		}
		out, err := mgr.Press(ctx, in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	case "browser_close":
		var in browsertools.CloseInput
		if err := json.Unmarshal([]byte(input), &in); err != nil {
			return "", fmt.Errorf("invalid browser_close input: %w", err)
		}
		out, err := mgr.Close(in)
		if err != nil {
			return "", err
		}
		return browsertools.PrettyJSON(out)
	default:
		return "", fmt.Errorf("unknown browser tool: %s", toolName)
	}
}
