# Cloudflared APT Install on Remote Host Design

Date: 2026-07-09

## Goal

Install or upgrade `cloudflared` on the remote machine `dev@192.168.100.103` using Cloudflare's official APT repository setup command supplied by the user.

## Scope

This operation is limited to package installation. It does not modify tunnel routing, DNS records, Cloudflare Zero Trust settings, or OpenClaw configuration.

## Approach

Use the official Cloudflare APT repository path:

1. Ensure `/usr/share/keyrings` exists with mode `0755`.
2. Download Cloudflare's public GPG key to `/usr/share/keyrings/cloudflare-public-v2.gpg`.
3. Add the Cloudflare `cloudflared` APT source at `/etc/apt/sources.list.d/cloudflared.list`.
4. Run `apt-get update`.
5. Install or upgrade the `cloudflared` package with `apt-get install cloudflared`.
6. Verify the result with `cloudflared --version` and `which cloudflared`.

## Remote Access and Privilege Handling

The command runs over SSH as `dev` on `192.168.100.103`. Commands requiring root privileges use `sudo`. The operation assumes sudo access is available for the `dev` user.

## Error Handling

If any install step fails, stop and report the failing command and output. Do not attempt unrelated changes. If the APT repository path fails because of network, GPG, or package errors, report the failure and recommend a fallback only after the failed output is known.

## Success Criteria

The operation is successful when all of these are true:

- Cloudflare's APT source file exists on the remote host.
- `apt-get update` completes successfully.
- `apt-get install cloudflared` completes successfully.
- `cloudflared --version` runs successfully on the remote host.
- `which cloudflared` identifies the installed executable.
