package poker

import (
	"context"
	"reflect"
	"slices"
	"testing"
)

func denseDrawPrefix(t *testing.T, profile string) *Hand {
	t.Helper()
	h := needHand(t, setup(profile, 40, 40, 40, 40, 40, 40), 793)
	for h.phase != Drawing {
		apply(t, h, passive(h))
	}
	for h.phase == Drawing {
		apply(t, h, Action{Move: Discard, Indices: []int{0, 1, 2, 3, 4}})
	}
	if !slices.ContainsFunc(h.events, func(event Event) bool { return event.Kind == "reshuffle" }) {
		t.Fatal("fixture must recycle its first draw")
	}
	return h
}

func TestRecycledActionEVPreservesKnownCardsAndNoPrivateHistory(t *testing.T) {
	ctx := context.Background()
	for _, profile := range []string{"draw5-fl", "27-triple-fl", "badeucy-fl", "badacey-fl"} {
		t.Run(profile, func(t *testing.T) {
			h := denseDrawPrefix(t, profile)
			if profile == "27-triple-fl" {
				for h.phase != Drawing {
					apply(t, h, passive(h))
				}
				apply(t, h, Action{Move: Discard, Indices: []int{3}})
			}
			view := h.Observe(h.actor)
			belief, err := h.analysisBelief(view)
			if err != nil || belief.recycled == nil {
				t.Fatalf("missing recycled observation: %v", err)
			}
			worlds := make(map[Card]bool)
			for seed := range 40 {
				sampled, err := belief.recycled.sample(ctx, uint64(seed))
				if err != nil {
					t.Fatal(err)
				}
				checkStock(t, sampled)
				if !reflect.DeepEqual(sampled.Observe(h.actor), view) {
					t.Fatal("recycled sample changed the observed decision")
				}
				for _, s := range sampled.seats {
					for _, card := range s.hole {
						if s.dropped.contains(card) {
							t.Fatal("sampled player received its own discarded card")
						}
					}
				}
				worlds[sampled.deck[0]] = true
			}
			if len(worlds) < 5 {
				t.Fatal("sampling did not vary the remaining stub")
			}
			action := DefaultAction(view)
			options := EVOptions{Samples: 32, Seed: 83, Style: ForcedRunout, Actions: []Action{action}}
			observed, err := h.ActionEV(ctx, h.actor, options)
			if err != nil {
				t.Fatal(err)
			}
			alternate := permuteLatentCards(h, view)
			for i := range alternate.decisions {
				if alternate.decisions[i].Action.Move == Discard && alternate.decisions[i].Seat != h.actor {
					alternate.decisions[i].Action.Indices = nil
				}
			}
			repeated, err := alternate.ActionEV(ctx, h.actor, options)
			if err != nil || !reflect.DeepEqual(observed, repeated) {
				t.Fatalf("recycled action EV depended on hidden information: %v", err)
			}
		})
	}
}
