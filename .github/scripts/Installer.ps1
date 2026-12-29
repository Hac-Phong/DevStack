$ErrorActionPreference = 'Stop'
$version = (Get-Content VERSION -Raw).Trim()
$compiler = Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'Inno Setup 6\ISCC.exe'
if (!(Test-Path -LiteralPath $compiler)) {
    choco install innosetup -y --no-progress
    if ($LASTEXITCODE) { throw 'Cannot install Inno Setup' }
}
& $compiler "/DAppVersion=$version" build/DevStack.iss
if ($LASTEXITCODE) { throw 'Installer compilation failed' }

# Exercise a clean install and an in-place upgrade in a disposable runner directory.
$installer = (Resolve-Path "release/installer/DevStack-v$version-setup-x64.exe").Path
$target = Join-Path $env:RUNNER_TEMP "DevStack Test $([guid]::NewGuid())"
$flags = @('/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART')
foreach ($pass in 1, 2) {
    $process = Start-Process -FilePath $installer -ArgumentList ($flags + "/DIR=""$target""") -Wait -WindowStyle Hidden -PassThru
    if ($process.ExitCode) { throw "Setup failed on pass $pass" }
    foreach ($file in Get-ChildItem release/DevStack -File) {
        if ((Get-FileHash $file.FullName).Hash -ne (Get-FileHash "$target/$($file.Name)").Hash) {
            throw "Setup mismatch for $($file.Name)"
        }
    }
    $cli = & "$target/ds.exe" version
    if ($LASTEXITCODE -or "$cli".Trim() -ne $version.Split('-')[0]) { throw 'Installed CLI version mismatch' }
    if ($pass -eq 1) {
        foreach ($folder in 'config','data','www','bin','packages') {
            New-Item -Path "$target/$folder" -ItemType Directory -Force | Out-Null
            Set-Content -Path "$target/$folder/keep.txt" -Value 'keep'
        }
    }
}
$process = Start-Process -FilePath "$target/unins000.exe" -ArgumentList $flags -Wait -WindowStyle Hidden -PassThru
if ($process.ExitCode -or (Test-Path "$target/DevStack.exe")) { throw 'Uninstall failed' }
foreach ($folder in 'config','data','www','bin','packages') {
    if ((Get-Content "$target/$folder/keep.txt") -ne 'keep') { throw "Lost user files in $folder" }
}
