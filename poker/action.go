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
		full := delta >= h.lastRaise
		if h.profile.Limit == FixedLimit {
			threshold := (max(h.streetBet(), h.lastRaise) + 1) / 2
			full = delta >= threshold
			if h.incompleteBring {
				full = action.To >= h.streetBet()
				if full {
					h.incompleteBring = false
					delta = h.streetBet()
				}
			}
		}
		if full {
			h.lastRaise = max(h.lastRaise, delta)
			h.raises++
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
	for len(requested) > 0 {
		seat := requested[0]
		count := 1
		for count < len(requested) && requested[count] == seat {
			count++
		}
		allowed := 0
		for _, card := range h.deck {
			if !h.seats[seat].dropped.contains(card) {
				allowed++
			}
		}
		if allowed < count {
			h.deck = append(h.deck, h.muck...)
			h.muck = nil
			shuffle(h.rng, h.deck)
			h.record(Event{Kind: "reshuffle", Seat: -1})
			return h.assignReplacements(requested)
		}
		left := h.deck[:0]
		for _, card := range h.deck {
			if count > 0 && !h.seats[seat].dropped.contains(card) {
				h.seats[seat].hole = append(h.seats[seat].hole, card)
				requested = requested[1:]
				count--
			} else {
				left = append(left, card)
			}
		}
		h.deck = left
	}
	return nil
}

// Augment disjoint assignments if the shuffled stub contains seat exclusions.
func (h *Hand) assignReplacements(requested []int) error {
	owner := make([]int, len(h.deck))
	for j := range owner {
		owner[j] = -1
	}
	var assign func(int, []bool) bool
	assign = func(slot int, seen []bool) bool {
		for j, card := range h.deck {
			if seen[j] || h.seats[requested[slot]].dropped.contains(card) {
				continue
			}
			seen[j] = true
			if owner[j] < 0 || assign(owner[j], seen) {
				owner[j] = slot
				return true
			}
		}
		return false
	}
	for slot := range requested {
		if !assign(slot, make([]bool, len(h.deck))) {
			return fmt.Errorf("replacement constraints exhausted for seat %d", requested[slot])
		}
	}
	left := h.deck[:0]
	for j, card := range h.deck {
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
