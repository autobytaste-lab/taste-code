Param(
  [ValidateSet('x64','arm64')]
  [string]$Arch = 'x64',
  [switch]$SkipInstaller,
  [string]$OutputDir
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

$VersionLine = Select-String -Path (Join-Path $FlutterApp 'pubspec.yaml') -Pattern '^version:\s*(\S+)' | Select-Object -First 1
$Version = if ($VersionLine) { $VersionLine.Matches[0].Groups[1].Value.Split('+')[0] } else { 'dev' }
$InnoArch = switch ($Arch) {
  'x64' { 'x64compatible' }
  'arm64' { 'arm64' }
}

function Require-Command([string]$Name, [string]$InstallHint) {
  if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
    throw "$Name is required. $InstallHint"
  }
}

Require-Command go 'Install Go and ensure go.exe is on PATH.'
Require-Command flutter 'Install Flutter with Windows desktop support and ensure flutter.bat is on PATH.'

$RuntimeDir = Join-Path $FlutterApp 'windows\runner\resources\tastecode-runtime'
New-Item -ItemType Directory -Force -Path $RuntimeDir | Out-Null
$RuntimeExe = Join-Path $RuntimeDir 'tastecode.exe'

Write-Host "==> Building TasteCode runtime for windows/$GoArch"
Push-Location $GoApp
try {
  $env:GOOS = 'windows'
  $env:GOARCH = $GoArch
  $env:CGO_ENABLED = '1'
  go build -trimpath -ldflags='-s -w' -o $RuntimeExe .\cmd\tastecode
} finally {
  Pop-Location
  Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
  Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
  Remove-Item Env:\CGO_ENABLED -ErrorAction SilentlyContinue
}

Write-Host '==> Building Flutter Windows release'
Push-Location $FlutterApp
try {
  flutter build windows --release --target-platform "windows-$Arch" `
    --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765 `
    --dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1 `
    --dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765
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
New-Item -ItemType Directory -Force -Path $BundledRuntimeDir | Out-Null
Copy-Item -Force $RuntimeExe (Join-Path $BundledRuntimeDir 'tastecode.exe')

$ZipPath = Join-Path $OutputDir "TasteCode-$Version-windows-$Arch.zip"
Remove-Item -Force $ZipPath -ErrorAction SilentlyContinue
Compress-Archive -Path (Join-Path $BundleDir '*') -DestinationPath $ZipPath

Write-Host "Portable bundle: $BundleDir"
Write-Host "Portable zip:    $ZipPath"

if ($SkipInstaller) {
  exit 0
}

$ISCC = Get-Command iscc.exe -ErrorAction SilentlyContinue
if (-not $ISCC) {
  Write-Warning 'Inno Setup iscc.exe was not found on PATH; skipped .exe installer. Install Inno Setup 6 or rerun with -SkipInstaller for zip-only builds.'
  exit 0
}

$IssPath = Join-Path $OutputDir 'TasteCodeInstaller.iss'
$InstallerOutDir = Join-Path $OutputDir 'installer'
New-Item -ItemType Directory -Force -Path $InstallerOutDir | Out-Null
$SourceDirEsc = $BundleDir.Replace('\', '\\')
$OutDirEsc = $InstallerOutDir.Replace('\', '\\')
@"
#define MyAppName "TasteCode"
#define MyAppVersion "$Version"
#define MyAppPublisher "TasteCode"
#define MyAppExeName "tastecode_ui.exe"

[Setup]
AppId={{6A21AE89-0C9B-4F3F-92E3-037C84BFE755}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\TasteCode
DefaultGroupName=TasteCode
DisableProgramGroupPage=yes
OutputDir=$OutDirEsc
OutputBaseFilename=TasteCode-$Version-windows-$Arch-setup
Compression=lzma
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=$InnoArch
ArchitecturesInstallIn64BitMode=$InnoArch

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Create a desktop shortcut"; GroupDescription: "Additional icons:"; Flags: unchecked

[Files]
Source: "$SourceDirEsc\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Icons]
Name: "{group}\TasteCode"; Filename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\TasteCode"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "Launch TasteCode"; Flags: nowait postinstall skipifsilent
"@ | Set-Content -Path $IssPath -Encoding UTF8

Write-Host '==> Building Inno Setup installer'
& $ISCC.Source $IssPath
Write-Host "Installer output: $InstallerOutDir"
