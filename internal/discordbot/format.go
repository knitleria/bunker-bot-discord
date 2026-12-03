package discordbot

import (
	"fmt"
	"strings"

	"bunker_bot_discord/internal/game"
)

func formatStats(p *game.Player) string {
	s := p.Stats
	var b strings.Builder
	b.WriteString("Твоя карточка\n\n")
	fmt.Fprintf(&b, "Биология: %s, %s, %s \n", s[game.StatGender], s[game.StatAge], s[game.StatFertility])
	fmt.Fprintf(&b, "Здоровье: %s \n", s[game.StatHealth])
	fmt.Fprintf(&b, "Профессия: %s \n", s[game.StatProfession])
	fmt.Fprintf(&b, "Хобби: %s \n", s[game.StatHobby])
	fmt.Fprintf(&b, "Багаж: %s \n", s[game.StatBaggage])
	fmt.Fprintf(&b, "Факт 1: %s \n", s[game.StatFact1])
	fmt.Fprintf(&b, "Факт 2: %s \n", s[game.StatFact2])

	return b.String()
}

func formatBoard(players []*game.Player) string {
	if len(players) == 0 {
		return "Нет игроков. Вызови команду /upload"
	}
	var b strings.Builder
	b.WriteString("Карточки игроков\n\n")
	for _, p := range players {
		fmt.Fprintf(&b, "%s: %s\n", p.Nickname, formatStats(p))
	}
	return b.String()
}
