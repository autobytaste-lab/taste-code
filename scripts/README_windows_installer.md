# Windows desktop installer

This project can produce a one-click Windows installer for TasteCode Desktop. The installer bundles:

- The Flutter Windows desktop app.
- The TasteCode Go runtime as `tastecode-runtime\tastecode.exe`.
- Start Menu shortcuts, optional desktop shortcut, uninstall entry, and optional launch after setup.

## Build prerequisites

Run from Windows PowerShell on a Windows machine with:

- Flutter with Windows desktop support.
- Visual Studio 2022 Build Tools with **Desktop development with C++** for the Flutter Windows build, including **C++ ATL for latest v143 build tools**. ARM64 builds also require **C++ ATL for latest v143 build tools (ARM64/ARM64EC)** so `atls.lib` is available for ARM64 plugin linking.
- Go.
- Inno Setup 6 for the `.exe` installer.

You can ask the build script to install Go, Flutter, and Inno Setup through `winget` when possible:

```powershell
.\scripts\build_windows_desktop_release.ps1 -InstallMissingDeps
```

If Visual Studio C++ Build Tools or ATL/MFC components are missing, install/modify them from Visual Studio Installer, then rerun the script from a fresh PowerShell window. The script can also install/modify the required Visual Studio components when run with `-InstallMissingDeps`.

## Build the installer

```powershell
.\scripts\build_windows_desktop_release.ps1
```

Outputs:

- Portable app folder: `dist\windows\TasteCode-windows-x64\`
- Portable zip: `dist\windows\TasteCode-<version>-windows-x64.zip`
- TUI installer zip: `dist\windows\tui-installer\TasteCode-<version>-windows-x64-tui-installer.zip`
- One-click installer: `dist\windows\installer\TasteCode-<version>-windows-x64-setup.exe`

The generated setup executable is what most end users download and double-click to install TasteCode Desktop. The TUI installer zip is useful for terminals, locked-down systems, or environments where you do not want to install Inno Setup; unzip it and run `install.cmd`.

## Build only the TUI installer package

Use the dedicated wrapper when you only want the terminal-style Windows installer zip and do not want to build the Inno Setup `.exe`:

```powershell
.\scripts\build_windows_tui_installer.ps1
```

From Command Prompt, you can run:

```cmd
scripts\build_windows_tui_installer.cmd
```

Output:

- TUI installer zip: `dist\windows\tui-installer\TasteCode-<version>-windows-x64-tui-installer.zip`

## Use the TUI installer

After building, copy the TUI installer zip to the Windows machine, unzip it, then run:

```cmd
install.cmd
```

The terminal UI prompts for the install directory and whether to create Desktop and Start Menu shortcuts. It defaults to a per-user install under `%LOCALAPPDATA%\Programs\TasteCode`, so administrator rights are not required.

For scripted installs, call `install.ps1` directly:

```powershell
.\install.ps1 -InstallDir "$env:LocalAppData\Programs\TasteCode" -NoDesktopShortcut -Launch
```

## Common options

```powershell
# Skip the Inno Setup one-click installer; portable artifacts and the TUI installer are still built.
.\scripts\build_windows_desktop_release.ps1 -SkipInstaller

# Build only the portable folder/zip.
.\scripts\build_windows_desktop_release.ps1 -SkipInstaller -SkipTuiInstaller

# Skip the terminal/TUI installer zip.
.\scripts\build_windows_desktop_release.ps1 -SkipTuiInstaller

# Build an ARM64 installer.
.\scripts\build_windows_desktop_release.ps1 -Arch arm64

# Use a custom Inno Setup compiler path.
.\scripts\build_windows_desktop_release.ps1 -InnoSetupPath "C:\Program Files (x86)\Inno Setup 6\ISCC.exe"

# Write artifacts outside dist\windows.
.\scripts\build_windows_desktop_release.ps1 -OutputDir C:\tmp\tastecode-windows

# Override branding for a white-label build.
.\scripts\build_windows_desktop_release.ps1 -Publisher "Your Company" -AppName "TasteCode"
```
