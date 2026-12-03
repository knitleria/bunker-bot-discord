package game

import (
	"fmt"
	"math/rand"
	"strings"
)

func (g *Game) ValidateCards() error {
	if err := ValidatePlayers(g.Players); err != nil {
		return err
	}
	if !g.Dealt {
		return fmt.Errorf("cards have not been generated; players must use /join first")
	}
	for _, p := range g.Players {
		for _, key := range AllStatKeys {
			if strings.TrimSpace(p.Stats[key]) == "" {
				return fmt.Errorf("incomplete card for %s", p.Nickname)
			}
		}
		if strings.TrimSpace(p.Stats[StatFact1]) == strings.TrimSpace(p.Stats[StatFact2]) {
			return fmt.Errorf("facts must differ for %s", p.Nickname)
		}
	}
	return nil
}

func (g *Game) Start() ([]string, error) {
	if err := g.ValidateCards(); err != nil {
		return nil, err
	}
	var unlinked []string
	for _, p := range g.Players {
		if p.DiscordID == "" {
			unlinked = append(unlinked, p.Nickname)
		}
	}
	g.Started = true
	return unlinked, nil
}
func (g *Game) Reroll(target string, rng *rand.Rand) error {
	if !g.Started {
		return fmt.Errorf("game has not started")
	}
	if err := g.ValidateCards(); err != nil {
		return err
	}
	if _, ok := RerollGroups[target]; !ok {
		return fmt.Errorf("unknown reroll group: %q", target)
	}
	return RerollGroup(g.Players, target, g.Pools, rng)
}
