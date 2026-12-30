package merge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/python"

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

	expectedParams, hasParams := signatureParamCount(newCallee.Signature, newCallee.Language)
	argCounts := callSiteArgCounts(caller.Body, caller.Language, newCallee.Name)

	if hasParams && len(argCounts) > 0 {
		for _, argc := range argCounts {
			if argc != expectedParams {
				return &ContractConflict{
					CallerID:     caller.ID,
					CallerName:   caller.Name,
					CalleeID:     newCallee.ID,
					CalleeName:   newCallee.Name,
					OldSignature: oldCalleeSig,
					NewSignature: newCallee.Signature,
					Reason:       fmt.Sprintf("call to %s passes %d argument(s), expected %d for %q", newCallee.Name, argc, expectedParams, newCallee.Signature),
				}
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

func signatureParamCount(sig, lang string) (int, bool) {
	s := strings.TrimSpace(sig)
	openIdx := strings.IndexByte(s, '(')
	if openIdx < 0 {
		return 0, false
	}
	// Skip Go method receiver "(r *Type)" before the method name and parameter list.
	if lang == "go" && strings.HasPrefix(s, "func (") {
		recvEnd := findMatchingParen(s, openIdx)
		if recvEnd < 0 {
			return 0, false
		}
		rest := s[recvEnd+1:]
		nextOpen := strings.IndexByte(rest, '(')
		if nextOpen < 0 {
			return 0, false
		}
		openIdx = recvEnd + 1 + nextOpen
	}

	closeIdx := findMatchingParen(s, openIdx)
	if closeIdx < 0 {
		return 0, false
	}
	inner := strings.TrimSpace(s[openIdx+1 : closeIdx])
	if inner == "" {
		return 0, true
	}

	parts := splitTopLevelCommas(inner)
	return len(parts), true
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

	var sitterLang *sitter.Language
	src := callerBody
	switch lang {
	case "go":
		sitterLang = golang.GetLanguage()
		if !strings.HasPrefix(strings.TrimSpace(callerBody), "package ") {
			src = "package svcs_check\n" + callerBody
		}
	case "python":
		sitterLang = python.GetLanguage()
	default:
		return nil
	}

	p := sitter.NewParser()
	defer p.Close()
	p.SetLanguage(sitterLang)

	tree, err := p.ParseCtx(context.Background(), nil, []byte(src))
	if err != nil || tree == nil {
		return nil
	}
	defer tree.Close()

	var counts []int
	srcBytes := []byte(src)
	var walk func(*sitter.Node)
	walk = func(n *sitter.Node) {
		if n == nil {
			return
		}
		if lang == "go" && n.Type() == "call_expression" {
			if name, argc, ok := extractGoCall(n, srcBytes); ok && name == calleeName {
				counts = append(counts, argc)
			}
		} else if lang == "python" && n.Type() == "call" {
			if name, argc, ok := extractPythonCall(n, srcBytes); ok && name == calleeName {
				counts = append(counts, argc)
			}
		}
		for i := 0; i < int(n.ChildCount()); i++ {
			walk(n.Child(i))
		}
	}
	walk(tree.RootNode())
	return counts
}

func extractGoCall(node *sitter.Node, src []byte) (string, int, bool) {
	fnNode := node.ChildByFieldName("function")
	argsNode := node.ChildByFieldName("arguments")
	if fnNode == nil || argsNode == nil {
		return "", 0, false
	}
	name := fnNode.Content(src)
	if idx := strings.LastIndexByte(name, '.'); idx >= 0 {
		name = name[idx+1:]
	}
	argc := 0
	for i := 0; i < int(argsNode.NamedChildCount()); i++ {
		argc++
	}
	return name, argc, true
}

func extractPythonCall(node *sitter.Node, src []byte) (string, int, bool) {
	fnNode := node.ChildByFieldName("function")
	argsNode := node.ChildByFieldName("arguments")
	if fnNode == nil || argsNode == nil {
		return "", 0, false
	}
	name := fnNode.Content(src)
	if idx := strings.LastIndexByte(name, '.'); idx >= 0 {
		name = name[idx+1:]
	}
	argc := 0
	for i := 0; i < int(argsNode.NamedChildCount()); i++ {
		argc++
	}
	return name, argc, true
}
