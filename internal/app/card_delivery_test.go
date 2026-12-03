package app

import (
	"errors"
	"reflect"
	"testing"

	"bunker_bot_discord/internal/game"
)

func singleCardCommands() []struct {
	name, recipient string
	run             func(*Service) (DeliveryReport, error)
} {
	return []struct {
		name, recipient string
		run             func(*Service) (DeliveryReport, error)
	}{
		{"join", "Carol", func(s *Service) (DeliveryReport, error) {
			_, report, err := s.Join("guild", "Carol", "c")
			return report, err
		}},
		{"setstat", "Alice", func(s *Service) (DeliveryReport, error) {
			return s.SetStat("guild", " Alice ", game.StatProfession, " Pilot ")
		}},
	}
}

func TestSingleCardCommandsSaveBeforeDeliveryAndKeepCardAfterClosedDM(t *testing.T) {
	for _, command := range singleCardCommands() {
		t.Run(command.name, func(t *testing.T) {
			svc, store := testService(t)
			for _, binding := range []struct{ nick, id string }{{"Alice", "a"}, {"Bob", "b"}} {
				if _, _, err := svc.Join("guild", binding.nick, binding.id); err != nil {
					t.Fatal(err)
				}
			}
			bob := store.games["guild"].Players[1].Clone()
			store.committed = false
			var delivered []*game.Player
			svc.sender = senderFunc(func(p *game.Player) error {
				if !store.committed || !reflect.DeepEqual(p, game.FindPlayer(store.games["guild"], command.recipient)) {
					t.Fatal("delivery did not use the committed card")
				}
				delivered = append(delivered, p.Clone())
				return errors.New("closed DMs")
			})
			report, err := command.run(svc)
			if err != nil || len(delivered) != 1 || report.Delivered != 0 || len(report.Failed) != 1 || report.Failed[0].Nickname != command.recipient {
				t.Fatalf("wrong delivery result: %+v, %v, sent %+v", report, err, delivered)
			}
			saved := game.FindPlayer(store.games["guild"], command.recipient)
			if !reflect.DeepEqual(saved, delivered[0]) || !reflect.DeepEqual(bob, store.games["guild"].Players[1]) {
				t.Fatal("DM failure rolled back card or changed another player")
			}
			card, err := svc.MyStats("guild", saved.DiscordID)
			if err != nil || !reflect.DeepEqual(card, saved) {
				t.Fatal("saved card is unavailable after closed DM")
			}
		})
	}
}

func TestSingleCardCommandsDoNotSendOnSaveFailureOrAfterStart(t *testing.T) {
	for _, command := range singleCardCommands() {
		for _, failure := range []string{"save failure", "started"} {
			t.Run(command.name+"/"+failure, func(t *testing.T) {
				svc, store := testService(t)
				if _, _, err := svc.Join("guild", "Alice", "a"); err != nil {
					t.Fatal(err)
				}
				if failure == "started" {
					if _, err := svc.Start("guild"); err != nil {
						t.Fatal(err)
					}
				} else {
					store.fail = errors.New("disk failed")
				}
				before := game.Clone(store.games["guild"])
				svc.sender = senderFunc(func(*game.Player) error {
					t.Fatal("delivery after failed command")
					return nil
				})
				report, err := command.run(svc)
				if err == nil || !reflect.DeepEqual(report, DeliveryReport{}) || !reflect.DeepEqual(before, store.games["guild"]) {
					t.Fatalf("failed command changed game or returned delivery: %+v %v", report, err)
				}
			})
		}
	}
}

func TestRepeatJoinDeliversCurrentCardWithoutRegenerating(t *testing.T) {
	svc, store := testService(t)
	if _, _, err := svc.Join("guild", "Alice", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetStat("guild", "Alice", game.StatProfession, "Pilot"); err != nil {
		t.Fatal(err)
	}
	before := game.Clone(store.games["guild"])
	var delivered *game.Player
	svc.sender = senderFunc(func(p *game.Player) error { delivered = p.Clone(); return nil })
	player, report, err := svc.Join("guild", "renamed account", "a")
	if err != nil || report.Delivered != 1 || !reflect.DeepEqual(player, before.Players[0]) || !reflect.DeepEqual(delivered, player) || !reflect.DeepEqual(before, store.games["guild"]) {
		t.Fatalf("repeat join changed current card or failed delivery: %+v %+v %v", player, report, err)
	}
}
