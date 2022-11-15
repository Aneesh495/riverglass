package workbench

import (
	"fmt"

	"riverglass/poker"
)

type EditorPosition struct {
	Stacks  []poker.Chips  `json:"stacks,omitempty"`
	Button  *int           `json:"button,omitempty"`
	Stakes  *poker.Stakes  `json:"stakes,omitempty"`
	Actions []poker.Action `json:"actions,omitempty"`
}

// openPosition advances only through legal engine transitions. The room is
// published after the whole prefix has been applied successfully.
func openPosition(setup poker.Setup, seed uint64, position *EditorPosition) (*poker.Hand, error) {
	if position != nil {
		if len(position.Stacks) != 0 {
			if len(position.Stacks) != len(setup.Stacks) {
				return nil, fmt.Errorf("enter one starting stack per seat")
			}
			setup.Stacks = position.Stacks
		}
		if position.Button != nil {
			setup.Button = *position.Button
		}
		if position.Stakes != nil {
			setup.Stakes = *position.Stakes
		}
		if len(position.Actions) > poker.MaxDecisions {
			return nil, fmt.Errorf("position exceeds %d decisions", poker.MaxDecisions)
		}
	}
	h, err := poker.NewHand(setup, seed)
	if err != nil || position == nil {
		return h, err
	}
	for i, action := range position.Actions {
		actor := h.Observe(-1).Actor
		if actor < 0 {
			return nil, fmt.Errorf("decision %d follows settlement", i+1)
		}
		if err := h.Apply(actor, action); err != nil {
			return nil, fmt.Errorf("decision %d for seat %d: %w", i+1, actor+1, err)
		}
	}
	return h, nil
}
