package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"bunker_bot_discord/internal/app"
	"bunker_bot_discord/internal/config"
	"bunker_bot_discord/internal/discordbot"
	"bunker_bot_discord/internal/jsonstore"

	"github.com/bwmarrin/discordgo"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	discord, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		log.Fatal(err)
	}
	discord.Identify.Intents = discordgo.IntentsGuilds
	store, err := jsonstore.NewStore(cfg.DataDir)
	if err != nil {
		log.Fatal(err)
	}
	bot := discordbot.New(cfg, app.New(store, discordbot.NewSender(discord)))
	bot.Register(discord)

	if err := discord.Open(); err != nil {
		log.Fatal(err)
	}
	defer discord.Close()
	fmt.Println("Bot is now running. Press CTRL-C to exit.")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	fmt.Println("Bot is shutting down...")
}
