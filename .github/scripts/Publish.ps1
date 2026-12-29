# Only the release job has write access. Reuse the tested ZIP without rebuilding.
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$version = [semver]::Parse((Get-Content VERSION -Raw).Trim())
$tag = "v$version"
$repo = $env:GH_REPO
$tags = gh api --paginate "repos/$repo/releases?per_page=100" --jq '.[].tag_name'
foreach ($existing in $tags) {
    if ($existing -match '^v(\d+\.\d+\.\d+(?:-[\w.-]+)?)$') {
        $previous = $null
        if ([semver]::TryParse($Matches[1], [ref]$previous) -and $previous -ge $version) {
            Write-Host "Skipping $tag because $existing is already on GitHub Releases."
            return
        }
    }
}

# gh release create would otherwise silently use an existing tag at a different commit.
$refs = gh api "repos/$repo/git/matching-refs/tags/$tag" --jq '.[].ref'
if ($refs -contains "refs/tags/$tag") {
    throw "Tag $tag already exists without a release. Check its target before publishing."
}

$zip = "DevStack-$tag-windows-x64.zip"
gh api "repos/$repo/actions/artifacts/$env:ARTIFACT_ID/zip" > $zip
$hash = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLowerInvariant()
if ($hash -ne ($env:ARTIFACT_DIGEST -replace '^sha256:', '')) {
    throw 'Downloaded ZIP does not match the tested build'
}
$options = @()
if ($version.PreReleaseLabel) { $options += '--prerelease' }
$highlights = ''
$changelog = "release-notes/$tag.md"
if (Test-Path -LiteralPath $changelog) { $highlights = Get-Content -Raw -LiteralPath $changelog }
$notes = @"
$highlights

Tải **$zip**, giải nén và chạy DevStack.exe. Giữ ds.exe trong cùng thư mục.

[Kiểm thử và build Windows x64]($env:GITHUB_SERVER_URL/$repo/actions/runs/$env:GITHUB_RUN_ID)

SHA-256: $hash
"@
gh release create $tag $zip --target $env:GITHUB_SHA --title "DevStack $version · Windows x64" --notes $notes @options
