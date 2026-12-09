# Install AgenticID (agid) on Windows from the latest GitHub release.
#   irm https://raw.githubusercontent.com/musabshahab/AgenticID/main/scripts/install.ps1 | iex
$ErrorActionPreference = "Stop"
$repo = "musabshahab/AgenticID"
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$dir = Join-Path $env:USERPROFILE ".local\bin"
$url = "https://github.com/$repo/releases/latest/download/agid_windows_$arch.zip"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("agid-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Force -Path $tmp, $dir | Out-Null
Write-Host "Downloading $url"
Invoke-WebRequest -Uri $url -OutFile "$tmp\agid.zip" -UseBasicParsing
Expand-Archive -Path "$tmp\agid.zip" -DestinationPath $tmp -Force
Copy-Item "$tmp\agid.exe" "$dir\agid.exe" -Force
Remove-Item -Recurse -Force $tmp
$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not ($userPath -split ";" | Where-Object { $_ -eq $dir })) {
  [Environment]::SetEnvironmentVariable("Path", "$userPath;$dir", "User")
  Write-Host "Added $dir to your PATH. Open a new terminal."
}
Write-Host "Installed $dir\agid.exe. Run 'agid' to set up."
