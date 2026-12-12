# Command reference

Replies are private by default. Claim panels and configured event feeds post to channels. Square brackets indicate optional fields.

| Everyone | What happens |
| --- | --- |
| `/new-products` | See the latest additions to the store. |
| `/category name: category` | Browse a category by name. |
| `/categories` | Browse product categories and counts. |
| `/my-spending` | Your linked purchases by currency. |
| `/receipt invoice-id: ID` | View your linked receipt and payment details. |
| `/claim-invoice [publish]` | Opens the private claim form. Only Manage Server can set publish to true. |
| `/redeem value` | Restores eligible roles directly from a linked invoice ID. |
| `/purchases` | Lists up to five recent linked purchases. |
| `/order-status invoice-id` | Checks the status of your linked order. |
| `/verify` | Checks customer verification. |
| `/support invoice-id subject message` | Opens a support ticket for a linked order. Follow up in your customer account. |
| `/store-info` | Shows store name, currency and availability. |
| `/products` | Lists up to ten active products with IDs and prices. |
| `/find-product name` | Finds products by partial name. |
| `/product product-id` | Shows the name and price of one product. |
| `/stock product-id` | Checks public stock when visible. |
| `/help` | Lists enabled commands for your permission level. |

| Manage Server | What happens |
| --- | --- |
| `/sold-out` | Find tracked products with zero stock. |
| `/low-stock` | Find the lowest tracked product counts below ten. |
| `/average-order` | Average paid invoice by currency over 30 days. |
| `/daily-sales` | Daily paid totals for the last seven UTC dates. |
| `/order-summary` | Compare order statuses over 30 days. |
| `/refunds` | See recent refunded invoices. |
| `/pending-orders` | Review the most recent pending payments. |
| `/invoice invoice-id: ID` | Inspect a store invoice privately. |
| `/sales [days]` | Shows completed sales by currency over 1–365 days. Defaults to seven. |
| `/revenue [period]` | Shows totals for today, week, month or all time. |
| `/top-products [limit]` | Ranks products by units sold, up to ten. |
| `/recent-orders` | Lists the latest five non-test orders and statuses. |
| `/payment-methods` | Counts completed orders per payment method over 30 days. |
| `/lookup query value` | Checks an invoice ID or counts orders by customer email. |

| Administrator | What happens |
| --- | --- |
| `/events-status` | Check the destination, backlog and failed posts. |
| `/events-off` | Stop event delivery and clear pending posts. |
| `/events mode: sales, orders or all` | Send new events to this private staff channel. |
| `/setup api-key role` | Validates an active store key, saves the role and enables automatic roles. Prefer the dashboard when managing secrets. |
| `/refund invoice-id` | Opens the invoice in Paysum for review. No funds move in Discord. |
