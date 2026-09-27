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
    {run_id} are the same route. Methods are not collapsed: the unit compared is METHOD + path,
    so a route registered with a verb the spec does not document is caught as well.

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
    'GET /monitor' = 'ops dashboard, opt-in behind ENABLE_MONITOR; not part of the public API'
}

foreach ($f in @($router, $spec)) {
    if (-not (Test-Path $f)) { throw "missing $f - run this from the repository root" }
}

# ---------------------------------------------------------------------------
# What the code registers:  <router>.<Method>("/path")  ->  "METHOD /path"
#
# The unit is METHOD + path, not path. GET and DELETE on /runs/:run_id are two
# routes, and collapsing them to one hides a verb the spec never documented.
# ---------------------------------------------------------------------------
$rx = [regex]'(app|v1)\.(Get|Post|Put|Delete|Patch)\("([^"]+)"'
$registered = @()
foreach ($m in $rx.Matches((Get-Content $router -Raw))) {
    $prefix = if ($m.Groups[1].Value -eq 'v1') { '/api/v1' } else { '' }
    $path = $prefix + ($m.Groups[3].Value -replace ':(\w+)', '{$1}')
    $registered += ($m.Groups[2].Value.ToUpperInvariant() + ' ' + $path)
}
$registered = @($registered | Sort-Object -Unique)

# ---------------------------------------------------------------------------
# What the spec documents: a two-space path key, then four-space method keys
# under it. Read as a state machine rather than a regex over the whole file, so
# a method can never be attributed to the wrong path.
# ---------------------------------------------------------------------------
$documented = @()
$currentPath = ''
foreach ($line in (Get-Content $spec)) {
    if ($line -match '^  (/\S+):\s*$') {
        $currentPath = $Matches[1]
        continue
    }
    if ($currentPath -and $line -match '^    (get|post|put|delete|patch):\s*$') {
        $documented += ($Matches[1].ToUpperInvariant() + ' ' + $currentPath)
    }
}
$documented = @($documented | Sort-Object -Unique)

$undocumented = @($registered | Where-Object { $_ -notin $documented -and -not $exempt.ContainsKey($_) })
$phantom      = @($documented | Where-Object { $_ -notin $registered })

Write-Host "routes registered: $($registered.Count)   operations documented: $($documented.Count)   exempt: $($exempt.Count)"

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
