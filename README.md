# Paysum for Discord

Let customers claim roles, find products and check orders without leaving Discord. Store teams can review sales and handle support from the same bot.

[Set up the bot](docs/setup.md) · [Browse 20 commands](docs/commands.md) · [Run the source](docs/development.md)

![Illustration of the persistent Discord panel and the private claim form](docs/claim.svg)

### Post once, claim any time

1. **Staff** run `/claim-invoice publish:true` in a customer access channel. The bot posts a branded message with a **Claim role** button.
2. **Customers** select the button or run `/claim-invoice` anywhere commands are allowed. They paste their order ID into a private form.
3. **Paysum** checks the store, payment and linked Discord account, then applies the configured roles. Customers who already have access get a private confirmation.

The message survives restarts. No collectors or per-message timers are required. Delete the post to remove that entry point.

### Everyday shortcuts

| Goal | Command |
| --- | --- |
| Find a product by part of its name | `/find-product name:presets` |
| Recover a missing role | `/claim-invoice` |
| Check a personal order | `/order-status invoice-id:…` |
| Request help with a purchase | `/support` |
| See the latest five store orders | `/recent-orders` |
| Compare payment methods over 30 days | `/payment-methods` |
| See commands available to your account | `/help` |

### Try the panel locally

With Go installed, run `go run . preview` to print the actual Discord message payload without a token or database. Run `go test ./...` for the local gateway and interaction tests.

Most merchants should use the hosted bot in [Paysum](https://dashboard.paysum.io). This repository includes the command handlers and a single-server gateway for developers with a compatible PostgreSQL backend. The hosted control plane, database and credential management are separate.
