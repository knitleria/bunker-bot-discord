package game

// MaxPlayers is the maximum number of participants in one game.
const MaxPlayers = 12

const (
	StatGender     = "gender"
	StatAge        = "age"
	StatFertility  = "fertility"
	StatHealth     = "health"
	StatProfession = "profession"
	StatHobby      = "hobby"
	StatBaggage    = "baggage"
	StatFact1      = "fact1"
	StatFact2      = "fact2"
)

var AllStatKeys = []string{StatGender, StatAge, StatFertility, StatHealth, StatProfession, StatHobby, StatBaggage, StatFact1, StatFact2}
var HumanKeys = map[string]string{
	StatGender:     "Пол",
	StatAge:        "Возраст",
	StatFertility:  "Фертильность",
	StatHealth:     "Здоровье",
	StatProfession: "Профессия",
	StatHobby:      "Хобби",
	StatBaggage:    "Багаж",
	StatFact1:      "Факт 1",
	StatFact2:      "Факт 2",
}

var RerollGroups = map[string][]string{
	"biology":    {StatGender, StatAge, StatFertility},
	"health":     {StatHealth},
	"profession": {StatProfession},
	"hobby":      {StatHobby},
	"baggage":    {StatBaggage},
	"facts":      {StatFact1, StatFact2},
}

var PoolForStat = map[string]string{
	StatGender:     "gender",
	StatAge:        "age",
	StatFertility:  "fertility",
	StatHealth:     "health",
	StatProfession: "profession",
	StatHobby:      "hobby",
	StatBaggage:    "baggage",
	StatFact1:      "facts",
	StatFact2:      "facts",
}

type Player struct {
	Nickname  string            `json:"nickname"`
	DiscordID string            `json:"discord_id"`
	Stats     map[string]string `json:"stats"`
}

func (p *Player) Clone() *Player {
	t := make(map[string]string, len(p.Stats))
	for k, v := range p.Stats {
		t[k] = v
	}
	return &Player{Nickname: p.Nickname, DiscordID: p.DiscordID, Stats: t}
}

type Game struct {
	Players []*Player           `json:"players"`
	Pools   map[string][]string `json:"pools"`
	Dealt   bool                `json:"dealt"`
	Started bool                `json:"started"`
}
