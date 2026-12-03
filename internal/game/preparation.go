package game

import (
	"fmt"
	"math/rand"
	"strings"
)

func (g *Game) Upload(cf *ConfigFile) error {
	if g.Started {
		return fmt.Errorf("game already started; reset it before uploading")
	}
	if cf == nil {
		return fmt.Errorf("config is required")
	}
	pools, err := NormalizePools(cf.Pools, RequiredPools)
	if err != nil {
		return err
	}
	g.Players = nil
	g.Pools = pools
	g.Dealt, g.Started = false, false
	return nil
}

func (g *Game) Generate(regenerate bool, target string, rng *rand.Rand) error {
	if g.Started {
		return fmt.Errorf("game already started")
	}
	if regenerate && !g.Dealt {
		return fmt.Errorf("cards have not been generated; players must use /join first")
	}
	if !regenerate && g.Dealt {
		return fmt.Errorf("cards already generated; use /regenerate")
	}
	if err := RerollGroup(g.Players, target, g.Pools, rng); err != nil {
		return err
	}
	g.Dealt = true
	return nil
}

func (g *Game) SetStat(nickname, stat, value string) error {
	if g.Started {
		return fmt.Errorf("game already started")
	}
	if !g.Dealt {
		return fmt.Errorf("cards have not been generated; players must use /join first")
	}
	if _, ok := PoolForStat[stat]; !ok {
		return fmt.Errorf("unknown stat: %q", stat)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("stat value must not be empty")
	}
	p := FindPlayer(g, strings.TrimSpace(nickname))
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

// Join creates one card without changing the cards already held by players.
// Before start, repeating Join returns the current card, even at capacity.
func (g *Game) Join(nickname, userID string, rng *rand.Rand) (*Player, error) {
	if g.Started {
		return nil, fmt.Errorf("game already started; use /mystats to view your card")
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, fmt.Errorf("Discord user ID is required")
	}
	for _, p := range g.Players {
		if p != nil && p.DiscordID == userID {
			return p.Clone(), nil
		}
	}
	if len(g.Players) >= MaxPlayers {
		return nil, fmt.Errorf("maximum number of players (%d) reached", MaxPlayers)
	}
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		return nil, fmt.Errorf("nickname is required")
	}
	if len(g.Players) > 0 {
		if err := g.ValidateCards(); err != nil {
			return nil, err
		}
	}
	if FindPlayer(g, nickname) != nil {
		return nil, fmt.Errorf("nickname is already used by another player")
	}
	pools, err := NormalizePools(g.Pools, RequiredPools)
	if err != nil {
		return nil, fmt.Errorf("upload valid pools before joining: %w", err)
	}
	if rng == nil {
		return nil, fmt.Errorf("random source is required")
	}
	p := &Player{Nickname: nickname, DiscordID: userID, Stats: map[string]string{}}
	for _, key := range AllStatKeys {
		pool := PoolForStat[key]
		counts := make(map[string]int)
		for _, existing := range g.Players {
			if pool == "facts" {
				counts[existing.Stats[StatFact1]]++
				counts[existing.Stats[StatFact2]]++
			} else {
				counts[existing.Stats[key]]++
			}
		}
		excluded := ""
		if key == StatFact2 {
			excluded = p.Stats[StatFact1]
			counts[excluded]++
		}
		least := int(^uint(0) >> 1)
		var candidates []string
		for _, value := range pools[pool] {
			if value == excluded {
				continue
			}
			if counts[value] < least {
				least = counts[value]
				candidates = nil
			}
			if counts[value] == least {
				candidates = append(candidates, value)
			}
		}
		p.Stats[key] = candidates[rng.Intn(len(candidates))]
	}
	g.Players = append(g.Players, p)
	g.Dealt = true
	return p.Clone(), nil
}
