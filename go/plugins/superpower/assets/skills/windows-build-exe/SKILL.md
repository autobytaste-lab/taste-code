---
name: windows-build-exe
description: "Build and verify Windows .exe artifacts from TasteCode or other Go projects, especially when the coding agent is running on macOS/Linux and must use a Windows runner, VM, or remote Docker Windows host."
---

# Windows Build Exe

Use when the task asks to produce or verify a Windows `.exe`, or to confirm that code generated on macOS/Linux builds and runs on Windows.

## Rule

Do not claim Windows runtime verification from macOS/Linux cross-compilation alone. Cross-compilation proves the `.exe` can be produced; runtime verification requires Windows, a Windows CI runner, a Windows VM, a trusted remote Windows host, or an explicitly accepted Wine smoke test.

## Workflow

1. Identify the real entrypoint and artifact name. For TasteCode Go runtime this is usually `./cmd/tastecode` and `dist\tastecode.exe`.
2. Run local non-Windows checks when available:
   - `go test ./...`
   - `GOOS=windows GOARCH=amd64 go build -o dist/tastecode.exe ./cmd/tastecode`
3. If a Windows environment is available, run the Windows verification there:
   - `go version`
   - `go test ./...`
   - `go build -o dist\tastecode.exe ./cmd/tastecode`
   - `.\dist\tastecode.exe --version`
4. If no Windows environment is configured, propose one of the remote patterns below and stop at cross-compile verification.
5. Report exactly what was verified:
   - `cross-compiled on macOS/Linux`
   - `smoke-tested under Wine`
   - `executed on Windows runner/VM/host`
   - artifact path and relevant failure logs

## Remote Windows Access

Prefer SSH into a trusted Windows Server/PC because it works well from macOS/Linux agents and keeps the build commands plain text.

Required Windows host setup:

- Windows Server, Windows VM, or Windows PC reachable from the agent.
- OpenSSH Server enabled, or PowerShell Remoting/WinRM enabled.
- Git and Go installed, or Docker Engine using Windows containers.
- A stable repo path such as `C:\build\taste-code`.
- A non-admin build user when possible.
- Firewall allows only trusted source IPs/VPN/Tailscale.

Security rules:

- Do not store passwords in repo files.
- Prefer SSH keys, agent forwarding, or CI secrets.
- Do not run destructive cleanup outside the configured build directory.
- Never claim runtime verification unless the `.exe` was executed on the Windows host.

## SSH Pattern

From macOS/Linux, run Windows PowerShell commands through SSH:

```bash
ssh windows-builder 'powershell -NoProfile -ExecutionPolicy Bypass -Command "cd C:\build\taste-code; git fetch --all; git checkout <branch>; git pull --ff-only; go version; go test ./...; New-Item -ItemType Directory -Force dist | Out-Null; go build -o dist\tastecode.exe ./cmd/tastecode; .\dist\tastecode.exe --version"'
```

Fetch the artifact when the smoke test passes:

```bash
scp windows-builder:'C:\build\taste-code\dist\tastecode.exe' ./dist/tastecode.exe
```

If the Windows host uses Git Bash path translation poorly, wrap commands in a checked-in `.ps1` script and execute only:

```bash
ssh windows-builder 'powershell -NoProfile -ExecutionPolicy Bypass -File C:\build\taste-code\scripts\windows-build.ps1'
```

## PowerShell Remoting Pattern

Use only when SSH is not available and the host has WinRM configured:

```powershell
Invoke-Command -ComputerName WINDOWS-BUILDER -ScriptBlock {
  Set-Location C:\build\taste-code
  git pull --ff-only
  go version
  go test ./...
  New-Item -ItemType Directory -Force dist | Out-Null
  go build -o dist\tastecode.exe ./cmd/tastecode
  .\dist\tastecode.exe --version
}
```

The macOS/Linux agent usually needs a wrapper such as `pwsh` plus configured credentials. If credentials or WinRM trust are not already configured, ask for setup instead of guessing.

## Remote Windows Docker Host Pattern

Use this when Windows containers are required. The Docker daemon must run on Windows; Docker Desktop on macOS cannot run Windows containers.

```bash
ssh windows-builder 'powershell -NoProfile -Command "cd C:\build\taste-code; git pull; docker build -f docker\windows\Dockerfile -t tastecode-win-builder .; docker run --rm -v C:\build\taste-code:C:\src tastecode-win-builder powershell -File scripts\windows-build.ps1"'
```

The container verification script should still run `go test`, `go build`, and the `.exe` smoke test inside the Windows container. Copy artifacts from the mounted `dist\` directory after success.

## CI Runner Pattern

Use GitHub Actions `windows-latest` or a self-hosted Windows runner when reproducibility matters:

- Push branch or trigger workflow.
- Watch checks/logs.
- Upload `dist\tastecode.exe` as an artifact.
- Treat passing `.\dist\tastecode.exe --version` in the workflow as Windows runtime verification.

If the repo path or entrypoint differs, adjust the command before running it. If no Windows host is available, say that runtime verification is blocked and provide the cross-compile result only.
