#!/usr/bin/env pwsh
<#
.SYNOPSIS
    Enforces that nothing is wired behind the composition root's back.

.DESCRIPTION
    Two checks:

    1. No func init() outside cmd/.
       A package-level side effect is wiring you cannot see, and wiring belongs in
       cmd/openload/main.go where it can be read. The single exception below is listed
       with its reason, so adding another is a deliberate, reviewable act rather than a
       quiet one.

    2. core/ must not import a framework.
       core holds entities and ports. A port that depends on a web framework, a database
       driver or a gRPC stack is not a port, and importing one there would make the
       vocabulary untestable and unswappable.

    Run from the repository root. Exits 1 on any violation.
#>
$ErrorActionPreference = 'Stop'

# file (relative, forward slashes) -> why an init() is acceptable there
$initAllowList = @{
    'adapters/execution/grpc/runner.go' = 'gRPC codec registration: encoding.RegisterCodec writes to a global registry with no injection point'
}

# A package whose first path segment contains a dot is third-party, plus the stdlib
# packages that would turn core into an infrastructure layer.
$forbiddenCoreImports = @(
    'github.com/gofiber',
    'gorm.io/',
    'github.com/aws/',
    'github.com/ClickHouse',
    'github.com/coder/websocket',
    'google.golang.org/grpc',
    'github.com/jhump/',
    'github.com/robfig/cron',
    'database/sql',
    'net/http',
    'os/exec'
)

$root = (Get-Location).Path
$problems = 0

# ---------------------------------------------------------------------------
# 1. func init() outside cmd/
# ---------------------------------------------------------------------------
$outsideCmd = Get-ChildItem -Recurse -Filter *.go -File |
    Where-Object { $_.FullName -notlike '*\.git\*' -and $_.FullName -notlike '*\cmd\*' }

foreach ($file in $outsideCmd) {
    $rel = $file.FullName.Replace($root + '\', '').Replace('\', '/')
    $hits = Select-String -Path $file.FullName -Pattern 'func init\(\)'
    if (-not $hits) { continue }
    if ($initAllowList.ContainsKey($rel)) { continue }

    foreach ($hit in $hits) {
        Write-Host "VIOLATION  $rel`:$($hit.LineNumber)  defines func init() outside cmd/" -ForegroundColor Red
        Write-Host '           wiring belongs in cmd/openload/main.go, where it can be read' -ForegroundColor DarkGray
        $problems++
    }
}

# ---------------------------------------------------------------------------
# 2. frameworks inside core/
# ---------------------------------------------------------------------------
$coreListing = & go list -f '{{.ImportPath}}|{{range .Imports}}{{.}} {{end}}' ./core/...
if ($LASTEXITCODE -ne 0) { throw 'go list failed for ./core/...' }

foreach ($line in $coreListing) {
    $parts = $line -split '\|'
    $pkg = $parts[0].Replace('openload-backend/', '')
    foreach ($imp in @($parts[1] -split '\s+' | Where-Object { $_ })) {
        foreach ($bad in $forbiddenCoreImports) {
            if ($imp.StartsWith($bad)) {
                Write-Host "VIOLATION  $pkg  imports  $imp" -ForegroundColor Red
                Write-Host '           core holds entities and ports; move this into an adapter' -ForegroundColor DarkGray
                $problems++
            }
        }
    }
}

Write-Host ''
if ($problems -gt 0) {
    Write-Host "$problems port violation(s)." -ForegroundColor Red
    exit 1
}
Write-Host 'ports OK  (no init() outside cmd, core is free of frameworks)' -ForegroundColor Green
