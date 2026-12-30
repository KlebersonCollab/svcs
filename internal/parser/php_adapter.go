package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/php"

	"github.com/kleber/svcs/internal/store"
)

func parsePHP(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, php.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "php"}
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		extractPHPNode(root.Child(i), filePath, src, &res)
	}
	return res, nil
}

func extractPHPNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	switch node.Type() {
	case "namespace_definition":
		body := node.ChildByFieldName("body")
		if body == nil {
			return
		}
		for i := 0; i < int(body.ChildCount()); i++ {
			extractPHPNode(body.Child(i), filePath, src, res)
		}
	case "function_definition":
		sym := extractPHPFunc(node, filePath, src, "function")
		if strings.HasPrefix(sym.Name, "test") {
			sym.Kind = "test"
		}
		res.Symbols = append(res.Symbols, sym)
		appendPHPCallEdges(node, src, sym.Name, sym.Kind == "test", &res.Edges)
	case "class_declaration":
		extractPHPContainer(node, filePath, src, "class", "class ", res)
	case "interface_declaration":
		extractPHPContainer(node, filePath, src, "interface", "interface ", res)
	case "trait_declaration":
		extractPHPContainer(node, filePath, src, "interface", "trait ", res)
	}
}

func extractPHPContainer(node *sitter.Node, filePath string, src []byte, kind, sigPrefix string, res *ParseResult) {
	container := extractPHPNamedDecl(node, filePath, src, kind, sigPrefix)
	res.Symbols = append(res.Symbols, container)

	body := node.ChildByFieldName("body")
	if body == nil {
		return
	}
	for i := 0; i < int(body.ChildCount()); i++ {
		member := body.Child(i)
		if member.Type() == "method_declaration" {
			m := extractPHPFunc(member, filePath, src, "method")
			if strings.HasPrefix(m.Name, "test") {
				m.Kind = "test"
			}
			res.Symbols = append(res.Symbols, m)
			appendPHPCallEdges(member, src, m.Name, m.Kind == "test", &res.Edges)
			continue
		}
		appendPHPCallEdges(member, src, container.Name, false, &res.Edges)
	}
}

func extractPHPFunc(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	name := phpNodeName(node, src)
	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "php",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractPHPNamedDecl(node *sitter.Node, filePath string, src []byte, kind, sigPrefix string) store.Symbol {
	name := phpNodeName(node, src)
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "php",
		FilePath:    filePath,
		Signature:   sigPrefix + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func phpNodeName(node *sitter.Node, src []byte) string {
	nameNode := node.ChildByFieldName("name")
	if nameNode == nil {
		return ""
	}
	return nameNode.Content(src)
}

func appendPHPCallEdges(node *sitter.Node, src []byte, callerName string, callerIsTest bool, out *[]RawEdge) {
	if callee := phpCalleeName(node, src); callee != "" && callee != callerName {
		kind := store.EdgeCalls
		if callerIsTest {
			kind = store.EdgeVerifies
		}
		*out = append(*out, RawEdge{
			FromName: callerName,
			ToName:   callee,
			Kind:     kind,
		})
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		appendPHPCallEdges(node.Child(i), src, callerName, callerIsTest, out)
	}
}

func phpCalleeName(node *sitter.Node, src []byte) string {
	switch node.Type() {
	case "function_call_expression":
		fnNode := node.ChildByFieldName("function")
		if fnNode == nil {
			return ""
		}
		switch fnNode.Type() {
		case "name":
			return fnNode.Content(src)
		case "qualified_name":
			raw := fnNode.Content(src)
			if idx := strings.LastIndex(raw, "\\"); idx >= 0 {
				return raw[idx+1:]
			}
			return raw
		}
	case "member_call_expression", "scoped_call_expression":
		nameNode := node.ChildByFieldName("name")
		if nameNode != nil && nameNode.Type() == "name" {
			return nameNode.Content(src)
		}
	}
	return ""
}
