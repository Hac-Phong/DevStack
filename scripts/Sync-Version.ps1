# Keep the CLI, desktop UI and Windows resource in sync with the release tag.
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$version = (Get-Content -LiteralPath "$root/VERSION" -Raw).Trim()
if ($version -cnotmatch '^(\d+\.\d+\.\d+)(?:-([a-z][a-z0-9]*(?:\.\d+)?))?$') {
    throw 'Expected VERSION like 1.0.0, 1.0.0-beta or 1.0.0-rc.1'
}
$number = $Matches[1]
$label = $version.Replace('-', ' ')
if ($version -match '(^|\.)0\d') { throw 'Version numbers must not have leading zeroes' }

function Sync-VersionText([string]$file, [string]$pattern, [string]$value) {
    $path = Join-Path $root $file
    $text = [IO.File]::ReadAllText($path)
    if ($text -cnotmatch $pattern) { throw "Version marker missing in $file" }
    $updated = $text -creplace $pattern, $value
    if ($updated -cne $text) { [IO.File]::WriteAllText($path, $updated) }
}
$digits = '\d+\.\d+\.\d+'
Sync-VersionText 'internal/update/release.go' '(?<=const Current = "v)[^"]+' $version
$display = "$digits(?: [a-z][a-z0-9]*(?:\.\d+)?)?"
Sync-VersionText 'README.md' "^# DevStack $display" "# DevStack $label"
Sync-VersionText 'cmd/ds/main.go' "(?<=const help = .DevStack )$display" $label
Sync-VersionText 'cmd/ds/main.go' ('(?<=r\.Text = ")' + $digits + '(?=")') $number
Sync-VersionText 'build/app.manifest' ('(?<=assemblyIdentity version=")' + $digits) $number
Sync-VersionText 'frontend/src/App.vue' "(?<=<span(?: class=.sub.)?>)$digits(?=</span>)" $number
Sync-VersionText 'frontend/src/Console.vue' "(?<=DevStack )$digits" $number
Sync-VersionText 'internal/stack/runtime.go' "(?<=DevStack )$digits" $number
Sync-VersionText 'internal/stack/localhost.php' "(?<=localhost &nbsp; / &nbsp; )$digits" $number
