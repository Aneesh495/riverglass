package poker

import (
	"fmt"
	"math/bits"
	"slices"
)

func validatePrizes(seats int, prizes []float64) error {
	if seats < 2 || seats > 9 || len(prizes) < 1 || len(prizes) > seats {
		return fmt.Errorf("tournament payouts require 2–9 seats and 1–%d prizes", seats)
	}
	var total float64
	for i, prize := range prizes {
		if !finite(prize) || prize < 0 || i > 0 && prizes[i-1] < prize {
			return fmt.Errorf("payouts must be finite, nonnegative and nonincreasing")
		}
		total += prize
	}
	if !finite(total) || total <= 0 {
		return fmt.Errorf("payouts require a finite, positive total")
	}
	return nil
}

func TournamentICM(stacks []Chips, prizes []float64) ([]float64, error) {
	if err := validatePrizes(len(stacks), prizes); err != nil {
		return nil, err
	}
	for _, stack := range stacks {
		if stack < 1 || stack > MaxStack {
			return nil, fmt.Errorf("each ICM stack must be positive")
		}
	}
	return rankedICM(stacks, prizes), nil
}

// A mask represents the set of seats already assigned a prize. Accumulating
// mass by set avoids enumerating every ordering of the same finishers.
func rankedICM(stacks []Chips, prizes []float64) []float64 {
	var mass [1 << 9]float64
	var remaining [1 << 9]Chips
	result := make([]float64, len(stacks))
	mass[0] = 1
	for _, stack := range stacks {
		remaining[0] += stack
	}
	for mask := uint(0); mask < 1<<len(stacks); mask++ {
		if mask != 0 {
			least := bits.TrailingZeros(mask)
			remaining[mask] = remaining[mask^(1<<least)] - stacks[least]
		}
		place := bits.OnesCount(mask)
		if place >= len(prizes) || mass[mask] == 0 {
			continue
		}
		for seat, stack := range stacks {
			if bit := uint(1) << seat; mask&bit == 0 {
				probability := mass[mask] * float64(stack) / float64(remaining[mask])
				result[seat] += probability * prizes[place]
				mass[mask|bit] += probability
			}
		}
	}
	return result
}

// The higher starting stack ranks first among simultaneous eliminations.
// Equal stacks divide the prizes for those finishing places evenly.
func terminalICM(start []Chips, after []seat, prizes []float64) []float64 {
	var survivors, busted []int
	var liveStacks []Chips
	for i, s := range after {
		if s.stack > 0 {
			survivors = append(survivors, i)
			liveStacks = append(liveStacks, s.stack)
		} else {
			busted = append(busted, i)
		}
	}
	result := make([]float64, len(start))
	livePrizes := prizes[:min(len(prizes), len(liveStacks))]
	for i, value := range rankedICM(liveStacks, livePrizes) {
		result[survivors[i]] = value
	}
	slices.SortFunc(busted, func(a, b int) int {
		switch {
		case start[a] > start[b]:
			return -1
		case start[a] < start[b]:
			return 1
		default:
			return 0
		}
	})
	for from := 0; from < len(busted); {
		to := from + 1
		for to < len(busted) && start[busted[from]] == start[busted[to]] {
			to++
		}
		var subtotal float64
		for i := from; i < to && len(survivors)+i < len(prizes); i++ {
			subtotal += prizes[len(survivors)+i]
		}
		for _, s := range busted[from:to] {
			result[s] = subtotal / float64(to-from)
		}
		from = to
	}
	return result
}
