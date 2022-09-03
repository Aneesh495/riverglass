package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"slices"

	"riverglass/internal/artifact"
	"riverglass/poker"
)

type demoHand struct {
	Hand   int          `json:"hand"`
	Leg    int          `json:"leg"`
	Orbit  int          `json:"offset"`
	Head   string       `json:"modelHead"`
	Play   string       `json:"play"`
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
	history, err := rotationExample(ctx, rotation, m, 54)
	if rotation.ID == "8-game" {
		for short := poker.Chips(56); errors.Is(err, errExampleStacks) && short <= 118; short += 2 {
			history, err = rotationExample(ctx, rotation, m, short)
		}
	}
	if err != nil {
		return err
	}
	return artifact.WriteJSON(*out, history)
}

var errExampleStacks = errors.New("starting stacks cannot sustain the illustrated orbit")

func rotationExample(ctx context.Context, rotation poker.Rotation, m poker.Model, short poker.Chips) ([]demoHand, error) {
	stacks := []poker.Chips{4000, 4000, 4000}
	if rotation.ID == "8-game" {
		stacks[0] = short
	}
	total := rotation.Hands * len(rotation.Legs)
	history := []demoHand{}
	for number := range total {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p, leg, offset, err := rotation.Resolve(uint64(number))
		if err != nil {
			return nil, err
		}
		setup := poker.MatchSetup(p, stacks, number%len(stacks))
		seed := uint64(12739 + number*89021)
		play := "learned"
		var h *poker.Hand
		if rotation.ID == "8-game" && leg == 2 && offset == 0 {
			h, err = splitPotHand(ctx, setup, seed)
			play = "scripted-split-pot"
		} else {
			h, err = learnedHand(ctx, setup, seed, number, m)
		}
		if err != nil {
			return nil, fmt.Errorf("%s hand %d: %w", rotation.ID, number+1, err)
		}
		r, done := h.Replay()
		if !done {
			return nil, fmt.Errorf("walkthrough exceeded action bound")
		}
		after := h.Observe(-1)
		for i, s := range after.Seats {
			stacks[i] = s.Stack
			if s.Stack == 0 && number+1 < total {
				return nil, fmt.Errorf("%w after hand %d", errExampleStacks, number+1)
			}
		}
		history = append(history, demoHand{number, leg, offset, p.ID, play, r, after})
	}
	return history, nil
}

func learnedHand(ctx context.Context, setup poker.Setup, seed uint64, number int, model poker.Model) (*poker.Hand, error) {
	h, err := poker.NewHand(setup, seed)
	if err != nil {
		return nil, err
	}
	for n := 0; n < poker.MaxDecisions; n++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		v := h.Observe(-1)
		if v.Phase == poker.Complete {
			return h, nil
		}
		actor := h.Observe(v.Actor)
		a, err := model.Act(actor, poker.Tendencies{}, float64((421*number+173*n)%997)/997)
		if err != nil {
			return nil, err
		}
		// Use small wagers in the walkthrough so the stacks can span an orbit.
		if a.Move == poker.Raise && a.To > 8 {
			a = poker.DefaultAction(actor)
		}
		if err := h.Apply(v.Actor, a); err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("walkthrough exceeded action bound")
}

// Select the first seed in a fixed window with distinct main and side awards
// and a surviving short stack. This is an illustrative position.
func splitPotHand(ctx context.Context, setup poker.Setup, seed uint64) (*poker.Hand, error) {
	for attempt := range 256 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := poker.NewHand(setup, seed+uint64(attempt))
		if err != nil {
			return nil, err
		}
		for step := 0; step < poker.MaxDecisions; step++ {
			public := h.Observe(-1)
			if public.Phase == poker.Complete {
				pots := public.Settlement.Pots
				hasSplit := len(pots) > 1 &&
					public.Seats[0].Committed == setup.Stacks[0] &&
					len(pots[0].SplitWinners) > 0 && len(pots[1].SplitWinners) > 0 &&
					!slices.Equal(pots[0].PrimaryWinners, pots[0].SplitWinners)
				if hasSplit && public.Seats[0].Stack >= 30 {
					return h, nil
				}
				break
			}
			actor := h.Observe(public.Actor)
			action := poker.DefaultAction(actor)
			if slices.Contains(actor.Legal.Moves, poker.Raise) {
				action = poker.Action{Move: poker.Raise, To: actor.Legal.MinTo}
			}
			if err := h.Apply(public.Actor, action); err != nil {
				return nil, err
			}
		}
	}
	return nil, fmt.Errorf("%w for the split side-pot exercise", errExampleStacks)
}
