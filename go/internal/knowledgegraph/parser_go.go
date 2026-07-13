// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package knowledgegraph

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
)

type graphBuilder struct {
	root       string
	nextNodeID int
	nextEdgeID int
	nodes      []Node
	edges      []Edge
	nodeByQN   map[string]Node
	edgeSeen   map[string]bool
	languages  map[string]int
	fileHashes map[string]string
}

// graphBuilder.parseGoFile implements the parse go file operation for the graphBuilder receiver.
func (b *graphBuilder) parseGoFile(path string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return err
	}
	hash, _ := fileHash(path)
	b.fileHashes[path] = hash
	b.languages["go"]++

	fileNode := b.addNode(Node{
		Kind:          "File",
		Name:          displayPath(b.root, path),
		QualifiedName: path,
		FilePath:      path,
		LineStart:     1,
		LineEnd:       fileLineEnd(fset, file),
		Language:      "go",
		FileHash:      hash,
	})
	packageQN := filepath.Dir(path) + "::package " + file.Name.Name
	pkgNode := b.addNode(Node{
		Kind:          "Package",
		Name:          file.Name.Name,
		QualifiedName: packageQN,
		FilePath:      path,
		LineStart:     positionLine(fset, file.Name.Pos()),
		LineEnd:       positionLine(fset, file.Name.End()),
		Language:      "go",
		FileHash:      hash,
	})
	b.addEdge("CONTAINS", fileNode.QualifiedName, pkgNode.QualifiedName, path, pkgNode.LineStart, 1, "extracted")

	typeNames := map[string]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			kind := goTypeKind(ts.Type)
			qn := path + "::" + ts.Name.Name
			typeNames[ts.Name.Name] = qn
			node := b.addNode(Node{
				Kind:          kind,
				Name:          ts.Name.Name,
				QualifiedName: qn,
				FilePath:      path,
				LineStart:     positionLine(fset, ts.Pos()),
				LineEnd:       positionLine(fset, ts.End()),
				Language:      "go",
				Signature:     typeSignature(ts),
				FileHash:      hash,
			})
			b.addEdge("CONTAINS", pkgNode.QualifiedName, node.QualifiedName, path, node.LineStart, 1, "extracted")
		}
	}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		parent := pkgNode.QualifiedName
		name := fn.Name.Name
		kind := "Function"
		if isGoTestFunction(path, name) {
			kind = "Test"
		}
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			kind = "Method"
			recv := receiverName(fn.Recv.List[0].Type)
			if recv != "" {
				name = recv + "." + fn.Name.Name
				if qn := typeNames[recv]; qn != "" {
					parent = qn
				}
			}
		}
		qn := path + "::" + name
		node := b.addNode(Node{
			Kind:          kind,
			Name:          name,
			QualifiedName: qn,
			FilePath:      path,
			LineStart:     positionLine(fset, fn.Pos()),
			LineEnd:       positionLine(fset, fn.End()),
			Language:      "go",
			ParentName:    parent,
			Signature:     funcSignature(fn),
			IsTest:        kind == "Test",
			FileHash:      hash,
		})
		b.addEdge("CONTAINS", parent, node.QualifiedName, path, node.LineStart, 1, "extracted")
		b.addCallEdges(fset, path, node.QualifiedName, fn.Body)
	}

	for _, imp := range file.Imports {
		target, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			target = strings.Trim(imp.Path.Value, `"`)
		}
		b.addEdge("IMPORTS_FROM", fileNode.QualifiedName, target, path, positionLine(fset, imp.Pos()), 1, "extracted")
	}

	return nil
}

// graphBuilder.addFileOnly implements the add file only operation for the graphBuilder receiver.
func (b *graphBuilder) addFileOnly(path string, language string) {
	hash, _ := fileHash(path)
	b.fileHashes[path] = hash
	b.languages[language]++
	b.addNode(Node{
		Kind:          "File",
		Name:          displayPath(b.root, path),
		QualifiedName: path,
		FilePath:      path,
		Language:      language,
		FileHash:      hash,
	})
}

// graphBuilder.addCallEdges implements the add call edges operation for the graphBuilder receiver.
func (b *graphBuilder) addCallEdges(fset *token.FileSet, path string, source string, body *ast.BlockStmt) {
	if body == nil {
		return
	}
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		target := callTarget(call.Fun)
		if target == "" {
			return true
		}
		b.addEdge("CALLS", source, target, path, positionLine(fset, call.Pos()), 0.45, "ambiguous")
		return true
	})
}

// graphBuilder.addNode implements the add node operation for the graphBuilder receiver.
func (b *graphBuilder) addNode(node Node) Node {
	if existing, ok := b.nodeByQN[node.QualifiedName]; ok {
		return existing
	}
	b.nextNodeID++
	node.ID = b.nextNodeID
	b.nodes = append(b.nodes, node)
	b.nodeByQN[node.QualifiedName] = node
	return node
}

// graphBuilder.addEdge implements the add edge operation for the graphBuilder receiver.
func (b *graphBuilder) addEdge(kind, source, target, path string, line int, confidence float64, tier string) {
	if confidence == 0 {
		confidence = 1
	}
	if tier == "" {
		tier = "extracted"
	}
	key := strings.Join([]string{kind, source, target, path, strconv.Itoa(line)}, "\x00")
	if b.edgeSeen[key] {
		return
	}
	b.edgeSeen[key] = true
	b.nextEdgeID++
	b.edges = append(b.edges, Edge{
		ID:              b.nextEdgeID,
		Kind:            kind,
		SourceQualified: source,
		TargetQualified: target,
		FilePath:        path,
		Line:            line,
		Confidence:      confidence,
		ConfidenceTier:  tier,
	})
}

// goTypeKind implements the go type kind operation.
func goTypeKind(expr ast.Expr) string {
	switch expr.(type) {
	case *ast.StructType:
		return "Struct"
	case *ast.InterfaceType:
		return "Interface"
	default:
		return "Type"
	}
}

// typeSignature implements the type signature operation.
func typeSignature(ts *ast.TypeSpec) string {
	return fmt.Sprintf("type %s %s", ts.Name.Name, goTypeKind(ts.Type))
}

// funcSignature implements the func signature operation.
func funcSignature(fn *ast.FuncDecl) string {
	name := fn.Name.Name
	if fn.Recv != nil && len(fn.Recv.List) > 0 {
		if recv := receiverName(fn.Recv.List[0].Type); recv != "" {
			name = recv + "." + name
		}
	}
	return "func " + name
}

// receiverName implements the receiver name operation.
func receiverName(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.StarExpr:
		return receiverName(v.X)
	default:
		return ""
	}
}

// callTarget implements the call target operation.
func callTarget(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if left := callTarget(v.X); left != "" {
			return left + "." + v.Sel.Name
		}
		return v.Sel.Name
	default:
		return ""
	}
}

// isGoTestFunction implements the is go test function operation.
func isGoTestFunction(path, name string) bool {
	if !strings.HasSuffix(path, "_test.go") {
		return false
	}
	return strings.HasPrefix(name, "Test") ||
		strings.HasPrefix(name, "Benchmark") ||
		strings.HasPrefix(name, "Fuzz") ||
		strings.HasPrefix(name, "Example")
}

// positionLine implements the position line operation.
func positionLine(fset *token.FileSet, pos token.Pos) int {
	if !pos.IsValid() {
		return 0
	}
	return fset.Position(pos).Line
}

// fileLineEnd implements the file line end operation.
func fileLineEnd(fset *token.FileSet, file *ast.File) int {
	return positionLine(fset, file.End())
}

// displayPath implements the display path operation.
func displayPath(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return path
}
