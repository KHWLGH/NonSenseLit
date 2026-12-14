param(
    [ValidateSet('windows/amd64', 'darwin/arm64', 'darwin/amd64', 'linux/amd64', 'linux/arm64')]
    [string]$Platform = 'windows/amd64',
    [switch]$SkipInstaller
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$oldCGO = $env:CGO_ENABLED

function Get-FileSha256Hex([string]$Path) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $fs = [System.IO.File]::OpenRead($Path)
        try {
            $bytes = $sha.ComputeHash($fs)
        } finally {
            $fs.Dispose()
        }
        return ([System.BitConverter]::ToString($bytes)).Replace('-', '').ToLowerInvariant()
    } finally {
        $sha.Dispose()
    }
}

Push-Location $repoRoot
try {
    $env:CGO_ENABLED = '0'
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false)

    $version = (& go run ./tools/ci version).Trim()
    if ($LASTEXITCODE -ne 0 -or !$version) {
        throw 'Version gate failed (tools/ci version).'
    }
    Write-Host "==> Verified NonSenseLit version: v$version"

    $releaseDir = Join-Path $repoRoot 'dist\release'

    if ($SkipInstaller) {
        if ($Platform -ne 'windows/amd64') {
            throw '-SkipInstaller is only supported with -Platform windows/amd64.'
        }
        $mygoVer = (& go list -m -f '{{.Version}}' github.com/egoist/mygo).Trim()
        if ($LASTEXITCODE -ne 0 -or !$mygoVer) {
            throw 'Unable to read pinned github.com/egoist/mygo version from go.mod.'
        }
        Write-Host "==> Building windows/amd64 via mygo@$mygoVer (-skip-installer)..."
        & go run ("github.com/egoist/mygo/cmd/mygo@" + $mygoVer) build -platform windows/amd64 -skip-installer -o dist
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

        $targetDir = Join-Path $repoRoot 'dist\windows-amd64'
        $exePath = Join-Path $targetDir 'NonSenseLit.exe'
        if (!(Test-Path -LiteralPath $exePath -PathType Leaf)) {
            throw "Missing $exePath after mygo build."
        }
        New-Item -ItemType Directory -Force -Path $releaseDir | Out-Null

        $zipName = "nonsenselit-$version-windows-amd64.zip"
        $zipPath = Join-Path $releaseDir $zipName
        if (Test-Path -LiteralPath $zipPath) { Remove-Item -LiteralPath $zipPath -Force }

        $stageDir = Join-Path $releaseDir '_portable-stage'
        if (Test-Path -LiteralPath $stageDir) { Remove-Item -LiteralPath $stageDir -Recurse -Force }
        New-Item -ItemType Directory -Force -Path $stageDir | Out-Null
        try {
            Get-ChildItem -LiteralPath $targetDir -Force | Where-Object {
                $_.Name -notlike '.mygo*' -and
                $_.Name -ne 'install.ps1' -and
                $_.Name -notlike '*-setup-*.exe' -and
                $_.Name -notlike 'update-*.json' -and
                $_.Name -notlike '*.tar.gz' -and
                $_.Name -notlike '*.delta'
            } | ForEach-Object {
                Copy-Item -LiteralPath $_.FullName -Destination (Join-Path $stageDir $_.Name) -Recurse -Force
            }

            $sevenZip = Get-Command '7z' -ErrorAction SilentlyContinue
            if ($sevenZip) {
                Write-Host "==> Packing portable ZIP via $($sevenZip.Source)..."
                & $sevenZip.Source a -tzip -mx=9 -bso0 -bsp0 $zipPath (Join-Path $stageDir '*')
                if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
            } else {
                Write-Host '==> Packing portable ZIP via Compress-Archive...'
                Compress-Archive -Path (Join-Path $stageDir '*') -DestinationPath $zipPath -CompressionLevel Optimal
            }
        } finally {
            if (Test-Path -LiteralPath $stageDir) { Remove-Item -LiteralPath $stageDir -Recurse -Force }
        }

        $zipHash = Get-FileSha256Hex $zipPath
        $sumPath = Join-Path $releaseDir 'SHA256SUMS-windows-amd64.txt'
        [System.IO.File]::WriteAllText($sumPath, "$zipHash  $zipName`n", $utf8NoBom)

        Write-Host ''
        Write-Host "==> Portable packaging complete (v$version) -> dist\release\:"
        Write-Host "    $zipHash  $zipName"
        return
    }

    Write-Host "==> Running native MyGo packaging via tools/ci build $Platform..."
    & go run ./tools/ci build $Platform
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

    # Sync Winget manifests when the native Windows NSIS installer was produced
    if ($Platform -eq 'windows/amd64') {
        $setupName = "nonsenselit-setup-$version-amd64.exe"
        $setupPath = Join-Path $releaseDir $setupName
        $wingetSrc = Join-Path $PSScriptRoot 'winget'
        if ((Test-Path -LiteralPath $setupPath -PathType Leaf) -and (Test-Path -LiteralPath $wingetSrc -PathType Container)) {
            $setupHash = (Get-FileSha256Hex $setupPath).ToUpperInvariant()
            $wingetOut = Join-Path $releaseDir 'winget'
            if (Test-Path -LiteralPath $wingetOut) { Remove-Item -LiteralPath $wingetOut -Recurse -Force }
            New-Item -ItemType Directory -Force -Path $wingetOut | Out-Null
            foreach ($mf in (Get-ChildItem -Path $wingetSrc -Filter '*.yaml')) {
                $txt = ([System.IO.File]::ReadAllText($mf.FullName, $utf8NoBom)) -replace "`r`n", "`n"
                $txt = [regex]::Replace($txt, '(?m)^PackageVersion:\s*.+$', "PackageVersion: $version")
                $txt = [regex]::Replace($txt, '/releases/download/v[^/]+/nonsenselit-setup-[^/\r\n]+-amd64\.exe', "/releases/download/v$version/$setupName")
                $txt = [regex]::Replace($txt, '/releases/tag/v[^\r\n]+', "/releases/tag/v$version")
                $txt = [regex]::Replace($txt, '(?m)^(\s*InstallerSha256:\s*).+$', "`${1}$setupHash")
                [System.IO.File]::WriteAllText((Join-Path $wingetOut $mf.Name), $txt, $utf8NoBom)
            }
            Write-Host "==> Synced Winget manifests -> dist\release\winget\"
        }
    }

    $target = $Platform -replace '/', '-'
    $sumFile = Join-Path $releaseDir "SHA256SUMS-$target.txt"
    if (Test-Path -LiteralPath $sumFile -PathType Leaf) {
        Write-Host ''
        Write-Host "==> Packaging complete (v$version) -> dist\release\:"
        Get-Content -LiteralPath $sumFile | ForEach-Object { Write-Host "    $_" }
    }
} finally {
    $env:CGO_ENABLED = $oldCGO
    Pop-Location
}
