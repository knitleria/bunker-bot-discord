package discordbot

import (
	"encoding/json"
	"math/rand"
	"os"
	"testing"

	gamemodel "bunker_bot_discord/internal/game"
)

func exampleConfig(t *testing.T) *gamemodel.ConfigFile {
	t.Helper()
	data, err := os.ReadFile("../../testdata/config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	cf, err := gamemodel.ParseConfigFile(data)
	if err != nil {
		t.Fatal(err)
	}
	return cf
}

func gameJSON(t *testing.T, g *gamemodel.Game) string {
	t.Helper()
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func testRNG(seed int64) *rand.Rand { return rand.New(rand.NewSource(seed)) }
