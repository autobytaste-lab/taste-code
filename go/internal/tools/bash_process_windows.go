//go:build windows

package tools

import "os/exec"

// isolateCommandTerminal implements the isolate command terminal operation.
func isolateCommandTerminal(cmd *exec.Cmd) {
}

func configureCommandCancellation(cmd *exec.Cmd) {
}
