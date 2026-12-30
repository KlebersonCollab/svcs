package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/c"

	"github.com/kleber/svcs/internal/store"
)

func parseC(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, c.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "c"}
	root := tree.RootNode()
	collectCNodes(root, filePath, src, &res)
	return res, nil
}

func collectCNodes(parent *sitter.Node, filePath string, src []byte, res *ParseResult) {
	for i := 0; i < int(parent.ChildCount()); i++ {
		node := parent.Child(i)
		switch node.Type() {
		case "function_definition":
			sym := extractCFunction(node, filePath, src)
			if sym.Name != "" {
				if strings.HasPrefix(sym.Name, "test_") {
					sym.Kind = "test"
				}
				res.Symbols = append(res.Symbols, sym)
				appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call_expression", cCalleeName, &res.Edges)
			}
		case "struct_specifier":
			if sym, ok := extractCStruct(node, filePath, src); ok {
				res.Symbols = append(res.Symbols, sym)
			}
		case "declaration":
			// Top-level `struct Foo { ... };` is wrapped in a `declaration` node.
			for j := 0; j < int(node.ChildCount()); j++ {
				child := node.Child(j)
				if child.Type() == "struct_specifier" {
					if sym, ok := extractCStruct(child, filePath, src); ok {
						res.Symbols = append(res.Symbols, sym)
					}
				}
			}
		case "type_definition":
			// Check for an embedded named struct definition (e.g. `typedef struct Node { ... } Node_t;`).
			if typeNode := node.ChildByFieldName("type"); typeNode != nil && typeNode.Type() == "struct_specifier" {
				if sym, ok := extractCStruct(typeNode, filePath, src); ok {
					res.Symbols = append(res.Symbols, sym)
				}
			}
			if sym, ok := extractCTypedef(node, filePath, src); ok {
				res.Symbols = append(res.Symbols, sym)
			}
		}
	}
}

func extractCFunction(node *sitter.Node, filePath string, src []byte) store.Symbol {
	name := ""
	if decl := node.ChildByFieldName("declarator"); decl != nil {
		name = extractCDeclaratorName(decl, src)
	}
	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}
	return store.Symbol{
		Name:        name,
		Kind:        "function",
		Language:    "c",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractCStruct(node *sitter.Node, filePath string, src []byte) (store.Symbol, bool) {
	nameNode := node.ChildByFieldName("name")
	bodyNode := node.ChildByFieldName("body")
	if bodyNode == nil {
		for i := 0; i < int(node.ChildCount()); i++ {
			if node.Child(i).Type() == "field_declaration_list" {
				bodyNode = node.Child(i)
				break
			}
		}
	}
	if nameNode == nil || bodyNode == nil {
		return store.Symbol{}, false
	}
	name := strings.TrimSpace(nameNode.Content(src))
	if name == "" {
		return store.Symbol{}, false
	}
	return store.Symbol{
		Name:        name,
		Kind:        "struct",
		Language:    "c",
		FilePath:    filePath,
		Signature:   "struct " + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}, true
}

func extractCTypedef(node *sitter.Node, filePath string, src []byte) (store.Symbol, bool) {
	decl := node.ChildByFieldName("declarator")
	if decl == nil {
		return store.Symbol{}, false
	}
	name := extractCDeclaratorName(decl, src)
	if name == "" {
		return store.Symbol{}, false
	}
	return store.Symbol{
		Name:        name,
		Kind:        "type",
		Language:    "c",
		FilePath:    filePath,
		Signature:   strings.TrimSpace(node.Content(src)),
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}, true
}

func extractCDeclaratorName(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	switch node.Type() {
	case "identifier", "type_identifier", "field_identifier":
		return node.Content(src)
	}
	if decl := node.ChildByFieldName("declarator"); decl != nil {
		if name := extractCDeclaratorName(decl, src); name != "" {
			return name
		}
	}
	for i := 0; i < int(node.NamedChildCount()); i++ {
		if name := extractCDeclaratorName(node.NamedChild(i), src); name != "" {
			return name
		}
	}
	return ""
}

func cCalleeName(callNode *sitter.Node, src []byte) string {
	fnNode := callNode.ChildByFieldName("function")
	if fnNode == nil {
		return ""
	}
	switch fnNode.Type() {
	case "identifier":
		return fnNode.Content(src)
	case "field_expression":
		if field := fnNode.ChildByFieldName("field"); field != nil {
			return field.Content(src)
		}
	}
	return ""
}
