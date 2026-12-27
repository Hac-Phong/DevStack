# Windows integration checks. All data stays in a newly created temporary home.
[CmdletBinding()]
param([switch]$WithDatabases)
$ErrorActionPreference = 'Stop'
$cli = Join-Path $PSScriptRoot 'ds.exe'
if (!(Test-Path -LiteralPath $cli)) { throw 'Run from the built DevStack folder.' }
$original = $env:DEVSTACK_HOME
$work = Join-Path ([IO.Path]::GetTempPath()) ('DevStack-093-' + [guid]::NewGuid().ToString('N'))
function Invoke-StackCheck {
    & $cli @args
    if ($LASTEXITCODE -ne 0) { throw "Failed ds command $args" }
}
function Test-StackHttp {
    param([string]$Url,[string]$Needle)
    $result = & curl.exe --noproxy '*' -4 -fsS --resolve 'demo.test:18080:127.0.0.1' $Url
    if ($LASTEXITCODE -ne 0 -or ($result -join ' ') -notmatch $Needle) { throw "HTTP check failed for $Url" }
}
New-Item -ItemType Directory -Path "$work\config" | Out-Null
$env:DEVSTACK_HOME = $work
try {
    Write-Host "DevStack test home $work"
    @('http: 18080','https: 18443','caddy: "2.11.9"','mysql: ""','dbport: 13306','localmode: always','phpport: 19000') | Set-Content -Encoding ASCII "$work\config\settings.yaml"
    Invoke-StackCheck engine nginx 1.30.9
    Invoke-StackCheck engine redis 8.12.2 16379
    Invoke-StackCheck install stack
    Invoke-StackCheck start
    Test-StackHttp 'http://localhost:18080/' '8\.4\.29'
    Invoke-StackCheck new demo 8.4.29 demo.test
    Test-StackHttp 'http://demo.test:18080/' '8\.4\.29'
    Invoke-StackCheck dbx redis ping
    Invoke-StackCheck dbx redis backup - "$work\test.rdb"
    Invoke-StackCheck stop redis
    Invoke-StackCheck dbx redis restore - "$work\test.rdb" --confirm
    Invoke-StackCheck start redis
    Invoke-StackCheck dbx redis ping
    Invoke-StackCheck stop
    Invoke-StackCheck engine redis off
    Invoke-StackCheck engine apache 2.4.72
    Invoke-StackCheck install stack
    Invoke-StackCheck start
    Test-StackHttp 'http://demo.test:18080/' '8\.4\.29'
    Invoke-StackCheck stop
    if ($WithDatabases) {
        foreach ($spec in @('postgres 17.9 15432 dump','mariadb 11.4.12 13307 sql','mongodb 8.0.25 27018 archive')) {
            $kind,$version,$port,$ext = $spec.Split(' ')
            Invoke-StackCheck engine $kind $version $port
            Invoke-StackCheck install stack
            Invoke-StackCheck start $kind
            Invoke-StackCheck dbx $kind ping
            Invoke-StackCheck dbx $kind create demo_db
            $list = Invoke-StackCheck dbx $kind list
            if (($list -join ' ') -notmatch 'demo_db') { throw "Missing database on $kind" }
            Invoke-StackCheck dbx $kind backup demo_db "$work\test.$ext"
            if ((Get-Item -LiteralPath "$work\test.$ext").Length -lt 1) { throw "Empty backup for $kind" }
            Invoke-StackCheck stop $kind
            Invoke-StackCheck engine $kind off
        }
    }
    Write-Host 'PASS'
} finally {
    try { Invoke-StackCheck shutdown } finally {
        $env:DEVSTACK_HOME = $original
        Write-Host "Test files retained at $work"
    }
}
