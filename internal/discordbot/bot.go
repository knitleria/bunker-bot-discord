package discordbot

import (
	"fmt"
	"log"

	"bunker_bot_discord/internal/app"
	"bunker_bot_discord/internal/config"

	"github.com/bwmarrin/discordgo"
)

type Bot struct {
	Config  config.Config
	service *app.Service
}

func New(cfg config.Config, service *app.Service) *Bot { return &Bot{Config: cfg, service: service} }
func (b *Bot) Register(session *discordgo.Session) {
	session.AddHandler(b.onInteraction)
	session.AddHandler(b.onReady)
}
func (b *Bot) onReady(s *discordgo.Session, r *discordgo.Ready) {
	fmt.Println("Logged in as", r.User.Username)
	if err := registerCommands(s, r.User.ID, b.Config.GuildID); err != nil {
		log.Printf("Command registration failed; will retry on the next Ready event or restart: %v", err)
		return
	}
	fmt.Println("Commands registered")
}
