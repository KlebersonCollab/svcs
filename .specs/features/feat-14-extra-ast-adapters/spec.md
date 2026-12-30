# Specification: Extra Tree-sitter AST Adapters (`feat-14-extra-ast-adapters`)

## Acceptance Criteria (BDD)

### AC-1: Java & C# AST Symbol & Edge Extraction
- **Given** valid `.java` and `.cs` source files
- **When** `ParseFile` parses them
- **Then** classes, interfaces, structs/records/enums, methods, and call edges are extracted with normalized `ContentHash`.
- **Sensor**: `go test -v ./internal/parser/...`

### AC-2: PHP & Ruby AST Symbol & Edge Extraction
- **Given** valid `.php` and `.rb` source files
- **When** `ParseFile` parses them
- **Then** functions, classes, modules/traits, methods, and call edges are extracted with normalized `ContentHash`.
- **Sensor**: `go test -v ./internal/parser/...`

### AC-3: SQL & Bash AST Symbol & Edge Extraction
- **Given** valid `.sql` and `.sh`/`.bash` source files
- **When** `ParseFile` parses them
- **Then** SQL tables/views/functions and Bash functions/command call edges are extracted with normalized `ContentHash`.
- **Sensor**: `go test -v ./internal/parser/...`
