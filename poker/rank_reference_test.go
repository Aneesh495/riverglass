package poker

import (
	"cmp"
	"os"
	"slices"
	"testing"
)

// Count equal occurrences after translating ace. The production low scorer
// uses a rank histogram, a qualifier mask and the shared group table.
func referenceAceLow(cards Cards, qualifies bool) Score {
	type occurrence struct {
		count int
		rank  int
	}
	var order [5]int
	for i, card := range cards {
		order[i] = card.Rank()
		if order[i] == 14 {
			order[i] = 1
		}
	}
	slices.Sort(order[:])
	var groups [5]occurrence
	count := 0
	for _, rank := range order {
		if count > 0 && groups[count-1].rank == rank {
			groups[count-1].count++
		} else {
			groups[count] = occurrence{1, rank}
			count++
		}
	}
	if qualifies && (count != 5 || order[4] > 8) {
		return 0
	}
	slices.SortFunc(groups[:count], func(a, b occurrence) int {
		if order := cmp.Compare(b.count, a.count); order != 0 {
			return order
		}
		return cmp.Compare(b.rank, a.rank)
	})
	var category Score
	switch {
	case groups[0].count == 4:
		category = 7
	case groups[0].count == 3 && groups[1].count == 2:
		category = 6
	case groups[0].count == 3:
		category = 3
	case groups[0].count == 2 && groups[1].count == 2:
		category = 2
	case groups[0].count == 2:
		category = 1
	}
	score := category << 20
	for i := range count {
		score += Score(groups[i].rank) << (4 * (4 - i))
	}
	return 16_777_215 - score
}

func TestLowFiveDifferential(t *testing.T) {
	full := os.Getenv("RIVERGLASS_EXHAUSTIVE") == "1"
	visited, checked, qualifiers := 0, 0, 0
	choose(Deck(2), 5, func(hand Cards) {
		visited++
		if !full && visited%311 != 0 {
			return
		}
		for _, mode := range []Ranker{Low27, LowA5, Low8} {
			var want Score
			switch mode {
			case Low27:
				want = 16_777_215 - referenceStraightHigh(hand, false, false)
			case LowA5:
				want = referenceAceLow(hand, false)
			case Low8:
				want = referenceAceLow(hand, true)
			}
			got := five(hand, mode)
			if got != want {
				t.Fatalf("%v %s got %x want %x", hand, mode, got, want)
			}
			if got > 0 && mode == Low8 {
				qualifiers++
			}
		}
		checked++
	})
	// Choose five distinct ranks from ace through eight, with four suits per rank.
	if full && (checked != 2598960 || qualifiers != 57344) {
		t.Fatalf("outcome count %d, eight-or-better qualifiers %d", checked, qualifiers)
	}
	t.Logf("lowball compared %d deals per ranker with %d qualifying lows", checked, qualifiers)
}

func referenceOmaha(hand, board Cards, split bool) HandValue {
	var best HandValue
	for i := range hand {
		for j := i + 1; j < len(hand); j++ {
			for a := range board {
				for b := a + 1; b < len(board); b++ {
					for c := b + 1; c < len(board); c++ {
						cards := Cards{hand[i], hand[j], board[a], board[b], board[c]}
						best.Primary = max(best.Primary, referenceHigh(cards, false))
						if split {
							best.Secondary = max(best.Secondary, referenceAceLow(cards, true))
						}
					}
				}
			}
		}
	}
	return best
}

func TestOmahaSelectionOracle(t *testing.T) {
	type rule struct {
		name string
		hole int
		low  bool
	}
	profiles := []rule{
		{"omaha4-pl", 4, false}, {"omaha4-hilo-fl", 4, true}, {"omaha4-hilo-pl", 4, true},
		{"omaha5-pl", 5, false}, {"omaha5-hilo-pl", 5, true},
		{"omaha6-pl", 6, false}, {"omaha6-hilo-pl", 6, true},
		{"courchevel-pl", 5, false}, {"courchevel-hilo-pl", 5, true},
	}
	workload := 120
	if os.Getenv("RIVERGLASS_EXHAUSTIVE") == "1" {
		workload = 1000
	}
	random := newRNG(413697)
	for _, rule := range profiles {
		p, err := FindProfile(rule.name)
		if err != nil {
			t.Fatal(err)
		}
		for range workload {
			deck := Deck(2)
			shuffle(random, deck)
			hand, board := deck[:rule.hole], deck[rule.hole:rule.hole+5]
			for _, width := range []int{3, 4, 5} {
				got, want := p.Value(hand, board[:width]), referenceOmaha(hand, board[:width], rule.low)
				if got != want {
					t.Fatalf("%s %v %v got %v want %v", p.ID, hand, board[:width], got, want)
				}
			}
		}
	}
	t.Logf("Omaha and Courchevel individually audited: %d profiles, %d dealt boards apiece", len(profiles), workload)
}
