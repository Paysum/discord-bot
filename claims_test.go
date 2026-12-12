package main

import (
	"context"
	"encoding/json"
	"github.com/bwmarrin/discordgo"
	"strings"
	"testing"
)

func TestClaimFlow(t *testing.T) {
	c := botConfig{ID: "example"}
	p := panel("Northwind", c.ID)
	if p.Embeds[0].Author.Name != "Northwind" || p.Components[0].(discordgo.ActionsRow).Components[0].(discordgo.Button).CustomID != claimButton+c.ID {
		t.Fatal("panel not bound to bot")
	}
	modal := claimModal(c.ID)
	if modal.Type != discordgo.InteractionResponseModal || modal.Data.CustomID != claimForm+c.ID {
		t.Fatal("bad modal")
	}
	var i discordgo.Interaction
	if err := json.Unmarshal([]byte(`{"type":5,"data":{"custom_id":"paysum:invoice:v1:example","components":[{"type":1,"components":[{"type":4,"custom_id":"invoice","value":"  abc-123  "}]}]}}`), &i); err != nil {
		t.Fatal(err)
	}
	if invoiceInput(i.ModalSubmitData()) != "abc-123" {
		t.Fatal("missing invoice")
	}
	i.Member = &discordgo.Member{}
	if result, err := new(Manager).publishPanel(context.Background(), nil, &i, c); err != nil || !strings.Contains(result, "Manage Server") {
		t.Fatal("member publication")
	}
	for _, d := range commands() {
		if d.Name == "ban" || d.Name == "ping" {
			t.Fatal(d.Name)
		}
		if d.Name == "claim-invoice" && (!commandAvailable(d, c, i.Member) || commandAvailable(d, botConfig{Config: map[string]any{"redeem": false}}, i.Member)) {
			t.Fatal("claim permission")
		}
	}
}
