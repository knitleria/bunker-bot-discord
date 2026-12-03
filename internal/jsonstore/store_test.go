package jsonstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bunker_bot_discord/internal/game"
)

func savedStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update("guild", func(g *game.Game) error {
		if err := g.Upload(exampleConfig(t)); err != nil {
			return err
		}
		g.Players = preparedGame(t).Players
		if err := g.Generate(false, "all", testRNG(1)); err != nil {
			return err
		}
		g.Players[0].DiscordID = "owner"
		g.Started = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStoreRoundTripAndAtomicReplace(t *testing.T) {
	s := savedStore(t)
	if err := s.Update("guild", func(g *game.Game) error { g.Players[0].Stats[game.StatHealth] = "changed"; return nil }); err != nil {
		t.Fatal(err)
	}
	restored, err := NewStore(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if gameJSON(t, restored.games["guild"]) != gameJSON(t, s.games["guild"]) {
		t.Fatal("restored game differs")
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "guild.json" {
		t.Fatal("temporary files left behind")
	}
	// A leftover temp file from an interrupted write must not be loaded as a game.
	if err := os.WriteFile(filepath.Join(s.dir, ".guild-interrupted.tmp"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(s.dir); err != nil {
		t.Fatal("temporary file affected startup:", err)
	}
}

func TestStoreRollbackOnCallbackErrorAndPanic(t *testing.T) {
	for _, panics := range []bool{false, true} {
		t.Run(fmt.Sprint(panics), func(t *testing.T) {
			s := savedStore(t)
			before := gameJSON(t, s.games["guild"])
			path := filepath.Join(s.dir, "guild.json")
			disk, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			failure := errors.New("callback failed")
			func() {
				defer func() {
					r := recover()
					if panics && r != "callback panic" {
						t.Fatalf("panic not propagated: %v", r)
					}
				}()
				err := s.Update("guild", func(g *game.Game) error {
					g.Players[0].Nickname = "changed"
					g.Players[0].Stats[game.StatHealth] = "changed"
					g.Pools["health"][0] = "changed"
					g.Started = false
					if panics {
						panic("callback panic")
					}
					return failure
				})
				if !errors.Is(err, failure) {
					t.Fatalf("callback error lost: %v", err)
				}
			}()
			if !s.mu.TryLock() {
				t.Fatal("panic retained store lock")
			}
			s.mu.Unlock()
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(disk) || gameJSON(t, s.games["guild"]) != before {
				t.Fatal("failed callback changed memory or file")
			}
		})
	}
}

func TestStoreSaveFailurePreservesPreviousFile(t *testing.T) {
	s := savedStore(t)
	before := gameJSON(t, s.games["guild"])
	path := filepath.Join(s.dir, "guild.json")
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s.dir = filepath.Join(t.TempDir(), "missing")
	if err := s.Update("guild", func(g *game.Game) error { g.Players[0].Stats[game.StatHealth] = "changed"; return nil }); err == nil {
		t.Fatal("expected write error")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(disk) || gameJSON(t, s.games["guild"]) != before {
		t.Fatal("save failure changed previous data")
	}
}

func TestStoreRenameFailureCleansTemporaryFile(t *testing.T) {
	s := savedStore(t)
	before := gameJSON(t, s.games["guild"])
	s.dir = t.TempDir()
	target := filepath.Join(s.dir, "guild.json")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(target, "existing")
	if err := os.WriteFile(marker, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Update("guild", func(g *game.Game) error { g.Players[0].Nickname = "changed"; return nil }); err == nil {
		t.Fatal("expected rename failure")
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || string(data) != "keep" || gameJSON(t, s.games["guild"]) != before {
		t.Fatal("rename failure damaged existing data or leaked temporary file")
	}
}

func TestStoreIsolatesReadAndUpdateReferences(t *testing.T) {
	s := savedStore(t)
	var retained *game.Game
	externalPool := []string{"Healthy", "Asthma"}
	if err := s.Update("guild", func(g *game.Game) error { g.Pools["health"] = externalPool; retained = g; return nil }); err != nil {
		t.Fatal(err)
	}
	before := gameJSON(t, s.games["guild"])
	externalPool[0] = "external mutation"
	retained.Players[0].Stats[game.StatHealth] = "external mutation"
	retained.Players[0].Nickname = "external mutation"
	retained.Pools["facts"][0] = "external mutation"
	var snapshot *game.Game
	if err := s.Read("guild", func(g *game.Game) error { snapshot = g; return nil }); err != nil {
		t.Fatal(err)
	}
	snapshot.Players[0].Stats[game.StatHealth] = "read mutation"
	snapshot.Players[0].Nickname = "read mutation"
	snapshot.Pools["facts"][0] = "read mutation"
	if gameJSON(t, s.games["guild"]) != before {
		t.Fatal("external references mutated store")
	}
	restored, err := NewStore(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if gameJSON(t, restored.games["guild"]) != before {
		t.Fatal("file differs from committed snapshot")
	}
}

func TestFailedUpdateDoesNotCreateGame(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update("new", func(g *game.Game) error { return errors.New("failed") }); err == nil {
		t.Fatal("expected error")
	}
	if len(s.games) != 0 {
		t.Fatal("failed update created an in-memory game")
	}
	if err := s.Read("new", func(g *game.Game) error { g.Started = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(s.games) != 0 {
		t.Fatal("read created an in-memory game")
	}
}

func TestReadCallbackDoesNotHoldLock(t *testing.T) {
	s := savedStore(t)
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		s.Read("guild", func(g *game.Game) error { close(entered); <-release; return nil })
	}()
	<-entered
	updated := make(chan error, 1)
	go func() {
		updated <- s.Update("guild", func(g *game.Game) error { g.Players[0].Stats[game.StatHealth] = "changed"; return nil })
	}()
	select {
	case err := <-updated:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("read callback blocked update")
	}
	close(release)
	<-done
}

func TestConcurrentStoreUpdatesAndSnapshots(t *testing.T) {
	s := savedStore(t)
	if err := s.Update("guild", func(g *game.Game) error { g.Players[0].Stats[game.StatHealth] = "0"; return nil }); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := 0; i < 10; i++ {
				if err := s.Update("guild", func(g *game.Game) error {
					n, err := strconv.Atoi(g.Players[0].Stats[game.StatHealth])
					if err != nil {
						return err
					}
					g.Players[0].Stats[game.StatHealth] = strconv.Itoa(n + 1)
					return nil
				}); err != nil {
					t.Error(err)
				}
				s.Read("guild", func(g *game.Game) error {
					g.Players[0].Stats[game.StatHealth] = "snapshot only"
					g.Pools["health"][0] = "snapshot only"
					return nil
				})
			}
		}()
	}
	workers.Wait()
	restored, err := NewStore(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if restored.games["guild"].Players[0].Stats[game.StatHealth] != "40" {
		t.Fatal("lost concurrent updates")
	}
}

func TestConcurrentJoinsRespectLimit(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update("guild", func(g *game.Game) error { return g.Upload(exampleConfig(t)) }); err != nil {
		t.Fatal(err)
	}
	var successes atomic.Int32
	var workers sync.WaitGroup
	for n := 0; n < game.MaxPlayers+8; n++ {
		workers.Add(1)
		go func(n int) {
			defer workers.Done()
			if err := s.Update("guild", func(g *game.Game) error {
				_, err := g.Join(fmt.Sprint(n), fmt.Sprint(n), testRNG(int64(n)))
				return err
			}); err == nil {
				successes.Add(1)
			}
		}(n)
	}
	workers.Wait()
	if successes.Load() != int32(game.MaxPlayers) {
		t.Fatalf("accepted %d joins", successes.Load())
	}
	restored, err := NewStore(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(restored.games["guild"].Players) != game.MaxPlayers {
		t.Fatal("saved roster exceeds limit")
	}
	if err := restored.games["guild"].ValidateCards(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRejectsInvalidGamesWithoutLeakingContents(t *testing.T) {
	cf := exampleConfig(t)
	valid := preparedGame(t)
	if err := valid.Generate(false, "all", testRNG(1)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data string
	}{
		{"syntax", `{"players":["PRIVATE-CONTENT"`},
		{"wrong type", `{"players":"PRIVATE-CONTENT"}`},
		{"null", `null`},
		{"null player", `{"players":[null]}`},
		{"empty active", `{"started":true}`},
		{"null dealt", `{"dealt":null}`},
		{"invalid pools", func() string { g := game.Clone(valid); delete(g.Pools, "facts"); return gameJSON(t, g) }()},
		{"duplicate nickname", func() string {
			g := game.Clone(valid)
			g.Players[1].Nickname = g.Players[0].Nickname
			return gameJSON(t, g)
		}()},
		{"duplicate ID", func() string {
			g := game.Clone(valid)
			g.Players[0].DiscordID = "same"
			g.Players[1].DiscordID = "same"
			return gameJSON(t, g)
		}()},
		{"incomplete card", func() string {
			g := game.Clone(valid)
			delete(g.Players[0].Stats, game.StatHealth)
			return gameJSON(t, g)
		}()},
		{"undealt with cards", func() string { g := game.Clone(valid); g.Dealt = false; return gameJSON(t, g) }()},
		{"started undealt", func() string {
			g := &game.Game{Players: preparedGame(t).Players, Pools: cf.Pools, Started: true}
			return gameJSON(t, g)
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "guild.json"), []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := NewStore(dir)
			if err == nil || !strings.Contains(err.Error(), "guild.json") || strings.Contains(err.Error(), "PRIVATE-CONTENT") {
				t.Fatalf("unsafe or missing error: %v", err)
			}
		})
	}
}

func TestLegacySaveCompatibility(t *testing.T) {
	for _, state := range []string{"uploaded", "dealt", "started", "partial", "reset"} {
		t.Run(state, func(t *testing.T) {
			g := preparedGame(t)
			if state == "dealt" || state == "started" {
				if err := g.Generate(false, "all", testRNG(1)); err != nil {
					t.Fatal(err)
				}
			}
			if state == "started" {
				g.Started = true
			}
			if state == "partial" {
				g.Players[0].Stats[game.StatHealth] = "Healthy"
			}
			if state == "reset" {
				g = &game.Game{}
			}
			data := strings.Replace(gameJSON(t, g), `,"dealt":false`, "", 1)
			data = strings.Replace(data, `,"dealt":true`, "", 1)
			decoded, err := decodeSavedGame([]byte(data))
			if state == "partial" {
				if err == nil {
					t.Fatal("legacy partial cards accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Dealt != (state == "dealt" || state == "started") || decoded.Started != (state == "started") {
				t.Fatal("legacy state inferred incorrectly")
			}
		})
	}
}

func TestPoolsOnlyLobbyAndJoinedCardsSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update("guild", func(g *game.Game) error { return g.Upload(exampleConfig(t)) }); err != nil {
		t.Fatal(err)
	}
	s, err = NewStore(dir)
	if err != nil {
		t.Fatal("pools-only lobby cannot be loaded:", err)
	}
	if len(s.games["guild"].Players) != 0 || s.games["guild"].Dealt {
		t.Fatal("lobby unexpectedly contains players")
	}
	if err := s.Update("guild", func(g *game.Game) error { _, err := g.Join("first", "first", testRNG(1)); return err }); err != nil {
		t.Fatal(err)
	}
	first := s.games["guild"].Players[0].Clone()
	s, err = NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update("guild", func(g *game.Game) error { _, err := g.Join("second", "second", testRNG(2)); return err }); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, s.games["guild"].Players[0]) {
		t.Fatal("new join after restart changed existing card")
	}
	if err := s.games["guild"].ValidateCards(); err != nil {
		t.Fatal(err)
	}
}
