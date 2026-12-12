package main

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5"
)

func (m *Manager) openSupport(ctx context.Context, storeID, userID string, options commandOptions) (string, error) {
	orderID, subject, body := options.text("invoice-id"), options.text("subject"), options.text("message")
	if orderID == "" || len(orderID) > 200 || subject == "" || utf8.RuneCountInString(subject) > 120 ||
		body == "" || utf8.RuneCountInString(body) > 4000 {
		return "Enter an invoice ID, a subject of up to 120 characters, and a message.", nil
	}
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var email string
	err = tx.QueryRow(ctx, `select min(lower(nullif(customer_email,''))) from transactions
		where store_id=$1 and order_id=$2
		having bool_and(discord_user_id is not distinct from $3)
		and count(distinct lower(nullif(customer_email,'')))=1`, storeID, orderID, userID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "Sign in to your Paysum customer account and link Discord to this purchase before opening a ticket.", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "discord-support:"+storeID+":"+email); err != nil {
		return "", err
	}
	var open bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from support_tickets
		where store_id=$1 and customer_email=$2 and order_id=$3 and status='open')`,
		storeID, email, orderID).Scan(&open); err != nil {
		return "", err
	}
	if open {
		return "There is already an open support ticket for this invoice. Reply in your Paysum customer account.", nil
	}
	var ticket *string
	if err := tx.QueryRow(ctx, `select open_support_ticket($1,$2,$3,$4,$5)::text`,
		storeID, email, orderID, subject, body).Scan(&ticket); err != nil {
		return "", err
	}
	if ticket == nil {
		return "This invoice changed. Open support from your Paysum customer account.", nil
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return fmt.Sprintf("Support ticket %s was opened. Replies are available in your Paysum customer account.", *ticket), nil
}

func (m *Manager) handleSupportButton(s *discordgo.Session, i *discordgo.Interaction) {
	var message string
	switch i.MessageComponentData().CustomID {
	case "create_ticket":
		message = "Use `/support` with a purchase linked to this Discord account."
	case "ticket_close", "ticket_claim":
		message = "Manage Paysum support tickets from the Paysum dashboard."
	default:
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = s.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: message, Flags: discordgo.MessageFlagsEphemeral},
	}, discordgo.WithContext(ctx))
}
