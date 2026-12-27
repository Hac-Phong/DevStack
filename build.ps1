$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
& "$PSScriptRoot/scripts/Sync-Version.ps1"
function Invoke-Checked {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program failed" }
}
Push-Location frontend
try {
    Invoke-Checked npm.cmd @('ci','--no-audit','--no-fund')
    Invoke-Checked npm.cmd @('run','build')
} finally { Pop-Location }
$env:CGO_ENABLED='0'
$env:GOARCH='amd64'
$env:GOOS='windows'
Invoke-Checked go @('run','github.com/akavel/rsrc@v0.10.2','-arch','amd64','-ico','build/icon.ico','-manifest','build/app.manifest','-o','app_windows_amd64.syso')
Invoke-Checked go @('test','-buildvcs=false','./...')
New-Item -ItemType Directory -Force release/DevStack | Out-Null
Invoke-Checked go @('build','-trimpath','-buildvcs=false','-tags','desktop,production','-ldflags','-s -w -H windowsgui','-o','release/DevStack/DevStack.exe','.')
Invoke-Checked go @('build','-trimpath','-buildvcs=false','-ldflags','-s -w','-o','release/DevStack/ds.exe','./cmd/ds')
Copy-Item README.md,THIRD_PARTY.txt,scripts/Test-DevStack.ps1,scripts/Test-Terminal.ps1,scripts/Test-Services.ps1,internal/stack/catalog.json -Destination release/DevStack
Write-Host 'Built release/DevStack'
