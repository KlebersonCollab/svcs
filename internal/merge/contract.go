package merge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/c"
	"github.com/smacker/go-tree-sitter/cpp"
	"github.com/smacker/go-tree-sitter/csharp"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/java"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/lua"
	"github.com/smacker/go-tree-sitter/php"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/ruby"
	"github.com/smacker/go-tree-sitter/rust"
	"github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/kleber/svcs/internal/store"
)

var ErrContractConflict = errors.New("contract conflict")

// ContractConflict describes a signature incompatibility between a modified callee and a caller.
type ContractConflict struct {
	CallerID     string
	CallerName   string
	CalleeID     string
	CalleeName   string
	OldSignature string
	NewSignature string
	Reason       string
}

// SignaturesCompatible reports whether two normalized signatures are identical.
func SignaturesCompatible(oldSig, newSig string) bool {
	return normalizeWhitespace(oldSig) == normalizeWhitespace(newSig)
}

func normalizeWhitespace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// CheckCallerContract verifies whether caller's body and call sites are compatible with newCallee's signature.
func CheckCallerContract(caller store.Symbol, oldCalleeSig string, newCallee store.Symbol) *ContractConflict {
	if SignaturesCompatible(oldCalleeSig, newCallee.Signature) {
		return nil
	}

	minParams, maxParams, variadic, hasParams := signatureParamSpec(newCallee.Signature, newCallee.Language)
	if !hasParams {
		// Non-callable symbol (struct, interface, class, table, etc. without a parameter list).
		return nil
	}
	argCounts := callSiteArgCounts(caller.Body, caller.Language, newCallee.Name)

	if len(argCounts) > 0 {
		for _, argc := range argCounts {
			if argc < minParams || (!variadic && argc > maxParams) {
				return &ContractConflict{
					CallerID:     caller.ID,
					CallerName:   caller.Name,
					CalleeID:     newCallee.ID,
					CalleeName:   newCallee.Name,
					OldSignature: oldCalleeSig,
					NewSignature: newCallee.Signature,
					Reason:       fmt.Sprintf("call to %s passes %d argument(s), expected %d..%d for %q", newCallee.Name, argc, minParams, maxParams, newCallee.Signature),
				}
			}
		}
		if signatureTypesChanged(oldCalleeSig, newCallee.Signature, newCallee.Language) {
			return &ContractConflict{
				CallerID:     caller.ID,
				CallerName:   caller.Name,
				CalleeID:     newCallee.ID,
				CalleeName:   newCallee.Name,
				OldSignature: oldCalleeSig,
				NewSignature: newCallee.Signature,
				Reason:       fmt.Sprintf("parameter or return types of %s changed from %q to %q", newCallee.Name, oldCalleeSig, newCallee.Signature),
			}
		}
		return nil
	}

	return &ContractConflict{
		CallerID:     caller.ID,
		CallerName:   caller.Name,
		CalleeID:     newCallee.ID,
		CalleeName:   newCallee.Name,
		OldSignature: oldCalleeSig,
		NewSignature: newCallee.Signature,
		Reason:       fmt.Sprintf("signature of %s changed from %q to %q", newCallee.Name, oldCalleeSig, newCallee.Signature),
	}
}

func signatureParamSpec(sig, lang string) (minParams, maxParams int, variadic, ok bool) {
	openIdx, closeIdx, found := findParamParens(sig, lang)
	if !found {
		return 0, 0, false, false
	}
	inner := strings.TrimSpace(sig[openIdx+1 : closeIdx])
	if inner == "" {
		return 0, 0, false, true
	}

	parts := splitTopLevelCommas(inner)
	if lang == "python" && len(parts) > 0 {
		first := strings.TrimSpace(parts[0])
		if idx := strings.IndexAny(first, ":="); idx >= 0 {
			first = strings.TrimSpace(first[:idx])
		}
		if first == "self" || first == "cls" {
			parts = parts[1:]
		}
	} else if (lang == "c" || lang == "cpp") && len(parts) == 1 && strings.TrimSpace(parts[0]) == "void" {
		parts = nil
	}

	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "...") || (lang == "python" && strings.HasPrefix(p, "*")) {
			variadic = true
			continue
		}
		if strings.Contains(p, "=") {
			maxParams++
			continue
		}
		minParams++
		maxParams++
	}
	return minParams, maxParams, variadic, true
}

func findParamParens(sig, lang string) (openIdx, closeIdx int, ok bool) {
	s := strings.TrimSpace(sig)
	openIdx = strings.IndexByte(s, '(')
	if openIdx < 0 {
		return 0, 0, false
	}
	// Skip Go method receiver "(r *Type)" before the method name and parameter list.
	if lang == "go" && strings.HasPrefix(s, "func (") {
		recvEnd := findMatchingParen(s, openIdx)
		if recvEnd < 0 {
			return 0, 0, false
		}
		rest := s[recvEnd+1:]
		nextOpen := strings.IndexByte(rest, '(')
		if nextOpen < 0 {
			return 0, 0, false
		}
		openIdx = recvEnd + 1 + nextOpen
	}
	closeIdx = findMatchingParen(s, openIdx)
	if closeIdx < 0 {
		return 0, 0, false
	}
	return openIdx, closeIdx, true
}

func signatureTypesChanged(oldSig, newSig, lang string) bool {
	if lang != "go" && lang != "rust" && lang != "typescript" && lang != "java" && lang != "csharp" && lang != "c" && lang != "cpp" {
		return false
	}
	oOpen, oClose, ok1 := findParamParens(oldSig, lang)
	nOpen, nClose, ok2 := findParamParens(newSig, lang)
	if !ok1 || !ok2 {
		return false
	}
	oRet := normalizeWhitespace(oldSig[oClose+1:])
	nRet := normalizeWhitespace(newSig[nClose+1:])
	if oRet != nRet {
		return true
	}
	oParts := splitTopLevelCommas(strings.TrimSpace(oldSig[oOpen+1 : oClose]))
	nParts := splitTopLevelCommas(strings.TrimSpace(newSig[nOpen+1 : nClose]))
	if len(oParts) != len(nParts) {
		return false
	}
	for i := range oParts {
		if extractParamType(oParts[i], lang) != extractParamType(nParts[i], lang) {
			return true
		}
	}
	return false
}

func extractParamType(param, lang string) string {
	p := normalizeWhitespace(param)
	if lang == "typescript" || lang == "rust" {
		if idx := strings.IndexByte(p, ':'); idx >= 0 {
			return strings.TrimSpace(p[idx+1:])
		}
		return p
	}
	// Go, C, C++, Java, C#: type is either the last token(s) after name (Go) or all tokens except last identifier (C/Java/C#).
	fields := strings.Fields(p)
	if len(fields) <= 1 {
		return p
	}
	if lang == "go" {
		return strings.Join(fields[1:], " ")
	}
	return strings.Join(fields[:len(fields)-1], " ")
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func callSiteArgCounts(callerBody, lang, calleeName string) []int {
	if callerBody == "" || calleeName == "" {
		return nil
	}

	sitterLang, src := prepareCallSiteSource(callerBody, lang)
	if sitterLang == nil {
		return nil
	}

	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(sitterLang)

	tree, err := p.ParseCtx(context.Background(), nil, []byte(src))
	if err != nil || tree == nil {
		return nil
	}
	if (lang == "java" || lang == "csharp") && tree.RootNode().HasError() {
		wrapped := "class SvcsCheck {\n" + callerBody + "\n}"
		if wrappedTree, werr := p.ParseCtx(context.Background(), nil, []byte(wrapped)); werr == nil && wrappedTree != nil {
			tree.Close()
			tree = wrappedTree
			src = wrapped
		}
	}
	defer tree.Close()

	var counts []int
	srcBytes := []byte(src)
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		if name, argc, ok := extractCallSite(n, lang, srcBytes); ok && name == calleeName {
			counts = append(counts, argc)
		}
		for i := 0; i < int(n.ChildCount()); i++ {
			walk(n.Child(i))
		}
	}
	walk(tree.RootNode())
	return counts
}

func prepareCallSiteSource(callerBody, lang string) (*sitter.Language, string) {
	trimmed := strings.TrimSpace(callerBody)
	switch lang {
	case "go":
		if !strings.HasPrefix(trimmed, "package ") {
			return golang.GetLanguage(), "package svcs_check\n" + callerBody
		}
		return golang.GetLanguage(), callerBody
	case "python":
		return python.GetLanguage(), callerBody
	case "javascript":
		return javascript.GetLanguage(), callerBody
	case "typescript":
		return typescript.GetLanguage(), callerBody
	case "rust":
		return rust.GetLanguage(), callerBody
	case "c":
		return c.GetLanguage(), callerBody
	case "cpp":
		return cpp.GetLanguage(), callerBody
	case "java":
		return java.GetLanguage(), callerBody
	case "csharp":
		return csharp.GetLanguage(), callerBody
	case "lua":
		return lua.GetLanguage(), callerBody
	case "php":
		if !strings.HasPrefix(trimmed, "<?") {
			return php.GetLanguage(), "<?php\n" + callerBody
		}
		return php.GetLanguage(), callerBody
	case "ruby":
		return ruby.GetLanguage(), callerBody
	default:
		return nil, ""
	}
}

func extractCallSite(node *sitter.Node, lang string, src []byte) (string, int, bool) {
	switch lang {
	case "go", "javascript", "typescript", "rust", "c", "cpp":
		if node.Type() == "call_expression" {
			return extractFnAndArgsCall(node, src)
		}
	case "python":
		if node.Type() == "call" {
			return extractFnAndArgsCall(node, src)
		}
	case "java":
		if node.Type() == "method_invocation" {
			nameNode := node.ChildByFieldName("name")
			argsNode := node.ChildByFieldName("arguments")
			if nameNode != nil && argsNode != nil {
				return nameNode.Content(src), int(argsNode.NamedChildCount()), true
			}
		}
	case "csharp":
		if node.Type() == "invocation_expression" {
			return extractFnAndArgsCall(node, src)
		}
	case "lua":
		if node.Type() == "function_call" {
			return extractLuaCall(node, src)
		}
	case "php":
		switch node.Type() {
		case "function_call_expression":
			fnNode := node.ChildByFieldName("function")
			argsNode := node.ChildByFieldName("arguments")
			if fnNode != nil && argsNode != nil {
				name := fnNode.Content(src)
				if idx := strings.LastIndexByte(name, '\\'); idx >= 0 {
					name = name[idx+1:]
				}
				return name, int(argsNode.NamedChildCount()), true
			}
		case "member_call_expression", "scoped_call_expression":
			nameNode := node.ChildByFieldName("name")
			argsNode := node.ChildByFieldName("arguments")
			if nameNode != nil && argsNode != nil {
				return nameNode.Content(src), int(argsNode.NamedChildCount()), true
			}
		}
	case "ruby":
		if node.Type() == "call" {
			methodNode := node.ChildByFieldName("method")
			argsNode := node.ChildByFieldName("arguments")
			if methodNode != nil {
				argc := 0
				if argsNode != nil {
					argc = int(argsNode.NamedChildCount())
				}
				return methodNode.Content(src), argc, true
			}
		}
	}
	return "", 0, false
}

func extractFnAndArgsCall(node *sitter.Node, src []byte) (string, int, bool) {
	fnNode := node.ChildByFieldName("function")
	argsNode := node.ChildByFieldName("arguments")
	if fnNode == nil || argsNode == nil {
		return "", 0, false
	}
	name := extractCalleeBaseName(fnNode, src)
	if name == "" {
		return "", 0, false
	}
	return name, int(argsNode.NamedChildCount()), true
}

func extractCalleeBaseName(fnNode *sitter.Node, src []byte) string {
	switch fnNode.Type() {
	case "identifier":
		return fnNode.Content(src)
	case "member_expression":
		if prop := fnNode.ChildByFieldName("property"); prop != nil {
			return prop.Content(src)
		}
	case "field_expression":
		if field := fnNode.ChildByFieldName("field"); field != nil {
			return field.Content(src)
		}
	case "scoped_identifier", "qualified_identifier", "template_function", "member_access_expression":
		if nameNode := fnNode.ChildByFieldName("name"); nameNode != nil {
			return extractCalleeBaseName(nameNode, src)
		}
	case "generic_name":
		if fnNode.ChildCount() > 0 {
			return extractCalleeBaseName(fnNode.Child(0), src)
		}
	}
	name := fnNode.Content(src)
	if idx := strings.LastIndexByte(name, '.'); idx >= 0 {
		name = name[idx+1:]
	}
	if idx := strings.LastIndex(name, "::"); idx >= 0 {
		name = name[idx+2:]
	}
	return name
}

func extractLuaCall(node *sitter.Node, src []byte) (string, int, bool) {
	var name string
	if nameNode := node.ChildByFieldName("name"); nameNode != nil {
		name = extractLuaCalleeName(nameNode, src)
	}
	argc := -1
	if argsNode := node.ChildByFieldName("arguments"); argsNode != nil {
		argc = int(argsNode.NamedChildCount())
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		switch child.Type() {
		case "function_arguments", "arguments":
			if argc < 0 {
				argc = int(child.NamedChildCount())
			}
			if name == "" {
				continue
			}
		case "string", "tableconstructor":
			if argc < 0 {
				argc = 1
			}
		case "identifier", "dot_index_expression", "method_index_expression":
			if name == "" {
				name = extractLuaCalleeName(child, src)
			}
		}
	}
	if name == "" || argc < 0 {
		return "", 0, false
	}
	return name, argc, true
}

func extractLuaCalleeName(node *sitter.Node, src []byte) string {
	switch node.Type() {
	case "identifier":
		return node.Content(src)
	case "dot_index_expression":
		if f := node.ChildByFieldName("field"); f != nil {
			return f.Content(src)
		}
	case "method_index_expression":
		if m := node.ChildByFieldName("method"); m != nil {
			return m.Content(src)
		}
	}
	return ""
}
