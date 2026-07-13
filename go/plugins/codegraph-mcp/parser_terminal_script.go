// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

type terminalScriptParser struct{}

func NewTerminalScriptParser() Parser { return terminalScriptParser{} }

func (terminalScriptParser) Language() string { return "terminal-script" }

func (terminalScriptParser) CanParse(file FileCandidate) bool {
	switch file.Language {
	case "shell", "powershell", "cmd", "terminal-script":
		return true
	default:
		return false
	}
}

var (
	terminalScriptShellSourceRE       = regexp.MustCompile(`^\s*(?:source|\.)\s+([^\s;&|]+)`)
	terminalScriptShellFunctionRE     = regexp.MustCompile(`^\s*(?:function\s+)?([A-Za-z_][A-Za-z0-9_:-]*)\s*(?:\(\s*\))?\s*\{`)
	terminalScriptShellAssignmentRE   = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=`)
	terminalScriptPowerShellImportRE  = regexp.MustCompile(`(?i)^\s*(?:Import-Module|using\s+module)\s+([^\s#]+)`)
	terminalScriptPowerShellFuncRE    = regexp.MustCompile(`(?i)^\s*function\s+([A-Za-z_][A-Za-z0-9_-]*)\s*\{?`)
	terminalScriptPowerShellVarRE     = regexp.MustCompile(`^\s*\$([A-Za-z_][A-Za-z0-9_]*)\s*=`)
	terminalScriptCmdCallRE           = regexp.MustCompile(`(?i)^\s*(?:call\s+)?([^\s]+\.(?:bat|cmd))(?:\s|$)`)
	terminalScriptCmdLabelRE          = regexp.MustCompile(`^\s*:([A-Za-z_][A-Za-z0-9_.-]*)\s*$`)
	terminalScriptCmdSetRE            = regexp.MustCompile(`(?i)^\s*set\s+([A-Za-z_][A-Za-z0-9_]*)=`)
	terminalScriptCommandSubstringsRE = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_.:-]*)\s+(?:[^#;&|]*)`)
)

var terminalScriptKeywords = map[string]bool{
	"if": true, "then": true, "else": true, "elif": true, "fi": true, "for": true, "while": true, "do": true, "done": true,
	"case": true, "esac": true, "function": true, "select": true, "until": true, "in": true, "return": true, "exit": true,
	"echo": true, "printf": true, "cd": true, "export": true, "set": true, "unset": true, "shift": true, "source": true, ".": true,
	"rem": true, "goto": true, "call": true, "powershell": true, "pwsh": true,
}

func (terminalScriptParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
	select {
	case <-ctx.Done():
		return ParsedFile{}, ctx.Err()
	default:
	}
	body, hash, err := readFileForParse(file)
	if err != nil {
		return ParsedFile{}, err
	}
	result := ParsedFile{Path: file.RelPath, Language: file.Language, Hash: hash}
	fileQ := pathQualified("file", file.RelPath)
	lines := splitLines(string(body))
	stem := strings.TrimSuffix(file.RelPath, filepath.Ext(file.RelPath))
	defined := map[string]string{}

	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(strings.ToLower(trimmed), "rem ") || strings.HasPrefix(trimmed, "::") {
			continue
		}

		for _, target := range terminalScriptImports(file.Language, line) {
			result.Edges = append(result.Edges, Edge{Kind: "IMPORTS", SourceQualified: fileQ, TargetQualified: target, Path: file.RelPath, Line: lineNo, Confidence: 0.75, SourceParser: "terminal-script", Evidence: trimmed})
		}

		if name, kind, ok := terminalScriptDefinition(file.Language, line); ok {
			qualified := qname(repo.Name, stem, name)
			defined[name] = qualified
			result.Nodes = append(result.Nodes, Node{Kind: kind, Name: name, QualifiedName: qualified, Path: file.RelPath, Language: file.Language, LineStart: lineNo, LineEnd: lineNo, ParentQualified: fileQ, Confidence: 0.65})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: fileQ, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.65, SourceParser: "terminal-script"})
		}
	}

	for i, line := range lines {
		lineNo := i + 1
		for name, qualified := range defined {
			if terminalScriptLineCalls(line, name) {
				result.Edges = append(result.Edges, Edge{Kind: "CALLS", SourceQualified: fileQ, TargetQualified: qualified, Path: file.RelPath, Line: lineNo, Confidence: 0.45, SourceParser: "terminal-script", Evidence: strings.TrimSpace(line)})
			}
		}
	}

	return result, nil
}

func terminalScriptImports(language, line string) []string {
	var targets []string
	if language == "powershell" {
		if m := terminalScriptPowerShellImportRE.FindStringSubmatch(line); len(m) == 2 {
			targets = append(targets, strings.Trim(m[1], "'\""))
		}
		return targets
	}
	if language == "cmd" {
		if m := terminalScriptCmdCallRE.FindStringSubmatch(line); len(m) == 2 {
			targets = append(targets, strings.Trim(m[1], "'\""))
		}
		return targets
	}
	if m := terminalScriptShellSourceRE.FindStringSubmatch(line); len(m) == 2 {
		targets = append(targets, strings.Trim(m[1], "'\""))
	}
	return targets
}

func terminalScriptDefinition(language, line string) (name, kind string, ok bool) {
	switch language {
	case "powershell":
		if m := terminalScriptPowerShellFuncRE.FindStringSubmatch(line); len(m) == 2 {
			return m[1], "function", true
		}
		if m := terminalScriptPowerShellVarRE.FindStringSubmatch(line); len(m) == 2 {
			return m[1], "variable", true
		}
	case "cmd":
		if m := terminalScriptCmdLabelRE.FindStringSubmatch(line); len(m) == 2 {
			return m[1], "label", true
		}
		if m := terminalScriptCmdSetRE.FindStringSubmatch(line); len(m) == 2 {
			return m[1], "variable", true
		}
	default:
		if m := terminalScriptShellFunctionRE.FindStringSubmatch(line); len(m) == 2 {
			name := m[1]
			if !terminalScriptKeywords[strings.ToLower(name)] {
				return name, "function", true
			}
		}
		if m := terminalScriptShellAssignmentRE.FindStringSubmatch(line); len(m) == 2 {
			return m[1], "variable", true
		}
	}
	return "", "", false
}

func terminalScriptLineCalls(line, name string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return false
	}
	lowerName := strings.ToLower(name)
	if strings.HasPrefix(strings.ToLower(trimmed), lowerName+"()") || strings.HasPrefix(strings.ToLower(trimmed), "function "+lowerName) || strings.HasPrefix(strings.ToLower(trimmed), ":"+lowerName) {
		return false
	}
	if strings.Contains(trimmed, "$"+name) || strings.Contains(strings.ToLower(trimmed), "%"+lowerName+"%") {
		return true
	}
	fields := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ';' || r == '&' || r == '|' || r == '(' || r == ')' || r == '{' || r == '}'
	})
	for _, field := range fields {
		field = strings.Trim(field, "'\"`$@")
		if strings.EqualFold(field, name) {
			return true
		}
	}
	return false
}
