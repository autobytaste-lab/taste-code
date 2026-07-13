// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"testing"

	loggerpkg "github.com/autobytaste-lab/tastecode-go/internal/logger"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
)

type constructorToolExecutor struct{}

func (*constructorToolExecutor) Execute(context.Context, string, string) (string, error) {
	return "", nil
}

type constructorLogger struct{}

func (*constructorLogger) Info(string, ...any)         {}
func (*constructorLogger) Debug(string, ...any)        {}
func (*constructorLogger) Error(string, error, ...any) {}

func TestNewWithDependenciesUsesInjectedPortsAndWorkspace(t *testing.T) {
	workspace := t.TempDir()
	sess := session.New().WithWorkspaceRoot("previous-workspace")
	provider := &providerPortStub{}
	executor := &constructorToolExecutor{}
	monitor := &constructorLogger{}

	rt := NewWithDependencies(ConversationRuntimeDependencies{
		Session:       sess,
		Provider:      provider,
		ToolExecutor:  executor,
		Logger:        monitor,
		WorkspaceRoot: workspace,
	})

	if rt.session != sess {
		t.Fatalf("session = %p, want injected %p", rt.session, sess)
	}
	if rt.provider != provider {
		t.Fatalf("provider = %#v, want injected provider", rt.provider)
	}
	if rt.toolExecutor != executor {
		t.Fatalf("tool executor = %#v, want injected executor", rt.toolExecutor)
	}
	if rt.logger != monitor {
		t.Fatalf("logger = %#v, want injected logger", rt.logger)
	}
	if got := sess.WorkspaceRoot(); got != workspace {
		t.Fatalf("workspace root = %q, want %q", got, workspace)
	}
}

func TestNewWithDependenciesDoesNotCreateProcessDefaults(t *testing.T) {
	rt := NewWithDependencies(ConversationRuntimeDependencies{Session: session.New()})

	if rt.toolExecutor != nil {
		t.Fatalf("tool executor = %#v, want nil without an injected dependency", rt.toolExecutor)
	}
	if rt.logger != nil {
		t.Fatalf("logger = %#v, want nil without an injected dependency", rt.logger)
	}
}

func TestNewPreservesLegacyProcessDefaults(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)

	previousLogger := loggerpkg.Default()
	monitor := loggerpkg.NewNop()
	loggerpkg.SetDefault(monitor)
	t.Cleanup(func() { loggerpkg.SetDefault(previousLogger) })

	sess := session.New().WithWorkspaceRoot("session-workspace")
	rt := New(sess, &providerPortStub{})

	executor, ok := rt.toolExecutor.(*toolExecutor)
	if !ok {
		t.Fatalf("tool executor type = %T, want *toolExecutor", rt.toolExecutor)
	}
	if executor.baseDir != workspace {
		t.Fatalf("tool executor workspace = %q, want cwd %q", executor.baseDir, workspace)
	}
	if rt.logger != monitor {
		t.Fatalf("logger = %#v, want process default", rt.logger)
	}
	if got := sess.WorkspaceRoot(); got != "session-workspace" {
		t.Fatalf("session workspace = %q, legacy New must not overwrite it", got)
	}
}
