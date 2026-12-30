package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/cpp"

	"github.com/kleber/svcs/internal/store"
)

func parseCPP(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, cpp.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "cpp"}
	walkCPPNode(tree.RootNode(), filePath, src, false, &res)
	return res, nil
}

func walkCPPNode(node *sitter.Node, filePath string, src []byte, inRecord bool, res *ParseResult) {
	if node == nil {
		return
	}

	switch node.Type() {
	case "function_definition":
		kind := "function"
		if inRecord {
			kind = "method"
		}
		sym := extractCPPFunc(node, filePath, src, kind)
		if sym.Name != "" {
			if isCPPTestName(sym.Name) {
				sym.Kind = "test"
			}
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call_expression", cppCalleeName, &res.Edges)
		}
		return

	case "class_specifier":
		if body := node.ChildByFieldName("body"); body != nil {
			sym := extractCPPRecord(node, filePath, src, "class")
			if sym.Name != "" {
				res.Symbols = append(res.Symbols, sym)
			}
			for i := 0; i < int(body.ChildCount()); i++ {
				walkCPPNode(body.Child(i), filePath, src, true, res)
			}
			return
		}

	case "struct_specifier":
		if body := node.ChildByFieldName("body"); body != nil {
			sym := extractCPPRecord(node, filePath, src, "struct")
			if sym.Name != "" {
				res.Symbols = append(res.Symbols, sym)
			}
			for i := 0; i < int(body.ChildCount()); i++ {
				walkCPPNode(body.Child(i), filePath, src, true, res)
			}
			return
		}

	case "namespace_definition":
		if body := node.ChildByFieldName("body"); body != nil {
			for i := 0; i < int(body.ChildCount()); i++ {
				walkCPPNode(body.Child(i), filePath, src, inRecord, res)
			}
		}
		return

	case "translation_unit", "declaration_list", "template_declaration", "linkage_specification":
		for i := 0; i < int(node.ChildCount()); i++ {
			walkCPPNode(node.Child(i), filePath, src, inRecord, res)
		}
		return
	}

	// Handle declarations that wrap a class_specifier or struct_specifier (e.g. `struct Foo { ... } instance;`).
	if node.Type() == "declaration" || node.Type() == "type_definition" {
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			if child.Type() == "class_specifier" || child.Type() == "struct_specifier" {
				walkCPPNode(child, filePath, src, inRecord, res)
			}
		}
	}
}

func isCPPTestName(name string) bool {
	return name == "TEST" || name == "TEST_F" || strings.HasPrefix(name, "test_")
}

func extractCPPFunc(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	name := extractCPPFuncName(node.ChildByFieldName("declarator"), src)
	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "cpp",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractCPPFuncName(decl *sitter.Node, src []byte) string {
	if decl == nil {
		return ""
	}
	switch decl.Type() {
	case "identifier", "field_identifier", "destructor_name", "operator_name":
		return decl.Content(src)
	case "qualified_identifier":
		if nameNode := decl.ChildByFieldName("name"); nameNode != nil {
			return extractCPPFuncName(nameNode, src)
		}
	case "template_function":
		if nameNode := decl.ChildByFieldName("name"); nameNode != nil {
			return extractCPPFuncName(nameNode, src)
		}
	case "function_declarator", "pointer_declarator", "reference_declarator", "attributed_declarator", "parenthesized_declarator":
		if inner := decl.ChildByFieldName("declarator"); inner != nil {
			return extractCPPFuncName(inner, src)
		}
		for i := 0; i < int(decl.ChildCount()); i++ {
			if name := extractCPPFuncName(decl.Child(i), src); name != "" {
				return name
			}
		}
	}
	return ""
}

func extractCPPRecord(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = extractCPPTypeName(nameNode, src)
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "cpp",
		FilePath:    filePath,
		Signature:   kind + " " + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractCPPTypeName(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	switch node.Type() {
	case "type_identifier", "identifier":
		return node.Content(src)
	case "qualified_identifier":
		if nameNode := node.ChildByFieldName("name"); nameNode != nil {
			return extractCPPTypeName(nameNode, src)
		}
	case "template_type":
		if nameNode := node.ChildByFieldName("name"); nameNode != nil {
			return extractCPPTypeName(nameNode, src)
		}
	}
	return strings.TrimSpace(node.Content(src))
}

func cppCalleeName(callNode *sitter.Node, src []byte) string {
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
	case "qualified_identifier":
		if nameNode := fnNode.ChildByFieldName("name"); nameNode != nil {
			return extractCPPFuncName(nameNode, src)
		}
	case "template_function":
		if nameNode := fnNode.ChildByFieldName("name"); nameNode != nil {
			return extractCPPFuncName(nameNode, src)
		}
	}
	return ""
}
