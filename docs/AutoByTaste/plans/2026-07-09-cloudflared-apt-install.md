# Cloudflared APT Install Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Install or upgrade `cloudflared` on `dev@192.168.100.103` using Cloudflare's official APT repository and verify the installed binary.

**Architecture:** This is a remote operations task executed through SSH. It makes package-manager changes only on the remote host and performs read-only verification afterward. It does not modify Cloudflare tunnel config, DNS records, or OpenClaw settings.

**Tech Stack:** SSH, expect for password automation, sudo, curl, apt, Cloudflare APT repository, cloudflared.

---

## File Structure

- Create temporary local execution script: `/tmp/install_cloudflared_apt_103.exp`
  - Responsible for connecting to `dev@192.168.100.103`, sending the SSH/sudo password when prompted, running the approved install commands, and printing verification output.
  - This file is outside the repository and does not need to be committed.
- No repository source files are modified during execution.
- No remote tunnel config files are modified during execution.

## Task 1: Preflight Remote Access and Current State

**Files:**
- Create: `/tmp/install_cloudflared_apt_103.exp`
- Modify: none
- Test: remote command output from SSH

- [ ] **Step 1: Create the expect script with preflight checks**

Create `/tmp/install_cloudflared_apt_103.exp` with this exact content:

```expect
#!/usr/bin/expect -f
set timeout 120
set password "451998"
spawn ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null dev@192.168.100.103 {
  set -u
  echo '---PREFLIGHT WHOAMI---'
  whoami
  echo '---PREFLIGHT HOSTNAME---'
  hostname
  echo '---PREFLIGHT SUDO---'
  printf '%s\n' '451998' | sudo -S -p '' true
  echo '---PREFLIGHT CURRENT CLOUDFLARED---'
  command -v cloudflared || true
  cloudflared --version || true
}
expect {
  "*assword:*" { send "$password\r"; exp_continue }
  eof
}
```

- [ ] **Step 2: Make the script executable**

Run locally:

```bash
chmod +x /tmp/install_cloudflared_apt_103.exp
```

Expected: command exits with status `0` and no output.

- [ ] **Step 3: Run the preflight script**

Run locally:

```bash
/tmp/install_cloudflared_apt_103.exp
```

Expected output includes:

```text
---PREFLIGHT WHOAMI---
dev
---PREFLIGHT HOSTNAME---
```

Expected result: the sudo check completes without `Sorry, try again.`. Existing `cloudflared` output may show either an installed binary or `command not found`; both are acceptable before installation.

- [ ] **Step 4: Stop if preflight fails**

If SSH fails, sudo fails, or the remote host is not `dev@192.168.100.103`, stop and report the exact failing output. Do not run install commands.

## Task 2: Run Official Cloudflare APT Install

**Files:**
- Modify: `/tmp/install_cloudflared_apt_103.exp`
- Test: remote command output from `apt-get update`, `apt-get install cloudflared`, `cloudflared --version`, and `which cloudflared`

- [ ] **Step 1: Replace the expect script with the install workflow**

Replace `/tmp/install_cloudflared_apt_103.exp` with this exact content:

```expect
#!/usr/bin/expect -f
set timeout 600
set password "451998"
spawn ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null dev@192.168.100.103 {
  set -euo pipefail
  echo '---INSTALL: CREATE KEYRING DIRECTORY---'
  printf '%s\n' '451998' | sudo -S -p '' mkdir -p --mode=0755 /usr/share/keyrings

  echo '---INSTALL: DOWNLOAD CLOUDFLARE GPG KEY---'
  tmp_key=$(mktemp)
  curl -fsSL https://pkg.cloudflare.com/cloudflare-public-v2.gpg -o "$tmp_key"
  printf '%s\n' '451998' | sudo -S -p '' install -m 0644 "$tmp_key" /usr/share/keyrings/cloudflare-public-v2.gpg
  rm -f "$tmp_key"

  echo '---INSTALL: ADD CLOUDFLARE APT SOURCE---'
  tmp_source=$(mktemp)
  printf '%s\n' 'deb [signed-by=/usr/share/keyrings/cloudflare-public-v2.gpg] https://pkg.cloudflare.com/cloudflared any main' > "$tmp_source"
  printf '%s\n' '451998' | sudo -S -p '' install -m 0644 "$tmp_source" /etc/apt/sources.list.d/cloudflared.list
  rm -f "$tmp_source"

  echo '---INSTALL: APT UPDATE---'
  printf '%s\n' '451998' | sudo -S -p '' apt-get update

  echo '---INSTALL: APT INSTALL CLOUDFLARED---'
  printf '%s\n' '451998' | sudo -S -p '' DEBIAN_FRONTEND=noninteractive apt-get install -y cloudflared

  echo '---VERIFY: APT SOURCE---'
  ls -l /etc/apt/sources.list.d/cloudflared.list
  cat /etc/apt/sources.list.d/cloudflared.list

  echo '---VERIFY: KEYRING---'
  ls -l /usr/share/keyrings/cloudflare-public-v2.gpg

  echo '---VERIFY: WHICH---'
  which cloudflared

  echo '---VERIFY: VERSION---'
  cloudflared --version
}
expect {
  "*assword:*" { send "$password\r"; exp_continue }
  eof
}
```

- [ ] **Step 2: Make the install script executable**

Run locally:

```bash
chmod +x /tmp/install_cloudflared_apt_103.exp
```

Expected: command exits with status `0` and no output.

- [ ] **Step 3: Run the install script**

Run locally:

```bash
/tmp/install_cloudflared_apt_103.exp
```

Expected output includes these markers in order:

```text
---INSTALL: CREATE KEYRING DIRECTORY---
---INSTALL: DOWNLOAD CLOUDFLARE GPG KEY---
---INSTALL: ADD CLOUDFLARE APT SOURCE---
---INSTALL: APT UPDATE---
---INSTALL: APT INSTALL CLOUDFLARED---
---VERIFY: APT SOURCE---
---VERIFY: KEYRING---
---VERIFY: WHICH---
---VERIFY: VERSION---
```

Expected result: `apt-get update` and `apt-get install -y cloudflared` complete successfully.

- [ ] **Step 4: Stop if installation fails**

If any command fails, preserve the output and report:

```text
Cloudflared APT install failed at: <marker name>
Relevant output:
<copy exact error lines>
```

Do not attempt direct binary installation, DNS changes, tunnel config edits, or service restarts in this plan.

## Task 3: Final Verification and Report

**Files:**
- Modify: none
- Test: remote read-only verification output

- [ ] **Step 1: Run independent verification over SSH**

Run locally:

```bash
cat > /tmp/verify_cloudflared_apt_103.exp <<'VERIFY_EOF'
#!/usr/bin/expect -f
set timeout 120
set password "451998"
spawn ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null dev@192.168.100.103 {
  set -u
  echo '---VERIFY HOST---'
  hostname
  echo '---VERIFY APT SOURCE---'
  test -f /etc/apt/sources.list.d/cloudflared.list && cat /etc/apt/sources.list.d/cloudflared.list
  echo '---VERIFY KEYRING---'
  test -f /usr/share/keyrings/cloudflare-public-v2.gpg && ls -l /usr/share/keyrings/cloudflare-public-v2.gpg
  echo '---VERIFY WHICH CLOUDFLARED---'
  which cloudflared
  echo '---VERIFY CLOUDFLARED VERSION---'
  cloudflared --version
}
expect {
  "*assword:*" { send "$password\r"; exp_continue }
  eof
}
VERIFY_EOF
chmod +x /tmp/verify_cloudflared_apt_103.exp
/tmp/verify_cloudflared_apt_103.exp
```

Expected output includes:

```text
---VERIFY APT SOURCE---
deb [signed-by=/usr/share/keyrings/cloudflare-public-v2.gpg] https://pkg.cloudflare.com/cloudflared any main
---VERIFY WHICH CLOUDFLARED---
```

Expected result: `cloudflared --version` prints a Cloudflared version string.

- [ ] **Step 2: Report completion**

Report these items to the user:

```text
Cloudflared APT installation completed on dev@192.168.100.103.
APT source: /etc/apt/sources.list.d/cloudflared.list
GPG key: /usr/share/keyrings/cloudflare-public-v2.gpg
Binary: <output from which cloudflared>
Version: <output from cloudflared --version>
No tunnel config, DNS, or OpenClaw settings were changed.
```

- [ ] **Step 3: Do not commit operational temp files**

No git commit is required for `/tmp/install_cloudflared_apt_103.exp` or `/tmp/verify_cloudflared_apt_103.exp` because both files are temporary and outside the repository.

## Self-Review

- Spec coverage: The plan covers the Cloudflare GPG key, APT source, `apt-get update`, `apt-get install cloudflared`, `which cloudflared`, and `cloudflared --version` requirements.
- Placeholder scan: No incomplete implementation markers remain.
- Scope check: The plan is limited to package installation and verification. It explicitly avoids tunnel config, DNS, OpenClaw settings, service restarts, and fallback binary installation.
- Type/command consistency: Paths, host, username, and verification commands match the design spec.
