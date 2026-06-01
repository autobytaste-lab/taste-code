Param(
  [ValidateSet('x64','arm64')]
  [string]$Arch = 'x64',
  [switch]$InstallMissingDeps,
  [string]$OutputDir,
  [string]$Publisher = 'TasteCode',
  [string]$AppName = 'TasteCode',
  [string]$AppExeName = 'tastecode_ui.exe'
)

$ErrorActionPreference = 'Stop'

$ReleaseScript = Join-Path $PSScriptRoot 'build_windows_desktop_release.ps1'
if (-not (Test-Path $ReleaseScript)) {
  throw "Expected release build script was not found: $ReleaseScript"
}

$ArgsForRelease = @(
  '-Arch', $Arch,
  '-SkipInstaller',
  '-Publisher', $Publisher,
  '-AppName', $AppName,
  '-AppExeName', $AppExeName
)

if ($InstallMissingDeps) {
  $ArgsForRelease += '-InstallMissingDeps'
}

if (-not [string]::IsNullOrWhiteSpace($OutputDir)) {
  $ArgsForRelease += @('-OutputDir', $OutputDir)
}

Write-Host '==> Building TasteCode Windows TUI installer package'
Write-Host "==> Architecture: $Arch"
Write-Host ''

& $ReleaseScript @ArgsForRelease

if ($LASTEXITCODE -ne 0) {
  exit $LASTEXITCODE
}

Write-Host ''
Write-Host 'TasteCode Windows TUI installer build finished.' -ForegroundColor Green
Write-Host 'Look under:'
if ([string]::IsNullOrWhiteSpace($OutputDir)) {
  $Root = Resolve-Path (Join-Path $PSScriptRoot '..')
  Write-Host "  $(Join-Path $Root 'dist\windows\tui-installer')"
} else {
  Write-Host "  $([System.IO.Path]::GetFullPath((Join-Path $OutputDir 'tui-installer')))"
}
