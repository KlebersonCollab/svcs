package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/rust"

	"github.com/kleber/svcs/internal/store"
)

func parseRust(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, rust.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "rust"}
	extractRustNodes(tree.RootNode(), filePath, src, &res)
	return res, nil
}

func extractRustNodes(parent *sitter.Node, filePath string, src []byte, res *ParseResult) {
	for i := 0; i < int(parent.ChildCount()); i++ {
		node := parent.Child(i)
		switch node.Type() {
		case "function_item":
			sym := extractRustFunc(node, filePath, src)
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call_expression", rustCalleeName, &res.Edges)
		case "struct_item":
			res.Symbols = append(res.Symbols, extractRustType(node, filePath, src, "struct"))
		case "enum_item":
			res.Symbols = append(res.Symbols, extractRustType(node, filePath, src, "enum"))
		case "trait_item":
			res.Symbols = append(res.Symbols, extractRustType(node, filePath, src, "interface"))
		case "impl_item", "mod_item":
			if body := node.ChildByFieldName("body"); body != nil {
				extractRustNodes(body, filePath, src, res)
			}
		}
	}
}

func extractRustFunc(node *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}

	kind := "function"
	if strings.HasPrefix(name, "test_") || hasRustTestAttribute(node, src) {
		kind = "test"
	}

	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "rust",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "line_comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractRustType(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}

	sigKeyword := kind
	if kind == "interface" {
		sigKeyword = "trait"
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "rust",
		FilePath:    filePath,
		Signature:   sigKeyword + " " + name,
		ContentHash: hashNormalizedAST(node, src, "line_comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func hasRustTestAttribute(node *sitter.Node, src []byte) bool {
	for prev := node.PrevSibling(); prev != nil; prev = prev.PrevSibling() {
		switch prev.Type() {
		case "attribute_item":
			if strings.TrimSpace(prev.Content(src)) == "#[test]" {
				return true
			}
		case "line_comment", "block_comment":
			continue
		default:
			return false
		}
	}
	return false
}

func rustCalleeName(callNode *sitter.Node, src []byte) string {
	fnNode := callNode.ChildByFieldName("function")
	if fnNode == nil {
		return ""
	}
	switch fnNode.Type() {
	case "identifier":
		return fnNode.Content(src)
	case "scoped_identifier":
		if nameNode := fnNode.ChildByFieldName("name"); nameNode != nil {
			return nameNode.Content(src)
		}
	case "field_expression":
		if fieldNode := fnNode.ChildByFieldName("field"); fieldNode != nil {
			return fieldNode.Content(src)
		}
	}
	return ""
}
