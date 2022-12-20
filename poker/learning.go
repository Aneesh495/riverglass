package poker

import (
	"context"
	"fmt"
	"math"
	"slices"
)

const (
	PolicyV1         = "riverglass-policy-v1"
	PolicyV2         = "riverglass-policy-v2"
	minimumAdvantage = .10
)

func anchoredCandidate(v View, choices []Candidate) int {
	baseline := Baseline(v, Standard, .5)
	for i, choice := range choices {
		candidate := choice.Action
		if candidate.Move == baseline.Move && candidate.To == baseline.To &&
			slices.Equal(candidate.Indices, baseline.Indices) {
			return i
		}
	}
	return -1
}

func correctionFeatures(v View, history Tendencies) Features {
	strength := viewStrength(v)
	call := float64(v.Legal.Call) / float64(max(1, v.Pot+v.Legal.Call))
	street := float64(v.Street) / float64(max(1, v.Profile.LastStreet))
	recent := 0
	if v.Profile.Family == Draw {
		for seat, s := range v.Seats {
			if seat != v.Viewer && !s.Folded && len(s.DrawCount) > 0 {
				recent += s.DrawCount[len(s.DrawCount)-1]
			}
		}
	}
	return Features{
		1, strength, strength * strength, call, call * strength, street, street * strength,
		min(1, float64(v.Pot)/float64(16*v.Stakes.Big)),
		min(1, float64(v.Seats[v.Viewer].Stack)/float64(24*v.Stakes.Big)),
		float64(recent) / float64(max(1, len(v.Seats)-1)*5),
		float64(history.Folds+2)/float64(history.FacedBet+4) - .5,
		float64(history.Bets) / float64(history.Bets+history.FacedBet+4),
	}
}

func learnedCorrection(head Head, choices []Candidate, anchor int, features Features) int {
	best := anchor
	margin := minimumAdvantage
	for i, choice := range choices {
		if i == anchor {
			continue
		}
		if edge := dot(head.Weights[choice.Class], features); edge > margin {
			best, margin = i, edge
		}
	}
	return best
}

func rolloutHand(ctx context.Context, world *Hand, actor int, action Action, style Style, seed uint64) (*Hand, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	branch := world.fork()
	if err := branch.Apply(actor, action); err != nil {
		return nil, err
	}
	coins := newRNG(seed ^ 0x949f5243)
	for steps := 0; branch.phase != Complete; steps++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if steps >= 300 {
			return nil, fmt.Errorf("continuation exceeded 300 actions")
		}
		i := branch.actor
		next := Baseline(branch.Observe(i), style, coins.Float64())
		if err := branch.Apply(i, next); err != nil {
			return nil, err
		}
	}
	return branch, nil
}

func comparisonReward(ctx context.Context, h *Hand, belief drawBelief, action, anchor Action, style Style, unit Chips, seeds [2]uint64) (float64, error) {
	var difference Chips
	for _, seed := range seeds {
		world := h.redeterminize(belief, seed)
		proposal, err := rolloutHand(ctx, world, belief.viewer, action, style, seed)
		if err != nil {
			return 0, err
		}
		reference, err := rolloutHand(ctx, world, belief.viewer, anchor, style, seed)
		if err != nil {
			return 0, err
		}
		difference += proposal.seats[belief.viewer].stack - reference.seats[belief.viewer].stack
	}
	return float64(difference) / (float64(len(seeds)) * float64(unit)), nil
}

func trainCorrections(ctx context.Context, conf TrainConfig, model Model) (Model, error) {
	for index, p := range profiles {
		if _, done := model.Heads[p.ID]; done {
			continue
		}
		deals := newRNG(conf.Seed ^ uint64(index+1)*0x517cc1b727220a95)
		rollouts := newRNG(conf.Seed ^ uint64(index+1)*0x94d049bb133111eb)
		var head Head
		for i := range head.Weights {
			for j := range head.Weights[i] {
				head.Weights[i][j] = .025 * deals.NormFloat64()
			}
		}
		for hand := range conf.Hands {
			if err := ctx.Err(); err != nil {
				return Model{}, err
			}
			stack := Chips(60)
			if hand%9 == 0 {
				stack = 12
			}
			stacks := []Chips{stack, stack}
			if hand%7 == 0 {
				stacks = append(stacks, stack)
			}
			learner := (hand / len(stacks)) % len(stacks)
			h, err := NewHand(MatchSetup(p, stacks, hand%len(stacks)), deals.Uint64())
			if err != nil {
				return Model{}, err
			}
			style := [...]Style{Standard, Pressure, Conservative}[hand%3]
			for steps := 0; h.phase != Complete; steps++ {
				if steps >= 250 {
					return Model{}, fmt.Errorf("training exceeded action bound")
				}
				i := h.actor
				view := h.Observe(i)
				action := Baseline(view, style, deals.Float64())
				if i == learner {
					choices := Choices(view)
					anchor := anchoredCandidate(view, choices)
					if anchor < 0 {
						return Model{}, fmt.Errorf("baseline outside the action menu for %s", p.ID)
					}
					features := correctionFeatures(view, PublicTendencies(view, (i+1)%len(stacks)))
					pick := learnedCorrection(head, choices, anchor, features)
					if len(choices) > 1 {
						alt := deals.IntN(len(choices) - 1)
						if alt >= anchor {
							alt++
						}
						if deals.Float64() < .16 {
							pick = alt
						}
						// Keep the frozen V2 training label distribution.
						if !slices.ContainsFunc(view.Events, func(e Event) bool { return e.Kind == "reshuffle" }) {
							belief, err := h.analysisBelief(view)
							if err != nil {
								return Model{}, err
							}
							unit := h.setup.Stakes.Big
							if p.Limit == FixedLimit {
								unit *= 2
							}
							target, err := comparisonReward(ctx, h, belief, choices[alt].Action, choices[anchor].Action, style, unit,
								[2]uint64{rollouts.Uint64(), rollouts.Uint64()})
							if err != nil {
								return Model{}, fmt.Errorf("training %s hand %d: %w", p.ID, hand, err)
							}
							weight := &head.Weights[choices[alt].Class]
							residual := min(4, max(-4, target-dot(*weight, features)))
							rate := .10 / math.Sqrt(1+float64(head.Updates)/1600)
							step := rate * residual / dot(features, features)
							for k, value := range features {
								weight[k] = min(25, max(-25, weight[k]+step*value))
							}
							head.Updates++
						}
					}
					action = choices[pick].Action
				}
				if err := h.Apply(i, action); err != nil {
					return Model{}, fmt.Errorf("training %s hand %d: %w", p.ID, hand, err)
				}
			}
		}
		if err := finishTrainingProfile(conf, model, p.ID, head); err != nil {
			return Model{}, err
		}
	}
	return model, model.Validate()
}
