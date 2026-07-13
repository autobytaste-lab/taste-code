// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tastecodeapp

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
)

// handleInitCommand implements the handle init command operation.
func handleInitCommand() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get current directory: %v\n", err)
		os.Exit(1)
	}

	// Detect project type and repo status
	repoRoot, isGitRepo := detectGitRepo(cwd)
	detection := detectStack(cwd)

	fmt.Println("tastecode-go init")
	fmt.Printf("  Directory: %s\n", cwd)
	if isGitRepo {
		fmt.Printf("  Git root:  %s\n", repoRoot)
	} else {
		fmt.Println("  Git:       not a git repository (run 'git init' first)")
	}
	if detection.languages != "" {
		fmt.Printf("  Languages: %s\n", detection.languages)
	}
	if detection.frameworks != "" {
		fmt.Printf("  Frameworks: %s\n", detection.frameworks)
	}

	// Create .tastecode directory structure
	tasteCodeDir := filepath.Join(cwd, ".tastecode")
	if err := os.MkdirAll(tasteCodeDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create .tastecode: %v\n", err)
		os.Exit(1)
	}

	// Create default settings.json if it doesn't exist
	settingsPath := filepath.Join(tasteCodeDir, "settings.json")
	if _, err := os.Stat(settingsPath); os.IsNotExist(err) {
		if err := os.WriteFile(settingsPath, []byte(config.DefaultSettingsJSON), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create settings.json: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .tastecode/settings.json\n")
	} else {
		fmt.Println("  Skipped:   .tastecode/settings.json (already exists)")
	}

	// Create .tastecode.json if it doesn't exist (permissions config at repo root)
	tastecodeJSONPath := filepath.Join(cwd, ".tastecode.json")
	if _, err := os.Stat(tastecodeJSONPath); os.IsNotExist(err) {
		defaultTastecodeJSON := `{
  "permissions": {
    "defaultMode": "dontAsk"
  }
}
`
		if err := os.WriteFile(tastecodeJSONPath, []byte(defaultTastecodeJSON), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create .tastecode.json: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .tastecode.json\n")
	} else {
		fmt.Println("  Skipped:   .tastecode.json (already exists)")
	}

	// Ensure .gitignore has TasteCode entries
	status, err := ensureGitignoreEntries(filepath.Join(cwd, ".gitignore"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to update .gitignore: %v\n", err)
		os.Exit(1)
	} else if status == initStatusCreated {
		fmt.Printf("  Created:   .gitignore (TasteCode entries)\n")
	} else if status == initStatusUpdated {
		fmt.Println("  Updated:   .gitignore (added TasteCode entries)")
	} else {
		fmt.Println("  Skipped:   .gitignore (already has entries)")
	}

	// Create CLAUDE.md if it doesn't exist — use enhanced template with stack detection.
	claudeMDPath := filepath.Join(cwd, "CLAUDE.md")
	if _, err := os.Stat(claudeMDPath); os.IsNotExist(err) {
		content := renderInitClaudeMd(cwd, &detection)
		if err := os.WriteFile(claudeMDPath, []byte(content), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create CLAUDE.md: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   CLAUDE.md\n")
	} else {
		fmt.Println("  Skipped:   CLAUDE.md (already exists)")
	}

	// Create .claude/skills directory if it doesn't exist
	skillsDir := filepath.Join(cwd, ".claude", "skills")
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		if err := os.MkdirAll(skillsDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to create .claude/skills: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("  Created:   .claude/skills/\n")
	} else {
		fmt.Println("  Skipped:   .claude/skills/ (already exists)")
	}

	fmt.Println("\nInitialization complete. Review and tailor the generated guidance.")
}

// InitStatus tracks whether an artifact was created, updated, or skipped.
type initStatus int

const (
	initStatusCreated = iota + 1
	initStatusUpdated
	initStatusSkipped
)

// initStatus.label implements the label operation for the initStatus receiver.
func (s initStatus) label() string {
	switch s {
	case initStatusCreated:
		return "created"
	case initStatusUpdated:
		return "updated"
	default:
		return "skipped (already exists)"
	}
}

// stackDetection holds the results of repo language/framework detection.
type stackDetection struct {
	languages  string
	frameworks string
	rustWs     bool
	rustRoot   bool
	python     bool
	node       bool
	ts         bool
	nextjs     bool
	react      bool
	vite       bool
	nest       bool
	srcDir     bool
	testsDir   bool
}

// detectStack inspects the repository and returns a summary of detected languages and frameworks.
func detectStack(cwd string) stackDetection {
	d := stackDetection{}
	d.rustWs = fileExists(filepath.Join(cwd, "rust", "Cargo.toml"))
	d.rustRoot = fileExists(filepath.Join(cwd, "Cargo.toml"))
	d.python = fileExists(filepath.Join(cwd, "pyproject.toml")) ||
		fileExists(filepath.Join(cwd, "requirements.txt")) ||
		fileExists(filepath.Join(cwd, "setup.py"))
	d.node = fileExists(filepath.Join(cwd, "package.json"))

	d.ts = fileExists(filepath.Join(cwd, "tsconfig.json"))

	// Read package.json for framework markers.
	if pkgJSON, err := os.ReadFile(filepath.Join(cwd, "package.json")); err == nil {
		lower := strings.ToLower(string(pkgJSON))
		d.ts = d.ts || strings.Contains(lower, "typescript")
		d.nextjs = strings.Contains(lower, `"next"`)
		d.react = strings.Contains(lower, `"react"`)
		d.vite = strings.Contains(lower, `"vite"`)
		d.nest = strings.Contains(lower, "@nestjs")
	}

	d.srcDir = fileExists(filepath.Join(cwd, "src")) // is_dir check via Stat
	d.testsDir = fileExists(filepath.Join(cwd, "tests"))

	// Build language list.
	var langs []string
	if d.rustWs || d.rustRoot {
		langs = append(langs, "Rust")
	}
	if d.python {
		langs = append(langs, "Python")
	}
	if d.ts {
		langs = append(langs, "TypeScript")
	} else if d.node {
		langs = append(langs, "JavaScript/Node.js")
	}
	d.languages = strings.Join(langs, ", ")

	// Build framework list.
	var fw []string
	if d.nextjs {
		fw = append(fw, "Next.js")
	}
	if d.react && !d.nextjs {
		fw = append(fw, "React")
	}
	if d.vite {
		fw = append(fw, "Vite")
	}
	if d.nest {
		fw = append(fw, "NestJS")
	}
	d.frameworks = strings.Join(fw, ", ")

	return d
}

// gitignoreComment is the header added to .gitignore.
const gitignoreComment = "# TasteCode local artifacts"

// gitignoreEntries are the entries appended to .gitignore.
var gitignoreEntries = []string{
	".tastecode/settings.local.json",
	".tastecode/sessions/",
	".tastecodewhip/",
}

// ensureGitignoreEntries creates or appends TasteCode entries to .gitignore.
func ensureGitignoreEntries(path string) (initStatus, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		lines := []string{gitignoreComment}
		for _, e := range gitignoreEntries {
			lines = append(lines, e)
		}
		content := strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return initStatusSkipped, err
		}
		return initStatusCreated, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return initStatusSkipped, err
	}
	existing := strings.Split(string(data), "\n")
	var changed bool

	// Ensure comment exists.
	foundComment := false
	for _, l := range existing {
		if l == gitignoreComment {
			foundComment = true
			break
		}
	}
	if !foundComment {
		existing = append(existing, gitignoreComment)
		changed = true
	}

	// Ensure each entry exists.
	for _, e := range gitignoreEntries {
		found := false
		for _, l := range existing {
			if l == e {
				found = true
				break
			}
		}
		if !found {
			existing = append(existing, e)
			changed = true
		}
	}

	if !changed {
		return initStatusSkipped, nil
	}

	content := strings.Join(existing, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return initStatusSkipped, err
	}
	return initStatusUpdated, nil
}

// renderInitClaudeMd generates an enhanced CLAUDE.md with stack detection.
func renderInitClaudeMd(cwd string, d *stackDetection) string {
	name := filepath.Base(cwd)
	var sb strings.Builder

	sb.WriteString("# CLAUDE.md — " + name + "\n")
	sb.WriteString("\nThis file provides guidance to TasteCode (clawcode.dev) when working with code in this repository.\n")
	sb.WriteString("\n## Detected stack\n")
	if d.languages == "" {
		sb.WriteString("- No specific language markers were detected yet; document the primary language and verification commands once the project structure settles.\n")
	} else {
		sb.WriteString(fmt.Sprintf("- Languages: %s.\n", d.languages))
	}
	if d.frameworks == "" {
		sb.WriteString("- Frameworks/tooling markers: none detected from the supported starter markers.\n")
	} else {
		sb.WriteString(fmt.Sprintf("- Frameworks/tooling markers: %s.\n", d.frameworks))
	}

	// Verification commands.
	var verifications []string
	if d.rustWs {
		verifications = append(verifications, "  - Run Rust verification from `rust/`: `cargo fmt`, `cargo clippy --workspace --all-targets -- -D warnings`, `cargo test --workspace`")
	} else if d.rustRoot {
		verifications = append(verifications, "  - Run Rust verification from the repo root: `cargo fmt`, `cargo clippy --workspace --all-targets -- -D warnings`, `cargo test --workspace`")
	}
	if d.python {
		if fileExists(filepath.Join(cwd, "pyproject.toml")) {
			verifications = append(verifications, "  - Run the Python project checks declared in `pyproject.toml` (for example: `pytest`, `ruff check`, and `mypy` when configured).")
		} else {
			verifications = append(verifications, "  - Run the repo's Python test/lint commands before shipping changes.")
		}
	}
	if d.node {
		verifications = append(verifications, "  - Run the JavaScript/TypeScript checks from `package.json` before shipping changes (`npm test`, `npm run lint`, `npm run build`, or the repo equivalent).")
	}
	if d.testsDir && d.srcDir {
		verifications = append(verifications, "  - `src/` and `tests/` are both present; update both surfaces together when behavior changes.")
	}

	if len(verifications) > 0 {
		sb.WriteString("\n## Verification\n")
		for _, v := range verifications {
			sb.WriteString(v + "\n")
		}
	}

	// Repository shape.
	var shapes []string
	if d.rustWs || fileExists(filepath.Join(cwd, "rust")) {
		shapes = append(shapes, "  - `rust/` contains the Rust workspace and active CLI/runtime implementation.")
	}
	if d.srcDir {
		shapes = append(shapes, "  - `src/` contains source files that should stay consistent with generated guidance and tests.")
	}
	if d.testsDir {
		shapes = append(shapes, "  - `tests/` contains validation surfaces that should be reviewed alongside code changes.")
	}

	if len(shapes) > 0 {
		sb.WriteString("\n## Repository shape\n")
		for _, s := range shapes {
			sb.WriteString(s + "\n")
		}
	}

	// Framework notes.
	var fnotes []string
	if d.nextjs {
		fnotes = append(fnotes, "  - Next.js detected: preserve routing/data-fetching conventions and verify production builds after changing app structure.")
	}
	if d.react && !d.nextjs {
		fnotes = append(fnotes, "  - React detected: keep component behavior covered with focused tests and avoid unnecessary prop/API churn.")
	}
	if d.vite {
		fnotes = append(fnotes, "  - Vite detected: validate the production bundle after changing build-sensitive configuration or imports.")
	}
	if d.nest {
		fnotes = append(fnotes, "  - NestJS detected: keep module/provider boundaries explicit and verify controller/service wiring after refactors.")
	}

	if len(fnotes) > 0 {
		sb.WriteString("\n## Framework notes\n")
		for _, f := range fnotes {
			sb.WriteString(f + "\n")
		}
	}

	// Working agreement.
	sb.WriteString("\n## Working agreement\n")
	sb.WriteString("- Prefer small, reviewable changes and keep generated bootstrap files aligned with actual repo workflows.\n")
	sb.WriteString("- Keep shared defaults in `.tastecode.json`; reserve `.tastecode/settings.local.json` for machine-local overrides.\n")
	sb.WriteString("- Do not overwrite existing `CLAUDE.md` content automatically; update it intentionally when repo workflows change.\n")

	return sb.String()
}

// detectGitRepo checks if cwd is inside a git repository and returns the repo root.
func detectGitRepo(cwd string) (string, bool) {
	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break // reached filesystem root
		}
		dir = parent
	}

	// Try git rev-parse as fallback (handles worktrees, etc.)
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = cwd
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output)), true
	}
	return "", false
}

// detectProjectType identifies the type of project in the given directory.
func detectProjectType(cwd string) string {
	switch {
	case fileExists(filepath.Join(cwd, "Cargo.toml")):
		return "Rust"
	case fileExists(filepath.Join(cwd, "go.mod")):
		return "Go"
	case fileExists(filepath.Join(cwd, "package.json")):
		return "Node.js/JavaScript"
	case fileExists(filepath.Join(cwd, "pyproject.toml")) || fileExists(filepath.Join(cwd, "setup.py")):
		return "Python"
	case fileExists(filepath.Join(cwd, "pom.xml")):
		return "Java (Maven)"
	case fileExists(filepath.Join(cwd, "build.gradle")):
		return "Java (Gradle)"
	case fileExists(filepath.Join(cwd, "Gemfile")):
		return "Ruby"
	default:
		return "Unknown"
	}
}

// fileExists checks if a file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
