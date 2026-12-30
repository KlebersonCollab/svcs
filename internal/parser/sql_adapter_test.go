package parser

import (
	"context"
	"errors"
	"testing"

	"github.com/kleber/svcs/internal/store"
)

func TestParseSQLSymbolsAndEdges(t *testing.T) {
	ctx := context.Background()
	src := []byte(`
-- User accounts table
CREATE TABLE users (
    id INT PRIMARY KEY,
    org_id INT REFERENCES orgs(id)
);

CREATE TABLE public.orders (
    id INT PRIMARY KEY,
    user_id INT REFERENCES users(id)
);

CREATE VIEW active_users AS
SELECT u.id, COUNT(o.id) AS order_count
FROM users u
JOIN public.orders o ON o.user_id = u.id;

CREATE FUNCTION get_user_count(org INT) RETURNS INT AS $$
SELECT COUNT(*) FROM users WHERE org_id = org;
$$ LANGUAGE SQL;

SELECT id, normalize_name(name) FROM users;
`)

	res, err := parseSQL(ctx, "schema.sql", src)
	if err != nil {
		t.Fatalf("parseSQL error = %v", err)
	}
	if res.Language != "sql" {
		t.Fatalf("Language = %q, want sql", res.Language)
	}

	byName := make(map[string]store.Symbol)
	for _, s := range res.Symbols {
		byName[s.Name] = s
	}

	for _, want := range []string{"users", "public.orders", "active_users", "get_user_count"} {
		if _, ok := byName[want]; !ok {
			t.Fatalf("missing symbol %q; got %+v", want, byName)
		}
	}
	if byName["users"].Kind != "table" {
		t.Fatalf("users kind = %q, want table", byName["users"].Kind)
	}
	if byName["public.orders"].Kind != "table" {
		t.Fatalf("public.orders kind = %q, want table", byName["public.orders"].Kind)
	}
	if byName["active_users"].Kind != "view" {
		t.Fatalf("active_users kind = %q, want view", byName["active_users"].Kind)
	}
	if byName["get_user_count"].Kind != "function" {
		t.Fatalf("get_user_count kind = %q, want function", byName["get_user_count"].Kind)
	}
	if byName["users"].Signature != "CREATE TABLE users" {
		t.Fatalf("users signature = %q, want %q", byName["users"].Signature, "CREATE TABLE users")
	}
	if byName["active_users"].Signature != "CREATE VIEW active_users AS" {
		t.Fatalf("active_users signature = %q, want %q", byName["active_users"].Signature, "CREATE VIEW active_users AS")
	}
	if byName["get_user_count"].Signature != "CREATE FUNCTION get_user_count(org INT) RETURNS INT" {
		t.Fatalf("get_user_count signature = %q, want %q", byName["get_user_count"].Signature, "CREATE FUNCTION get_user_count(org INT) RETURNS INT")
	}

	hasEdge := func(from, to string, kind store.EdgeKind) bool {
		for _, e := range res.Edges {
			if e.FromName == from && e.ToName == to && e.Kind == kind {
				return true
			}
		}
		return false
	}
	if !hasEdge("users", "orgs", store.EdgeCalls) {
		t.Fatalf("missing users -> orgs calls edge; got %+v", res.Edges)
	}
	if !hasEdge("public.orders", "users", store.EdgeCalls) {
		t.Fatalf("missing public.orders -> users calls edge; got %+v", res.Edges)
	}
	if !hasEdge("active_users", "users", store.EdgeCalls) {
		t.Fatalf("missing active_users -> users calls edge; got %+v", res.Edges)
	}
	if !hasEdge("active_users", "public.orders", store.EdgeCalls) {
		t.Fatalf("missing active_users -> public.orders calls edge; got %+v", res.Edges)
	}
	if !hasEdge("active_users", "COUNT", store.EdgeCalls) {
		t.Fatalf("missing active_users -> COUNT calls edge; got %+v", res.Edges)
	}
	if !hasEdge("get_user_count", "users", store.EdgeCalls) {
		t.Fatalf("missing get_user_count -> users calls edge; got %+v", res.Edges)
	}
	if !hasEdge("get_user_count", "COUNT", store.EdgeCalls) {
		t.Fatalf("missing get_user_count -> COUNT calls edge; got %+v", res.Edges)
	}
}

func TestParseSQLHashInvariantToCommentsAndWhitespace(t *testing.T) {
	ctx := context.Background()
	compact := []byte("CREATE TABLE users (id INT PRIMARY KEY, name TEXT);\n")
	spaced := []byte("-- header comment\nCREATE TABLE users (\n\t-- primary key\n\tid INT PRIMARY KEY,\n\tname TEXT\n);\n")

	r1, err := parseSQL(ctx, "a.sql", compact)
	if err != nil {
		t.Fatalf("compact parseSQL error = %v", err)
	}
	r2, err := parseSQL(ctx, "b.sql", spaced)
	if err != nil {
		t.Fatalf("spaced parseSQL error = %v", err)
	}
	if len(r1.Symbols) != 1 || len(r2.Symbols) != 1 {
		t.Fatalf("expected 1 symbol each, got %d and %d", len(r1.Symbols), len(r2.Symbols))
	}
	if r1.Symbols[0].ContentHash != r2.Symbols[0].ContentHash {
		t.Fatalf("ContentHash changed: %q != %q", r1.Symbols[0].ContentHash, r2.Symbols[0].ContentHash)
	}
}

func TestParseSQLSyntaxError(t *testing.T) {
	ctx := context.Background()
	if _, err := parseSQL(ctx, "broken.sql", []byte("CREATE TABLE broken (\n")); !errors.Is(err, ErrSyntaxParse) {
		t.Fatalf("expected ErrSyntaxParse, got %v", err)
	}
}
