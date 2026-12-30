package parser

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/sql"

	"github.com/kleber/svcs/internal/store"
)

func parseSQL(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, sql.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "sql"}
	walkSQLNode(tree.RootNode(), filePath, src, &res)
	return res, nil
}

func walkSQLNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	switch node.Type() {
	case "create_table":
		sym := extractSQLSymbol(node, filePath, src, "table", "column_definitions")
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendSQLEdges(node, src, sym.Name, &res.Edges)
		}
		return
	case "create_view":
		sym := extractSQLSymbol(node, filePath, src, "view", "create_query")
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendSQLEdges(node, src, sym.Name, &res.Edges)
		}
		return
	case "create_function":
		sym := extractSQLSymbol(node, filePath, src, "function", "function_body")
		if sym.Name != "" {
			res.Symbols = append(res.Symbols, sym)
			appendSQLEdges(node, src, sym.Name, &res.Edges)
		}
		return
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		walkSQLNode(node.Child(i), filePath, src, res)
	}
}

func extractSQLSymbol(node *sitter.Node, filePath string, src []byte, kind string, bodyStopType string) store.Symbol {
	name := ""
	var stopNode *sitter.Node
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if name == "" && child.Type() == "object_reference" {
			name = strings.TrimSpace(child.Content(src))
		}
		if stopNode == nil && child.Type() == bodyStopType {
			stopNode = child
		}
	}

	sig := strings.TrimSpace(node.Content(src))
	if stopNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():stopNode.StartByte()]))
	} else if idx := strings.IndexByte(sig, '\n'); idx >= 0 {
		sig = strings.TrimSpace(sig[:idx])
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "sql",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashNormalizedAST(node, src, "comment"),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func appendSQLEdges(node *sitter.Node, src []byte, callerName string, out *[]RawEdge) {
	switch node.Type() {
	case "relation", "invocation":
		if target := firstSQLObjectRef(node, src); target != "" && target != callerName {
			*out = append(*out, RawEdge{
				FromName: callerName,
				ToName:   target,
				Kind:     store.EdgeCalls,
			})
		}
	case "column_definition":
		if target := sqlForeignKeyRef(node, src); target != "" && target != callerName {
			*out = append(*out, RawEdge{
				FromName: callerName,
				ToName:   target,
				Kind:     store.EdgeCalls,
			})
		}
	}

	for i := 0; i < int(node.ChildCount()); i++ {
		appendSQLEdges(node.Child(i), src, callerName, out)
	}
}

func firstSQLObjectRef(node *sitter.Node, src []byte) string {
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "object_reference" {
			return strings.TrimSpace(child.Content(src))
		}
	}
	return ""
}

func sqlForeignKeyRef(colNode *sitter.Node, src []byte) string {
	sawReferences := false
	for i := 0; i < int(colNode.ChildCount()); i++ {
		child := colNode.Child(i)
		if child.Type() == "keyword_references" {
			sawReferences = true
			continue
		}
		if sawReferences && child.Type() == "object_reference" {
			return strings.TrimSpace(child.Content(src))
		}
	}
	return ""
}
