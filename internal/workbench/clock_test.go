package workbench

import (
	"net/http"
	"testing"
	"time"

	"riverglass/poker"
)

func TestTurnClockPauseRestartAndLateAction(t *testing.T) {
	directory := t.TempDir()
	store, err := NewTableStore(nil, directory)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	store.now = func() time.Time { return now }
	handler := Handler(store, http.NotFoundHandler())
	var room RoomState
	create := Create{Game: "holdem-nl", Seats: 2, Humans: 2, Stack: 60, Mode: "play", TurnSeconds: 5}
	exchange(t, handler, "POST", "/api/rooms", "", create, 200, &room)
	token := room.Invites[0].Token
	route := "/api/rooms/" + room.ID
	if room.Clock == nil || room.Clock.RemainingMillis != 5000 {
		t.Fatalf("unexpected initial clock: %+v", room.Clock)
	}

	now = now.Add(time.Second)
	exchange(t, handler, "POST", route, token, Mutation{room.Version, "pause", poker.Action{}}, 200, &room)
	now = now.Add(time.Hour)
	store, err = NewTableStore(nil, directory)
	if err != nil {
		t.Fatal(err)
	}
	store.now = func() time.Time { return now }
	handler = Handler(store, http.NotFoundHandler())
	exchange(t, handler, "GET", route, token, nil, 200, &room)
	if !room.Paused || room.Clock == nil || room.Clock.RemainingMillis != 4000 {
		t.Fatalf("pause budget changed across restart: %+v", room.Clock)
	}
	exchange(t, handler, "POST", route, token, Mutation{room.Version, "resume", poker.Action{}}, 200, &room)
	version := room.Version
	now = now.Add(4 * time.Second)
	exchange(t, handler, "POST", route, token, Mutation{version, "act", poker.Action{Move: poker.Call}}, 422, nil)
	room = RoomState{}
	exchange(t, handler, "GET", route, token, nil, 200, &room)
	if room.Version != version+1 || room.View.Phase != poker.Complete || room.Clock != nil ||
		room.LastTimeout == nil || *room.LastTimeout != (TurnTimeout{0, poker.Fold}) {
		t.Fatalf("late wager was not replaced by one recorded fold: %+v", room)
	}
	exchange(t, handler, "POST", route, token, Mutation{room.Version, "next", poker.Action{}}, 200, &room)
	if room.HandNumber != 1 || room.View.Actor != 1 || room.Clock == nil || room.Clock.RemainingMillis != 5000 {
		t.Fatalf("next hand did not start a fresh decision clock: %+v", room)
	}
	create.Mode, create.Humans = "editor", 1
	exchange(t, handler, "POST", "/api/rooms", "", create, 422, nil)
}

func TestTimeoutChecksWhenLegal(t *testing.T) {
	store, err := NewTableStore(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	store.now = func() time.Time { return now }
	r, err := store.create(Create{Game: "holdem-nl", Seats: 2, Humans: 2, Stack: 60, Mode: "play", TurnSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	current := store.rooms[r.ID]
	if _, err := store.mutate(current, 0, Mutation{r.Version, "act", poker.Action{Move: poker.Call}}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Second)
	if err := store.expire(current, now.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if current.LastTimeout == nil || *current.LastTimeout != (TurnTimeout{1, poker.Check}) ||
		current.hand.Observe(-1).Street != 1 || current.DeadlineMillis != now.Add(5*time.Second).UnixMilli() {
		t.Fatal("checking on timeout failed to advance to a new timed street")
	}
}
