# Deploy TasteCode Web in an isolated Docker container

This deployment runs the Flutter web UI and the TasteCode Go API in one `tastecode-web` container. The public listener is nginx on port `8780`; the Go API listens only on `127.0.0.1` inside the container and is reachable from the browser through same-origin `/api/*` reverse proxying.

## Quick start

```bash
cd deploy/tastecode-web
cp .env.example .env
# Edit .env: set a long random TASTECODE_ADMIN_PASSWORD and unique names/ports per user.
docker compose --env-file .env up -d --build
curl http://127.0.0.1:8780/api/health
```

Open `http://127.0.0.1:8780` locally, or place a TLS reverse proxy in front of it.

## One user = one container

To prevent one user seeing another user's state, run a separate Compose project, container, network, and volumes for each user:

```bash
cd deploy/tastecode-web
cp .env.example .env.alice
# Set:
# COMPOSE_PROJECT_NAME=tastecode-web-alice
# TASTECODE_CONTAINER_NAME=tastecode-web-alice
# TASTECODE_HOST_PORT=8781
# TASTECODE_ADMIN_USER=alice
# TASTECODE_ADMIN_PASSWORD=<long random password>
docker compose --env-file .env.alice -p tastecode-web-alice up -d

cp .env.example .env.bob
# Use different project/container/host port/password.
docker compose --env-file .env.bob -p tastecode-web-bob up -d
```

Each Compose project creates distinct named volumes:

- `<project>_state` for sessions/runtime data
- `<project>_config` for admin password/config
- `<project>_net` for container networking

Do **not** mount the host home directory, Docker socket, `/var/run`, `/`, or shared project directories into user containers.

## Security model

The Compose profile includes these hardening controls:

- API bound to `127.0.0.1` inside the container only.
- Only nginx port `8780` is exposed; Compose binds it to host `127.0.0.1` by default.
- Per-user Docker network and volumes.
- Read-only root filesystem.
- Writable paths restricted to named volumes plus tmpfs for `/tmp`, `/run`, and nginx cache.
- `no-new-privileges:true`.
- Linux capabilities dropped.
- PID, CPU, memory, and file-descriptor limits.
- No host PID/IPC/network namespace sharing.
- No privileged mode.

This prevents normal web users from accessing the VM OS filesystem or other users' containers through TasteCode. It does not make Docker a perfect sandbox against a kernel/container-runtime vulnerability. For high-risk untrusted code execution, run each user on a separate VM or use a stronger sandbox such as gVisor/Kata/Firecracker.

## Publishing with HTTPS

Recommended: keep the container bound to localhost and publish via a host reverse proxy:

```nginx
server {
  listen 443 ssl http2;
  server_name alice.example.com;

  location / {
    proxy_pass http://127.0.0.1:8781;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
  }
}
```

Map each user/domain to that user's unique host port. Keep authentication enabled with a strong `TASTECODE_ADMIN_PASSWORD`.

## Operations

```bash
# Logs
docker compose --env-file .env logs -f

# Stop one user's container without deleting data
docker compose --env-file .env -p tastecode-web-alice down

# Delete one user's container and data
docker compose --env-file .env -p tastecode-web-alice down -v

# Rebuild after code changes
docker compose --env-file .env up -d --build
```

## Extra host-level protections

For a production multi-user VM, also configure:

1. Host firewall: expose only HTTPS/SSH; keep per-user container ports on `127.0.0.1`.
2. Docker authorization/user policy: do not give end users Docker CLI or Docker socket access.
3. Regular image and host patching.
4. Per-user backups for the two named volumes.
5. Optional user namespace remapping or rootless Docker.
6. Optional gVisor: `docker run --runtime=runsc ...` or configure Compose with a `runtime` supported by your Docker installation.
