#!/usr/bin/env pwsh
<#
.SYNOPSIS
    The one command that tells you whether this repository is in a shippable state.

.DESCRIPTION
    Runs the whole gate, locally and in CI, so the two can never disagree:

        build              go build ./...
        vet                go vet ./...
        test               go test ./...
        layering           the core/app/platform dependency rules
        ports              no func init() outside cmd/, no frameworks inside core
        contract           registered routes and documented operations must agree

    The rules themselves live in Go, under tools/checks, so Linux, macOS and
    Windows run one implementation rather than three copies that drift apart.
    This script is the Windows entry point; scripts/verify.sh is its POSIX twin,
    and both just call the same program.

    Run from anywhere in the checkout. Exits 1 if any step failed, 2 if the
    command line or the checkout is unusable. A full run is roughly a minute;
    platform/database and platform/storage/db/postgres dominate that.
#>
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
    & go run ./tools/checks @args
    exit $LASTEXITCODE
}
finally {
    Pop-Location
}
