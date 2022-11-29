package poker

import (
	"slices"
	"testing"
)

func TestFixedPreflopCapAndLegacyReplay(t *testing.T) {
	conf := setup("holdem-fl", 60, 60, 60)
	h := needHand(t, conf, 31)
	for _, to := range []Chips{4, 6, 8} {
		apply(t, h, Action{Move: Raise, To: to})
	}
	if slices.Contains(h.legal().Moves, Raise) || h.legal().Call != 4 {
		t.Fatalf("four-bet preflop cap before a fifth full wager: %+v", h.legal())
	}
	old := Replay{Revision: "riverglass-replay-v1", Setup: conf, Seed: 31, Decisions: []Decision{
		{Seat: 0, Action: Action{Move: Raise, To: 4}},
		{Seat: 1, Action: Action{Move: Raise, To: 6}},
		{Seat: 2, Action: Action{Move: Raise, To: 8}},
		{Seat: 0, Action: Action{Move: Raise, To: 10}},
	}}
	restored, err := Reconstruct(old, len(old.Decisions))
	if err != nil || restored.profile.Revision != LegacyRules {
		t.Fatal("older history should retain its original cap rule", err)
	}
}

func TestStudBringPassesAllInAnteAndCompletes(t *testing.T) {
	conf := setup("stud7-fl", 60, 1, 60)
	conf.DeckPrefix = cards("Qc Kd Ah 3d 4d 5s 2c 7d As")
	h := needHand(t, conf, 23)
	forced := []Event{}
	for _, event := range h.events {
		if event.Kind == "bring-in" {
			forced = append(forced, event)
		}
	}
	if len(forced) != 1 || forced[0].Seat != 2 || forced[0].Amount != 1 ||
		h.actor != 0 || h.legal().MinTo != 2 {
		t.Fatalf("bring-in and completion after ante all-in: %+v actor %d legal %+v", forced, h.actor, h.legal())
	}
	apply(t, h, Action{Move: Raise, To: 2})
	if h.actor != 2 || h.legal().MinTo != 4 {
		t.Fatalf("completion should restore the regular unit: %+v", h.legal())
	}
}

func TestStudFourthStreetPairRaisesToBigUnit(t *testing.T) {
	conf := setup("stud7-fl", 60, 60, 60)
	conf.DeckPrefix = cards("Qc Kd Ah 3d 4d 5s 2c 7d As 6s 2d 8d Kh")
	h := needHand(t, conf, 513)
	for h.street == 0 {
		apply(t, h, passive(h))
	}
	if h.actor != 1 || h.legal().MinTo != 2 || h.legal().AltTo != 4 {
		t.Fatalf("open pair did not allow both units: %+v", h.legal())
	}
	apply(t, h, Action{Move: Raise, To: 2})
	if h.legal().MinTo != 4 || h.legal().AltTo != 6 {
		t.Fatalf("small opening did not preserve the big raise: %+v", h.legal())
	}
	apply(t, h, Action{Move: Raise, To: 6})
	if h.legal().MinTo != 10 || h.legal().AltTo != 0 {
		t.Fatalf("big raise should set the rest of fourth street: %+v", h.legal())
	}
}

func TestFixedLimitCompletesBelowHalfAndPreservesOldReplay(t *testing.T) {
	conf := setup("holdem-fl", 5, 100, 100)
	conf.Stakes = Stakes{Small: 2, Big: 4, Bring: 1}
	h := needHand(t, conf, 39)
	apply(t, h, Action{Move: Raise, To: 5})
	if h.actor != 1 || h.legal().Call != 3 || h.legal().MinTo != 8 || h.legal().MaxTo != 8 {
		t.Fatalf("short increase must complete to 8: %+v", h.legal())
	}
	apply(t, h, Action{Move: Raise, To: 8})
	if h.legal().MinTo != 12 || h.raises != 2 {
		t.Fatalf("completion must count once and reopen the regular limit: %+v", h.legal())
	}
	conf.RulesRevision = LimitRulesV2
	replay := Replay{Revision: "riverglass-replay-v1", Setup: conf, Seed: 39, Decisions: []Decision{
		{0, Action{Move: Raise, To: 5}},
		{1, Action{Move: Raise, To: 9}},
	}}
	if _, err := Reconstruct(replay, 2); err != nil {
		t.Fatal("v2 replay no longer accepts its original wager", err)
	}
}

func TestFixedLimitHalfWagerReopensIndividuallyAndInAggregate(t *testing.T) {
	conf := setup("holdem-fl", 6, 100, 100)
	conf.Stakes = Stakes{Small: 2, Big: 4, Bring: 1}
	h := needHand(t, conf, 43)
	apply(t, h, Action{Move: Raise, To: 6})
	if h.legal().MinTo != 10 || h.raises != 2 {
		t.Fatalf("exactly half is a full bet for reopening: %+v", h.legal())
	}
	conf = setup("holdem-fl", 10, 12, 100, 100)
	conf.Stakes = Stakes{Small: 4, Big: 8, Bring: 1}
	h = needHand(t, conf, 49)
	apply(t, h, Action{Move: Call})
	apply(t, h, Action{Move: Raise, To: 10})
	apply(t, h, Action{Move: Raise, To: 12})
	apply(t, h, Action{Move: Call})
	if h.actor != 3 || h.legal().Call != 4 || h.legal().MinTo != 20 || h.raises != 2 {
		t.Fatalf("two small all-ins must count once and reopen the bet: %+v", h.legal())
	}
}

func TestFixedLimitShortWagerDoesNotReopenForFormerCaller(t *testing.T) {
	conf := setup("holdem-fl", 100, 9, 100, 100)
	conf.Stakes = Stakes{Small: 2, Big: 4, Bring: 1}
	h := needHand(t, conf, 57)
	apply(t, h, Action{Move: Raise, To: 8})
	apply(t, h, Action{Move: Call})
	apply(t, h, Action{Move: Raise, To: 9})
	if h.actor != 2 || h.legal().MinTo != 12 {
		t.Fatalf("seat that has not acted must be allowed to complete: %+v", h.legal())
	}
	apply(t, h, Action{Move: Call})
	if h.actor != 3 || h.legal().Call != 1 || slices.Contains(h.legal().Moves, Raise) {
		t.Fatalf("a single short increase cannot reopen the wager: %+v", h.legal())
	}
}
