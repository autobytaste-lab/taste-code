// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package webui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	ptypkg "github.com/creack/pty"
)

type terminalSession struct {
	ID          string
	Name        string
	CWD         string
	History     []terminalEventDTO
	Output      []byte
	Closed      bool
	ExitCode    int
	ptyFile     *os.File
	cmd         *exec.Cmd
	subscribers map[chan terminalWSMessage]struct{}
}

// Server.ensureTerminalPTY implements the ensure terminal pty operation for the Server receiver.
func (s *Server) ensureTerminalPTY(terminal *terminalSession) error {
	s.terminalMu.Lock()
	if terminal.ptyFile != nil || terminal.Closed {
		s.terminalMu.Unlock()
		return nil
	}
	cwd := terminal.CWD
	s.terminalMu.Unlock()

	cmd, ptyFile, err := startTerminalPTY(cwd)
	if err != nil {
		return err
	}

	s.terminalMu.Lock()
	if terminal.ptyFile != nil || terminal.Closed {
		s.terminalMu.Unlock()
		_ = ptyFile.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return nil
	}
	terminal.cmd = cmd
	terminal.ptyFile = ptyFile
	if terminal.subscribers == nil {
		terminal.subscribers = make(map[chan terminalWSMessage]struct{})
	}
	s.terminalMu.Unlock()

	go s.readTerminalOutput(terminal)
	return nil
}

// startTerminalPTY implements the start terminal pty operation.
func startTerminalPTY(cwd string) (*exec.Cmd, *os.File, error) {
	shell := terminalShellExecutable()
	cmd := exec.Command(shell, terminalShellArguments(shell)...)
	cmd.Dir = cwd
	cmd.Env = terminalEnvironment(cwd)
	ptyFile, err := ptypkg.StartWithSize(cmd, &ptypkg.Winsize{
		Rows: 24,
		Cols: 80,
	})
	if err != nil {
		return nil, nil, err
	}
	return cmd, ptyFile, nil
}

// Server.readTerminalOutput implements the read terminal output operation for the Server receiver.
func (s *Server) readTerminalOutput(terminal *terminalSession) {
	buf := make([]byte, 4096)
	for {
		s.terminalMu.Lock()
		ptyFile := terminal.ptyFile
		s.terminalMu.Unlock()
		if ptyFile == nil {
			return
		}
		n, err := ptyFile.Read(buf)
		if n > 0 {
			chunk := append([]byte(nil), buf[:n]...)
			s.publishTerminalMessage(terminal, terminalWSMessage{Type: "output", Data: string(chunk)}, chunk)
		}
		if err != nil {
			break
		}
	}

	exitCode := 0
	s.terminalMu.Lock()
	cmd := terminal.cmd
	ptyFile := terminal.ptyFile
	s.terminalMu.Unlock()
	if cmd != nil {
		if err := cmd.Wait(); err != nil {
			exitCode = 1
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			}
		}
	}
	if ptyFile != nil {
		_ = ptyFile.Close()
	}
	s.closeTerminal(terminal, exitCode)
}

// Server.publishTerminalMessage implements the publish terminal message operation for the
// Server receiver.
func (s *Server) publishTerminalMessage(terminal *terminalSession, msg terminalWSMessage, output []byte) {
	s.terminalMu.Lock()
	if len(output) > 0 {
		terminal.Output = append(terminal.Output, output...)
		if len(terminal.Output) > maxTerminalBacklogBytes {
			terminal.Output = append([]byte(nil), terminal.Output[len(terminal.Output)-maxTerminalBacklogBytes:]...)
		}
	}
	subscribers := make([]chan terminalWSMessage, 0, len(terminal.subscribers))
	for ch := range terminal.subscribers {
		subscribers = append(subscribers, ch)
	}
	s.terminalMu.Unlock()

	for _, ch := range subscribers {
		select {
		case ch <- msg:
		default:
		}
	}
}

// Server.closeTerminal implements the close terminal operation for the Server receiver.
func (s *Server) closeTerminal(terminal *terminalSession, exitCode int) {
	s.terminalMu.Lock()
	if terminal.Closed {
		s.terminalMu.Unlock()
		return
	}
	terminal.Closed = true
	terminal.ExitCode = exitCode
	terminal.ptyFile = nil
	terminal.cmd = nil
	subscribers := make([]chan terminalWSMessage, 0, len(terminal.subscribers))
	for ch := range terminal.subscribers {
		subscribers = append(subscribers, ch)
		delete(terminal.subscribers, ch)
	}
	s.terminalMu.Unlock()

	for _, ch := range subscribers {
		select {
		case ch <- terminalWSMessage{Type: "exit", ExitCode: exitCode}:
		default:
		}
		close(ch)
	}
}

// Server.subscribeTerminal implements the subscribe terminal operation for the Server receiver.
func (s *Server) subscribeTerminal(terminal *terminalSession) ([]byte, bool, int, chan terminalWSMessage) {
	s.terminalMu.Lock()
	defer s.terminalMu.Unlock()
	backlog := append([]byte(nil), terminal.Output...)
	updates := make(chan terminalWSMessage, 64)
	if !terminal.Closed {
		if terminal.subscribers == nil {
			terminal.subscribers = make(map[chan terminalWSMessage]struct{})
		}
		terminal.subscribers[updates] = struct{}{}
	}
	return backlog, terminal.Closed, terminal.ExitCode, updates
}

// Server.unsubscribeTerminal implements the unsubscribe terminal operation for the Server receiver.
func (s *Server) unsubscribeTerminal(terminal *terminalSession, updates chan terminalWSMessage) {
	s.terminalMu.Lock()
	if _, ok := terminal.subscribers[updates]; ok {
		delete(terminal.subscribers, updates)
		close(updates)
	}
	s.terminalMu.Unlock()
}

// Server.writeTerminalInput implements the write terminal input operation for the Server receiver.
func (s *Server) writeTerminalInput(terminal *terminalSession, data string) error {
	s.terminalMu.Lock()
	ptyFile := terminal.ptyFile
	closed := terminal.Closed
	s.terminalMu.Unlock()
	if closed || ptyFile == nil {
		return fmt.Errorf("terminal is not running")
	}
	_, err := ptyFile.Write([]byte(data))
	return err
}

// Server.resizeTerminal implements the resize terminal operation for the Server receiver.
func (s *Server) resizeTerminal(terminal *terminalSession, cols int, rows int) error {
	s.terminalMu.Lock()
	ptyFile := terminal.ptyFile
	closed := terminal.Closed
	s.terminalMu.Unlock()
	if closed || ptyFile == nil {
		return nil
	}
	return ptypkg.Setsize(ptyFile, &ptypkg.Winsize{
		Rows: uint16(rows),
		Cols: uint16(cols),
	})
}

// terminalShellExecutable implements the terminal shell executable operation.
func terminalShellExecutable() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell != "" {
		return shell
	}
	if _, err := os.Stat("/bin/zsh"); err == nil {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

// terminalShellArguments implements the terminal shell arguments operation.
func terminalShellArguments(shell string) []string {
	switch strings.ToLower(filepath.Base(shell)) {
	case "zsh", "bash", "sh", "ksh":
		return []string{"-l"}
	case "fish":
		return []string{"--login"}
	default:
		return nil
	}
}

// terminalEnvironment implements the terminal environment operation.
func terminalEnvironment(cwd string) []string {
	overrides := map[string]string{
		"TERM":            "xterm-256color",
		"COLORTERM":       "truecolor",
		"TERM_PROGRAM":    "TasteCode",
		"PWD":             cwd,
		"CLICOLOR":        "1",
		"CLICOLOR_FORCE":  "1",
		"FORCE_COLOR":     "1",
		"TASTECODE_COLOR": "1",
	}
	skip := map[string]struct{}{
		"NO_COLOR":        {},
		"CLICOLOR":        {},
		"CLICOLOR_FORCE":  {},
		"COLORTERM":       {},
		"FORCE_COLOR":     {},
		"PWD":             {},
		"TASTECODE_COLOR": {},
		"TERM":            {},
		"TERM_PROGRAM":    {},
	}
	env := make([]string, 0, len(os.Environ())+len(overrides))
	for _, item := range os.Environ() {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		if _, blocked := skip[key]; blocked {
			continue
		}
		env = append(env, item)
	}
	env = append(env,
		"TERM="+overrides["TERM"],
		"COLORTERM="+overrides["COLORTERM"],
		"TERM_PROGRAM="+overrides["TERM_PROGRAM"],
		"PWD="+overrides["PWD"],
		"CLICOLOR="+overrides["CLICOLOR"],
		"CLICOLOR_FORCE="+overrides["CLICOLOR_FORCE"],
		"FORCE_COLOR="+overrides["FORCE_COLOR"],
		"TASTECODE_COLOR="+overrides["TASTECODE_COLOR"],
	)
	return env
}

// terminalToDTO implements the terminal to dto operation.
func terminalToDTO(terminal *terminalSession) terminalDTO {
	if terminal == nil {
		return terminalDTO{}
	}
	history := append([]terminalEventDTO(nil), terminal.History...)
	return terminalDTO{
		ID:       terminal.ID,
		Name:     terminal.Name,
		CWD:      terminal.CWD,
		History:  history,
		Running:  terminal.ptyFile != nil && !terminal.Closed,
		ExitCode: terminal.ExitCode,
	}
}

// safeTerminalCWD implements the safe terminal cwd operation.
func safeTerminalCWD(root string, requested string) string {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "." || root == "" {
		if cwd, err := os.Getwd(); err == nil {
			root = cwd
		}
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return root
	}
	if !filepath.IsAbs(requested) {
		requested = filepath.Join(root, requested)
	}
	requested = filepath.Clean(requested)
	rel, err := filepath.Rel(root, requested)
	if err != nil || strings.HasPrefix(rel, "..") || rel == ".." {
		return root
	}
	if info, err := os.Stat(requested); err == nil && info.IsDir() {
		return requested
	}
	return root
}

// runTerminalCommand implements the run terminal command operation.
func runTerminalCommand(ctx context.Context, cwd string, command string) terminalEventDTO {
	started := time.Now()
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		shell = "/bin/sh"
	}
	// Do not impose a fixed wall-clock deadline here. The runtime terminal API is
	// commonly used for builds, tests, installs, and other long-running commands
	// that should run until the process exits naturally. CommandContext still
	// honors user/request cancellation (for example closing/interruption from the
	// client), which is the only automatic stop condition for foreground runs.
	cmd := exec.CommandContext(ctx, shell, "-lc", command)
	cmd.Dir = cwd
	output, err := cmd.CombinedOutput()
	exitCode := 0
	errText := ""
	if err != nil {
		exitCode = 1
		errText = err.Error()
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	}
	if ctx.Err() != nil {
		errText = "command cancelled"
		exitCode = 130
	}
	text := string(output)
	const maxTerminalOutputBytes = 256 * 1024
	if len(text) > maxTerminalOutputBytes {
		text = text[len(text)-maxTerminalOutputBytes:] + "\n[output truncated]\n"
	}
	return terminalEventDTO{
		Command:    command,
		Output:     text,
		ExitCode:   exitCode,
		DurationMS: time.Since(started).Milliseconds(),
		StartedAt:  started.Format(time.RFC3339),
		Error:      errText,
	}
}
