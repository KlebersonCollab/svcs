# Implementation Plan: Extra Tree-sitter AST Adapters (`feat-14-extra-ast-adapters`)

## 1. Problem Statement & Motivation
Expand SVCS polyglot support to **Java**, **C#**, **PHP**, **Ruby**, **SQL**, and **Bash** using the grammars already bundled in `github.com/smacker/go-tree-sitter`.

## 2. Proposed Solution
1. Implement 6 dedicated AST adapters in `internal/parser/`:
   - `java_adapter.go` + `java_adapter_test.go` (`.java`)
   - `csharp_adapter.go` + `csharp_adapter_test.go` (`.cs`)
   - `php_adapter.go` + `php_adapter_test.go` (`.php`)
   - `ruby_adapter.go` + `ruby_adapter_test.go` (`.rb`)
   - `sql_adapter.go` + `sql_adapter_test.go` (`.sql`)
   - `bash_adapter.go` + `bash_adapter_test.go` (`.sh`, `.bash`)
2. Wire all new extensions into `ParseFile` in `internal/parser/parser.go`.

## 3. Scope & File Boundaries
- `internal/parser/java_adapter.go`, `internal/parser/java_adapter_test.go`
- `internal/parser/csharp_adapter.go`, `internal/parser/csharp_adapter_test.go`
- `internal/parser/php_adapter.go`, `internal/parser/php_adapter_test.go`
- `internal/parser/ruby_adapter.go`, `internal/parser/ruby_adapter_test.go`
- `internal/parser/sql_adapter.go`, `internal/parser/sql_adapter_test.go`
- `internal/parser/bash_adapter.go`, `internal/parser/bash_adapter_test.go`
- `internal/parser/parser.go`
- `.specs/project/STATE.md`
