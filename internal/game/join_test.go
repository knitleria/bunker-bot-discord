package game

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func emptyLobby(t *testing.T) *Game {
	t.Helper()
	g := &Game{}
	if err := g.Upload(exampleConfig(t)); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestJoinCreatesCardWithoutPredefinedPlayers(t *testing.T) {
	g := emptyLobby(t)
	p, err := g.Join(" New player ", "user", testRNG(1))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Players) != 1 || !g.Dealt || p.Nickname != "New player" || p.DiscordID != "user" {
		t.Fatal("join did not register player")
	}
	if err := g.ValidateCards(); err != nil {
		t.Fatal(err)
	}
	p.Stats[StatHealth] = "external change"
	if g.Players[0].Stats[StatHealth] == "external change" {
		t.Fatal("returned card aliases game")
	}
}

func TestJoinLimitAndIdempotency(t *testing.T) {
	g := emptyLobby(t)
	for i := 0; i < MaxPlayers; i++ {
		before := Clone(g)
		if _, err := g.Join(fmt.Sprint(i), fmt.Sprint(i), testRNG(int64(i))); err != nil {
			t.Fatalf("join %d: %v", i+1, err)
		}
		if !reflect.DeepEqual(g.Players[:i], before.Players) && i > 0 {
			t.Fatal("join changed existing cards")
		}
	}
	before := gameJSON(t, g)
	if _, err := g.Join("extra", "extra", testRNG(1)); err == nil || !strings.Contains(err.Error(), fmt.Sprint(MaxPlayers)) {
		t.Fatalf("expected limit error, got %v", err)
	}
	if gameJSON(t, g) != before {
		t.Fatal("over-limit join changed game")
	}
	original := g.Players[0].Clone()
	repeated, err := g.Join("renamed account", original.DiscordID, testRNG(99))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(repeated, original) || gameJSON(t, g) != before {
		t.Fatal("repeat join consumed slot or rerolled card")
	}
	g.Started = true
	before = gameJSON(t, g)
	if _, err := g.Join("renamed", original.DiscordID, nil); err == nil || !strings.Contains(err.Error(), "already started") {
		t.Fatalf("repeat join after start should be blocked: %v", err)
	}
	if gameJSON(t, g) != before {
		t.Fatal("rejected repeat join changed game")
	}
}

func TestJoinRejectsInputWithoutMutation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		setup     func(*Game)
		nick, id  string
		nilRandom bool
	}{
		{"not configured", func(g *Game) { g.Pools = nil }, "Alice", "a", false},
		{"empty user ID", func(g *Game) {}, "Alice", " ", false},
		{"empty nickname", func(g *Game) {}, " ", "a", false},
		{"nil randomness", func(g *Game) {}, "Alice", "a", true},
		{"started", func(g *Game) { g.Started = true }, "Alice", "a", false},
		{"missing facts", func(g *Game) { delete(g.Pools, "facts") }, "Alice", "a", false},
		{"one fact", func(g *Game) { g.Pools["facts"] = []string{"same", "same"} }, "Alice", "a", false},
		{"occupied nickname", func(g *Game) {
			if _, err := g.Join("Alice", "owner", testRNG(1)); err != nil {
				t.Fatal(err)
			}
		}, " aLICE ", "other", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := emptyLobby(t)
			tc.setup(g)
			before := gameJSON(t, g)
			rng := testRNG(1)
			if tc.nilRandom {
				rng = nil
			}
			if _, err := g.Join(tc.nick, tc.id, rng); err == nil {
				t.Fatal("expected join rejection")
			}
			if gameJSON(t, g) != before {
				t.Fatal("rejected join changed game")
			}
		})
	}
}

func TestJoinDrawsDistinctAndBalancedValues(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		g := emptyLobby(t)
		g.Pools["facts"] = []string{"A", "B", "C"}
		for i := 0; i < MaxPlayers; i++ {
			if _, err := g.Join(fmt.Sprint(i), fmt.Sprint(i), testRNG(seed+int64(i))); err != nil {
				t.Fatal(err)
			}
		}
		counts := map[string]int{}
		for _, p := range g.Players {
			if p.Stats[StatFact1] == p.Stats[StatFact2] {
				t.Fatal("equal facts")
			}
			counts[p.Stats[StatFact1]]++
			counts[p.Stats[StatFact2]]++
		}
		for _, count := range counts {
			if count < 2*MaxPlayers/3 || count > (2*MaxPlayers+2)/3 {
				t.Fatalf("unbalanced facts: %v", counts)
			}
		}
	}
	g := emptyLobby(t)
	for _, pool := range RequiredPools {
		values := make([]string, 2*MaxPlayers)
		for i := range values {
			values[i] = fmt.Sprint(i)
		}
		g.Pools[pool] = values
	}
	for i := 0; i < MaxPlayers; i++ {
		if _, err := g.Join(fmt.Sprint(i), fmt.Sprint(i), testRNG(int64(i))); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range AllStatKeys {
		seen := map[string]bool{}
		for _, p := range g.Players {
			keys := []string{key}
			if key == StatFact1 {
				keys = []string{StatFact1, StatFact2}
			}
			for _, k := range keys {
				value := p.Stats[k]
				if seen[value] {
					t.Fatalf("duplicate %s: %s", k, value)
				}
				seen[value] = true
			}
		}
	}
}
