Param(
  [ValidateSet('x64','arm64')]
  [string]$Arch = 'x64',
  [switch]$InstallMissingDeps,
  [string]$OutputDir,
  [string]$Publisher = 'TasteCode',
  [string]$AppName = 'TasteCode TUI',
  [string]$AppExeName = 'tastecode.exe'
)

$ErrorActionPreference = 'Stop'

$Root = Resolve-Path (Join-Path $PSScriptRoot '..')
$GoApp = Join-Path $Root 'go'
if ([string]::IsNullOrWhiteSpace($OutputDir)) {
  $OutputDir = Join-Path $Root 'dist\windows'
}
$OutputDir = [System.IO.Path]::GetFullPath($OutputDir)

$GoArch = switch ($Arch) {
  'x64' { 'amd64' }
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
  .\scripts\build_windows_tui_installer.ps1

Or rerun this script with:
  .\scripts\build_windows_tui_installer.ps1 -InstallMissingDeps
"@
}

function Get-TasteCodeVersion {
  $VersionFile = Join-Path $Root 'VERSION'
  if (Test-Path $VersionFile) {
    $VersionText = (Get-Content -Path $VersionFile -TotalCount 1).Trim()
    if (-not [string]::IsNullOrWhiteSpace($VersionText)) { return $VersionText }
  }

  $GitVersion = git -C $Root describe --tags --always --dirty 2>$null
  if (($LASTEXITCODE -eq 0) -and -not [string]::IsNullOrWhiteSpace($GitVersion)) {
    return ($GitVersion.TrimStart('v'))
  }

  return 'dev'
}

function New-WindowsTuiInstallerPackage([string]$SourceBundleDir, [string]$DestinationRoot, [string]$PackageVersion, [string]$PackageArch, [string]$PackageAppName, [string]$PackagePublisher, [string]$PackageExeName) {
  $TuiRoot = Join-Path $DestinationRoot 'tui-installer'
  $SafePackageAppName = $PackageAppName -replace '[^A-Za-z0-9._-]+', '-'
  $TuiPackageDir = Join-Path $TuiRoot "$SafePackageAppName-$PackageVersion-windows-$PackageArch-installer"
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
  [switch]$AddToUserPath,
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
  Write-Host "  $AppName Windows Terminal Installer" -ForegroundColor Cyan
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

function New-Shortcut([string]$ShortcutPath, [string]$TargetPath, [string]$Arguments, [string]$WorkingDirectory) {
  $Parent = Split-Path -Parent $ShortcutPath
  New-Item -ItemType Directory -Force -Path $Parent | Out-Null
  $Shell = New-Object -ComObject WScript.Shell
  $Shortcut = $Shell.CreateShortcut($ShortcutPath)
  $Shortcut.TargetPath = $TargetPath
  $Shortcut.Arguments = $Arguments
  $Shortcut.WorkingDirectory = $WorkingDirectory
  $Shortcut.Description = $AppName
  $Shortcut.Save()
}

function Add-DirectoryToUserPath([string]$Directory) {
  $CurrentPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  $Entries = @()
  if (-not [string]::IsNullOrWhiteSpace($CurrentPath)) {
    $Entries = @($CurrentPath -split ';' | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
  }

  foreach ($Entry in $Entries) {
    if ([string]::Equals($Entry.TrimEnd('\'), $Directory.TrimEnd('\'), [System.StringComparison]::OrdinalIgnoreCase)) {
      return $false
    }
  }

  $UpdatedPath = if ($Entries.Count -gt 0) { ($Entries + $Directory) -join ';' } else { $Directory }
  [Environment]::SetEnvironmentVariable('Path', $UpdatedPath, 'User')
  return $true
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
$CreateDesktopShortcut = if ($NoDesktopShortcut) { $false } else { Read-YesNo 'Create a Desktop terminal shortcut?' $true }
$CreateStartMenuShortcut = if ($NoStartMenuShortcut) { $false } else { Read-YesNo 'Create a Start Menu terminal shortcut?' $true }
$AddPath = if ($AddToUserPath) { $true } else { Read-YesNo 'Add install directory to your user PATH so you can run tastecode from any terminal?' $true }
$LaunchAfterInstall = if ($Launch) { $true } else { Read-YesNo 'Launch in Windows Terminal after install?' $false }

Write-Host ''
Write-Host 'Ready to install the terminal UI:' -ForegroundColor Cyan
Write-Host "  Publisher:      $Publisher"
Write-Host "  Source:         $SourceDir"
Write-Host "  Destination:    $InstallDir"
Write-Host "  Desktop icon:   $CreateDesktopShortcut"
Write-Host "  Start Menu:     $CreateStartMenuShortcut"
Write-Host "  Add to PATH:    $AddPath"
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
  throw "Installed terminal executable was not found: $AppExe"
}

$DependencyInstaller = Join-Path $InstallDir 'tastecode-runtime\install_runtime_dependencies.ps1'
if (Test-Path $DependencyInstaller) {
  Write-Host ''
  Write-Host 'Installing TasteCode runtime dependencies ...' -ForegroundColor Cyan
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File $DependencyInstaller
}

$TerminalExe = "$env:LocalAppData\Microsoft\WindowsApps\wt.exe"
$ShortcutTarget = if (Test-Path $TerminalExe) { $TerminalExe } else { "$env:SystemRoot\System32\cmd.exe" }
$ShortcutArgs = if (Test-Path $TerminalExe) { "-d `"$InstallDir`" `"$AppExe`"" } else { "/k `"$AppExe`"" }

if ($CreateDesktopShortcut) {
  $Desktop = [Environment]::GetFolderPath('DesktopDirectory')
  New-Shortcut (Join-Path $Desktop "$AppName.lnk") $ShortcutTarget $ShortcutArgs $InstallDir
}

if ($CreateStartMenuShortcut) {
  $Programs = [Environment]::GetFolderPath('Programs')
  $Group = Join-Path $Programs $AppName
  New-Shortcut (Join-Path $Group "$AppName.lnk") $ShortcutTarget $ShortcutArgs $InstallDir
}

if ($AddPath) {
  if (Add-DirectoryToUserPath $InstallDir) {
    Write-Host "Added to user PATH: $InstallDir" -ForegroundColor Green
    Write-Host 'Open a new terminal for PATH changes to take effect.' -ForegroundColor Yellow
  } else {
    Write-Host "Already on user PATH: $InstallDir"
  }
}

Write-Host ''
Write-Host "$AppName installed successfully." -ForegroundColor Green
Write-Host "Installed to: $InstallDir"
Write-Host "Run from a new terminal with: tastecode"
if ($LaunchAfterInstall) {
  Start-Process -FilePath $ShortcutTarget -ArgumentList $ShortcutArgs -WorkingDirectory $InstallDir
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
$PackageAppName Windows Terminal UI Installer

This package installs only the TasteCode terminal UI executable:
  $PackageExeName

It does not build, package, or install the Flutter desktop app.

Run install.cmd, or run this from PowerShell:
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install.ps1

Silent/custom examples:
  .\install.ps1 -InstallDir "`$env:LocalAppData\Programs\$PackageAppName" -NoDesktopShortcut -AddToUserPath -Launch
  .\install.ps1 -InstallDir "D:\Apps\$PackageAppName" -NoStartMenuShortcut

This installer copies the terminal executable to the chosen folder, can add it to your user PATH, and can create terminal shortcuts. It does not require Flutter, Inno Setup, or administrator rights by default.
"@ | Set-Content -Path $ReadmePath -Encoding UTF8

  New-Item -ItemType Directory -Force -Path $TuiRoot | Out-Null
  $TuiZipPath = Join-Path $TuiRoot "$SafePackageAppName-$PackageVersion-windows-$PackageArch-installer.zip"
  Remove-Item -Force $TuiZipPath -ErrorAction SilentlyContinue
  Compress-Archive -Path (Join-Path $TuiPackageDir '*') -DestinationPath $TuiZipPath

  return [PSCustomObject]@{
    Directory = $TuiPackageDir
    Zip = $TuiZipPath
  }
}

$Version = Get-TasteCodeVersion
$GoExe = Require-ResolvedCommand 'Go' ${function:Resolve-GoCommand} 'GoLang.Go' 'Install Go and ensure go.exe is on PATH.'

$BuildRoot = Join-Path $OutputDir 'tui-build'
$BundleDir = Join-Path $OutputDir "TasteCode-TUI-windows-$Arch"
$ExePath = Join-Path $BundleDir $AppExeName
Remove-Item -Recurse -Force $BuildRoot,$BundleDir -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $BuildRoot,$BundleDir | Out-Null

Write-Host '==> Building TasteCode Windows terminal UI installer package'
Write-Host "==> Architecture: $Arch"
Write-Host '==> This builds only the Go terminal UI. Flutter is not required or installed.'
Write-Host ''

Write-Host "==> Building TasteCode terminal UI for windows/$GoArch"
Push-Location $GoApp
try {
  $env:GOOS = 'windows'
  $env:GOARCH = $GoArch
  $env:CGO_ENABLED = '0'
  & $GoExe build -trimpath -ldflags='-s -w' -o $ExePath .\cmd\tastecode
  if ($LASTEXITCODE -ne 0) {
    throw "Go terminal UI build failed with exit code $LASTEXITCODE."
  }
} finally {
  Pop-Location
  Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
  Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
  Remove-Item Env:\CGO_ENABLED -ErrorAction SilentlyContinue
}

$VersionPath = Join-Path $BundleDir 'VERSION.txt'
@"
TasteCode terminal UI
Version: $Version
Architecture: windows/$Arch
Executable: $AppExeName
"@ | Set-Content -Path $VersionPath -Encoding UTF8

$ZipPath = Join-Path $OutputDir "TasteCode-TUI-$Version-windows-$Arch.zip"
Remove-Item -Force $ZipPath -ErrorAction SilentlyContinue
Compress-Archive -Path (Join-Path $BundleDir '*') -DestinationPath $ZipPath

$TuiInstaller = New-WindowsTuiInstallerPackage $BundleDir $OutputDir $Version $Arch $AppName $Publisher $AppExeName

Write-Host ''
Write-Host 'TasteCode Windows terminal UI build finished.' -ForegroundColor Green
Write-Host "Portable terminal bundle: $BundleDir"
Write-Host "Portable terminal zip:    $ZipPath"
Write-Host "Terminal UI installer:    $($TuiInstaller.Zip)"
