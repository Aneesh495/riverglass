package poker

import (
	"slices"
	"testing"
)

type oraclePot struct {
	amount Chips
	mask   uint16
}

func chipOracle(contrib []Chips, folded []bool, values []HandValue, button int) (Settlement, bool) {
	n := len(contrib)
	payout := Settlement{Refund: make([]Chips, n), Paid: make([]Chips, n)}
	var pots []oraclePot
	for height := Chips(1); ; height++ {
		count := 0
		last := 0
		var eligible uint16
		for i, committed := range contrib {
			if committed < height {
				continue
			}
			count++
			last = i
			if !folded[i] {
				eligible |= 1 << i
			}
		}
		if count == 0 {
			break
		}
		if count == 1 {
			payout.Refund[last]++
			continue
		}
		if eligible == 0 {
			return Settlement{}, false
		}
		if len(pots) > 0 && pots[len(pots)-1].mask == eligible {
			pots[len(pots)-1].amount += Chips(count)
		} else {
			pots = append(pots, oraclePot{Chips(count), eligible})
		}
	}
	for _, layer := range pots {
		pot := Pot{Amount: layer.amount, Awards: make([]Chips, n)}
		for i := range n {
			if layer.mask&(1<<i) != 0 {
				pot.Eligible = append(pot.Eligible, i)
			}
		}
		if len(pot.Eligible) == 1 {
			pot.PrimaryWinners = append(pot.PrimaryWinners, pot.Eligible[0])
		} else {
			// A seat wins a half exactly when no eligible peer outranks it.
			for _, i := range pot.Eligible {
				bestHigh, bestLow := true, values[i].Secondary != 0
				for _, j := range pot.Eligible {
					bestHigh = bestHigh && values[i].Primary >= values[j].Primary
					bestLow = bestLow && values[i].Secondary >= values[j].Secondary
				}
				if bestHigh {
					pot.PrimaryWinners = append(pot.PrimaryWinners, i)
				}
				if bestLow {
					pot.SplitWinners = append(pot.SplitWinners, i)
				}
			}
		}
		handout := func(amount Chips, seats []int) {
			for at := (button + 1) % n; amount > 0; at = (at + 1) % n {
				if slices.Contains(seats, at) {
					pot.Awards[at]++
					amount--
				}
			}
		}
		var low Chips
		if len(pot.SplitWinners) > 0 {
			low = pot.Amount / 2
			handout(low, pot.SplitWinners)
		}
		handout(pot.Amount-low, pot.PrimaryWinners)
		for i, amount := range pot.Awards {
			payout.Paid[i] += amount
		}
		payout.Pots = append(payout.Pots, pot)
	}
	return payout, true
}

func TestLedgerAgainstChipByChipOracle(t *testing.T) {
	checked := 0
	check := func(contrib []Chips, folded []bool, values []HandValue, button int) {
		t.Helper()
		want, ok := chipOracle(contrib, folded, values, button)
		got, err := Settle(contrib, folded, values, button)
		checked++
		if !ok {
			if err == nil {
				t.Fatalf("accepted an empty eligibility tier: %v %v", contrib, folded)
			}
			return
		}
		if err != nil || !slices.Equal(got.Refund, want.Refund) || !slices.Equal(got.Paid, want.Paid) || len(got.Pots) != len(want.Pots) {
			t.Fatalf("ledger mismatch for %v %v: got %+v want %+v, error %v", contrib, folded, got, want, err)
		}
		for i, g := range got.Pots {
			w := want.Pots[i]
			if g.Amount != w.Amount || !slices.Equal(g.Eligible, w.Eligible) || !slices.Equal(g.Awards, w.Awards) ||
				!slices.Equal(g.PrimaryWinners, w.PrimaryWinners) || !slices.Equal(g.SplitWinners, w.SplitWinners) {
				t.Fatalf("tier %d mismatch for %v: got %+v want %+v", i, contrib, g, w)
			}
		}
	}
	for n := 2; n <= 4; n++ {
		contrib := make([]Chips, n)
		folded := make([]bool, n)
		values := make([]HandValue, n)
		width := 1
		for range n {
			width *= 5
		}
		for c := range width {
			for v, i := c, 0; i < n; i, v = i+1, v/5 {
				contrib[i] = Chips(v % 5)
			}
			for mask := 1; mask < 1<<n; mask++ {
				for i := range n {
					folded[i] = mask&(1<<i) == 0
				}
				for mode := range 4 {
					for i := range n {
						values[i] = HandValue{
							Primary:   Score(1 + (i+mode)%(1+mode)),
							Secondary: Score((i*3 + mode) % (1 + mode)),
						}
					}
					check(contrib, folded, values, (c+mode)%n)
				}
			}
		}
	}
	rng := newRNG(671)
	for range 20_000 {
		n := 2 + rng.IntN(9)
		contrib := make([]Chips, n)
		folded := make([]bool, n)
		values := make([]HandValue, n)
		for i := range n {
			contrib[i] = Chips(rng.IntN(33))
			folded[i] = rng.IntN(3) == 0
			values[i] = HandValue{Score(rng.IntN(4) + 1), Score(rng.IntN(3))}
		}
		check(contrib, folded, values, rng.IntN(n))
	}
	t.Logf("independent chip-by-chip ledger cases: %d", checked)
}
