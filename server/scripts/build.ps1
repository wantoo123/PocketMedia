[CmdletBinding()]
param(
  [string]$Version = "0.1.0",
  [switch]$SkipFrontend,
  [switch]$SkipZip,
  [string]$FfmpegDir = "third_party\ffmpeg\windows-amd64"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
  Write-Host "== PocketMedia build $Version =="

  if (-not $SkipFrontend) {
    Write-Host "-- building phone frontend"
    Push-Location web
    try {
      if (Test-Path package-lock.json) { npm ci } else { npm install }
      npm run build
    } finally {
      Pop-Location
    }
  }
  if (-not (Test-Path "web\dist\index.html")) {
    throw "web\dist\index.html is missing; run without -SkipFrontend"
  }

  Write-Host "-- running Go tests"
  go test ./...

  Write-Host "-- building Windows executable"
  go tool mygo build -skip-installer
  $exe = "build\windows-amd64\PocketMedia.exe"
  if (-not (Test-Path $exe)) { throw "mygo build did not produce $exe" }

  if (-not (Test-Path (Join-Path $FfmpegDir "ffmpeg.exe"))) {
    throw "ffmpeg not found in $FfmpegDir; run scripts\fetch-ffmpeg.ps1 first"
  }

  $name = "PocketMedia-$Version-win64"
  $stageRoot = "build\package"
  $releaseDir = "build\releases"
  Remove-Item -Recurse -Force $stageRoot -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path $stageRoot, $releaseDir | Out-Null
  $full = Join-Path $stageRoot $name
  $lite = Join-Path $stageRoot "$name-lite"
  New-Item -ItemType Directory -Force -Path $full, $lite | Out-Null

  Copy-Item $exe (Join-Path $full "PocketMedia.exe")
  Copy-Item $exe (Join-Path $lite "PocketMedia.exe")
  foreach ($doc in @("README.txt", "THIRD-PARTY-NOTICES.txt")) {
    Copy-Item (Join-Path "packaging" $doc) (Join-Path $full $doc)
    Copy-Item (Join-Path "packaging" $doc) (Join-Path $lite $doc)
  }

  $tools = Join-Path $full "tools"
  New-Item -ItemType Directory -Force -Path $tools | Out-Null
  Get-ChildItem $FfmpegDir -File | Where-Object {
    $_.Extension -in @(".exe", ".dll") -or $_.Name -like "LICENSE*" -or $_.Name -eq "VERSION.txt"
  } | ForEach-Object { Copy-Item $_.FullName (Join-Path $tools $_.Name) }

  # A whitelist audit: only the exe, two documents and the tools directory.
  $allowedFull = @("PocketMedia.exe", "README.txt", "THIRD-PARTY-NOTICES.txt")
  $allowedTools = @("ffmpeg.exe", "ffprobe.exe", "LICENSE.ffmpeg.txt", "VERSION.txt")
  $fullRoot = (Resolve-Path -LiteralPath $full).Path
  Get-ChildItem $full -Recurse -File | ForEach-Object {
    $rel = $_.FullName.Substring($fullRoot.Length + 1)
    if ($rel -like "tools\*") {
      $toolName = $rel.Substring(6)
      $ok = $allowedTools -contains $toolName -or
        ($toolName -like "*.dll") -or
        ($toolName -like "avcodec-*") -or
        ($toolName -like "avformat-*") -or
        ($toolName -like "avutil-*") -or
        ($toolName -like "avfilter-*") -or
        ($toolName -like "avdevice-*") -or
        ($toolName -like "swresample-*") -or
        ($toolName -like "swscale-*")
      if (-not $ok) { throw "unexpected file in package: $rel" }
    } elseif (-not ($allowedFull -contains $rel)) {
      throw "unexpected file in package: $rel"
    }
  }
  foreach ($required in @("PocketMedia.exe", "README.txt", "THIRD-PARTY-NOTICES.txt",
      "tools\ffmpeg.exe", "tools\ffprobe.exe", "tools\LICENSE.ffmpeg.txt")) {
    if (-not (Test-Path (Join-Path $full $required))) { throw "full package is missing $required" }
  }
  if (Test-Path (Join-Path $lite "tools")) { throw "lite package must not contain tools" }
  foreach ($forbidden in @(".mygo-files")) {
    if (Get-ChildItem $stageRoot -Recurse -Force -File -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -eq $forbidden }) {
      throw "build package contains $forbidden"
    }
  }

  if (-not $SkipZip) {
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $fullZip = Join-Path $releaseDir "$name.zip"
    $liteZip = Join-Path $releaseDir "$name-lite.zip"
    Remove-Item $fullZip, $liteZip -Force -ErrorAction SilentlyContinue
    Write-Host "-- compressing full package"
    Compress-Archive -Path $full -DestinationPath $fullZip -CompressionLevel Optimal
    Write-Host "-- compressing lite package"
    Compress-Archive -Path $lite -DestinationPath $liteZip -CompressionLevel Optimal

    foreach ($pair in @(@($fullZip, $full), @($liteZip, $lite))) {
      $zipPath = $pair[0]
      $expectedRoot = (Split-Path -Leaf $pair[1]) + "/"
      $archive = [System.IO.Compression.ZipFile]::OpenRead($zipPath)
      try {
        foreach ($entry in $archive.Entries) {
          $entryName = $entry.FullName.Replace([System.IO.Path]::DirectorySeparatorChar, '/')
          if (-not $entryName.StartsWith($expectedRoot)) {
            throw "zip entry outside the top-level folder: $entryName"
          }
          if ($entryName -match '(^|/)(data|logs|videos)/' -or
              $entryName -like "*.mygo-files*" -or
              $entryName -match '\.(mp4|mkv|avi|mov|webm|ts|m2ts)$') {
            throw "forbidden zip entry: $entryName"
          }
        }
      } finally {
        $archive.Dispose()
      }
    }

    $sums = @()
    foreach ($file in @($fullZip, $liteZip)) {
      $hash = (Get-FileHash -Algorithm SHA256 $file).Hash.ToLowerInvariant()
      $sums += "$hash  $(Split-Path -Leaf $file)"
    }
    $sumsPath = Join-Path $releaseDir "SHA256SUMS.txt"
    $text = ($sums -join "`n") + "`n"
    [System.IO.File]::WriteAllText($sumsPath, $text, (New-Object System.Text.UTF8Encoding($false)))
    $exeHash = (Get-FileHash -Algorithm SHA256 $exe).Hash.ToLowerInvariant()
    Write-Host "PocketMedia.exe SHA-256: $exeHash"
    Write-Host ""
    Get-ChildItem $releaseDir | Select-Object Name, Length | Format-Table -AutoSize
  }

  Write-Host ""
  Write-Host "Built: build\windows-amd64\PocketMedia.exe"
  Write-Host "Package: build\package\$name and $name-lite"
  if (-not $SkipZip) {
    Write-Host "Archives: build\releases\$name.zip and $name-lite.zip"
  }
} finally {
  Pop-Location
}
