package poker

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func cards(text string) Cards {
	var result Cards
	for _, word := range strings.Fields(text) {
		c, err := ParseCard(word)
		if err != nil {
			panic(err)
		}
		result = append(result, c)
	}
	return result
}

// Use sorted occurrences rather than the engine's histogram and bit masks.
func referenceHigh(input Cards, short bool) Score {
	return referenceStraightHigh(input, short, true)
}

func referenceStraightHigh(input Cards, short, aceWrap bool) Score {
	type group struct{ rank, copies int }
	var ordered [5]int
	for i, c := range input {
		ordered[i] = c.Rank()
	}
	slices.Sort(ordered[:])
	var groups [5]group
	n := 0
	for _, r := range ordered {
		if n > 0 && groups[n-1].rank == r {
			groups[n-1].copies++
		} else {
			groups[n] = group{r, 1}
			n++
		}
	}
	for i := 1; i < n; i++ {
		for j := i; j > 0; j-- {
			left, right := groups[j-1], groups[j]
			if left.copies > right.copies || left.copies == right.copies && left.rank > right.rank {
				break
			}
			groups[j], groups[j-1] = left, right
		}
	}
	straight := 0
	if n == 5 {
		switch {
		case ordered[4]-ordered[0] == 4:
			straight = ordered[4]
		case aceWrap && !short && ordered == [5]int{2, 3, 4, 5, 14}:
			straight = 5
		case aceWrap && short && ordered == [5]int{6, 7, 8, 9, 14}:
			straight = 9
		}
	}
	flush := true
	for _, c := range input[1:] {
		if c.Suit() != input[0].Suit() {
			flush = false
		}
	}
	category := 0
	switch {
	case straight > 0 && flush:
		return 8<<20 | Score(straight)<<16
	case groups[0].copies == 4:
		category = 7
	case groups[0].copies == 3 && groups[1].copies == 2:
		category = 6
		if short {
			category = 5
		}
	case flush:
		category = 5
		if short {
			category = 6
		}
	case straight > 0:
		return 4<<20 | Score(straight)<<16
	case groups[0].copies == 3:
		category = 3
	case groups[1].copies == 2:
		category = 2
	case groups[0].copies == 2:
		category = 1
	}
	result := Score(category) << 20
	for i := range n {
		result += Score(groups[i].rank) << (4 * (4 - i))
	}
	return result
}

func TestFiveDifferential(t *testing.T) {
	exhaust := os.Getenv("RIVERGLASS_EXHAUSTIVE") == "1"
	tests := []struct {
		min        int
		ranker     Ranker
		count      int
		categories [9]int
	}{
		{2, High, 2598960, [9]int{1302540, 1098240, 123552, 54912, 10200, 5108, 3744, 624, 40}},
		{6, ShortHigh, 376992, [9]int{122400, 193536, 36288, 16128, 6120, 1728, 480, 288, 24}},
	}
	for _, test := range tests {
		var checked, visited int
		var counts [9]int
		choose(Deck(test.min), 5, func(hand Cards) {
			visited++
			if !exhaust && visited%251 != 0 {
				return
			}
			got := five(hand, test.ranker)
			if want := referenceHigh(hand, test.min == 6); got != want {
				t.Fatalf("%s %v got %x, want %x", test.ranker, hand, got, want)
			}
			checked++
			counts[got.Category()]++
		})
		if exhaust && (checked != test.count || counts != test.categories) {
			t.Fatalf("%s count %d categories %v", test.ranker, checked, counts)
		}
		t.Logf("%s compared %d hands", test.ranker, checked)
	}
}

func TestLowAndConstruction(t *testing.T) {
	for _, test := range []struct {
		ranker        Ranker
		better, worse string
	}{
		{Low27, "7c 5d 4h 3s 2c", "7c 6d 4h 3s 2c"},
		{Low27, "8c 5d 4h 3s 2c", "7c 6d 5h 4s 3c"},
		{Low27, "8c 5d 4h 3s 2c", "7c 5c 4c 3c 2c"},
		{Low27, "Ac 5d 4h 3s 2c", "8c 7d 6h 5s 4c"},
		{LowA5, "Ac 5c 4c 3c 2c", "6c 5c 4c 3c 2c"},
		{LowA5, "Ac Ad 2h 3s 4c", "Ac 2d 2h 3s 4c"},
		{Low8, "8c 5d 4h 3s 2c", "9c 5d 4h 3s 2c"},
		{Badugi, "Kc Qd Jh Ts", "Ac 2d 3h 3s"},
		{Badugi, "Ac 2d 3h 4s", "2c 3d 4h 5s"},
		{Badugi27, "2c 3d 4h 5s", "Ac 2d 3h 4s"},
		{Badugi, "Ac 2c 3h 5s 4d", "Ac 2d 3h 6s"},
	} {
		if evaluate(cards(test.better), nil, AnyFive, test.ranker) <= evaluate(cards(test.worse), nil, AnyFive, test.ranker) {
			t.Errorf("%s expected %s to beat %s", test.ranker, test.better, test.worse)
		}
	}
	board := cards("As Ks Qs Js Ts")
	hole := cards("2c 3d 4h 5s")
	if evaluate(hole, board, AnyFive, High).Category() != 8 ||
		evaluate(hole, board, TwoThree, High).Category() != 0 {
		t.Fatal("Omaha must use exactly two private cards")
	}
	p, _ := FindProfile("omaha4-hilo-pl")
	value := p.Value(cards("Ac 2c Ks Kh"), cards("3s 4d 8h Kd Qc"))
	if value.Primary.Category() != 3 || value.Secondary == 0 {
		t.Fatalf("split allows disjoint best hole pairs: %+v", value)
	}
}

func TestBadugiIndependentSmall(t *testing.T) {
	deck := cards("Ac Ad Ah As 2c 2d 2h 2s 3c 3d 3h 3s 4c 4d 4h 4s")
	choose(deck, 5, func(input Cards) {
		for _, aceLow := range []bool{false, true} {
			var best Score
			for subset := 1; subset < 32; subset++ {
				var key []int
				valid := true
				suits := map[int]bool{}
				for i, card := range input {
					if subset&(1<<i) == 0 {
						continue
					}
					r := card.Rank()
					if aceLow && r == 14 {
						r = 1
					}
					if suits[card.Suit()] || slices.Contains(key, r) || len(key) == 4 {
						valid = false
						break
					}
					suits[card.Suit()] = true
					key = append(key, r)
				}
				if !valid {
					continue
				}
				slices.Sort(key)
				score := Score(len(key)+1) << 20
				for i, r := range key {
					score -= Score(r) << (4 * (5 - len(key) + i))
				}
				best = max(best, score-1)
			}
			if got := badugi(input, aceLow); got != best {
				t.Fatalf("Badugi %v, ace low %t: %x != %x", input, aceLow, got, best)
			}
		}
	})
}
