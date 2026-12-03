package discordbot

import (
	"os"
	"strings"
	"sync"

	"bunker_bot_discord/internal/app"
	gamemodel "bunker_bot_discord/internal/game"
	"bunker_bot_discord/internal/jsonstore"

	"github.com/bwmarrin/discordgo"
)

// Integration fixture allows existing command scenarios to set initial states
// (including deliberately invalid ones), while successful writes use the real adapter.
type fixtureStore struct {
	mu      sync.Mutex
	dir     string
	diskDir string
	disk    *jsonstore.Store
	games   map[string]*gamemodel.Game
}

func NewStore(dir string) (*fixtureStore, error) {
	disk, err := jsonstore.NewStore(dir)
	if err != nil {
		return nil, err
	}
	s := &fixtureStore{dir: dir, diskDir: dir, disk: disk, games: map[string]*gamemodel.Game{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if err := disk.Read(id, func(g *gamemodel.Game) error { s.games[id] = g; return nil }); err != nil {
			return nil, err
		}
	}
	return s, nil
}
func (s *fixtureStore) Read(id string, f func(*gamemodel.Game) error) error {
	s.mu.Lock()
	snapshot := gamemodel.Clone(s.games[id])
	s.mu.Unlock()
	return f(snapshot)
}
func (s *fixtureStore) Update(id string, f func(*gamemodel.Game) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidate := gamemodel.Clone(s.games[id])
	if err := f(candidate); err != nil {
		return err
	}
	if s.dir != s.diskDir {
		if _, err := os.Stat(s.dir); err != nil {
			return err
		}
	}
	if err := s.disk.Update(id, func(g *gamemodel.Game) error { *g = *candidate; return nil }); err != nil {
		return err
	}
	s.games[id] = gamemodel.Clone(candidate)
	return nil
}

type testBot struct {
	*Bot
	store *fixtureStore
}

func (b *testBot) onInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	b.Bot.service = app.New(b.store, NewSender(s))
	b.Bot.onInteraction(s, i)
}
func playerSnapshot(players []*gamemodel.Player) []*gamemodel.Player {
	return gamemodel.Clone(&gamemodel.Game{Players: players}).Players
}
