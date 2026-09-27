#!/usr/bin/env pwsh
<#
.SYNOPSIS
    The one command that tells you whether this repository is in a shippable state.

.DESCRIPTION
    Runs the whole gate, locally and in CI, so the two can never disagree:

        build              go build ./...
        vet                go vet ./...
        test               go test ./...
        layering           scripts/check-layering.ps1
        ports              scripts/check-ports.ps1
        contract           scripts/check-contract-drift.ps1

    Run from the repository root. Exits 1 on the first failure.
    Full run is roughly two minutes; platform/database and platform/storage/db/postgres
    dominate that.
#>
$ErrorActionPreference = 'Stop'
$root = (Get-Location).Path

# name -> command. The checks are invoked in-process rather than through a child shell,
# so this works identically under Windows PowerShell and under pwsh on the CI runner.
$steps = [ordered]@{
    'build'    = { & go build ./... }
    'vet'      = { & go vet ./... }
    'test'     = { & go test ./... }
    'layering' = { & "$root/scripts/check-layering.ps1" }
    'ports'    = { & "$root/scripts/check-ports.ps1" }
    'contract' = { & "$root/scripts/check-contract-drift.ps1" }
}

$failed = @()
$started = Get-Date

foreach ($name in $steps.Keys) {
    Write-Host ''
    Write-Host "--- $name ---" -ForegroundColor Cyan
    & $steps[$name]
    if ($LASTEXITCODE -ne 0) {
        $failed += $name
    }
}

$elapsed = [int]((Get-Date) - $started).TotalSeconds
Write-Host ''
if ($failed.Count -gt 0) {
    Write-Host "FAILED: $($failed -join ', ')  (${elapsed}s)" -ForegroundColor Red
    exit 1
}
Write-Host "all checks passed  (${elapsed}s)" -ForegroundColor Green
