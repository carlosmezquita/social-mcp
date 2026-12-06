# Provider integrations

## WhatsApp

Use the pinned public image `devlikeapro/waha:latest-2026.10.1` with `WHATSAPP_DEFAULT_ENGINE=GOWS`. For an ARM64 VPS use `devlikeapro/waha:arm-2026.10.1`. Features previously offered through Plus have been available in Core since 2026.6.1. WAHA is an unofficial WhatsApp connection and WhatsApp may restrict linked accounts. Only send to authorized destinations. [WAHA GOWS](https://waha.devlike.pro/docs/engines/gows/) · [WAHA Core availability](https://waha.devlike.pro/docs/how-to/waha-plus/) · [Published container tags](https://hub.docker.com/r/devlikeapro/waha/tags)

The installer builds a gateway overlay for the pinned upstream GOWS revision. Ordinary WhatsApp photos in direct chats and groups use a baseline JPEG at quality 92 with 4:2:0 color sampling. The long edge is capped at 1600 pixels and the uncropped thumbnail at 100 pixels. The original upload remains unchanged in Social MCP. Unsupported images use the upstream path. Existing recipient permissions still apply. Videos, documents, link previews, statuses and newsletters keep their existing behavior.

The first install needs network access and time to compile the gateway. If the base revision changes, the build stops before replacing the running gateway. Set `WAHA_PHOTO_PROFILE=stock` in `/etc/social-mcp/waha.env` to use the unmodified upstream image. Stock mode opts out of both the photo changes and native group-wide mentions.

Open an SSH tunnel from your computer using `ssh -L 3000:127.0.0.1:3000 your-vps`. Open `http://localhost:3000/dashboard`, enter the dashboard credentials and add the API key. Create or start the configured session with GOWS. In WhatsApp on your phone, open Linked devices and scan the session QR. Confirm the session shows `WORKING`. Discover exact recipient IDs through the dashboard or local WAHA API, add them to the client's scope, then verify them with `list_whatsapp_chats`. Use the returned ID, including its suffix. The MCP list filters to your configured allowlist. The operator should reapprove recipient scopes after replacing a linked WhatsApp number. [Dashboard](https://waha.devlike.pro/docs/how-to/dashboard/) · [WAHA Chats API](https://waha.devlike.pro/docs/how-to/chats/)

### Preview verification

Send a test link from an approved HTTPS hostname to a consenting test chat. Choose a page with `og:title`, `og:description` and a publicly accessible `og:image`. Try the same recipient conversation on Android, iOS and WhatsApp Web, and inspect the title, image, description and URL. The sender requests both automatic and high-quality previews. A message ID or `READ` acknowledgement does not establish that a client rendered the card. [WAHA Send Messages](https://waha.devlike.pro/docs/how-to/send-messages/)

If you already know automatic extraction fails for that page, supply `custom_preview` with a title, description and optionally an uploaded thumbnail. The worker uses the custom endpoint as the one publishing call for that delivery. After a message was accepted, changing its preview would require a separate intentional send. The service fetches the first link’s Open Graph title and cover at send time for automatic previews. Set WAHA_PUBLIC_OG_PREVIEWS=1 to accept public HTTPS links without per-domain configuration. Page, image and redirect connections use public IPv4 destinations on port 443. Images are bounded, decoded and converted to JPEG. If metadata or a supported cover is unavailable in public-preview mode, the scheduler retries preview preparation before sending and records a failure if retries are exhausted. Fresh installations enable public previews. Set WAHA_PUBLIC_OG_PREVIEWS=0 and configure WAHA_PREVIEW_HOSTS to restrict initial preview domains. The WAHA container's bridge rules restrict private-network and host access from GOWS, including redirected connections.

### WhatsApp polls

Pass a standalone `poll` on a WhatsApp target in `preview_post`, `publish_now` or `schedule_post`. For example:

```json
{"platform":"whatsapp","account_id":"wa","recipient_id":"1234-5678@g.us","poll":{"question":"Which day works?","options":["Tuesday","Thursday"],"multiple_answers":false}}
```

Omit `multiple_answers` for a single choice or set it to `true` to allow multiple choices. Previewing never sends a poll. Publishing and scheduling use the same recipient permissions and idempotency keys as other posts.

### Tagging people in a WhatsApp group

Supply the group as `recipient_id`. To tag one person, put their WhatsApp ID in the target's `mentions` array once. For example, use `"text": "Thanks for helping!"` and `"mentions": ["441234567890@c.us"]`. The MCP adds a visible tag before the text or photo/video caption. To choose its position, include `@441234567890` inline. The MCP keeps that placement. With several people, missing tags appear at the beginning in list order. A group member's `@lid` ID works the same way. Use a known ID, and ask for it if you only know the person's display name. The gateway checks group membership for individual tags at preview and delivery, and converts phone aliases to the group's participant IDs.

Pass `"mentions": ["all"]` only for an intentional whole-group mention. The default gateway adds a visible `@all` if needed and sets the native WhatsApp group mention marker. Typing `@all` alone never activates it. Previewing does not notify anyone. Scheduled posts retain explicit mentions and use the group membership at delivery. For tagged link messages, only operator-approved hosts use the gateway’s native link preview. Otherwise set `link_preview: false` to send the URL without a card. Explicit custom link cards cannot carry mentions on the pinned GOWS gateway.


## LinkedIn

For a member, enable Share on LinkedIn and Sign In with LinkedIn using OpenID Connect, and set the author binding to `urn:li:person:<userinfo-sub>`. The login requests `openid profile w_member_social`. For a company page, obtain Community Management API access and grant the connecting member an approved admin or content-admin role. Configure `urn:li:organization:<id>`. The organization flow requests `w_organization_social rw_organization_admin` and verifies the approved role. Use the operator's authenticated browser session and developer tooling to confirm the exact author identifiers. [Posts API](https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/posts-api?view=li-lms-2026-09) · [Organization access](https://learn.microsoft.com/en-us/linkedin/marketing/community-management/organizations/organization-access-control-by-role?view=li-lms-2026-09)

The default `LinkedIn-Version` header is `202609`, with Rest.li protocol 2.0.0. Update the version according to LinkedIn's sunset policy. A URL with no article fields is included in commentary. Add `link_title` and optionally `link_description` to create an article post. JPEG/PNG use Images API. MP4 uses Videos API with multipart upload instructions and processing status. Set `video: true` on the account after confirming app permissions. The service refreshes a token if LinkedIn supplies a refresh token. Otherwise reconnect through the browser flow when needed. [Images API](https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/images-api?view=li-lms-2026-09) · [Videos API](https://learn.microsoft.com/en-us/linkedin/marketing/community-management/shares/videos-api?view=li-lms-2026-09)

## X

Create a developer app with user-context OAuth 2.0 and write access. Configure the X user's numeric account ID. The authorization flow requests `tweet.read tweet.write users.read media.write offline.access`. Verify API access and sufficient credits in the Developer Console. A missing or expired access grant is surfaced in account status. The worker records a billing rejection separately from a rate limit. Enable `video: true` only after verifying the app can upload video. The backend applies a conservative 280-weight precheck to common text and explicit URLs, with the provider enforcing the exact Unicode, emoji and URL rules. [X pricing](https://docs.x.com/x-api/getting-started/pricing) · [X media](https://docs.x.com/x-api/media/quickstart/media-upload-chunked)

## Instagram

Set the professional account's numeric ID in the account binding, configure `META_APP_ID` and `META_APP_SECRET`, and register `/oauth/instagram/callback` at the public HTTPS origin. Choose the login mode that matches your app.

- **Instagram Login** uses the Instagram OAuth identity endpoint and checks the returned `user_id`. The service requests `instagram_business_basic` and `instagram_business_content_publish`.
- **Facebook Login for Business** uses the configuration ID in `META_LOGIN_CONFIG_ID`. Assign the professional account to that configuration, enable the permissions for the operations you intend to use and authorize through the operator flow. Social MCP verifies the configured ID against the token's assigned Instagram accounts. Reconnect through the same flow when the token expires.

Use `check_connections` to confirm the identity. The worker builds containers at publication time and provides Meta a signed media URL valid for 30 minutes. Keep the media route publicly reachable. Upload a JPEG for a feed post or an MP4 for a Reel. For a Story, set `instagram_format` to `story` and upload a JPEG or MP4 with any visible text already in the asset. Interactive link stickers are unsupported. Eligible publishing modes depend on the account and app permissions. [Story example](examples.md#publish-an-instagram-story) · [Meta content publishing](https://developers.facebook.com/documentation/instagram-platform/content-publishing)
