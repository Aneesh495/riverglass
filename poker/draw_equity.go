package poker

import "fmt"

func discardFrom(hand Cards, indices []int) Cards {
	kept := make(Cards, 0, len(hand)-len(indices))
	var mask uint8
	for _, idx := range indices {
		mask |= 1 << idx
	}
	for i, card := range hand {
		if mask&(1<<i) == 0 {
			kept = append(kept, card)
		}
	}
	return kept
}

func (e equityCase) communityDiscards(hands []Cards, board Cards) []Cards {
	visible := Cards{}
	if e.profile.Discard == AfterFlop {
		visible = board[:3]
	}
	result := make([]Cards, len(hands))
	for i, hand := range hands {
		view := View{Profile: e.profile, Viewer: 0, Board: visible, Seats: []SeatView{{Hole: hand}}}
		result[i] = discardFrom(hand, discardPlan(view))
	}
	return result
}

// Normalize each initial assignment by its own number of replacement deals.
// Some assignments stand pat and others request several cards.
func (e equityCase) exactFinalDraw(hands []Cards, stub Cards, weight float64, consume func() error, acc *equityAccum) error {
	kept := make([]Cards, len(hands))
	count := make([]int, len(hands))
	remaining := len(stub)
	for i, hand := range hands {
		view := View{Profile: e.profile, Viewer: 0, Seats: []SeatView{{Hole: hand}}}
		indices := discardPlan(view)
		count[i] = len(indices)
		if count[i] > remaining {
			return fmt.Errorf("exact final draw needs a recycle for a feasible range assignment; use sampled equity")
		}
		weight /= combinationCount(remaining, count[i])
		remaining -= count[i]
		kept[i] = discardFrom(hand, indices)
	}
	var walk func(int, Cards) error
	walk = func(seat int, left Cards) error {
		if seat == len(kept) {
			if err := consume(); err != nil {
				return err
			}
			acc.add(e.profile, kept, nil, weight)
			return nil
		}
		if count[seat] == 0 {
			return walk(seat+1, left)
		}
		var failure error
		choose(left, count[seat], func(dealt Cards) {
			if failure != nil {
				return
			}
			var played cardMask
			for _, card := range dealt {
				played |= 1 << card
			}
			rest := make(Cards, 0, len(left)-len(dealt))
			for _, card := range left {
				if !played.contains(card) {
					rest = append(rest, card)
				}
			}
			length := len(kept[seat])
			kept[seat] = append(kept[seat], dealt...)
			failure = walk(seat+1, rest)
			kept[seat] = kept[seat][:length]
		})
		return failure
	}
	return walk(0, stub)
}

func combinationCount(width, count int) float64 {
	result := 1.
	for k := 1; k <= count; k++ {
		result *= float64(width+1-k) / float64(k)
	}
	return result
}
