package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/python"

	"github.com/kleber/svcs/internal/store"
)

func parsePython(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, python.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "python"}
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		node := root.Child(i)
		switch node.Type() {
		case "import_statement", "import_from_statement":
			if imp := strings.TrimSpace(node.Content(src)); imp != "" {
				res.Imports = append(res.Imports, imp)
			}
		case "function_definition":
			sym := extractPythonFunc(node, filePath, src, "function")
			if strings.HasPrefix(sym.Name, "test_") {
				sym.Kind = "test"
			}
			res.Symbols = append(res.Symbols, sym)
			appendCallEdges(node, src, sym.Name, sym.Kind == "test", "call", pythonCalleeName, &res.Edges)
		case "class_definition":
			sym := extractPythonClass(node, filePath, src)
			res.Symbols = append(res.Symbols, sym)
			if sup := node.ChildByFieldName("superclasses"); sup != nil {
				for j := 0; j < int(sup.NamedChildCount()); j++ {
					base := strings.TrimSpace(sup.NamedChild(j).Content(src))
					if base != "" && base != "object" && base != sym.Name {
						res.Edges = append(res.Edges, RawEdge{
							FromName: sym.Name,
							ToName:   base,
							Kind:     store.EdgeImplements,
						})
					}
				}
			}
			appendCallEdges(node, src, sym.Name, false, "call", pythonCalleeName, &res.Edges)
		}
	}
	return res, nil
}

func extractPythonFunc(node *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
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
		Language:    "python",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractPythonClass(node *sitter.Node, filePath string, src []byte) store.Symbol {
	nameNode := node.ChildByFieldName("name")
	name := ""
	if nameNode != nil {
		name = nameNode.Content(src)
	}
	return store.Symbol{
		Name:        name,
		Kind:        "class",
		Language:    "python",
		FilePath:    filePath,
		Signature:   "class " + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func pythonCalleeName(callNode *sitter.Node, src []byte) string {
	fnNode := callNode.ChildByFieldName("function")
	if fnNode == nil {
		return ""
	}
	switch fnNode.Type() {
	case "identifier":
		return fnNode.Content(src)
	case "attribute":
		attr := fnNode.ChildByFieldName("attribute")
		if attr != nil {
			return attr.Content(src)
		}
	}
	return ""
}
