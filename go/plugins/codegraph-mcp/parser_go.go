// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

type goParser struct{}

func NewGoParser() Parser { return goParser{} }

func (goParser) Language() string { return "go" }

func (goParser) CanParse(file FileCandidate) bool { return file.Language == "go" }

func (goParser) Parse(ctx context.Context, repo RepoRecord, file FileCandidate) (ParsedFile, error) {
	select {
	case <-ctx.Done():
		return ParsedFile{}, ctx.Err()
	default:
	}
	body, hash, err := readFileForParse(file)
	if err != nil {
		return ParsedFile{}, err
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file.AbsPath, body, parser.ParseComments)
	if err != nil {
		return ParsedFile{}, err
	}
	pkgName := parsed.Name.Name
	result := ParsedFile{Path: file.RelPath, Language: file.Language, Hash: hash}
	fileQ := pathQualified("file", file.RelPath)
	pkgQ := qname(repo.Name, pkgName)
	result.Nodes = append(result.Nodes,
		Node{Kind: "file", Name: filepath.Base(file.RelPath), QualifiedName: fileQ, Path: file.RelPath, Language: "go", LineStart: 1, LineEnd: lineForPos(fset, parsed.End())},
		Node{Kind: "package", Name: pkgName, QualifiedName: pkgQ, Path: file.RelPath, Language: "go", LineStart: lineForPos(fset, parsed.Name.Pos()), LineEnd: lineForPos(fset, parsed.Name.End())},
	)
	result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: fileQ, TargetQualified: pkgQ, Path: file.RelPath, Confidence: 1, SourceParser: "go"})

	localNames := map[string]string{}
	for _, decl := range parsed.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				for _, spec := range d.Specs {
					imp := spec.(*ast.ImportSpec)
					target := strings.Trim(imp.Path.Value, "\"")
					result.Edges = append(result.Edges, Edge{Kind: "IMPORTS", SourceQualified: pkgQ, TargetQualified: target, Path: file.RelPath, Line: lineForPos(fset, imp.Pos()), Confidence: 1, SourceParser: "go", Evidence: target})
				}
			}
			if d.Tok == token.TYPE {
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						kind := "type"
						if _, ok := ts.Type.(*ast.StructType); ok {
							kind = "struct"
						}
						qualified := qname(pkgQ, ts.Name.Name)
						localNames[ts.Name.Name] = qualified
						result.Nodes = append(result.Nodes, Node{Kind: kind, Name: ts.Name.Name, QualifiedName: qualified, Path: file.RelPath, Language: "go", LineStart: lineForPos(fset, ts.Pos()), LineEnd: lineForPos(fset, ts.End()), ParentQualified: pkgQ})
						result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: pkgQ, TargetQualified: qualified, Path: file.RelPath, Line: lineForPos(fset, ts.Pos()), Confidence: 1, SourceParser: "go"})
					}
				}
			}
		case *ast.FuncDecl:
			kind := "function"
			parent := pkgQ
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = "method"
				name = receiverName(d.Recv.List[0]) + "." + d.Name.Name
			}
			qualified := qname(pkgQ, name)
			localNames[d.Name.Name] = qualified
			result.Nodes = append(result.Nodes, Node{Kind: kind, Name: d.Name.Name, QualifiedName: qualified, Path: file.RelPath, Language: "go", LineStart: lineForPos(fset, d.Pos()), LineEnd: lineForPos(fset, d.End()), Signature: d.Name.Name, ParentQualified: parent, IsTest: file.IsTest, Confidence: 1})
			result.Edges = append(result.Edges, Edge{Kind: "CONTAINS", SourceQualified: parent, TargetQualified: qualified, Path: file.RelPath, Line: lineForPos(fset, d.Pos()), Confidence: 1, SourceParser: "go"})
		}
	}
	for _, decl := range parsed.Decls {
		d, ok := decl.(*ast.FuncDecl)
		if !ok || d.Body == nil {
			continue
		}
		source := localNames[d.Name.Name]
		if source == "" {
			source = fileQ
		}
		ast.Inspect(d.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var callee string
			switch fun := call.Fun.(type) {
			case *ast.Ident:
				callee = fun.Name
			case *ast.SelectorExpr:
				callee = fun.Sel.Name
			}
			if target := localNames[callee]; target != "" {
				result.Edges = append(result.Edges, Edge{Kind: "CALLS", SourceQualified: source, TargetQualified: target, Path: file.RelPath, Line: lineForPos(fset, call.Pos()), Confidence: 0.6, SourceParser: "go", Evidence: callee})
			}
			return true
		})
	}
	return result, nil
}

func lineForPos(fset *token.FileSet, pos token.Pos) int {
	if !pos.IsValid() {
		return 0
	}
	return fset.Position(pos).Line
}

func receiverName(field *ast.Field) string {
	if field == nil {
		return ""
	}
	switch expr := field.Type.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		if ident, ok := expr.X.(*ast.Ident); ok {
			return ident.Name
		}
	}
	return "receiver"
}
