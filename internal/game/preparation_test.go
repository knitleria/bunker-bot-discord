package game

import (
	"encoding/json"
	"reflect"
	"testing"
)

func preparedGame(t *testing.T) *Game {
	t.Helper()
	cf := exampleConfig(t)
	g := &Game{}
	if err := g.Upload(cf); err != nil {
		t.Fatal(err)
	}
	g.Players = exampleGame(t).Players
	for _, p := range g.Players {
		p.Stats = map[string]string{}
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
	if err := g.Generate(false, "all", testRNG(1)); err != nil {
		t.Fatal(err)
	}
	if !g.Dealt {
		t.Fatal("generation did not mark cards dealt")
	}
	before := gameJSON(t, g)
	if err := g.Generate(false, "all", testRNG(2)); err == nil {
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
	if err := g.Generate(true, "health", testRNG(2)); err != nil {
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
	if err := g.SetStat(" иВАН ", StatProfession, "  Пилот  "); err != nil {
		t.Fatal(err)
	}
	if g.Players[0].Stats[StatProfession] != "Пилот" {
		t.Fatal("manual edit not applied")
	}
	if err := g.Generate(true, "all", testRNG(3)); err != nil {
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
		{"regenerate before deal", func(g *Game) {}, func(g *Game) error { return g.Generate(true, "all", testRNG(1)) }},
		{"setstat before deal", func(g *Game) {}, func(g *Game) error { return g.SetStat("Иван", StatHealth, "Healthy") }},
		{"unknown group", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.Generate(true, "gender", testRNG(1)) }},
		{"generate after start", func(g *Game) { g.Started = true }, func(g *Game) error { return g.Generate(false, "all", testRNG(1)) }},
		{"regenerate after start", func(g *Game) { g.Started = true; g.Dealt = true }, func(g *Game) error { return g.Generate(true, "all", testRNG(1)) }},
		{"setstat after start", func(g *Game) { g.Started = true; g.Dealt = true }, func(g *Game) error { return g.SetStat("Иван", StatHealth, "Healthy") }},
		{"upload after start", func(g *Game) { g.Started = true }, func(g *Game) error { return g.Upload(exampleConfig(t)) }},
		{"unknown stat", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.SetStat("Иван", "invalid", "value") }},
		{"missing player", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.SetStat("missing", StatHealth, "value") }},
		{"blank value", func(g *Game) { g.Dealt = true }, func(g *Game) error { return g.SetStat("Иван", StatHealth, " \t") }},
		{"same first fact", func(g *Game) { g.Dealt = true; g.Players[0].Stats[StatFact2] = "fact" }, func(g *Game) error { return g.SetStat("Иван", StatFact1, " fact ") }},
		{"same second fact", func(g *Game) { g.Dealt = true; g.Players[0].Stats[StatFact1] = "fact" }, func(g *Game) error { return g.SetStat("Иван", StatFact2, "fact") }},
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

func TestUploadClearsPlayersAndCards(t *testing.T) {
	g := preparedGame(t)
	if err := g.Generate(false, "all", testRNG(1)); err != nil {
		t.Fatal(err)
	}
	if err := g.Upload(exampleConfig(t)); err != nil {
		t.Fatal(err)
	}
	if len(g.Players) != 0 || g.Dealt || g.Started {
		t.Fatal("upload retained players or cards")
	}
}
