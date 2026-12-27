# Run the single-server gateway

Use a dedicated development bot and a disposable store. Starting the process replaces the application's guild commands. Never run two gateways for the same bot and guild.

1. Install the Go toolchain specified in go.mod. Run `go test ./...` and `go run ./cmd/paysum preview`.
2. Provide a compatible PostgreSQL integration. The bot reads an active discord_bots row by BOT_ID for store_id, guild_id, customer_role_id, custom_roles, auto_role and commands_config. See internal/bot/claims.go for the exact purchase checks.
3. Supply DATABASE_URL, BOT_ID and DISCORD_TOKEN through a secret manager. Run `go run ./cmd/paysum` and check for the registration log. Restart after changing command settings. Ctrl+C shuts down the connection.

## Backend contract

The standalone gateway requires a compatible backend. A merchant API key alone cannot start it.

- Grant read access to stores, products, transactions, discord_customer_links and the bot configuration for the development store.
- The public stock command also reads the storefront visibility setting in notification_settings and counts available product_keys. It returns counts or a stock label.
- Command auditing writes to discord_bot_logs. Setup checks api_keys and updates discord_bots. Support checks support_tickets and calls open_support_ticket.
- Keep the integration scoped to a single store. Only trusted backend services should write payment and identity fields. Never expose a database URL to a Discord member.
- The standalone gateway handles interactive commands. Managed background delivery and revocation jobs run in Paysum's hosted service.

## Interaction lifecycle

The message contains a versioned button identifier scoped to the bot configuration. Each click creates a new modal. The submit handler defers privately, checks the current purchase and role configuration, and edits the private response. Panel clicks do not depend on the original interaction token.

## Test reports

Set `BOT_TEST_DATABASE_URL` to a disposable PostgreSQL database before running `go test ./...` to exercise receipt ownership and the report queries. Without it, that test skips. The event worker requires the [feed migration and producer](events.md).
