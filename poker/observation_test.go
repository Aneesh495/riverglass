package poker

import (
	"bytes"
	"context"
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"testing"
)

// Permute card labels that the viewer could never identify at this prefix.
// Each private zone keeps its size and any hidden ownership relationships.
func permuteLatentCards(h *Hand, v View) *Hand {
	zones := []Cards{v.Board, v.Seats[v.Viewer].Hole, v.Seats[v.Viewer].Discarded}
	for _, s := range v.Seats {
		zones = append(zones, s.Exposed)
	}
	visible, err := maskOf(h.profile.MinRank, zones...)
	if err != nil {
		panic(err)
	}
	unknown := unmasked(h.profile.MinRank, visible)
	var permutation [52]Card
	for card := range permutation {
		permutation[card] = Card(card)
	}
	for i, card := range unknown {
		permutation[card] = unknown[(i+1)%len(unknown)]
	}
	alternate := h.fork()
	for _, cards := range []Cards{alternate.deck, alternate.muck, alternate.burns} {
		for i, card := range cards {
			cards[i] = permutation[card]
		}
	}
	for i := range alternate.seats {
		s := &alternate.seats[i]
		for j, card := range s.hole {
			s.hole[j] = permutation[card]
		}
		var dropped cardMask
		for card := range permutation {
			if s.dropped.contains(Card(card)) {
				dropped |= 1 << permutation[card]
			}
		}
		s.dropped = dropped
		if i != v.Viewer && alternate.drawRequests != nil && len(alternate.drawRequests[i]) > 0 {
			request := append([]int{}, alternate.drawRequests[i]...)
			for j := range request {
				request[j] = (request[j] + 1) % len(s.hole)
			}
			alternate.drawRequests[i] = request
		}
	}
	alternate.seed ^= 0x517cc1b727220a95
	alternate.source = rand.NewPCG(3, 19)
	alternate.rng = rand.New(alternate.source)
	return alternate
}

func TestLatentCardsDoNotChangeObservationsFeaturesAndActionValues(t *testing.T) {
	for _, p := range profiles {
		t.Run(p.ID, func(t *testing.T) {
			h, err := NewHand(MatchSetup(p, []Chips{90, 90, 90}, 1), 439)
			if err != nil {
				t.Fatal(err)
			}
			var head Head
			head.Updates = 1
			for i := range head.Weights {
				for j := range head.Weights[i] {
					head.Weights[i][j] = float64(i-j) / 10
				}
			}
			models := []Model{
				{Revision: PolicyV1, Heads: map[string]Head{p.ID: head}},
				{Revision: PolicyV2, Heads: map[string]Head{p.ID: head}},
			}
			steps := 0
			for h.phase != Complete {
				if steps == 64 {
					t.Fatal("fixture did not complete")
				}
				actor := h.actor
				view := h.Observe(actor)
				alternate := permuteLatentCards(h, view)
				changed := alternate.Observe(actor)
				if reflect.DeepEqual(h.deck, alternate.deck) {
					t.Fatal("fixture did not change the hidden deck")
				}
				a, _ := json.Marshal(view)
				b, _ := json.Marshal(changed)
				if !bytes.Equal(a, b) || !reflect.DeepEqual(h.Observe(-1), alternate.Observe(-1)) {
					t.Fatalf("hidden cards reached a serialized projection at decision %d", steps)
				}
				rebuilt, err := Reconstruct(h.EditRecord(), steps)
				if err != nil || !reflect.DeepEqual(view, rebuilt.Observe(actor)) {
					t.Fatalf("replay prefix changed the seat projection: %v", err)
				}
				history := PublicTendencies(view, (actor+1)%len(view.Seats))
				otherHistory := PublicTendencies(changed, (actor+1)%len(view.Seats))
				if PolicyFeatures(view, history) != PolicyFeatures(changed, otherHistory) ||
					correctionFeatures(view, history) != correctionFeatures(changed, otherHistory) {
					t.Fatal("training features changed despite identical observations")
				}
				for _, model := range models {
					first, err := model.Act(view, history, .41)
					second, otherErr := model.Act(changed, otherHistory, .41)
					if err != nil || otherErr != nil || !reflect.DeepEqual(first, second) {
						t.Fatalf("%s serving choice changed: %v %v", model.Revision, err, otherErr)
					}
				}
				action := DefaultAction(view)
				if p.Family == Draw && h.phase == Drawing {
					action.Indices = []int{0}
				}
				opts := EVOptions{Samples: 32, Seed: 883, Style: ForcedRunout, Actions: []Action{action}}
				first, err := h.ActionEV(context.Background(), actor, opts)
				second, otherErr := alternate.ActionEV(context.Background(), actor, opts)
				if err != nil || otherErr != nil || !reflect.DeepEqual(first, second) {
					t.Fatalf("decision %d action values depend on latent cards: %v %v", steps, err, otherErr)
				}
				if err := h.Apply(actor, action); err != nil {
					t.Fatal(err)
				}
				steps++
			}
			t.Logf("checked %d replayed decisions", steps)
		})
	}
}
