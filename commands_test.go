package main

import (
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestDiscordCommandsRespectGuildPermissions(t *testing.T) {
	byName := map[string]*discordgo.ApplicationCommand{}
	for _, definition := range commands() {
		if byName[definition.Name] != nil {
			t.Fatalf("duplicate command %s", definition.Name)
		}
		byName[definition.Name] = definition
	}
	member := &discordgo.Member{}
	if !commandAvailable(byName["redeem"], botConfig{}, member) {
		t.Fatal("members should be able to redeem linked orders")
	}
	if commandAvailable(byName["lookup"], botConfig{}, member) || commandAvailable(byName["setup"], botConfig{}, member) {
		t.Fatal("members should not gain administrative permissions through the bot")
	}
	member.Permissions = manageStore
	if !commandAvailable(byName["lookup"], botConfig{}, member) || commandAvailable(byName["setup"], botConfig{}, member) {
		t.Fatal("lookup and role setup have different permission requirements")
	}
	member.Permissions = admin
	if commandAvailable(byName["redeem"], botConfig{Config: map[string]any{"redeem": false}}, member) {
		t.Fatal("a disabled command should remain disabled for administrators")
	}
}

func TestModerationAndRoleSetupRespectRoleHierarchy(t *testing.T) {
	guild := &discordgo.Guild{
		ID: "100000000000000001", OwnerID: "100000000000000002",
		Roles: []*discordgo.Role{
			{ID: "100000000000000001", Position: 0},
			{ID: "100000000000000011", Position: 4},
			{ID: "100000000000000012", Position: 4},
			{ID: "100000000000000013", Position: 3, Permissions: admin},
		},
	}
	higher := &discordgo.Member{
		GuildID: guild.ID, User: &discordgo.User{ID: "100000000000000003"},
		Roles: []string{"100000000000000011"},
	}
	lower := &discordgo.Member{
		GuildID: guild.ID, User: &discordgo.User{ID: "100000000000000004"},
		Roles: []string{"100000000000000012"},
	}
	owner := &discordgo.Member{GuildID: guild.ID, User: &discordgo.User{ID: guild.OwnerID}}
	if !canModerate(guild, higher, lower) || canModerate(guild, lower, higher) || canModerate(guild, higher, owner) {
		t.Fatal("command target must be below the actor and cannot be the guild owner")
	}
	if !canManageRole(guild.Roles, higher, guild.OwnerID, "100000000000000012") ||
		canManageRole(guild.Roles, higher, guild.OwnerID, "100000000000000013") ||
		canManageRole(guild.Roles, higher, guild.OwnerID, guild.ID) {
		t.Fatal("customer role should exclude administrator roles and the default guild role")
	}
}
