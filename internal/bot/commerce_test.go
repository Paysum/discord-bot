package bot

import (
	"github.com/bwmarrin/discordgo"
	"testing"
)

func TestEventPrivacy(t *testing.T) {
	ch := &discordgo.Channel{GuildID: "123", Type: discordgo.ChannelTypeGuildText}
	if privateChannel(ch, "123") {
		t.Fatal("missing deny")
	}
	ch.PermissionOverwrites = []*discordgo.PermissionOverwrite{{ID: "123", Type: discordgo.PermissionOverwriteTypeRole, Deny: discordgo.PermissionViewChannel}}
	if !privateChannel(ch, "123") || privateChannel(ch, "456") {
		t.Fatal("guild binding")
	}
	ch.Type = discordgo.ChannelTypeGuildVoice
	if privateChannel(ch, "123") {
		t.Fatal("not a text channel")
	}
}
func TestCommerceAccess(t *testing.T) {
	for _, d := range commerceCommands() {
		var want int64
		switch d.Name {
		case "events", "events-off", "events-status":
			want = admin
		case "my-spending", "receipt", "category", "categories", "new-products":
		default:
			want = manageStore
		}
		for _, p := range []int64{0, manageStore, admin} {
			member := &discordgo.Member{Permissions: p}
			if commandAvailable(d, botConfig{}, member) != hasPermission(member, want) {
				t.Fatalf("permission mismatch %s", d.Name)
			}
			if commandAvailable(d, botConfig{Config: map[string]any{d.Name: false}}, member) {
				t.Fatalf("disabled %s", d.Name)
			}
		}
	}
}
