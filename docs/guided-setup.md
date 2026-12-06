# Install Social MCP and preview your first post

Use a fresh **Ubuntu server with systemd**, on AMD64 or ARM64. The default setup needs Bash, curl, Python 3, tar, coreutils and sudo access. Ubuntu Server normally includes these. The preview works without Docker, a domain, provider credentials or a social account.

## Install the release

Run these commands **on the server**. The installer detects its processor and verifies the downloaded archive against the release's SHA-256 manifest.

```bash
curl -fsSLo social-mcp-setup.sh https://github.com/carlosmezquita/social-mcp/releases/download/v0.1.2/setup.sh
bash social-mcp-setup.sh
```

Press Enter through the prompts to start locally. To take this same path unattended, pass `--defaults`. Setup creates private credentials, starts the systemd service, enables its daily backup timer and runs the included Go SDK client. It calls `preview_post` on a sample LinkedIn target and prints the validated text **My first Social MCP preview**. The sample has no connected provider identity. Your server stays running on `127.0.0.1:8080` after the installer exits.

For an existing guided install, rerunning the same release with `--defaults` preserves the credentials and data. Existing manual installations and version upgrades use the [update procedure](deployment.md#update-and-rollback). To repeat just the client call, run `sudo social-mcp preview`.

## Use MCP Inspector on your computer

If the service is on a VPS, start a tunnel in one terminal on your computer and leave it running.

```bash
ssh -N -L 127.0.0.1:8080:127.0.0.1:8080 your-user@your-vps
```

In a second terminal, copy **only the agent profile** into a private file. On Linux or macOS, the following creates the file in a private directory. The SSH terminal lets sudo prompt on the server.

```bash
mkdir -p -m 700 ~/.config/social-mcp
ssh -t your-user@your-vps 'mkdir -p -m 700 ~/.config/social-mcp && sudo install -o "$(id -un)" -m 600 /etc/social-mcp/client.json ~/.config/social-mcp/client.json'
(umask 077; scp -p your-user@your-vps:.config/social-mcp/client.json ~/.config/social-mcp/client.json)
```

On the server itself, you can instead copy the profile with `sudo install -o "$(id -un)" -m 600 /etc/social-mcp/client.json ~/.config/social-mcp/client.json` after creating the directory. This file contains an agent bearer token. Store it outside source control. Keep the full server environment on the server.

With Node 24.22.1 or a compatible version installed, run the same independent client used to verify releases.

```bash
npx --yes --package=@modelcontextprotocol/inspector@2.17.0 mcp-inspector --cli \
  --config ~/.config/social-mcp/client.json --server social-mcp \
  --method tools/call --tool-name preview_post \
  --tool-args-json '{"platform":"linkedin","account_id":"sample-linkedin","text":"My first Social MCP preview"}' \
  --format json
```

Look for your text and the `sample-linkedin` target in the structured result. Other Streamable HTTP clients can use the profile's URL and Authorization header. A client running on a different machine needs the SSH tunnel, or an appropriately secured HTTPS endpoint. [MCP Inspector CLI guide](https://github.com/modelcontextprotocol/inspector/blob/2.17.0/docs/cli-smoke-testing.md)

## Connect your own accounts

Select accounts during the interactive install or pass options on the first run. For example, `bash social-mcp-setup.sh --origin https://social.example.com --instagram-id YOUR_NUMERIC_ID` prepares an Instagram binding and still runs the local preview. The interactive path can also collect app credentials with hidden secret entry and an exact WhatsApp test chat ID. To allow a known chat non-interactively, supply `--whatsapp-chat CHAT_ID` with `--whatsapp`. You can combine `--whatsapp`, `--instagram-id`, `--linkedin-author` and `--x-id` as needed.

- **WhatsApp** needs Docker Engine 28+ with the iptables backend. Selecting it during setup installs the local WAHA gateway. Link the phone by QR and add a permitted chat ID to the agent's account scope. [WhatsApp pairing](integrations.md#whatsapp)
- **Instagram, LinkedIn and X** need provider app credentials, a public HTTPS origin and an authorized identity. Configure DNS and HTTPS using the supplied Caddy example, set the credentials in `/etc/social-mcp/env`, then restart and use the one-time operator connection URL. [HTTPS and deployment](deployment.md#3-start-the-services) · [OAuth callbacks](authentication.md#provider-oauth-flow) · [Provider requirements](integrations.md)

Run `check_connections` with the agent to verify the provider and preview a target using its real alias. Enable publishing only for the intended accounts and chats. Remove `sample-linkedin` from the agent scope when enabling writes. To add a provider after installation, edit the existing account bindings as described in the [deployment guide](deployment.md#2-generate-a-private-configuration). The installed copy of the scripts and guides is in `/usr/local/share/social-mcp`.
