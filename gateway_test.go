package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"
	"github.com/gorilla/websocket"
)

func TestDiscordGatewayHandshakeAndCommands(t *testing.T) {
	upgrade := websocket.Upgrader{}
	registered := make(chan int, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/" {
			socket, err := upgrade.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer socket.Close()
			if err = socket.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 45000}}); err != nil {
				return
			}
			var identify struct {
				Op   int
				Data struct{ Intents int } `json:"d"`
			}
			if err = socket.ReadJSON(&identify); err != nil {
				return
			}
			if identify.Op != 2 || identify.Data.Intents != int(discordgo.IntentsGuilds) {
				t.Error("unexpected gateway identify")
			}
			if err = socket.WriteJSON(map[string]any{"op": 0, "t": "READY", "s": 1, "d": map[string]any{
				"session_id": "fixture-session", "user": map[string]any{"id": "123", "username": "fixture"}, "guilds": []any{},
			}}); err != nil {
				return
			}
			for {
				if _, _, err = socket.ReadMessage(); err != nil {
					return
				}
			}
		}
		if r.Header.Get("Authorization") != "Bot fixture-token" {
			http.Error(w, "bad token", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/gateway":
			_ = json.NewEncoder(w).Encode(map[string]any{"url": "ws://" + r.Host + "/ws"})
		case "/applications/123/guilds/456/commands":
			if r.Method != http.MethodPut {
				http.Error(w, "bad method", 405)
				return
			}
			var definitions []discordgo.ApplicationCommand
			if err := json.NewDecoder(r.Body).Decode(&definitions); err != nil {
				http.Error(w, "bad input", 400)
				return
			}
			registered <- len(definitions)
			_, _ = w.Write([]byte("[]"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	oldGateway, oldApplications := discordgo.EndpointGateway, discordgo.EndpointApplications
	discordgo.EndpointGateway, discordgo.EndpointApplications = server.URL+"/gateway", server.URL+"/applications"
	defer func() { discordgo.EndpointGateway, discordgo.EndpointApplications = oldGateway, oldApplications }()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	session, err := (&Manager{}).gateway(ctx, "fixture-token")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err = session.ApplicationCommandBulkOverwrite("123", "456", commands(), discordgo.WithContext(ctx)); err != nil {
		t.Fatal(err)
	}
	if count := <-registered; count != len(commands()) || count < 1 {
		t.Fatalf("registered %d commands", count)
	}
}
