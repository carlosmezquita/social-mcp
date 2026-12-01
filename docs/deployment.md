# Install on an Ubuntu server

For a packaged installation with a guided first preview, follow the [release installer](guided-setup.md). The manual installation below also supports custom deployments.

For a local trial, use the [Docker demo](../README.md#try-a-scheduled-announcement). For real accounts, the following commands assume a fresh Ubuntu server, a checkout of this repository, and a DNS hostname you control. Run them from the checkout. The Go service runs under systemd. WhatsApp also needs a local WAHA container.

## 1. Build the binary

On the destination server with Docker installed, export the Linux binary for the server's architecture.

```sh
docker build --target binary --output type=local,dest=bin .
```

Alternatively, with Go, Make and coreutils installed, run `make release` and `sha256sum -c bin/social-mcp.sha256`. To build for a different server, set `ARCH=arm64` or `ARCH=amd64` on the make command and copy the binary and checkout to that server.

## 2. Generate a private configuration

Install Python 3 and the shell utilities used by the supplied scripts.

```sh
sudo apt install python3 curl openssl iptables util-linux
sudo python3 scripts/init-config.py --origin https://social.example.com \
  --whatsapp --output /etc/social-mcp
sudo scripts/install.sh bin/social-mcp
sudo bash -c 'set -a; . /etc/social-mcp/env; exec /usr/local/bin/social-mcp check-config'
```

Replace `social.example.com` with your HTTPS hostname. Select only the accounts you need in the generator command. It accepts any combination of `--whatsapp`, `--instagram-id NUMERIC_ID`, `--linkedin-author urn:li:organization:NUMERIC_ID` (or a person URN) and `--x-id NUMERIC_ID`. It creates independent operator, agent and encryption secrets. With WhatsApp selected it also creates the matching gateway config. The command requires a new output directory so rerunning it cannot rotate existing credentials.

For OAuth accounts, edit `/etc/social-mcp/env` to set the selected provider's app ID and secret before connecting it. Register its callback with the provider. The config check validates local settings. Use `check_connections` once the provider is linked to verify connectivity. To add an account to an existing installation, edit `SOCIAL_ACCOUNTS` and the applicable `SOCIAL_CLIENTS` scopes, preserve the encryption key, then validate and restart. [Provider instructions](integrations.md) · [Callback URLs and authentication](authentication.md)

## 3. Start the services

- **WhatsApp installations** need Docker Engine 28 or later with the iptables firewall backend. Run `sudo scripts/install-waha.sh` before starting Social MCP. Link your phone over the SSH tunnel described in the [WhatsApp guide](integrations.md#whatsapp). Keep the dashboard on loopback. [Docker on Ubuntu](https://docs.docker.com/engine/install/ubuntu/)
- **HTTPS access** in the supplied Caddy example serves the authenticated MCP and REST routes on your public hostname. Install Caddy, point DNS at the server and allow TCP 80/443 for this deployment. Replace `social.example.com` in `deployments/Caddyfile`, add its site block to your Caddy configuration, validate with `sudo caddy validate --config /etc/caddy/Caddyfile`, then enable and reload Caddy. [Caddy installation](https://caddyserver.com/docs/install)
- **Private MCP deployments** can keep the API and operator routes behind a private proxy. For an Instagram-only public ingress, route only `GET /connect/browser`, `GET /oauth/instagram/callback` and signed `/public/media/*` fetches to the service at the configured public origin. Create the single-use browser grant through the private operator endpoint. Preserve the expected Host header. Keep `/mcp`, `/api/*` and WAHA on the private side.

```sh
sudo systemctl enable --now social-mcp
curl -fsS http://127.0.0.1:8080/readyz
sudo systemctl enable --now social-mcp-backup.timer
```

Check the configured proxy from the client network. An unauthenticated request to an exposed `/mcp` should return 401. The example Caddy site returns 404 for public `/readyz`. For startup failures, inspect `sudo journalctl -u social-mcp -n 50`.

## 4. Preview your first announcement

1. For OAuth providers, use the operator grant flow to authorize the configured identity. For WhatsApp, confirm the linked session shows `WORKING`. Copy the exact test chat ID from the gateway into the agent's `accounts.wa` list in `SOCIAL_CLIENTS`, then restart Social MCP. An empty WhatsApp list allows zero recipients.
2. In an MCP client that supports remote HTTP and custom headers, enter your HTTPS `/mcp` endpoint and use the generated `SOCIAL_AGENT_TOKEN` as its Bearer credential. Store the token in the client's credential settings. Run `list_accounts`, `check_connections` and `get_platform_capabilities`. Confirm that the intended account is connected and review its publishing scope.
3. Call `preview_post` with a target from the [examples](examples.md). For a WhatsApp text preview, pass `{"platform":"whatsapp","account_id":"wa","recipient_id":"YOUR_ALLOWED_CHAT_ID","text":"Careers evening starts at 7."}`. Previewing works with a read-only token.
4. When ready to send, set `publish` to `true` only for the intended principal, retain the desired account and chat allowlists, validate configuration and restart. Use a test destination for your first publication. Look up the delivery with `get_publish_status` and verify it on the receiving account.

The backup timer runs at 03:15 UTC. Run `sudo /usr/local/sbin/social-mcp-backup` for a manual snapshot. To check WAHA isolation, verify the dashboard binds only to `127.0.0.1:3000` and inspect `sudo iptables -S SOCIAL_WAHA_EGRESS`.

## Snapshots and restore

The backup script runs SQLite `VACUUM INTO`, copies exactly the snapshot's recorded media, verifies database integrity and file checksums, then publishes a compressed archive under `/var/backups/social-mcp`. Old archives are removed after about 14 days. Back up the environment and credential key separately and securely. WAHA's session directory is separate. For a WAHA session backup, stop its container and snapshot `/var/lib/waha/sessions` privately, or relink after recovery.

Restore with `sudo scripts/restore.sh /absolute/path/to/trusted-snapshot.tar.gz` from a deployment with existing state directories. The script verifies the extracted snapshot before stopping the service, holds the old database and media together, and leaves the service stopped after the swap. Previously unfinished deliveries are marked uncertain because the snapshot may predate successful sends. Compare with the providers before replacing those jobs. Start the service and inspect the status. Keep the prior state until recovery is verified.

The verified snapshot contains encrypted OAuth credentials. If an OAuth provider rotated a token after the snapshot, reconnect that account. Use `sudo bash -c 'set -a; . /etc/social-mcp/env; set +a; /usr/local/bin/social-mcp cleanup-media'` to remove expired unreferenced uploads. Media referenced by delivery history stays in place.

## Update and rollback

1. Build and verify the new binary. Run `sudo scripts/update.sh bin/social-mcp`. It snapshots SQLite and media, installs the binary, restarts systemd and checks readiness.
2. Read logs and verify existing deliveries. If the update fails and the schema is compatible, stop the service, atomically replace the binary with `/usr/local/bin/social-mcp.previous` and start it again.
3. If the updated database is incompatible with the previous binary, keep the failed version's state for reconciliation. Restore a compatible verified snapshot with the previous binary installed and use the restore procedure above.
4. For WAHA, record the current tag or digest, snapshot the stopped session directory if needed, update the pinned image in `waha.env` and run `sudo scripts/update-waha.sh`. The installer does a local authenticated health probe. `sudo docker stop social-waha` and `sudo scripts/start-waha.sh` are the ordinary stop/start operations.

For storage or bind address overrides, update Caddy, readiness commands, backup scripts and systemd writable paths together. The supplied scripts use the documented defaults.
