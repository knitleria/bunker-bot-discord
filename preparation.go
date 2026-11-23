package main

import (
	"fmt"
	"math/rand"
	"strings"
)

func (g *Game) upload(cf *ConfigFile) error {
	if g.Started {
		return fmt.Errorf("game already started; reset it before uploading")
	}
	g.Players = make([]*Player, len(cf.Players))
	for i, p := range cf.Players {
		g.Players[i] = p.Clone()
		g.Players[i].Stats = map[string]string{}
	}
	g.Pools = cf.Pools
	g.Dealt, g.Started = false, false
	return nil
}

func (g *Game) generate(regenerate bool, target string, rng *rand.Rand) error {
	if g.Started {
		return fmt.Errorf("game already started")
	}
	if regenerate && !g.Dealt {
		return fmt.Errorf("cards have not been generated; use /generate first")
	}
	if !regenerate && g.Dealt {
		return fmt.Errorf("cards already generated; use /regenerate")
	}
	if err := rerollGroup(g.Players, target, g.Pools, rng); err != nil {
		return err
	}
	g.Dealt = true
	return nil
}

func (g *Game) setStat(nickname, stat, value string) error {
	if g.Started {
		return fmt.Errorf("game already started")
	}
	if !g.Dealt {
		return fmt.Errorf("cards have not been generated; use /generate first")
	}
	if _, ok := PoolForStat[stat]; !ok {
		return fmt.Errorf("unknown stat: %q", stat)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("stat value must not be empty")
	}
	p := findPlayer(g, strings.TrimSpace(nickname))
	if p == nil {
		return fmt.Errorf("player not found")
	}
	other := ""
	if stat == StatFact1 {
		other = StatFact2
	} else if stat == StatFact2 {
		other = StatFact1
	}
	if other != "" && value == strings.TrimSpace(p.Stats[other]) {
		return fmt.Errorf("a player's facts must differ")
	}
	if p.Stats == nil {
		p.Stats = map[string]string{}
	}
	p.Stats[stat] = value
	return nil
}

func (g *Game) join(nickname, userID string) error {
	p := findPlayer(g, strings.TrimSpace(nickname))
	if p == nil {
		return fmt.Errorf("you are not a player in this game")
	}
	if userID == "" {
		return fmt.Errorf("Discord user ID is required")
	}
	if p.DiscordID == userID {
		return nil
	}
	if g.Started {
		return fmt.Errorf("game already started; new bindings are disabled")
	}
	if p.DiscordID != "" {
		return fmt.Errorf("nickname is already linked to another account")
	}
	for _, player := range g.Players {
		if player.DiscordID == userID {
			return fmt.Errorf("your account is already linked to another player")
		}
	}
	p.DiscordID = userID
	return nil
}
