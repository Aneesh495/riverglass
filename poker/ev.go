package poker

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

type ActionValue struct {
	Action     Action    `json:"action"`
	Increment  Interval  `json:"incrementalChips"`
	VersusFold *Interval `json:"versusFold,omitempty"`
}

type EVResult struct {
	Samples int           `json:"samples"`
	Policy  Style         `json:"continuation"`
	Belief  string        `json:"belief"`
	Actions []ActionValue `json:"actions"`
}

type EVOptions struct {
	Samples int      `json:"samples"`
	Seed    uint64   `json:"seed,string"`
	Style   Style    `json:"style"`
	Actions []Action `json:"actions"`
}

type statistic struct {
	n        int
	mean, m2 float64
}

func (s *statistic) add(value float64) {
	s.n++
	diff := value - s.mean
	s.mean += diff / float64(s.n)
	s.m2 += diff * (value - s.mean)
}

func (s statistic) interval() Interval {
	d := 0.0
	if s.n > 1 {
		d = 1.96 * math.Sqrt(s.m2/float64(s.n*(s.n-1)))
	}
	return Interval{s.mean, s.mean - d, s.mean + d}
}

func (h *Hand) ActionEV(ctx context.Context, viewer int, o EVOptions) (EVResult, error) {
	if viewer < 0 || viewer != h.actor || h.phase == Complete ||
		o.Samples < 32 || o.Samples > 2000 || len(o.Actions) > 12 {
		return EVResult{}, fmt.Errorf("action EV requires an acting seat, 32–2000 samples and at most 12 actions")
	}
	switch o.Style {
	case Standard, Pressure, Conservative, ForcedRunout:
	default:
		return EVResult{}, fmt.Errorf("unknown continuation policy")
	}
	v := h.Observe(viewer)
	belief, err := h.analysisBelief(v)
	if err != nil {
		return EVResult{}, err
	}
	if len(o.Actions) == 0 {
		for _, choice := range Choices(v) {
			o.Actions = append(o.Actions, choice.Action)
		}
	}
	foldIndex := slices.IndexFunc(o.Actions, func(a Action) bool { return a.Move == Fold })
	means, paired := make([]statistic, len(o.Actions)), make([]statistic, len(o.Actions))
	gains := make([]float64, len(o.Actions))
	random := newRNG(o.Seed)
	start := v.Seats[viewer].Stack
	for i := range o.Samples {
		if err := ctx.Err(); err != nil {
			return EVResult{}, err
		}
		seed := random.Uint64()
		world := h.redeterminize(belief, seed)
		for j, action := range o.Actions {
			branch := world.fork()
			if err := branch.Apply(viewer, action); err != nil {
				return EVResult{}, fmt.Errorf("action %d: %w", j, err)
			}
			coins := newRNG(seed ^ 0x949f5243)
			for steps := 0; branch.phase != Complete; steps++ {
				if steps >= 300 {
					return EVResult{}, fmt.Errorf("continuation exceeded 300 actions")
				}
				actor := branch.actor
				a := Baseline(branch.Observe(actor), o.Style, coins.Float64())
				if err := branch.Apply(actor, a); err != nil {
					return EVResult{}, fmt.Errorf("sample %d: %w", i, err)
				}
			}
			gains[j] = float64(branch.seats[viewer].stack - start)
			means[j].add(gains[j])
		}
		if foldIndex >= 0 {
			for j, gain := range gains {
				paired[j].add(gain - gains[foldIndex])
			}
		}
	}
	result := EVResult{Samples: o.Samples, Policy: o.Style,
		Belief:  belief.description(),
		Actions: make([]ActionValue, len(o.Actions))}
	for i, action := range o.Actions {
		result.Actions[i] = ActionValue{Action: action, Increment: means[i].interval()}
		if foldIndex >= 0 {
			estimate := paired[i].interval()
			result.Actions[i].VersusFold = &estimate
		}
	}
	return result, nil
}

// SnapshotAnalysis keeps private state inside the engine and isolates asynchronous analysis.
func (h *Hand) SnapshotAnalysis() *Hand { return h.fork() }

type drawBelief struct {
	viewer    int
	known     cardMask
	discards  []int
	completed int
}

func (b drawBelief) description() string {
	if b.completed != 0 {
		return "uniform unseen deal conditioned on your discarded cards and public draw counts; betting and draw selections do not update opponent ranges"
	}
	return "uniform assignment of unseen cards; observed betting does not update ranges"
}

func (h *Hand) analysisBelief(view View) (drawBelief, error) {
	if slices.ContainsFunc(view.Events, func(event Event) bool { return event.Kind == "reshuffle" }) {
		return drawBelief{}, fmt.Errorf("action EV after a reshuffle requires conditioning on recycled cards")
	}
	viewer := view.Viewer
	visible := []Cards{view.Board, view.Seats[viewer].Hole, view.Seats[viewer].Discarded}
	b := drawBelief{viewer: viewer, discards: make([]int, len(view.Seats))}
	for i, s := range view.Seats {
		visible = append(visible, s.Exposed)
		n := len(s.DrawCount)
		if h.phase == Drawing && h.drawRequests[i] != nil {
			// A submitted request is public as a count. It only moves cards
			// when the last seat finishes this pass.
			n--
		}
		for _, count := range s.DrawCount[:n] {
			b.discards[i] += count
		}
		b.completed += b.discards[i]
	}
	known, err := maskOf(h.profile.MinRank, visible...)
	if err != nil {
		return drawBelief{}, fmt.Errorf("invalid visible card state: %w", err)
	}
	b.known = known
	return b, nil
}

func (h *Hand) redeterminize(belief drawBelief, seed uint64) *Hand {
	shuffled := h.fork()
	shuffled.source = rand.NewPCG(seed, seed^0xb43a7228)
	shuffled.rng = rand.New(shuffled.source)
	random := newRNG(seed)
	unknown := unmasked(h.profile.MinRank, belief.known)
	shuffle(random, unknown)
	take := func(n int) Cards {
		result := unknown[:n:n]
		unknown = unknown[n:]
		return result
	}
	shuffled.muck = unmasked(h.profile.MinRank, ^h.seats[belief.viewer].dropped)
	for i, s := range shuffled.seats {
		if i == belief.viewer {
			continue
		}
		shuffled.seats[i].hole = take(len(s.hole))
		if h.phase == Drawing && h.drawRequests[i] != nil {
			indices := random.Perm(len(s.hole))
			shuffled.drawRequests[i] = indices[:len(h.drawRequests[i])]
		}
		discarded := take(belief.discards[i])
		mask, _ := maskOf(h.profile.MinRank, discarded)
		shuffled.seats[i].dropped = mask
		shuffled.muck = append(shuffled.muck, discarded...)
	}
	shuffled.burns = take(len(shuffled.burns))
	shuffled.deck = unknown
	return shuffled
}

func TournamentICM(stacks []Chips, prizes []float64) ([]float64, error) {
	if len(stacks) < 2 || len(stacks) > 9 || len(prizes) < 1 || len(prizes) > len(stacks) {
		return nil, fmt.Errorf("ICM supports 2–9 ranked live stacks")
	}
	var total Chips
	for _, stack := range stacks {
		if stack < 1 || stack > MaxStack {
			return nil, fmt.Errorf("each ICM stack must be positive")
		}
		total += stack
	}
	for i, p := range prizes {
		if p < 0 || !finite(p) || i > 0 && prizes[i-1] < p {
			return nil, fmt.Errorf("ICM payouts must be finite and nonincreasing")
		}
	}
	result := make([]float64, len(stacks))
	var walk func(uint, int, Chips, float64)
	walk = func(used uint, place int, left Chips, mass float64) {
		if place == len(prizes) {
			return
		}
		for i, stack := range stacks {
			if used&(1<<i) != 0 {
				continue
			}
			p := mass * float64(stack) / float64(left)
			result[i] += p * prizes[place]
			walk(used|1<<i, place+1, left-stack, p)
		}
	}
	walk(0, 0, total, 1)
	return result, nil
}
