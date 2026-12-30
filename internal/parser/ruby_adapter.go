package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/ruby"

	"github.com/kleber/svcs/internal/store"
)

func parseRuby(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, ruby.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "ruby"}
	walkRubyNode(tree.RootNode(), filePath, src, false, &res)
	return res, nil
}

func walkRubyNode(node *sitter.Node, filePath string, src []byte, inContainer bool, res *ParseResult) {
	switch node.Type() {
	case "class", "module":
		kind := node.Type()
		sym := extractRubyContainer(node, filePath, src, kind)
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
		}
		if body := node.ChildByFieldName("body"); body != nil {
			walkRubyNode(body, filePath, src, true, res)
		}
		return
	case "method":
		kind := "function"
		if inContainer {
			kind = "method"
		}
		sym := extractRubyMethod(node, filePath, src, kind)
		if strings.HasPrefix(sym.Name, "test_") {
			sym.Kind = "test"
		}
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call", rubyCalleeName, &res.Edges)
		}
		return
	case "singleton_method":
		sym := extractRubyMethod(node, filePath, src, "method")
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, false, "call", rubyCalleeName, &res.Edges)
		}
		return
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		walkRubyNode(node.Child(i), filePath, src, inContainer, res)
	}
}

func extractRubyMethod(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = strings.TrimSpace(nameNode.Content(src))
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
		Language:    "ruby",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractRubyContainer(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = strings.TrimSpace(nameNode.Content(src))
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "ruby",
		FilePath:    filePath,
		Signature:   kind + " " + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func rubyCalleeName(callNode *sitter.Node, src []byte) string {
	methodNode := callNode.ChildByFieldName("method")
	if methodNode == nil {
		return ""
	}
	switch methodNode.Type() {
	case "identifier", "constant":
		return methodNode.Content(src)
	}
	return ""
}
