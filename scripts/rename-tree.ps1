#!/usr/bin/env pwsh
<#
.SYNOPSIS
    Rename this repository's Go tree from layer-first to role-first.

.DESCRIPTION
    Turns this:

        openload_back/internal/domain/...        openload_back/internal/delivery/http/...
        openload_back/internal/application/...   openload_back/config/, pkg/,
        openload_back/internal/infrastructure/... openload_back/internal/database/
        openload_back/cmd/main/                  openload_back/Makefile, go.mod

    into this:

        core/  app/  adapters/  platform/  cmd/openload/
        Makefile, go.mod at the repository root

    The point is legibility: today the top level says which *pattern* a package follows, not what
    the product does. See docs/ARCHITECTURE.md ("Known debts", item 1).

    Only directory locations and import path strings change. No identifiers, package names, types
    or function bodies are touched, so the diff is mechanical and reviewable.

    DRY RUN BY DEFAULT. Pass -Apply to make changes.

.PARAMETER Apply
    Actually perform the rename. Without it, only prints what would happen.

.PARAMETER SkipVerify
    Skip the go build / vet / test verification after applying.

.EXAMPLE
    ./scripts/rename-tree.ps1              # show the plan
    ./scripts/rename-tree.ps1 -Apply       # do it

.NOTES
    Requirements: git, go. Run from the repository root on a clean working tree.
    Recommended: do this on its own branch, and commit nothing else with it, so it can be
    reviewed (and reverted) as a pure rename.
#>
[CmdletBinding()]
param(
    [switch]$Apply,
    [switch]$SkipVerify
)

$ErrorActionPreference = 'Stop'

# ---------------------------------------------------------------------------
# Directory moves. Order matters only for readability; each path is independent.
# ---------------------------------------------------------------------------
$dirMoves = @(
    @{ From = 'openload_back/internal/domain';         To = 'core' }
    @{ From = 'openload_back/internal/application';    To = 'app' }
    @{ From = 'openload_back/internal/infrastructure'; To = 'adapters' }
    @{ From = 'openload_back/internal/delivery/http';  To = 'adapters/http' }
    @{ From = 'openload_back/internal/database';       To = 'platform/database' }
    @{ From = 'openload_back/config';                  To = 'platform/config' }
    @{ From = 'openload_back/pkg/randutil';            To = 'platform/randutil' }
    @{ From = 'openload_back/pkg/storage';             To = 'platform/storage' }
    @{ From = 'openload_back/cmd/main';                To = 'cmd/openload' }
)

# ---------------------------------------------------------------------------
# Import path rewrites, applied to every .go file. Longest prefixes first so
# 'internal/delivery/http' wins over 'internal/delivery' if the latter is added.
# ---------------------------------------------------------------------------
$importRewrites = [ordered]@{
    'openload-backend/internal/infrastructure/execution' = 'openload-backend/adapters/execution'
    'openload-backend/internal/infrastructure'           = 'openload-backend/adapters'
    'openload-backend/internal/delivery/http'            = 'openload-backend/adapters/http'
    'openload-backend/internal/delivery'                 = 'openload-backend/adapters'
    'openload-backend/internal/domain'                   = 'openload-backend/core'
    'openload-backend/internal/application'              = 'openload-backend/app'
    'openload-backend/internal/database'                 = 'openload-backend/platform/database'
    'openload-backend/config'                            = 'openload-backend/platform/config'
    'openload-backend/pkg/storage'                       = 'openload-backend/platform/storage'
    'openload-backend/pkg/randutil'                      = 'openload-backend/platform/randutil'
    'openload-backend/pkg'                               = 'openload-backend/platform'
}

# ---------------------------------------------------------------------------
# Non-Go files whose *content* references old paths and must be updated too.
# ---------------------------------------------------------------------------
$fileRewrites = @{
    '.dockerignore'                            = @{ 'openload_back/bin/' = 'bin/' }
    '.github/instructions/go.instructions.md'  = @{ 'openload_back/**/*.go' = '**/*.go' }
    'deployment/Dockerfile.backend'            = @{ 'openload_back/' = '' }
}

# Files to delete after the rename: their subject matter no longer exists here.
$filesToDelete = @(
    'openload_back/README.md'                      # superseded by the root README + docs/ARCHITECTURE.md
)

# ---------------------------------------------------------------------------
function Get-Plan {
    Write-Host ''
    Write-Host 'Directory moves:' -ForegroundColor Cyan
    foreach ($m in $dirMoves) { Write-Host ("  {0,-42} -> {1}" -f $m.From, $m.To) }
    Write-Host ''
    Write-Host 'Files also moving to the repository root:' -ForegroundColor Cyan
    Write-Host '  openload_back/go.mod, go.sum     -> go.mod, go.sum'
    Write-Host '  openload_back/Makefile           -> Makefile'
    Write-Host ''
    Write-Host 'Import path rewrites:' -ForegroundColor Cyan
    foreach ($k in $importRewrites.Keys) { Write-Host ("  {0,-56} -> {1}" -f $k, $importRewrites[$k]) }
    Write-Host ''
    Write-Host 'Deleted:' -ForegroundColor Cyan
    foreach ($f in $filesToDelete) { Write-Host "  $f" }
    Write-Host ''
}

function Assert-CleanTree {
    $dirty = git status --porcelain
    if ($dirty) {
        throw "Working tree is not clean. Commit or stash first, so this rename is reviewable on its own.`n$dirty"
    }
}

function Invoke-Rename {
    foreach ($m in $dirMoves) {
        if (-not (Test-Path $m.From)) { Write-Warning "skip (missing): $($m.From)"; continue }
        $parent = Split-Path $m.To -Parent
        if ($parent) { New-Item -ItemType Directory -Force -Path $parent | Out-Null }
        git mv $m.From $m.To
        Write-Host "moved $($m.From) -> $($m.To)"
    }

    # go.mod / go.sum / Makefile become root-level files: this repository *is* the backend.
    foreach ($f in @('go.mod', 'go.sum', 'Makefile')) {
        $src = "openload_back/$f"
        if (Test-Path $src) { git mv $src $f; Write-Host "moved $src -> $f" }
    }

    foreach ($f in $filesToDelete) {
        if (Test-Path $f) { git rm --quiet $f; Write-Host "deleted $f" }
    }

    # Rewrite import strings.
    $goFiles = Get-ChildItem -Recurse -Filter *.go -File |
        Where-Object { $_.FullName -notlike '*\.git\*' }
    $changed = 0
    foreach ($file in $goFiles) {
        $text = [IO.File]::ReadAllText($file.FullName)
        $original = $text
        foreach ($k in $importRewrites.Keys) { $text = $text.Replace($k, $importRewrites[$k]) }
        if ($text -ne $original) {
            [IO.File]::WriteAllText($file.FullName, $text)
            $changed++
        }
    }
    Write-Host "rewrote imports in $changed Go files"

    foreach ($rel in $fileRewrites.Keys) {
        if (-not (Test-Path $rel)) { continue }
        $text = [IO.File]::ReadAllText($rel)
        $original = $text
        foreach ($k in $fileRewrites[$rel].Keys) { $text = $text.Replace($k, $fileRewrites[$rel][$k]) }
        if ($text -ne $original) { [IO.File]::WriteAllText($rel, $text); Write-Host "updated $rel" }
    }
}

function Invoke-Verify {
    Write-Host ''
    Write-Host 'Verifying...' -ForegroundColor Cyan
    go build ./...
    if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
    go vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
    go test ./...
    if ($LASTEXITCODE -ne 0) { throw 'go test failed' }
    Write-Host 'All green.' -ForegroundColor Green
}

# ---------------------------------------------------------------------------
Assert-CleanTree
Get-Plan

if (-not $Apply) {
    Write-Host 'DRY RUN - nothing changed. Re-run with -Apply to perform the rename.' -ForegroundColor Yellow
    return
}

Invoke-Rename
if (-not $SkipVerify) { Invoke-Verify }

Write-Host ''
Write-Host 'Done. Review with:' -ForegroundColor Green
Write-Host '  git status --short'
Write-Host '  git diff --stat -M'
Write-Host ''
Write-Host 'Expect deletions/additions only from the renames; content changes should be import lines.' -ForegroundColor Yellow
