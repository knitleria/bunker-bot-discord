package main

import (
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/bwmarrin/discordgo"
)

func statOptions(nickname, stat, value string) []*discordgo.ApplicationCommandInteractionDataOption {
	return []*discordgo.ApplicationCommandInteractionDataOption{
		{Name: "nickname", Type: discordgo.ApplicationCommandOptionString, Value: nickname},
		{Name: "stat", Type: discordgo.ApplicationCommandOptionString, Value: stat},
		{Name: "value", Type: discordgo.ApplicationCommandOptionString, Value: value},
	}
}

func TestSetStatCommand(t *testing.T) {
	for _, tc := range []struct {
		name, stat, value, content string
		started                    bool
	}{
		{"success", StatProfession, " Пилот ", "updated successfully", false},
		{"unknown field", "unknown", "value", "unknown stat", false},
		{"empty value", StatHealth, " ", "nonempty value", false},
		{"started", StatHealth, "Healthy", "already started", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			bot.store.games["guild"].Started = tc.started
			before := gameJSON(t, bot.store.games["guild"])
			i := commandInteraction("setstat")
			setCommandOptions(i, statOptions(" иВАН ", tc.stat, tc.value)...)
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, tc.name != "empty value", tc.content)
			if tc.name == "success" {
				if bot.store.games["guild"].Players[0].Stats[StatProfession] != "Пилот" {
					t.Fatal("stat was not saved")
				}
				restored, err := NewStore(bot.store.dir)
				if err != nil {
					t.Fatal(err)
				}
				if restored.games["guild"].Players[0].Stats[StatProfession] != "Пилот" {
					t.Fatal("edit was not persisted")
				}
			} else if gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("failed command changed game")
			}
		})
	}
}

func TestRegenerateCommandTargets(t *testing.T) {
	for _, target := range []string{"biology", "health", "profession", "hobby", "baggage", "facts", "all", "unknown", ""} {
		t.Run(target, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			before := gameJSON(t, bot.store.games["guild"])
			i := commandInteraction("regenerate")
			if target != "" {
				setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "target", Type: discordgo.ApplicationCommandOptionString, Value: target})
			}
			bot.onInteraction(session, i)
			want := "generated successfully"
			if target == "unknown" {
				want = "unknown reroll group"
			} else if target == "" {
				want = "provide a target"
			}
			assertInteractionResponses(t, *calls, true, want)
			if (target == "unknown" || target == "") && gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("invalid target changed game")
			}
		})
	}
}

func TestPreviewBeforeGenerationAndPlayerStatuses(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	bot.store.games["guild"].Dealt = false
	bot.onInteraction(session, commandInteraction("preview"))
	assertInteractionResponses(t, *calls, true, "have not been generated")
	*calls = nil
	bot.onInteraction(session, commandInteraction("players"))
	assertInteractionResponses(t, *calls, true, "Иван: linked")
	content := (*calls)[1].body["content"].(string)
	if !strings.Contains(content, "Мария: not linked") || strings.Contains(content, "map[") || strings.Contains(content, "Биология:") {
		t.Fatalf("unexpected roster: %q", content)
	}
}

func TestSplitResponseUnicode(t *testing.T) {
	for _, content := range []string{"", strings.Repeat("я", 1900), strings.Repeat("я", 1901), strings.Repeat("🐱я\n", 2000)} {
		chunks := splitResponse(content)
		if strings.Join(chunks, "") != content {
			t.Fatal("chunking lost content")
		}
		for _, chunk := range chunks {
			if !utf8.ValidString(chunk) || len(utf16.Encode([]rune(chunk))) > 2000 {
				t.Fatal("invalid or oversized chunk")
			}
		}
	}
}

func TestLongResponsesRemainPrivate(t *testing.T) {
	for _, command := range []string{"preview", "players", "mystats", "initial"} {
		t.Run(command, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			game := bot.store.games["guild"]
			huge := strings.Repeat("Карточка 🐱\n", 800)
			want := ""
			if command == "players" {
				game.Players[0].Nickname = huge
				var sb strings.Builder
				sb.WriteString("Players:\n")
				for _, p := range game.Players {
					status := "not linked"
					if p.DiscordID != "" {
						status = "linked"
					}
					sb.WriteString(p.Nickname + ": " + status + "\n")
				}
				want = sb.String()
			} else {
				game.Players[0].Stats[StatProfession] = huge
				want = formatBoard(game.Players)
				if command == "mystats" {
					want = formatStats(game.Players[0])
				}
			}
			if command == "initial" {
				r := &interactionResponder{session: session, interaction: commandInteraction("whoami")}
				want = huge
				if err := r.respond(want); err != nil {
					t.Fatal(err)
				}
			} else {
				bot.onInteraction(session, commandInteraction(command))
			}
			if len(*calls) < 3 {
				t.Fatal("expected multiple response parts")
			}
			var got strings.Builder
			for index, call := range *calls {
				var content string
				if index == 0 {
					data := call.body["data"].(map[string]any)
					if data["flags"] != float64(discordgo.MessageFlagsEphemeral) {
						t.Fatal("initial response not private")
					}
					content, _ = data["content"].(string)
				} else if command != "initial" && index == 1 {
					if call.method != "PATCH" {
						t.Fatal("first part should edit original")
					}
					content = call.body["content"].(string)
				} else {
					if call.method != "POST" || !strings.Contains(call.path, "/webhooks/") || strings.HasSuffix(call.path, "/callback") {
						t.Fatal("expected followup")
					}
					if call.body["flags"] != float64(discordgo.MessageFlagsEphemeral) {
						t.Fatal("followup not private")
					}
					content = call.body["content"].(string)
				}
				if len(utf16.Encode([]rune(content))) > 2000 || !utf8.ValidString(content) {
					t.Fatal("oversized or invalid response")
				}
				got.WriteString(content)
			}
			if got.String() != want {
				t.Fatal("response parts lost or repeated content")
			}
		})
	}
}

func TestRegenerateCommandRegistration(t *testing.T) {
	for _, command := range commands {
		if command.Name == "regenerate" {
			if len(command.Options) != 1 || command.Options[0].Name != "target" || !command.Options[0].Required {
				t.Fatal("target option missing")
			}
			got := map[string]bool{}
			for _, choice := range command.Options[0].Choices {
				got[choice.Value.(string)] = true
			}
			for _, key := range []string{"all", "biology", "health", "profession", "hobby", "baggage", "facts"} {
				if !got[key] {
					t.Fatalf("missing choice %s", key)
				}
			}
			return
		}
	}
	t.Fatal("regenerate not registered")
}
