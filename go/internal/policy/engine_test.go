package policy

import (
	"testing"
)

func TestDefaultPolicy(t *testing.T) {
	p := DefaultPolicy()

	if p.DefaultAction != ActionAllow {
		t.Errorf("default action = %q, want %q", p.DefaultAction, ActionAllow)
	}

	// Bash should be denied by default in the default policy
	if p.CheckPermission(PermissionBash, "") {
		t.Error("bash should be denied by default")
	}

	// Read file should be allowed (default action)
	if !p.CheckPermission(PermissionReadFile, "") {
		t.Error("read_file should be allowed by default")
	}

	// Write file should be allowed (default action)
	if !p.CheckPermission(PermissionWriteFile, "") {
		t.Error("write_file should be allowed by default")
	}
}

func TestCheckPermission(t *testing.T) {
	p := &Policy{DefaultAction: ActionDeny}

	tests := []struct {
		name    string
		perm    Permission
		pattern string
		want    bool
	}{
		{"deny bash", PermissionBash, "", false},
		{"deny glob_search without rule", PermissionGlobSearch, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if p.CheckPermission(tt.perm, tt.pattern) != tt.want {
				t.Errorf("CheckPermission(%q, %q) = %v, want %v", tt.perm, tt.pattern, !tt.want, tt.want)
			}
		})
	}

	// Add explicit allow rule for read_file — should override default deny
	p.AllowPermission(PermissionReadFile, "")
	if !p.CheckPermission(PermissionReadFile, "") {
		t.Error("read_file should be allowed after adding allow rule")
	}
}

func TestCheckPermissionWithPattern(t *testing.T) {
	p := &Policy{DefaultAction: ActionAllow}
	p.DenyPermission(PermissionBash, "rm -rf *")

	// Exact pattern match
	if p.CheckPermission(PermissionBash, "rm -rf /tmp/test") {
		t.Error("bash should be denied for matching pattern")
	}

	// Non-matching pattern — falls back to default allow
	if !p.CheckPermission(PermissionBash, "ls -la") {
		t.Error("bash should be allowed for non-matching pattern")
	}

	// Wildcard pattern
	p2 := &Policy{DefaultAction: ActionAllow}
	p2.DenyPermission(PermissionWriteFile, "*.go")

	if p2.CheckPermission(PermissionWriteFile, "main.go") {
		t.Error("write_file should be denied for *.go pattern")
	}

	if !p2.CheckPermission(PermissionWriteFile, "readme.md") {
		t.Error("write_file should be allowed for non-matching extension")
	}
}

func TestAllowDenyPermission(t *testing.T) {
	p := DefaultPolicy()

	// Allow bash explicitly
	p.AllowPermission(PermissionBash, "")
	if !p.CheckPermission(PermissionBash, "") {
		t.Error("bash should be allowed after explicit allow")
	}

	// Deny read_file explicitly
	p.DenyPermission(PermissionReadFile, "/etc/*")
	if p.CheckPermission(PermissionReadFile, "/etc/passwd") {
		t.Error("read_file should be denied for /etc/* pattern")
	}

	// Non-matching path falls back to default allow
	if !p.CheckPermission(PermissionReadFile, "./main.go") {
		t.Error("read_file should be allowed for non-matching path")
	}
}

func TestMatchesPattern(t *testing.T) {
	tests := []struct {
		pattern string
		value   string
		want    bool
	}{
		{"*", "anything", true},
		{"", "anything", true},
		{"exact", "exact", true},
		{"exact", "other", false},
		{"*.go", "main.go", true},
		{"*.go", "readme.md", false},
		{"src/*", "src/main.go", true},
		{"src/*", "pkg/main.go", false},
	}

	for _, tt := range tests {
		t.Run(tt.pattern+"-"+tt.value, func(t *testing.T) {
			if got := matchesPattern(tt.pattern, tt.value); got != tt.want {
				t.Errorf("matchesPattern(%q, %q) = %v, want %v", tt.pattern, tt.value, got, tt.want)
			}
		})
	}
}

func TestSimpleGlobMatch(t *testing.T) {
	tests := []struct {
		pattern string
		value   string
		want    bool
	}{
		{"*", "anything", true},
		{"a*b", "axb", true},
		{"a*b", "ab", true},  // * matches zero or more characters
		{"*.txt", "file.txt", true},
		{"src/*test*", "src/test_file.go", true},
	}

	for _, tt := range tests {
		t.Run(tt.pattern+"-"+tt.value, func(t *testing.T) {
			if got := simpleGlobMatch(tt.pattern, tt.value); got != tt.want {
				t.Errorf("simpleGlobMatch(%q, %q) = %v, want %v", tt.pattern, tt.value, got, tt.want)
			}
		})
	}
}

func TestDefaultLanePolicy(t *testing.T) {
	lp := DefaultLanePolicy("my-lane")

	if lp.LaneName != "my-lane" {
		t.Errorf("lane name = %q, want %q", lp.LaneName, "my-lane")
	}

	if lp.BranchPrefix != "claude/" {
		t.Errorf("branch prefix = %q, want %q", lp.BranchPrefix, "claude/")
	}

	if !lp.AutoReconcile {
		t.Error("auto reconcile should be true by default")
	}

	if lp.LockTimeoutSecs != 3600 {
		t.Errorf("lock timeout = %d, want 3600", lp.LockTimeoutSecs)
	}
}

func TestDetectBranchLockCollisions(t *testing.T) {
	// Same lane name should collide (same branch name)
	lanes := []*LanePolicy{
		DefaultLanePolicy("lane-a"),
		DefaultLanePolicy("lane-a"), // duplicate name
	}

	collisions := DetectBranchLockCollisions(lanes)
	if len(collisions) == 0 {
		t.Error("expected collision detection for lanes with same branch name")
	}

	// Different prefixes should not collide
	lanes2 := []*LanePolicy{
		&LanePolicy{LaneName: "lane-a", BranchPrefix: "claude/"},
		&LanePolicy{LaneName: "lane-b", BranchPrefix: "feature/"},
	}

	collisions2 := DetectBranchLockCollisions(lanes2)
	if len(collisions2) != 0 {
		t.Errorf("expected no collisions for different prefixes, got %d", len(collisions2))
	}
}

func TestLanePolicySameName(t *testing.T) {
	lanes := []*LanePolicy{
		DefaultLanePolicy("same-lane"),
		DefaultLanePolicy("same-lane"),
	}

	collisions := DetectBranchLockCollisions(lanes)
	if len(collisions) == 0 {
		t.Error("expected collision for same lane name")
	}
}

func TestGitOpsGetCurrentBranch(t *testing.T) {
	git := &GitOps{}
	branch, err := git.GetCurrentBranch()
	if err != nil {
		t.Skipf("git not available: %v", err)
	}
	if branch == "" {
		t.Error("expected non-empty branch name")
	}
}

func TestOptionalString(t *testing.T) {
	nilStr := optionalString("")
	if nilStr != nil {
		t.Error("empty string should return nil pointer")
	}

	s := "test"
	ptr := optionalString(s)
	if ptr == nil || *ptr != s {
		t.Errorf("non-empty string should return valid pointer, got %v", ptr)
	}
}
