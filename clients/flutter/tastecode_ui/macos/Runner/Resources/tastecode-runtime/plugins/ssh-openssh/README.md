# SSH OpenSSH Plugin

TasteCode bundled plugin for native OpenSSH workflows. It is inspired by
`badseal/ssh-skill`, but stays key-first and OpenSSH-native: no password
storage, no Paramiko dependency, and no secret persistence in the repository.

The plugin exposes one direct tool:

- `ssh_openssh`

Supported actions:

- `status`: detect `ssh`, `scp`, `sftp`, SSH agent socket, and config paths.
- `list_hosts`: parse configured `Host` aliases from OpenSSH config.
- `config_list` / `config_get` / `config_find`: inspect OpenSSH config entries.
- `config_create` / `config_update` / `config_delete`: manage host aliases with
  TasteCode metadata comments (`description`, `environment`, `tags`,
  `location`) and optional OpenSSH connection reuse options (`ControlMaster`,
  `ControlPath`, `ControlPersist`).
- `execute`: run a remote command through `ssh`.
- `cluster_execute`: run the same command against multiple hosts concurrently.
- `upload`: copy local files/directories to a remote host with `scp`.
- `download`: copy remote files/directories to local paths with `scp`.
- `sftp_upload` / `sftp_download`: batch file transfers through native `sftp`.
- `server_transfer`: copy from one server to another by running `scp` or `rsync`
  from the source host.
- `tunnel_command`: generate an SSH `-L` tunnel command for supervised use.
- `tunnel_start` / `tunnel_list` / `tunnel_status` / `tunnel_stop` /
  `tunnel_stop_all`: manage background local-forward tunnels with a state file.
- `deploy_public_key`: append a public key to remote `authorized_keys`.
- `health_check`: run a short diagnostic command set on a remote host.

Security notes:

- `execute` can use password/keyboard-interactive prompts only when `batch_mode=false` and the host runtime has interactive stdin/stderr attached.
- `execute` defaults to `BatchMode=yes` to avoid hanging on password prompts.
- SSH keys, ssh-agent, platform credential helpers, or existing OpenSSH config
  should provide authentication.
- Managed tunnels are recorded under `TASTECODE_SSH_STATE_DIR` or
  `~/.tastecode/ssh-openssh`.
- Persistent SSH connection reuse is provided through OpenSSH `ControlMaster`
  settings in host config or `extra_ssh_args`; this keeps pooling native and
  avoids a custom secret-holding daemon.
- `config_*` tests and automation should pass `config_path` when they must avoid
  editing the user's real `~/.ssh/config`.
