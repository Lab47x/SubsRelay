# Install AgenticID (agid) on Windows from the latest GitHub release.
#   irm https://raw.githubusercontent.com/Lab47x/AgenticID/main/scripts/install.ps1 | iex
$ErrorActionPreference = "Stop"
$repo = "Lab47x/AgenticID"
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$dir = Join-Path $env:USERPROFILE ".local\bin"
$file = "agid_windows_$arch.zip"
$url = "https://github.com/$repo/releases/latest/download/$file"
$sums = "https://github.com/$repo/releases/latest/download/checksums.txt"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("agid-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $tmp, $dir | Out-Null
Write-Host "Downloading $url"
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
Copy-Item "$tmp\agid.exe" "$dir\agid.exe" -Force
Remove-Item -Recurse -Force $tmp
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not ($userPath -split ";" | Where-Object { $_ -eq $dir })) {
  [Environment]::SetEnvironmentVariable("Path", "$userPath;$dir", "User")
  Write-Host "Added $dir to your PATH. Open a new terminal."
}
Write-Host "Installed $dir\agid.exe. Run 'agid' to set up."
