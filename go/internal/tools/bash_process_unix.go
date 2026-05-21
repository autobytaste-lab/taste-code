//go:build !windows

package tools

import (
	"os/exec"
	"syscall"
)

// isolateCommandTerminal implements the isolate command terminal operation.
func isolateCommandTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
