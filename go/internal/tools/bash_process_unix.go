// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
//go:build !windows

package tools

import (
	"errors"
	"os/exec"
	"syscall"
	"time"
)

// isolateCommandTerminal implements the isolate command terminal operation.
func isolateCommandTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// configureCommandCancellation makes context cancellation terminate the whole
// shell session instead of only the immediate sh process. Without this, commands
// such as `sh -c "python -c '...'"` can leave the child process running after an
// idle/max-runtime timeout, and cmd.Wait appears stuck until that child exits.
func configureCommandCancellation(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		pid := cmd.Process.Pid
		// The command is launched with Setsid, so its pid is also the process-group
		// id. Kill the group first, falling back to the direct child if needed.
		if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			_ = cmd.Process.Kill()
		}
		go func() {
			time.Sleep(250 * time.Millisecond)
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}()
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
}
