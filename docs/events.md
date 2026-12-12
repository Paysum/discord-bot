# Deliver events through the bot

An administrator chooses one destination per bot. Use a guild text channel with **View Channel** explicitly denied to **@everyone**. Check role and member overrides yourself. Allow the bot to view the channel, send messages and embed links.

| Command | Delivery |
| --- | --- |
| `/events mode:sales` | Completed orders |
| `/events mode:orders` | Created, completed, shipped and refunded orders |
| `/events mode:all` | Order events plus new products, customers and reviews when emitted by the store |
| `/events-status` | Destination, scope, pending and failed counts |
| `/events-off` | Remove the feed and its pending queue |

Changing channels starts a new subscription. Posts already sent stay in the old channel. An in-flight request can finish after a change. The bot rechecks the channel and guild before each delivery. If delivery fails, verify channel permissions and inspect the queue. Workers try up to five times and expire queued messages after one day while active.

## Standalone integration

Apply [the migration](../migrations/20261212163000_discord_event_feed.sql) once to a compatible Paysum database. The bot reads and sends queued messages. Your backend must produce them. A Discord token alone cannot supply order activity.

For each real store event, select feeds by store ID. Filter by mode before enqueueing. Use the feed's exact `updated_at` timestamp as the revision. The following parameterized example queues a completed sale for an active subscription. Bind the store ID and a server-generated Discord message object.

```sql
insert into discord_event_queue (bot_id, revision, event_type, message)
select bot_id, updated_at, 'order.completed', $2::jsonb
from discord_event_feeds
where store_id = $1 and mode in ('sales', 'orders', 'all');
```

Use a trusted producer. Exclude test orders, secrets, customer contact details, full order IDs and delivery credentials. Send Discord Components V2 with flag 32768 for order cards or a standard embed for other events. The worker disables mentions. Never grant queue writes to shoppers or browser clients.
