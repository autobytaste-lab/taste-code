---
name: ssh-openssh
description: "Use TasteCode's bundled ssh_openssh plugin for key-based OpenSSH status checks, host/config management, remote command execution, cluster operations, file transfers, managed tunnels, key deployment, health checks, and remote Windows build verification."
---

# SSH OpenSSH

Use this skill for SSH/OpenSSH tasks in TasteCode, especially when a macOS/Linux coding agent must operate a remote Windows Server/PC.

## Rules

- Prefer the `ssh_openssh` plugin tool over raw `ssh`/`scp`/`sftp` shell commands.
- Use SSH keys, ssh-agent, or existing OpenSSH config by default. If the user explicitly asks for password login, set `batch_mode:false` for `execute` so OpenSSH can prompt through the runtime stdin/stderr.
- Keep `batch_mode` true unless the user explicitly wants an interactive SSH prompt and the runtime has stdin/stderr attached.
- Use `config_path` for tests or generated host entries when you must not edit the user's real `~/.ssh/config`.
- Do not claim a Windows `.exe` is runtime verified unless it was executed on the Windows host.

## Common Calls

Check readiness:

```json
{"action":"status"}
```

List configured OpenSSH hosts:

```json
{"action":"list_hosts"}
```

Create or update a managed host alias with metadata:

```json
{"action":"config_create","alias":"windows-builder","host_name":"192.0.2.10","user":"builder","port":22,"identity_file":"~/.ssh/windows-builder","description":"Windows CI build host","environment":"ci","tags":["windows","build"],"location":"lab","control_master":"auto","control_path":"~/.ssh/cm-%r@%h:%p","control_persist":"10m"}
```

Run a remote command:

```json
{"action":"execute","host":"windows-builder","command":"powershell -NoProfile -Command \"go version\"","timeout_seconds":120}
```

Run the same command across multiple hosts:

```json
{"action":"cluster_execute","hosts":["windows-builder","linux-builder"],"command":"hostname && whoami","max_workers":4,"timeout_seconds":120}
```

Upload or download artifacts:

```json
{"action":"upload","host":"windows-builder","local_path":"./dist/tastecode.exe","remote_path":"C:/build/taste-code/dist/tastecode.exe"}
{"action":"download","host":"windows-builder","remote_path":"C:/build/taste-code/dist/tastecode.exe","local_path":"./dist/tastecode.exe"}
{"action":"sftp_upload","host":"windows-builder","local_path":"./dist","remote_path":"C:/build/taste-code/dist","recursive":true}
```

Transfer between two servers from the source host:

```json
{"action":"server_transfer","source_host":"builder-a","source_path":"/tmp/artifact.zip","dest_host":"builder-b","dest_path":"/tmp/artifact.zip","use_rsync":true}
```

Generate or manage a local tunnel:

```json
{"action":"tunnel_command","host":"bastion","local_port":15432,"remote_host":"127.0.0.1","remote_port":5432}
{"action":"tunnel_start","host":"bastion","local_port":15432,"remote_host":"127.0.0.1","remote_port":5432,"tunnel_id":"pg-bastion"}
{"action":"tunnel_status","tunnel_id":"pg-bastion"}
{"action":"tunnel_stop","tunnel_id":"pg-bastion"}
```

Deploy a public key or run diagnostics:

```json
{"action":"deploy_public_key","host":"windows-builder","public_key_file":"~/.ssh/id_ed25519.pub"}
{"action":"health_check","host":"windows-builder","timeout_seconds":60}
```

## Windows Build Pattern

For TasteCode Go runtime on a remote Windows host:

```json
{
  "action": "execute",
  "host": "windows-builder",
  "timeout_seconds": 1800,
  "command": "powershell -NoProfile -ExecutionPolicy Bypass -Command \"cd C:\\build\\taste-code; git pull --ff-only; go version; go test ./...; New-Item -ItemType Directory -Force dist | Out-Null; go build -o dist\\tastecode.exe ./cmd/tastecode; .\\dist\\tastecode.exe --version\""
}
```

After success, download the artifact:

```json
{"action":"download","host":"windows-builder","remote_path":"C:/build/taste-code/dist/tastecode.exe","local_path":"./dist/tastecode.exe","timeout_seconds":600}
```

If SSH is not configured or the host is unreachable, report that Windows runtime verification is blocked and fall back to local cross-compilation only.
