# Paysum for Discord

Give customers a private way to find receipts and claim roles. Send your team invoice updates in a staff channel using the bot you already installed.

[Connect a store](docs/setup.md) · [36 slash commands](docs/commands.md) · [Event delivery](docs/events.md) · [Run locally](docs/development.md)

## Three ways to start

| In Discord | Run | Result |
| --- | --- | --- |
| Customer access channel | `/claim-invoice publish:true` | Post a reusable role claim button. Each buyer gets a private form. |
| Anywhere the bot is enabled | `/receipt invoice-id:…` | Check your linked items, total, payment method and status privately. |
| Private staff channel | `/events mode:sales` | Receive completed sales from the bot without creating a Discord webhook. |

### Follow a sale

1. An administrator runs `/events mode:orders` in a restricted text channel.
2. The bot posts an order card with the invoice suffix, payment method, total and available item details. Completed sales can show remaining stock.
3. Staff use `/recent-orders` to find the full ID and `/invoice` to inspect the receipt privately.
4. Use `/events-status` to check delivery or `/events-off` to disconnect.

The channel card leaves out emails, tracking numbers and downloadable order data. Existing webhooks run independently. Turn off overlapping Discord webhooks after checking delivery.

## Source

| Directory | Purpose |
| --- | --- |
| [cmd/paysum](cmd/paysum) | Executable entry point |
| [internal/bot](internal/bot) | Discord gateway, permissions, claims, support, reports and event delivery |
| [migrations](migrations) | PostgreSQL feed configuration and queue |
| [docs](docs) | Setup, permissions and backend requirements |

The standalone gateway needs a compatible store backend. To inspect the real claim panel payload without connecting to Discord, run the following from the repository root.

```sh
go run ./cmd/paysum preview
go test ./...
```
