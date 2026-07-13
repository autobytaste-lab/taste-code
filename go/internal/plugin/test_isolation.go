// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// EnvLock / testCounter ensures parallel plugin tests don't clobber shared environment state by providing isolated environment contexts per test.
package plugin

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

// testCounter provides a monotonically increasing counter for test isolation.
var testCounter atomic.Uint64

// envLock is a global mutex for test environment isolation.
var envLock sync.Mutex

// EnvLock provides an isolated environment for plugin tests.
type EnvLock struct {
	tempHome string
}

// Lock acquires the environment lock for test isolation.
func Lock() *EnvLock {
	envLock.Lock()
	count := testCounter.Add(1)
	tempHome := filepath.Join(os.TempDir(), "plugin-test-"+string(rune(count)))

	// Set up isolated environment
	_ = os.MkdirAll(tempHome, 0o755)
	_ = os.MkdirAll(filepath.Join(tempHome, ".claude/plugins/installed"), 0o755)
	_ = os.MkdirAll(filepath.Join(tempHome, ".config"), 0o755)

	// Redirect HOME and XDG_CONFIG_HOME to temp directory
	os.Setenv("HOME", tempHome)
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(tempHome, ".config"))
	os.Setenv("XDG_DATA_HOME", filepath.Join(tempHome, ".local/share"))

	return &EnvLock{
		tempHome: tempHome,
	}
}

// Unlock releases the environment lock and cleans up the temp directory.
func (e *EnvLock) Unlock() {
	_ = os.RemoveAll(e.tempHome)
	envLock.Unlock()
}

// TempHome returns the temporary home directory for this test.
func (e *EnvLock) TempHome() string {
	return e.tempHome
}

// TestEnvLock creates an isolated test environment.
// Deprecated: Use Lock/Unlock directly for better control.
func TestEnvLock() *EnvLock {
	return Lock()
}

// ResetTestCounter resets the test counter for clean test runs.
func ResetTestCounter() {
	testCounter.Store(0)
}

// EnvLockGuard is a helper that ensures cleanup on function return.
type EnvLockGuard struct {
	lock *EnvLock
}

// NewEnvLockGuard creates a new guard that will clean up on Defer.
func NewEnvLockGuard() *EnvLockGuard {
	return &EnvLockGuard{
		lock: Lock(),
	}
}

// Defer cleans up the test environment.
func (g *EnvLockGuard) Defer() {
	if g.lock != nil {
		g.lock.Unlock()
	}
}

// Lock returns the underlying EnvLock.
func (g *EnvLockGuard) Lock() *EnvLock {
	return g.lock
}

// TempHome returns the temporary home directory for this test.
func (g *EnvLockGuard) TempHome() string {
	return g.lock.TempHome()
}
