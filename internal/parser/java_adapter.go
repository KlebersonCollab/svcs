package parser

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/java"

	"github.com/kleber/svcs/internal/store"
)

// parseJava parses Java source into Symbols and RawEdges using go-tree-sitter.
func parseJava(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	tree, err := parseTree(ctx, java.GetLanguage(), src)
	if err != nil {
		return ParseResult{}, err
	}
	defer tree.Close()

	res := ParseResult{Language: "java"}
	root := tree.RootNode()
	for i := 0; i < int(root.ChildCount()); i++ {
		extractJavaNode(root.Child(i), filePath, src, &res)
	}
	return res, nil
}

func extractJavaNode(node *sitter.Node, filePath string, src []byte, res *ParseResult) {
	switch node.Type() {
	case "class_declaration":
		extractJavaTypeDecl(node, filePath, src, "class", "class ", res)
	case "interface_declaration":
		extractJavaTypeDecl(node, filePath, src, "interface", "interface ", res)
	case "enum_declaration":
		extractJavaTypeDecl(node, filePath, src, "enum", "enum ", res)
	}
}

func extractJavaTypeDecl(node *sitter.Node, filePath string, src []byte, kind, sigPrefix string, res *ParseResult) {
	name := javaNodeName(node, src)
	sym := store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "java",
		FilePath:    filePath,
		Signature:   sigPrefix + name,
		ContentHash: hashJavaNormalizedAST(node, src),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
	res.Symbols = append(res.Symbols, sym)

	bodyNode := node.ChildByFieldName("body")
	if bodyNode == nil {
		return
	}
	extractJavaBodyMembers(bodyNode, name, filePath, src, res)
}

func extractJavaBodyMembers(bodyNode *sitter.Node, ownerName, filePath string, src []byte, res *ParseResult) {
	for i := 0; i < int(bodyNode.ChildCount()); i++ {
		member := bodyNode.Child(i)
		switch member.Type() {
		case "method_declaration":
			m := extractJavaMethod(member, filePath, src)
			res.Symbols = append(res.Symbols, m)
			appendCallEdges(member, src, m.Name, m.Kind == "test", "method_invocation", javaCalleeName, &res.Edges)
		case "constructor_declaration":
			c := extractJavaConstructor(member, filePath, src)
			res.Symbols = append(res.Symbols, c)
			appendCallEdges(member, src, c.Name, false, "method_invocation", javaCalleeName, &res.Edges)
		case "class_declaration", "interface_declaration", "enum_declaration":
			extractJavaNode(member, filePath, src, res)
		case "enum_body_declarations":
			extractJavaBodyMembers(member, ownerName, filePath, src, res)
		default:
			if ownerName != "" {
				appendCallEdges(member, src, ownerName, false, "method_invocation", javaCalleeName, &res.Edges)
			}
		}
	}
}

func extractJavaMethod(node *sitter.Node, filePath string, src []byte) store.Symbol {
	name := javaNodeName(node, src)
	kind := "method"
	if strings.HasPrefix(name, "test") || hasJavaTestAnnotation(node, src) {
		kind = "test"
	}

	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSuffix(strings.TrimSpace(node.Content(src)), ";")
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}

	return store.Symbol{
		Name:        name,
		Kind:        kind,
		Language:    "java",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashJavaNormalizedAST(node, src),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func extractJavaConstructor(node *sitter.Node, filePath string, src []byte) store.Symbol {
	name := javaNodeName(node, src)
	bodyNode := node.ChildByFieldName("body")
	sig := strings.TrimSpace(node.Content(src))
	if bodyNode != nil {
		sig = strings.TrimSpace(string(src[node.StartByte():bodyNode.StartByte()]))
	}

	return store.Symbol{
		Name:        name,
		Kind:        "method",
		Language:    "java",
		FilePath:    filePath,
		Signature:   sig,
		ContentHash: hashJavaNormalizedAST(node, src),
		Body:        node.Content(src),
		StartLine:   int(node.StartPoint().Row) + 1,
		EndLine:     int(node.EndPoint().Row) + 1,
	}
}

func hasJavaTestAnnotation(methodNode *sitter.Node, src []byte) bool {
	for i := 0; i < int(methodNode.ChildCount()); i++ {
		child := methodNode.Child(i)
		if child.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(child.ChildCount()); j++ {
			mod := child.Child(j)
			if mod.Type() != "marker_annotation" && mod.Type() != "annotation" {
				continue
			}
			nameNode := mod.ChildByFieldName("name")
			if nameNode == nil {
				continue
			}
			annName := nameNode.Content(src)
			if annName == "Test" || strings.HasSuffix(annName, ".Test") {
				return true
			}
		}
	}
	return false
}

func javaNodeName(node *sitter.Node, src []byte) string {
	nameNode := node.ChildByFieldName("name")
	if nameNode == nil {
		return ""
	}
	return nameNode.Content(src)
}

func javaCalleeName(callNode *sitter.Node, src []byte) string {
	nameNode := callNode.ChildByFieldName("name")
	if nameNode == nil {
		return ""
	}
	return nameNode.Content(src)
}

func hashJavaNormalizedAST(node *sitter.Node, src []byte) string {
	var b strings.Builder
	writeJavaNormalizedNode(&b, node, src)
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func writeJavaNormalizedNode(b *strings.Builder, node *sitter.Node, src []byte) {
	t := node.Type()
	if t == "line_comment" || t == "block_comment" || t == "comment" {
		return
	}
	if node.ChildCount() == 0 {
		tok := strings.TrimSpace(node.Content(src))
		if tok == "" || tok == ";" {
			return
		}
		b.WriteByte('(')
		b.WriteString(t)
		b.WriteByte(':')
		b.WriteString(tok)
		b.WriteByte(')')
		return
	}
	b.WriteByte('(')
	b.WriteString(t)
	for i := 0; i < int(node.ChildCount()); i++ {
		writeJavaNormalizedNode(b, node.Child(i), src)
	}
	b.WriteByte(')')
}
