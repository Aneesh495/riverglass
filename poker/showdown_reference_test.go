package poker

import (
	"slices"
	"testing"
)

func TestShowdownAwardsByProfile(t *testing.T) {
	// An identical deal pits aces full of eights against a heart flush.
	fullHouseAndFlush := "Kh Ac Qh 8d 6c Ah Ad 8h 9d 8s Tc 7h"
	wheelAndSeven := "2c Ac 3d 2d 4h 3h 5s 4s 7c 5c"
	tests := []struct {
		profile string
		deck    string
		main    []int
		split   []int
		paid    []Chips
	}{
		{"holdem-nl", fullHouseAndFlush, []int{0}, nil, []Chips{4, 0}},
		{"short-nl", fullHouseAndFlush, []int{1}, nil, []Chips{0, 6}},
		// The royal flush plays from the board for both seats.
		{"holdem-pl", "2c 4d 3c 5d 6h As Ks Qs 7h Js 8h Ts", []int{0, 1}, nil, []Chips{2, 2}},
		// Trip kings win high. Ace-deuce makes the only qualifying low.
		{"omaha4-hilo-pl", "Ks Ac Kh 2c Tc Js 9d Jd 5c 3s 4d 8h 6c Kd 7c Qc", []int{1}, []int{0}, []Chips{2, 2}},
		// Four kings beat the heart flush. The board admits no low.
		{"omaha4-hilo-fl", "Th Kc 8h Ks 4d 2d 5d 3d 6c Kh Kd Qs 7c Jh 9c 9h", []int{0}, nil, []Chips{4, 0}},
		// The wheel wins Razz even when all five cards share a suit.
		{"razz-fl", "As Ac 2d 2c 3h 3c 7d 4s 4c 7h 6c 5c 8h Qh Kh 9h Qd Kd", []int{0}, nil, []Chips{4, 0}},
		// A full house wins high. The other seat has a wheel.
		{"stud7-hilo-fl", "As Ac Ah 2d Ad 3h 7d Ks 4s 7h Kd 5c 8h Qd Kh 9h 6h 8d", []int{1}, []int{0}, []Chips{2, 2}},
		{"27-single-nl", wheelAndSeven, []int{1}, nil, []Chips{0, 4}},
		{"a5-triple-fl", wheelAndSeven, []int{0}, nil, []Chips{4, 0}},
		// Four valid Badugi cards beat a lower three-card subset.
		{"badugi-fl", "Ac Kc 2d Qd 3h Jh 3s Ts", []int{0}, nil, []Chips{4, 0}},
		// Seven-low wins the first half. Only seat 2 has four Badugi suits.
		{"badeucy-fl", "2d 2c 3h 3c 4s 4d 6c 5d 8s 7h", []int{0}, []int{1}, []Chips{2, 2}},
		// Seven-low wins A–5. The other seat's A-2-3-4 wins Badugi.
		{"badacey-fl", "2c Ac 3d 2d 4h 3h 5s 4s 7c Kc", []int{1}, []int{0}, []Chips{2, 2}},
	}
	for _, tc := range tests {
		t.Run(tc.profile, func(t *testing.T) {
			conf := setup(tc.profile, 40, 40)
			conf.DeckPrefix = cards(tc.deck)
			hand := needHand(t, conf, 313)
			for range 50 {
				if hand.phase == Complete {
					break
				}
				apply(t, hand, passive(hand))
			}
			checkStock(t, hand)
			got := hand.Observe(0).Settlement
			if got == nil || len(got.Pots) != 1 {
				t.Fatalf("expected one settled pot, got %+v", got)
			}
			pot := got.Pots[0]
			if !slices.Equal(pot.PrimaryWinners, tc.main) || !slices.Equal(pot.SplitWinners, tc.split) ||
				!slices.Equal(pot.Awards, tc.paid) || !slices.Equal(got.Paid, tc.paid) ||
				!slices.Equal(got.Refund, []Chips{0, 0}) {
				t.Fatalf("wrong showdown: %+v", got)
			}
		})
	}
	t.Logf("verified %d pinned live showdown awards", len(tests))
}
