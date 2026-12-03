package jsonstore

import (
	"encoding/json"
	"math/rand"
	"os"
	"testing"

	"bunker_bot_discord/internal/game"
)

func exampleConfig(t *testing.T) *game.ConfigFile {
	t.Helper()
	data, err := os.ReadFile("../../testdata/config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	cf, err := game.ParseConfigFile(data)
	if err != nil {
		t.Fatal(err)
	}
	return cf
}

func preparedGame(t *testing.T) *game.Game {
	t.Helper()
	cf := exampleConfig(t)
	g := &game.Game{}
	if err := g.Upload(cf); err != nil {
		t.Fatal(err)
	}
	g.Players = []*game.Player{{Nickname: "Иван"}, {Nickname: "Мария"}, {Nickname: "Олег"}, {Nickname: "Анна"}}
	for _, p := range g.Players {
		p.Stats = map[string]string{}
	}
	return g
}

func gameJSON(t *testing.T, g *game.Game) string {
	t.Helper()
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func testRNG(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }
