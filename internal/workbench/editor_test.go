package workbench

import (
	"net/http"
	"slices"
	"testing"

	"riverglass/poker"
)

func TestEditorOpensCustomSidePotPosition(t *testing.T) {
	store, err := NewTableStore(nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(store, http.NotFoundHandler())
	input := Create{Game: "holdem-nl", Seats: 3, Humans: 1, Stack: 80, Mode: "editor", Seed: 7}
	for _, text := range []string{"As", "Ks", "Qs", "Ad", "Kd", "Qd", "2c", "7d", "8c", "9c", "3h", "Jc", "4s", "3c"} {
		card, err := poker.ParseCard(text)
		if err != nil {
			t.Fatal(err)
		}
		input.DeckPrefix = append(input.DeckPrefix, card)
	}
	input.Position = &EditorPosition{
		Stacks:  []poker.Chips{20, 5, 20},
		Stakes:  &poker.Stakes{Small: 2, Big: 4, Bring: 1},
		Actions: []poker.Action{{Move: poker.Raise, To: 20}, {Move: poker.Call}},
	}
	var opened RoomState
	exchange(t, handler, "POST", "/api/rooms", "", input, 200, &opened)
	if opened.View.Actor != 2 || opened.View.Pot != 29 || opened.View.Legal.Call != 16 ||
		opened.Editor.Seed != 7 || !slices.Equal(opened.Editor.Setup.Stacks, input.Position.Stacks) {
		t.Fatalf("custom position does not preserve starting stacks or prefix: %+v", opened.View)
	}
	path := "/api/rooms/" + opened.ID
	exchange(t, handler, "POST", path, opened.Invites[0].Token,
		Mutation{opened.Version, "act", poker.Action{Move: poker.Call}}, 200, &opened)
	settled := opened.View.Settlement
	if settled == nil || len(settled.Pots) != 2 || !slices.Equal(settled.Paid, []poker.Chips{0, 15, 30}) {
		t.Fatalf("unexpected settlement: %+v", settled)
	}
	before := len(store.rooms)
	input.Position.Actions = append(input.Position.Actions, poker.Action{Move: poker.Discard, Indices: []int{0}})
	exchange(t, handler, "POST", "/api/rooms", "", input, 422, nil)
	if len(store.rooms) != before {
		t.Fatal("an unreachable prefix published a room")
	}
	input.Mode, input.Seed, input.DeckPrefix = "play", 0, nil
	exchange(t, handler, "POST", "/api/rooms", "", input, 422, nil)
}

func TestEditorOpensDuringDrawAndUsesCustomButton(t *testing.T) {
	store, err := NewTableStore(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	button := 1
	input := Create{Game: "27-triple-fl", Seats: 2, Humans: 1, Stack: 40, Mode: "editor", Seed: 7,
		Position: &EditorPosition{Button: &button, Actions: []poker.Action{
			{Move: poker.Call}, {Move: poker.Check}, {Move: poker.Discard, Indices: []int{0, 2}},
		}}}
	var opened RoomState
	exchange(t, Handler(store, http.NotFoundHandler()), "POST", "/api/rooms", "", input, 200, &opened)
	if opened.View.Phase != poker.Drawing || opened.View.Button != 1 || opened.View.Actor != 1 ||
		!slices.Equal(opened.View.Seats[0].DrawCount, []int{2}) || len(opened.Editor.Decisions) != 3 {
		t.Fatalf("unexpected draw position: %+v", opened.View)
	}
}
