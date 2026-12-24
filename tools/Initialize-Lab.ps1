# SPDX-License-Identifier: GPL-3.0-only
$ErrorActionPreference='Stop'
$labRoot=Split-Path -Parent $PSScriptRoot
$secretDir=Join-Path $labRoot '.secrets'
$transportRoot=Join-Path (Split-Path -Parent $labRoot) 'blustone-transport'
$goExe=Join-Path $transportRoot '.tools/go/bin/go.exe'
if (-not (Test-Path -LiteralPath $goExe)) { $goExe=(Get-Command go -CommandType Application -ErrorAction Stop).Source }
if (-not (Test-Path -LiteralPath $secretDir)) {
    Push-Location $transportRoot
    try {
        & $goExe run ./cmd/devcert -out $secretDir
        if ($LASTEXITCODE -ne 0) { throw 'Development PKI generation failed' }
    } finally { Pop-Location }
    $bytes=[byte[]]::new(32)
    [System.Security.Cryptography.RandomNumberGenerator]::Fill($bytes)
    [System.IO.File]::WriteAllBytes((Join-Path $secretDir 'accounts-storage.key'),$bytes)
    [System.Array]::Clear($bytes,0,$bytes.Length)
}
foreach ($name in @('ca.crt','accounts.crt','accounts.key','accounts-storage.key','session-service.crt','session-service.key','storage.key','adapter-a.crt','adapter-a.key','healthcheck.crt','healthcheck.key')) {
    if (-not (Test-Path -LiteralPath (Join-Path $secretDir $name))) {
        throw "Incomplete existing lab secrets ($name). Refusing silent key replacement."
    }
}
Write-Host 'Development keys present; existing material retained. Certificates expire after seven days.'
& py (Join-Path $PSScriptRoot 'world_cert.py')
if ($LASTEXITCODE -ne 0) {throw 'Validation certificate setup failed'}
