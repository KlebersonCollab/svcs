package parser

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/kleber/svcs/internal/store"
)

var (
	ErrUnsupportedLanguage = errors.New("unsupported language")
	ErrSyntaxParse         = errors.New("syntax parse error")
)

// RawEdge represents an unresolved symbol-to-symbol relationship extracted from a single file.
type RawEdge struct {
	FromName string
	ToName   string
	Kind     store.EdgeKind
}

// ParseResult holds all symbols, edges, and imports extracted from a source file.
type ParseResult struct {
	Language string
	Symbols  []store.Symbol
	Edges    []RawEdge
	Imports  []string
}

// ParseFile parses a supported source file into Symbols and RawEdges using go-tree-sitter.
func ParseFile(ctx context.Context, filePath string, src []byte) (ParseResult, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".go":
		return parseGo(ctx, filePath, src)
	case ".py":
		return parsePython(ctx, filePath, src)
	case ".c", ".h":
		return parseC(ctx, filePath, src)
	case ".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx":
		return parseCPP(ctx, filePath, src)
	case ".rs":
		return parseRust(ctx, filePath, src)
	case ".js", ".mjs", ".cjs", ".jsx":
		return parseJS(ctx, filePath, src)
	case ".ts", ".mts", ".cts":
		return parseTS(ctx, filePath, src, false)
	case ".tsx":
		return parseTS(ctx, filePath, src, true)
	case ".lua":
		return parseLua(ctx, filePath, src)
	case ".java":
		return parseJava(ctx, filePath, src)
	case ".cs":
		return parseCSharp(ctx, filePath, src)
	case ".php":
		return parsePHP(ctx, filePath, src)
	case ".rb":
		return parseRuby(ctx, filePath, src)
	case ".sql":
		return parseSQL(ctx, filePath, src)
	case ".sh", ".bash":
		return parseBash(ctx, filePath, src)
	default:
		return ParseResult{}, fmt.Errorf("%w: %s", ErrUnsupportedLanguage, ext)
	}
}

func parseTree(ctx context.Context, lang *sitter.Language, src []byte) (*sitter.Tree, error) {
	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(lang)

	tree, err := p.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, fmt.Errorf("tree-sitter parse: %w", err)
	}
	root := tree.RootNode()
	if root.HasError() {
		line, col := findFirstErrorPos(root)
		tree.Close()
		return nil, fmt.Errorf("%w at %d:%d", ErrSyntaxParse, line, col)
	}
	return tree, nil
}

func findFirstErrorPos(node *sitter.Node) (uint32, uint32) {
	if node.IsError() || node.IsMissing() {
		pt := node.StartPoint()
		return pt.Row + 1, pt.Column + 1
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.HasError() {
			return findFirstErrorPos(child)
		}
	}
	pt := node.StartPoint()
	return pt.Row + 1, pt.Column + 1
}

// hashNormalizedAST computes a SHA-256 hash over the AST structure and non-comment leaf tokens,
// making it invariant to whitespace, indentation, and comments.
func hashNormalizedAST(node *sitter.Node, src []byte, commentType string) string {
	var b strings.Builder
	writeNormalizedNode(&b, node, src, commentType)
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func writeNormalizedNode(b *strings.Builder, node *sitter.Node, src []byte, commentType string) {
	if node.Type() == commentType {
		return
	}
	if node.ChildCount() == 0 {
		tok := strings.TrimSpace(node.Content(src))
		if tok == "" || tok == ";" {
			return
		}
		b.WriteByte('(')
		b.WriteString(node.Type())
		b.WriteByte(':')
		b.WriteString(tok)
		b.WriteByte(')')
		return
	}
	b.WriteByte('(')
	b.WriteString(node.Type())
	for i := 0; i < int(node.ChildCount()); i++ {
		writeNormalizedNode(b, node.Child(i), src, commentType)
	}
	b.WriteByte(')')
}

func appendCallEdges(node *sitter.Node, src []byte, callerName string, callerIsTest bool, callNodeType string, extractCallee func(*sitter.Node, []byte) string, out *[]RawEdge) {
	if node.Type() == callNodeType {
		if callee := extractCallee(node, src); callee != "" && callee != callerName {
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
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		appendCallEdges(node.Child(i), src, callerName, callerIsTest, callNodeType, extractCallee, out)
	}
}
