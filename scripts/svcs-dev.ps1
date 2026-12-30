<#
.SYNOPSIS
    Standardizes CGO build and test execution for SVCS on Windows.
.DESCRIPTION
    Enables CGO_ENABLED=1, detects gcc or falls back to "zig cc" / "zig c++",
    and runs build (.svcs/bin/svcs.exe) and/or full Go test suite.
.EXAMPLE
    .\scripts\svcs-dev.ps1 -Task test
    .\scripts\svcs-dev.ps1 -Task build
    .\scripts\svcs-dev.ps1 -Task all
#>
param(
    [ValidateSet("test", "build", "all")]
    [string]$Task = "all"
)

$ErrorActionPreference = "Stop"
$RepoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $RepoRoot

try {
    $env:CGO_ENABLED = "1"

    if (-not $env:CC) {
        if (Get-Command gcc -ErrorAction SilentlyContinue) {
            $env:CC = "gcc"
        } elseif (Get-Command zig -ErrorAction SilentlyContinue) {
            $env:CC = "zig cc"
            if (-not $env:CXX) {
                $env:CXX = "zig c++"
            }
        } else {
            Write-Error "No C compiler found in PATH (install gcc or zig for go-tree-sitter CGO)."
            exit 1
        }
    }

    Write-Host "[svcs-dev] CGO_ENABLED=$env:CGO_ENABLED CC='$env:CC'" -ForegroundColor Cyan

    if ($Task -eq "build" -or $Task -eq "all") {
        Write-Host "[svcs-dev] Building .svcs/bin/svcs.exe..." -ForegroundColor Cyan
        go build -o .svcs/bin/svcs.exe ./cmd/svcs
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }

    if ($Task -eq "test" -or $Task -eq "all") {
        Write-Host "[svcs-dev] Running go test -count=1 ./..." -ForegroundColor Cyan
        go test -count=1 ./...
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }
} finally {
    Pop-Location
}
