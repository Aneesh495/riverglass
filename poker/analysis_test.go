package poker

import (
	"context"
	"math"
	"reflect"
	"testing"
)

func weighted(text string, weight float64) WeightedHand { return WeightedHand{cards(text), weight} }

func TestJointConditioning(t *testing.T) {
	// A-A vs Q-Q, K-K vs A-A, and K-K vs Q-Q remain feasible.
	// Their unnormalized probabilities are 15, 2, and 5.
	s := Scenario{Profile: "holdem-nl", Board: cards("2c 4h 6s 8c Td"), Seats: []RangeSeat{
		{Range: []WeightedHand{weighted("As Ah", 3), weighted("Ks Kh", 1)}},
		{Range: []WeightedHand{weighted("As Ac", 2), weighted("Qs Qh", 5)}},
	}}
	ctx := context.Background()
	exact, err := Equity(ctx, s, EquityOptions{Budget: 100})
	if err != nil {
		t.Fatal(err)
	}
	if exact.Deals != 3 || math.Abs(exact.Seats[0].Share.Mean-20./22) > 1e-12 {
		t.Fatalf("joint exact %+v", exact)
	}
	sampled, err := Equity(ctx, s, EquityOptions{Samples: 16000, Budget: 40000, Seed: 29})
	if err != nil {
		t.Fatal(err)
	}
	first := sampled.Seats[0].Share
	if sampled.Attempts <= sampled.Deals || first.Low > 20./22 || first.High < 20./22 {
		t.Fatalf("conditional sample %+v", sampled)
	}
	s.Seats[1].Range = []WeightedHand{weighted("As Ac", 1)}
	s.Seats[0].Range = s.Seats[0].Range[:1]
	if _, err = Equity(ctx, s, EquityOptions{Budget: 100}); err == nil {
		t.Fatal("all conflicting range combinations must fail")
	}
}

func TestRepresentativeEquityRunouts(t *testing.T) {
	ctx := context.Background()
	s := Scenario{Profile: "omaha4-hilo-pl", Board: cards("3s 4d 8h Kd Qc"), Seats: []RangeSeat{
		{Range: []WeightedHand{weighted("Ac 2c Js Jd", 1)}},
		{Range: []WeightedHand{weighted("Ks Kh 2d 9d", 1)}},
	}}
	result, err := Equity(ctx, s, EquityOptions{Budget: 100})
	if err != nil || result.Seats[0].Secondary != .5 || result.Seats[1].Primary != .5 {
		t.Fatalf("Omaha split result %+v: %v", result, err)
	}
	s = Scenario{Profile: "razz-fl", Seats: []RangeSeat{
		{Range: []WeightedHand{weighted("As 2s 5s", 1)}, Exposed: cards("3s 4s 9s Js")},
		{Range: []WeightedHand{weighted("Ah 2h 6h", 1)}, Exposed: cards("3h 4h 9h Jh")},
	}}
	result, err = Equity(ctx, s, EquityOptions{Budget: 100})
	if err != nil || result.Seats[0].Share.Mean != 1 {
		t.Fatalf("Razz result %+v: %v", result, err)
	}
	s = Scenario{Profile: "badeucy-fl", DrawsRemaining: 3, Seats: []RangeSeat{
		{Range: []WeightedHand{weighted("As 2d 5h Jh Qc", 1)}},
		{Range: []WeightedHand{weighted("Ah 3h 5s 6d 8c", 1)}},
	}}
	result, err = Equity(ctx, s, EquityOptions{Samples: 100, Budget: 100, Seed: 79})
	if err != nil || result.Deals != 100 || math.Abs(result.Seats[0].Share.Mean+result.Seats[1].Share.Mean-1) > 1e-12 {
		t.Fatalf("split draw %+v: %v", result, err)
	}
}

func TestIncrementAndLatentInvariance(t *testing.T) {
	h := needHand(t, setup("holdem-nl", 22, 22), 101)
	o := EVOptions{Samples: 48, Seed: 4, Style: ForcedRunout, Actions: []Action{{Move: Fold}, {Move: Call}}}
	r, err := h.ActionEV(context.Background(), h.actor, o)
	if err != nil {
		t.Fatal(err)
	}
	if r.Actions[0].Increment != (Interval{}) || r.Actions[0].VersusFold == nil ||
		*r.Actions[0].VersusFold != (Interval{}) {
		t.Fatal("fold returns no chips from equal-budget default state")
	}
	alternate := h.fork()
	alternate.seats[1].hole[0], alternate.deck[0] = alternate.deck[0], alternate.seats[1].hole[0]
	alternate.source.Uint64()
	other, err := alternate.ActionEV(context.Background(), h.actor, o)
	if err != nil || !reflect.DeepEqual(r, other) {
		t.Fatal("latent hand changes affected reported EV", r, other, err)
	}
	icm, err := TournamentICM([]Chips{3, 1}, []float64{100, 20})
	if err != nil || !reflect.DeepEqual(icm, []float64{80, 40}) {
		t.Fatal("ICM", icm, err)
	}
}

func TestSeededReplay(t *testing.T) {
	h := needHand(t, setup("27-triple-fl", 30, 30), 75)
	for h.phase != Complete {
		a := passive(h)
		if h.phase == Drawing {
			a.Indices = []int{0, 1}
		}
		apply(t, h, a)
		if h.phase != Complete {
			if _, ok := h.Replay(); ok {
				t.Fatal("live seed must not be exported as a completed record")
			}
		}
	}
	replay, ok := h.Replay()
	if !ok {
		t.Fatal("missing completed replay")
	}
	reconstructed, err := Reconstruct(replay, len(replay.Decisions))
	if err != nil || !reflect.DeepEqual(h.Observe(0), reconstructed.Observe(0)) {
		t.Fatal("replay did not reconstruct the hand", err)
	}
	replay.Decisions[0].Seat = 1 - replay.Decisions[0].Seat
	if _, err := Reconstruct(replay, len(replay.Decisions)); err == nil {
		t.Fatal("replay accepted altered actor")
	}
}

func TestOriginalPolicyRouting(t *testing.T) {
	m, err := Train(context.Background(), TrainConfig{Seed: 345, Hands: 16})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range Profiles() {
		h := needHand(t, MatchSetup(p, []Chips{44, 44}, 0), 5)
		v := h.Observe(h.actor)
		a, err := m.Act(v, Tendencies{}, .92)
		if err != nil {
			t.Fatal(p.ID, err)
		}
		apply(t, h, a)
	}
	delete(m.Heads, "razz-fl")
	if m.Validate() == nil {
		t.Fatal("incomplete model mapping passed validation")
	}
}

func TestActionEVConditionsOnPrivateDiscards(t *testing.T) {
	h := needHand(t, setup("27-triple-fl", 40, 40), 781)
	for h.phase != Drawing {
		apply(t, h, passive(h))
	}
	for h.phase == Drawing {
		apply(t, h, Action{Move: Discard, Indices: []int{0, 1}})
	}

	viewer := h.actor
	other := 1 - viewer
	view := h.Observe(viewer)
	if len(view.Seats[viewer].Discarded) != 2 || len(view.Seats[other].Discarded) != 0 ||
		len(h.Observe(-1).Seats[viewer].Discarded) != 0 {
		t.Fatal("historical discard ownership leaked")
	}
	belief, err := h.analysisBelief(view)
	if err != nil {
		t.Fatal(err)
	}
	for seed := range 40 {
		sampled := h.redeterminize(belief, uint64(seed))
		checkStock(t, sampled)
		if reflected := sampled.Observe(viewer); !reflect.DeepEqual(view, reflected) {
			t.Fatal("resampling changed observable history")
		}
	}
	options := EVOptions{Samples: 48, Seed: 82, Style: ForcedRunout}
	actual, err := h.ActionEV(context.Background(), viewer, options)
	if err != nil {
		t.Fatal(err)
	}
	alternate := h.fork()
	// Exchange an opponent's earlier discard with a different unseen card.
	for i, c := range alternate.muck {
		if alternate.seats[other].dropped.contains(c) {
			replacement := alternate.deck[0]
			alternate.muck[i], alternate.deck[0] = replacement, c
			alternate.seats[other].dropped ^= 1<<c | 1<<replacement
			break
		}
	}
	alternate.seats[other].hole[0], alternate.deck[0] = alternate.deck[0], alternate.seats[other].hole[0]
	alternate.source.Uint64()
	again, err := alternate.ActionEV(context.Background(), viewer, options)
	if err != nil || !reflect.DeepEqual(actual, again) {
		t.Fatal("latent discard or deck changes affected action EV", err)
	}
	for h.phase != Drawing {
		apply(t, h, passive(h))
	}
	apply(t, h, Action{Move: Discard, Indices: []int{4}})
	pending := h.Observe(h.actor)
	belief, err = h.analysisBelief(pending)
	if err != nil {
		t.Fatal(err)
	}
	if belief.completed != 4 || !reflect.DeepEqual(pending, h.redeterminize(belief, 93).Observe(h.actor)) {
		t.Fatal("pending discard advanced the hidden history")
	}
}

func TestPairedLearnerDeterministicRouting(t *testing.T) {
	conf := TrainConfig{Seed: 713, Hands: 36, Revision: PolicyV2}
	model, err := Train(context.Background(), conf)
	if err != nil {
		t.Fatal(err)
	}
	repeat, err := Train(context.Background(), conf)
	if err != nil || !reflect.DeepEqual(model, repeat) {
		t.Fatal("paired training did not reproduce the checkpoint", err)
	}
	for _, p := range Profiles() {
		h := needHand(t, MatchSetup(p, []Chips{60, 60}, 0), uint64(8271))
		view := h.Observe(h.actor)
		choices := Choices(view)
		anchor := anchoredCandidate(view, choices)
		if anchor < 0 {
			t.Fatalf("anchor absent from %s", p.ID)
		}
		a, err := model.Act(view, Tendencies{}, .5)
		if err != nil {
			t.Fatal(err)
		}
		apply(t, h, a)
	}
	h := needHand(t, setup("holdem-nl", 60, 60), 17)
	view := h.Observe(h.actor)
	choices := Choices(view)
	anchor := anchoredCandidate(view, choices)
	alternative := (anchor + 1) % len(choices)
	neutral := Head{Updates: 1}
	if picked := learnedCorrection(neutral, choices, anchor, correctionFeatures(view, Tendencies{})); picked != anchor {
		t.Fatal("zero correction should keep the fallback")
	}
	neutral.Weights[choices[alternative].Class][0] = 1
	if picked := learnedCorrection(neutral, choices, anchor, correctionFeatures(view, Tendencies{})); picked != alternative {
		t.Fatal("the learned correction did not reach action selection")
	}
}

func TestOffTreeActionIsComparedAndBounded(t *testing.T) {
	hand := needHand(t, setup("holdem-nl", 50, 50), 543)
	opts := EVOptions{Samples: 32, Seed: 83, Style: ForcedRunout, ExtraActions: []Action{
		{Move: Raise, To: 12}, {Move: Raise, To: 12},
	}}
	pre := hand.Observe(hand.actor)
	result, err := hand.ActionEV(context.Background(), hand.actor, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != len(Choices(pre))+1 || result.Actions[len(result.Actions)-1].Action.To != 12 {
		t.Fatalf("expected one comparison for the additional raise: %+v", result.Actions)
	}
	if !reflect.DeepEqual(pre, hand.Observe(hand.actor)) {
		t.Fatal("EV changed the live action state")
	}
	opts.ExtraActions = []Action{{Move: Raise, To: 51}}
	if _, err = hand.ActionEV(context.Background(), hand.actor, opts); err == nil {
		t.Fatal("accepted a raise beyond the stack")
	}
}

func TestExactFinalDrawNormalizesByAssignment(t *testing.T) {
	weak := weighted("2c 3d 4h 5s Kc", 1)
	pat := weighted("2c 3d 4h 5s 7h", 1)
	opponent := weighted("2d 3h 4s 6c 8d", 1)
	available := (cardMask(1) << cards("9s")[0])
	for _, hand := range []WeightedHand{weak, pat, opponent} {
		mask, err := maskOf(2, hand.Cards)
		if err != nil {
			t.Fatal(err)
		}
		available |= mask
	}
	s := Scenario{Profile: "27-single-nl", Dead: unmasked(2, available), DrawsRemaining: 1,
		Seats: []RangeSeat{{Range: []WeightedHand{weak, pat}}, {Range: []WeightedHand{opponent}}}}
	exact, err := Equity(context.Background(), s, EquityOptions{Budget: 100})
	if err != nil {
		t.Fatal(err)
	}
	if exact.Deals != 3 || math.Abs(exact.Seats[0].Share.Mean-.75) > 1e-12 {
		t.Fatalf("each starting assignment needs its own normalized draw distribution: %+v", exact)
	}
	sampled, err := Equity(context.Background(), s, EquityOptions{Samples: 8000, Budget: 9000, Seed: 897})
	if err != nil {
		t.Fatal(err)
	}
	i := sampled.Seats[0].Share
	if i.Low > .75 || i.High < .75 || math.Abs(i.Mean-.75) > .018 {
		t.Fatalf("sampled draw disagrees with the 3/4 independent outcome: %+v", i)
	}
}
