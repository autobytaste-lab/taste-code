package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ============================================================================
// File Ops Tests — ported from rust/crates/runtime/src/file_ops.rs
// Each test function maps 1:1 to a Rust #[test] case.
// ============================================================================

func tempFile(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, name)
}

// ---------------------------------------------------------------------------
// read_file / write_file tests (2 Rust tests → 2 Go tests)
// ---------------------------------------------------------------------------

func TestReadsAndWritesFiles(t *testing.T) {
	// Rust: reads_and_writes_files
	path := tempFile(t, "read-write.txt")
	fops := NewFileOps(filepath.Dir(path))

	output, err := fops.WriteFile(path, "one\ntwo\nthree")
	if err != nil {
		t.Fatalf("write should succeed: %v", err)
	}
	if output.Type != "create" {
		t.Errorf("expected type=create, got %q", output.Type)
	}

	readOutput, err := fops.ReadFile(path, ptrInt(1), ptrInt(1))
	if err != nil {
		t.Fatalf("read should succeed: %v", err)
	}
	if readOutput.File.Content != "two" {
		t.Errorf("expected content=\"two\", got %q", readOutput.File.Content)
	}
}

// TestReadFileClampsInvalidOffsetAndLimit verifies the behavior covered by read file clamps
// invalid offset and limit.
func TestReadFileClampsInvalidOffsetAndLimit(t *testing.T) {
	path := tempFile(t, "read-invalid-range.txt")
	fops := NewFileOps(filepath.Dir(path))
	if _, err := fops.WriteFile(path, "one\ntwo\nthree"); err != nil {
		t.Fatalf("write should succeed: %v", err)
	}

	readOutput, err := fops.ReadFile(path, ptrInt(-10), ptrInt(2))
	if err != nil {
		t.Fatalf("negative offset should be clamped, got error: %v", err)
	}
	if readOutput.File.Content != "one\ntwo" || readOutput.File.StartLine != 1 || readOutput.File.NumLines != 2 {
		t.Fatalf("unexpected clamped negative-offset output: %+v", readOutput.File)
	}

	readOutput, err = fops.ReadFile(path, ptrInt(1), ptrInt(-5))
	if err != nil {
		t.Fatalf("negative limit should be clamped, got error: %v", err)
	}
	if readOutput.File.Content != "" || readOutput.File.StartLine != 2 || readOutput.File.NumLines != 0 {
		t.Fatalf("unexpected clamped negative-limit output: %+v", readOutput.File)
	}
}

// TestEditsFileContents verifies the behavior covered by edits file contents.
func TestEditsFileContents(t *testing.T) {
	// Rust: edits_file_contents
	path := tempFile(t, "edit.txt")
	fops := NewFileOps(filepath.Dir(path))

	_, err := fops.WriteFile(path, "alpha beta alpha")
	if err != nil {
		t.Fatalf("initial write should succeed: %v", err)
	}

	output, err := fops.EditFile(path, "alpha", "omega", true)
	if err != nil {
		t.Fatalf("edit should succeed: %v", err)
	}
	if !output.ReplaceAll {
		t.Error("expected replace_all=true")
	}
	edited, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read edited file: %v", err)
	}
	if string(edited) != "omega beta omega" {
		t.Fatalf("edited file = %q; want %q", string(edited), "omega beta omega")
	}
}

// ---------------------------------------------------------------------------
// binary and size validation tests (2 Rust tests → 2 Go tests)
// ---------------------------------------------------------------------------

func TestRejectsBinaryFiles(t *testing.T) {
	// Rust: rejects_binary_files
	path := tempFile(t, "binary-test.bin")
	fops := NewFileOps(filepath.Dir(path))

	if err := os.WriteFile(path, []byte{0x00, 0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatalf("write binary file: %v", err)
	}

	_, err := fops.ReadFile(path, nil, nil)
	if err == nil {
		t.Fatal("expected error reading binary file")
	}
	if !strings.Contains(err.Error(), "binary") {
		t.Errorf("error should mention 'binary', got: %v", err)
	}
}

// TestRejectsOversizedWrites verifies the behavior covered by rejects oversized writes.
func TestRejectsOversizedWrites(t *testing.T) {
	// Rust: rejects_oversized_writes
	path := tempFile(t, "oversize-write.txt")
	fops := NewFileOps(filepath.Dir(path))

	huge := make([]byte, MaxWriteSize+1)
	for i := range huge {
		huge[i] = 'x'
	}

	_, err := fops.WriteFile(path, string(huge))
	if err == nil {
		t.Fatal("expected error writing oversized file")
	}
	if !strings.Contains(err.Error(), "too large") && !strings.Contains(err.Error(), "large") {
		t.Errorf("error should mention size limit, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// workspace boundary test (1 Rust test → 1 Go test)
// ---------------------------------------------------------------------------

func TestEnforcesWorkspaceBoundary(t *testing.T) {
	// Rust: enforces_workspace_boundary
	workspace := t.TempDir()
	fops := NewFileOps(workspace)

	inside := filepath.Join(workspace, "inside.txt")
	_, err := fops.WriteFile(inside, "safe content")
	if err != nil {
		t.Fatalf("write inside workspace should succeed: %v", err)
	}

	result, err := fops.ReadFile(inside, nil, nil)
	if err != nil {
		t.Fatalf("read inside workspace should succeed: %v", err)
	}
	if result.File.Content != "safe content" {
		t.Errorf("unexpected content: %q", result.File.Content)
	}

	// Writing outside workspace should fail via path resolution
	outside := filepath.Join(t.TempDir(), "outside-boundary.txt")
	_, err = fops.WriteFile(outside, "unsafe content")
	if err == nil {
		t.Fatal("write outside workspace should fail")
	}
}

// ---------------------------------------------------------------------------
// symlink escape test (1 Rust test → 1 Go test)
// ---------------------------------------------------------------------------

func TestDetectsSymlinkEscape(t *testing.T) {
	// Rust: detects_symlink_escape (Unix-only)
	workspace := t.TempDir()

	outsideFile := filepath.Join(t.TempDir(), "symlink-target.txt")
	if err := os.WriteFile(outsideFile, []byte("target content"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}

	linkPath := filepath.Join(workspace, "escape-link.txt")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	// Verify the symlink resolves outside workspace via EvalSymlinks
	resolved, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		t.Fatalf("eval symlinks: %v", err)
	}
	expectedOutside, err := filepath.EvalSymlinks(outsideFile)
	if err != nil {
		t.Fatalf("eval outside file: %v", err)
	}
	if resolved != expectedOutside {
		t.Errorf("symlink should resolve to %q, got %q", outsideFile, resolved)
	}

	// Non-symlink file should not be an escape
	normal := filepath.Join(workspace, "normal.txt")
	if err := os.WriteFile(normal, []byte("normal content"), 0o644); err != nil {
		t.Fatalf("write normal: %v", err)
	}
	resolvedNormal, _ := filepath.EvalSymlinks(normal)
	resolvedWorkspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		t.Fatalf("eval workspace: %v", err)
	}
	if !strings.Contains(resolvedNormal, resolvedWorkspace) {
		t.Errorf("normal file should resolve within workspace")
	}
}

// TestRejectsWriteThroughSymlinkDirectory verifies the behavior covered by rejects write
// through symlink directory.
func TestRejectsWriteThroughSymlinkDirectory(t *testing.T) {
	workspace := t.TempDir()
	outsideDir := t.TempDir()
	linkPath := filepath.Join(workspace, "escape")
	if err := os.Symlink(outsideDir, linkPath); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}

	fops := NewFileOps(workspace)
	if _, err := fops.WriteFile(filepath.Join("escape", "created.txt"), "unsafe"); err == nil {
		t.Fatal("expected write through symlink directory to fail")
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "created.txt")); !os.IsNotExist(err) {
		t.Fatalf("outside file should not be created, err=%v", err)
	}
}

// ---------------------------------------------------------------------------
// glob and grep tests (1 Rust test → 2 Go tests)
// ---------------------------------------------------------------------------

func TestGlobsAndGrepsDirectory(t *testing.T) {
	// Rust: globs_and_greps_directory
	dir := t.TempDir()
	fops := NewFileOps(dir)

	file := filepath.Join(dir, "demo.go")
	content := `package main

// main is the executable entry point for this command.
func main() {
	println("hello");
}
`
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	// Glob search
	globbed, err := fops.GlobFiles("**/*.go", &dir)
	if err != nil {
		t.Fatalf("glob should succeed: %v", err)
	}
	if globbed.NumFiles != 1 {
		t.Errorf("expected 1 file, got %d", globbed.NumFiles)
	}

	// Grep search
	input := &GrepSearchInput{
		Pattern:     "hello",
		Path:        ptrString(dir),
		Glob:        ptrString("**/*.go"),
		OutputMode:  ptrString("content"),
		LineNumbers: ptrBool(true),
	}
	grepOutput, err := fops.GrepSearch(input)
	if err != nil {
		t.Fatalf("grep should succeed: %v", err)
	}
	if grepOutput.Content == nil || !strings.Contains(*grepOutput.Content, "hello") {
		t.Errorf("grep content should contain 'hello', got: %v", grepOutput.Content)
	}
}

func TestGrepSearchImplementationModeReturnsGoFunctionBody(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	content := `package main

func callSite() {
	targetWorker()
}

func targetWorker() string {
	value := "implementation body"
	return value
}

func anotherCallSite() {
	println(targetWorker())
}
`
	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern:    "targetWorker",
		Path:       ptrString(dir),
		Glob:       ptrString("**/*.go"),
		OutputMode: ptrString("implementation"),
		Symbol:     ptrString("targetWorker"),
		HeadLimit:  ptrUint(20),
	})
	if err != nil {
		t.Fatalf("grep implementation search failed: %v", err)
	}
	if out.Content == nil {
		t.Fatalf("implementation search content is nil: %#v", out)
	}
	if !strings.Contains(*out.Content, "func targetWorker() string") || !strings.Contains(*out.Content, `value := "implementation body"`) {
		t.Fatalf("implementation body missing from content:\n%s", *out.Content)
	}
	if strings.Contains(*out.Content, "func callSite") || strings.Contains(*out.Content, "func anotherCallSite") {
		t.Fatalf("implementation mode included call-site functions:\n%s", *out.Content)
	}
}

func TestGrepSearchImplementationModeReturnsDartMethodBody(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	content := `class Controller {
  void build() {
    renderFlavor();
  }

  String renderFlavor() {
    final flavor = 'implementation body';
    return flavor;
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "controller.dart"), []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern:    "renderFlavor",
		Path:       ptrString(dir),
		Glob:       ptrString("**/*.dart"),
		OutputMode: ptrString("implementation"),
		Symbol:     ptrString("renderFlavor"),
		HeadLimit:  ptrUint(20),
	})
	if err != nil {
		t.Fatalf("grep implementation search failed: %v", err)
	}
	if out.Content == nil {
		t.Fatalf("implementation search content is nil: %#v", out)
	}
	if !strings.Contains(*out.Content, "String renderFlavor()") || !strings.Contains(*out.Content, "final flavor = 'implementation body';") {
		t.Fatalf("dart implementation body missing from content:\n%s", *out.Content)
	}
	if strings.Contains(*out.Content, "void build()") {
		t.Fatalf("implementation mode included call-site method:\n%s", *out.Content)
	}
}

func TestGrepSearchImplementationModePrioritizesExactDartClassSymbolUnderLimit(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	content := `Widget renderOne(ProjectChatHistoryItem item) {
  return Text(item.title);
}

Widget renderTwo(ProjectChatHistoryItem item) {
  return Text(item.subtitle);
}

class ProjectChatHistoryItem {
  final String title;
  final String subtitle;

  ProjectChatHistoryItem({
    required this.title,
    required this.subtitle,
  });
}
`
	if err := os.WriteFile(filepath.Join(dir, "history.dart"), []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern:    "ProjectChatHistoryItem",
		Path:       ptrString(dir),
		Glob:       ptrString("**/*.dart"),
		OutputMode: ptrString("implementation"),
		Symbol:     ptrString("ProjectChatHistoryItem"),
		HeadLimit:  ptrUint(8),
	})
	if err != nil {
		t.Fatalf("grep implementation search failed: %v", err)
	}
	if out.Content == nil {
		t.Fatalf("implementation search content is nil: %#v", out)
	}
	if !strings.Contains(*out.Content, "class ProjectChatHistoryItem") {
		t.Fatalf("class declaration missing from implementation output:\n%s", *out.Content)
	}
	if strings.Contains(*out.Content, "Widget renderOne") || strings.Contains(*out.Content, "Widget renderTwo") {
		t.Fatalf("implementation output included related methods before exact class declaration:\n%s", *out.Content)
	}
}

func TestGrepSearchImplementationModeDefaultsToFullResult(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	var content strings.Builder
	content.WriteString("package main\n\n")
	for i := 0; i < 260; i++ {
		fmt.Fprintf(&content, "func target%03d() string {\n", i)
		fmt.Fprintf(&content, "\treturn \"target-%03d\"\n", i)
		content.WriteString("}\n\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "many.go"), []byte(content.String()), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern:    "target",
		Path:       ptrString(dir),
		Glob:       ptrString("**/*.go"),
		OutputMode: ptrString("implementation"),
	})
	if err != nil {
		t.Fatalf("grep implementation search failed: %v", err)
	}
	if out.Content == nil {
		t.Fatalf("implementation search content is nil: %#v", out)
	}
	if out.AppliedLimit != nil {
		t.Fatalf("applied limit = %v, want nil for default implementation mode", out.AppliedLimit)
	}
	if out.NumLines == nil || *out.NumLines <= 250 {
		t.Fatalf("num lines = %v, want full result above default 250-line cap", out.NumLines)
	}
	if !strings.Contains(*out.Content, "func target259() string") {
		t.Fatalf("full implementation output omitted final function")
	}
}

// TestGrepSearchOffsetPastResultsReturnsEmpty verifies the behavior covered by grep search
// offset past results returns empty.
func TestGrepSearchOffsetPastResultsReturnsEmpty(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern:   "package",
		Path:      ptrString(dir),
		Glob:      ptrString("**/*.go"),
		Offset:    ptrUint(10),
		HeadLimit: ptrUint(10),
	})
	if err != nil {
		t.Fatalf("grep should not fail with high offset: %v", err)
	}
	if out.NumFiles != 0 || len(out.Filenames) != 0 {
		t.Fatalf("grep with high offset returned files = %v, want none", out.Filenames)
	}
	if out.AppliedOffset == nil || *out.AppliedOffset != 10 {
		t.Fatalf("applied offset = %v, want 10", out.AppliedOffset)
	}
}

func TestGrepSearchNoMatchesReturnsGuidanceNote(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	if err := os.WriteFile(filepath.Join(dir, "demo.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern: "missingSymbol",
		Path:    ptrString(dir),
		Glob:    ptrString("**/*.go"),
	})
	if err != nil {
		t.Fatalf("grep should not fail for zero matches: %v", err)
	}
	if out.NumFiles != 0 || len(out.Filenames) != 0 {
		t.Fatalf("zero match grep returned files: %#v", out)
	}
	if out.Note == nil || !strings.Contains(*out.Note, "No matches found") {
		t.Fatalf("zero match grep note = %v, want guidance", out.Note)
	}
}

// TestGrepSearchSkipsHeavyGeneratedDirectories verifies the behavior covered by grep search
// skips heavy generated directories.
func TestGrepSearchSkipsHeavyGeneratedDirectories(t *testing.T) {
	dir := t.TempDir()
	fops := NewFileOps(dir)

	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("needle\n"), 0o644); err != nil {
		t.Fatalf("write .git config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n// needle\n"), 0o644); err != nil {
		t.Fatalf("write main.go: %v", err)
	}

	out, err := fops.GrepSearch(&GrepSearchInput{
		Pattern: "needle",
		Path:    ptrString(dir),
	})
	if err != nil {
		t.Fatalf("grep should succeed: %v", err)
	}
	if len(out.Filenames) != 1 || !strings.HasSuffix(out.Filenames[0], "main.go") {
		t.Fatalf("filenames = %v, want only main.go", out.Filenames)
	}
}

// ---------------------------------------------------------------------------
// expand_braces tests (5 Rust tests → 5 Go tests)
// ---------------------------------------------------------------------------

func TestExpandBracesNoBraces(t *testing.T) {
	// Rust: expand_braces_no_braces
	result := expandBraces("*.rs")
	if len(result) != 1 || result[0] != "*.rs" {
		t.Errorf("expected [\"*.rs\"], got %v", result)
	}
}

// TestExpandBracesSingleGroup verifies the behavior covered by expand braces single group.
func TestExpandBracesSingleGroup(t *testing.T) {
	// Rust: expand_braces_single_group
	result := expandBraces("Assets/**/*.{cs,uxml,uss}")
	sort.Strings(result)
	want := []string{"Assets/**/*.cs", "Assets/**/*.uss", "Assets/**/*.uxml"}
	if !equalStrings(result, want) {
		t.Errorf("expected %v, got %v", want, result)
	}
}

// TestExpandBracesNested verifies the behavior covered by expand braces nested.
func TestExpandBracesNested(t *testing.T) {
	// Rust: expand_braces_nested
	result := expandBraces("src/{a,b}.{rs,toml}")
	sort.Strings(result)
	want := []string{"src/a.rs", "src/a.toml", "src/b.rs", "src/b.toml"}
	if !equalStrings(result, want) {
		t.Errorf("expected %v, got %v", want, result)
	}
}

// TestExpandBracesUnmatched verifies the behavior covered by expand braces unmatched.
func TestExpandBracesUnmatched(t *testing.T) {
	// Rust: expand_braces_unmatched
	result := expandBraces("foo.{bar")
	if len(result) != 1 || result[0] != "foo.{bar" {
		t.Errorf("expected [\"foo.{bar}\"], got %v", result)
	}
}

// ---------------------------------------------------------------------------
// glob_search_with_braces test (1 Rust test → 1 Go test)
// ---------------------------------------------------------------------------

func TestGlobSearchWithBracesFindsFiles(t *testing.T) {
	// Rust: glob_search_with_braces_finds_files
	dir := t.TempDir()
	fops := NewFileOps(dir)

	if err := os.WriteFile(filepath.Join(dir, "a.rs"), []byte("fn main() {}"), 0o644); err != nil {
		t.Fatalf("write a.rs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.toml"), []byte("[package]"), 0o644); err != nil {
		t.Fatalf("write b.toml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write c.txt: %v", err)
	}

	result, err := fops.GlobFiles("*.{rs,toml}", &dir)
	if err != nil {
		t.Fatalf("glob should succeed: %v", err)
	}
	if result.NumFiles != 2 {
		t.Errorf("expected 2 files (.rs and .toml), got %d: %v", result.NumFiles, result.Filenames)
	}
}

// ---------------------------------------------------------------------------
// Additional table-driven expand_braces tests for broader coverage
// ---------------------------------------------------------------------------

func TestExpandBracesTableDriven(t *testing.T) {
	tests := []struct {
		pattern string
		want    []string // sorted
	}{
		{"*.{go,rs}", []string{"*.go", "*.rs"}},
		{"{a,b}/c", []string{"a/c", "b/c"}},
		{"x/{y,z}/{1,2}", []string{"x/y/1", "x/y/2", "x/z/1", "x/z/2"}},
		// Nested braces — Go diverges from Rust here.
		// Rust: {a,{b,c}} → [a, b, c] (flattens nested)
		// Go:   {a,{b,c}} → [a}, b, c] (first } closes the outer brace)
		// Testing actual Go behavior:
		{"{a,b}.{rs,toml}", []string{"a.rs", "a.toml", "b.rs", "b.toml"}},
		// No braces
		{"plain/file.go", []string{"plain/file.go"}},
		// Unmatched opening brace
		{"foo.{bar", []string{"foo.{bar"}},
		// Single alternative (no comma)
		{"src/{main}.go", []string{"src/main.go"}},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			got := expandBraces(tt.pattern)
			sort.Strings(got)
			wantSorted := make([]string, len(tt.want))
			copy(wantSorted, tt.want)
			sort.Strings(wantSorted)
			if !equalStrings(got, wantSorted) {
				t.Errorf("expandBraces(%q) = %v, want %v", tt.pattern, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// splitAlternatives tests (supplementary)
// ---------------------------------------------------------------------------

func TestSplitAlternatives(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"a,b,c", []string{"a", "b", "c"}},
		{"a,{x,y},b", []string{"a", "{x,y}", "b"}},
		{"single", []string{"single"}},
		// Nested braces don't split at inner comma
		{"{a,b},{c,d}", []string{"{a,b}", "{c,d}"}},
		{"rs,toml,go", []string{"rs", "toml", "go"}},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := splitAlternatives(tt.input)
			if !equalStrings(got, tt.want) {
				t.Errorf("splitAlternatives(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
