package poker

import (
	"context"
	"fmt"
	"math"
)

type TrainConfig struct {
	Seed     uint64
	Hands    int
	Revision string
	Resume   *Model
	Progress func(Model) error
}

type trainingDecision struct {
	features Features
	choices  []Candidate
	probs    []float64
	picked   int
}

func MatchSetup(profile Profile, stacks []Chips, button int) Setup {
	stakes := StandardStakes
	if profile.Forced == Blinds {
		stakes.Ante = 0
	}
	return Setup{Profile: profile.ID, Stacks: stacks, Button: button, Stakes: stakes}
}

func Train(ctx context.Context, conf TrainConfig) (Model, error) {
	if conf.Hands < 1 || conf.Hands > 1_000_000 {
		return Model{}, fmt.Errorf("invalid hands per profile")
	}
	if conf.Revision == "" {
		conf.Revision = PolicyV1
	}
	if conf.Revision != PolicyV1 && conf.Revision != PolicyV2 {
		return Model{}, fmt.Errorf("unknown training policy %q", conf.Revision)
	}
	model, err := resumeTraining(conf)
	if err != nil {
		return Model{}, err
	}
	if conf.Revision == PolicyV2 {
		return trainCorrections(ctx, conf, model)
	}
	for pi, p := range profiles {
		if _, done := model.Heads[p.ID]; done {
			continue
		}
		random := newRNG(conf.Seed ^ uint64(pi+1)*0x517cc1b727220a95)
		var head Head
		for i := range head.Weights {
			for j := range head.Weights[i] {
				head.Weights[i][j] = .08 * random.NormFloat64()
			}
		}
		for hand := range conf.Hands {
			if hand%64 == 0 {
				if err := ctx.Err(); err != nil {
					return Model{}, err
				}
			}
			stack := Chips(50)
			if hand%9 == 0 {
				stack = 8
			}
			stacks := []Chips{stack, stack}
			if hand%7 == 0 {
				stacks = append(stacks, stack)
			}
			h, err := NewHand(MatchSetup(p, stacks, hand%len(stacks)), random.Uint64())
			if err != nil {
				return Model{}, err
			}
			learner := (hand / len(stacks)) % len(stacks)
			trace := make([]trainingDecision, 0, 16)
			style := [...]Style{Standard, Pressure, Conservative}[hand%3]
			for steps := 0; h.phase != Complete; steps++ {
				if steps >= 250 {
					return Model{}, fmt.Errorf("training hand exceeded action limit")
				}
				i := h.actor
				v := h.Observe(i)
				coin := random.Float64()
				a := Action{}
				if i == learner {
					choices := Choices(v)
					opponent := (i + 1) % len(stacks)
					history := PublicTendencies(v, opponent)
					f := PolicyFeatures(v, history)
					probs := probabilities(head, choices, f)
					picked := selectAction(probs, coin)
					trace = append(trace, trainingDecision{f, choices, probs, picked})
					a = choices[picked].Action
				} else {
					a = Baseline(v, style, coin)
				}
				if err := h.Apply(i, a); err != nil {
					return Model{}, fmt.Errorf("training %s hand %d: %w", p.ID, hand, err)
				}
			}
			unit := h.setup.Stakes.Big
			if p.Limit == FixedLimit {
				unit *= 2
			}
			reward := float64(h.seats[learner].stack-stack) / float64(unit)
			rate := .037 / math.Sqrt(1+float64(hand)/3500)
			for _, d := range trace {
				error := min(8, max(-8, reward-dot(head.Value, d.features)))
				for j, f := range d.features {
					head.Value[j] = min(25, max(-25, head.Value[j]+rate*.3*error*f))
					for k, choice := range d.choices {
						gradient := -d.probs[k]
						if k == d.picked {
							gradient++
						}
						old := head.Weights[choice.Class][j]
						head.Weights[choice.Class][j] = min(25, max(-25, old+rate*error*f*gradient))
					}
				}
				head.Updates++
			}
		}
		if err := finishTrainingProfile(conf, model, p.ID, head); err != nil {
			return Model{}, err
		}
	}
	return model, model.Validate()
}

type ArenaPlan struct {
	Pairs         int
	Seed          uint64
	Opponent      Style
	AnchorOnly    bool
	AfterOpponent Style
	SwitchPair    int
}

type ArenaRow struct {
	Profile       string `json:"profile"`
	TrainingSeed  uint64 `json:"trainingSeed,string"`
	DealSeed      uint64 `json:"dealSeed,string"`
	Pair          int    `json:"pair"`
	Seat          int    `json:"learnerSeat"`
	Opponent      Style  `json:"opponent"`
	Adapted       bool   `json:"adapted"`
	StackBefore   Chips  `json:"stackBefore"`
	StackAfter    Chips  `json:"stackAfter"`
	Unit          Chips  `json:"unitChips"`
	Decisions     int    `json:"decisions"`
	ProfileHead   string `json:"profileHead"`
	AnchorOnly    bool   `json:"anchorOnly,omitempty"`
	ObservedHands int    `json:"observedHands,omitempty"`
}

func Arena(ctx context.Context, model Model, plan ArenaPlan, adapted bool, emit func(ArenaRow) error) error {
	if err := model.Validate(); err != nil {
		return err
	}
	if plan.Pairs < 1 || plan.Pairs > 1_000_000 || plan.AnchorOnly && model.Revision != PolicyV2 ||
		!validOpponent(plan.Opponent) {
		return fmt.Errorf("invalid arena plan")
	}
	if plan.AfterOpponent != "" {
		if !validOpponent(plan.AfterOpponent) || plan.SwitchPair < 1 || plan.SwitchPair >= plan.Pairs || plan.AfterOpponent == plan.Opponent {
			return fmt.Errorf("invalid opponent switch")
		}
	} else if plan.SwitchPair != 0 {
		return fmt.Errorf("invalid arena plan")
	}
	for pi, p := range profiles {
		deals := newRNG(plan.Seed ^ uint64(pi)*0xbf58476d1ce4e5b9)
		var prior [2]PublicHistory
		for pair := range plan.Pairs {
			if pair%32 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			dealSeed := deals.Uint64()
			style := plan.Opponent
			if plan.AfterOpponent != "" && pair >= plan.SwitchPair {
				style = plan.AfterOpponent
			}
			for learner := range 2 {
				const stack Chips = 60
				botRandom := newRNG(dealSeed ^ 0xc3a5c85c97cb3127)
				h, err := NewHand(MatchSetup(p, []Chips{stack, stack}, pair%2), dealSeed)
				if err != nil {
					return err
				}
				history := Tendencies{}
				observed := 0
				if adapted {
					history = prior[learner].Tendencies()
					observed = prior[learner].Hands()
				}
				for n := 0; h.phase != Complete; n++ {
					if n >= 250 {
						return fmt.Errorf("arena hand exceeded action limit")
					}
					i := h.actor
					v := h.Observe(i)
					a := Action{}
					coin := botRandom.Float64()
					if i == learner {
						if plan.AnchorOnly {
							a = Baseline(v, Standard, .5)
						} else {
							a, err = model.Act(v, history, coin)
						}
						if err != nil {
							return err
						}
					} else {
						a = Baseline(v, style, coin)
					}
					if err := h.Apply(i, a); err != nil {
						return fmt.Errorf("arena %s pair %d: %w", p.ID, pair, err)
					}
				}
				if adapted {
					prior[learner].Add(PublicTendencies(h.Observe(-1), 1-learner))
				}
				unit := h.setup.Stakes.Big
				if p.Limit == FixedLimit {
					unit *= 2
				}
				if err := emit(ArenaRow{p.ID, model.Seed, dealSeed, pair, learner, style, adapted,
					stack, h.seats[learner].stack, unit, len(h.decisions), p.ID, plan.AnchorOnly, observed}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
