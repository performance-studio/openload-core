#!/usr/bin/env pwsh
<#
.SYNOPSIS
    Asserts that the published API contract and the registered routes agree, both ways.

.DESCRIPTION
    The UI is a separate repository that consumes this contract, so the contract cannot be
    allowed to rot. This checks both directions:

      registered in code but not documented  -> the spec is incomplete, and a UI author
                                                would have to read Go to find the endpoint
      documented but not registered          -> the spec promises something that is not there

    Path parameters are normalised before comparison, because Go's :run_id and OpenAPI's
    {run_id} are the same route.

    Routes that are deliberately not public are listed in $exempt with a reason.

    NOTE FOR EDITORS: keep this file ASCII-only. Windows PowerShell 5.1 reads a UTF-8 file
    without a BOM as ANSI, so a non-ASCII character inside a string literal breaks parsing.
    The same applies to every .ps1 in this directory.

    Run from the repository root. Exits 1 on any drift.
#>
$ErrorActionPreference = 'Stop'

$router = 'adapters/http/router/router.go'
$spec   = 'adapters/http/openapi/spec/openapi.yaml'

# Registered, but deliberately not part of the public contract.
$exempt = @{
    '/monitor' = 'ops dashboard, opt-in behind ENABLE_MONITOR; not part of the public API'
}

foreach ($f in @($router, $spec)) {
    if (-not (Test-Path $f)) { throw "missing $f - run this from the repository root" }
}

# ---------------------------------------------------------------------------
# Routes the code registers:  <router>.<Method>("/path")
# ---------------------------------------------------------------------------
$rx = [regex]'(app|v1)\.(Get|Post|Put|Delete|Patch)\("([^"]+)"'
$routes = @()
foreach ($m in $rx.Matches((Get-Content $router -Raw))) {
    $prefix = if ($m.Groups[1].Value -eq 'v1') { '/api/v1' } else { '' }
    $routes += ($prefix + ($m.Groups[3].Value -replace ':(\w+)', '{$1}'))
}
$routes = @($routes | Sort-Object -Unique)

# ---------------------------------------------------------------------------
# Paths the spec documents:  "^  /path:"
# ---------------------------------------------------------------------------
$paths = @(
    Select-String -Path $spec -Pattern '^  (/\S+):' |
        ForEach-Object { $_.Matches[0].Groups[1].Value } |
        Sort-Object -Unique
)

$undocumented = @($routes | Where-Object { $_ -notin $paths -and -not $exempt.ContainsKey($_) })
$phantom      = @($paths  | Where-Object { $_ -notin $routes })

Write-Host "routes registered: $($routes.Count)   paths documented: $($paths.Count)   exempt: $($exempt.Count)"

$problems = 0

if ($undocumented.Count -gt 0) {
    Write-Host ''
    Write-Host 'REGISTERED BUT NOT DOCUMENTED - the spec is incomplete:' -ForegroundColor Red
    foreach ($r in $undocumented) { Write-Host "  $r" -ForegroundColor Red }
    $problems += $undocumented.Count
}

if ($phantom.Count -gt 0) {
    Write-Host ''
    Write-Host 'DOCUMENTED BUT NOT REGISTERED - the spec promises something absent:' -ForegroundColor Red
    foreach ($p in $phantom) { Write-Host "  $p" -ForegroundColor Red }
    $problems += $phantom.Count
}

Write-Host ''
if ($problems -gt 0) {
    Write-Host "$problems contract drift(s)." -ForegroundColor Red
    Write-Host "Update $spec (or $router if the spec is right)." -ForegroundColor DarkGray
    exit 1
}
Write-Host 'contract OK  (every registered route is documented, and nothing documented is missing)' -ForegroundColor Green
