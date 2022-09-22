package poker

const PublicHistoryHands = 16

// PublicHistory retains complete-hand observations. A window advances once
// per finished hand, regardless of how many actions that hand contained.
type PublicHistory struct {
	samples [PublicHistoryHands]Tendencies
	count   int
	next    int
}

func (h *PublicHistory) Add(observation Tendencies) {
	h.samples[h.next] = observation
	h.next = (h.next + 1) % PublicHistoryHands
	h.count = min(h.count+1, PublicHistoryHands)
}

func (h PublicHistory) Hands() int { return h.count }

func (h PublicHistory) Tendencies() Tendencies {
	var sum Tendencies
	for _, s := range h.samples[:h.count] {
		sum.FacedBet += s.FacedBet
		sum.Folds += s.Folds
		sum.Bets += s.Bets
		sum.Draws += s.Draws
		sum.Drawn += s.Drawn
	}
	return sum
}
