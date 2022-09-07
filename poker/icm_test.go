package poker

import (
	"context"
	"math"
	"testing"
)

func TestICMAgainstPermutationOracle(t *testing.T) {
	for n := 2; n <= 7; n++ {
		stacks := make([]Chips, n)
		prizes := make([]float64, n)
		var table Chips
		for i := range n {
			stacks[i] = Chips(i*i + 3)
			prizes[i] = float64((n - i) * (n - i))
			table += stacks[i]
		}
		var order []int
		want := make([]float64, n)
		var permutation func()
		permutation = func() {
			if len(order) == n {
				mass := 1.
				left := table
				for _, seat := range order {
					mass *= float64(stacks[seat]) / float64(left)
					left -= stacks[seat]
				}
				for place, seat := range order {
					want[seat] += mass * prizes[place]
				}
				return
			}
			for i := range n {
				found := false
				for _, prior := range order {
					found = found || prior == i
				}
				if !found {
					order = append(order, i)
					permutation()
					order = order[:len(order)-1]
				}
			}
		}
		permutation()
		got, err := TournamentICM(stacks, prizes)
		if err != nil {
			t.Fatal(err)
		}
		for i := range n {
			if math.Abs(got[i]-want[i]) > 1e-10 {
				t.Fatalf("seat %d with %d entries: got %v want %v", i, n, got, want)
			}
		}
	}
}

func TestICMActionValuesAndBustOrder(t *testing.T) {
	p := terminalICM([]Chips{20, 40, 20, 60}, []seat{{stack: 0}, {stack: 0}, {stack: 0}, {stack: 140}}, []float64{100, 60, 30, 10})
	for i, want := range []float64{20, 60, 20, 100} {
		if p[i] != want {
			t.Fatalf("simultaneous elimination tie: %v", p)
		}
	}
	hand := needHand(t, setup("holdem-nl", 22, 22), 101)
	want, _ := TournamentICM([]Chips{21, 23}, []float64{100, 50})
	result, err := hand.ActionEV(context.Background(), hand.actor, EVOptions{
		Samples: 32, Seed: 4, Style: ForcedRunout, Actions: []Action{{Move: Fold}, {Move: Call}}, Prizes: []float64{100, 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if p := result.Actions[0].Payout; p == nil || math.Abs(p.Mean-want[0]) > 1e-10 || p.Low != p.High {
		t.Fatalf("fold payout must match exact deterministic ICM: %+v", p)
	}
	if p := result.Actions[0].PayoutVsFold; p == nil || p.Mean != 0 {
		t.Fatalf("fold payout baseline: %+v", p)
	}
}
