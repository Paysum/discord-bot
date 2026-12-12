package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/bwmarrin/discordgo"
	"strings"
	"time"
)

const claimButton = "paysum:claim:v1:"
const claimForm = "paysum:invoice:v1:"
const blue = 0x326bff

func replyCards(name, body string, failed bool) *[]*discordgo.MessageEmbed {
	title := strings.ReplaceAll(name, "-", " ")
	title = strings.ToUpper(title[:1]) + title[1:]
	color := blue
	if failed {
		color = 0xdb573d
	}
	return &[]*discordgo.MessageEmbed{{Title: title, Description: discordContent(body), Color: color, Footer: &discordgo.MessageEmbedFooter{Text: "Paysum  •  Only visible to you"}}}
}

func panel(store, id string) *discordgo.MessageSend {
	return &discordgo.MessageSend{
		AllowedMentions: &discordgo.MessageAllowedMentions{},
		Embeds: []*discordgo.MessageEmbed{{Color: blue, Author: &discordgo.MessageEmbedAuthor{Name: store}, Title: "Claim your customer role",
			Description: "Already purchased? Get access with the Discord account linked to your order.",
			Fields:      []*discordgo.MessageEmbedField{{Name: "1   Find your receipt", Value: "Copy the full order ID from your confirmation email."}, {Name: "2   Verify privately", Value: "Select **Claim role** and paste the ID into the private form. Never post it in chat."}},
			Footer:      &discordgo.MessageEmbedFooter{Text: "Paysum  •  Completed purchases only"}}},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{CustomID: claimButton + id, Label: "Claim role", Style: discordgo.PrimaryButton, Emoji: &discordgo.ComponentEmoji{Name: "🔑"}},
		}}}}
}

func (m *Manager) publishPanel(ctx context.Context, s *discordgo.Session, i *discordgo.Interaction, c botConfig) (string, error) {
	if !hasPermission(i.Member, manageStore) {
		return "Only members with Manage Server can publish a panel. Run `/claim-invoice` without publish to claim privately.", nil
	}
	var name, logo string
	var enabled bool
	err := m.pool.QueryRow(ctx, `select s.name,coalesce(s.logo_url,''),coalesce(b.auto_role,false) from discord_bots b join stores s on s.id=b.store_id where b.id=$1 and b.store_id=$2 and b.guild_id=$3 and b.is_active`, c.ID, c.StoreID, c.GuildID).Scan(&name, &logo, &enabled)
	if err != nil {
		return "", err
	}
	if !enabled {
		return "Enable automatic roles in Paysum and configure a customer or product role first.", nil
	}
	card := panel(name, c.ID)
	if strings.HasPrefix(logo, "https://") && len(logo) < 1024 {
		card.Embeds[0].Author.IconURL = logo
	}
	msg, err := s.ChannelMessageSendComplex(i.ChannelID, card, discordgo.WithContext(ctx))
	if err != nil {
		return "Check Send Messages and Embed Links in this channel, then try again.", nil
	}
	return fmt.Sprintf("[View claim panel](https://discord.com/channels/%s/%s/%s) · Delete the message to remove it.", i.GuildID, i.ChannelID, msg.ID), nil
}

func claimModal(id string) *discordgo.InteractionResponse {
	return &discordgo.InteractionResponse{Type: discordgo.InteractionResponseModal, Data: &discordgo.InteractionResponseData{Title: "Claim your customer role", CustomID: claimForm + id, Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		discordgo.TextInput{CustomID: "invoice", Label: "Paysum order ID", Placeholder: "Paste the full ID from your receipt", Style: discordgo.TextInputShort, Required: true, MaxLength: 200},
	}}}}}
}
func invoiceInput(data discordgo.ModalSubmitInteractionData) string {
	for _, part := range data.Components {
		row, ok := part.(*discordgo.ActionsRow)
		if !ok {
			continue
		}
		for _, child := range row.Components {
			if input, ok := child.(*discordgo.TextInput); ok && input.CustomID == "invoice" {
				return strings.TrimSpace(input.Value)
			}
		}
	}
	return ""
}
func claimsEnabled(c botConfig) bool {
	return c.Config["claim-invoice"] != false && c.Config["redeem"] != false
}

func (m *Manager) claimInteraction(s *discordgo.Session, i *discordgo.Interaction, c botConfig) bool {
	var submit, publish bool
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		data := i.ApplicationCommandData()
		if data.Name != "claim-invoice" {
			return false
		}
		for _, o := range data.Options {
			if o.Name == "publish" && o.Value == true {
				publish = true
			}
		}
	case discordgo.InteractionMessageComponent:
		if i.MessageComponentData().CustomID != claimButton+c.ID {
			return false
		}
	case discordgo.InteractionModalSubmit:
		if i.ModalSubmitData().CustomID != claimForm+c.ID {
			return false
		}
		submit = true
	default:
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if !claimsEnabled(c) {
		_ = s.InteractionRespond(i, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral, Content: "Role claims are disabled. Contact store support."}}, discordgo.WithContext(ctx))
		return true
	}
	if publish {
		return false
	}
	if !submit {
		_ = s.InteractionRespond(i, claimModal(c.ID), discordgo.WithContext(ctx))
		return true
	}
	if s.InteractionRespond(i, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredChannelMessageWithSource, Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral}}, discordgo.WithContext(ctx)) != nil {
		return true
	}
	body, err := m.claim(ctx, s, i, c, invoiceInput(i.ModalSubmitData()))
	if err != nil {
		body = "Could not apply your role. Ask staff to check Manage Roles and the bot’s role position, then try again."
	}
	_, _ = s.InteractionResponseEdit(i, &discordgo.WebhookEdit{Embeds: replyCards("customer-access", body, err != nil), AllowedMentions: &discordgo.MessageAllowedMentions{}})
	return true
}

func (m *Manager) claim(ctx context.Context, s *discordgo.Session, i *discordgo.Interaction, c botConfig, id string) (string, error) {
	if id == "" || len(id) > 200 {
		return "Enter the full order ID from your receipt.", nil
	}
	user := i.Member.User.ID
	var valid bool
	var products, customer string
	var custom []byte
	err := m.pool.QueryRow(ctx, `select coalesce(bool_and(t.discord_user_id::text is not distinct from $3 and coalesce(t.status,'')='completed' and coalesce(t.payment_status,t.status,'')='completed' and t.is_test is not true and t.is_simulated is not true),false),
 coalesce(string_agg(distinct to_jsonb(p)->>'discord_role_id',','),'')
 from transactions t left join products p on p.store_id=t.store_id and p.id::text=t.item_id::text
 where t.store_id=$1 and t.order_id=$2`, c.StoreID, id, user).Scan(&valid, &products)
	if err != nil {
		return "", err
	}
	if !valid {
		return "We couldn’t verify this purchase. Check the ID and payment status, then link this Discord account in your store customer account and try again.", nil
	}
	err = m.pool.QueryRow(ctx, `select coalesce(customer_role_id::text,''),coalesce(to_jsonb(b)->'custom_roles','[]'::jsonb) from discord_bots b where id=$1 and store_id=$2 and guild_id=$3 and is_active and auto_role`, c.ID, c.StoreID, i.GuildID).Scan(&customer, &custom)
	if err != nil {
		return "Ask staff to enable automatic roles for this server.", nil
	}
	bot := purchaseRoleBot{GuildID: i.GuildID, CustomerRole: customer}
	if len(custom) > 0 && custom[0] == '[' {
		_ = json.Unmarshal(custom, &bot.CustomRoles)
	}
	roles := distinctPurchaseRoles(bot, strings.Split(products, ","))
	if len(roles) == 0 {
		return "No role is configured for this purchase. Contact store support.", nil
	}
	guild, err := s.Guild(i.GuildID, discordgo.WithContext(ctx))
	if err != nil {
		return "", err
	}
	var added int
	for _, id := range roles {
		if containsRole(i.Member, id) {
			continue
		}
		safe := false
		for _, r := range guild.Roles {
			if r.ID == id && !r.Managed && r.Permissions&admin == 0 {
				safe = true
			}
		}
		if !safe {
			return "A configured role is unavailable. Ask staff to review the role settings.", nil
		}
		if err := s.GuildMemberRoleAdd(i.GuildID, user, id, discordgo.WithContext(ctx)); err != nil {
			return "", err
		}
		added++
	}
	if added == 0 {
		return "You already have all roles for this purchase.", nil
	}
	return "Verified · Your customer access is ready. Check the server channel list for unlocked channels.", nil
}

func (m *Manager) report(ctx context.Context, store, user, name, id string) (string, error) {
	query := `select order_id::text, string_agg(distinct coalesce(status,'unknown'),', ') from transactions where store_id=$1 and order_id is not null and is_test is not true group by order_id order by max(created_at) desc limit 5`
	args := []any{store}
	switch name {
	case "order-status":
		query = `select coalesce(string_agg(distinct item_name,', '),'Purchase'),string_agg(distinct coalesce(status,'unknown'),', ') from transactions where store_id=$1 and order_id=$2 and is_test is not true group by order_id having bool_and(discord_user_id::text is not distinct from $3)`
		args = append(args, id, user)
	case "payment-methods":
		query = `select coalesce(payment_method,'Unknown'),count(distinct order_id)::text || ' orders' from transactions where store_id=$1 and created_at>=now()-interval '30 days' and status='completed' and coalesce(payment_status,status)='completed' and is_test is not true and order_id is not null group by payment_method order by count(distinct order_id) desc limit 15`
	}
	rows, err := m.pool.Query(ctx, query, args...)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return "", err
		}
		lines = append(lines, fmt.Sprintf("**%s**  ·  %s", key, value))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "No matching orders. For a personal order, check the ID and linked Discord account.", nil
	}
	return strings.Join(lines, "\n"), nil
}
