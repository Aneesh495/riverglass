package poker

import (
	"errors"
	"slices"
	"testing"
)

func TestChooseUntilErrorStopsInEnumerationOrder(t *testing.T) {
	stop := errors.New("stop enumeration")
	input := Deck(2)
	var seen []Cards
	err := chooseUntilError(input, 5, func(cards Cards) error {
		seen = append(seen, cards.Clone())
		if len(seen) == 2 {
			return stop
		}
		return nil
	})
	if err != stop || len(seen) != 2 {
		t.Fatalf("got %v and %d visits, want original error and two visits", err, len(seen))
	}
	if !slices.Equal(seen[0], input[:5]) || !slices.Equal(seen[1][:4], input[:4]) || seen[1][4] != input[5] {
		t.Fatalf("unexpected order: %v", seen)
	}
}
