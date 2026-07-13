// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"regexp"
	"strings"
)

type dartParser struct{}

func NewDartParser() Parser { return dartParser{} }

func (dartParser) Language() string { return "dart" }

func (dartParser) CanParse(file FileCandidate) bool { return file.Language == "dart" }

var (
	// Dart import patterns
	dartImportRE   = regexp.MustCompile(`^import\s+['"](.+)['"]`)
	dartShowHideRE = regexp.MustCompile(`(?:show|hide)\s+([\w,]+)`)
	// Dart class/enum/mixin/pattern matching
	dartClassRE     = regexp.MustCompile(`^(?:abstract\s+)?class\s+(\w+)`)
	dartEnumRE      = regexp.MustCompile(`^enum\s+(\w+)`)
	dartMixinRE     = regexp.MustCompile(`^mixin\s+(\w+)`)
	dartExtensionRE = regexp.MustCompile(`^extension\s+(\w+)(?:\s+on\s+\w+)?\s*{?\s*$`)
	// Dart function/method patterns (handles async, static, etc.)
	dartFuncRE   = regexp.MustCompile(`^(?:(?:static|final|const|late|@[\w.]+)\s+)*([a-zA-Z_][\w<>,\s]*?)\s+(\w+)\s*\(([^)]*)\)(?:\s*=>)?(?:\s*\{)?`)
	dartMethodRE = regexp.MustCompile(`^(?:(?:static|final|const|late|@[\w.]+)\s+)*([a-zA-Z_][\w<>,\s]*?)\s+(\w+)\s*\(([^)]*)\)(?:\s*=>)?`)
	// Dart field patterns
	dartFieldRE = regexp.MustCompile(`^(?:(?:static|final|const|late|required|@[\w.]+)\s+)*([a-zA-Z_][\w<>,\s]*?)\s+(\w+)\s*[;=]`)
	// Dart implements/extends/mixins/implements patterns
	dartImplementsRE = regexp.MustCompile(`(?:implements|with|extends|on)\s+([\w,\s]+)`)
	// Dart constructor pattern
	dartCtorRE = regexp.MustCompile(`^(\w+)\.\s*(\w+)\s*\(([^)]*)\)`)
	// Dart annotation pattern
	dartAnnotationRE = regexp.MustCompile(`@(\w+)`)
)

func (dartParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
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

	currentClass := ""
	currentEnum := ""
	currentMixin := ""
	currentExtension := ""
	indentLevel := 0

	for i, line := range lines {
		lineNo := i + 1
		stripped := strings.TrimSpace(line)

		// Skip empty lines and comments for structure detection
		if stripped == "" || strings.HasPrefix(stripped, "//") || strings.HasPrefix(stripped, "/*") {
			continue
		}

		// Calculate indentation level (assuming 2 or 4 space indent)
		currentIndent := len(line) - len(strings.TrimLeft(line, " \t"))
		indentLevel = currentIndent / 2 // Normalize to logical indent levels

		// A top-level closing brace ends the current Dart declaration scope. Clear
		// the lightweight context before processing the following top-level symbol so
		// declarations like `void main()` are not attached to the preceding extension
		// or class.
		if currentIndent == 0 && strings.HasPrefix(stripped, "}") {
			currentClass = ""
			currentEnum = ""
			currentMixin = ""
			currentExtension = ""
			continue
		}

		// Check for imports
		if m := dartImportRE.FindStringSubmatch(stripped); len(m) == 2 {
			importPath := m[1]
			result.Edges = append(result.Edges, Edge{
				Kind:            "IMPORTS",
				SourceQualified: fileQ,
				TargetQualified: importPath,
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.95,
				SourceParser:    "dart",
				Evidence:        stripped,
			})

			// Check for show/hide clauses
			if showHide := dartShowHideRE.FindStringSubmatch(stripped); len(showHide) == 2 {
				symbols := strings.Split(showHide[1], ",")
				for _, sym := range symbols {
					sym = strings.TrimSpace(sym)
					if sym != "" && currentClass != "" {
						targetQ := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), currentClass, sym)
						result.Nodes = append(result.Nodes, Node{
							Kind:            "import",
							Name:            sym,
							QualifiedName:   targetQ,
							Path:            file.RelPath,
							Language:        "dart",
							LineStart:       lineNo,
							LineEnd:         lineNo,
							ParentQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), currentClass),
							Confidence:      0.8,
						})
					}
				}
			}
			continue
		}

		// Check for class declarations
		if m := dartClassRE.FindStringSubmatch(stripped); len(m) == 2 {
			className := m[1]
			currentClass = className
			currentEnum = ""
			currentMixin = ""
			currentExtension = ""

			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), className)
			result.Nodes = append(result.Nodes, Node{
				Kind:            "class",
				Name:            className,
				QualifiedName:   qualified,
				Path:            file.RelPath,
				Language:        "dart",
				LineStart:       lineNo,
				LineEnd:         lineNo,
				ParentQualified: fileQ,
				Confidence:      0.95,
			})
			result.Edges = append(result.Edges, Edge{
				Kind:            "CONTAINS",
				SourceQualified: fileQ,
				TargetQualified: qualified,
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.95,
				SourceParser:    "dart",
			})

			// Check for implements/extends/mixins
			if impl := dartImplementsRE.FindStringSubmatch(stripped); len(impl) == 2 {
				implementations := strings.Split(impl[1], ",")
				for _, imp := range implementations {
					imp = strings.TrimSpace(imp)
					if imp != "" && imp != "Object" {
						result.Edges = append(result.Edges, Edge{
							Kind:            "IMPLEMENTS",
							SourceQualified: qualified,
							TargetQualified: imp,
							Path:            file.RelPath,
							Line:            lineNo,
							Confidence:      0.9,
							SourceParser:    "dart",
							Evidence:        stripped,
						})
					}
				}
			}
			continue
		}

		// Check for enum declarations
		if m := dartEnumRE.FindStringSubmatch(stripped); len(m) == 2 {
			enumName := m[1]
			currentClass = ""
			currentEnum = enumName
			currentMixin = ""
			currentExtension = ""

			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), enumName)
			result.Nodes = append(result.Nodes, Node{
				Kind:            "enum",
				Name:            enumName,
				QualifiedName:   qualified,
				Path:            file.RelPath,
				Language:        "dart",
				LineStart:       lineNo,
				LineEnd:         lineNo,
				ParentQualified: fileQ,
				Confidence:      0.95,
			})
			result.Edges = append(result.Edges, Edge{
				Kind:            "CONTAINS",
				SourceQualified: fileQ,
				TargetQualified: qualified,
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.95,
				SourceParser:    "dart",
			})
			continue
		}

		// Check for mixin declarations
		if m := dartMixinRE.FindStringSubmatch(stripped); len(m) == 2 {
			mixinName := m[1]
			currentClass = ""
			currentEnum = ""
			currentMixin = mixinName
			currentExtension = ""

			qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), mixinName)
			result.Nodes = append(result.Nodes, Node{
				Kind:            "mixin",
				Name:            mixinName,
				QualifiedName:   qualified,
				Path:            file.RelPath,
				Language:        "dart",
				LineStart:       lineNo,
				LineEnd:         lineNo,
				ParentQualified: fileQ,
				Confidence:      0.95,
			})
			result.Edges = append(result.Edges, Edge{
				Kind:            "CONTAINS",
				SourceQualified: fileQ,
				TargetQualified: qualified,
				Path:            file.RelPath,
				Line:            lineNo,
				Confidence:      0.95,
				SourceParser:    "dart",
			})
			continue
		}

		// Check for extension declarations
		if m := dartExtensionRE.FindStringSubmatch(stripped); len(m) == 2 && (m[1] != "" || strings.Contains(stripped, "extension")) {
			extName := m[1]
			if extName == "" {
				// Try to extract name from full pattern: extension MyExtension on SomeType
				if extMatch := regexp.MustCompile(`^extension\s+(\w+)`).FindStringSubmatch(stripped); len(extMatch) == 2 {
					extName = extMatch[1]
				}
			}

			currentClass = ""
			currentEnum = ""
			currentMixin = ""
			currentExtension = extName

			if extName != "" {
				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), "extension", extName)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "extension",
					Name:            extName,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        "dart",
					LineStart:       lineNo,
					LineEnd:         lineNo,
					ParentQualified: fileQ,
					Confidence:      0.95,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: fileQ,
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.95,
					SourceParser:    "dart",
				})
			}
			continue
		}

		// Check for top-level functions (no class context or at indent level 0)
		if currentClass == "" && currentEnum == "" && currentMixin == "" && currentExtension == "" {
			if m := dartFuncRE.FindStringSubmatch(stripped); len(m) == 4 {
				_ = strings.TrimSpace(m[1]) // returnType (unused, but we need to match the group)
				funcName := m[2]

				// Skip if it looks like a class/enum/mixin declaration
				if funcName == "class" || funcName == "enum" || funcName == "mixin" || funcName == "extension" {
					continue
				}

				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), funcName)
				signature := stripped
				if idx := strings.Index(stripped, "{"); idx > 0 {
					signature = stripped[:idx]
				} else if idx := strings.Index(stripped, "=>"); idx > 0 {
					signature = stripped[:idx]
				}

				result.Nodes = append(result.Nodes, Node{
					Kind:            "function",
					Name:            funcName,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        "dart",
					LineStart:       lineNo,
					LineEnd:         lineNo,
					Signature:       signature,
					ParentQualified: fileQ,
					Confidence:      0.9,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: fileQ,
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.95,
					SourceParser:    "dart",
				})
			}
		}

		// Check for methods inside classes/enums/mixins
		if (currentClass != "" || currentEnum != "" || currentMixin != "") && indentLevel > 0 {
			parentName := currentClass
			if parentName == "" {
				parentName = currentEnum
			}
			if parentName == "" {
				parentName = currentMixin
			}

			if m := dartMethodRE.FindStringSubmatch(stripped); len(m) == 4 {
				_ = strings.TrimSpace(m[1]) // returnType (unused)
				methodName := m[2]

				// Skip common non-method patterns
				if methodName == "if" || methodName == "for" || methodName == "while" || methodName == "switch" || methodName == "return" {
					continue
				}

				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), parentName, methodName)
				signature := stripped
				if idx := strings.Index(stripped, "{"); idx > 0 {
					signature = stripped[:idx]
				} else if idx := strings.Index(stripped, "=>"); idx > 0 {
					signature = stripped[:idx]
				}

				result.Nodes = append(result.Nodes, Node{
					Kind:            "method",
					Name:            methodName,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        "dart",
					LineStart:       lineNo,
					LineEnd:         lineNo,
					Signature:       signature,
					ParentQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), parentName),
					Confidence:      0.9,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), parentName),
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.95,
					SourceParser:    "dart",
				})

				// Check for annotations (e.g., @override, @visibleForTesting)
				if annots := dartAnnotationRE.FindAllStringSubmatch(stripped, -1); len(annots) > 0 {
					for _, ann := range annots {
						if len(ann) == 2 {
							annotationName := ann[1]
							result.Edges = append(result.Edges, Edge{
								Kind:            "ANNOTATED_WITH",
								SourceQualified: qualified,
								TargetQualified: annotationName,
								Path:            file.RelPath,
								Line:            lineNo,
								Confidence:      0.85,
								SourceParser:    "dart",
								Evidence:        "@" + annotationName,
							})
						}
					}
				}

				continue
			}

			// Check for field declarations inside classes
			if m := dartFieldRE.FindStringSubmatch(stripped); len(m) == 3 {
				fieldType := strings.TrimSpace(m[1])
				fieldName := m[2]

				// Skip if it looks like a method or control flow
				if fieldType == "if" || fieldType == "for" || fieldType == "while" || fieldName == "if" || fieldName == "for" {
					continue
				}

				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), parentName, fieldName)
				result.Nodes = append(result.Nodes, Node{
					Kind:            "field",
					Name:            fieldName,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        "dart",
					LineStart:       lineNo,
					LineEnd:         lineNo,
					Signature:       fieldType + " " + fieldName,
					ParentQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), parentName),
					Confidence:      0.85,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), parentName),
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.95,
					SourceParser:    "dart",
				})
			}
		}

		// Check for extension methods (when inside an extension)
		if currentExtension != "" && indentLevel > 0 {
			if m := dartMethodRE.FindStringSubmatch(stripped); len(m) == 4 {
				methodName := m[2]

				qualified := qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), "extension", currentExtension, methodName)
				signature := stripped
				if idx := strings.Index(stripped, "{"); idx > 0 {
					signature = stripped[:idx]
				}

				result.Nodes = append(result.Nodes, Node{
					Kind:            "method",
					Name:            methodName,
					QualifiedName:   qualified,
					Path:            file.RelPath,
					Language:        "dart",
					LineStart:       lineNo,
					LineEnd:         lineNo,
					Signature:       signature,
					ParentQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), "extension", currentExtension),
					Confidence:      0.9,
				})
				result.Edges = append(result.Edges, Edge{
					Kind:            "CONTAINS",
					SourceQualified: qname(repo.Name, strings.TrimSuffix(file.RelPath, ".dart"), "extension", currentExtension),
					TargetQualified: qualified,
					Path:            file.RelPath,
					Line:            lineNo,
					Confidence:      0.95,
					SourceParser:    "dart",
				})
			}
		}

		// Reset context when we hit a top-level declaration (indent level 0)
		if currentIndent == 0 {
			if strings.Contains(stripped, "{") || strings.HasPrefix(stripped, "class ") || strings.HasPrefix(stripped, "enum ") || strings.HasPrefix(stripped, "mixin ") || strings.HasPrefix(stripped, "extension ") || strings.HasPrefix(stripped, "void ") || strings.HasPrefix(stripped, "int ") || strings.HasPrefix(stripped, "String ") || strings.HasPrefix(stripped, "final ") || strings.HasPrefix(stripped, "static ") {
				currentClass = ""
				currentEnum = ""
				currentMixin = ""
				currentExtension = ""
			}
		}
	}

	return result, nil
}
