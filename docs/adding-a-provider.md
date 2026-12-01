# Add a publishing provider

The same worker handles immediate and scheduled campaigns for every platform. A provider owns its payload rules, API calls and interpretation of a successful response. Start with the [adapter contract](../internal/app/model.go) and an implementation with a similar destination model. [WhatsApp](../internal/app/whatsapp.go) sends to a chat. [Instagram](../internal/app/instagram.go) publishes to an account and polls media processing.

## Register the adapter

1. Add a file under `internal/app/` for the platform. Its validator receives the normalized target and uploaded media metadata. Use `validateLimits` for shared text and file-size limits. Validate unsupported combinations here so `preview_post` and actual submissions give the same answer.
2. Add an entry to the [registry](../internal/app/platforms.go) with the remote identity pattern, content types, API origin, validator and publishing function. The registry feeds configuration validation, MCP discovery and worker dispatch. Use `withAccessToken` for adapters that use the existing OAuth credential flow.
3. Define the account binding and authorization scope. Account aliases appear in agent requests. Remote IDs bind queued work to its original destination. Review [configuration and principal access](../internal/app/config.go), [scope checks in the store](../internal/app/store.go) and [target validation](../internal/app/service.go) when introducing a new kind of destination.
4. Implement connection and identity checks. For OAuth, add the application's settings, authorization URL, code exchange, identity verification and reconnect or refresh behavior in [oauth.go](../internal/app/oauth.go). Use the existing credential vault. Update the [configuration generator](../scripts/init-config.py), [.env example](../.env.example) and [connection instructions](integrations.md).
5. Return a confirmed external ID after publication. Mark the final write as a publishing request when using the [shared HTTP helpers](../internal/app/provider.go). A lost response to that write is ambiguous. The scheduler records it for review. Uploads, status polling and credential checks are separate from the final write.

## Two possible extensions

**Telegram.** Decide how a bot token is stored and bind the account to the verified bot identity. A bot can address multiple chats. Extend recipient validation, allowlists, history filtering and the worker's dispatch check to Telegram chat IDs before exposing sending. The current chat ID syntax and scope rules are specific to WhatsApp.

**TikTok.** Decide which media and publishing modes the integration will support. Model authorization, upload, processing and the point at which the provider confirms the publication. Keep the upload or processing ID distinct from a confirmed post ID. Both Telegram and TikTok are prospective integrations.

## Verify the change

Use a local HTTP test server for provider contract tests. Cover the accepted payload, invalid media, mismatched account identity, denied destination, rate limit, ambiguous final write, and confirmed external ID. For chat integrations, test that an account with an empty recipient list cannot send and cannot see another chat's history. Check that `get_platform_capabilities` describes only formats the account can use.

Run `make check` and the [Docker demo](../README.md#try-a-scheduled-announcement). Before advertising live support, connect an authorized test account, preview the exact target and check the result of one intentional publication in that account.
