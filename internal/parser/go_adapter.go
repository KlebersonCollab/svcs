package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/golang"

	"github.com/kleber/svcs/internal/store"
)

func parseGo(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, golang.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "go"}
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		node := root.Child(i)
		switch node.Type() {
		case "import_declaration":
			extractGoImports(node, src, &res.Imports)
		case "function_declaration":
			sym := extractGoFunc(node, filePath, src, "function")
			if strings.HasPrefix(sym.Name, "Test") {
				sym.Kind = "test"
			}
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call_expression", goCalleeName, &res.Edges)
		case "method_declaration":
			sym := extractGoFunc(node, filePath, src, "method")
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, false, "call_expression", goCalleeName, &res.Edges)
		case "type_declaration":
			for j := 0; j < int(node.ChildCount()); j++ {
				spec := node.Child(j)
				if spec.Type() == "type_spec" {
					res.Symbols = append(res.Symbols, extractGoType(node, spec, filePath, src))
				}
			}
		}
	}
	return res, nil
}

func extractGoFunc(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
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
		Language:    "go",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractGoType(decl, spec *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := spec.ChildByFieldName("name")
	typeNode := spec.ChildByFieldName("type")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}
	kind := "type"
	if typeNode != nil {
		switch typeNode.Type() {
		case "struct_type":
			kind = "struct"
		case "interface_type":
			kind = "interface"
		}
	}
	// Standalone `type Name ...` shares its start row with `type_declaration`;
	// grouped `type ( ... )` specs start on their own lines inside the block.
	bodyNode := spec
	if decl != nil && spec.StartPoint().Row == decl.StartPoint().Row {
		bodyNode = decl
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "go",
		FilePath:    filePath,
		Signature:   "type " + name + " " + kind,
		ContentHash: hashNormalizedAST(spec, src, "comment"),
		Body:        bodyNode.Content(src),
		StartLine:   int(bodyNode.StartPoint().Row) + 1,
		EndLine:     int(bodyNode.EndPoint().Row) + 1,
	}
}

func extractGoImports(node *sitter.Node, src []byte, out *[]string) {
	if node.Type() == "import_spec" {
		if pathNode := node.ChildByFieldName("path"); pathNode != nil {
			imp := strings.Trim(pathNode.Content(src), "\"`")
			if imp != "" {
				*out = append(*out, imp)
			}
		}
		return
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		extractGoImports(node.Child(i), src, out)
	}
}

func goCalleeName(callNode *sitter.Node, src []byte) string {
	fnNode := callNode.ChildByFieldName("function")
	if fnNode == nil {
		return ""
	}
	switch fnNode.Type() {
	case "identifier":
		return fnNode.Content(src)
	case "selector_expression":
		field := fnNode.ChildByFieldName("field")
		if field != nil {
			return field.Content(src)
		}
	}
	return ""
}
