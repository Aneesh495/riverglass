package poker

import "fmt"

const MaxDecisions = 1500

func Reconstruct(r Replay, prefix int) (*Hand, error) {
	if r.Revision != "riverglass-replay-v1" || len(r.Decisions) > MaxDecisions ||
		prefix < 0 || prefix > len(r.Decisions) {
		return nil, fmt.Errorf("incompatible replay or action prefix")
	}
	setup := r.Setup
	if setup.RulesRevision == "" {
		setup.RulesRevision = LegacyRules
	}
	h, err := NewHand(setup, r.Seed)
	if err != nil {
		return nil, err
	}
	for i, decision := range r.Decisions[:prefix] {
		if err := h.Apply(decision.Seat, decision.Action); err != nil {
			return nil, fmt.Errorf("action %d: %w", i+1, err)
		}
	}
	return h, nil
}

func (h *Hand) EditRecord() Replay {
	r := Replay{"riverglass-replay-v1", h.setup, h.seed, make([]Decision, len(h.decisions))}
	r.Setup.Stacks = append([]Chips{}, h.setup.Stacks...)
	r.Setup.DeckPrefix = h.setup.DeckPrefix.Clone()
	for i, d := range h.decisions {
		d.Action.Indices = append([]int{}, d.Action.Indices...)
		r.Decisions[i] = d
	}
	return r
}
