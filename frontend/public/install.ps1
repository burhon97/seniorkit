# Installs the seniorkit CLI on Windows from its GitHub release:
#
#   irm https://burhon97.github.io/seniorkit/install.ps1 | iex
#
# It downloads the zip for this computer, checks it against the release's
# checksums.txt (and the release signature when cosign is installed), puts
# seniorkit.exe in %LOCALAPPDATA%\Programs\seniorkit, and adds that folder to
# your user PATH. No administrator rights, nothing else changes.
#
# Settings (environment variables):
#   SENIORKIT_VERSION      a release such as v0.1.0 (default: the latest)
#   SENIORKIT_INSTALL_DIR  where the binary goes (default: %LOCALAPPDATA%\Programs\seniorkit)
#   SENIORKIT_NO_PATH      set to 1 to leave PATH alone
#
# Works in Windows PowerShell 5.1 and PowerShell 7. The whole script is one
# script block, so a download cut off halfway does not parse and runs nothing,
# and its functions do not stay behind in your session.

& {
function Install-SeniorKit {
  $ErrorActionPreference = 'Stop'
  Set-StrictMode -Version Latest
  $ProgressPreference = 'SilentlyContinue' # the progress bar makes downloads in 5.1 very slow
  $repo = 'burhon97/seniorkit'
  $fromSource = 'install from source with Go: go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest'

  function Fail([string]$msg) { throw "seniorkit install: $msg" }

  # Windows PowerShell 5.1 may default to TLS 1.0, which GitHub refuses.
  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

  if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    Fail 'this installer is for Windows: on macOS and Linux run curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh'
  }

  # The machine's processor, also from a 32-bit or emulated x64 PowerShell on ARM64.
  $machine = $env:PROCESSOR_ARCHITEW6432
  if (-not $machine) { $machine = $env:PROCESSOR_ARCHITECTURE }
  try {
    $os = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
    if ($os -eq 'Arm64') { $machine = 'ARM64' }
  } catch { }
  switch ($machine) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { Fail "no seniorkit build for $machine`: $fromSource" }
  }

  $version = $env:SENIORKIT_VERSION
  if (-not $version) {
    # The latest release's page redirects to its tag: no API call, no rate limit.
    try {
      $req = [Net.HttpWebRequest]::Create("https://github.com/$repo/releases/latest")
      $req.Method = 'HEAD'
      $resp = $req.GetResponse()
      $version = $resp.ResponseUri.Segments[-1]
      $resp.Close()
    } catch {
      Fail 'could not reach GitHub to find the latest release'
    }
  }
  if ($version -match '^[0-9]') { $version = "v$version" }
  if ($version -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+[0-9A-Za-z.+-]*$') {
    Fail "no seniorkit release is published yet: see https://github.com/$repo/releases"
  }

  $archive = "seniorkit_$($version.Substring(1))_windows_$arch.zip"
  $base = "https://github.com/$repo/releases/download/$version"
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ("seniorkit-" + [Guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Path $tmp | Out-Null
  try {
    Write-Host "Downloading seniorkit $version for windows/$arch..."
    Get-File "$base/$archive" (Join-Path $tmp $archive)
    Get-File "$base/checksums.txt" (Join-Path $tmp 'checksums.txt')

    Test-Signature $tmp $base $version

    $want = $null
    foreach ($line in Get-Content -LiteralPath (Join-Path $tmp 'checksums.txt')) {
      $fields = $line -split '\s+'
      if ($fields.Count -ge 2 -and $fields[1] -eq $archive) { $want = $fields[0].ToLowerInvariant() }
    }
    if (-not $want) { Fail "$archive is not listed in the release's checksums.txt" }
    $got = (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $tmp $archive)).Hash.ToLowerInvariant()
    if ($got -ne $want) { Fail "checksum mismatch for $archive`: the download is corrupt or was changed (want $want, got $got)" }
    Write-Host 'Checksum OK.'

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::OpenRead((Join-Path $tmp $archive))
    try {
      $entry = $zip.Entries | Where-Object { $_.FullName -eq 'seniorkit.exe' } | Select-Object -First 1
      if (-not $entry) { Fail "$archive has no seniorkit.exe" }
      [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $tmp 'seniorkit.exe'), $true)
    } finally {
      $zip.Dispose()
    }

    $dir = $env:SENIORKIT_INSTALL_DIR
    if (-not $dir) { $dir = Join-Path $env:LOCALAPPDATA 'Programs\seniorkit' }
    $dir = [IO.Path]::GetFullPath($dir)
    $exe = Join-Path $dir 'seniorkit.exe'
    try {
      New-Item -ItemType Directory -Force -Path $dir | Out-Null
      # Copy next to the target first, then swap: a running seniorkit.exe
      # cannot be overwritten but can be renamed, so it is moved aside.
      Copy-Item -LiteralPath (Join-Path $tmp 'seniorkit.exe') -Destination "$exe.new" -Force
      if (Test-Path -LiteralPath $exe) {
        Remove-Item -LiteralPath "$exe.old" -Force -ErrorAction SilentlyContinue
        Move-Item -LiteralPath $exe -Destination "$exe.old" -Force
      }
      Move-Item -LiteralPath "$exe.new" -Destination $exe -Force
      Remove-Item -LiteralPath "$exe.old" -Force -ErrorAction SilentlyContinue
    } catch {
      Fail "could not write $exe (set SENIORKIT_INSTALL_DIR to a folder you can write): $($_.Exception.Message)"
    }
  } finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
  }

  $installed = "seniorkit $version"
  try { $installed = (& $exe version 2>$null | Select-Object -First 1) } catch { }
  Write-Host "Installed $installed to $exe."

  $onPath = @($env:Path -split ';' | Where-Object { $_.TrimEnd('\') -ieq $dir.TrimEnd('\') }).Count -gt 0
  if ($onPath) {
    Write-Host "Next: run 'seniorkit setup' to add SeniorKit to Claude Code and Codex."
  } elseif ($env:SENIORKIT_NO_PATH -eq '1') {
    Write-Host ''
    Write-Host "$dir is not on your PATH. Add it to run seniorkit by name, then run 'seniorkit setup'."
  } else {
    Add-UserPath $dir
    $env:Path = "$env:Path;$dir"
    Write-Host "Added $dir to your user PATH. Other open terminals need a restart to see it."
    Write-Host "Next: run 'seniorkit setup' to add SeniorKit to Claude Code and Codex."
  }
}

function Get-File([string]$url, [string]$out) {
  try {
    Invoke-WebRequest -Uri $url -OutFile $out -UseBasicParsing
  } catch {
    throw "seniorkit install: download failed: $url ($($_.Exception.Message))"
  }
}

# Test-Signature checks checksums.txt against the release workflow's keyless
# cosign signature when cosign is installed; the checksum check runs either way.
function Test-Signature([string]$tmp, [string]$base, [string]$version) {
  if (-not (Get-Command cosign -ErrorAction SilentlyContinue)) {
    Write-Host 'cosign not installed: checking the checksum only (see https://github.com/burhon97/seniorkit/blob/main/docs/releasing.md#verifying-a-release).'
    return
  }
  $bundle = Join-Path $tmp 'checksums.txt.sigstore.json'
  Get-File "$base/checksums.txt.sigstore.json" $bundle
  $identity = '^https://github\.com/burhon97/(seniorkit|senior-kit)/\.github/workflows/release\.yml@refs/tags/' + [Regex]::Escape($version) + '$'
  & cosign verify-blob (Join-Path $tmp 'checksums.txt') --bundle $bundle `
    --certificate-identity-regexp $identity `
    --certificate-oidc-issuer https://token.actions.githubusercontent.com *> $null
  if ($LASTEXITCODE -ne 0) { throw 'seniorkit install: the release signature does not match: not installed' }
  Write-Host 'Signature OK.'
}

# Add-UserPath appends dir to the user PATH in the registry, keeping the
# value's type so entries such as %USERPROFILE%\bin still expand, then tells
# Windows the environment changed so new terminals see it.
function Add-UserPath([string]$dir) {
  $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
  try {
    $kind = [Microsoft.Win32.RegistryValueKind]::ExpandString
    $current = $key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    if ($null -ne $key.GetValue('Path')) { $kind = $key.GetValueKind('Path') }
    $parts = @($current -split ';' | Where-Object { $_ })
    if (@($parts | Where-Object { $_.TrimEnd('\') -ieq $dir.TrimEnd('\') }).Count -gt 0) { return }
    $key.SetValue('Path', (($parts + $dir) -join ';'), $kind)
  } finally {
    $key.Close()
  }
  # Setting a user variable through .NET broadcasts WM_SETTINGCHANGE.
  [Environment]::SetEnvironmentVariable('SENIORKIT_INSTALL_REFRESH', '1', 'User')
  [Environment]::SetEnvironmentVariable('SENIORKIT_INSTALL_REFRESH', $null, 'User')
}

Install-SeniorKit
}
