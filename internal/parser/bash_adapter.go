package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/bash"

	"github.com/kleber/svcs/internal/store"
)

func parseBash(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, bash.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "bash"}
	walkBashNode(tree.RootNode(), filePath, src, &res)
	return res, nil
}

func walkBashNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	if node.Type() == "function_definition" {
		sym := extractBashFunc(node, filePath, src)
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "command", bashCalleeName, &res.Edges)
		}
		return
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		walkBashNode(node.Child(i), filePath, src, res)
	}
}

func extractBashFunc(node *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = strings.TrimSpace(nameNode.Content(src))
	}
	kind := "function"
	if strings.HasPrefix(name, "test_") {
		kind = "test"
	}

	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	} else if idx := strings.IndexByte(sig, '\n'); idx >= 0 {
		sig = strings.TrimSpace(sig[:idx])
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "bash",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func bashCalleeName(cmdNode *sitter.Node, src []byte) string {
	nameNode := cmdNode.ChildByFieldName("name")
	if nameNode == nil {
		return ""
	}
	return strings.TrimSpace(nameNode.Content(src))
}
