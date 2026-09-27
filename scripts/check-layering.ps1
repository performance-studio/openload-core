#!/usr/bin/env pwsh
<#
.SYNOPSIS
    Enforces the dependency rules that make the parts swappable.

.DESCRIPTION
    The rules, and why each one exists:

      core/      entities + ports   must not import any other package of this module.
                                    core is the vocabulary. A port that imports an
                                    implementation is not a port.

      app/       use cases          must not import adapters/.
                                    This is the seam that makes a run engine, a
                                    repository or a coordinator replaceable without
                                    touching a use case. It was made true by hand -
                                    this keeps it true.

      platform/  shared kit         must not import app/ or adapters/.
                                    Everything may depend on the kit; the kit may not
                                    depend on the things that depend on it.

    Deliberately allowed: adapters may import each other and may import app (a driver
    calling a use case is normal - adapters/scheduler does exactly that), and cmd/ may
    import anything, because it is the composition root.

    Run from the repository root. Exits 1 on any violation.
#>
$ErrorActionPreference = 'Stop'

$module = 'openload-backend'

$rules = @(
    @{ Bucket = 'core';     Forbidden = @('*');                  Why = 'core holds entities and ports only' }
    @{ Bucket = 'app';      Forbidden = @('adapters/');           Why = 'a use case must not know how anything is implemented' }
    @{ Bucket = 'platform'; Forbidden = @('app/', 'adapters/');   Why = 'the shared kit must not depend on what depends on it' }
)

$violations = 0

foreach ($rule in $rules) {
    $bucket = $rule.Bucket
    $listing = & go list -f '{{.ImportPath}}|{{range .Imports}}{{.}} {{end}}' "./$bucket/..."
    if ($LASTEXITCODE -ne 0) { throw "go list failed for ./$bucket/..." }

    foreach ($line in $listing) {
        $parts = $line -split '\|'
        $pkg = $parts[0].Replace("$module/", '')
        $imports = @($parts[1] -split '\s+' | Where-Object { $_ -like "$module/*" })

        foreach ($imp in $imports) {
            $rel = $imp.Replace("$module/", '')
            if ($rel -eq $pkg) { continue }
            if ($rel.StartsWith("$bucket/")) { continue }   # same bucket is always fine

            foreach ($forbidden in $rule.Forbidden) {
                $hit = if ($forbidden -eq '*') { $true } else { $rel.StartsWith($forbidden) }
                if ($hit) {
                    Write-Host "VIOLATION  $pkg  imports  $rel" -ForegroundColor Red
                    Write-Host "           $($rule.Why)" -ForegroundColor DarkGray
                    $violations++
                    break
                }
            }
        }
    }
}

Write-Host ''
if ($violations -gt 0) {
    Write-Host "$violations layering violation(s)." -ForegroundColor Red
    exit 1
}
Write-Host 'layering OK  (core -> nothing, app -> core, platform -> core)' -ForegroundColor Green
