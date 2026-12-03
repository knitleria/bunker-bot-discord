package discordbot

import (
	"errors"
	"fmt"
	"strings"

	"bunker_bot_discord/internal/app"
	"bunker_bot_discord/internal/game"

	"github.com/bwmarrin/discordgo"
)

func deliveryReason(err error) string {
	var rest *discordgo.RESTError
	if errors.As(err, &rest) {
		if rest.Message != nil && rest.Message.Code == 50007 {
			return "direct messages are closed or unavailable"
		}
		if rest.Message != nil {
			return fmt.Sprintf("Discord error %d", rest.Message.Code)
		}
	}
	return "Discord request failed"
}

func sendCard(s *discordgo.Session, p *game.Player) error {
	channel, err := s.UserChannelCreate(p.DiscordID)
	if err != nil {
		return err
	}
	for _, content := range splitResponse(formatStats(p)) {
		if _, err := s.ChannelMessageSend(channel.ID, content); err != nil {
			return err
		}
	}
	return nil
}

type Sender struct{ session *discordgo.Session }

func NewSender(session *discordgo.Session) *Sender { return &Sender{session: session} }
func (sender *Sender) Send(p *game.Player) error {
	if err := sendCard(sender.session, p); err != nil {
		return fmt.Errorf("%s", deliveryReason(err))
	}
	return nil
}
func formatDeliveryReport(report app.DeliveryReport) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Delivered: %d\nNot linked: %d\nNot delivered: %d", report.Delivered, len(report.Unlinked), len(report.Failed))
	if len(report.Unlinked) > 0 {
		fmt.Fprintf(&out, "\nNot linked: %s", strings.Join(report.Unlinked, ", "))
	}
	for _, failure := range report.Failed {
		fmt.Fprintf(&out, "\n%s: %s", failure.Nickname, failure.Reason)
	}
	return out.String()
}
