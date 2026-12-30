package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/typescript/tsx"
	"github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/kleber/svcs/internal/store"
)

// parseTS parses TypeScript (.ts) or TSX (.tsx) source into Symbols and RawEdges.
func parseTS(ctx context.Context, filePath string, src []byte, isTSX bool) (ParseResult, error) {
	lang := typescript.GetLanguage()
	if isTSX {
		lang = tsx.GetLanguage()
	}

	tree, err := parseTree(ctx, lang, src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "typescript"}
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		extractTSNode(root.Child(i), filePath, src, &res)
	}
	return res, nil
}

func extractTSNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	switch node.Type() {
	case "import_statement":
		if srcNode := node.ChildByFieldName("source"); srcNode != nil {
			imp := strings.Trim(srcNode.Content(src), "\"'`")
			if imp != "" {
				res.Imports = append(res.Imports, imp)
			}
		}
	case "export_statement":
		for i := 0; i < int(node.ChildCount()); i++ {
			extractTSNode(node.Child(i), filePath, src, res)
		}
	case "function_declaration":
		sym := extractTSFunc(node, node, filePath, src, "function")
		res.Symbols = append(res.Symbols, sym)
		appendCallEdges(node, src, sym.Name, false, "call_expression", tsCalleeName, &res.Edges)
	case "lexical_declaration":
		extractTSLexicalFuncs(node, filePath, src, res)
	case "class_declaration", "abstract_class_declaration":
		extractTSClass(node, filePath, src, res)
	case "interface_declaration":
		res.Symbols = append(res.Symbols, extractTSNamedDecl(node, filePath, src, "interface", "interface "))
	case "type_alias_declaration":
		res.Symbols = append(res.Symbols, extractTSNamedDecl(node, filePath, src, "type", "type "))
	case "enum_declaration":
		res.Symbols = append(res.Symbols, extractTSNamedDecl(node, filePath, src, "enum", "enum "))
	}
}

func extractTSLexicalFuncs(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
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
		sym := extractTSFunc(child, valNode, filePath, src, "function")
		res.Symbols = append(res.Symbols, sym)
		appendCallEdges(valNode, src, sym.Name, false, "call_expression", tsCalleeName, &res.Edges)
	}
}

func extractTSClass(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	cls := extractTSNamedDecl(node, filePath, src, "class", "class ")
	res.Symbols = append(res.Symbols, cls)
	extractTSImplements(node, src, cls.Name, &res.Edges)

	bodyNode := node.ChildByFieldName("body")
	if bodyNode == nil {
		return
	}
	for i := 0; i < int(bodyNode.ChildCount()); i++ {
		member := bodyNode.Child(i)
		if member.Type() == "method_definition" {
			m := extractTSFunc(member, member, filePath, src, "method")
			res.Symbols = append(res.Symbols, m)
			appendCallEdges(member, src, m.Name, false, "call_expression", tsCalleeName, &res.Edges)
			continue
		}
		// Capture calls in class field initializers or static blocks under the class symbol.
		appendCallEdges(member, src, cls.Name, false, "call_expression", tsCalleeName, &res.Edges)
	}
}

func extractTSFunc(declNode, fnNode *sitter.Node, filePath string, src []byte, kind string) store.Symbol {
	name := tsNodeName(declNode, src)
	bodyNode := fnNode.ChildByFieldName("body")
	sig := strings.TrimSpace(declNode.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[declNode.StartByte():bodyNode.StartByte()]))
	}
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "typescript",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(declNode, src, "comment"),
		Body:        declNode.Content(src),
		StartLine:   int(declNode.StartPoint().Row) + 1,
		EndLine:     int(declNode.EndPoint().Row) + 1,
	}
}

func extractTSNamedDecl(node *sitter.Node, filePath string, src []byte, kind, sigPrefix string) store.Symbol {
	name := tsNodeName(node, src)
	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "typescript",
		FilePath:    filePath,
		Signature:   sigPrefix + name,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func tsNodeName(node *sitter.Node, src []byte) string {
	nameNode := node.ChildByFieldName("name")
	if nameNode == nil {
		return ""
	}
	return nameNode.Content(src)
}

func extractTSImplements(classNode *sitter.Node, src []byte, className string, out *[]RawEdge) {
	for i := 0; i < int(classNode.ChildCount()); i++ {
		child := classNode.Child(i)
		if child.Type() != "class_heritage" {
			continue
		}
		for j := 0; j < int(child.ChildCount()); j++ {
			clause := child.Child(j)
			if clause.Type() != "implements_clause" && clause.Type() != "extends_clause" {
				continue
			}
			for k := 0; k < int(clause.NamedChildCount()); k++ {
				target := strings.TrimSpace(clause.NamedChild(k).Content(src))
				if idx := strings.IndexByte(target, '<'); idx >= 0 {
					target = strings.TrimSpace(target[:idx])
				}
				if target != "" && target != className {
					*out = append(*out, RawEdge{
						FromName: className,
						ToName:   target,
						Kind:     store.EdgeImplements,
					})
				}
			}
		}
	}
}

func tsCalleeName(callNode *sitter.Node, src []byte) string {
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
