package discordbot

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bunker_bot_discord/internal/app"
	"bunker_bot_discord/internal/config"
	gamemodel "bunker_bot_discord/internal/game"

	"github.com/bwmarrin/discordgo"
)

type sentCard struct{ channel, content string }

func mockDelivery(t *testing.T, bot *testBot, session *discordgo.Session, failed string, hook func()) *[]sentCard {
	t.Helper()
	sent := new([]sentCard)
	base := session.Client.Transport
	session.Client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/users/@me/channels") || strings.Contains(req.URL.Path, "/channels/dm-") {
			if !bot.store.mu.TryLock() {
				t.Fatal("store mutex held during Discord request")
			}
			bot.store.mu.Unlock()
			if hook != nil {
				hook()
			}
			var body map[string]any
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(req.URL.Path, "/users/@me/channels") {
				id := body["recipient_id"].(string)
				return fakeHTTPResponse(200, `{"id":"dm-`+id+`"}`), nil
			}
			channel := strings.Split(req.URL.Path, "/channels/")[1]
			channel = strings.TrimSuffix(channel, "/messages")
			if channel == "dm-"+failed {
				return fakeHTTPResponse(403, `{"message":"Cannot send messages to this user","code":50007}`), nil
			}
			*sent = append(*sent, sentCard{channel, body["content"].(string)})
			return fakeHTTPResponse(200, `{"id":"message"}`), nil
		}
		return base.RoundTrip(req)
	})
	return sent
}

func linkDeliveryPlayers(bot *testBot) {
	for i, id := range []string{"a", "b", "c", ""} {
		bot.store.games["guild"].Players[i].DiscordID = id
	}
}

func TestSendSavedCardsWithPartialDelivery(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	linkDeliveryPlayers(bot)
	before := gameJSON(t, bot.store.games["guild"])
	sent := mockDelivery(t, bot, session, "b", nil)
	bot.onInteraction(session, commandInteraction("send"))
	assertInteractionResponses(t, *calls, true, "Delivered: 2\nNot linked: 1\nNot delivered: 1")
	report := (*calls)[1].body["content"].(string)
	if !strings.Contains(report, "Мария: direct messages are closed") || !strings.Contains(report, "Анна") {
		t.Fatalf("missing delivery details: %s", report)
	}
	if len(*sent) != 2 || (*sent)[0].content != formatStats(bot.store.games["guild"].Players[0]) || (*sent)[1].content != formatStats(bot.store.games["guild"].Players[2]) {
		t.Fatal("did not send saved cards to remaining players")
	}
	if gameJSON(t, bot.store.games["guild"]) != before {
		t.Fatal("send changed cards")
	}
	if _, err := os.Stat(filepath.Join(bot.store.dir, "guild.json")); !os.IsNotExist(err) {
		t.Fatal("send unexpectedly wrote the game")
	}
	// A failed DM does not prevent the owner retrieving the current card privately.
	*calls = nil
	i := commandInteraction("mystats")
	i.Member.User.ID = "b"
	bot.onInteraction(session, i)
	assertInteractionResponses(t, *calls, true, "Твоя карточка")
	if (*calls)[1].body["content"] != formatStats(bot.store.games["guild"].Players[1]) {
		t.Fatal("mystats returned stale card")
	}
}

func TestSendUsesDetachedSnapshot(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	linkDeliveryPlayers(bot)
	want := formatStats(bot.store.games["guild"].Players[0])
	changed := false
	sent := mockDelivery(t, bot, session, "", func() {
		if changed {
			return
		}
		changed = true
		if err := bot.store.Update("guild", func(g *gamemodel.Game) error { *g = gamemodel.Game{}; return nil }); err != nil {
			t.Fatal(err)
		}
	})
	bot.onInteraction(session, commandInteraction("send"))
	assertInteractionResponses(t, *calls, true, "Delivered: 3")
	if len(*sent) != 3 || (*sent)[0].content != want {
		t.Fatal("concurrent reset changed delivery snapshot")
	}
}

func TestStartAndRepeatPreserveCards(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	before := playerSnapshot(bot.store.games["guild"].Players)
	bot.onInteraction(session, commandInteraction("start"))
	assertInteractionResponses(t, *calls, true, "Game started. Not linked:")
	if !bot.store.games["guild"].Started {
		t.Fatal("start state not set")
	}
	restored, err := NewStore(bot.store.dir)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.games["guild"].Started {
		t.Fatal("start state not persisted")
	}
	*calls = nil
	bot.onInteraction(session, commandInteraction("start"))
	assertInteractionResponses(t, *calls, true, "Game started")
	for i, p := range before {
		if formatStats(p) != formatStats(bot.store.games["guild"].Players[i]) {
			t.Fatal("start changed cards")
		}
	}
}

func rerollInteraction(target string) *discordgo.InteractionCreate {
	i := commandInteraction("reroll")
	setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "target", Type: discordgo.ApplicationCommandOptionString, Value: target})
	return i
}

func TestRerollSavesBeforeDeliveryAndKeepsPartialFailures(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	linkDeliveryPlayers(bot)
	game := bot.store.games["guild"]
	game.Started = true
	game.Pools["health"] = []string{"New health"}
	oldProfession := game.Players[0].Stats[gamemodel.StatProfession]
	var saved *gamemodel.Game
	sent := mockDelivery(t, bot, session, "b", func() {
		data, err := os.ReadFile(filepath.Join(bot.store.dir, "guild.json"))
		if err != nil {
			t.Fatal("delivery before save:", err)
		}
		saved = &gamemodel.Game{}
		if err := json.Unmarshal(data, saved); err != nil {
			t.Fatal(err)
		}
		if saved.Players[0].Stats[gamemodel.StatHealth] != "New health" {
			t.Fatal("old cards persisted before delivery")
		}
	})
	bot.onInteraction(session, rerollInteraction("health"))
	assertInteractionResponses(t, *calls, true, "Delivered: 2\nNot linked: 1\nNot delivered: 1")
	if len(*sent) != 2 || (*sent)[0].content != formatStats(saved.Players[0]) {
		t.Fatal("sent cards differ from saved snapshot")
	}
	updated := bot.store.games["guild"]
	if updated.Players[1].Stats[gamemodel.StatHealth] != "New health" {
		t.Fatal("DM failure rolled back reroll")
	}
	if updated.Players[0].Stats[gamemodel.StatProfession] != oldProfession {
		t.Fatal("reroll changed unrelated stat")
	}
}

func TestInvalidLifecycleCommandsDoNotDeliverOrChangeGame(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		setup         func(*gamemodel.Game)
		target        string
		immediate     bool
	}{
		{"send before deal", "send", func(g *gamemodel.Game) { g.Dealt = false }, "", false},
		{"send empty game", "send", func(g *gamemodel.Game) { g.Players = nil }, "", false},
		{"start before deal", "start", func(g *gamemodel.Game) { g.Dealt = false }, "", false},
		{"start empty game", "start", func(g *gamemodel.Game) { g.Players = nil }, "", false},
		{"start incomplete", "start", func(g *gamemodel.Game) { delete(g.Players[0].Stats, gamemodel.StatHealth) }, "", false},
		{"start equal facts", "start", func(g *gamemodel.Game) {
			g.Players[0].Stats[gamemodel.StatFact1] = g.Players[0].Stats[gamemodel.StatFact2]
		}, "", false},
		{"reroll before start", "reroll", func(g *gamemodel.Game) {}, "health", false},
		{"reroll invalid group", "reroll", func(g *gamemodel.Game) { g.Started = true }, "gender", true},
		{"reroll all rejected", "reroll", func(g *gamemodel.Game) { g.Started = true }, "all", true},
		{"reroll missing pool", "reroll", func(g *gamemodel.Game) { g.Started = true; delete(g.Pools, "health") }, "health", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			tc.setup(bot.store.games["guild"])
			before := gameJSON(t, bot.store.games["guild"])
			sent := mockDelivery(t, bot, session, "", func() { t.Fatal("delivery for invalid operation") })
			i := commandInteraction(tc.command)
			if tc.command == "reroll" {
				i = rerollInteraction(tc.target)
			}
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, !tc.immediate, "")
			if len(*sent) != 0 || gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("invalid command changed game or sent cards")
			}
		})
	}
}

func TestLifecycleSaveFailuresDoNotDeliverOrChangeState(t *testing.T) {
	for _, command := range []string{"start", "reroll", "regenerate", "reset"} {
		t.Run(command, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			linkDeliveryPlayers(bot)
			game := bot.store.games["guild"]
			if command == "reroll" {
				game.Started = true
				game.Pools["health"] = []string{"New health"}
			}
			before := gameJSON(t, game)
			bot.store.dir = filepath.Join(t.TempDir(), "missing")
			mockDelivery(t, bot, session, "", func() { t.Fatal("delivery despite save failure") })
			i := commandInteraction(command)
			if command == "reroll" {
				i = rerollInteraction("health")
			}
			if command == "regenerate" {
				setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "target", Type: discordgo.ApplicationCommandOptionString, Value: "health"})
			}
			if command == "reset" {
				setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "confirm", Type: discordgo.ApplicationCommandOptionBoolean, Value: true})
			}
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, true, "Error:")
			if gameJSON(t, bot.store.games["guild"]) != before {
				t.Fatal("save failure changed game")
			}
		})
	}
}

func TestResetConfirmation(t *testing.T) {
	for _, value := range []any{true, false, "true", nil} {
		t.Run(strings.TrimSpace(stringValue(value)), func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			bot.store.games["guild"].Started = true
			before := gameJSON(t, bot.store.games["guild"])
			i := commandInteraction("reset")
			if value != nil {
				setCommandOptions(i, &discordgo.ApplicationCommandInteractionDataOption{Name: "confirm", Type: discordgo.ApplicationCommandOptionBoolean, Value: value})
			}
			bot.onInteraction(session, i)
			if value == true {
				assertInteractionResponses(t, *calls, true, "reset successfully")
				restored, err := NewStore(bot.store.dir)
				if err != nil {
					t.Fatal(err)
				}
				game := restored.games["guild"]
				if len(game.Players) != 0 || len(game.Pools) != 0 || game.Dealt || game.Started {
					t.Fatal("reset did not clear saved game")
				}
			} else {
				assertInteractionResponses(t, *calls, false, "")
				if gameJSON(t, bot.store.games["guild"]) != before {
					t.Fatal("unconfirmed reset changed game")
				}
			}
		})
	}
}
func stringValue(v any) string { data, _ := json.Marshal(v); return string(data) }

func TestLifecycleAdminPermissionsAndPing(t *testing.T) {
	for _, command := range []string{"send", "start", "reroll", "reset"} {
		t.Run(command, func(t *testing.T) {
			bot, session, calls := newHandlerTest(t)
			bot.store = nil
			i := commandInteraction(command)
			i.Member.Permissions = 0
			bot.onInteraction(session, i)
			assertInteractionResponses(t, *calls, false, "not authorized")
		})
	}
	bot, session, calls := newHandlerTest(t)
	bot.onInteraction(session, commandInteraction("ping"))
	assertInteractionResponses(t, *calls, false, "Pong!")
}

func TestBulkRegistrationAndReadyRetry(t *testing.T) {
	session, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	session.Client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "PUT" || !strings.HasSuffix(req.URL.Path, "/applications/application/guilds/guild/commands") {
			t.Fatalf("not bulk overwrite: %s %s", req.Method, req.URL.Path)
		}
		var registered []*discordgo.ApplicationCommand
		if err := json.NewDecoder(req.Body).Decode(&registered); err != nil {
			t.Fatal(err)
		}
		if len(registered) != len(commands) {
			t.Fatal("missing commands")
		}
		for _, command := range registered {
			if command.Name == "reroll" {
				for _, choice := range command.Options[0].Choices {
					if choice.Value == "gender" || choice.Value == "fact1" {
						t.Fatal("individual stat in reroll choices")
					}
				}
			}
		}
		if calls == 1 {
			return fakeHTTPResponse(400, `{"message":"registration failed","code":50035}`), nil
		}
		return fakeHTTPResponse(200, "[]"), nil
	})}
	var output bytes.Buffer
	old := log.Writer()
	log.SetOutput(&output)
	t.Cleanup(func() { log.SetOutput(old) })
	bot := &Bot{Config: config.Config{GuildID: "guild"}}
	ready := &discordgo.Ready{User: &discordgo.User{ID: "application", Username: "bot"}}
	bot.onReady(session, ready)
	if !strings.Contains(output.String(), "will retry") {
		t.Fatal("registration failure not logged")
	}
	bot.onReady(session, ready)
	if calls != 2 {
		t.Fatal("Ready did not retry registration")
	}
}

func TestSendCardSplitsLongDM(t *testing.T) {
	bot, session, _ := newHandlerTest(t)
	p := bot.store.games["guild"].Players[0]
	p.Stats[gamemodel.StatHealth] = strings.Repeat("я🐱", 2200)
	sent := mockDelivery(t, bot, session, "", nil)
	if err := sendCard(session, p); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, message := range *sent {
		got.WriteString(message.content)
	}
	if len(*sent) < 2 || got.String() != formatStats(p) {
		t.Fatal("long card lost content")
	}
}

func TestDMChannelFailureContinuesDelivery(t *testing.T) {
	bot, session, _ := newHandlerTest(t)
	linkDeliveryPlayers(bot)
	sent := mockDelivery(t, bot, session, "", nil)
	base := session.Client.Transport
	session.Client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.HasSuffix(req.URL.Path, "/users/@me/channels") {
			body, err := io.ReadAll(req.Body)
			if err != nil {
				t.Fatal(err)
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			if strings.Contains(string(body), `"b"`) {
				return fakeHTTPResponse(403, `{"message":"Forbidden","code":50007}`), nil
			}
		}
		return base.RoundTrip(req)
	})
	report, err := app.New(bot.store, NewSender(session)).Send("guild")
	if err != nil {
		t.Fatal(err)
	}
	if report.Delivered != 2 || len(report.Failed) != 1 || len(report.Unlinked) != 1 || len(*sent) != 2 {
		t.Fatalf("unexpected delivery report: %s", formatDeliveryReport(report))
	}
}

func TestRerollMissingTarget(t *testing.T) {
	bot, session, calls := newHandlerTest(t)
	before := gameJSON(t, bot.store.games["guild"])
	bot.onInteraction(session, commandInteraction("reroll"))
	assertInteractionResponses(t, *calls, false, "provide a target")
	if gameJSON(t, bot.store.games["guild"]) != before {
		t.Fatal("missing target changed game")
	}
}
