package app

import (
	"errors"
	"reflect"
	"testing"

	"bunker_bot_discord/internal/game"
)

type memoryStore struct {
	games     map[string]*game.Game
	fail      error
	committed bool
}

func (s *memoryStore) Read(id string, f func(*game.Game) error) error {
	return f(game.Clone(s.games[id]))
}
func (s *memoryStore) Update(id string, f func(*game.Game) error) error {
	candidate := game.Clone(s.games[id])
	if err := f(candidate); err != nil {
		return err
	}
	if s.fail != nil {
		return s.fail
	}
	s.games[id] = game.Clone(candidate)
	s.committed = true
	return nil
}

type senderFunc func(*game.Player) error

func (f senderFunc) Send(p *game.Player) error { return f(p) }

func testService(t *testing.T) (*Service, *memoryStore) {
	t.Helper()
	pools := map[string][]string{
		"gender": {"M", "F"}, "age": {"30", "40"}, "fertility": {"Yes", "No"},
		"health": {"Healthy", "Asthma"}, "profession": {"Doctor", "Teacher"},
		"hobby": {"Chess", "Running"}, "baggage": {"Radio", "Knife"}, "facts": {"First", "Second", "Third", "Fourth"},
	}
	store := &memoryStore{games: map[string]*game.Game{}}
	svc := New(store, senderFunc(func(*game.Player) error { return nil }))
	if err := svc.Upload("guild", &game.ConfigFile{Pools: pools}); err != nil {
		t.Fatal(err)
	}
	return svc, store
}

func TestServiceFullLifecycle(t *testing.T) {
	svc, store := testService(t)
	if _, _, err := svc.Join("guild", "Alice", "a"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Join("guild", "Bob", "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Regenerate("guild", "all"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetStat("guild", "Alice", game.StatProfession, "Pilot"); err != nil {
		t.Fatal(err)
	}
	player, err := svc.MyStats("guild", "a")
	if err != nil || player.Stats[game.StatProfession] != "Pilot" {
		t.Fatalf("manual card not returned: %v", err)
	}
	player.Stats[game.StatProfession] = "external change"
	player, err = svc.MyStats("guild", "a")
	if err != nil || player.Stats[game.StatProfession] != "Pilot" {
		t.Fatal("returned card mutated store")
	}
	if _, err := svc.Regenerate("guild", "health"); err != nil {
		t.Fatal(err)
	}
	store.games["guild"].Players = append(store.games["guild"].Players, &game.Player{Nickname: "Carol", Stats: store.games["guild"].Players[0].Clone().Stats})
	unlinked, err := svc.Start("guild")
	if err != nil || !reflect.DeepEqual(unlinked, []string{"Carol"}) {
		t.Fatalf("start result: %v %v", unlinked, err)
	}
	before := game.Clone(store.games["guild"])
	sent := 0
	svc.sender = senderFunc(func(p *game.Player) error {
		sent++
		if p.DiscordID == "b" {
			return errors.New("closed DMs")
		}
		return nil
	})
	report, err := svc.Send("guild")
	if err != nil || report.Delivered != 1 || len(report.Failed) != 1 || len(report.Unlinked) != 1 || sent != 2 {
		t.Fatalf("unexpected report: %+v, %v", report, err)
	}
	if !reflect.DeepEqual(before, store.games["guild"]) {
		t.Fatal("send changed saved cards")
	}
	report, err = svc.Reroll("guild", "biology")
	if err != nil || report.Delivered != 1 || len(report.Failed) != 1 {
		t.Fatalf("reroll result: %+v %v", report, err)
	}
	if err := svc.Reset("guild"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := svc.Snapshot("guild")
	if err != nil || snapshot.Dealt || snapshot.Started || len(snapshot.Players) != 0 || len(snapshot.Pools) != 0 {
		t.Fatal("reset did not clear game")
	}
}

func TestRerollDoesNotSendOnCommitFailure(t *testing.T) {
	svc, store := testService(t)
	if _, _, err := svc.Join("guild", "Alice", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Regenerate("guild", "all"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Start("guild"); err != nil {
		t.Fatal(err)
	}
	before := game.Clone(store.games["guild"])
	failure := errors.New("disk failed")
	store.fail = failure
	svc.sender = senderFunc(func(*game.Player) error { t.Fatal("sent before successful commit"); return nil })
	if _, err := svc.Reroll("guild", "health"); !errors.Is(err, failure) {
		t.Fatalf("commit error lost: %v", err)
	}
	if !reflect.DeepEqual(before, store.games["guild"]) {
		t.Fatal("failed commit changed state")
	}
}

func TestRerollSendsCommittedSnapshotAfterConcurrentReset(t *testing.T) {
	svc, store := testService(t)
	for _, binding := range []struct{ nick, id string }{{"Alice", "a"}, {"Bob", "b"}} {
		if _, _, err := svc.Join("guild", binding.nick, binding.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Regenerate("guild", "all"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Start("guild"); err != nil {
		t.Fatal(err)
	}
	store.games["guild"].Pools["health"] = []string{"New health"}
	store.committed = false
	count := 0
	svc.sender = senderFunc(func(p *game.Player) error {
		if !store.committed {
			t.Fatal("delivery before commit")
		}
		if p.Stats[game.StatHealth] != "New health" {
			t.Fatal("sent stale card")
		}
		if count == 0 {
			if err := svc.Reset("guild"); err != nil {
				t.Fatal(err)
			}
		}
		count++
		return nil
	})
	report, err := svc.Reroll("guild", "health")
	if err != nil || count != 2 || report.Delivered != 2 {
		t.Fatalf("snapshot lost after reset: %+v %v", report, err)
	}
	if len(store.games["guild"].Players) != 0 {
		t.Fatal("concurrent reset did not persist")
	}
}

func TestServiceRejectsInvalidStatesWithoutSending(t *testing.T) {
	svc, _ := testService(t)
	svc.sender = senderFunc(func(*game.Player) error { t.Fatal("sent invalid card"); return nil })
	if _, err := svc.Send("guild"); err == nil {
		t.Fatal("sent before deal")
	}
	if _, err := svc.Reroll("guild", "health"); err == nil {
		t.Fatal("reroll before start")
	}
	if _, err := svc.MyStats("guild", "missing"); err == nil {
		t.Fatal("returned someone else's card")
	}
	svc.sender = senderFunc(func(*game.Player) error { return nil })
	if _, _, err := svc.Join("guild", "Alice", "a"); err != nil {
		t.Fatal(err)
	}
	if p, err := svc.MyStats("guild", "a"); err != nil || len(p.Stats) != len(game.AllStatKeys) {
		t.Fatal("join did not create card")
	}
}

func TestJoinSaveFailureDoesNotReturnOrPublishCard(t *testing.T) {
	svc, store := testService(t)
	before := game.Clone(store.games["guild"])
	failure := errors.New("save failed")
	store.fail = failure
	p, _, err := svc.Join("guild", "Alice", "a")
	if !errors.Is(err, failure) || p != nil {
		t.Fatalf("returned card after failed save: %v %v", p, err)
	}
	if !reflect.DeepEqual(store.games["guild"], before) {
		t.Fatal("failed save published player")
	}
}

func TestRegenerateSendsCommittedSnapshotAfterReset(t *testing.T) {
	svc, store := testService(t)
	for _, binding := range []struct{ nick, id string }{{"Alice", "a"}, {"Bob", "b"}} {
		if _, _, err := svc.Join("guild", binding.nick, binding.id); err != nil {
			t.Fatal(err)
		}
	}
	store.games["guild"].Pools["health"] = []string{"New health"}
	store.committed = false
	var delivered []*game.Player
	svc.sender = senderFunc(func(p *game.Player) error {
		if !store.committed || p.Stats[game.StatHealth] != "New health" {
			t.Fatal("delivery did not use committed updated card")
		}
		delivered = append(delivered, p.Clone())
		if len(delivered) == 1 {
			if !reflect.DeepEqual(p, store.games["guild"].Players[0]) {
				t.Fatal("delivered card differs from saved card")
			}
			if err := svc.Reset("guild"); err != nil {
				t.Fatal(err)
			}
		}
		return nil
	})
	report, err := svc.Regenerate("guild", "health")
	if err != nil || report.Delivered != 2 || len(delivered) != 2 || delivered[1].DiscordID != "b" {
		t.Fatalf("snapshot lost after reset: %+v %v", report, err)
	}
	if len(store.games["guild"].Players) != 0 {
		t.Fatal("delivery overwrote concurrent reset")
	}
}

func TestRegenerateFailuresDoNotDeliverOrChangeState(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		setup        func(*memoryStore)
	}{
		{"not dealt", "health", func(s *memoryStore) { s.games["guild"].Dealt = false }},
		{"started", "health", func(s *memoryStore) { s.games["guild"].Started = true }},
		{"invalid target", "unknown", func(*memoryStore) {}},
		{"save failed", "health", func(s *memoryStore) { s.fail = errors.New("disk failed") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := testService(t)
			if _, _, err := svc.Join("guild", "Alice", "a"); err != nil {
				t.Fatal(err)
			}
			tc.setup(store)
			before := game.Clone(store.games["guild"])
			svc.sender = senderFunc(func(*game.Player) error {
				t.Fatal("sent cards despite regeneration failure")
				return nil
			})
			report, err := svc.Regenerate("guild", tc.target)
			if err == nil || !reflect.DeepEqual(report, DeliveryReport{}) {
				t.Fatalf("expected failure without delivery: %+v %v", report, err)
			}
			if !reflect.DeepEqual(before, store.games["guild"]) {
				t.Fatal("failed regeneration changed saved state")
			}
		})
	}
}
