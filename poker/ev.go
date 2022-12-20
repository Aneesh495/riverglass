package poker

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

type ActionValue struct {
	Action       Action    `json:"action"`
	Increment    Interval  `json:"incrementalChips"`
	VersusFold   *Interval `json:"versusFold,omitempty"`
	Payout       *Interval `json:"payout,omitempty"`
	PayoutVsFold *Interval `json:"payoutVsFold,omitempty"`
}

type EVResult struct {
	Samples    int           `json:"samples"`
	Policy     Style         `json:"continuation"`
	Belief     string        `json:"belief"`
	Actions    []ActionValue `json:"actions"`
	PayoutRule string        `json:"payoutRule,omitempty"`
}

type EVOptions struct {
	Samples      int       `json:"samples"`
	Seed         uint64    `json:"seed,string"`
	Style        Style     `json:"style"`
	Actions      []Action  `json:"actions"`
	Prizes       []float64 `json:"prizes,omitempty"`
	ExtraActions []Action  `json:"extraActions,omitempty"`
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
	if err := ctx.Err(); err != nil {
		return EVResult{}, err
	}
	if viewer < 0 || viewer != h.actor || h.phase == Complete ||
		o.Samples < 32 || o.Samples > 2000 || len(o.Actions)+len(o.ExtraActions) > 12 {
		return EVResult{}, fmt.Errorf("action EV requires an acting seat, 32–2000 samples and at most 12 actions")
	}
	switch o.Style {
	case Standard, Pressure, Conservative, ForcedRunout:
	default:
		return EVResult{}, fmt.Errorf("unknown continuation policy")
	}
	withPayouts := len(o.Prizes) > 0
	if withPayouts {
		if err := validatePrizes(len(h.seats), o.Prizes); err != nil {
			return EVResult{}, err
		}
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
	actions := slices.Clone(o.Actions)
	for _, want := range o.ExtraActions {
		if !slices.ContainsFunc(actions, func(got Action) bool {
			return want.Move == got.Move && want.To == got.To && slices.Equal(want.Indices, got.Indices)
		}) {
			actions = append(actions, want)
		}
	}
	if len(actions) > 12 {
		return EVResult{}, fmt.Errorf("comparison exceeds 12 unique actions")
	}
	o.Actions = actions
	foldIndex := slices.IndexFunc(o.Actions, func(a Action) bool { return a.Move == Fold })
	means, paired := make([]statistic, len(o.Actions)), make([]statistic, len(o.Actions))
	gains := make([]float64, len(o.Actions))
	payouts, payoutPaired := make([]statistic, len(o.Actions)), make([]statistic, len(o.Actions))
	payoutValues := make([]float64, len(o.Actions))
	random := newRNG(o.Seed)
	start := v.Seats[viewer].Stack
	for i := range o.Samples {
		if err := ctx.Err(); err != nil {
			return EVResult{}, err
		}
		seed := random.Uint64()
		var world *Hand
		if belief.recycled == nil {
			world = h.redeterminize(belief, seed)
		} else {
			world, err = belief.recycled.sample(ctx, seed)
			if err != nil {
				return EVResult{}, err
			}
		}
		for j, action := range o.Actions {
			after, err := rolloutHand(ctx, world, viewer, action, o.Style, seed)
			if err != nil {
				return EVResult{}, fmt.Errorf("action %d sample %d: %w", j, i, err)
			}
			gains[j] = float64(after.seats[viewer].stack - start)
			means[j].add(gains[j])
			if withPayouts {
				payoutValues[j] = terminalICM(h.setup.Stacks, after.seats, o.Prizes)[viewer]
				payouts[j].add(payoutValues[j])
			}
		}
		if foldIndex >= 0 {
			for j, gain := range gains {
				paired[j].add(gain - gains[foldIndex])
				if withPayouts {
					payoutPaired[j].add(payoutValues[j] - payoutValues[foldIndex])
				}
			}
		}
	}
	result := EVResult{Samples: o.Samples, Policy: o.Style,
		Belief:  belief.description(),
		Actions: make([]ActionValue, len(o.Actions))}
	if withPayouts {
		result.PayoutRule = "Independent Chip Model for survivors; simultaneous eliminations rank by starting stack, with ties sharing prizes"
	}
	for i, action := range o.Actions {
		result.Actions[i] = ActionValue{Action: action, Increment: means[i].interval()}
		if withPayouts {
			estimate := payouts[i].interval()
			result.Actions[i].Payout = &estimate
		}
		if foldIndex >= 0 {
			if withPayouts {
				estimate := payoutPaired[i].interval()
				result.Actions[i].PayoutVsFold = &estimate
			}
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
	recycled  *recycleObservation
}

func (b drawBelief) description() string {
	if b.recycled != nil {
		return "sampled draw history conditioned on public draw counts, recycle timing, your current cards and discard set; prior discard indices are uniform and betting does not update ranges"
	}
	if b.completed != 0 {
		return "uniform unseen deal conditioned on your discarded cards and public draw counts; betting and draw selections do not update opponent ranges"
	}
	return "uniform assignment of unseen cards; observed betting does not update ranges"
}

func (h *Hand) analysisBelief(view View) (drawBelief, error) {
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
	if slices.ContainsFunc(view.Events, func(event Event) bool { return event.Kind == "reshuffle" }) {
		b.recycled = observeRecycle(h.setup, view)
	}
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
