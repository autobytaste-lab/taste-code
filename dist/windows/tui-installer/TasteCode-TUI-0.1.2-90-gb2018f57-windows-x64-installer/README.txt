TasteCode TUI Windows Terminal UI Installer

This package installs only the TasteCode terminal UI executable:
  tastecode.exe

It does not build, package, or install the Flutter desktop app.

Run install.cmd, or run this from PowerShell:
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\install.ps1

Silent/custom examples:
  .\install.ps1 -InstallDir "$env:LocalAppData\Programs\TasteCode TUI" -NoDesktopShortcut -AddToUserPath -Launch
  .\install.ps1 -InstallDir "D:\Apps\TasteCode TUI" -NoStartMenuShortcut

This installer copies the terminal executable to the chosen folder, can add it to your user PATH, and can create terminal shortcuts. It does not require Flutter, Inno Setup, or administrator rights by default.
