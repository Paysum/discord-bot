package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5"
)

func privateChannel(ch *discordgo.Channel, guild string) bool {
	if ch == nil || ch.GuildID != guild || ch.Type != discordgo.ChannelTypeGuildText {
		return false
	}
	for _, p := range ch.PermissionOverwrites {
		if p.ID == guild && p.Type == discordgo.PermissionOverwriteTypeRole {
			return p.Deny&discordgo.PermissionViewChannel != 0 && p.Allow&discordgo.PermissionViewChannel == 0
		}
	}
	return false
}

func (m *Manager) feedCommand(ctx context.Context, s *discordgo.Session, i *discordgo.Interaction, c botConfig, name, mode string) (string, error) {
	if name == "events-off" {
		_, err := m.pool.Exec(ctx, "delete from discord_event_feeds where bot_id=$1 and store_id=$2 and guild_id=$3", c.ID, c.StoreID, c.GuildID)
		return "Event feed stopped. Queued posts removed.", err
	}
	if name == "events-status" {
		var channel, scope string
		var pending, failed int
		err := m.pool.QueryRow(ctx, `select channel_id,mode,count(q.id) filter(where attempts<5), count(q.id) filter(where attempts>=5)
  from discord_event_feeds f left join discord_event_queue q on q.bot_id=f.bot_id and q.revision=f.updated_at
  where f.bot_id=$1 and f.store_id=$2 and f.guild_id=$3 group by channel_id,mode`, c.ID, c.StoreID, c.GuildID).Scan(&channel, &scope, &pending, &failed)
		if errors.Is(err, pgx.ErrNoRows) {
			return "No feed yet. Run /events in a private staff channel.", nil
		}
		return fmt.Sprintf("<#%s> · **%s**\n%d queued · %d failed in the last day", channel, scope, pending, failed), err
	}
	if mode != "orders" && mode != "sales" && mode != "all" {
		return "Choose sales, orders or all.", nil
	}
	ch, err := s.Channel(i.ChannelID, discordgo.WithContext(ctx))
	if err != nil {
		return "", err
	}
	if !privateChannel(ch, c.GuildID) {
		return "Use a staff text channel where @everyone is denied View Channel. Check role overrides first.", nil
	}
	if _, err = s.ChannelMessageSendEmbed(i.ChannelID, &discordgo.MessageEmbed{Title: "Paysum event feed", Description: "Private channel check passed. Only staff should have access.", Color: blue}, discordgo.WithContext(ctx)); err != nil {
		return "Check Send Messages and Embed Links, then retry.", nil
	}
	_, err = m.pool.Exec(ctx, `insert into discord_event_feeds(bot_id,store_id,guild_id,channel_id,mode) values ($1,$2,$3,$4,$5)
 on conflict(bot_id) do update set channel_id=excluded.channel_id,mode=excluded.mode,store_id=excluded.store_id,guild_id=excluded.guild_id,updated_at=clock_timestamp()`, c.ID, c.StoreID, c.GuildID, i.ChannelID, mode)
	return "New **" + mode + "** events will appear here. Disable matching Discord webhooks to avoid duplicates.", err
}

func (m *Manager) runEvents(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		m.mu.RLock()
		ids := []string{}
		for _, b := range m.bots {
			ids = append(ids, b.config.ID)
		}
		m.mu.RUnlock()
		if len(ids) == 0 {
			continue
		}
		for n := 0; n < 10; n++ {
			job, cancel := context.WithTimeout(ctx, 12*time.Second)
			err := m.sendNext(job, ids)
			cancel()
			if err != nil {
				if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
					slog.Warn("Discord event processing failed")
				}
				break
			}
		}
	}
}

func (m *Manager) sendNext(ctx context.Context, ids []string) error {
	var id int64
	var bot, store, guild, channel string
	var message json.RawMessage
	err := m.pool.QueryRow(ctx, `with expired as (
 delete from discord_event_queue where bot_id=any($1::uuid[]) and created_at<now()-interval '1 day'
 ), job as (
 select q.id,f.channel_id,f.guild_id,f.store_id from discord_event_queue q
 join discord_event_feeds f on f.bot_id=q.bot_id and f.updated_at=q.revision
 join discord_bots b on b.id=f.bot_id and b.store_id=f.store_id and b.guild_id=f.guild_id and b.is_active
 where q.bot_id=any($1::uuid[]) and q.attempts<5 and q.due<=now() and q.created_at>=now()-interval '1 day'
 and (b.commands_config->>'events') is distinct from 'false'
 order by q.due,q.id limit 1 for update of q skip locked)
 update discord_event_queue q set due=now()+interval '60 seconds'*(q.attempts+1),attempts=attempts+1
 from job where q.id=job.id returning q.id,q.bot_id::text,job.store_id::text,job.guild_id,job.channel_id,q.message`, ids).Scan(&id, &bot, &store, &guild, &channel, &message)
	if err != nil {
		return err
	}
	m.mu.RLock()
	b, ok := m.bots[bot]
	m.mu.RUnlock()
	if !ok || b.config.StoreID != store || b.config.GuildID != guild || !commandSnowflake(channel) {
		return errors.New("inactive feed")
	}
	ch, err := b.session.Channel(channel, discordgo.WithContext(ctx))
	if err != nil {
		return err
	}
	if !privateChannel(ch, guild) {
		return errors.New("channel access changed")
	}
	body, err := eventBody(id, message)
	if err != nil {
		return err
	}
	endpoint := discordgo.EndpointChannelMessages(channel)
	if _, err = b.session.RequestWithBucketID("POST", endpoint, body, endpoint, discordgo.WithContext(ctx)); err != nil {
		return err
	}
	_, err = m.pool.Exec(ctx, "delete from discord_event_queue where id=$1", id)
	return err
}

func eventBody(id int64, message json.RawMessage) (map[string]any, error) {
	var body map[string]any
	if err := json.Unmarshal(message, &body); err != nil {
		return nil, err
	}
	// JSON null is a valid non-SQL-NULL jsonb value. Do not assign to a nil map.
	if body == nil {
		return nil, errors.New("empty event message")
	}
	body["allowed_mentions"] = map[string]any{"parse": []string{}}
	body["nonce"] = fmt.Sprint(id)
	body["enforce_nonce"] = true
	return body, nil
}
