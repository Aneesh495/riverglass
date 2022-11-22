package poker

import (
	"context"
	"fmt"
	"slices"
)

type ProbeCase struct {
	Seed   uint64 `json:"seed,string"`
	Seats  int    `json:"seats"`
	Button int    `json:"button"`
	Stack  Chips  `json:"stack"`
}

type ProfileProbe struct {
	Profile          string `json:"profile"`
	Decisions        int    `json:"decisions"`
	LearnedChanges   int    `json:"learnedChanges"`
	BettingDecisions int    `json:"bettingDecisions"`
	DrawingDecisions int    `json:"drawingDecisions"`
}

type ProbeResult struct {
	ModelRevision string         `json:"modelRevision"`
	TrainingSeed  uint64         `json:"trainingSeed,string"`
	Cases         []ProbeCase    `json:"cases"`
	Profiles      []ProfileProbe `json:"profiles"`
}

// ProbePolicy runs inference at original decisions from independent deals.
// A neutral copy keeps the model architecture and erases learned parameters.
func ProbePolicy(ctx context.Context, model Model, cases []ProbeCase) (ProbeResult, error) {
	if err := model.Validate(); err != nil {
		return ProbeResult{}, err
	}
	if len(cases) < 1 || len(cases) > 16 {
		return ProbeResult{}, fmt.Errorf("probe requires one to sixteen cases")
	}
	for _, sample := range cases {
		if sample.Seats < 2 || sample.Seats > 3 || sample.Button < 0 || sample.Button >= sample.Seats ||
			sample.Stack < 12 || sample.Stack > 200 {
			return ProbeResult{}, fmt.Errorf("invalid case for policy probe")
		}
	}
	neutral := model
	neutral.Heads = make(map[string]Head, len(model.Heads))
	for name := range model.Heads {
		neutral.Heads[name] = Head{Updates: 1}
	}
	out := ProbeResult{ModelRevision: model.Revision, TrainingSeed: model.Seed, Cases: cases}
	for _, profile := range profiles {
		report := ProfileProbe{Profile: profile.ID}
		for _, sample := range cases {
			if err := ctx.Err(); err != nil {
				return ProbeResult{}, err
			}
			stacks := make([]Chips, sample.Seats)
			for i := range stacks {
				stacks[i] = sample.Stack
			}
			h, err := NewHand(MatchSetup(profile, stacks, sample.Button), sample.Seed)
			if err != nil {
				return ProbeResult{}, err
			}
			coins := newRNG(sample.Seed ^ 0x517cc1b727220a95)
			for h.phase != Complete {
				if report.Decisions >= len(cases)*100 {
					return ProbeResult{}, fmt.Errorf("%s policy probe exceeded the decision bound", profile.ID)
				}
				view := h.Observe(h.actor)
				history := PublicTendencies(view, (h.actor+1)%sample.Seats)
				coin := coins.Float64()
				picked, err := model.Act(view, history, coin)
				if err != nil {
					return ProbeResult{}, err
				}
				control, err := neutral.Act(view, history, coin)
				if err != nil {
					return ProbeResult{}, err
				}
				if err := h.fork().Apply(h.actor, picked); err != nil {
					return ProbeResult{}, fmt.Errorf("%s model returned an illegal probe action: %w", profile.ID, err)
				}
				if picked.Move != control.Move || picked.To != control.To || !slices.Equal(picked.Indices, control.Indices) {
					report.LearnedChanges++
				}
				report.Decisions++
				if h.phase == Drawing {
					report.DrawingDecisions++
				} else {
					report.BettingDecisions++
				}
				if err := h.Apply(h.actor, DefaultAction(view)); err != nil {
					return ProbeResult{}, err
				}
			}
		}
		out.Profiles = append(out.Profiles, report)
	}
	return out, nil
}
