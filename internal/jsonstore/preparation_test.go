package jsonstore

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"bunker_bot_discord/internal/game"
)

func TestPreparationSaveFailurePreservesGame(t *testing.T) {
	for _, operation := range []string{"generate", "regenerate", "setstat", "join", "upload"} {
		t.Run(operation, func(t *testing.T) {
			store, err := NewStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			g := preparedGame(t)
			if operation != "generate" {
				if err := g.Generate(false, "all", testRNG(1)); err != nil {
					t.Fatal(err)
				}
			}
			store.games["guild"] = g
			before := gameJSON(t, g)
			store.dir = filepath.Join(t.TempDir(), "missing")
			err = store.Update("guild", func(candidate *game.Game) error {
				switch operation {
				case "generate":
					return candidate.Generate(false, "all", testRNG(2))
				case "regenerate":
					return candidate.Generate(true, "all", testRNG(2))
				case "setstat":
					return candidate.SetStat("Иван", game.StatHealth, "custom")
				case "join":
					_, err := candidate.Join("New player", "user", testRNG(1))
					return err
				default:
					return candidate.Upload(exampleConfig(t))
				}
			})
			if err == nil {
				t.Fatal("expected save failure")
			}
			if gameJSON(t, store.games["guild"]) != before {
				t.Fatal("save failure changed game")
			}
		})
	}
}

func TestPreparationPersistsDealtAndEdits(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	store.games["guild"] = preparedGame(t)
	if err := store.Update("guild", func(g *game.Game) error { return g.Generate(false, "all", rand.New(rand.NewSource(1))) }); err != nil {
		t.Fatal(err)
	}
	if err := store.Update("guild", func(g *game.Game) error { return g.SetStat("Иван", game.StatProfession, "Пилот") }); err != nil {
		t.Fatal(err)
	}
	restored, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.games["guild"].Dealt || restored.games["guild"].Players[0].Stats[game.StatProfession] != "Пилот" {
		t.Fatal("state not restored")
	}
	if _, err := os.Stat(filepath.Join(dir, "guild.json")); err != nil {
		t.Fatal(err)
	}
}
