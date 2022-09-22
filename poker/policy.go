package poker

import (
	"fmt"
	"math"
	"slices"
)

type Style string

const (
	Standard     Style = "balanced"
	Pressure     Style = "pressure"
	Conservative Style = "conservative"
	ForcedRunout Style = "check-call"
)

type Tendencies struct {
	FacedBet int `json:"facedBet"`
	Folds    int `json:"folds"`
	Bets     int `json:"bets"`
	Draws    int `json:"draws"`
	Drawn    int `json:"drawn"`
}

func PublicTendencies(v View, target int) Tendencies {
	var prior Tendencies
	for _, e := range v.Events {
		if e.Seat != target || e.Kind != "action" {
			continue
		}
		switch e.Move {
		case Raise:
			prior.Bets++
		case Fold:
			prior.FacedBet++
			prior.Folds++
		case Call:
			prior.FacedBet++
		case Discard:
			prior.Draws++
			prior.Drawn += e.Count
		}
	}
	return prior
}

func DefaultAction(v View) Action {
	for _, m := range []Move{Check, Call, Discard} {
		if slices.Contains(v.Legal.Moves, m) {
			a := Action{Move: m}
			if m == Discard && v.Legal.MinDiscard > 0 {
				a.Indices = discardPlan(v)
			}
			return a
		}
	}
	return Action{Move: Fold}
}

func discardPlan(v View) []int {
	hole := v.Seats[v.Viewer].Hole
	p := v.Profile
	if p.Family == Community {
		score := -1.0
		index := 0
		for i := range hole {
			kept := append(hole[:i:i], hole[i+1:]...)
			estimate := estimateStrength(p, kept, v.Board)
			if estimate > score {
				score, index = estimate, i
			}
		}
		return []int{index}
	}
	var counts [15]int
	for _, c := range hole {
		counts[c.Rank()]++
	}
	var out []int
	var ranks, suits uint16
	switch p.Primary {
	case High:
		if five(hole, High).Category() >= 4 {
			return out
		}
		for i, c := range hole {
			if counts[c.Rank()] == 1 && (c.Rank() < 12 || len(out) == 0) {
				out = append(out, i)
			}
		}
		if len(out) > 3 {
			slices.SortFunc(out, func(i, j int) int { return hole[i].Rank() - hole[j].Rank() })
			out = out[:3]
		}
	case Badugi:
		var best Score
		var keep uint
		for subset := uint(1); subset < 1<<len(hole); subset++ {
			var group Cards
			for i, c := range hole {
				if subset&(1<<i) != 0 {
					group = append(group, c)
				}
			}
			score := badugi(group, true)
			if score.Category() == len(group) && score > best {
				best, keep = score, subset
			}
		}
		for i := range hole {
			if keep&(1<<i) == 0 {
				out = append(out, i)
			}
		}
	default:
		var order []int
		aceLow := p.Primary != Low27
		key := func(c Card) int {
			if aceLow && c.Rank() == 14 {
				return 1
			}
			return c.Rank()
		}
		for i := range hole {
			order = append(order, i)
		}
		slices.SortFunc(order, func(i, j int) int { return key(hole[i]) - key(hole[j]) })
		for _, i := range order {
			c := hole[i]
			r, s := uint16(1)<<key(c), uint16(1)<<c.Suit()
			if key(c) > 8 || ranks&r != 0 || p.Secondary != "" && suits&s != 0 && key(c) > 5 {
				out = append(out, i)
			} else {
				ranks, suits = ranks|r, suits|s
			}
		}
		if len(out) == 0 && p.Primary == Low27 {
			category := int((invertBase - five(hole, Low27)) >> 20)
			if category >= 4 {
				out = append(out, order[len(order)-1])
			}
		}
	}
	slices.Sort(out)
	return out
}

func estimateStrength(p Profile, hole, board Cards) float64 {
	score := evaluate(hole, board, p.Construction, p.Primary)
	if score != 0 {
		switch p.Primary {
		case Badugi, Badugi27:
			return min(.97, .16*float64(score.Category())+.16*float64(score&0xfffff)/float64(0xfffff))
		case LowA5, Low27:
			encoded := invertBase - score
			return max(.02, .98-.13*float64(encoded.Category())-.048*float64((encoded>>16)&15))
		default:
			weights := [...]float64{.10, .30, .47, .60, .72, .82, .90, .96, .99}
			result := weights[score.Category()] + .066*float64((score>>16)&15)/14
			if p.Secondary != "" && evaluate(hole, board, p.Construction, p.Secondary) != 0 {
				result += .09
			}
			return min(.995, result)
		}
	}
	var counts [15]int
	var suits [4]int
	pairs, suited, top, next, low := 0, 0, 0, 0, 0
	for _, c := range hole {
		r := c.Rank()
		counts[r]++
		suits[c.Suit()]++
		pairs += counts[r] / 2
		suited = max(suited, suits[c.Suit()])
		if r > top {
			top, next = r, top
		} else {
			next = max(next, r)
		}
		if counts[r] == 1 && (r <= 8 || r == 14) {
			low++
		}
	}
	if p.Primary == LowA5 {
		return min(.95, .14+float64(low)*.17)
	}
	connected := .0
	if top-next <= 3 {
		connected = .055
	}
	result := .09 + .018*float64(top+next) + .045*float64(suited-1) + .045*float64(pairs) + connected
	if p.Construction == TwoThree {
		result -= .026 * float64(max(0, len(hole)-2))
	}
	if p.Secondary == Low8 {
		result += .027 * float64(low)
	}
	return min(.94, max(.04, result))
}

func viewStrength(v View) float64 {
	s := v.Seats[v.Viewer]
	hole := append(s.Hole.Clone(), s.Exposed...)
	return estimateStrength(v.Profile, hole, v.Board)
}

func Baseline(v View, style Style, coin float64) Action {
	if style == CallHeavy || style == Polarized {
		return heldOutAction(v, style, coin)
	}
	if v.Phase == Drawing || style == ForcedRunout {
		if v.Phase == Drawing && style != ForcedRunout {
			return Action{Move: Discard, Indices: discardPlan(v)}
		}
		return DefaultAction(v)
	}
	l := v.Legal
	strength := viewStrength(v)
	odds := float64(l.Call) / float64(max(1, v.Pot+l.Call))
	var seats int
	for _, s := range v.Seats {
		if !s.Folded {
			seats++
		}
	}
	bias, bluff := .0, .045
	switch style {
	case Pressure:
		bias, bluff = -.09, .19
	case Conservative:
		bias, bluff = .10, .015
	}
	if slices.Contains(l.Moves, Raise) && (strength > .61+bias+odds/3 || coin < bluff && odds < .27) {
		to := l.MinTo
		if l.AltTo != 0 && strength > .79 {
			to = l.AltTo
		} else if v.Profile.Limit != FixedLimit && strength > .75 {
			desired := v.Seats[v.Viewer].Round + l.Call + v.Pot/2
			to = min(l.MaxTo, max(l.MinTo, desired))
		}
		return Action{Move: Raise, To: to}
	}
	if slices.Contains(l.Moves, Fold) && strength < .20+bias+odds*.60+.025*float64(seats-2) && coin >= bluff {
		return Action{Move: Fold}
	}
	return DefaultAction(v)
}

const featureCount = 12
const actionClasses = 7

type Features [featureCount]float64

type Candidate struct {
	Action Action
	Class  int
}

func Choices(v View) []Candidate {
	result := make([]Candidate, 0, 7)
	for _, move := range v.Legal.Moves {
		switch move {
		case Fold:
			result = append(result, Candidate{Action{Move: move}, 0})
		case Check, Call:
			result = append(result, Candidate{Action{Move: move}, 1})
		case Raise:
			result = append(result, Candidate{Action{Move: move, To: v.Legal.MinTo}, 2})
			target := v.Legal.AltTo
			if target == 0 && v.Profile.Limit != FixedLimit {
				target = min(v.Legal.MaxTo, v.Seats[v.Viewer].Round+v.Legal.Call+v.Pot/2)
			}
			if target > v.Legal.MinTo {
				result = append(result, Candidate{Action{Move: move, To: target}, 3})
			}
		case Discard:
			plan := discardPlan(v)
			result = append(result, Candidate{Action{Move: move, Indices: plan}, 4})
			if v.Legal.MinDiscard == 0 && len(plan) > 0 {
				result = append(result, Candidate{Action{Move: move}, 5})
				if len(plan) > 1 {
					result = append(result, Candidate{Action{Move: move, Indices: plan[:1]}, 6})
				}
			} else if v.Legal.MinDiscard == 1 {
				result = append(result, Candidate{Action{Move: move, Indices: []int{(plan[0] + 1) % 3}}, 6})
			}
		}
	}
	return result
}

func PolicyFeatures(v View, history Tendencies) Features {
	f := Features{
		1,
		viewStrength(v),
		float64(v.Street) / float64(max(1, v.Profile.LastStreet)),
		float64(v.Legal.Call) / float64(max(1, v.Pot+v.Legal.Call)),
		float64(len(v.Board)) / 5,
	}
	for i, s := range v.Seats {
		if i != v.Viewer && !s.Folded {
			f[5] += float64(len(s.Exposed)) / 40
			if len(s.Exposed) > 0 {
				visible, _ := shownValue(s.Exposed, v.Profile.Primary == LowA5)
				f[6] = max(f[6], float64(visible)/float64(invertBase))
			}
			if n := len(s.DrawCount); n > 0 {
				f[7] += float64(s.DrawCount[n-1]) / 50
			}
		}
	}
	f[8] = min(1, float64(v.Pot)/float64(30*v.Stakes.Big))
	f[9] = float64(history.Folds+2)/float64(history.FacedBet+4) - .5
	f[10] = min(.5, float64(history.Bets)/float64(history.Bets+history.FacedBet+4))
	f[11] = float64(len(v.Seats)-2) / 8
	return f
}

type Head struct {
	Weights [actionClasses]Features `json:"weights"`
	Value   Features                `json:"value"`
	Updates uint64                  `json:"updates"`
}

type Model struct {
	Revision string          `json:"revision"`
	Seed     uint64          `json:"seed,string"`
	Hands    int             `json:"handsPerProfile"`
	Heads    map[string]Head `json:"heads"`
}

func (m Model) Validate() error {
	if (m.Revision != PolicyV1 && m.Revision != PolicyV2) || m.Hands < 1 || len(m.Heads) != len(profiles) {
		return fmt.Errorf("incompatible policy artifact")
	}
	for _, p := range profiles {
		h, ok := m.Heads[p.ID]
		if !ok {
			return fmt.Errorf("missing trained policy for %s", p.ID)
		}
		if err := validateHead(p.ID, h); err != nil {
			return err
		}
	}
	return nil
}

func validateHead(id string, head Head) error {
	if head.Updates == 0 {
		return fmt.Errorf("missing policy updates for %s", id)
	}
	for _, row := range append(head.Weights[:], head.Value) {
		for _, value := range row {
			if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 50 {
				return fmt.Errorf("invalid policy parameters for %s", id)
			}
		}
	}
	return nil
}

func dot(weights, features Features) float64 {
	var value float64
	for i := range weights {
		value += weights[i] * features[i]
	}
	return value
}

func probabilities(h Head, actions []Candidate, features Features) []float64 {
	probs := make([]float64, len(actions))
	var sum float64
	for i, a := range actions {
		probs[i] = math.Exp(min(24, max(-24, dot(h.Weights[a.Class], features))))
		sum += probs[i]
	}
	for i := range probs {
		probs[i] /= sum
	}
	return probs
}

func selectAction(probs []float64, coin float64) int {
	for i, p := range probs {
		coin -= p
		if coin < 0 {
			return i
		}
	}
	return len(probs) - 1
}

func (m Model) Act(v View, history Tendencies, coin float64) (Action, error) {
	head, ok := m.Heads[v.Profile.ID]
	if !ok || head.Updates == 0 {
		return Action{}, fmt.Errorf("no learned policy for %s", v.Profile.ID)
	}
	choices := Choices(v)
	if len(choices) == 0 {
		return Action{}, fmt.Errorf("no decision for seat %d", v.Viewer)
	}
	switch m.Revision {
	case PolicyV2:
		anchor := anchoredCandidate(v, choices)
		if anchor < 0 {
			return Action{}, fmt.Errorf("baseline outside the action menu for %s", v.Profile.ID)
		}
		return choices[learnedCorrection(head, choices, anchor, correctionFeatures(v, history))].Action, nil
	case PolicyV1:
		return choices[selectAction(probabilities(head, choices, PolicyFeatures(v, history)), coin)].Action, nil
	default:
		return Action{}, fmt.Errorf("unknown policy revision %q", m.Revision)
	}
}
