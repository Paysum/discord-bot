package bot

import (
	"context"
	"github.com/bwmarrin/discordgo"
	"strings"
)

func commerceCommands() []*discordgo.ApplicationCommand {
	mode := textOption("mode", "Which events to send here", true)
	for _, v := range []string{"sales", "orders", "all"} {
		mode.Choices = append(mode.Choices, &discordgo.ApplicationCommandOptionChoice{Name: v, Value: v})
	}
	return []*discordgo.ApplicationCommand{
		command("events", "Send new events to this private staff channel", admin, mode),
		command("events-off", "Stop event delivery and clear pending posts", admin),
		command("events-status", "Check the destination, backlog and failed posts", admin),
		command("invoice", "Inspect a store invoice privately", manageStore, textOption("invoice-id", "Full order ID", true)),
		command("receipt", "View your linked receipt and payment details", 0, textOption("invoice-id", "Full order ID", true)),
		command("my-spending", "Your linked purchases by currency", 0),
		command("categories", "Browse product categories and counts", 0),
		command("category", "Browse a category by name", 0, textOption("name", "Exact category name", true)),
		command("new-products", "See the latest additions to the store", 0),
		command("pending-orders", "Review the most recent pending payments", manageStore),
		command("refunds", "See recent refunded invoices", manageStore),
		command("order-summary", "Compare order statuses over 30 days", manageStore),
		command("daily-sales", "Daily paid totals for the last seven UTC dates", manageStore),
		command("average-order", "Average paid invoice by currency over 30 days", manageStore),
		command("low-stock", "Find the lowest tracked product counts below ten", manageStore),
		command("sold-out", "Find tracked products with zero stock", manageStore),
	}
}

func (m *Manager) commerceReport(ctx context.Context, c botConfig, user, name string, o commandOptions) (string, error) {
	args := []any{c.StoreID}
	const orders = ` from transactions where store_id=$1 and is_test is not true and is_simulated is not true and order_id is not null `
	const paid = orders + ` and status='completed' and coalesce(payment_status,status)='completed' `
	const catalog = ` from products where store_id=$1 and is_active `
	const product = `select coalesce(nullif(name,''),title,'Product'),id::text`
	var sql string
	switch name {
	case "receipt", "invoice":
		args = append(args, o.text("invoice-id"), user, name == "invoice")
		sql = `with lines as (select * ` + orders + ` and order_id=$2)
  select field,detail from (
   select 1 n,'Invoice' field,order_id detail from lines group by order_id
   union all select 2,'Status',string_agg(distinct coalesce(status,'unknown'),', ') from lines
   union all select 3,'Payment',string_agg(distinct coalesce(payment_method,'unknown')||' · '||coalesce(payment_status,status,'unknown'),', ') from lines
   union all select 4,'Date',to_char(min(created_at) at time zone 'UTC','YYYY-MM-DD HH24:MI UTC') from lines
   union all select 5,'Total',sum(amount)::text||' '||currency from lines group by currency
   union all select 6,coalesce(item_name,'Item'),'× '||coalesce(quantity,1)::text from lines
  ) t where detail is not null and ($4::boolean or (select bool_and(discord_user_id::text is not distinct from $3) from lines)) order by n limit 18`
	case "my-spending":
		args = append(args, user)
		sql = `select coalesce(currency,'—'),sum(amount)::text||' · '||count(distinct order_id)||' orders'` + paid + ` and discord_user_id::text=$2 group by currency`
	case "categories":
		sql = `select category,count(*)::text` + catalog + ` and nullif(category,'') is not null group by category order by count(*) desc limit 15`
	case "category":
		args = append(args, o.text("name"))
		sql = product + catalog + ` and lower(category)=lower($2) order by position limit 10`
	case "new-products":
		sql = product + catalog + ` order by created_at desc limit 10`
	case "pending-orders", "refunds":
		status := "pending"
		if name == "refunds" {
			status = "refunded"
		}
		args = append(args, status)
		sql = `select order_id,to_char(max(created_at) at time zone 'UTC','YYYY-MM-DD HH24:MI UTC')` + orders + ` and (status=$2 or payment_status=$2) group by order_id order by max(created_at) desc limit 10`
	case "order-summary":
		sql = `select coalesce(status,'unknown'),count(distinct order_id)::text` + orders + ` and created_at>=now()-interval '30 days' group by status order by count(distinct order_id) desc`
	case "daily-sales":
		sql = `select (created_at at time zone 'UTC')::date::text,sum(amount)::text||' '||coalesce(currency,'—')` + paid + ` and (created_at at time zone 'UTC')::date>=(now() at time zone 'UTC')::date-6 group by 1,currency order by 1 desc limit 21`
	case "average-order":
		sql = `select coalesce(currency,'—'),round(avg(total),2)::text from (select order_id,currency,sum(amount) total` + paid + ` and created_at>=now()-interval '30 days' group by order_id,currency) t group by currency`
	case "low-stock", "sold-out":
		sql = `select coalesce(name,title,'Product'),stock::text` + catalog + ` and limited_stock and not coalesce(use_product_keys,false) and coalesce(variants::text,'[]') in ('[]','null') `
		if name == "sold-out" {
			sql += " and stock<=0"
		} else {
			sql += " and stock between 1 and 9"
		}
		sql += " order by stock,id limit 15"
	default:
		return "Use /help to browse commands.", nil
	}
	lines, err := m.reportLines(ctx, sql, args, func(label, value string) string {
		return "**" + safeField(label) + "**\n`" + safeField(value) + "`"
	})
	if err != nil {
		return "", err
	}
	if len(lines) == 0 {
		if name == "receipt" || name == "invoice" {
			return "Invoice unavailable. Check the full order ID and the Discord account linked to the purchase.", nil
		}
		return "No matching records for this store.", nil
	}
	return strings.Join(lines, "\n\n"), nil
}
func safeField(value string) string {
	return strings.NewReplacer("`", "ʼ", "\n", " ", "\r", " ", "*", "∗", "@", "＠", "[", "［", "]", "］").Replace(value)
}

func (m *Manager) reportLines(ctx context.Context, query string, args []any, format func(string, string) string) ([]string, error) {
	rows, err := m.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var label, value string
		if err := rows.Scan(&label, &value); err != nil {
			return nil, err
		}
		lines = append(lines, format(label, value))
	}
	return lines, rows.Err()
}
