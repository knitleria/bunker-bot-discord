package main

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func preparedGame(t *testing.T) *Game {
	t.Helper()
	cf := exampleConfig(t)
	g := &Game{}
	if err := g.upload(cf); err != nil {
		t.Fatal(err)
	}
	return g
}

func gameJSON(t *testing.T, g *Game) string {
	t.Helper()
	data, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPreparationLifecycle(t *testing.T) {
	g := preparedGame(t)
	if g.Dealt || g.Started {
		t.Fatal("upload did not reset state")
	}
	if err := g.generate(false, "all", testRNG(1)); err != nil {
		t.Fatal(err)
	}
	if !g.Dealt {
		t.Fatal("generation did not mark cards dealt")
	}
	before := gameJSON(t, g)
	if err := g.generate(false, "all", testRNG(2)); err == nil {
		t.Fatal("repeated generation allowed")
	}
	if gameJSON(t, g) != before {
		t.Fatal("rejected generation changed cards")
	}
	// A targeted regeneration must preserve all other stats and bindings.
	for _, p := range g.Players {
		p.Stats[StatHealth] = "old health"
	}
	snapshots := make([]*Player, len(g.Players))
	for i, p := range g.Players {
		snapshots[i] = p.Clone()
	}
	if err := g.generate(true, "health", testRNG(2)); err != nil {
		t.Fatal(err)
	}
	for i, p := range g.Players {
		want := snapshots[i]
		if p.Stats[StatHealth] == "old health" {
			t.Fatal("health not regenerated")
		}
		want.Stats[StatHealth] = p.Stats[StatHealth]
		if !reflect.DeepEqual(p, want) {
			t.Fatal("targeted regeneration changed other fields")
		}
	}
	if err := g.setStat(" иВАН ", StatProfession, "  Пилот  "); err != nil {
		t.Fatal(err)
	}
	if g.Players[0].Stats[StatProfession] != "Пилот" {
		t.Fatal("manual edit not applied")
	}
	if err := g.generate(true, "all", testRNG(3)); err != nil {
		t.Fatal(err)
	}
	for _, p := range g.Players {
		for _, key := range AllStatKeys {
			if p.Stats[key] == "" {
				t.Fatal("missing stat")
			}
		}
	}
}

func TestRejectedPreparationLeavesGameUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*Game)
		run   func(*Game) error
	}{
		{"regenerate before deal", func(g *Game) {}, func(g *Game) error { return g.generate(true, "all", testRNG(1)) }},
		{"setstat before deal", func(g *Game) {}, func(g *Game) error { return g.setStat("Иван", StatHealth, "Healthy") }},
		{"unknown group", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.generate(true, "gender", testRNG(1)) }},
		{"generate after start", func(g *Game) { g.Started = true }, func(g *Game) error { return g.generate(false, "all", testRNG(1)) }},
		{"regenerate after start", func(g *Game) { g.Started = true; g.Dealt = true }, func(g *Game) error { return g.generate(true, "all", testRNG(1)) }},
		{"setstat after start", func(g *Game) { g.Started = true; g.Dealt = true }, func(g *Game) error { return g.setStat("Иван", StatHealth, "Healthy") }},
		{"upload after start", func(g *Game) { g.Started = true }, func(g *Game) error { return g.upload(exampleConfig(t)) }},
		{"unknown stat", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.setStat("Иван", "invalid", "value") }},
		{"missing player", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.setStat("missing", StatHealth, "value") }},
		{"blank value", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.setStat("Иван", StatHealth, " \t") }},
		{"same first fact", func(g *Game) { g.Dealt = true; g.Players[0].Stats[StatFact2] = "fact" }, func(g *Game) error { return g.setStat("Иван", StatFact1, " fact ") }},
		{"same second fact", func(g *Game) { g.Dealt = true; g.Players[0].Stats[StatFact1] = "fact" }, func(g *Game) error { return g.setStat("Иван", StatFact2, "fact") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := preparedGame(t)
			tc.setup(g)
			before := gameJSON(t, g)
			if err := tc.run(g); err == nil {
				t.Fatal("expected rejection")
			}
			if gameJSON(t, g) != before {
				t.Fatal("rejected operation changed game")
			}
		})
	}
}

func TestUploadClearsImportedCards(t *testing.T) {
	g := preparedGame(t)
	if err := g.generate(false, "all", testRNG(1)); err != nil {
		t.Fatal(err)
	}
	cf := exampleConfig(t)
	cf.Players[0].Stats = map[string]string{StatHealth: "imported health"}
	if err := g.upload(cf); err != nil {
		t.Fatal(err)
	}
	if g.Dealt || g.Started {
		t.Fatal("upload retained old state")
	}
	for _, p := range g.Players {
		if len(p.Stats) != 0 {
			t.Fatal("upload retained cards")
		}
	}
	if cf.Players[0].Stats[StatHealth] != "imported health" {
		t.Fatal("upload mutated source")
	}
}

func TestJoinBindings(t *testing.T) {
	for _, tc := range []struct {
		name, nick, id string
		started        bool
		wantErr        bool
	}{
		{"new", "Мария", "other", false, false},
		{"own repeated", " иВАН ", "owner", false, false},
		{"occupied", "Иван", "other", false, true},
		{"second player", "Мария", "owner", false, true},
		{"missing", "missing", "other", false, true},
		{"no user ID", "Мария", "", false, true},
		{"after start", "Мария", "other", true, true},
		{"own after start", "Иван", "owner", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := preparedGame(t)
			g.Players[0].DiscordID = "owner"
			g.Started = tc.started
			before := gameJSON(t, g)
			err := g.join(tc.nick, tc.id)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected join error: %v", err)
			}
			if tc.wantErr && gameJSON(t, g) != before {
				t.Fatal("failed join changed bindings")
			}
			if !tc.wantErr && findPlayer(g, map[bool]string{true: "Иван", false: "Мария"}[tc.id == "owner"]).DiscordID != tc.id {
				t.Fatal("binding not saved")
			}
		})
	}
}

func TestPreparationSaveFailurePreservesGame(t *testing.T) {
	for _, operation := range []string{"generate", "regenerate", "setstat", "join", "upload"} {
		t.Run(operation, func(t *testing.T) {
			store, err := NewStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			g := preparedGame(t)
			if operation != "generate" {
				if err := g.generate(false, "all", testRNG(1)); err != nil {
					t.Fatal(err)
				}
			}
			store.games["guild"] = g
			before := gameJSON(t, g)
			store.dir = filepath.Join(t.TempDir(), "missing")
			err = store.Update("guild", func(candidate *Game) error {
				switch operation {
				case "generate":
					return candidate.generate(false, "all", testRNG(2))
				case "regenerate":
					return candidate.generate(true, "all", testRNG(2))
				case "setstat":
					return candidate.setStat("Иван", StatHealth, "custom")
				case "join":
					return candidate.join("Иван", "user")
				default:
					return candidate.upload(exampleConfig(t))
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
	if err := store.Update("guild", func(g *Game) error { return g.generate(false, "all", rand.New(rand.NewSource(1))) }); err != nil {
		t.Fatal(err)
	}
	if err := store.Update("guild", func(g *Game) error { return g.setStat("Иван", StatProfession, "Пилот") }); err != nil {
		t.Fatal(err)
	}
	restored, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.games["guild"].Dealt || restored.games["guild"].Players[0].Stats[StatProfession] != "Пилот" {
		t.Fatal("state not restored")
	}
	if _, err := os.Stat(filepath.Join(dir, "guild.json")); err != nil {
		t.Fatal(err)
	}
}
