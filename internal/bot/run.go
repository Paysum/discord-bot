package bot

import (
	"context"
	"encoding/json"
	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func Run() {
	if len(os.Args) == 2 && os.Args[1] == "preview" {
		if err := json.NewEncoder(os.Stdout).Encode(panel("Northwind", "preview")); err != nil {
			log.Fatal(err)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for _, key := range []string{"DATABASE_URL", "DISCORD_TOKEN", "BOT_ID"} {
		if os.Getenv(key) == "" {
			log.Fatalf("Missing %s", key)
		}
	}
	initCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(initCtx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("Check DATABASE_URL")
	}
	defer pool.Close()
	c := botConfig{ID: os.Getenv("BOT_ID")}
	err = pool.QueryRow(initCtx, `select store_id::text,guild_id::text,commands_config from discord_bots where id=$1 and is_active`, c.ID).Scan(&c.StoreID, &c.GuildID, &c.Config)
	if err != nil || !commandSnowflake(c.GuildID) {
		log.Fatal("Check database and active bot configuration")
	}
	m := &Manager{pool: pool}
	s, err := m.gateway(initCtx, os.Getenv("DISCORD_TOKEN"))
	if err != nil {
		log.Fatal("Discord connection failed")
	}
	defer s.Close()
	me, err := s.User("@me", discordgo.WithContext(initCtx))
	if err != nil {
		log.Fatal("Check bot identity")
	}
	if _, err = s.ApplicationCommandBulkOverwrite(me.ID, c.GuildID, commands(), discordgo.WithContext(initCtx)); err != nil {
		log.Fatal("Command registration failed")
	}
	m.mu.Lock()
	m.bots = map[string]activeBot{c.ID: {session: s, config: c}}
	m.mu.Unlock()
	m.leader.Store(true)
	go m.runEvents(ctx)
	log.Printf("Ready with %d commands", len(commands()))
	<-ctx.Done()
	m.leader.Store(false)
}
