package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"
)

func (g *Game) validateCards() error {
	if err := validatePlayers(g.Players); err != nil {
		return err
	}
	if !g.Dealt {
		return fmt.Errorf("cards have not been generated; use /generate first")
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

func (b *Bot) onSend(r *interactionResponder) {
	if !b.requireAdmin(r) {
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	var players []*Player
	if err := b.store.Read(r.interaction.GuildID, func(g *Game) error {
		if err := g.validateCards(); err != nil {
			return err
		}
		players = playerSnapshot(g.Players)
		return nil
	}); err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	r.editResponse(notifyPlayers(r.session, players).String())
}

func (b *Bot) onStart(r *interactionResponder) {
	if !b.requireAdmin(r) {
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	var unlinked []string
	if err := b.store.Update(r.interaction.GuildID, func(g *Game) error {
		if err := g.validateCards(); err != nil {
			return err
		}
		for _, p := range g.Players {
			if p.DiscordID == "" {
				unlinked = append(unlinked, p.Nickname)
			}
		}
		g.Started = true
		return nil
	}); err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	msg := "Game started."
	if len(unlinked) > 0 {
		msg += " Not linked: " + strings.Join(unlinked, ", ")
	}
	r.editResponse(msg)
}

func (b *Bot) onReroll(r *interactionResponder) {
	if !b.requireAdmin(r) {
		return
	}
	target, ok := stringOption(r.interaction, "target")
	if !ok {
		r.respond("Please provide a target group.")
		return
	}
	if _, ok := RerollGroups[target]; !ok {
		r.respond("Unknown reroll group.")
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	var players []*Player
	if err := b.store.Update(r.interaction.GuildID, func(g *Game) error {
		if !g.Started {
			return fmt.Errorf("game has not started")
		}
		if err := g.validateCards(); err != nil {
			return err
		}
		if err := rerollGroup(g.Players, target, g.Pools, rand.New(rand.NewSource(time.Now().UnixNano()))); err != nil {
			return err
		}
		players = playerSnapshot(g.Players)
		return nil
	}); err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	r.editResponse("Cards rerolled and saved.\n" + notifyPlayers(r.session, players).String())
}

func (b *Bot) onReset(r *interactionResponder) {
	if !b.requireAdmin(r) {
		return
	}
	option := options(r.interaction)["confirm"]
	if option == nil || option.Type != discordgo.ApplicationCommandOptionBoolean {
		r.respond("Please provide confirm:true to reset.")
		return
	}
	confirm, ok := option.Value.(bool)
	if !ok {
		r.respond("Please provide a boolean confirmation.")
		return
	}
	if !confirm {
		r.respond("Reset cancelled.")
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	if err := b.store.Update(r.interaction.GuildID, func(g *Game) error { *g = Game{}; return nil }); err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	r.editResponse("Game reset successfully.")
}
