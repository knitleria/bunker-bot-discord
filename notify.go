package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bwmarrin/discordgo"
)

type deliveryFailure struct{ nickname, reason string }
type deliveryReport struct {
	delivered int
	unlinked  []string
	failed    []deliveryFailure
}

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

func sendCard(s *discordgo.Session, p *Player) error {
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

// Players are detached snapshots; no store lock is held during delivery.
func notifyPlayers(s *discordgo.Session, players []*Player) deliveryReport {
	var report deliveryReport
	for _, p := range players {
		if p.DiscordID == "" {
			report.unlinked = append(report.unlinked, p.Nickname)
			continue
		}
		if err := sendCard(s, p); err != nil {
			report.failed = append(report.failed, deliveryFailure{p.Nickname, deliveryReason(err)})
			continue
		}
		report.delivered++
	}
	return report
}

func (report deliveryReport) String() string {
	var out strings.Builder
	fmt.Fprintf(&out, "Delivered: %d\nNot linked: %d\nNot delivered: %d", report.delivered, len(report.unlinked), len(report.failed))
	if len(report.unlinked) > 0 {
		fmt.Fprintf(&out, "\nNot linked: %s", strings.Join(report.unlinked, ", "))
	}
	for _, failure := range report.failed {
		fmt.Fprintf(&out, "\n%s: %s", failure.nickname, failure.reason)
	}
	return out.String()
}

func playerSnapshot(players []*Player) []*Player {
	snapshot := make([]*Player, len(players))
	for i, p := range players {
		snapshot[i] = p.Clone()
	}
	return snapshot
}
