Param(
  [string]$InstallDir,
  [switch]$NoDesktopShortcut,
  [switch]$NoStartMenuShortcut,
  [switch]$AddToUserPath,
  [switch]$Launch
)

$ErrorActionPreference = 'Stop'
$AppName = 'TasteCode TUI'
$Publisher = 'TasteCode'
$AppExeName = 'tastecode.exe'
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
