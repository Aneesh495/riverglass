package poker

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestOffTreeRiverQuantifiesOmittedValue(t *testing.T) {
	conf := setup("holdem-nl", 80, 80)
	conf.DeckPrefix = cards("As 4h Ks 5d 6c Qs Js Ts 7d 2d 8d 3d")
	h := needHand(t, conf, 644)
	for h.street < 3 {
		apply(t, h, passive(h))
	}
	view := h.Observe(h.actor)
	if h.actor != 1 || view.Pot != 4 || !slices.Equal(view.Seats[1].Hole, cards("As Ks")) {
		t.Fatalf("unexpected river fixture: %+v", view)
	}

	options := EVOptions{Samples: 32, Seed: 83, Style: ForcedRunout}
	abstract, err := h.ActionEV(context.Background(), h.actor, options)
	if err != nil || len(abstract.Actions) != 2 {
		t.Fatalf("unexpected abstract action menu: %+v, %v", abstract, err)
	}
	check, bet := abstract.Actions[0], abstract.Actions[1]
	if check.Action.Move != Check || check.Increment != (Interval{4, 4, 4}) ||
		bet.Action.To != 2 || bet.Increment != (Interval{6, 6, 6}) {
		t.Fatalf("a checked royal should earn four chips and a called two-chip bet six: %+v", abstract)
	}
	options.ExtraActions = []Action{{Move: Raise, To: 12}}
	result, err := h.ActionEV(context.Background(), h.actor, options)
	if err != nil || len(result.Actions) != 3 {
		t.Fatalf("missing custom twelve-chip bet: %+v, %v", result, err)
	}
	custom := result.Actions[2]
	if custom.Action.To != 12 || custom.Increment != (Interval{16, 16, 16}) ||
		!reflect.DeepEqual(abstract.Actions, result.Actions[:2]) {
		t.Fatalf("custom bet should earn ten more chips on the same sampled worlds: %+v", result)
	}
	t.Logf("river fixture: abstract best %.0f chips, off-menu bet %.0f, gap %.0f", bet.Increment.Mean,
		custom.Increment.Mean, custom.Increment.Mean-bet.Increment.Mean)
}

type cancellationProbe struct {
	context.Context
	stop   context.CancelFunc
	checks int
}

func (probe *cancellationProbe) Err() error {
	probe.checks--
	if probe.checks == 0 {
		probe.stop()
	}
	return probe.Context.Err()
}

func TestAnalysisCancellationAndWorkLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := needHand(t, setup("holdem-nl", 80, 80), 640)
	before := h.Observe(h.actor)
	// The fifth check is inside the first continuation, after applying
	// the decision to the sampled world.
	probe := &cancellationProbe{Context: ctx, stop: cancel, checks: 5}
	options := EVOptions{Samples: 32, Seed: 83, Style: ForcedRunout, Actions: []Action{{Move: Call}}}
	result, err := h.ActionEV(probe, h.actor, options)
	if !errors.Is(err, context.Canceled) || len(result.Actions) != 0 || !reflect.DeepEqual(before, h.Observe(h.actor)) {
		t.Fatalf("interruption returned a result or changed the original hand: %+v %v", result, err)
	}

	scenario := Scenario{Profile: "a5-triple-fl", DrawsRemaining: 2, Seats: []RangeSeat{
		{Range: []WeightedHand{weighted("As 2c 3h 9c Jd", 1)}},
		{Range: []WeightedHand{weighted("Ac 2d 4s 9s Qh", 1)}},
	}}
	if _, err := Equity(context.Background(), scenario, EquityOptions{Budget: 10}); err == nil ||
		!strings.Contains(err.Error(), "select sampled equity") {
		t.Fatalf("multi-draw exact equity needs an explicit unsupported diagnostic: %v", err)
	}
	scenario.DrawsRemaining = 0
	if _, err := Equity(context.Background(), scenario, EquityOptions{Budget: 1}); !errors.Is(err, ErrEquityBudget) {
		t.Fatalf("the enumeration limit must surface without partial results: %v", err)
	}
	if _, err := Equity(ctx, scenario, EquityOptions{Budget: 10}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a canceled equity request should return immediately: %v", err)
	}
}
