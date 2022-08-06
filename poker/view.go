package poker

type SeatView struct {
	Stack     Chips `json:"stack"`
	Committed Chips `json:"committed"`
	Round     Chips `json:"round"`
	Folded    bool  `json:"folded"`
	Hole      Cards `json:"hole"`
	HoleCount int   `json:"holeCount"`
	Exposed   Cards `json:"exposed"`
	DrawCount []int `json:"drawCount"`
	Discarded Cards `json:"discarded,omitempty"`
}

type View struct {
	Profile    Profile     `json:"profile"`
	Phase      Phase       `json:"phase"`
	Street     int         `json:"street"`
	Actor      int         `json:"actor"`
	Viewer     int         `json:"viewer"`
	Button     int         `json:"button"`
	Pot        Chips       `json:"pot"`
	Stakes     Stakes      `json:"stakes"`
	Board      Cards       `json:"board"`
	Seats      []SeatView  `json:"seats"`
	Legal      Legal       `json:"legal"`
	Events     []Event     `json:"events"`
	Settlement *Settlement `json:"settlement,omitempty"`
}

func (h *Hand) Observe(viewer int) View {
	v := View{Profile: h.profile, Phase: h.phase, Street: h.street, Actor: h.actor, Viewer: viewer,
		Button: h.setup.Button, Pot: h.pot(), Stakes: h.setup.Stakes, Board: h.board.Clone(),
		Seats: make([]SeatView, len(h.seats)), Legal: Legal{Moves: []Move{}}, Events: []Event{}}
	showdown := h.phase == Complete && h.active() > 1
	for i, s := range h.seats {
		v.Seats[i] = SeatView{Stack: s.stack, Committed: s.committed, Round: s.round, Folded: s.folded,
			HoleCount: len(s.hole), Exposed: s.exposed.Clone(), DrawCount: append([]int{}, s.drawCount...)}
		if i == viewer || showdown && !s.folded {
			v.Seats[i].Hole = s.hole.Clone()
		}
		if i == viewer && s.dropped != 0 {
			for c := Card(0); c < 52; c++ {
				if s.dropped.contains(c) {
					v.Seats[i].Discarded = append(v.Seats[i].Discarded, c)
				}
			}
		}
	}
	if h.actor >= 0 && h.actor == viewer {
		v.Legal = h.legal()
	}
	for _, event := range h.events {
		event.Cards = event.Cards.Clone()
		v.Events = append(v.Events, event)
	}
	if h.settlement != nil {
		s := h.settlement
		v.Settlement = &Settlement{Pots: make([]Pot, len(s.Pots)), Refund: append([]Chips{}, s.Refund...),
			Paid: append([]Chips{}, s.Paid...)}
		for i, p := range s.Pots {
			p.Eligible = append([]int{}, p.Eligible...)
			p.PrimaryWinners = append([]int{}, p.PrimaryWinners...)
			p.SplitWinners = append([]int{}, p.SplitWinners...)
			p.Awards = append([]Chips{}, p.Awards...)
			v.Settlement.Pots[i] = p
		}
	}
	return v
}

type Replay struct {
	Revision  string     `json:"revision"`
	Setup     Setup      `json:"setup"`
	Seed      uint64     `json:"seed,string"`
	Decisions []Decision `json:"decisions"`
}

// Replay is a privileged post-hand record. It allows deck reconstruction.
func (h *Hand) Replay() (Replay, bool) {
	if h.phase != Complete {
		return Replay{}, false
	}
	replay := Replay{"riverglass-replay-v1", h.setup, h.seed, make([]Decision, len(h.decisions))}
	replay.Setup.Stacks = append([]Chips{}, h.setup.Stacks...)
	replay.Setup.DeckPrefix = h.setup.DeckPrefix.Clone()
	for i, decision := range h.decisions {
		decision.Action.Indices = append([]int{}, decision.Action.Indices...)
		replay.Decisions[i] = decision
	}
	return replay, true
}
