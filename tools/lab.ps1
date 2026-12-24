# SPDX-License-Identifier: GPL-3.0-only
param([ValidateSet('up','stop','status','logs','smoke','wire-smoke')][string]$Action='status')
$ErrorActionPreference='Stop'
$labRoot=Split-Path -Parent $PSScriptRoot
switch ($Action) {
 'up' {
   & py (Join-Path $PSScriptRoot 'reference.py')
   if ($LASTEXITCODE -ne 0) { throw 'Reference projection failed' }
   & docker compose --project-directory $labRoot up -d --build
 }
 'stop' { & docker compose --project-directory $labRoot stop }
 'status' { & docker compose --project-directory $labRoot ps }
 'logs' { & docker compose --project-directory $labRoot logs --tail 80 }
 'smoke' { & py (Join-Path $PSScriptRoot 'smoke.py') }
 'wire-smoke' {
   # Reuse the unchanged Transport interoperability client.
   $transportRoot=Join-Path (Split-Path -Parent $labRoot) 'blustone-transport'
   $goExe=Join-Path $transportRoot '.tools/go/bin/go.exe'
   if (-not (Test-Path -LiteralPath $goExe)) { $goExe=(Get-Command go -CommandType Application -ErrorAction Stop).Source }
   $localDir=Join-Path $labRoot '.local'
   New-Item -ItemType Directory -Force $localDir | Out-Null
   $clientExe=Join-Path $localDir 'smoke-client.exe'
   Push-Location $transportRoot
   try {
     & $goExe build -o $clientExe ./cmd/smoke-client
     if ($LASTEXITCODE -ne 0) { throw 'Transport smoke-client build failed' }
   } finally { Pop-Location }
   # Same adapter for A/B here: this is not a two-adapter acceptance test.
   & $clientExe -a http://127.0.0.1:18180 -b http://127.0.0.1:18180
 }
}
if ($LASTEXITCODE -ne 0) { throw "Fixture lab command failed: $Action" }
