// Package app coordinates game transactions and delivery without depending on Discord or files.
package app

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"bunker_bot_discord/internal/game"
)

// Store runs each update atomically and exposes detached snapshots on reads.
// Failed updates must leave both persisted and in-memory state unchanged.
type Store interface {
	Update(string, func(*game.Game) error) error
	Read(string, func(*game.Game) error) error
}

type CardSender interface{ Send(*game.Player) error }

type DeliveryFailure struct{ Nickname, Reason string }
type DeliveryReport struct {
	Delivered int
	Unlinked  []string
	Failed    []DeliveryFailure
}

type Service struct {
	store  Store
	sender CardSender
}

func New(store Store, sender CardSender) *Service { return &Service{store: store, sender: sender} }

func (s *Service) Upload(id string, cf *game.ConfigFile) error {
	return s.store.Update(id, func(g *game.Game) error { return g.Upload(cf) })
}
func (s *Service) Regenerate(id, target string) (DeliveryReport, error) {
	var snapshot *game.Game
	err := s.store.Update(id, func(g *game.Game) error {
		if err := g.Generate(true, target, rand.New(rand.NewSource(time.Now().UnixNano()))); err != nil {
			return err
		}
		snapshot = game.Clone(g)
		return nil
	})
	if err != nil {
		return DeliveryReport{}, err
	}
	return s.deliver(snapshot.Players), nil
}
func (s *Service) Join(id, nickname, userID string) (*game.Player, DeliveryReport, error) {
	var player *game.Player
	err := s.store.Update(id, func(g *game.Game) error {
		var err error
		player, err = g.Join(nickname, userID, rand.New(rand.NewSource(time.Now().UnixNano())))
		return err
	})
	if err != nil {
		return nil, DeliveryReport{}, err
	}
	return player, s.deliver([]*game.Player{player.Clone()}), nil
}
func (s *Service) SetStat(id, nickname, stat, value string) (DeliveryReport, error) {
	var player *game.Player
	err := s.store.Update(id, func(g *game.Game) error {
		if err := g.SetStat(nickname, stat, value); err != nil {
			return err
		}
		player = game.FindPlayer(g, strings.TrimSpace(nickname)).Clone()
		return nil
	})
	if err != nil {
		return DeliveryReport{}, err
	}
	return s.deliver([]*game.Player{player}), nil
}
func (s *Service) Snapshot(id string) (*game.Game, error) {
	var snapshot *game.Game
	err := s.store.Read(id, func(g *game.Game) error { snapshot = game.Clone(g); return nil })
	return snapshot, err
}
func (s *Service) MyStats(id, userID string) (*game.Player, error) {
	g, err := s.Snapshot(id)
	if err != nil {
		return nil, err
	}
	for _, p := range g.Players {
		if p.DiscordID == userID {
			if !g.Dealt {
				return nil, fmt.Errorf("You have not set your stats yet")
			}
			return p, nil
		}
	}
	return nil, fmt.Errorf("You are not a player in this game")
}
func (s *Service) Start(id string) ([]string, error) {
	var unlinked []string
	err := s.store.Update(id, func(g *game.Game) error { var err error; unlinked, err = g.Start(); return err })
	return unlinked, err
}
func (s *Service) Reset(id string) error {
	return s.store.Update(id, func(g *game.Game) error { *g = game.Game{}; return nil })
}
func (s *Service) Send(id string) (DeliveryReport, error) {
	g, err := s.Snapshot(id)
	if err != nil {
		return DeliveryReport{}, err
	}
	if err := g.ValidateCards(); err != nil {
		return DeliveryReport{}, err
	}
	return s.deliver(g.Players), nil
}
func (s *Service) Reroll(id, target string) (DeliveryReport, error) {
	var snapshot *game.Game
	err := s.store.Update(id, func(g *game.Game) error {
		if err := g.Reroll(target, rand.New(rand.NewSource(time.Now().UnixNano()))); err != nil {
			return err
		}
		snapshot = game.Clone(g)
		return nil
	})
	if err != nil {
		return DeliveryReport{}, err
	}
	return s.deliver(snapshot.Players), nil
}
func (s *Service) deliver(players []*game.Player) DeliveryReport {
	var report DeliveryReport
	for _, p := range players {
		if p.DiscordID == "" {
			report.Unlinked = append(report.Unlinked, p.Nickname)
			continue
		}
		if err := s.sender.Send(p); err != nil {
			report.Failed = append(report.Failed, DeliveryFailure{p.Nickname, err.Error()})
			continue
		}
		report.Delivered++
	}
	return report
}
