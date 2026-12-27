# Simulate Windows Terminal and VS Code in isolated, temporary user folders.
param([switch]$WithNode)
$ErrorActionPreference = 'Stop'
$base = Join-Path ([IO.Path]::GetTempPath()) ('DevStack profiles ' + [guid]::NewGuid().ToString('N'))
$previous = @($env:DEVSTACK_HOME, $env:LOCALAPPDATA, $env:APPDATA, $env:Path)
New-Item -ItemType Directory -Path $base | Out-Null
$ds = Join-Path $base 'ds.exe'
Copy-Item (Join-Path $PSScriptRoot 'ds.exe') $ds
function Invoke-TestCLI {
    & $ds @args
    if ($LASTEXITCODE -ne 0) { throw "Failed: $args" }
}
try {
    $env:DEVSTACK_HOME = $base
    $env:LOCALAPPDATA = Join-Path $base 'Local'
    $env:APPDATA = Join-Path $base 'Roaming'
    $windows = Join-Path $base 'Local\Microsoft\Windows Terminal\settings.json'
    $vscode = Join-Path $base 'Roaming\Code\User\settings.json'
    foreach ($file in @($windows,$vscode)) {
        New-Item -ItemType Directory -Path (Split-Path $file) -Force | Out-Null
        Set-Content -Path $file -Encoding UTF8 -Value '{/* preserve */ "test": 1,}'
    }
    $expected = (Get-FileHash $windows).Hash
    Invoke-TestCLI terminal default
    Invoke-TestCLI terminal default
    $status = & $ds terminal status
    if ($LASTEXITCODE -ne 0) { throw 'Profile status failed' }
    foreach ($file in @($windows,$vscode)) {
        if (!(Select-String -Quiet -SimpleMatch 'DevStack Terminal' -Path $file)) { throw 'Profile registration failed' }
    }
    Invoke-TestCLI terminal restore
    foreach ($file in @($windows,$vscode)) {
        if ((Get-FileHash $file).Hash -ne $expected) { throw 'Profile restore failed' }
    }
    if ($WithNode) {
        Invoke-TestCLI install node@22.24.0
        Invoke-TestCLI install node@24.24.0
        Invoke-TestCLI new-node alpha 22.24.0
        Invoke-TestCLI new-node beta 24.24.0
        $env:Path = "$base\shims;$base;" + $env:Path
        foreach ($project in @('alpha','beta')) {
            Push-Location "$base\www\$project"
            try {
                $want = if ($project -eq 'alpha') { 'v22.24.0' } else { 'v24.24.0' }
                $actual = & "$base\shims\node.exe" -v
                if ($actual -ne $want) { throw "Expected $want, got $actual" }
                & "$base\shims\npm.exe" --version
                if ($LASTEXITCODE -ne 0) { throw 'npm failed' }
            } finally { Pop-Location }
        }
    }
    Write-Host 'PASS'
} finally {
    try { if ($WithNode) { Invoke-TestCLI shutdown } } finally {
        $env:DEVSTACK_HOME = $previous[0]
        $env:LOCALAPPDATA = $previous[1]
        $env:APPDATA = $previous[2]
        $env:Path = $previous[3]
        Write-Host "Test files preserved at $base"
    }
}
