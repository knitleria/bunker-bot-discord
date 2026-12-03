package game

import (
	"encoding/json"
	"os"
	"testing"
)

func exampleConfig(t *testing.T) *ConfigFile {
	t.Helper()
	data, err := os.ReadFile("../../testdata/config.example.json")
	if err != nil {
		t.Fatal(err)
	}
	cf, err := ParseConfigFile(data)
	if err != nil {
		t.Fatal(err)
	}
	return cf
}

func exampleGame(t *testing.T) *Game {
	t.Helper()
	return &Game{Players: []*Player{{Nickname: "Иван", Stats: map[string]string{}}, {Nickname: "Мария", Stats: map[string]string{}}, {Nickname: "Олег", Stats: map[string]string{}}, {Nickname: "Анна", Stats: map[string]string{}}}, Pools: exampleConfig(t).Pools}
}

func TestParseConfigNeedsOnlyPools(t *testing.T) {
	cf := exampleConfig(t)
	data, err := json.Marshal(cf)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseConfigFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Pools) != 8 {
		t.Fatal("pools-only config not accepted")
	}
	g := &Game{}
	if err := g.Upload(parsed); err != nil {
		t.Fatal(err)
	}
	if len(g.Players) != 0 || g.Dealt {
		t.Fatal("upload created predefined players")
	}
}

func TestParseConfigRequiresEveryPool(t *testing.T) {
	for _, key := range []string{"gender", "age", "fertility", "health", "profession", "hobby", "baggage", "facts"} {
		t.Run(key, func(t *testing.T) {
			cf := exampleConfig(t)
			delete(cf.Pools, key)
			data, err := json.Marshal(cf)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseConfigFile(data); err == nil {
				t.Fatalf("accepted config without %s", key)
			}
		})
	}
}

func TestParseConfigNormalizesInput(t *testing.T) {
	cf := exampleConfig(t)
	cf.Pools["health"] = []string{" Здоров ", "Здоров", "Астма"}
	data, err := json.Marshal(cf)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseConfigFile(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Pools) != 8 || len(parsed.Pools["health"]) != 2 || parsed.Pools["health"][0] != "Здоров" {
		t.Fatalf("unexpected normalized pools: %v", parsed.Pools)
	}

}

func TestParseConfigRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name   string
		change func(*ConfigFile)
	}{
		{"no pools", func(c *ConfigFile) { c.Pools = nil }},
		{"missing pool", func(c *ConfigFile) { delete(c.Pools, "age") }},
		{"empty pool", func(c *ConfigFile) { c.Pools["hobby"] = []string{} }},
		{"blank value", func(c *ConfigFile) { c.Pools["health"] = []string{"Здоров", " \n"} }},
		{"one distinct fact", func(c *ConfigFile) { c.Pools["facts"] = []string{"Факт", " Факт "} }},
		{"old fact pools", func(c *ConfigFile) {
			delete(c.Pools, "facts")
			c.Pools["fact1"] = []string{"A"}
			c.Pools["fact2"] = []string{"B"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cf := exampleConfig(t)
			tc.change(cf)
			data, err := json.Marshal(cf)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseConfigFile(data); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	for _, data := range []string{"null", "{", "{}"} {
		if _, err := ParseConfigFile([]byte(data)); err == nil {
			t.Fatalf("accepted invalid config %q", data)
		}
	}
}
