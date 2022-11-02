package poker

import (
	"context"
	"fmt"
	"slices"
)

const maxRecycleHistoryAttempts = 64

type recycleObservation struct {
	setup     Setup
	viewer    int
	hole      Cards
	discards  Cards
	actions   []Event
	recycleAt []int
}

func observeRecycle(setup Setup, view View) *recycleObservation {
	// Starting stacks, stakes, button and house revision are public. The
	// editor's optional pinned order must not condition an ordinary seat EV.
	setup.DeckPrefix = nil
	observation := &recycleObservation{
		setup: setup, viewer: view.Viewer, hole: view.Seats[view.Viewer].Hole,
		discards: view.Seats[view.Viewer].Discarded,
	}
	for _, event := range view.Events {
		switch event.Kind {
		case "action":
			observation.actions = append(observation.actions, event)
		case "reshuffle":
			observation.recycleAt = append(observation.recycleAt, event.Street)
		}
	}
	return observation
}

func (o *recycleObservation) sample(ctx context.Context, seed uint64) (*Hand, error) {
	random := newRNG(seed)
	for range maxRecycleHistoryAttempts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := NewHand(o.setup, random.Uint64())
		if err != nil {
			return nil, err
		}
		reachable := true
		for _, event := range o.actions {
			if h.actor != event.Seat {
				return nil, fmt.Errorf("recycle history changed public action order")
			}
			action := Action{Move: event.Move}
			switch event.Move {
			case Raise:
				action.To = h.seats[event.Seat].round + event.Amount
			case Discard:
				action.Indices = random.Perm(len(h.seats[event.Seat].hole))[:event.Count]
			}
			if err := h.Apply(event.Seat, action); err != nil {
				// A random set of discards can exhaust its own-discard
				// constraints. Such a history cannot explain this prefix.
				reachable = false
				break
			}
		}
		if !reachable {
			continue
		}
		var recycleAt []int
		for _, event := range h.events {
			if event.Kind == "reshuffle" {
				recycleAt = append(recycleAt, event.Street)
			}
		}
		if !slices.Equal(recycleAt, o.recycleAt) {
			continue
		}
		dropped := unmasked(h.profile.MinRank, ^h.seats[o.viewer].dropped)
		if len(dropped) != len(o.discards) || len(h.seats[o.viewer].hole) != len(o.hole) {
			continue
		}
		targetDrops := o.discards.Clone()
		shuffle(random, targetDrops)
		// The anonymous history is invariant under card relabeling. Fix the
		// ordered current hand and unordered historical discard set, then
		// uniformly label all remaining cards. This avoids rejecting on exact
		// observed ranks and preserves recycled ownership and stub order.
		from := append(h.seats[o.viewer].hole.Clone(), dropped...)
		to := append(o.hole.Clone(), targetDrops...)
		fromMask, _ := maskOf(h.profile.MinRank, from)
		toMask, _ := maskOf(h.profile.MinRank, to)
		rest := unmasked(h.profile.MinRank, toMask)
		shuffle(random, rest)
		from = append(from, unmasked(h.profile.MinRank, fromMask)...)
		to = append(to, rest...)
		relabelDraw(h, from, to)
		return h, nil
	}
	return nil, fmt.Errorf("sampling the observed recycle history exhausted %d attempts; use a simpler decision prefix", maxRecycleHistoryAttempts)
}

func relabelDraw(h *Hand, from, to Cards) {
	var labels [52]Card
	for i, card := range from {
		labels[card] = to[i]
	}
	relabel := func(cards Cards) {
		for i := range cards {
			cards[i] = labels[cards[i]]
		}
	}
	relabel(h.deck)
	relabel(h.muck)
	for i := range h.seats {
		s := &h.seats[i]
		relabel(s.hole)
		var after cardMask
		for _, card := range from {
			if s.dropped.contains(card) {
				after |= 1 << labels[card]
			}
		}
		s.dropped = after
	}
}
