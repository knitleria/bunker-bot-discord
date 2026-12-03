package jsonstore

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"bunker_bot_discord/internal/game"
)

type Store struct {
	mu    sync.Mutex
	dir   string
	games map[string]*game.Game
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	s := &Store{
		dir:   dir,
		games: make(map[string]*game.Game),
	}
	if err := s.loadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadAll() error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dir, entry.Name()))
		if err != nil {
			return err
		}
		g, err := decodeSavedGame(data)
		if err != nil {
			return fmt.Errorf("load %s: %w", entry.Name(), err)
		}
		s.games[strings.TrimSuffix(entry.Name(), ".json")] = g
	}
	return nil
}

func (s *Store) saveLocked(guildID string, g *game.Game) error {
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(s.dir, "."+guildID+"-*.tmp")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, filepath.Join(s.dir, guildID+".json"))
}

func (s *Store) Update(guildID string, f func(*game.Game) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidate := game.Clone(s.games[guildID])
	if err := f(candidate); err != nil {
		return err
	}
	// The callback may retain its argument or assign objects supplied by a caller.
	// Publish a detached copy only after the atomic file replacement succeeds.
	committed := game.Clone(candidate)
	if err := s.saveLocked(guildID, committed); err != nil {
		return err
	}
	s.games[guildID] = committed
	return nil
}

func (s *Store) Read(guildID string, f func(*game.Game) error) error {
	s.mu.Lock()
	snapshot := game.Clone(s.games[guildID])
	s.mu.Unlock()
	return f(snapshot)
}

// Legacy saves without dealt infer it only from complete cards. Partial cards
// and contradictory explicit states are rejected instead of silently repaired.
func decodeSavedGame(data []byte) (*game.Game, error) {
	var g *game.Game
	if err := json.Unmarshal(data, &g); err != nil || g == nil {
		return nil, fmt.Errorf("invalid JSON game")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("invalid JSON game")
	}
	raw, explicit := fields["dealt"]
	if explicit && string(raw) == "null" {
		return nil, fmt.Errorf("invalid dealt state")
	}
	if len(g.Players) == 0 && len(g.Pools) == 0 {
		if g.Dealt || g.Started {
			return nil, fmt.Errorf("empty game has active state")
		}
		return g, nil
	}
	if len(g.Players) > 0 {
		if err := game.ValidatePlayers(g.Players); err != nil {
			return nil, fmt.Errorf("invalid players")
		}
	}
	pools, err := game.NormalizePools(g.Pools, game.RequiredPools)
	if err != nil {
		return nil, fmt.Errorf("invalid pools")
	}
	g.Pools = pools
	hasStats := false
	for _, p := range g.Players {
		p.Nickname = strings.TrimSpace(p.Nickname)
		p.DiscordID = strings.TrimSpace(p.DiscordID)
		if len(p.Stats) > 0 {
			hasStats = true
		}
	}
	if !explicit {
		g.Dealt = hasStats
	}
	if g.Started && !g.Dealt {
		return nil, fmt.Errorf("started game has no cards")
	}
	if g.Dealt {
		if err := g.ValidateCards(); err != nil {
			return nil, fmt.Errorf("invalid cards")
		}
	} else if hasStats {
		return nil, fmt.Errorf("undealt game contains cards")
	}
	return g, nil
}
