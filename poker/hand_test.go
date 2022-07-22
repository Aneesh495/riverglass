package poker

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
)

func setup(id string, stacks ...Chips) Setup {
	s := StandardStakes
	if p, _ := FindProfile(id); p.Forced == Blinds {
		s.Ante = 0
	}
	return Setup{Profile: id, Stacks: stacks, Stakes: s}
}

func needHand(t *testing.T, setup Setup, seed uint64) *Hand {
	t.Helper()
	h, err := NewHand(setup, seed)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func apply(t *testing.T, h *Hand, action Action) {
	t.Helper()
	if err := h.Apply(h.actor, action); err != nil {
		t.Fatalf("%s street %d seat %d %+v: %v", h.profile.ID, h.street, h.actor, action, err)
	}
}

func passive(h *Hand) Action {
	for _, move := range h.legal().Moves {
		if move == Check || move == Call {
			return Action{Move: move}
		}
	}
	a := Action{Move: Discard}
	if h.profile.Family == Community {
		a.Indices = []int{0}
	}
	return a
}

func checkStock(t *testing.T, h *Hand) {
	t.Helper()
	groups := []Cards{h.board, h.deck, h.burns, h.muck}
	var total, start Chips
	for i, s := range h.seats {
		groups = append(groups, s.hole, s.exposed)
		total += s.stack
		if h.phase != Complete {
			total += s.committed
		}
		start += h.setup.Stacks[i]
	}
	if total != start {
		t.Fatalf("%s stock %d != %d", h.profile.ID, total, start)
	}
	mask, err := maskOf(h.profile.MinRank, groups...)
	if err != nil || mask != (1<<52-1)^((1<<((h.profile.MinRank-2)*4))-1) {
		t.Fatalf("%s conservation of cards: %x, %v", h.profile.ID, mask, err)
	}
}

func TestEachProfileTransitions(t *testing.T) {
	hands := 8
	if os.Getenv("RIVERGLASS_EXHAUSTIVE") == "1" {
		hands = 420
	}
	transitions := 0
	for _, p := range Profiles() {
		for seed := range hands {
			stack := make([]Chips, p.MaxSeats)
			if seed%2 == 0 {
				stack = stack[:2]
			}
			for i := range stack {
				stack[i] = 30 + Chips(i)
			}
			h := needHand(t, setup(p.ID, stack...), uint64(seed))
			rng := newRNG(uint64(seed + 573))
			for h.phase != Complete {
				if len(h.decisions) > 350 {
					t.Fatal("unbounded hand")
				}
				checkStock(t, h)
				a := passive(h)
				l := h.legal()
				if p.Family == Draw && h.phase == Drawing {
					// A legal shortage can depend on historical self-blockers.
					// Test replacements separately, and stand pat in this sweep.
					a.Indices = nil
				}
				if seed%4 == 1 && rng.IntN(5) == 0 && slices.Contains(l.Moves, Raise) {
					a = Action{Move: Raise, To: l.MaxTo}
				}
				if seed%4 == 3 && rng.IntN(5) == 0 && slices.Contains(l.Moves, Fold) {
					a = Action{Move: Fold}
				}
				apply(t, h, a)
				transitions++
			}
			checkStock(t, h)
			if h.settlement == nil {
				t.Fatal(p.ID)
			}
		}
	}
	t.Logf("checked %d transitions across %d profiles", transitions, len(Profiles()))
	if hands == 420 && transitions < 100_000 {
		t.Fatal("transition sweep below requested workload")
	}
}

func TestOmahaPotLimitAndReopening(t *testing.T) {
	h := needHand(t, setup("omaha4-pl", 100, 100, 100), 0)
	if got := h.legal(); h.actor != 0 || got.Call != 2 || got.MinTo != 4 || got.MaxTo != 7 {
		t.Fatalf("first pot raise-to: %+v", got)
	}
	apply(t, h, Action{Move: Raise, To: 7})
	if got := h.legal(); got.MinTo != 12 || got.MaxTo != 23 {
		t.Fatalf("second pot raise-to: %+v", got)
	}
	h = needHand(t, setup("holdem-nl", 100, 10, 14, 100), 2)
	apply(t, h, Action{Move: Raise, To: 8})
	apply(t, h, Action{Move: Call})
	apply(t, h, Action{Move: Raise, To: 10})
	apply(t, h, Action{Move: Raise, To: 14})
	if h.actor != 3 || !slices.Contains(h.legal().Moves, Raise) || h.legal().MinTo != 20 {
		t.Fatalf("two short all-ins must reopen at six chips: %+v", h.legal())
	}
}

func TestStreetPrivacyAndShortage(t *testing.T) {
	h := needHand(t, setup("courchevel-pl", 80, 80), 8)
	if len(h.board) != 1 || len(h.burns) != 1 || len(h.Observe(0).Seats[1].Hole) != 0 {
		t.Fatal("first flop card or hole redaction")
	}
	for h.street < 1 {
		apply(t, h, passive(h))
	}
	if len(h.board) != 3 || len(h.burns) != 1 {
		t.Fatal("Courchevel completes the already-started flop")
	}
	h = needHand(t, setup("stud7-fl", 50, 50, 50, 50, 50, 50, 50, 50), 2)
	for h.phase != Complete {
		apply(t, h, passive(h))
	}
	if len(h.board) != 1 || len(h.burns) != 3 {
		t.Fatal("eight-way stud must use a common final card with a short stub")
	}
	for _, s := range h.seats {
		if len(s.hole) != 2 || len(s.exposed) != 4 {
			t.Fatal("unexpected stud visibility")
		}
	}
	for _, test := range []struct {
		id     string
		street int
	}{{"pineapple-nl", 0}, {"crazy-pineapple-nl", 1}} {
		h = needHand(t, setup(test.id, 80, 80), 9)
		for h.phase != Drawing {
			apply(t, h, passive(h))
		}
		if h.street != test.street || h.legal().MinDiscard != 1 || len(h.seats[0].hole) != 3 {
			t.Fatal(test.id, h.street, h.legal())
		}
	}
}

func TestDrawReplacementsAndObservation(t *testing.T) {
	h := needHand(t, setup("27-triple-fl", 50, 50, 50, 50, 50, 50), 7)
	for h.phase != Drawing {
		apply(t, h, passive(h))
	}
	old := make([]Cards, len(h.seats))
	for i, s := range h.seats {
		old[i] = s.hole.Clone()
	}
	view := h.Observe(h.actor)
	fork := h.fork()
	slices.Reverse(fork.deck)
	for i := range fork.seats {
		if i != h.actor {
			fork.seats[i].hole[0], fork.deck[i] = fork.deck[i], fork.seats[i].hole[0]
		}
	}
	if !reflect.DeepEqual(view, fork.Observe(h.actor)) {
		t.Fatal("latent deck and opponent holes changed observation")
	}
	before, _ := json.Marshal(view)
	if h.Apply(h.actor, Action{Move: Discard, Indices: []int{0, 0}}) == nil {
		t.Fatal("accepted duplicate discard")
	}
	after, _ := json.Marshal(h.Observe(h.actor))
	if string(before) != string(after) {
		t.Fatal("rejected action mutated observation")
	}
	for h.phase == Drawing {
		apply(t, h, Action{Move: Discard, Indices: []int{0, 1, 2, 3, 4}})
	}
	for i, s := range h.seats {
		for _, c := range s.hole {
			if slices.Contains(old[i], c) {
				t.Fatalf("seat %d got its own discard %s", i, c)
			}
		}
	}
	if !slices.ContainsFunc(h.events, func(e Event) bool { return e.Kind == "reshuffle" }) {
		t.Fatal("expected constrained reshuffle")
	}
	checkStock(t, h)
}

func TestSplitEligibilityAndRefund(t *testing.T) {
	values := []HandValue{{10, 20}, {30, 0}, {30, 15}, {60, 80}}
	s, err := Settle([]Chips{5, 9, 12, 5}, []bool{false, false, false, true}, values, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Paid, []Chips{10, 7, 11, 0}) || !reflect.DeepEqual(s.Refund, []Chips{0, 0, 3, 0}) ||
		len(s.Pots) != 2 || !reflect.DeepEqual(s.Pots[1].SplitWinners, []int{2}) {
		t.Fatalf("main and side payouts are isolated: %+v", s)
	}
	noLow, err := Settle([]Chips{3, 3, 3}, []bool{false, false, true}, []HandValue{{4, 0}, {4, 0}, {}}, 0)
	if err != nil || !reflect.DeepEqual(noLow.Paid, []Chips{4, 5, 0}) {
		t.Fatalf("no low plus odd chip: %+v %v", noLow, err)
	}
}

func TestFoldedTiersShareOddChipDecision(t *testing.T) {
	rank := []HandValue{{20, 10}, {10, 20}, {}, {}, {}}
	result, err := Settle([]Chips{10, 10, 7, 4, 1}, []bool{false, false, true, true, true}, rank, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pots) != 1 || result.Pots[0].Amount != 32 ||
		!reflect.DeepEqual(result.Paid, []Chips{16, 16, 0, 0, 0}) {
		t.Fatalf("folded contributions must not add a second odd-chip split: %+v", result)
	}
}

func TestDrawAssignmentCanReserveUniqueReplacement(t *testing.T) {
	deck := cards("As 2h 7d")
	h := &Hand{deck: deck.Clone(), seats: make([]seat, 3)}
	h.seats[1].dropped = cardMask(1)<<deck[1] | cardMask(1)<<deck[2]
	h.seats[2].dropped = cardMask(1) << deck[2]
	if err := h.replacements([]int{0, 1, 2}); err != nil {
		t.Fatal(err)
	}
	want := []Card{deck[2], deck[0], deck[1]}
	for seat, card := range want {
		if !slices.Equal(h.seats[seat].hole, Cards{card}) {
			t.Fatalf("seat %d got %v, want %v", seat, h.seats[seat].hole, card)
		}
	}
	if len(h.events) != 0 || len(h.deck) != 0 {
		t.Fatal("a feasible stub should not require a reshuffle")
	}
}
