package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/javascript"

	"github.com/kleber/svcs/internal/store"
)

func parseJS(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, javascript.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "javascript"}
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		extractJSNode(root.Child(i), filePath, src, &res)
	}
	return res, nil
}

func extractJSNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	switch node.Type() {
	case "export_statement":
		for i := 0; i < int(node.ChildCount()); i++ {
			extractJSNode(node.Child(i), filePath, src, res)
		}
	case "function_declaration":
		sym := extractJSFunc(node, filePath, src, "function")
		if strings.HasPrefix(sym.Name, "test_") {
			sym.Kind = "test"
		}
		res.Symbols = append(res.Symbols, sym)
		appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call_expression", jsCalleeName, &res.Edges)
	case "lexical_declaration", "variable_declaration":
		for i := 0; i < int(node.ChildCount()); i++ {
			child := node.Child(i)
			if child.Type() != "variable_declarator" {
				continue
			}
			valNode := child.ChildByFieldName("value")
			if valNode == nil {
				continue
			}
			if valNode.Type() != "arrow_function" && valNode.Type() != "function_expression" {
				continue
			}
			sym := extractJSVarFunc(child, valNode, filePath, src)
			if sym.Name == "" {
				continue
			}
			if strings.HasPrefix(sym.Name, "test_") {
				sym.Kind = "test"
			}
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(valNode, src, sym.Name, sym.Kind == "test", "call_expression", jsCalleeName, &res.Edges)
		}
	case "class_declaration":
		sym := extractJSClass(node, filePath, src)
		res.Symbols = append(res.Symbols, sym)
		bodyNode := node.ChildByFieldName("body")
		if bodyNode != nil {
			for i := 0; i < int(bodyNode.ChildCount()); i++ {
				m := bodyNode.Child(i)
				if m.Type() == "method_definition" {
					mSym := extractJSFunc(m, filePath, src, "method")
					res.Symbols = append(res.Symbols, mSym)
					appendCallEdges(m, src, mSym.Name, false, "call_expression", jsCalleeName, &res.Edges)
				}
			}
		}
	}
}

func extractJSFunc(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}
	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "javascript",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractJSVarFunc(decl *sitter.Node, valNode *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := decl.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}
	bodyNode := valNode.ChildByFieldName("body")
	sig := strings.TrimSpace(decl.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[decl.StartByte():bodyNode.StartByte()]))
	}
	return store.Symbol{
		Name:        name,
		Kind:        "function",
		Language:    "javascript",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(decl, src, "comment"),
		Body:        decl.Content(src),
		StartLine:   int(decl.StartPoint().Row) + 1,
		EndLine:     int(decl.EndPoint().Row) + 1,
	}
}

func extractJSClass(node *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}
	return store.Symbol{
		Name:        name,
		Kind:        "class",
		Language:    "javascript",
		FilePath:    filePath,
		Signature:   "class " + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func jsCalleeName(callNode *sitter.Node, src []byte) string {
	fnNode := callNode.ChildByFieldName("function")
	if fnNode == nil {
		return ""
	}
	switch fnNode.Type() {
	case "identifier":
		return fnNode.Content(src)
	case "member_expression":
		prop := fnNode.ChildByFieldName("property")
		if prop != nil {
			return prop.Content(src)
		}
	}
	return ""
}
