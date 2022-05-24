package main

import (
	"context"
	"flag"
	"fmt"

	"riverglass/internal/artifact"
	"riverglass/poker"
)

type demoHand struct {
	Hand   int          `json:"hand"`
	Leg    int          `json:"leg"`
	Orbit  int          `json:"offset"`
	Head   string       `json:"modelHead"`
	Replay poker.Replay `json:"replay"`
	View   poker.View   `json:"view"`
}

func demo(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	out := fs.String("out", "build/demo.json", "result file")
	model := fs.String("model", "build/model.json", "checkpoint file")
	rotationID := fs.String("rotation", "8-game", "mixed preset")
	if err := fs.Parse(args); err != nil {
		return err
	}
	var m poker.Model
	if err := artifact.ReadJSON(*model, &m); err != nil {
		return err
	}
	if err := m.Validate(); err != nil {
		return err
	}
	var rotation poker.Rotation
	for _, candidate := range poker.Rotations() {
		if candidate.ID == *rotationID {
			rotation = candidate
		}
	}
	if len(rotation.Legs) == 0 {
		return fmt.Errorf("unknown rotation %q", *rotationID)
	}
	stacks := []poker.Chips{4000, 4000, 4000}
	history := []demoHand{}
	for number := range rotation.Hands * len(rotation.Legs) {
		if err := ctx.Err(); err != nil {
			return err
		}
		p, leg, offset, err := rotation.Resolve(uint64(number))
		if err != nil {
			return err
		}
		h, err := poker.NewHand(poker.MatchSetup(p, stacks, number%len(stacks)), uint64(12739+number*89021))
		if err != nil {
			return err
		}
		for n := 0; n < poker.MaxDecisions; n++ {
			v := h.Observe(-1)
			if v.Phase == poker.Complete {
				break
			}
			actor := h.Observe(v.Actor)
			// Scale down the aggression in the walkthrough so all seats
			// retain their stack and one full orbit can be inspected.
			a, err := m.Act(actor, poker.Tendencies{}, float64((421*number+173*n)%997)/997)
			if err != nil {
				return err
			}
			if a.Move == poker.Raise && a.To > 8 {
				a = poker.DefaultAction(actor)
			}
			if err := h.Apply(v.Actor, a); err != nil {
				return err
			}
		}
		r, done := h.Replay()
		if !done {
			return fmt.Errorf("walkthrough exceeded action bound")
		}
		after := h.Observe(-1)
		for i, s := range after.Seats {
			stacks[i] = s.Stack
		}
		history = append(history, demoHand{number, leg, offset, p.ID, r, after})
	}
	return artifact.WriteJSON(*out, history)
}
