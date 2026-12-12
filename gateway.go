package main

import (
	"context"
	"errors"
	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Manager struct {
	pool   *pgxpool.Pool
	mu     sync.RWMutex
	bots   map[string]activeBot
	leader atomic.Bool
}
type botConfig struct {
	ID, StoreID, GuildID string
	Config               map[string]any
}
type activeBot struct {
	session *discordgo.Session
	config  botConfig
}

var snowflake = regexp.MustCompile(`^[0-9]{1,20}$`)

type gatewayConn struct{ net.Conn }

func (c gatewayConn) Read(buffer []byte) (int, error) {
	if err := c.SetReadDeadline(time.Now().Add(90 * time.Second)); err != nil {
		return 0, err
	}
	return c.Conn.Read(buffer)
}

func (c gatewayConn) Write(buffer []byte) (int, error) {
	if err := c.SetWriteDeadline(time.Now().Add(12 * time.Second)); err != nil {
		return 0, err
	}
	return c.Conn.Write(buffer)
}

func (m *Manager) gateway(ctx context.Context, token string) (*discordgo.Session, error) {
	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	session.Client = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	dialer := *session.Dialer
	dialer.HandshakeTimeout = 8 * time.Second
	var initial atomic.Bool
	initial.Store(true)
	var stopClose func() bool
	dialer.NetDialContext = func(dialContext context.Context, network, address string) (net.Conn, error) {
		first := initial.Swap(false)
		if first {
			dialContext = ctx
		}
		conn, err := (&net.Dialer{Timeout: 8 * time.Second}).DialContext(dialContext, network, address)
		if err != nil {
			return nil, err
		}
		if first {
			stopClose = context.AfterFunc(ctx, func() { _ = conn.Close() })
		}
		return gatewayConn{conn}, nil
	}
	session.Dialer = &dialer
	session.Identify.Intents = discordgo.IntentsGuilds
	session.LogLevel = -1
	session.AddHandler(func(s *discordgo.Session, event *discordgo.InteractionCreate) {
		m.mu.RLock()
		var config botConfig
		for _, bot := range m.bots {
			if bot.session == s && bot.config.GuildID == event.GuildID {
				config = bot.config
				break
			}
		}
		m.mu.RUnlock()
		if config.ID != "" && m.leader.Load() {
			m.dispatch(s, event, config)
		}
	})
	err = session.Open()
	if stopClose != nil {
		stopClose()
	}
	if err != nil || ctx.Err() != nil {
		_ = session.Close()
		return nil, errors.New("could not connect to Discord")
	}
	return session, nil
}

func commandSnowflake(id string) bool {
	value, err := strconv.ParseUint(id, 10, 64)
	return err == nil && value != 0 && len(id) >= 15 && strconv.FormatUint(value, 10) == id
}

func roleAbove(first, second *discordgo.Role) bool {
	if first.Position != second.Position {
		return first.Position > second.Position
	}
	firstID, firstErr := strconv.ParseUint(first.ID, 10, 64)
	secondID, secondErr := strconv.ParseUint(second.ID, 10, 64)
	return firstErr == nil && secondErr == nil && firstID < secondID
}

func highestGuildRole(guild *discordgo.Guild, member *discordgo.Member) *discordgo.Role {
	var highest *discordgo.Role
	for _, role := range guild.Roles {
		if role.ID != guild.ID && !containsRole(member, role.ID) {
			continue
		}
		if highest == nil || roleAbove(role, highest) {
			highest = role
		}
	}
	return highest
}

func containsRole(member *discordgo.Member, roleID string) bool {
	for _, id := range member.Roles {
		if id == roleID {
			return true
		}
	}
	return false
}

func canModerate(guild *discordgo.Guild, actor, target *discordgo.Member) bool {
	if actor.User == nil || target.User == nil || actor.User.ID == target.User.ID || target.User.ID == guild.OwnerID {
		return false
	}
	if actor.User.ID == guild.OwnerID {
		return true
	}
	actorRole, targetRole := highestGuildRole(guild, actor), highestGuildRole(guild, target)
	return actorRole != nil && targetRole != nil && roleAbove(actorRole, targetRole)
}

type purchaseRoleBot struct {
	GuildID, CustomerRole string
	CustomRoles           []struct{ ID string }
}

func distinctPurchaseRoles(bot purchaseRoleBot, productRoles []string) []string {
	candidates := make([]string, 0, 1+len(bot.CustomRoles)+len(productRoles))
	candidates = append(candidates, bot.CustomerRole)
	candidates = append(candidates, productRoles...)
	for _, role := range bot.CustomRoles {
		candidates = append(candidates, role.ID)
	}
	seen := make(map[string]bool, len(candidates))
	result := candidates[:0]
	for _, role := range candidates {
		role = strings.TrimSpace(role)
		if snowflake.MatchString(role) && !seen[role] && role != bot.GuildID {
			seen[role] = true
			result = append(result, role)
		}
	}
	return result
}
