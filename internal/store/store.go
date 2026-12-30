package store

import (
	"context"
	"errors"
)

// EdgeKind classifies directed relationships in the AST Graph.
type EdgeKind string

const (
	EdgeCalls      EdgeKind = "calls"
	EdgeImplements EdgeKind = "implements"
	EdgeVerifies   EdgeKind = "verifies"
	EdgeContains   EdgeKind = "contains"
)

var ErrNotFound = errors.New("not found")

// Symbol represents an atomic logical declaration in the AST Graph.
type Symbol struct {
	ID          string
	Name        string
	Kind        string
	Language    string
	FilePath    string
	Signature   string
	ContentHash string
	Body        string
	StartLine   int
	EndLine     int
}

// Edge represents a typed directed dependency between two Symbols.
type Edge struct {
	FromID string
	ToID   string
	Kind   EdgeKind
}

// ChangeSet represents an atomic SVCS commit with Intent, Semantic Diff, and Verification Proof.
type ChangeSet struct {
	ID                string
	ParentID          string
	Intent            string
	SemanticDiff      string
	VerificationProof string
	CreatedAt         string
}

// Store defines the persistence contract for the SVCS AST Graph.
type Store interface {
	Close() error
	JournalMode(ctx context.Context) (string, error)
	UpsertSymbol(ctx context.Context, sym Symbol) (Symbol, error)
	GetSymbol(ctx context.Context, id string) (Symbol, error)
	FindSymbolsByName(ctx context.Context, name string) ([]Symbol, error)
	ListSymbolsByFile(ctx context.Context, filePath string) ([]Symbol, error)
	DeleteSymbol(ctx context.Context, id string) error
	AddEdge(ctx context.Context, edge Edge) error
	GetEdgesFrom(ctx context.Context, fromID string) ([]Edge, error)
	GetEdgesTo(ctx context.Context, toID string) ([]Edge, error)
	DeleteEdgesFrom(ctx context.Context, fromID string) error
	SaveChangeSet(ctx context.Context, cs ChangeSet) error
	GetChangeSet(ctx context.Context, id string) (ChangeSet, error)
	FindChangeSetsBySymbol(ctx context.Context, symbolID, symbolName string) ([]ChangeSet, error)
	SearchSymbols(ctx context.Context, query string, limit int) ([]Symbol, error)
	SearchChangeSets(ctx context.Context, query string, limit int) ([]ChangeSet, error)
	SaveSymbolSnapshot(ctx context.Context, csID string, sym Symbol) error
	GetSymbolSnapshot(ctx context.Context, csID, symbolID string) (Symbol, error)
}
