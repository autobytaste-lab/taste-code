# Windows desktop installer

This project can produce a one-click Windows installer for TasteCode Desktop. The installer bundles:

- The Flutter Windows desktop app.
- The TasteCode Go runtime as `tastecode-runtime\tastecode.exe`.
- Start Menu shortcuts, optional desktop shortcut, uninstall entry, and optional launch after setup.

## Build prerequisites

Run from Windows PowerShell on a Windows machine with:

- Flutter with Windows desktop support.
- Visual Studio 2022 Build Tools with **Desktop development with C++** for the Flutter Windows build.
- Go.
- Inno Setup 6 for the `.exe` installer.

You can ask the build script to install Go, Flutter, and Inno Setup through `winget` when possible:

```powershell
.\scripts\build_windows_desktop_release.ps1 -InstallMissingDeps
```

If Visual Studio C++ Build Tools are missing, install them from Visual Studio Installer, then rerun the script from a fresh PowerShell window.

## Build the installer

```powershell
.\scripts\build_windows_desktop_release.ps1
```

Outputs:

- Portable app folder: `dist\windows\TasteCode-windows-x64\`
- Portable zip: `dist\windows\TasteCode-<version>-windows-x64.zip`
- One-click installer: `dist\windows\installer\TasteCode-<version>-windows-x64-setup.exe`

The generated setup executable is what end users download and double-click to install TasteCode Desktop.

## Common options

```powershell
# Build only the portable folder/zip.
.\scripts\build_windows_desktop_release.ps1 -SkipInstaller

# Build an ARM64 installer.
.\scripts\build_windows_desktop_release.ps1 -Arch arm64

# Use a custom Inno Setup compiler path.
.\scripts\build_windows_desktop_release.ps1 -InnoSetupPath "C:\Program Files (x86)\Inno Setup 6\ISCC.exe"

# Write artifacts outside dist\windows.
.\scripts\build_windows_desktop_release.ps1 -OutputDir C:\tmp\tastecode-windows

# Override branding for a white-label build.
.\scripts\build_windows_desktop_release.ps1 -Publisher "Your Company" -AppName "TasteCode"
```
