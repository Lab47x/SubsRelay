# Install SubsRelay's agid on Windows from the latest release.
#   irm https://subsrelay.com/install.ps1 | iex
# AGID_BIN_DIR sets where agid goes (default ~\.local\bin); AGID_VERSION picks a release such as v1.2.3.
$ErrorActionPreference = "Stop"
$base = if ($env:AGID_DOWNLOAD_BASE) { $env:AGID_DOWNLOAD_BASE } else { "https://subsrelay.com/download" }
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$dir = if ($env:AGID_BIN_DIR) { $env:AGID_BIN_DIR } else { Join-Path $env:USERPROFILE ".local\bin" }
$file = "agid_windows_$arch.zip"
# Pick the release first, so the archive and its checksum come from the same one.
$tag = $env:AGID_VERSION
if (-not $tag) {
  try { $tag = ([string](Invoke-RestMethod -Uri "$base/latest" -UseBasicParsing)).Trim() }
  catch { throw "Could not find the latest SubsRelay release at $base" }
}
if ($tag -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$') { throw "Unexpected release name: $tag" }
$url = "$base/$tag/$file"
$sums = "$base/$tag/checksums.txt"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("agid-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $tmp, $dir | Out-Null
Write-Host "Downloading SubsRelay (agid) $tag for windows/$arch"
Invoke-WebRequest -Uri $url -OutFile "$tmp\agid.zip" -UseBasicParsing
try {
  Invoke-WebRequest -Uri $sums -OutFile "$tmp\checksums.txt" -UseBasicParsing
} catch {
  Remove-Item -Recurse -Force $tmp
  throw "Could not download checksums.txt; not installing an unverified file"
}
$want = Get-Content "$tmp\checksums.txt" | ForEach-Object { $p = $_ -split "\s+"; if ($p.Length -ge 2 -and $p[1] -eq $file) { $p[0] } } | Select-Object -First 1
if (-not $want) {
  Remove-Item -Recurse -Force $tmp
  throw "checksums.txt has no entry for $file"
}
$got = (Get-FileHash -Algorithm SHA256 "$tmp\agid.zip").Hash
if ($got -ine $want) {
  Remove-Item -Recurse -Force $tmp
  throw "Checksum mismatch for $file"
}
Expand-Archive -Path "$tmp\agid.zip" -DestinationPath $tmp -Force
$target = "$dir\agid.exe"
$updating = Test-Path $target
if ($updating) {
  # A running agid.exe (SubsRelay in the background) can't be overwritten, but it can be renamed.
  # Move it aside, and remove copies earlier updates moved aside once nothing runs them.
  Get-ChildItem -Path "$target.old-*" -ErrorAction SilentlyContinue | Remove-Item -Force -ErrorAction SilentlyContinue
  Move-Item -Path $target -Destination ("$target.old-" + [Guid]::NewGuid().ToString("N").Substring(0, 8)) -Force
}
Copy-Item "$tmp\agid.exe" $target -Force
Remove-Item -Recurse -Force $tmp
if ($updating) {
  # Restart SubsRelay if it runs in the background, so it uses the new version. Not fatal.
  try { & $target service restart --if-running } catch { Write-Host "Restart SubsRelay with: agid service restart" }
}
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not ($userPath -split ";" | Where-Object { $_ -eq $dir })) {
  [Environment]::SetEnvironmentVariable("Path", (($userPath, $dir) | Where-Object { $_ }) -join ";", "User")
  Write-Host "Added $dir to your PATH for new terminals."
}
# `irm ... | iex` runs in this PowerShell session, so agid also works here straight away.
if (-not ($env:Path -split ";" | Where-Object { $_ -eq $dir })) { $env:Path = "$env:Path;$dir" }
Write-Host "Installed SubsRelay at $dir\agid.exe. Run 'agid' to set up and link this machine to your SubsRelay account."
