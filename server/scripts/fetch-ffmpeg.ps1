[CmdletBinding()]
param(
  [string]$Url = "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-n9.1-latest-win64-lgpl-shared-9.1.zip",
  [string]$Sha256 = "085c496ab8e99bbe67757ac25ccf7f976b61678c3a598a361bfe654c29428a22",
  [switch]$Force
)

$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
  $dest = "third_party\ffmpeg\windows-amd64"
  if ((Test-Path (Join-Path $dest "ffmpeg.exe")) -and -not $Force) {
    Write-Host "ffmpeg already present in $dest (use -Force to replace)"
    return
  }

  $work = "third_party\ffmpeg\.download"
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path $work | Out-Null
  $zip = Join-Path $work "ffmpeg.zip"
  Write-Host "downloading $Url"
  Invoke-WebRequest -Uri $Url -OutFile $zip
  $actual = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLowerInvariant()
  if ($actual -ne $Sha256.ToLowerInvariant()) {
    throw "SHA-256 mismatch: got $actual, expected $Sha256. The upstream 'latest' asset may have changed; update the pinned URL/hash or provide a build manually."
  }
  Expand-Archive -LiteralPath $zip -DestinationPath (Join-Path $work "extract")
  $base = Get-ChildItem (Join-Path $work "extract") -Directory | Select-Object -First 1
  if (-not $base) { throw "unexpected archive layout" }
  Remove-Item -Recurse -Force $dest -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path $dest | Out-Null
  Copy-Item (Join-Path $base.FullName "bin\ffmpeg.exe") $dest
  Copy-Item (Join-Path $base.FullName "bin\ffprobe.exe") $dest
  Get-ChildItem (Join-Path $base.FullName "bin") -Filter "*.dll" | Copy-Item -Destination $dest
  Copy-Item (Join-Path $base.FullName "LICENSE.txt") (Join-Path $dest "LICENSE.ffmpeg.txt")
  @(
    "FFmpeg LGPL shared build"
    "Source: $Url"
    "Archive SHA-256: $($Sha256.ToLowerInvariant())"
    "Extracted: $(Get-Date -Format 'yyyy-MM-dd')"
  ) | Set-Content (Join-Path $dest "VERSION.txt") -Encoding UTF8
  Remove-Item -Recurse -Force $work
  Write-Host "ffmpeg installed in $dest"
} finally {
  Pop-Location
}
