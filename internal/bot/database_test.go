package bot

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only temporary tables on one dedicated connection. Run against a disposable database.
func TestCommerceQueries(t *testing.T) {
	url := os.Getenv("BOT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("check test URL")
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m := Manager{pool: pool}
	_, err = pool.Exec(ctx, `create temporary table transactions(store_id text,order_id text,discord_user_id text,status text,payment_status text,payment_method text,item_name text,amount numeric,quantity int,currency text,created_at timestamptz,is_test boolean,is_simulated boolean);
 create temporary table products(store_id text,id text,name text,title text,category text,position int,created_at timestamptz,is_active boolean,limited_stock boolean,stock int,use_product_keys boolean,variants jsonb);
 insert into transactions values('shop','abc','123','completed','completed','stripe','Book',5,1,'USD',now(),false,false),('other','abc','123','completed','completed','stripe','Secret',99,1,'USD',now(),false,false)`)
	if err != nil {
		t.Fatal(err)
	}
	o := commandOptions{"invoice-id": &discordgo.ApplicationCommandInteractionDataOption{Value: "abc"}}
	c := botConfig{StoreID: "shop"}
	for _, d := range commerceCommands() {
		if strings.HasPrefix(d.Name, "events") {
			continue
		}
		text, err := m.commerceReport(ctx, c, "123", d.Name, o)
		if err != nil || strings.Contains(text, "Secret") {
			t.Fatalf("%s failed %v", d.Name, err)
		}
		if d.Name == "receipt" && !strings.Contains(text, "Book") {
			t.Fatal("missing linked purchase")
		}
	}
	text, err := m.commerceReport(ctx, c, "456000000000000001", "receipt", o)
	if err != nil || strings.Contains(text, "Book") {
		t.Fatal("receipt ownership failure")
	}

	_, err = pool.Exec(ctx, `create temporary table discord_bots(id uuid,store_id uuid,guild_id text,is_active boolean,commands_config jsonb);
 create temporary table discord_event_feeds(bot_id uuid,store_id uuid,guild_id text,channel_id text,mode text,updated_at timestamptz);
 create temporary table discord_event_queue(id bigint,bot_id uuid,revision timestamptz,message jsonb,attempts int,due timestamptz,created_at timestamptz);
 insert into discord_bots values(gen_random_uuid(),gen_random_uuid(),'123',true,'{}');
 insert into discord_event_feeds select id,store_id,guild_id,'456000000000000001','orders',now() from discord_bots;
 insert into discord_event_queue select 1,id,now(),'{"embeds":[{"title":"Sale"}]}',0,now(),now() from discord_bots;`)
	if err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, "select id::text,store_id::text,guild_id from discord_bots").Scan(&c.ID, &c.StoreID, &c.GuildID); err != nil {
		t.Fatal(err)
	}
	posted := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/456000000000000001":
			w.Write([]byte(`{"id":"456000000000000001","guild_id":"123","type":0,"permission_overwrites":[{"id":"123","type":0,"deny":"1024","allow":"0"}]}`))
		case "/456000000000000001/messages":
			var msg struct {
				Embeds []discordgo.MessageEmbed `json:"embeds"`
				Nonce  string                   `json:"nonce"`
			}
			posted <- r.Method == "POST" && json.NewDecoder(r.Body).Decode(&msg) == nil && len(msg.Embeds) == 1 && msg.Embeds[0].Title == "Sale" && msg.Nonce == "1"
			w.Write([]byte("{}"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	old := discordgo.EndpointChannels
	discordgo.EndpointChannels = server.URL + "/"
	defer func() { discordgo.EndpointChannels = old }()
	session, err := discordgo.New("Bot fixture")
	if err != nil {
		t.Fatal(err)
	}
	m.bots = map[string]activeBot{c.ID: {session: session, config: c}}
	if err = m.sendNext(ctx, []string{c.ID}); err != nil {
		t.Fatal(err)
	}
	if !<-posted {
		t.Fatal("incorrect event")
	}
	if !errors.Is(m.sendNext(ctx, []string{c.ID}), pgx.ErrNoRows) {
		t.Fatal("message was not removed")
	}
}
