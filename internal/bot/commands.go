package bot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5"
)

func command(name, description string, permissions int64, options ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommand {
	definition := &discordgo.ApplicationCommand{Name: name, Description: description, Options: options}
	if permissions != 0 {
		definition.DefaultMemberPermissions = &permissions
	}
	return definition
}

func option(name, description string, kind discordgo.ApplicationCommandOptionType, required bool) *discordgo.ApplicationCommandOption {
	return &discordgo.ApplicationCommandOption{Name: name, Description: description, Type: kind, Required: required}
}

func textOption(name, description string, required bool) *discordgo.ApplicationCommandOption {
	return option(name, description, discordgo.ApplicationCommandOptionString, required)
}

const (
	manageStore = discordgo.PermissionManageServer
	admin       = discordgo.PermissionAdministrator
)

func commands() []*discordgo.ApplicationCommand {
	lookup := textOption("query", "What to look up", true)
	lookup.Choices = []*discordgo.ApplicationCommandOptionChoice{
		{Name: "Invoice", Value: "invoice"}, {Name: "Customer", Value: "customer"},
	}
	period := textOption("period", "Revenue period", false)
	for _, value := range []string{"today", "week", "month", "all"} {
		period.Choices = append(period.Choices, &discordgo.ApplicationCommandOptionChoice{Name: value, Value: value})
	}
	return append([]*discordgo.ApplicationCommand{
		command("store-info", "Show the connected store", 0),
		command("products", "List active store products", 0),
		command("product", "Show a store product", 0, textOption("product-id", "Product ID", true)),
		command("stock", "Check public product stock", 0, textOption("product-id", "Product ID", true)),
		command("sales", "Show paid sales by currency", manageStore, option("days", "Days to include (1 to 365)", discordgo.ApplicationCommandOptionInteger, false)),
		command("revenue", "Show paid revenue by currency", manageStore, period),
		command("top-products", "Show the products with the most completed sales", manageStore, option("limit", "Number of products (1 to 10)", discordgo.ApplicationCommandOptionInteger, false)),
		command("lookup", "Look up a store invoice or customer", manageStore, lookup, textOption("value", "Invoice ID or customer email", true)),
		command("redeem", "Restore Discord access for your linked purchase", 0, textOption("value", "Invoice ID", true)),
		command("purchases", "View your linked Paysum purchases", 0),
		command("verify", "Check your Paysum customer verification", 0),
		command("support", "Open a support ticket for a purchase linked to Discord", 0,
			textOption("invoice-id", "Invoice ID", true), textOption("subject", "Short subject", true),
			textOption("message", "Describe the issue", true)),
		command("setup", "Connect a customer role to the store", admin, textOption("api-key", "An active API key for this store", true), option("role", "Customer role", discordgo.ApplicationCommandOptionRole, true)),
		command("refund", "Open the Paysum dashboard to refund an invoice", admin, textOption("invoice-id", "Invoice ID", true)),
		command("claim-invoice", "Claim your purchase privately or post a reusable panel (Manage Server)", 0, option("publish", "Post a claim panel in this channel (Manage Server)", discordgo.ApplicationCommandOptionBoolean, false)),
		command("order-status", "Check your linked order privately", 0, textOption("invoice-id", "ID from your order receipt", true)),
		command("find-product", "Search the store by name", 0, textOption("name", "Part of the product name", true)),
		command("payment-methods", "Compare completed orders by payment method for the last 30 days", manageStore),
		command("recent-orders", "View the last five store orders privately", manageStore),
		command("help", "List commands available to you", 0),
	}, commerceCommands()...)
}

type commandOptions map[string]*discordgo.ApplicationCommandInteractionDataOption

func (o commandOptions) text(name string) string {
	if opt := o[name]; opt != nil {
		value, _ := opt.Value.(string)
		return strings.TrimSpace(value)
	}
	return ""
}

func (o commandOptions) number(name string, fallback, min, max int) int {
	if opt := o[name]; opt != nil && opt.Type == discordgo.ApplicationCommandOptionInteger {
		return clamp(int(opt.IntValue()), min, max)
	}
	return fallback
}

func clamp(value, min, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func hasPermission(member *discordgo.Member, permission int64) bool {
	return member.Permissions&admin != 0 || member.Permissions&permission == permission
}

func commandEnabled(name string, config botConfig) bool {
	if name == "redeem" || name == "claim-invoice" {
		return claimsEnabled(config)
	}
	return config.Config[name] != false
}

func commandAvailable(definition *discordgo.ApplicationCommand, config botConfig, member *discordgo.Member) bool {
	return commandEnabled(definition.Name, config) && (definition.DefaultMemberPermissions == nil || hasPermission(member, *definition.DefaultMemberPermissions))
}

func (m *Manager) dispatch(s *discordgo.Session, event *discordgo.InteractionCreate, config botConfig) {
	i := event.Interaction
	if i == nil || i.Member == nil ||
		i.Member.User == nil || i.GuildID == "" || i.GuildID != config.GuildID {
		return
	}
	if m.claimInteraction(s, i, config) {
		return
	}
	if i.Type == discordgo.InteractionMessageComponent {
		m.handleSupportButton(s, i)
		return
	}
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	var definition *discordgo.ApplicationCommand
	for _, candidate := range commands() {
		if candidate.Name == data.Name {
			definition = candidate
			break
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 13*time.Second)
	defer cancel()
	if definition == nil || !commandAvailable(definition, config, i.Member) {
		_ = s.InteractionRespond(i, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseChannelMessageWithSource,
			Data: &discordgo.InteractionResponseData{
				Content: "This command is unavailable for your account.",
				Flags:   discordgo.MessageFlagsEphemeral,
			},
		}, discordgo.WithContext(ctx))
		return
	}
	if err := s.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
	}, discordgo.WithContext(ctx)); err != nil {
		return
	}
	values := make(commandOptions, len(data.Options))
	for _, opt := range data.Options {
		values[opt.Name] = opt
	}

	content, err := m.runCommand(ctx, s, i, config, data.Name, values)
	if err != nil {
		slog.Warn("Discord command failed", "command", data.Name, "bot", config.ID)
		content = "Could not complete this command. Try again or open the Paysum dashboard."
	}
	// Command arguments can include an API key, invoice identifier or customer email.
	if _, logErr := m.pool.Exec(ctx, `insert into discord_bot_logs
		(bot_id, command, user_id, guild_id, success) values ($1,$2,$3,$4,$5)`,
		config.ID, data.Name, i.Member.User.ID, i.GuildID, err == nil); logErr != nil {
		slog.Warn("Discord command audit write failed", "bot", config.ID)
	}
	sendCtx, sendCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer sendCancel()
	_, _ = s.InteractionResponseEdit(i, &discordgo.WebhookEdit{
		Embeds: replyCards(data.Name, content, err != nil), AllowedMentions: &discordgo.MessageAllowedMentions{},
	}, discordgo.WithContext(sendCtx))
}

func discordContent(content string) string {
	if utf8.RuneCountInString(content) <= 1900 {
		return content
	}
	return string([]rune(content)[:1899]) + "…"
}

func (m *Manager) runCommand(ctx context.Context, s *discordgo.Session, i *discordgo.Interaction, config botConfig, name string, options commandOptions) (string, error) {
	switch name {
	case "events", "events-status", "events-off":
		return m.feedCommand(ctx, s, i, config, name, options.text("mode"))
	case "help":
		var lines []string
		var staff []string
		for _, d := range commands() {
			if commandAvailable(d, config, i.Member) {
				line := "`/" + d.Name + "`"
				if d.DefaultMemberPermissions != nil {
					staff = append(staff, line)
				} else {
					lines = append(lines, line)
				}
			}
		}
		if len(staff) > 0 {
			lines = append(lines, "\n**Store team**")
			lines = append(lines, staff...)
		}
		return "**Shopping & support**\n" + strings.Join(lines, "  "), nil
	case "claim-invoice":
		return m.publishPanel(ctx, s, i, config)
	case "order-status", "recent-orders", "payment-methods":
		return m.report(ctx, config.StoreID, i.Member.User.ID, name, options.text("invoice-id"))
	case "find-product":
		return m.productCommand(ctx, config.StoreID, name, options.text("name"))
	case "store-info":
		var name, currency string
		var published bool
		err := m.pool.QueryRow(ctx, `select name, currency_code, coalesce(is_published and suspended_at is null,false)
			from stores where id=$1`, config.StoreID).Scan(&name, &currency, &published)
		if err != nil {
			return "", err
		}
		state := "unavailable"
		if published {
			state = "published"
		}
		return fmt.Sprintf("%s · %s · %s", name, currency, state), nil
	case "products", "product", "stock":
		return m.productCommand(ctx, config.StoreID, name, options.text("product-id"))
	case "sales", "revenue":
		return m.salesCommand(ctx, config.StoreID, name, options)
	case "top-products":
		return m.topProducts(ctx, config.StoreID, options.number("limit", 5, 1, 10))
	case "lookup":
		return m.lookup(ctx, config.StoreID, options.text("query"), options.text("value"))
	case "purchases":
		return m.purchases(ctx, config.StoreID, i.Member.User.ID)
	case "verify":
		return m.verifyCustomer(ctx, config.StoreID, i.Member.User.ID)
	case "redeem":
		return m.claim(ctx, s, i, config, options.text("value"))
	case "support":
		return m.openSupport(ctx, config.StoreID, i.Member.User.ID, options)
	case "setup":
		roleID := options.text("role")
		return m.configureRole(ctx, s, i, config, options.text("api-key"), roleID)
	case "invoice", "receipt", "my-spending", "category", "categories", "new-products", "pending-orders", "refunds", "order-summary", "daily-sales", "average-order", "low-stock", "sold-out":
		return m.commerceReport(ctx, config, i.Member.User.ID, name, options)
	case "refund":
		return "[Review this invoice in Paysum](https://dashboard.paysum.io/orders/" + url.PathEscape(options.text("invoice-id")) + ") before issuing a refund.", nil
	default:
		return "Use `/help` for current commands.", nil
	}
}

func (m *Manager) stockCommand(ctx context.Context, storeID, productID string) (string, error) {
	var name string
	var hidden bool
	var available *int
	// Keep the storefront's available-key count and inline fallback. No key contents leave SQL.
	err := m.pool.QueryRow(ctx, `select coalesce(nullif(p.name,''),p.title),
  coalesce(p.hide_variant_stock,false) or coalesce(n.config->'storefront'->>'hide_stock_count',to_jsonb(s)->>'hide_stock_count','false')='true',
  case when p.use_product_keys then coalesce(nullif((
   select count(*) from product_keys k where k.product_id=p.id and not k.is_used
   and k.order_id is null and k.transaction_id is null),0),cardinality(p.digital_keys),0)
  when p.limited_stock then coalesce(p.stock,0) end
  from products p join stores s on s.id=p.store_id
  left join notification_settings n on n.store_id=p.store_id
  where p.store_id=$1 and p.id::text=$2 and p.is_active`, storeID, productID).Scan(&name, &hidden, &available)
	if errors.Is(err, pgx.ErrNoRows) {
		return "No active products found.", nil
	}
	if err != nil {
		return "", err
	}
	if hidden {
		return name + " · Stock is hidden", nil
	}
	if available == nil {
		return name + " · Unlimited stock", nil
	}
	return fmt.Sprintf("%s · %d in stock", name, *available), nil
}

func (m *Manager) productCommand(ctx context.Context, storeID, commandName, productID string) (string, error) {
	if commandName != "products" && productID == "" {
		return "Enter a product ID.", nil
	}
	if commandName == "stock" {
		return m.stockCommand(ctx, storeID, productID)
	}
	rows, err := m.pool.Query(ctx, `select p.id::text,coalesce(nullif(p.name,''),p.title),p.price::text,s.currency_code
		from products p join stores s on s.id=p.store_id
		where p.store_id=$1 and p.is_active and ($2='' or p.id::text=$2 or ($3 and strpos(lower(coalesce(nullif(p.name,''),p.title)),lower($2))>0))
		order by p.position,p.id limit 10`, storeID, productID, commandName == "find-product")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var id, name, price, currency string
		if err := rows.Scan(&id, &name, &price, &currency); err != nil {
			return "", err
		}
		value := fmt.Sprintf("**%s** · %s %s\n`%s`", name, price, currency, id)
		results = append(results, value)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "No active products found.", nil
	}
	return strings.Join(results, "\n"), nil
}

func (m *Manager) salesCommand(ctx context.Context, storeID, commandName string, options commandOptions) (string, error) {
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -options.number("days", 7, 1, 365))
	if commandName == "revenue" {
		switch options.text("period") {
		case "today":
			since = now.Truncate(24 * time.Hour)
		case "month":
			since = now.AddDate(0, -1, 0)
		case "all":
			since = time.Unix(0, 0)
		}
	}
	rows, err := m.pool.Query(ctx, `select coalesce(nullif(currency,''),'USD'),count(distinct order_id),
		coalesce(sum(amount),0)::text from transactions
		where store_id=$1 and created_at >= $2 and order_id is not null
		and is_test is not true and status='completed' and coalesce(payment_status,'completed')='completed'
		group by 1 order by 1`, storeID, since)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var currency, amount string
		var orders int64
		if err := rows.Scan(&currency, &orders, &amount); err != nil {
			return "", err
		}
		results = append(results, fmt.Sprintf("%d orders · %s %s", orders, amount, currency))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "No completed sales for this period.", nil
	}
	return "Completed sales\n" + strings.Join(results, "\n"), nil
}

func (m *Manager) topProducts(ctx context.Context, storeID string, limit int) (string, error) {
	rows, err := m.pool.Query(ctx, `select coalesce(nullif(p.name,''),p.title),sum(coalesce(t.quantity,1))
		from products p join transactions t on t.item_id=p.id::text and t.store_id=p.store_id
		where p.store_id=$1 and t.is_test is not true and t.status='completed' and coalesce(t.payment_status,'completed')='completed'
		group by p.id,p.name,p.title order by 2 desc, p.id limit $2`, storeID, limit)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var name string
		var quantity int64
		if err := rows.Scan(&name, &quantity); err != nil {
			return "", err
		}
		results = append(results, fmt.Sprintf("%s · %d sold", name, quantity))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "No completed product sales.", nil
	}
	return strings.Join(results, "\n"), nil
}

func (m *Manager) lookup(ctx context.Context, storeID, kind, value string) (string, error) {
	if value == "" || len(value) > 320 {
		return "Enter a valid invoice ID or customer email.", nil
	}
	if kind == "customer" {
		var count int64
		err := m.pool.QueryRow(ctx, `select count(distinct order_id) from transactions
			where store_id=$1 and lower(customer_email)=lower($2)`, storeID, value).Scan(&count)
		if err != nil {
			return "", err
		}
		if count == 0 {
			return "No matching customer orders.", nil
		}
		return fmt.Sprintf("Matching customer: %s · %d orders", value, count), nil
	}
	var count int64
	var states string
	err := m.pool.QueryRow(ctx, `select count(*),coalesce(string_agg(distinct coalesce(status,'unknown'),', '),'')
		from transactions where store_id=$1 and order_id=$2`, storeID, value).Scan(&count, &states)
	if err != nil {
		return "", err
	}
	if count == 0 {
		return "Invoice not found for this store.", nil
	}
	return fmt.Sprintf("Invoice %s · %d lines · %s", value, count, states), nil
}

func (m *Manager) purchases(ctx context.Context, storeID, userID string) (string, error) {
	rows, err := m.pool.Query(ctx, `select order_id,coalesce(nullif(currency,''),'USD'),
		coalesce(sum(amount),0)::text,coalesce(string_agg(distinct coalesce(status,'unknown'),', '),'')
		from transactions where store_id=$1 and order_id is not null
		group by order_id, currency
		having bool_or(discord_user_id=$2) and bool_and(discord_user_id is null or discord_user_id=$2)
		order by max(created_at) desc nulls last limit 5`, storeID, userID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var id, currency, amount, status string
		if err := rows.Scan(&id, &currency, &amount, &status); err != nil {
			return "", err
		}
		results = append(results, fmt.Sprintf("%s · %s %s · %s", id, amount, currency, status))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "No linked purchases. Sign in to your Paysum customer account to link a purchase.", nil
	}
	return strings.Join(results, "\n"), nil
}

func (m *Manager) verifyCustomer(ctx context.Context, storeID, userID string) (string, error) {
	var verified bool
	err := m.pool.QueryRow(ctx, `select exists(select 1 from discord_customer_links
		where store_id=$1 and discord_user_id=$2 and verified) or exists(select 1 from transactions
		where store_id=$1 and discord_user_id=$2 and status='completed'
		and coalesce(payment_status,'completed')='completed')`, storeID, userID).Scan(&verified)
	if err != nil {
		return "", err
	}
	if verified {
		return "Your Discord account is linked to this store.", nil
	}
	return "Link Discord from a completed purchase in your Paysum customer account.", nil
}

func canManageRole(roles []*discordgo.Role, member *discordgo.Member, ownerID, roleID string) bool {
	var target *discordgo.Role
	for _, role := range roles {
		if role.ID == roleID {
			target = role
			break
		}
	}
	if target == nil || target.Managed || target.ID == member.GuildID || target.Permissions&admin != 0 {
		return false
	}
	if member.User.ID == ownerID {
		return true
	}
	for _, role := range roles {
		for _, held := range member.Roles {
			if role.ID == held && roleAbove(role, target) {
				return true
			}
		}
	}
	return false
}

func (m *Manager) configureRole(ctx context.Context, s *discordgo.Session, i *discordgo.Interaction, config botConfig, apiKey, roleID string) (string, error) {
	if apiKey == "" || len(apiKey) > 160 || !commandSnowflake(roleID) {
		return "Enter a valid store API key and a customer role.", nil
	}
	digest := sha256.Sum256([]byte(apiKey))
	var keyID string
	if err := m.pool.QueryRow(ctx, `select id::text from api_keys where key_hash=$1 and store_id=$2
		and is_active and (expires_at is null or expires_at>now())`, hex.EncodeToString(digest[:]), config.StoreID).Scan(&keyID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "This API key is inactive or belongs to another store.", nil
		}
		return "", err
	}
	guild, err := s.Guild(i.GuildID, discordgo.WithContext(ctx))
	if err != nil {
		return "", err
	}
	if !canManageRole(guild.Roles, i.Member, guild.OwnerID, roleID) || roleID == guild.ID {
		return "Choose a non-managed, non-administrator role below your highest role.", nil
	}
	for _, role := range guild.Roles {
		if role.ID != roleID {
			continue
		}
		_, err = m.pool.Exec(ctx, `update discord_bots set api_key_id=$1,customer_role_id=$2,
			customer_role_name=$3,auto_role=true,updated_at=now() where id=$4 and store_id=$5 and guild_id=$6`,
			keyID, role.ID, role.Name, config.ID, config.StoreID, config.GuildID)
		if err != nil {
			return "", err
		}
		return "The customer role has been saved.", nil
	}
	return "Role not found.", nil
}
