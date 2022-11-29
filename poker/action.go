package poker

import (
	"fmt"
	"slices"
)

func (h *Hand) Apply(seat int, action Action) error {
	if h.phase == Complete || seat != h.actor {
		return fmt.Errorf("seat %d is not the current actor", seat)
	}
	legal := h.legal()
	if !slices.Contains(legal.Moves, action.Move) {
		return fmt.Errorf("%s is unavailable in %s", action.Move, h.phase)
	}
	if action.Move == Discard {
		if action.To != 0 || len(action.Indices) < legal.MinDiscard || len(action.Indices) > legal.MaxDiscard {
			return fmt.Errorf("discard count outside %d–%d", legal.MinDiscard, legal.MaxDiscard)
		}
		var mask uint8
		for _, index := range action.Indices {
			if index < 0 || index >= len(h.seats[seat].hole) || mask&(1<<index) != 0 {
				return fmt.Errorf("invalid or repeated discard index %d", index)
			}
			mask |= 1 << index
		}
	} else if len(action.Indices) != 0 || action.Move != Raise && action.To != 0 {
		return fmt.Errorf("unexpected action argument")
	}
	if action.Move == Raise {
		if action.To < legal.MinTo || action.To > legal.MaxTo ||
			h.profile.Limit == FixedLimit && action.To != legal.MinTo && action.To != legal.AltTo {
			return fmt.Errorf("raise-to amount %d is unavailable", action.To)
		}
	}
	// Draw shortages can fail under the own-discard constraint. Those
	// transitions commit only after every replacement has been allocated.
	if h.phase == Drawing {
		next := h.fork()
		if err := next.applyValidated(seat, action, legal); err != nil {
			return err
		}
		*h = *next
		return nil
	}
	return h.applyValidated(seat, action, legal)
}

func (h *Hand) applyValidated(i int, action Action, legal Legal) error {
	action.Indices = append([]int{}, action.Indices...)
	h.decisions = append(h.decisions, Decision{i, action})
	s := &h.seats[i]
	event := Event{Kind: "action", Seat: i, Move: action.Move}
	if action.Move == Discard {
		event.Count = len(action.Indices)
		h.record(event)
		return h.submitDiscard(i, action.Indices)
	}
	s.actedAt = h.bet
	switch action.Move {
	case Fold:
		s.folded = true
	case Call:
		event.Amount = h.pay(i, legal.Call, true, "")
	case Raise:
		event.Amount = h.pay(i, action.To-s.round, true, "")
		delta := action.To - h.bet
		raiseUnit := delta
		full := delta >= h.lastRaise
		if h.profile.Limit == FixedLimit {
			unit := max(h.streetBet(), h.lastRaise)
			threshold := (unit + 1) / 2
			if h.profile.Revision != LegacyRules {
				raiseUnit = unit
				delta = action.To - h.limitRaiseBase(unit)
				if legal.AltTo != 0 && delta >= 2*h.streetBet() {
					raiseUnit = 2 * h.streetBet()
				}
			}
			full = delta >= threshold
			if h.incompleteBring {
				full = action.To >= h.streetBet()
				if full {
					h.incompleteBring = false
					raiseUnit = h.streetBet()
				}
			}
		}
		if full {
			h.lastRaise = max(h.lastRaise, raiseUnit)
			h.raises++
			if h.profile.Limit == FixedLimit {
				h.lastLimitWager = action.To
			}
		}
		h.bet, s.actedAt = action.To, action.To
	}
	h.record(event)
	return h.seekBet(h.wrap(i + 1))
}

func (h *Hand) submitDiscard(i int, indices []int) error {
	h.drawRequests[i] = append([]int{}, indices...)
	h.seats[i].drawCount = append(h.seats[i].drawCount, len(indices))
	first := h.wrap(h.setup.Button + 1)
	for off := 1; off < len(h.seats); off++ {
		next := h.wrap(i + off)
		if !h.seats[next].folded && h.drawRequests[next] == nil {
			h.actor = next
			return nil
		}
	}
	requested := make([]int, 0, 30)
	for off := range len(h.seats) {
		seat := h.wrap(first + off)
		s := &h.seats[seat]
		discard := h.drawRequests[seat]
		if len(discard) == 0 {
			continue
		}
		left := make(Cards, 0, len(s.hole)-len(discard))
		for j, c := range s.hole {
			if slices.Contains(discard, j) {
				h.muck = append(h.muck, c)
				s.dropped |= 1 << c
				requested = append(requested, seat)
			} else {
				left = append(left, c)
			}
		}
		s.hole = left
	}
	if h.profile.Family == Draw {
		if err := h.replacements(requested); err != nil {
			return err
		}
	}
	if h.discardNext == 0 {
		h.phase = Betting
		return h.seekBet(h.cycleStart)
	}
	if h.profile.Family == Community {
		h.dealBoard(h.discardNext)
	}
	return h.nextBet(h.discardNext, first)
}

func (h *Hand) replacements(requested []int) error {
	if len(requested) == 0 {
		return nil
	}
	stub := h.deck
	owner, ok := h.replacementPlan(stub, requested)
	if !ok {
		stub = append(stub.Clone(), h.muck...)
		shuffle(h.rng, stub)
		owner, ok = h.replacementPlan(stub, requested)
		if !ok {
			return fmt.Errorf("replacement constraints exhausted for %d cards", len(requested))
		}
		h.muck = nil
		h.record(Event{Kind: "reshuffle", Seat: -1})
	}
	left := stub[:0]
	for j, card := range stub {
		if owner[j] < 0 {
			left = append(left, card)
		} else {
			seat := requested[owner[j]]
			h.seats[seat].hole = append(h.seats[seat].hole, card)
		}
	}
	h.deck = left
	return nil
}

// Greedy assignment preserves stub order when no card has to move between
// seats. The fallback permits earlier slots to move to free a later slot.
func (h *Hand) replacementPlan(stub Cards, requested []int) ([]int, bool) {
	if len(requested) > len(stub) {
		return nil, false
	}
	owner := make([]int, len(stub))
	for j := range owner {
		owner[j] = -1
	}
	var augment func(int, *cardMask) bool
	augment = func(slot int, seen *cardMask) bool {
		dropped := h.seats[requested[slot]].dropped
		for j, card := range stub {
			if owner[j] == -1 && !(dropped | *seen).contains(card) {
				owner[j] = slot
				return true
			}
		}
		for j, card := range stub {
			if (dropped | *seen).contains(card) {
				continue
			}
			*seen |= 1 << card
			if augment(owner[j], seen) {
				owner[j] = slot
				return true
			}
		}
		return false
	}
	for slot := range requested {
		var seen cardMask
		if !augment(slot, &seen) {
			return nil, false
		}
	}
	return owner, true
}
