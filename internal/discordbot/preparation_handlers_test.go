package discordbot

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	gamemodel "bunker_bot_discord/internal/game"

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
		{"success", gamemodel.StatProfession, " Пилот ", "updated successfully", false},
		{"unknown field", "unknown", "value", "unknown stat", false},
		{"empty value", gamemodel.StatHealth, " ", "nonempty value", false},
		{"started", gamemodel.StatHealth, "Healthy", "already started", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			sent := mockDelivery(t, bot, session, "", nil)
			bot.store.games["guild"].Started = tc.started
			before := gameJSON(t, bot.store.games["guild"])
			i := commandInteraction("setstat")
			setCommandOptions(i, statOptions(" иВАН ", tc.stat, tc.value)...)
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, tc.name != "empty value", tc.content)
			if tc.name == "success" {
				if len(*sent) != 1 || (*sent)[0].channel != "dm-user" || (*sent)[0].content != formatStats(bot.store.games["guild"].Players[0]) {
					t.Fatal("setstat did not send the updated card to its owner")
				}
				if bot.store.games["guild"].Players[0].Stats[gamemodel.StatProfession] != "Пилот" {
					t.Fatal("stat was not saved")
				}
				restored, err := NewStore(bot.store.dir)
				if err != nil {
					t.Fatal(err)
				}
				if restored.games["guild"].Players[0].Stats[gamemodel.StatProfession] != "Пилот" {
					t.Fatal("edit was not persisted")
				}
			} else {
				if gameJSON(t, bot.store.games["guild"]) != before || len(*sent) != 0 {
					t.Fatal("failed command changed game or delivered a card")
				}
			}
		})
	}
}

func TestRegenerateCommandTargets(t *testing.T) {
	for _, target := range []string{"biology", "health", "profession", "hobby", "baggage", "facts", "all", "unknown", ""} {
		t.Run(target, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			sent := mockDelivery(t, bot, session, "", nil)
			before := gameJSON(t, bot.store.games["guild"])
			i := commandInteraction("regenerate")
			if target != "" {
				setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "target", Type: discordgo.ApplicationCommandOptionString, Value: target})
			}
			bot.onInteraction(session, i)
			want := "regenerated and saved"
			if target == "unknown" {
				want = "unknown reroll group"
			} else if target == "" {
				want = "provide a target"
			}
			assertInteractionResponses(t, *calls, true, want)
			if (target == "unknown" || target == "") && gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("invalid target changed game")
			}
			if target == "unknown" || target == "" {
				if len(*sent) != 0 {
					t.Fatal("invalid target delivered cards")
				}
				return
			}
			if len(*sent) != 1 || (*sent)[0].content != formatStats(bot.store.games["guild"].Players[0]) {
				t.Fatal("regenerate did not deliver the updated card")
			}
			report := (*calls)[1].body["content"].(string)
			if !strings.Contains(report, "Delivered: 1\nNot linked: 3\nNot delivered: 0") {
				t.Fatalf("missing delivery report: %s", report)
			}
		})
	}
}

func TestRegenerateSavesBeforeDeliveryAndContinuesAfterClosedDM(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	linkDeliveryPlayers(bot)
	before := gamemodel.Clone(bot.store.games["guild"])
	bot.store.games["guild"].Pools["health"] = []string{"New health"}
	sent := mockDelivery(t, bot, session, "b", func() {
		restored, err := NewStore(bot.store.dir)
		if err != nil {
			t.Fatal(err)
		}
		if restored.games["guild"] == nil || restored.games["guild"].Players[0].Stats[gamemodel.StatHealth] != "New health" {
			t.Fatal("delivery started before updated cards were saved")
		}
	})
	i := commandInteraction("regenerate")
	setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "target", Type: discordgo.ApplicationCommandOptionString, Value: "health"})
	bot.onInteraction(session, i)
	assertInteractionResponses(t, *calls, true, "Delivered: 2\nNot linked: 1\nNot delivered: 1")
	updated := bot.store.games["guild"]
	if len(*sent) != 2 || (*sent)[0].channel != "dm-a" || (*sent)[1].channel != "dm-c" {
		t.Fatal("closed DMs interrupted delivery to remaining players")
	}
	if (*sent)[0].content != formatStats(updated.Players[0]) || (*sent)[1].content != formatStats(updated.Players[2]) {
		t.Fatal("delivered cards differ from saved cards")
	}
	for index, player := range updated.Players {
		if player.Stats[gamemodel.StatHealth] != "New health" {
			t.Fatal("delivery failure rolled back updated health")
		}
		for _, key := range gamemodel.AllStatKeys {
			if key != gamemodel.StatHealth && player.Stats[key] != before.Players[index].Stats[key] {
				t.Fatalf("regenerate health changed %s", key)
			}
		}
	}
	if !strings.Contains((*calls)[1].body["content"].(string), "Мария: direct messages are closed") {
		t.Fatal("delivery failure missing from host report")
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
				game.Players[0].Stats[gamemodel.StatProfession] = huge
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

func TestJoinWithoutOptionsRegistersAndReturnsPrivateCard(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	bot.store.games["guild"] = &gamemodel.Game{Pools: exampleConfig(t).Pools}
	sent := mockDelivery(t, bot, session, "", func() {
		restored, err := NewStore(bot.store.dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(restored.games["guild"].Players) != 1 {
			t.Fatal("join delivered before saving the player")
		}
	})
	i := commandInteraction("join")
	i.Member.Permissions = 0
	i.Member.User.Username = "new_user"
	bot.onInteraction(session, i)
	assertInteractionResponses(t, *calls, true, "Твоя карточка")
	saved := bot.store.games["guild"]
	if len(saved.Players) != 1 || saved.Players[0].Nickname != "new_user" || saved.Players[0].DiscordID != "user" {
		t.Fatal("join did not register Discord account")
	}
	if err := saved.ValidateCards(); err != nil {
		t.Fatal(err)
	}
	restored, err := NewStore(bot.store.dir)
	if err != nil {
		t.Fatal(err)
	}
	if gameJSON(t, restored.games["guild"]) != gameJSON(t, saved) {
		t.Fatal("joined card was not persisted")
	}
	if len(*sent) != 1 || (*sent)[0].channel != "dm-user" || (*sent)[0].content != formatStats(saved.Players[0]) {
		t.Fatal("join did not deliver the saved card to its owner")
	}
	firstResponse := (*calls)[1].body["content"]
	*calls = nil
	bot.onInteraction(session, i)
	assertInteractionResponses(t, *calls, true, "Твоя карточка")
	if len(bot.store.games["guild"].Players) != 1 || gameJSON(t, bot.store.games["guild"]) != gameJSON(t, saved) {
		t.Fatal("repeat join changed card")
	}
	if len(*sent) != 2 || (*sent)[1] != (*sent)[0] || (*calls)[1].body["content"] != firstResponse {
		t.Fatal("repeat join returned or delivered a different card")
	}
}

func TestJoinCommandRejectsThirteenthPlayer(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	lobby := &gamemodel.Game{Pools: exampleConfig(t).Pools}
	for n := 0; n < gamemodel.MaxPlayers; n++ {
		if _, err := lobby.Join(fmt.Sprint(n), fmt.Sprint(n), testRNG(int64(n))); err != nil {
			t.Fatal(err)
		}
	}
	bot.store.games["guild"] = lobby
	before := gameJSON(t, lobby)
	i := commandInteraction("join")
	i.Member.User.Username = "extra_user"
	bot.onInteraction(session, i)
	assertInteractionResponses(t, *calls, true, "maximum number of players")
	if gameJSON(t, bot.store.games["guild"]) != before {
		t.Fatal("over-limit join changed roster")
	}
}

func TestJoinRegistrationHasNoRequiredNickname(t *testing.T) {
	for _, command := range commands {
		if command.Name == "join" {
			if len(command.Options) != 0 {
				t.Fatal("join should need no options")
			}
			return
		}
	}
	t.Fatal("join command missing")
}

func TestJoinAfterStartRejectsExistingAndNewPlayers(t *testing.T) {
	for _, userID := range []string{"user", "new-user"} {
		t.Run(userID, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			sent := mockDelivery(t, bot, session, "", nil)
			bot.onInteraction(session, commandInteraction("start"))
			assertInteractionResponses(t, *calls, true, "Game started")
			before := gameJSON(t, bot.store.games["guild"])
			*calls = nil
			i := commandInteraction("join")
			i.Member.User.ID = userID
			i.Member.Permissions = 0
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, true, "already started; use /mystats")
			if len(*sent) != 0 || gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("blocked join sent a card or changed the game")
			}
			*calls = nil
			i = commandInteraction("mystats")
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, true, "Твоя карточка")
		})
	}
}

func TestSingleCardCommandsReportClosedDMs(t *testing.T) {
	for _, command := range []string{"join", "setstat"} {
		t.Run(command, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			sent := mockDelivery(t, bot, session, "user", nil)
			i := commandInteraction(command)
			if command == "setstat" {
				setCommandOptions(i, statOptions("Иван", "profession", "Пилот")...)
			}
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, true, "Not delivered: 1")
			if len(*sent) != 0 || !strings.Contains((*calls)[1].body["content"].(string), "direct messages are closed") {
				t.Fatal("DM failure was not reported")
			}
			if command == "join" && !strings.Contains((*calls)[1].body["content"].(string), formatStats(bot.store.games["guild"].Players[0])) {
				t.Fatal("join lost the private card after DM failure")
			}
			*calls = nil
			bot.onInteraction(session, commandInteraction("mystats"))
			assertInteractionResponses(t, *calls, true, formatStats(bot.store.games["guild"].Players[0]))
		})
	}
}

func TestGenerateIsNotAvailableAsACommand(t *testing.T) {
	for _, command := range commands {
		if command.Name == "generate" {
			t.Fatal("redundant generate command is still registered")
		}
	}
	bot, session, calls := newHandlerTest(t)
	before := gameJSON(t, bot.store.games["guild"])
	bot.onInteraction(session, commandInteraction("generate"))
	assertInteractionResponses(t, *calls, false, "Unknown or unavailable")
	if gameJSON(t, bot.store.games["guild"]) != before {
		t.Fatal("retired command changed game")
	}
}
