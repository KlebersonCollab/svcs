package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/lua"

	"github.com/kleber/svcs/internal/store"
)

func parseLua(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, lua.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "lua"}
	root := tree.RootNode()
	walkLuaNode(root, filePath, src, &res)
	return res, nil
}

func walkLuaNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	switch node.Type() {
	case "function_statement", "function_declaration":
		sym := extractLuaFunc(node, filePath, src)
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "function_call", luaCalleeName, &res.Edges)
		}
		return
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		walkLuaNode(node.Child(i), filePath, src, res)
	}
}

func extractLuaFunc(node *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	kind := "function"
	if nameNode != nil {
		rawName := strings.TrimSpace(nameNode.Content(src))
		name, kind = parseLuaFuncName(nameNode, rawName)
	}
	if strings.HasPrefix(name, "test_") {
		kind = "test"
	}

	var bodyNode *sitter.Node
	for i := 0; i < int(node.ChildCount()); i++ {
		if c := node.Child(i); c.Type() == "function_body" {
			bodyNode = c
			break
		}
	}
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	} else if idx := strings.IndexByte(sig, '\n'); idx >= 0 {
		sig = strings.TrimSpace(sig[:idx])
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "lua",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func parseLuaFuncName(nameNode *sitter.Node, rawName string) (string, string) {
	if strings.ContainsAny(rawName, ".:") || nameNode.Type() == "dot_index_expression" || nameNode.Type() == "method_index_expression" {
		return rawName, "method"
	}
	return rawName, "function"
}

func luaCalleeName(callNode *sitter.Node, src []byte) string {
	// Support both Azganoth/tree-sitter-lua (prefix/identifier/self_call_colon)
	// and newer tree-sitter-lua grammars (name: identifier/dot_index_expression/method_index_expression).
	if nameNode := callNode.ChildByFieldName("name"); nameNode != nil {
		if name := extractLuaCalleeExpr(nameNode, src); name != "" {
			return name
		}
	}

	var lastIdent string
	for i := 0; i < int(callNode.ChildCount()); i++ {
		child := callNode.Child(i)
		switch child.Type() {
		case "function_call_paren", "function_arguments", "arguments", "string", "tableconstructor":
			return lastIdent
		case "identifier":
			lastIdent = child.Content(src)
		case "dot_index_expression", "method_index_expression":
			if name := extractLuaCalleeExpr(child, src); name != "" {
				lastIdent = name
			}
		case "function_call", "field_left_bracket":
			// Reset so chained calls like get_obj():method() or t[k]() don't leak earlier identifiers.
			lastIdent = ""
		}
	}
	return lastIdent
}

func extractLuaCalleeExpr(node *sitter.Node, src []byte) string {
	switch node.Type() {
	case "identifier":
		return node.Content(src)
	case "dot_index_expression":
		if f := node.ChildByFieldName("field"); f != nil {
			return f.Content(src)
		}
	case "method_index_expression":
		if m := node.ChildByFieldName("method"); m != nil {
			return m.Content(src)
		}
	}
	return ""
}
