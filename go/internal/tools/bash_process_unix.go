//go:build !windows

package tools

import (
	"os/exec"
	"syscall"
)

func isolateCommandTerminal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
