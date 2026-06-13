Param(
  [ValidateSet('x64','arm64')]
  [string]$Arch = 'x64',
  [switch]$SkipInstaller,
  [switch]$InstallMissingDeps,
  [string]$InnoSetupPath,
  [switch]$SkipTuiInstaller,
  [string]$OutputDir,
  [string]$Version,
  [string]$Publisher = 'TasteCode',
  [string]$AppName = 'TasteCode',
  [string]$AppExeName = 'tastecode_ui.exe'
)

$ErrorActionPreference = 'Stop'

$Root = Resolve-Path (Join-Path $PSScriptRoot '..')
$FlutterApp = Join-Path $Root 'clients\flutter\tastecode_ui'
$GoApp = Join-Path $Root 'go'
if ([string]::IsNullOrWhiteSpace($OutputDir)) {
  $OutputDir = Join-Path $Root 'dist\windows'
}
$OutputDir = [System.IO.Path]::GetFullPath($OutputDir)

$GoArch = switch ($Arch) {
  'x64' { 'amd64' }
  'arm64' { 'arm64' }
}
$InnoPackageId = 'JRSoftware.InnoSetup'

if ([string]::IsNullOrWhiteSpace($Version)) {
  $VersionLine = Select-String -Path (Join-Path $FlutterApp 'pubspec.yaml') -Pattern '^version:\s*(\S+)' | Select-Object -First 1
  $Version = if ($VersionLine) { $VersionLine.Matches[0].Groups[1].Value.Split('+')[0] } else { 'dev' }
}
$InnoArch = switch ($Arch) {
  'x64' { 'x64compatible' }
  'arm64' { 'arm64' }
}

function Get-CommandPath([string]$Name) {
  $Command = Get-Command $Name -ErrorAction SilentlyContinue
  if ($Command) { return $Command.Source }
  return $null
}

function Resolve-GoCommand {
  $Command = Get-CommandPath 'go.exe'
  if ($Command) { return $Command }

  $Candidates = @(
    "$env:ProgramFiles\Go\bin\go.exe",
    "${env:ProgramFiles(x86)}\Go\bin\go.exe",
    "$env:LocalAppData\Programs\Go\bin\go.exe"
  )
  foreach ($Candidate in $Candidates) {
    if (-not [string]::IsNullOrWhiteSpace($Candidate) -and (Test-Path $Candidate)) {
      return $Candidate
    }
  }

  return $null
}

function Resolve-FlutterCommand {
  $Command = Get-CommandPath 'flutter.bat'
  if ($Command) { return $Command }
  $Command = Get-CommandPath 'flutter.exe'
  if ($Command) { return $Command }
  $Command = Get-CommandPath 'flutter'
  if ($Command) { return $Command }
  return $null
}

function Install-WithWinget([string[]]$PackageIds, [string]$Name) {
  if (-not (Get-Command winget.exe -ErrorAction SilentlyContinue)) {
    throw "$Name is required and winget.exe is not available. Install $Name manually, then open a new PowerShell window and rerun this script."
  }

  foreach ($PackageId in $PackageIds) {
    Write-Host "==> Installing $Name with winget ($PackageId)"
    winget install --id $PackageId --exact --source winget --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -eq 0) {
      return
    }
    Write-Warning "winget failed to install $Name with package id '$PackageId' (exit code $LASTEXITCODE)."
  }

  $PackageList = $PackageIds -join ', '
  throw "winget failed to install $Name using package id(s): $PackageList. Install it manually, then open a new PowerShell window and rerun this script."
}

function Require-ResolvedCommand([string]$Name, [scriptblock]$Resolver, [string[]]$WingetPackageIds, [string]$InstallHint) {
  $Resolved = & $Resolver
  if ($Resolved) { return $Resolved }

  if ($InstallMissingDeps) {
    Install-WithWinget $WingetPackageIds $Name
    $Resolved = & $Resolver
    if ($Resolved) { return $Resolved }
    throw "$Name was installed, but this PowerShell session does not see it yet. Open a new PowerShell window and rerun this script."
  }

  $FastInstallPackageId = $WingetPackageIds[0]
  throw @"
$Name is required. $InstallHint

Fast install option:
  winget install --id $FastInstallPackageId --exact --source winget

After installing, close and reopen PowerShell so PATH refreshes, then rerun:
  .\scripts\build_windows_desktop_release.ps1

Or rerun this script with:
  .\scripts\build_windows_desktop_release.ps1 -InstallMissingDeps
"@
}

function Escape-InnoString([string]$Value) {
  return $Value.Replace('\', '\\').Replace('"', '""')
}

function New-WindowsTuiInstallerPackage([string]$SourceBundleDir, [string]$DestinationRoot, [string]$PackageVersion, [string]$PackageArch, [string]$PackageAppName, [string]$PackagePublisher, [string]$PackageExeName) {
  $TuiRoot = Join-Path $DestinationRoot 'tui-installer'
  $TuiPackageDir = Join-Path $TuiRoot "$PackageAppName-$PackageVersion-windows-$PackageArch-tui-installer"
  $PayloadDir = Join-Path $TuiPackageDir 'payload'
  $PayloadAppDir = Join-Path $PayloadDir $PackageAppName
  Remove-Item -Recurse -Force $TuiPackageDir -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path $PayloadDir | Out-Null
  Copy-Item -Recurse -Force $SourceBundleDir $PayloadAppDir

  $InstallPs1 = Join-Path $TuiPackageDir 'install.ps1'
  $InstallTemplate = @'
Param(
  [string]$InstallDir,
  [switch]$NoDesktopShortcut,
  [switch]$NoStartMenuShortcut,
  [switch]$Launch
)

$ErrorActionPreference = 'Stop'
$AppName = '__APP_NAME__'
$Publisher = '__PUBLISHER__'
$AppExeName = '__APP_EXE_NAME__'
$SourceDir = Join-Path $PSScriptRoot "payload\$AppName"

function Write-Title {
  Clear-Host
  Write-Host '========================================' -ForegroundColor Cyan
  Write-Host "  $AppName Windows TUI Installer" -ForegroundColor Cyan
  Write-Host '========================================' -ForegroundColor Cyan
  Write-Host ''
}

function Read-YesNo([string]$Prompt, [bool]$DefaultYes = $true) {
  $Suffix = if ($DefaultYes) { '[Y/n]' } else { '[y/N]' }
  while ($true) {
    $Answer = Read-Host "$Prompt $Suffix"
    if ([string]::IsNullOrWhiteSpace($Answer)) { return $DefaultYes }
    switch ($Answer.Trim().ToLowerInvariant()) {
      'y' { return $true }
      'yes' { return $true }
      'n' { return $false }
      'no' { return $false }
      default { Write-Host 'Please answer y or n.' -ForegroundColor Yellow }
    }
  }
}

function New-Shortcut([string]$ShortcutPath, [string]$TargetPath, [string]$WorkingDirectory) {
  $Parent = Split-Path -Parent $ShortcutPath
  New-Item -ItemType Directory -Force -Path $Parent | Out-Null
  $Shell = New-Object -ComObject WScript.Shell
  $Shortcut = $Shell.CreateShortcut($ShortcutPath)
  $Shortcut.TargetPath = $TargetPath
  $Shortcut.WorkingDirectory = $WorkingDirectory
  $Shortcut.Description = $AppName
  $Shortcut.Save()
}

Write-Title
if (-not (Test-Path $SourceDir)) {
  throw "Installer payload was not found: $SourceDir"
}

if ([string]::IsNullOrWhiteSpace($InstallDir)) {
  $DefaultInstallDir = Join-Path $env:LocalAppData "Programs\$AppName"
  $Answer = Read-Host "Install directory [$DefaultInstallDir]"
  $InstallDir = if ([string]::IsNullOrWhiteSpace($Answer)) { $DefaultInstallDir } else { $Answer }
}

$InstallDir = [System.IO.Path]::GetFullPath([Environment]::ExpandEnvironmentVariables($InstallDir))
$CreateDesktopShortcut = if ($NoDesktopShortcut) { $false } else { Read-YesNo 'Create a Desktop shortcut?' $true }
$CreateStartMenuShortcut = if ($NoStartMenuShortcut) { $false } else { Read-YesNo 'Create a Start Menu shortcut?' $true }
$LaunchAfterInstall = if ($Launch) { $true } else { Read-YesNo 'Launch after install?' $false }

Write-Host ''
Write-Host 'Ready to install:' -ForegroundColor Cyan
Write-Host "  Publisher:      $Publisher"
Write-Host "  Source:         $SourceDir"
Write-Host "  Destination:    $InstallDir"
Write-Host "  Desktop icon:   $CreateDesktopShortcut"
Write-Host "  Start Menu:     $CreateStartMenuShortcut"
Write-Host "  Launch:         $LaunchAfterInstall"
Write-Host ''
if (-not (Read-YesNo 'Continue?' $true)) {
  Write-Host 'Installation cancelled.' -ForegroundColor Yellow
  exit 0
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Write-Host "Copying files to $InstallDir ..."
Copy-Item -Path (Join-Path $SourceDir '*') -Destination $InstallDir -Recurse -Force

$AppExe = Join-Path $InstallDir $AppExeName
if (-not (Test-Path $AppExe)) {
  throw "Installed app executable was not found: $AppExe"
}

$DependencyInstaller = Join-Path $InstallDir 'tastecode-runtime\install_runtime_dependencies.ps1'
if (Test-Path $DependencyInstaller) {
  Write-Host ''
  Write-Host 'Installing TasteCode runtime dependencies ...' -ForegroundColor Cyan
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File $DependencyInstaller
}

if ($CreateDesktopShortcut) {
  $Desktop = [Environment]::GetFolderPath('DesktopDirectory')
  New-Shortcut (Join-Path $Desktop "$AppName.lnk") $AppExe $InstallDir
}

if ($CreateStartMenuShortcut) {
  $Programs = [Environment]::GetFolderPath('Programs')
  $Group = Join-Path $Programs $AppName
  New-Shortcut (Join-Path $Group "$AppName.lnk") $AppExe $InstallDir
}

Write-Host ''
Write-Host "$AppName installed successfully." -ForegroundColor Green
Write-Host "Installed to: $InstallDir"
if ($LaunchAfterInstall) {
  Start-Process -FilePath $AppExe -WorkingDirectory $InstallDir
}
'@
  $InstallTemplate.Replace('__APP_NAME__', $PackageAppName).Replace('__PUBLISHER__', $PackagePublisher).Replace('__APP_EXE_NAME__', $PackageExeName) | Set-Content -Path $InstallPs1 -Encoding UTF8

  $InstallCmd = Join-Path $TuiPackageDir 'install.cmd'
  @'
@echo off
setlocal
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0install.ps1" %*
exit /b %ERRORLEVEL%
'@ | Set-Content -Path $InstallCmd -Encoding ASCII

  $ReadmePath = Join-Path $TuiPackageDir 'README.txt'
  @"
$PackageAppName Windows TUI Installer

Run install.cmd, or run this from PowerShell:
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install.ps1

Silent/custom examples:
  .\install.ps1 -InstallDir "`$env:LocalAppData\Programs\$PackageAppName" -NoDesktopShortcut -Launch
  .\install.ps1 -InstallDir "D:\Apps\$PackageAppName" -NoStartMenuShortcut

This installer copies the bundled app to the chosen folder and can create Desktop and Start Menu shortcuts. It does not require Inno Setup or administrator rights by default.
"@ | Set-Content -Path $ReadmePath -Encoding UTF8

  New-Item -ItemType Directory -Force -Path $TuiRoot | Out-Null
  $TuiZipPath = Join-Path $TuiRoot "$PackageAppName-$PackageVersion-windows-$PackageArch-tui-installer.zip"
  Remove-Item -Force $TuiZipPath -ErrorAction SilentlyContinue
  Compress-Archive -Path (Join-Path $TuiPackageDir '*') -DestinationPath $TuiZipPath

  return [PSCustomObject]@{
    Directory = $TuiPackageDir
    Zip = $TuiZipPath
  }
}

function Resolve-InnoSetupCompiler([string]$ExplicitPath) {
  if (-not [string]::IsNullOrWhiteSpace($ExplicitPath)) {
    if (Test-Path $ExplicitPath) { return (Resolve-Path $ExplicitPath).Path }
    throw "Inno Setup compiler was not found at -InnoSetupPath '$ExplicitPath'."
  }

  $Command = Get-Command iscc.exe -ErrorAction SilentlyContinue
  if ($Command) { return $Command.Source }

  $Candidates = @(
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
  )
  foreach ($Candidate in $Candidates) {
    if (-not [string]::IsNullOrWhiteSpace($Candidate) -and (Test-Path $Candidate)) {
      return $Candidate
    }
  }

  return $null
}

function Require-InnoSetupCompiler([string]$ExplicitPath) {
  $Resolved = Resolve-InnoSetupCompiler $ExplicitPath
  if ($Resolved) { return $Resolved }

  if ($InstallMissingDeps) {
    Install-WithWinget $InnoPackageId 'Inno Setup'
    $Resolved = Resolve-InnoSetupCompiler $ExplicitPath
    if ($Resolved) { return $Resolved }
    throw 'Inno Setup was installed, but this PowerShell session does not see ISCC.exe yet. Open a new PowerShell window and rerun this script.'
  }

  throw @"
Inno Setup 6 is required to build the one-click Windows installer.

Fast install option:
  winget install --id $InnoPackageId --exact --source winget

After installing, close and reopen PowerShell so PATH refreshes, then rerun:
  .\scripts\build_windows_desktop_release.ps1

Or build the portable zip only:
  .\scripts\build_windows_desktop_release.ps1 -SkipInstaller
"@
}

function Test-SymlinkSupport {
  $ProbeRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("tastecode-symlink-probe-{0}" -f ([System.Guid]::NewGuid().ToString('N')))
  try {
    New-Item -ItemType Directory -Force -Path $ProbeRoot | Out-Null
    $Target = Join-Path $ProbeRoot 'target.txt'
    $Link = Join-Path $ProbeRoot 'link.txt'
    'probe' | Set-Content -Path $Target -Encoding ASCII
    New-Item -ItemType SymbolicLink -Path $Link -Target $Target -ErrorAction Stop | Out-Null
    return (Test-Path $Link)
  } catch {
    return $false
  } finally {
    Remove-Item -Recurse -Force $ProbeRoot -ErrorAction SilentlyContinue
  }
}

function Require-WindowsSymlinkSupport {
  if (($env:OS -ne 'Windows_NT') -or (Test-SymlinkSupport)) { return }

  throw @'
Flutter Windows plugin builds require symlink support, but this PowerShell session cannot create symbolic links.

Enable Developer Mode, then open a new PowerShell window and rerun this script:
  start ms-settings:developers

In Settings, turn on:
  System > For developers > Developer Mode

Alternative: run PowerShell as Administrator.
'@
}

function Resolve-VSInstaller {
  $Candidates = @(
    "$env:ProgramFiles(x86)\Microsoft Visual Studio\Installer\vs_installer.exe",
    "$env:ProgramFiles\Microsoft Visual Studio\Installer\vs_installer.exe"
  )
  foreach ($Candidate in $Candidates) {
    if (-not [string]::IsNullOrWhiteSpace($Candidate) -and (Test-Path $Candidate)) {
      return $Candidate
    }
  }
  $Command = Get-Command vs_installer.exe -ErrorAction SilentlyContinue
  if ($Command) { return $Command.Source }
  return $null
}

function Resolve-VSWhere {
  $Candidates = @(
    "$env:ProgramFiles(x86)\Microsoft Visual Studio\Installer\vswhere.exe",
    "$env:ProgramFiles\Microsoft Visual Studio\Installer\vswhere.exe"
  )
  foreach ($Candidate in $Candidates) {
    if (-not [string]::IsNullOrWhiteSpace($Candidate) -and (Test-Path $Candidate)) {
      return $Candidate
    }
  }
  $Command = Get-Command vswhere.exe -ErrorAction SilentlyContinue
  if ($Command) { return $Command.Source }
  return $null
}

function Resolve-VSInstallPath {
  $VSWhere = Resolve-VSWhere
  if ($VSWhere) {
    $Path = (& $VSWhere -latest -products * -property installationPath 2>$null | Select-Object -First 1)
    if (-not [string]::IsNullOrWhiteSpace($Path) -and (Test-Path $Path)) { return $Path }
  }

  $Candidates = @(
    "$env:ProgramFiles(x86)\Microsoft Visual Studio\2022\BuildTools",
    "$env:ProgramFiles\Microsoft Visual Studio\2022\BuildTools",
    "$env:ProgramFiles\Microsoft Visual Studio\2022\Community",
    "$env:ProgramFiles\Microsoft Visual Studio\2022\Professional",
    "$env:ProgramFiles\Microsoft Visual Studio\2022\Enterprise"
  )
  foreach ($Candidate in $Candidates) {
    if (-not [string]::IsNullOrWhiteSpace($Candidate) -and (Test-Path $Candidate)) {
      return $Candidate
    }
  }
  return $null
}

function Get-VSBuildToolsComponentIds {
  $ComponentIds = @(
    'Microsoft.VisualStudio.Workload.VCTools',
    # flutter_secure_storage_windows includes atlstr.h, which is provided by
    # the Visual C++ ATL component and is not always installed by the base C++
    # workload/recommended set.
    'Microsoft.VisualStudio.Component.VC.ATL'
  )

  if ($Arch -eq 'arm64') {
    $ComponentIds += @(
      'Microsoft.VisualStudio.Component.VC.Tools.ARM64',
      'Microsoft.VisualStudio.Component.VC.ATL.ARM64'
    )
  }

  return $ComponentIds
}

function Import-VSDevEnvironment {
  if ($env:OS -ne 'Windows_NT') { return $false }

  $VSInstallPath = Resolve-VSInstallPath
  if ([string]::IsNullOrWhiteSpace($VSInstallPath)) { return $false }

  $VSDevCmd = Join-Path $VSInstallPath 'Common7\Tools\VsDevCmd.bat'
  if (-not (Test-Path $VSDevCmd)) { return $false }

  $VSArch = if ($Arch -eq 'arm64') { 'arm64' } else { 'amd64' }
  Write-Host "==> Loading Visual Studio compiler environment from $VSDevCmd"
  $EnvironmentLines = cmd.exe /s /c "`"$VSDevCmd`" -arch=$VSArch -host_arch=amd64 >nul && set"
  if ($LASTEXITCODE -ne 0) { return $false }

  foreach ($Line in $EnvironmentLines) {
    $Separator = $Line.IndexOf('=')
    if ($Separator -le 0) { continue }
    $Name = $Line.Substring(0, $Separator)
    $Value = $Line.Substring($Separator + 1)
    [Environment]::SetEnvironmentVariable($Name, $Value, 'Process')
  }

  return [bool](Get-Command cl.exe -ErrorAction SilentlyContinue)
}

function Resolve-VSATLIncludePath {
  if ($env:OS -ne 'Windows_NT') { return $null }

  $IncludePath = [Environment]::GetEnvironmentVariable('INCLUDE', 'Process')
  if (-not [string]::IsNullOrWhiteSpace($IncludePath)) {
    foreach ($IncludeDir in ($IncludePath -split ';')) {
      if ([string]::IsNullOrWhiteSpace($IncludeDir)) { continue }
      if (Test-Path (Join-Path $IncludeDir 'atlstr.h')) { return $IncludeDir }
    }
  }

  $VSInstallPath = Resolve-VSInstallPath
  if ([string]::IsNullOrWhiteSpace($VSInstallPath)) { return $null }

  $ATLMFCPath = Join-Path $VSInstallPath 'VC\Tools\MSVC\*\atlmfc\include\atlstr.h'
  $ATLHeader = Get-ChildItem -Path $ATLMFCPath -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
  if ($ATLHeader) { return $ATLHeader.DirectoryName }

  return $null
}


function Test-VSATLLibPathMatchesTargetArch([string]$LibDir) {
  if ([string]::IsNullOrWhiteSpace($LibDir)) { return $false }
  if (-not (Test-Path (Join-Path $LibDir 'atls.lib'))) { return $false }

  $NormalizedLibDir = $LibDir.Replace('/', '\').TrimEnd('\')
  $ATLTargetArch = if ($Arch -eq 'arm64') { 'arm64' } else { 'x64' }
  return ($NormalizedLibDir -match "(?i)\\atlmfc\\lib\\$([regex]::Escape($ATLTargetArch))$")
}

function Remove-ConflictingVSATLLibPathsFromPathVariable([string]$VariableName, [string]$TargetLibDir) {
  $CurrentValue = [Environment]::GetEnvironmentVariable($VariableName, 'Process')
  if ([string]::IsNullOrWhiteSpace($CurrentValue)) { return }

  $UpdatedEntries = @()
  $Changed = $false
  foreach ($Entry in ($CurrentValue -split ';')) {
    if ([string]::IsNullOrWhiteSpace($Entry)) { continue }
    $TrimmedEntry = $Entry.Trim()
    $NormalizedEntry = $TrimmedEntry.Replace('/', '\').TrimEnd('\')
    $IsATLMFCLibDir = ($NormalizedEntry -match '(?i)\\atlmfc\\lib\\(x64|arm64)$')
    $IsTargetDir = [string]::Equals($NormalizedEntry, $TargetLibDir.Replace('/', '\').TrimEnd('\'), [System.StringComparison]::OrdinalIgnoreCase)
    if ($IsATLMFCLibDir -and -not $IsTargetDir) {
      Write-Host "==> Removing conflicting Visual Studio ATL library path from $($VariableName): $TrimmedEntry"
      $Changed = $true
      continue
    }
    $UpdatedEntries += $TrimmedEntry
  }

  if ($Changed) {
    [Environment]::SetEnvironmentVariable($VariableName, ($UpdatedEntries -join ';'), 'Process')
  }
}

function Remove-ConflictingVSATLLibPathsFromLinkFlags([string]$TargetLibDir) {
  $LinkFlags = [Environment]::GetEnvironmentVariable('LINK', 'Process')
  if ([string]::IsNullOrWhiteSpace($LinkFlags)) { return }

  $TargetNormalized = $TargetLibDir.Replace('/', '\').TrimEnd('\')
  $Pattern = '(?i)(?:^|\s)/LIBPATH:(?:"(?<path>[^"]+)"|(?<path>\S+))'
  $script:VSATLLinkFlagsChanged = $false
  $UpdatedLinkFlags = [regex]::Replace($LinkFlags, $Pattern, {
    param($Match)
    $PathValue = $Match.Groups['path'].Value
    $NormalizedPathValue = $PathValue.Replace('/', '\').TrimEnd('\')
    $IsATLMFCLibDir = ($NormalizedPathValue -match '(?i)\\atlmfc\\lib\\(x64|arm64)$')
    $IsTargetDir = [string]::Equals($NormalizedPathValue, $TargetNormalized, [System.StringComparison]::OrdinalIgnoreCase)
    if ($IsATLMFCLibDir -and -not $IsTargetDir) {
      Write-Host "==> Removing conflicting Visual Studio ATL library path from LINK: $PathValue"
      $script:VSATLLinkFlagsChanged = $true
      return ''
    }
    return $Match.Value
  }).Trim()

  if ($script:VSATLLinkFlagsChanged) {
    [Environment]::SetEnvironmentVariable('LINK', $UpdatedLinkFlags, 'Process')
  }
  Remove-Variable -Name VSATLLinkFlagsChanged -Scope Script -ErrorAction SilentlyContinue
}

function Remove-ConflictingVSATLLibPathsFromEnvironment([string]$TargetLibDir) {
  if ([string]::IsNullOrWhiteSpace($TargetLibDir)) { return }
  Remove-ConflictingVSATLLibPathsFromPathVariable 'LIB' $TargetLibDir
  Remove-ConflictingVSATLLibPathsFromPathVariable 'LIBPATH' $TargetLibDir
  Remove-ConflictingVSATLLibPathsFromLinkFlags $TargetLibDir
}

function Add-PathEntryToEnvironment([string]$VariableName, [string]$Directory, [string]$Description) {
  if ([string]::IsNullOrWhiteSpace($Directory)) { return }

  $CurrentValue = [Environment]::GetEnvironmentVariable($VariableName, 'Process')
  $Entries = @()
  if (-not [string]::IsNullOrWhiteSpace($CurrentValue)) {
    $Entries = @($CurrentValue -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
  }

  $AlreadyPresent = $false
  foreach ($Entry in $Entries) {
    if ([string]::Equals($Entry.TrimEnd('\'), $Directory.TrimEnd('\'), [System.StringComparison]::OrdinalIgnoreCase)) {
      $AlreadyPresent = $true
      break
    }
  }

  if (-not $AlreadyPresent) {
    Write-Host "==> Adding $Description to $($VariableName): $Directory"
    $UpdatedValue = if ($Entries.Count -gt 0) { ($Directory + ';' + ($Entries -join ';')) } else { $Directory }
    [Environment]::SetEnvironmentVariable($VariableName, $UpdatedValue, 'Process')
  }
}

function Add-VSATLPathsToEnvironment([string]$ATLIncludeDir, [string]$ATLLibDir) {
  Remove-ConflictingVSATLLibPathsFromEnvironment $ATLLibDir
  Add-PathEntryToEnvironment 'INCLUDE' $ATLIncludeDir 'Visual Studio ATL include path for Flutter plugins'
  Add-PathEntryToEnvironment 'LIB' $ATLLibDir 'Visual Studio ATL library path for Flutter plugins'
  Add-PathEntryToEnvironment 'LIBPATH' $ATLLibDir 'Visual Studio ATL library path for Flutter plugins'

  # Some generated Flutter/MSBuild plugin projects do not enable ATL, so make
  # the header and library paths explicit for cl.exe/link.exe as well as the
  # INCLUDE/LIB/LIBPATH search paths.
  if (-not [string]::IsNullOrWhiteSpace($ATLIncludeDir)) {
    $QuotedATLIncludeDir = '"' + $ATLIncludeDir + '"'
    $CLFlags = [Environment]::GetEnvironmentVariable('CL', 'Process')
    if ([string]::IsNullOrWhiteSpace($CLFlags) -or ($CLFlags -notlike "*/I$QuotedATLIncludeDir*")) {
      $UpdatedCLFlags = if ([string]::IsNullOrWhiteSpace($CLFlags)) { "/I$QuotedATLIncludeDir" } else { "/I$QuotedATLIncludeDir $CLFlags" }
      [Environment]::SetEnvironmentVariable('CL', $UpdatedCLFlags, 'Process')
    }
  }

  if (-not [string]::IsNullOrWhiteSpace($ATLLibDir)) {
    $QuotedATLLibDir = '"' + $ATLLibDir + '"'
    $LinkFlags = [Environment]::GetEnvironmentVariable('LINK', 'Process')
    if ([string]::IsNullOrWhiteSpace($LinkFlags) -or ($LinkFlags -notlike "*/LIBPATH:$QuotedATLLibDir*")) {
      $UpdatedLinkFlags = if ([string]::IsNullOrWhiteSpace($LinkFlags)) { "/LIBPATH:$QuotedATLLibDir" } else { "/LIBPATH:$QuotedATLLibDir $LinkFlags" }
      [Environment]::SetEnvironmentVariable('LINK', $UpdatedLinkFlags, 'Process')
    }
  }
}

function Resolve-VSATLLibPath {
  if ($env:OS -ne 'Windows_NT') { return $null }

  $VSInstallPath = Resolve-VSInstallPath
  $ATLTargetArch = if ($Arch -eq 'arm64') { 'arm64' } else { 'x64' }
  if (-not [string]::IsNullOrWhiteSpace($VSInstallPath)) {
    $ATLLibPath = Join-Path $VSInstallPath "VC\Tools\MSVC\*\atlmfc\lib\$ATLTargetArch\atls.lib"
    $ATLLib = Get-ChildItem -Path $ATLLibPath -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
    if ($ATLLib) { return $ATLLib.DirectoryName }
  }

  $LibPath = [Environment]::GetEnvironmentVariable('LIB', 'Process')
  if (-not [string]::IsNullOrWhiteSpace($LibPath)) {
    foreach ($LibDir in ($LibPath -split ';')) {
      if (Test-VSATLLibPathMatchesTargetArch $LibDir) { return $LibDir }
    }
  }

  return $null
}

function Require-VSATLHeadersAndLibraries {
  if ($env:OS -ne 'Windows_NT') { return }

  $ATLIncludeDir = Resolve-VSATLIncludePath
  $ATLLibDir = Resolve-VSATLLibPath
  if ((-not [string]::IsNullOrWhiteSpace($ATLIncludeDir)) -and (-not [string]::IsNullOrWhiteSpace($ATLLibDir))) {
    Add-VSATLPathsToEnvironment $ATLIncludeDir $ATLLibDir
    return
  }

  if ($InstallMissingDeps) {
    Install-VSBuildToolsCpp
    Import-VSDevEnvironment | Out-Null
    $ATLIncludeDir = Resolve-VSATLIncludePath
    $ATLLibDir = Resolve-VSATLLibPath
    if ((-not [string]::IsNullOrWhiteSpace($ATLIncludeDir)) -and (-not [string]::IsNullOrWhiteSpace($ATLLibDir))) {
      Add-VSATLPathsToEnvironment $ATLIncludeDir $ATLLibDir
      return
    }
    $MissingAfterInstall = @()
    if ([string]::IsNullOrWhiteSpace($ATLIncludeDir)) { $MissingAfterInstall += 'atlstr.h' }
    if ([string]::IsNullOrWhiteSpace($ATLLibDir)) { $MissingAfterInstall += 'atls.lib' }
    $MissingAfterInstallText = $MissingAfterInstall -join ' and '
    throw @"
Visual Studio ATL/MFC components were installed or modified, but $MissingAfterInstallText is still not visible to this PowerShell session for $Arch builds.

Open a new "Developer PowerShell for VS 2022" or "x64 Native Tools Command Prompt for VS 2022", then rerun:
  .\scripts\build_windows_desktop_release.ps1 -Arch $Arch
"@
  }

  $Missing = @()
  if ([string]::IsNullOrWhiteSpace($ATLIncludeDir)) { $Missing += 'atlstr.h' }
  if ([string]::IsNullOrWhiteSpace($ATLLibDir)) { $Missing += 'atls.lib' }
  $MissingText = $Missing -join ' and '
  $ComponentList = ((Get-VSBuildToolsComponentIds) | ForEach-Object { "--add $_" }) -join ' '
  throw @"
Flutter Windows plugin builds require Visual Studio ATL/MFC headers and libraries, but $MissingText was not found for $Arch builds.

Install/modify Visual Studio 2022 Build Tools with Desktop development with C++ and ATL:
  winget install --id Microsoft.VisualStudio.2022.BuildTools --exact --source winget --override "--wait $ComponentList --includeRecommended"

Or open Visual Studio Installer > Build Tools 2022 > Modify and select:
  Desktop development with C++
  C++ ATL for latest v143 build tools
  C++ ATL for latest v143 build tools (ARM64/ARM64EC) if building -Arch arm64

Then open a new Developer PowerShell for VS 2022 and rerun this script.

Or let this script install/modify the Build Tools components:
  .\scripts\build_windows_desktop_release.ps1 -Arch $Arch -InstallMissingDeps
"@
}

function Install-VSBuildToolsCpp {
  $WingetExitCode = 0
  $ComponentIds = Get-VSBuildToolsComponentIds
  $VSAddArgs = @()
  foreach ($ComponentId in $ComponentIds) {
    $VSAddArgs += @('--add', $ComponentId)
  }
  $VSOverride = "--wait --quiet $($VSAddArgs -join ' ') --includeRecommended"

  if (Get-Command winget.exe -ErrorAction SilentlyContinue) {
    Write-Host '==> Installing Visual Studio 2022 Build Tools with Desktop development with C++ workload and ATL headers'
    winget install --id Microsoft.VisualStudio.2022.BuildTools --exact --source winget --accept-package-agreements --accept-source-agreements --override $VSOverride
    $WingetExitCode = $LASTEXITCODE
    if ($WingetExitCode -eq 0) { return }

    # winget returns this when Build Tools is already installed and there is no
    # package upgrade available. That does not mean the C++ workload is present,
    # so continue below and ask the Visual Studio Installer to modify the
    # existing installation.
    Write-Warning "winget did not install/upgrade Visual Studio Build Tools (exit code $WingetExitCode). Trying Visual Studio Installer modify instead."
  } else {
    Write-Warning 'winget.exe is not available. Trying Visual Studio Installer modify instead.'
  }

  $VSInstaller = Resolve-VSInstaller
  $VSInstallPath = Resolve-VSInstallPath
  if ($VSInstaller -and $VSInstallPath) {
    Write-Host "==> Adding Desktop development with C++ workload and ATL headers to existing Visual Studio install: $VSInstallPath"
    & $VSInstaller modify --installPath $VSInstallPath --quiet --wait --norestart @VSAddArgs --includeRecommended
    if ($LASTEXITCODE -eq 0) { return }
    throw "Visual Studio Installer failed to add the C++ workload and ATL headers with exit code $LASTEXITCODE. Open Visual Studio Installer manually, choose Build Tools 2022 > Modify, select 'Desktop development with C++' and 'C++ ATL for latest v143 build tools', then open 'Developer PowerShell for VS 2022' and rerun this script."
  }

  throw "Visual Studio C++ Build Tools with ATL headers are required. winget exit code was $WingetExitCode, vs_installer.exe found: $([bool]$VSInstaller), Visual Studio install path found: $([bool]$VSInstallPath). Open Visual Studio Installer manually, choose Build Tools 2022 > Modify, select 'Desktop development with C++' and 'C++ ATL for latest v143 build tools', then open 'Developer PowerShell for VS 2022' and rerun this script."
}

function Require-MSVCCompiler {
  if ($env:OS -ne 'Windows_NT') { return }
  if (Import-VSDevEnvironment) { return }
  if (Get-Command cl.exe -ErrorAction SilentlyContinue) { return }

  if ($InstallMissingDeps) {
    Install-VSBuildToolsCpp
    if (Import-VSDevEnvironment) { return }
    if (Get-Command cl.exe -ErrorAction SilentlyContinue) { return }
    throw @'
Visual Studio C++ Build Tools were installed or modified, but this PowerShell session still cannot find cl.exe.

Open a new "Developer PowerShell for VS 2022" or "x64 Native Tools Command Prompt for VS 2022", then rerun:
  .\scripts\build_windows_desktop_release.ps1
'@
  }

  throw @'
Flutter Windows release builds require the Microsoft Visual C++ compiler, but cl.exe was not found on PATH.

Install Visual Studio 2022 Build Tools with the "Desktop development with C++" workload:
  winget install --id Microsoft.VisualStudio.2022.BuildTools --exact --source winget --override "--wait --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended"

Then open one of these shells and rerun this script:
  Developer PowerShell for VS 2022
  x64 Native Tools Command Prompt for VS 2022

Or let this script install the Build Tools workload:
  .\scripts\build_windows_desktop_release.ps1 -InstallMissingDeps
'@
}

function Copy-BundleTree([string]$Source, [string]$Destination) {
  if (-not (Test-Path $Source)) { throw "Required bundle source missing: $Source" }
  Remove-Item -Recurse -Force $Destination -ErrorAction SilentlyContinue
  New-Item -ItemType Directory -Force -Path $Destination | Out-Null
  $RoboCopy = Get-Command robocopy.exe -ErrorAction SilentlyContinue
  if ($RoboCopy) {
    & $RoboCopy.Source $Source $Destination /MIR /XD .git .venv venv __pycache__ .pytest_cache .mypy_cache .ruff_cache .cache node_modules models data repositories /XF *.pyc
    if ($LASTEXITCODE -gt 7) { throw "robocopy failed with exit code $LASTEXITCODE while copying $Source" }
    return
  }
  Copy-Item -Path (Join-Path $Source '*') -Destination $Destination -Recurse -Force
}

$GoExe = Require-ResolvedCommand 'Go' ${function:Resolve-GoCommand} 'GoLang.Go' 'Install Go and ensure go.exe is on PATH.'
$FlutterExe = Require-ResolvedCommand 'Flutter' ${function:Resolve-FlutterCommand} @('Google.Flutter', 'Flutter.Flutter') 'Install Flutter with Windows desktop support and ensure flutter.bat is on PATH.'
Require-WindowsSymlinkSupport
Require-MSVCCompiler
Require-VSATLHeadersAndLibraries

$RuntimeDir = Join-Path $FlutterApp 'windows\runner\resources\tastecode-runtime'
New-Item -ItemType Directory -Force -Path $RuntimeDir | Out-Null
$RuntimeExe = Join-Path $RuntimeDir 'tastecode.exe'

Write-Host "==> Staging TasteCode runtime bundle for windows/$GoArch"
Push-Location $GoApp
try {
  $env:GOOS = 'windows'
  $env:GOARCH = $GoArch
  # Keep the runtime build independent from MSVC/cl.exe. The TasteCode Go
  # runtime does not use cgo, so a pure-Go Windows executable is sufficient.
  $env:CGO_ENABLED = '0'
  & $GoExe build -trimpath -ldflags='-s -w' -o $RuntimeExe .\cmd\tastecode
} finally {
  Pop-Location
  Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
  Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
  Remove-Item Env:\CGO_ENABLED -ErrorAction SilentlyContinue
}

Write-Host '==> Staging bundled plugins'
Copy-BundleTree (Join-Path $GoApp 'plugins') (Join-Path $RuntimeDir 'plugins')
Write-Host '==> Staging vendored inference sources'
Copy-BundleTree (Join-Path $GoApp 'internal\inference') (Join-Path $RuntimeDir 'inference')
@'
Param(
  [switch]$SkipPythonDeps
)

$ErrorActionPreference = 'Stop'
$RuntimeDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$InferenceDir = Join-Path $RuntimeDir 'inference'

function Write-Step([string]$Message) {
  Write-Host "==> $Message"
}

function Get-CommandPath([string]$Name) {
  $Command = Get-Command $Name -ErrorAction SilentlyContinue
  if ($Command) { return $Command.Source }
  return $null
}

function Install-WithWinget([string[]]$PackageIds, [string]$Name) {
  $Winget = Get-Command winget.exe -ErrorAction SilentlyContinue
  if (-not $Winget) {
    Write-Warning "winget.exe is not available; cannot automatically install $Name."
    return $false
  }
  foreach ($PackageId in $PackageIds) {
    Write-Step "Installing $Name with winget ($PackageId)"
    & $Winget.Source install --id $PackageId --exact --source winget --accept-package-agreements --accept-source-agreements
    if ($LASTEXITCODE -eq 0) { return $true }
    Write-Warning "winget failed to install $Name with package id '$PackageId' (exit code $LASTEXITCODE)."
  }
  return $false
}

function Ensure-Command([string]$Name, [string[]]$PackageIds) {
  $Resolved = Get-CommandPath $Name
  if ($Resolved) { return $Resolved }
  [void](Install-WithWinget $PackageIds $Name)
  $Resolved = Get-CommandPath $Name
  if ($Resolved) { return $Resolved }
  Write-Warning "$Name was not found after automatic installation. You may need to reopen PowerShell or install it manually."
  return $null
}

if ($env:TASTECODE_SKIP_RUNTIME_DEPS -eq '1') {
  Write-Step 'Skipping TasteCode runtime dependency installation (TASTECODE_SKIP_RUNTIME_DEPS=1)'
  exit 0
}

$Node = Ensure-Command 'node.exe' @('OpenJS.NodeJS.LTS', 'OpenJS.NodeJS')
$Npm = Ensure-Command 'npm.cmd' @('OpenJS.NodeJS.LTS', 'OpenJS.NodeJS')
$Python = Ensure-Command 'python.exe' @('Python.Python.3.12', 'Python.Python.3.11')
$Uv = Ensure-Command 'uv.exe' @('astral-sh.uv')

if ((-not $Uv) -and $Python) {
  Write-Step 'Installing uv with Python pip for the current user'
  & $Python -m pip install --user uv
  $Uv = Get-CommandPath 'uv.exe'
}

if ((-not $SkipPythonDeps) -and $Uv -and (Test-Path (Join-Path $InferenceDir 'pyproject.toml'))) {
  Write-Step 'Installing TasteCode inference Python dependencies'
  Push-Location $InferenceDir
  try {
    & $Uv sync --extra audio
    if ($LASTEXITCODE -ne 0) {
      Write-Warning 'uv sync --extra audio failed; retrying base dependency sync.'
      & $Uv sync
    }
  } finally {
    Pop-Location
  }
}

Write-Step 'TasteCode runtime dependency installation complete'
'@ | Set-Content -Path (Join-Path $RuntimeDir 'install_runtime_dependencies.ps1') -Encoding UTF8
Copy-Item -Force (Join-Path $Root 'scripts\release\install_runtime_dependencies.sh') (Join-Path $RuntimeDir 'install_runtime_dependencies.sh')
@{
  platform = 'windows'
  arch = $Arch
  goos = 'windows'
  goarch = $GoArch
  executable = 'tastecode.exe'
  includes = @('go-runtime', 'tui', 'bundled-plugins', 'inference', 'dependency-installer')
} | ConvertTo-Json -Depth 4 | Set-Content -Path (Join-Path $RuntimeDir 'runtime-bundle.json') -Encoding UTF8

Write-Host '==> Building Flutter Windows release'
Push-Location $FlutterApp
try {
  $FlutterBuildArgs = @(
    'build', 'windows', '--release',
    '--dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765',
    "--dart-define=TASTECODE_APP_VERSION=$Version",
    '--dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1',
    '--dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765'
  )

  # Flutter's Windows desktop builder defaults to x64. Some Flutter versions do
  # not expose --target-platform for `flutter build windows`, so do not pass it
  # for the normal x64 build. Only request arm64 when the installed Flutter SDK
  # explicitly supports that option.
  if ($Arch -eq 'arm64') {
    $FlutterWindowsHelp = (& $FlutterExe build windows -h 2>&1) -join "`n"
    if ($FlutterWindowsHelp -notmatch '--target-platform') {
      throw 'This Flutter SDK does not support arm64 Windows desktop builds via `flutter build windows --target-platform`. Install a newer Flutter SDK or build with -Arch x64.'
    }
    $FlutterBuildArgs += @('--target-platform', 'windows-arm64')
  }

  & $FlutterExe @FlutterBuildArgs
  if ($LASTEXITCODE -ne 0) {
    throw "Flutter Windows release build failed with exit code $LASTEXITCODE."
  }
} finally {
  Pop-Location
}

$BuildRelease = Join-Path $FlutterApp 'build\windows\x64\runner\Release'
if ($Arch -eq 'arm64') {
  $ArmBuildRelease = Join-Path $FlutterApp 'build\windows\arm64\runner\Release'
  if (Test-Path $ArmBuildRelease) { $BuildRelease = $ArmBuildRelease }
}
if (-not (Test-Path $BuildRelease)) {
  throw "Expected Flutter Windows release folder was not found: $BuildRelease"
}

$BundleDir = Join-Path $OutputDir "TasteCode-windows-$Arch"
Remove-Item -Recurse -Force $BundleDir -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
Copy-Item -Recurse -Force $BuildRelease $BundleDir

$BundledRuntimeDir = Join-Path $BundleDir 'tastecode-runtime'
Remove-Item -Recurse -Force $BundledRuntimeDir -ErrorAction SilentlyContinue
Copy-Item -Recurse -Force $RuntimeDir $BundledRuntimeDir

$AppExe = Join-Path $BundleDir $AppExeName
$RuntimeInBundle = Join-Path $BundledRuntimeDir 'tastecode.exe'
if (-not (Test-Path $AppExe)) {
  throw "Product bundle is missing the app executable: $AppExe"
}
if (-not (Test-Path $RuntimeInBundle)) {
  throw "Product bundle is missing the bundled TasteCode runtime: $RuntimeInBundle"
}

$ZipPath = Join-Path $OutputDir "TasteCode-$Version-windows-$Arch.zip"
Remove-Item -Force $ZipPath -ErrorAction SilentlyContinue
Compress-Archive -Path (Join-Path $BundleDir '*') -DestinationPath $ZipPath

Write-Host "Portable bundle: $BundleDir"
Write-Host "Portable zip:    $ZipPath"

if (-not $SkipTuiInstaller) {
  $TuiInstaller = New-WindowsTuiInstallerPackage $BundleDir $OutputDir $Version $Arch $AppName $Publisher $AppExeName
  Write-Host "TUI installer:   $($TuiInstaller.Zip)"
}

if ($SkipInstaller) {
  exit 0
}

$ISCC = Require-InnoSetupCompiler $InnoSetupPath

$AppNameEsc = Escape-InnoString $AppName
$PublisherEsc = Escape-InnoString $Publisher
$AppExeNameEsc = Escape-InnoString $AppExeName
$IssPath = Join-Path $OutputDir 'TasteCodeInstaller.iss'
$InstallerOutDir = Join-Path $OutputDir 'installer'
New-Item -ItemType Directory -Force -Path $InstallerOutDir | Out-Null
$SourceDirEsc = Escape-InnoString $BundleDir
$OutDirEsc = Escape-InnoString $InstallerOutDir
$AppIconPath = Join-Path $FlutterApp 'windows\runner\resources\app_icon.ico'
$AppIconLine = if (Test-Path $AppIconPath) { 'SetupIconFile=' + (Escape-InnoString $AppIconPath) } else { '' }
@"
#define MyAppName "$AppNameEsc"
#define MyAppVersion "$Version"
#define MyAppPublisher "$PublisherEsc"
#define MyAppExeName "$AppExeNameEsc"

[Setup]
AppId={{6A21AE89-0C9B-4F3F-92E3-037C84BFE755}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL=https://tastecode.ai
AppSupportURL=https://tastecode.ai
AppUpdatesURL=https://tastecode.ai
DefaultDirName={autopf}\{#MyAppName}
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
OutputDir=$OutDirEsc
OutputBaseFilename=TasteCode-$Version-windows-$Arch-setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=$InnoArch
ArchitecturesInstallIn64BitMode=$InnoArch
UninstallDisplayIcon={app}\{#MyAppExeName}
$AppIconLine

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional icons:"; Flags: unchecked

[Files]
Source: "$SourceDirEsc\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{group}\Uninstall {#MyAppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\tastecode-runtime\install_runtime_dependencies.ps1"""; StatusMsg: "Installing TasteCode runtime dependencies..."; Flags: runhidden waituntilterminated skipifdoesntexist
Filename: "{app}\{#MyAppExeName}"; Description: "Launch {#MyAppName} now"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{app}\tastecode-runtime"
"@ | Set-Content -Path $IssPath -Encoding UTF8

Write-Host '==> Building one-click Inno Setup installer'
& $ISCC $IssPath
if ($LASTEXITCODE -ne 0) {
  throw "Inno Setup failed with exit code $LASTEXITCODE."
}

$InstallerExe = Join-Path $InstallerOutDir "TasteCode-$Version-windows-$Arch-setup.exe"
Write-Host "Installer output: $InstallerExe"
