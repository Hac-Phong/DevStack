# Run from the Windows distribution. This test never edits hosts or the trust store.
param([switch]$WithMySQL, [switch]$TestEmptyLocalPassword)
$ErrorActionPreference = 'Stop'
$ds = Join-Path $PSScriptRoot 'ds.exe'
if (!(Test-Path $ds)) { throw 'Run this script next to ds.exe in a built release.' }
$previousHome = $env:DEVSTACK_HOME
$tempHome = Join-Path ([IO.Path]::GetTempPath()) ('DevStack-test-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tempHome | Out-Null
$env:DEVSTACK_HOME = $tempHome
function Invoke-DevStack {
    & $ds @args
    if ($LASTEXITCODE -ne 0) { throw "DevStack command failed: $args" }
}
try {
    Write-Host "Test workspace: $tempHome"
    New-Item -ItemType Directory -Path "$tempHome\config" | Out-Null
    @('http: 18080','https: 18443','caddy: "2.11.9"','mysql: ""','dbport: 13306') | Set-Content -Encoding ASCII "$tempHome\config\settings.yaml"
    if ($WithMySQL) { Invoke-DevStack mysql 8.4.13.1 }
    Invoke-DevStack install stack
    Invoke-DevStack doctor
    Invoke-DevStack start
    $status = & $ds --json status | ConvertFrom-Json
    if ($status.Config.Projects) { throw 'Unexpected project' }
    $expected = @('php','caddy')
    if ($WithMySQL) { $expected += 'mysql' }
    foreach ($id in $expected) {
        if (!($status.Services | Where-Object { $_.ID -eq $id -and $_.State -eq 'running' })) { throw "$id did not start" }
    }
    if (Get-ChildItem -Force "$tempHome\www") { throw 'www changed' }
    $homePage = & curl.exe --noproxy '*' -4 -fsS 'http://localhost:18080/'
    if ($LASTEXITCODE -ne 0 -or ($homePage -join ' ') -notmatch '8\.4\.29') { throw 'Empty localhost failed' }
    '<?php echo "PHP ".PHP_VERSION; ?>' | Set-Content -Encoding ASCII "$tempHome\www\hello.php"
    $hello = & curl.exe --noproxy '*' -4 -fsS 'http://localhost:18080/hello.php'
    if ($LASTEXITCODE -ne 0 -or $hello -notmatch 'PHP 8\.4\.29') { throw 'Local PHP script failed' }
    if ($WithMySQL) { Invoke-DevStack db schemas }
    Invoke-DevStack restart php
    Invoke-DevStack stop
    Invoke-DevStack install php@8.3.38
    Invoke-DevStack new shop 8.4.29 shop.test
    Invoke-DevStack new blog 8.3.38 blog.test https
    Invoke-DevStack doctor
    Invoke-DevStack start
    $shop = & curl.exe --noproxy '*' --silent --show-error --fail --resolve 'shop.test:18080:127.0.0.1' 'http://shop.test:18080/'
    if ($LASTEXITCODE -ne 0 -or $shop -notmatch 'PHP 8\.4\.29') { throw 'HTTP/PHP 8.4 failed' }
    $ca = "$tempHome\data\caddy\pki\authorities\local\root.crt"
    $blog = & curl.exe --noproxy '*' --silent --show-error --fail --cacert $ca --resolve 'blog.test:18443:127.0.0.1' 'https://blog.test:18443/'
    if ($LASTEXITCODE -ne 0 -or $blog -notmatch 'PHP 8\.3\.38') { throw 'TLS/PHP 8.3 failed' }
    Invoke-DevStack restart php-shop
    if ($WithMySQL) {
        @'
<?php
mysqli_report(MYSQLI_REPORT_ERROR | MYSQLI_REPORT_STRICT);
$key = trim(file_get_contents(__DIR__ . '/data/mysql-8.4.13.1.password'));
$db = new mysqli('127.0.0.1', 'root', $key, '', 13306);
if ($argv[1] === 'create') {
    $db->query('CREATE DATABASE stack_test');
    $db->query('CREATE TABLE stack_test.t (id INT PRIMARY KEY)');
    $db->query('INSERT INTO stack_test.t VALUES (42)');
}
if ((int)$db->query('SELECT id FROM stack_test.t')->fetch_row()[0] !== 42) { exit(1); }
echo "MySQL query passed.\n";
'@ | Set-Content -Encoding ASCII "$tempHome\query.php"
        $php = "$tempHome\bin\php\8.4.29\php.exe"
        & $php -c "$tempHome\run\php-shop.ini" "$tempHome\query.php" create
        if ($LASTEXITCODE -ne 0) { throw 'MySQL write failed' }
        $grid = & $ds --json db rows stack_test t | ConvertFrom-Json
        if ($LASTEXITCODE -ne 0 -or $grid.Rows[0][0] -ne '42') { throw 'Database Manager read failed' }
        Invoke-DevStack mysql-access 8.4.13.1 check
        if ($TestEmptyLocalPassword) {
            try {
                Invoke-DevStack mysql-access 8.4.13.1 disable-local-confirmed
                if ((Get-Item "$tempHome\data\mysql-8.4.13.1.password").Length -ne 0) { throw 'Password should be empty' }
                Invoke-DevStack restart mysql
                & $php -c "$tempHome\run\php-shop.ini" "$tempHome\query.php" read
                if ($LASTEXITCODE -ne 0) { throw 'Local connection test failed' }
            } finally {
                Invoke-DevStack mysql-access 8.4.13.1 generate
            }
        }
        Invoke-DevStack restart mysql
        & $php -c "$tempHome\run\php-shop.ini" "$tempHome\query.php" read
        if ($LASTEXITCODE -ne 0) { throw 'MySQL persistence check failed' }
    }
    Invoke-DevStack stop
    Write-Host 'PASS'
} finally {
    try { Invoke-DevStack shutdown } finally {
        $env:DEVSTACK_HOME = $previousHome
        Write-Host "Test files and logs preserved at $tempHome"
    }
}
