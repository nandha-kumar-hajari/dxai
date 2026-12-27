# Installs dxai into %LOCALAPPDATA%\Programs\dxai, or into $env:DXAI_INSTALL_DIR.
#   irm https://github.com/nandha-kumar-hajari/dxai/releases/latest/download/install.ps1 | iex
# The download is compared with the release's list of checksums. Later updates
# through "dxai update" also check the release's signature.
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'
  $base = if ($env:DXAI_RELEASE_URL) { $env:DXAI_RELEASE_URL } else { 'https://github.com/nandha-kumar-hajari/dxai/releases/latest/download' }
  $dir = if ($env:DXAI_INSTALL_DIR) { $env:DXAI_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\dxai' }
  $arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
  $arch = switch ($arch) { 'ARM64' { 'arm64' } 'AMD64' { 'amd64' } default { throw "dxai: there is no dxai for $arch" } }

  $tmp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid())
  New-Item -ItemType Directory $tmp | Out-Null
  try {
    Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS" -OutFile "$tmp\SHA256SUMS"
    $line = Get-Content "$tmp\SHA256SUMS" | Where-Object { $_ -match "^[0-9a-f]{64}  dxai_[0-9a-z.-]+_windows_$arch\.zip$" }
    if (-not $line) { throw "dxai: the release has no program for Windows $arch" }
    $want, $name = $line -split '  '
    Invoke-WebRequest -UseBasicParsing "$base/$name" -OutFile "$tmp\$name"
    if ((Get-FileHash -Algorithm SHA256 "$tmp\$name").Hash -ne $want) { throw 'dxai: the download does not match its checksum' }
    Expand-Archive "$tmp\$name" "$tmp\out"
    New-Item -ItemType Directory -Force $dir | Out-Null
    # A running program can be renamed but not overwritten.
    if (Test-Path "$dir\dxai.exe") {
      Remove-Item -Force "$dir\dxai.exe.old" -ErrorAction SilentlyContinue
      Rename-Item "$dir\dxai.exe" 'dxai.exe.old'
    }
    Move-Item "$tmp\out\dxai.exe" "$dir\dxai.exe"
    Write-Host "Installed $(& "$dir\dxai.exe" version) in $dir"
    # Read and write PATH as it is stored: entries such as %USERPROFILE%\bin
    # must stay that way.
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
    $path = $key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    if (($path -split ';') -notcontains $dir) {
      $key.SetValue('Path', ((@($path, $dir) | Where-Object { $_ }) -join ';'), 'ExpandString')
      # Setting any variable this way tells Windows that they changed.
      [Environment]::SetEnvironmentVariable('DXAI_INSTALLING', $null, 'User')
      Write-Host 'Added it to your PATH. Open a new terminal, then start with: dxai'
    }
  } finally {
    Remove-Item -Recurse -Force $tmp
  }
}
