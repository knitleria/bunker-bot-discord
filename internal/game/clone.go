package game

// Clone preserves nil values while detaching every mutable field.
func Clone(g *Game) *Game {
	if g == nil {
		return &Game{}
	}
	out := &Game{Started: g.Started, Dealt: g.Dealt}
	if g.Players != nil {
		out.Players = make([]*Player, len(g.Players))
		for i, p := range g.Players {
			if p != nil {
				out.Players[i] = p.Clone()
				if p.Stats == nil {
					out.Players[i].Stats = nil
				}
			}
		}
	}
	if g.Pools != nil {
		out.Pools = make(map[string][]string, len(g.Pools))
		for key, values := range g.Pools {
			if values == nil {
				out.Pools[key] = nil
			} else {
				out.Pools[key] = append([]string{}, values...)
			}
		}
	}
	return out
}
