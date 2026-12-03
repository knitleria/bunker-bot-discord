package discordbot

import (
	"strings"

	"bunker_bot_discord/internal/game"

	"github.com/bwmarrin/discordgo"
)

func (b *Bot) onSend(r *interactionResponder) {
	if !b.requireAdmin(r) {
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	report, err := b.service.Send(r.interaction.GuildID)
	if err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	r.editResponse(formatDeliveryReport(report))
}

func (b *Bot) onStart(r *interactionResponder) {
	if !b.requireAdmin(r) {
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	unlinked, err := b.service.Start(r.interaction.GuildID)
	if err != nil {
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
	if _, ok := game.RerollGroups[target]; !ok {
		r.respond("Unknown reroll group.")
		return
	}
	if err := r.deferResponse(); err != nil {
		return
	}
	report, err := b.service.Reroll(r.interaction.GuildID, target)
	if err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	r.editResponse("Cards rerolled and saved.\n" + formatDeliveryReport(report))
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
	if err := b.service.Reset(r.interaction.GuildID); err != nil {
		r.editResponse("Error: " + err.Error())
		return
	}
	r.editResponse("Game reset successfully.")
}
