package poker

import (
	"fmt"
	"slices"
)

type Chips int64

const MaxStack Chips = 1_000_000_000

type Pot struct {
	Amount         Chips   `json:"amount"`
	Eligible       []int   `json:"eligible"`
	PrimaryWinners []int   `json:"primaryWinners"`
	SplitWinners   []int   `json:"splitWinners"`
	Awards         []Chips `json:"awards"`
}

type Settlement struct {
	Pots   []Pot   `json:"pots"`
	Refund []Chips `json:"refund"`
	Paid   []Chips `json:"paid"`
}

func Settle(contrib []Chips, folded []bool, values []HandValue, button int) (Settlement, error) {
	n := len(contrib)
	if n < 2 || n > 10 || len(folded) != n || len(values) != n || button < 0 || button >= n {
		return Settlement{}, fmt.Errorf("invalid settlement dimensions")
	}
	levels := []Chips{}
	for _, amount := range contrib {
		if amount < 0 || amount > MaxStack {
			return Settlement{}, fmt.Errorf("invalid contribution %d", amount)
		}
		if amount > 0 && !slices.Contains(levels, amount) {
			levels = append(levels, amount)
		}
	}
	slices.Sort(levels)
	out := Settlement{Pots: []Pot{}, Refund: make([]Chips, n), Paid: make([]Chips, n)}
	var last Chips
	for _, level := range levels {
		var paid, eligible []int
		for i := range contrib {
			if contrib[i] >= level {
				paid = append(paid, i)
				if !folded[i] {
					eligible = append(eligible, i)
				}
			}
		}
		unit := level - last
		last = level
		if len(paid) == 1 {
			out.Refund[paid[0]] += unit
			continue
		}
		if len(eligible) == 0 {
			return Settlement{}, fmt.Errorf("no eligible winner at %d", level)
		}
		amount := unit * Chips(len(paid))
		// A folded seat can change the contribution tier without changing who
		// may win. Apply split and odd-chip rules once to that common pot.
		if count := len(out.Pots); count > 0 && slices.Equal(out.Pots[count-1].Eligible, eligible) {
			out.Pots[count-1].Amount += amount
		} else {
			out.Pots = append(out.Pots, Pot{Amount: amount, Eligible: eligible, Awards: make([]Chips, n)})
		}
	}
	for j := range out.Pots {
		pot := &out.Pots[j]
		eligible := pot.Eligible
		if len(eligible) == 1 {
			pot.PrimaryWinners = eligible
		} else {
			for _, i := range eligible {
				if values[i].Primary == 0 {
					return Settlement{}, fmt.Errorf("missing rank for eligible seat %d", i)
				}
			}
			pot.PrimaryWinners = winners(eligible, values, false)
			pot.SplitWinners = winners(eligible, values, true)
		}
		primary := pot.Amount
		if len(pot.SplitWinners) > 0 {
			split := pot.Amount / 2
			distribute(pot.Awards, split, pot.SplitWinners, button)
			primary -= split
		}
		distribute(pot.Awards, primary, pot.PrimaryWinners, button)
		for i, gain := range pot.Awards {
			out.Paid[i] += gain
		}
	}
	return out, nil
}

func winners(eligible []int, values []HandValue, second bool) []int {
	var best Score
	out := []int{}
	for _, i := range eligible {
		score := values[i].Primary
		if second {
			score = values[i].Secondary
		}
		if score == 0 || score < best {
			continue
		}
		if score > best {
			out = out[:0]
			best = score
		}
		out = append(out, i)
	}
	return out
}

func distribute(out []Chips, amount Chips, winners []int, button int) {
	unit := amount / Chips(len(winners))
	odd := amount % Chips(len(winners))
	for _, i := range winners {
		out[i] += unit
	}
	for step := 1; odd > 0 && step <= len(out); step++ {
		i := (button + step) % len(out)
		if slices.Contains(winners, i) {
			out[i]++
			odd--
		}
	}
}
