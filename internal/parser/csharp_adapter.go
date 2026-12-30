package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/csharp"

	"github.com/kleber/svcs/internal/store"
)

func parseCSharp(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, csharp.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "csharp"}
	walkCSharpNode(tree.RootNode(), filePath, src, &res)
	return res, nil
}

func walkCSharpNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	if node == nil {
		return
	}

	switch node.Type() {
	case "compilation_unit", "namespace_declaration", "file_scoped_namespace_declaration", "declaration_list":
		for i := 0; i < int(node.ChildCount()); i++ {
			walkCSharpNode(node.Child(i), filePath, src, res)
		}

	case "class_declaration":
		extractCSharpType(node, filePath, src, "class", res)

	case "struct_declaration":
		extractCSharpType(node, filePath, src, "struct", res)

	case "interface_declaration":
		extractCSharpType(node, filePath, src, "interface", res)

	case "enum_declaration":
		sym := extractCSharpNamedDecl(node, filePath, src, "enum")
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
		}

	case "method_declaration":
		sym := extractCSharpMethod(node, filePath, src)
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "invocation_expression", csharpCalleeName, &res.Edges)
		}
	}
}

func extractCSharpType(node *sitter.Node, filePath string, src []byte, kind string, res *ParseResult) {
	sym := extractCSharpNamedDecl(node, filePath, src, kind)
	if sym.Name != "" {
		res.Symbols = append(res.Symbols, sym)
	}
	if body := node.ChildByFieldName("body"); body != nil {
		walkCSharpNode(body, filePath, src, res)
	}
}

func extractCSharpNamedDecl(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "csharp",
		FilePath:    filePath,
		Signature:   kind + " " + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractCSharpMethod(node *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}

	kind := "method"
	if isCSharpTestMethod(node, name, src) {
		kind = "test"
	}

	sig := strings.TrimSpace(strings.TrimSuffix(node.Content(src), ";"))
	if bodyNode := node.ChildByFieldName("body"); bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	} else {
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			if child.Type() == "arrow_expression_clause" {
				sig = strings.TrimSpace(string(src[node.StartByte():child.StartByte()]))
				break
			}
		}
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "csharp",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func isCSharpTestMethod(node *sitter.Node, name string, src []byte) bool {
	if strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "test_") {
		return true
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() != "attribute_list" {
			continue
		}
		attrText := child.Content(src)
		for _, marker := range []string{"Fact", "Theory", "Test", "TestMethod"} {
			if strings.Contains(attrText, marker) {
				return true
			}
		}
	}
	return false
}

func csharpCalleeName(callNode *sitter.Node, src []byte) string {
	fnNode := callNode.ChildByFieldName("function")
	return extractCSharpCalleeIdent(fnNode, src)
}

func extractCSharpCalleeIdent(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	switch node.Type() {
	case "identifier":
		return node.Content(src)
	case "generic_name":
		if node.ChildCount() > 0 {
			return extractCSharpCalleeIdent(node.Child(0), src)
		}
	case "member_access_expression":
		if nameNode := node.ChildByFieldName("name"); nameNode != nil {
			return extractCSharpCalleeIdent(nameNode, src)
		}
	}
	return ""
}
