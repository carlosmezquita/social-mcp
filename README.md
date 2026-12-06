# Social MCP

[![CI](https://github.com/carlosmezquita/social-mcp/actions/workflows/ci.yml/badge.svg)](https://github.com/carlosmezquita/social-mcp/actions/workflows/ci.yml) · [MIT license](LICENSE)

Social MCP gives an AI assistant tools to preview, schedule and publish social posts. I built it for a university AI society. A careers evening might need a WhatsApp reminder with the event cover and a separate Instagram Story. The committee can prepare both in one conversation, choose a time for each, and look up what was delivered.

## Try a scheduled announcement

With Docker and the Compose plugin installed, run this from your terminal.

```sh
git clone https://github.com/carlosmezquita/social-mcp.git
cd social-mcp
docker compose run --build --rm demo
```

The first build downloads its dependencies. The demo itself runs on loopback inside one container, with temporary credentials and a mock WhatsApp gateway. It takes you through a real MCP call over HTTPS.

1. An agent queues a careers evening reminder with `schedule_post`.
2. The Go service stops while the reminder is still scheduled in SQLite.
3. The service restarts and the mock gateway records one send.
4. The demo opens a database backup and checks the published delivery is in it.

## Install the full server

On a fresh Ubuntu server with systemd, download the tagged installer and run it. It selects the AMD64 or ARM64 binary, verifies the checksum, starts a persistent service and makes the first `preview_post` call with a read-only MCP client.

```bash
curl -fsSLo social-mcp-setup.sh https://github.com/carlosmezquita/social-mcp/releases/download/v0.1.2/setup.sh
bash social-mcp-setup.sh
```

Press Enter through the prompts for a local preview. To connect your own MCP client or add social accounts, follow the [guided setup](docs/guided-setup.md). [Linux downloads and checksums](https://github.com/carlosmezquita/social-mcp/releases/tag/v0.1.2)

## Connect real accounts

Start with one account on an Ubuntu server. The [installation guide](docs/deployment.md) walks through generating private configuration, connecting a provider, and previewing a first post. A new agent starts read-only. The operator chooses which accounts it can publish to and which WhatsApp chats it can address.

| Platform | What you can publish | Connection |
| --- | --- | --- |
| WhatsApp | Direct and group messages, event links with Open Graph titles and covers, images and optional video | Link a phone to the self-hosted WAHA gateway by QR. WAHA is unofficial. |
| Instagram | JPEG feed posts, MP4 Reels and JPEG or MP4 Stories | Connect a professional account through Meta. Story link stickers are unsupported. |
| LinkedIn | Member and organization posts with text, links, articles, images and optional video | Connect via OAuth. Organization publishing requires approved API access and a suitable Page role. |
| X | Text, links, images and optional video | Connect a user account with write access and the required API credits. |

The [provider setup guide](docs/integrations.md) covers each connection. The [publishing examples](docs/examples.md) include an Instagram Story, a WhatsApp link preview and a campaign with several destinations.

## How delivery works

```mermaid
flowchart LR
    Agent["MCP client or REST client"] -->|HTTPS| Service["Go service"]
    Service -->|authorize and enqueue| Queue[("SQLite")]
    Worker["Delivery worker"] <-->|claim and record result| Queue
    Worker --> Social["Instagram · LinkedIn · X"]
    Worker --> WAHA["Local WAHA gateway"] --> WhatsApp
```

Each campaign has a caller-scoped idempotency key and a separate delivery record for each destination. The worker rechecks permissions and the account binding before sending. Rate limits can be retried. If a connection drops during publication and the provider may already have accepted the post, the worker records `uncertain` for an operator to reconcile. This matters when repeating a request would send a second announcement.

| To inspect | Start here |
| --- | --- |
| MCP tools and access checks | [MCP handlers](internal/app/mcp.go) · [Permissions](docs/authentication.md) |
| Scheduling, retries and recovery | [Worker](internal/app/service.go) · [SQLite store](internal/app/store.go) · [Restart demo](tests/smoke.py) |
| Provider implementations | [Registry](internal/app/platforms.go) · [WhatsApp](internal/app/whatsapp.go) · [Instagram](internal/app/instagram.go) · [LinkedIn](internal/app/linkedin.go) · [X](internal/app/x.go) |
| Contributing a platform | [Add a provider](docs/adding-a-provider.md) |
| Running the service | [Install, back up and restore](docs/deployment.md) · [Troubleshooting](docs/troubleshooting.md) · [Security controls](docs/security.md) |

On Linux with the Go version in [go.mod](go.mod), run `make check` for vet and race-enabled tests. The [CI workflow](.github/workflows/ci.yml) also builds the Linux binary, checks a generated configuration, runs the Docker demo and cross-builds for ARM64.
