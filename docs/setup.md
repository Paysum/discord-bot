# Connect a store

1. In the [Discord Developer Portal](https://discord.com/developers/applications), create a dedicated application with a bot. Install it in your server with the bot and applications.commands scopes.
2. Give the bot View Channel, Send Messages, Embed Links and Manage Roles. Put its highest role above every customer role it grants. Use ordinary customer roles without staff permissions.
3. In the [Paysum dashboard](https://dashboard.paysum.io), open Discord, add your bot and select the server. Enter the token only in the dashboard. Enable automatic roles, choose the customer role and save.
4. In the desired channel, run `/claim-invoice` with **publish** set to **true**. You need Manage Server. Pin the message if helpful.
5. Check the button with a linked account and a completed purchase. Only the person submitting sees the result.

## If something goes wrong

- **No commands** — Check that the bot is active, installed in the selected server and allowed to use application commands. If the stored token is invalid, update it in the dashboard and restart the bot.
- **No panel** — Check Manage Server for the publisher and Send Messages and Embed Links for the bot.
- **Unable to verify** — Use the full order ID from the receipt. Check payment and link the Discord account in the store customer account. Test orders, simulations and refunded orders do not qualify.
- **No role** — Check automatic roles, customer and product role settings, and Discord role hierarchy. An already assigned role is left in place.
- **Retiring a panel** — Delete its message. Disable claims in the dashboard to stop all panels and the redeem shortcut. Keep the same bot connection for old buttons to work.

Keep order IDs, emails, tokens and API keys out of channel messages and public issues.
